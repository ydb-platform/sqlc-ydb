package beam

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/ydb-platform/sqlc-ydb/internal/analyzer"
	"github.com/ydb-platform/sqlc-ydb/internal/model"
)

var targets = []struct {
	name     string
	file     string
	generate func(*model.AnalysisResult, Options) ([]model.File, error)
}{
	{"Erlang", "queries.erl", GenerateErlang},
	{"Elixir", "queries.ex", GenerateElixir},
}

func analyze(t *testing.T, sql string) *model.AnalysisResult {
	t.Helper()
	in, err := analyzer.Analyze([]model.Source{{Name: "schema.sql", Text: `CREATE TABLE items (
		id Int64 NOT NULL, name Utf8 NOT NULL, data String, active Bool NOT NULL,
		score Double, count Int32 NOT NULL, PRIMARY KEY (id)
	);`}}, []model.Source{{Name: "queries.sql", Text: sql}})
	require.NoError(t, err)
	return in
}

func TestRejectInvalidAnalysis(t *testing.T) {
	in, analysisErr := analyzer.Analyze(
		[]model.Source{{Name: "schema.sql", Text: "CREATE TABLE items (id Int64 NOT NULL, PRIMARY KEY (id));"}},
		[]model.Source{{Name: "queries.sql", Text: `-- name: Valid :one
SELECT id FROM items;
-- name: Invalid :one
SELECT missing FROM items;`}},
	)
	require.Error(t, analysisErr)
	require.Len(t, in.Queries, 1)
	require.Len(t, in.Diagnostics, 1)

	for _, target := range targets {
		t.Run(target.name, func(t *testing.T) {
			files, err := target.generate(nil, Options{})
			require.ErrorContains(t, err, "analysis result is nil")
			require.Empty(t, files)

			files, err = target.generate(in, Options{})
			require.ErrorIs(t, err, in.Diagnostics[0])
			require.ErrorContains(t, err, `queries.sql:4:8: unknown column "missing"`)
			require.Empty(t, files)

			for _, tc := range []struct {
				name   string
				change func(*model.AnalyzedQuery)
				want   string
			}{
				{"missing result sets", func(q *model.AnalyzedQuery) { q.ResultSets = nil }, ":one requires one non-empty result set"},
				{"missing binding", func(q *model.AnalyzedQuery) { q.Syntax.BindNames = nil }, "missing binding for $id"},
				{"invalid encoding", func(q *model.AnalyzedQuery) { q.SQL += "\xff" }, "SQL is not valid UTF-8"},
				{"NUL byte", func(q *model.AnalyzedQuery) { q.SQL += "\x00" }, "ODBC SQL text cannot contain a NUL byte, use a parameter"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					in := analyze(t, "-- name: Get :one\nSELECT id FROM items WHERE id = $id;")
					tc.change(&in.Queries[0])
					files, err := target.generate(in, Options{})
					require.ErrorContains(t, err, `query "Get": `+tc.want)
					require.Empty(t, files)
				})
			}
		})
	}
}

func TestRejectUnsupportedQueries(t *testing.T) {
	for _, tc := range []struct {
		name string
		sql  string
		want string
	}{
		{"local ODBC marker", "-- name: Get :one\n$p1 = 1l; SELECT $p1 AS v FROM items WHERE id = $id;", "ODBC marker $p1"},
		{"parameter ODBC marker", "-- name: Get :one\nSELECT id FROM items WHERE id = $p1;", "ODBC marker $p1"},
		{"nested ODBC marker", "-- name: Get :one\n$f = ($p2) -> ($p2 + 1l); SELECT $f(id) AS v FROM items WHERE id = $id AND count = $n;", "ODBC marker $p2"},
		{"unsupported result type", "-- name: CountAll :one\nSELECT COUNT(*) AS n FROM items;", `column "n": unsupported %s ODBC type Uint64`},
		{"unsupported parameter type", "-- name: List :many\nSELECT id FROM items LIMIT $n;", "parameter $n: unsupported %s ODBC type Uint64"},
		{"explicit declaration", "-- name: Get :one\nDECLARE $id AS Int64; SELECT name FROM items WHERE id = $id;", "analyzer.parameters"},
		{"multiple statements", "-- name: Run :exec\nDELETE FROM items; DELETE FROM items;", "single data statement"},
		{"unsupported command", "-- name: Stream :each\nSELECT id FROM items;", "unsupported ODBC command"},
		{"embedded fields", "-- name: Embedded :many\nSELECT sqlc.embed(items) FROM items;", "sqlc.embed"},
		{"reserved name", "-- name: Case :one\nSELECT id FROM items;", `reserved %s query name "case"`},
		{"helper prefix", "-- name: SqlcBind :one\nSELECT id FROM items;", `invalid or reserved %s query name "sqlc_bind"`},
		{"query name collision", "-- name: Get_ID :one\nSELECT id FROM items;\n-- name: GetId :many\nSELECT name FROM items;", `%s query name collision "get_id"`},
		{"parameter name collision", "-- name: Get :one\nSELECT id FROM items WHERE id = $a_b OR id = $aB;", "invalid or duplicate %s parameter"},
		{"field name collision", "-- name: Get :one\nSELECT id AS a_b, count AS aB FROM items;", `invalid or duplicate %s field "a_b", use a SQL alias`},
		{"invalid field", "-- name: Get :one\nSELECT id AS `bad-name` FROM items;", `invalid or duplicate %s field "bad-name", use a SQL alias`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := analyze(t, tc.sql)
			for _, target := range targets {
				t.Run(target.name, func(t *testing.T) {
					files, err := target.generate(in, Options{})
					want := strings.ReplaceAll(tc.want, "%s", target.name)
					require.ErrorContains(t, err, want)
					require.Empty(t, files)
				})
			}
		})
	}
}

func TestParameterNameLength(t *testing.T) {
	for _, tc := range []struct {
		lang language
		max  int
	}{{erlang, 253}, {elixir, 250}} {
		t.Run(string(tc.lang), func(t *testing.T) {
			sql := "-- name: Get :one\nSELECT id FROM items WHERE id = $" + strings.Repeat("a", tc.max)
			_, err := tc.lang.generate(analyze(t, sql+";"), Options{})
			require.NoError(t, err)
			files, err := tc.lang.generate(analyze(t, sql+"a;"), Options{})
			require.ErrorContains(t, err, fmt.Sprintf("at most %d characters", tc.max))
			require.Empty(t, files)
		})
	}
}

func TestRejectTooManyParameters(t *testing.T) {
	in := analyze(t, "-- name: Get :one\nSELECT id FROM items WHERE id = $id;")
	query := &in.Queries[0]
	for i := 1; i < 255; i++ {
		name := fmt.Sprintf("arg%d", i)
		query.Parameters = append(query.Parameters, model.Parameter{Name: name, Type: model.Type{Kind: "Int64"}})
		query.Syntax.BindNames[name] = name
	}
	for _, target := range targets {
		t.Run(target.name, func(t *testing.T) {
			files, err := target.generate(in, Options{})
			require.ErrorContains(t, err, "at most 254 parameters plus the connection")
			require.Empty(t, files)
		})
	}
}

func TestRuntimeOption(t *testing.T) {
	in := analyze(t, "-- name: Get :many\nSELECT id FROM items;")
	for _, target := range targets {
		t.Run(target.name, func(t *testing.T) {
			files, err := target.generate(in, Options{Runtime: "ydb"})
			require.ErrorContains(t, err, `runtime "ydb", use odbc`)
			require.Empty(t, files)

			defaultFiles, err := target.generate(in, Options{})
			require.NoError(t, err)
			explicitFiles, err := target.generate(in, Options{Runtime: "odbc"})
			require.NoError(t, err)
			require.Equal(t, defaultFiles, explicitFiles)
		})
	}
}

func TestODBCBindingsAndCardinality(t *testing.T) {
	in := analyze(t, `-- name: SaveItem :exec
UPSERT INTO items (id, name, data, active, score, count)
VALUES ($id, $name, $data, $active, $score, $count);

-- name: GetItem :one
SELECT * FROM items WHERE id = $id;

-- name: ListItems :many
SELECT id FROM items;`)
	saveSQL := "$id = Unwrap(CAST(? AS Int64));\n" +
		"$name = Unwrap(CAST(? AS Utf8));\n" +
		"$data = CAST(? AS String?);\n" +
		"$active = Unwrap(CAST(? AS Bool));\n" +
		"$score = CAST(? AS Double?);\n" +
		"$count = Unwrap(CAST(? AS Int32));\n" +
		"UPSERT INTO items (id, name, data, active, score, count)\n" +
		"VALUES ($id, $name, $data, $active, $score, $count);"
	for _, tc := range []struct {
		lang language
		want []string
	}{
		{erlang, []string{
			"-export([save_item/7, get_item/2, list_items/1]).",
			"-spec save_item(pid(), integer(), binary(), binary() | null, boolean(), float() | null, integer()) -> ok | {error, term()}.",
			"save_item(Db, P_id, P_name, P_data, P_active, P_score, P_count) ->",
			"Sql = " + erlang.literal(saveSQL),
			"sqlc_bind(int64, false, P_id),\n        " +
				"sqlc_bind(utf8, false, P_name),\n        " +
				"sqlc_bind(string, true, P_data),\n        " +
				"sqlc_bind(bool, false, P_active),\n        " +
				"sqlc_bind(double, true, P_score),\n        " +
				"sqlc_bind(int32, false, P_count)",
			"{updated, _} -> ok;",
			"-spec get_item(pid(), integer()) -> {ok, #{",
			"'data' := binary() | null",
			"'score' := float() | null",
			"{selected, _, []} -> {ok, undefined};",
			"{selected, _, [_, _ | _]} -> {error, multiple_rows};",
			"'id' => sqlc_read(int64, false, V1)",
			"'data' => sqlc_read(string, true, V3)",
			"-spec list_items(pid()) -> {ok, [#{'id' := integer()}]} | {error, term()}.",
			"case sqlc_run(Db, Sql, []) of",
			"{error, _} = Error -> Error",
		}},
		{elixir, []string{
			"@spec save_item(pid(), integer(), binary(), binary() | nil, boolean(), float() | nil, integer()) :: :ok | {:error, term()}",
			"def save_item(db, p_id, p_name, p_data, p_active, p_score, p_count) do",
			"sql =\n      " + elixir.literal(saveSQL),
			"sqlc_bind(:int64, false, p_id),\n      " +
				"sqlc_bind(:utf8, false, p_name),\n      " +
				"sqlc_bind(:string, true, p_data),\n      " +
				"sqlc_bind(:bool, false, p_active),\n      " +
				"sqlc_bind(:double, true, p_score),\n      " +
				"sqlc_bind(:int32, false, p_count)",
			"{:updated, _} -> :ok",
			"@spec get_item(pid(), integer()) :: {:ok, %{",
			"data: binary() | nil",
			"score: float() | nil",
			"{:selected, _, []} -> {:ok, nil}",
			"{:selected, _, [_, _ | _]} -> {:error, :multiple_rows}",
			"id: sqlc_read(:int64, false, v1)",
			"data: sqlc_read(:string, true, v3)",
			"@spec list_items(pid()) :: {:ok, [%{id: integer()}]} | {:error, term()}",
			"case sqlc_run(db, sql, []) do",
			"{:error, _} = error -> error",
		}},
	} {
		t.Run(string(tc.lang), func(t *testing.T) {
			files, err := tc.lang.generate(in, Options{})
			require.NoError(t, err)
			require.Len(t, files, 1)
			for _, want := range tc.want {
				require.Contains(t, string(files[0].Content), want)
			}
		})
	}
}

func TestParameterScopes(t *testing.T) {
	body := "$inc = ($id) -> ($id + 1l);\n" +
		"-- Привет $id $p1 ?\n" +
		"SELECT $inc(id) AS value, '$p2?'u AS label FROM items\n" +
		"WHERE$`id` = id OR count = $count OR id = $ /* keep */ id;"
	in := analyze(t, "-- name: Check :many\n"+body)
	want := "$id = Unwrap(CAST(? AS Int64));\n$count = Unwrap(CAST(? AS Int32));\n" + body
	for _, lang := range []language{erlang, elixir} {
		t.Run(string(lang), func(t *testing.T) {
			files, err := lang.generate(in, Options{})
			require.NoError(t, err)
			require.Len(t, files, 1)
			require.Contains(t, string(files[0].Content), lang.literal(want))
			require.NotContains(t, string(files[0].Content), "-- name: Check")
		})
	}
}

func TestGeneratedModulesCompile(t *testing.T) {
	for _, tc := range []struct {
		name string
		sql  string
	}{
		{"empty", ""},
		{"read without parameters", "-- name: Get :one\nSELECT data FROM items;"},
		{"exec without parameters", "-- name: Clear :exec\nDELETE FROM items;"},
		{"exec with parameters", "-- name: Remove :exec\nDELETE FROM items WHERE id = $id;"},
		{"long parameter", "-- name: Get :one\nSELECT id FROM items WHERE id = $" + strings.Repeat("a", 250) + ";"},
		{"role collisions", `-- name: Sql :one
SELECT id AS db, name AS sql, data AS rows FROM items
WHERE id = $db AND name = $sql OR id = $params OR id = $v1;
-- name: SigilC :one
SELECT id AS ` + "`end`" + ` FROM items WHERE id = $id;
-- name: IsInteger :many
SELECT id FROM items;
-- name: ByteSize :many
SELECT data FROM items;`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := &model.AnalysisResult{}
			if tc.sql != "" {
				in = analyze(t, tc.sql)
			}
			for _, target := range targets {
				t.Run(target.name, func(t *testing.T) {
					files, err := target.generate(in, Options{})
					require.NoError(t, err)
					require.Len(t, files, 1)
					require.Equal(t, target.file, files[0].Name)
					dir := t.TempDir()
					require.NoError(t, os.WriteFile(filepath.Join(dir, target.file), files[0].Content, 0600))
					switch target.name {
					case "Erlang":
						runScript(t, "SQLC_YDB_ESCRIPT", dir, "compile.escript", `#!/usr/bin/env escript
main([]) ->
    {ok, queries, _} = compile:file("queries.erl", [binary, warnings_as_errors, report_errors, report_warnings]),
    ok.
`)
					case "Elixir":
						runScript(t, "SQLC_YDB_ELIXIR", dir, "compile.exs", `{[Queries], []} = Code.with_diagnostics([log: true], fn ->
  Enum.map(Code.compile_file("queries.ex"), &elem(&1, 0))
end)
`)
					}
				})
			}
		})
	}
}

func TestSQLLiteral(t *testing.T) {
	sql := "SELECT \"$id\", '`', 'Привет 🌍\U0001FAE8'u;\r\n\n  -- \\#{1 + 1} #{raise \"interpolation\"} \t\x00f\x1b9\x7f\u0085\u2028\u2029\n"
	t.Run("Erlang", func(t *testing.T) {
		program := `#!/usr/bin/env escript
%% coding: utf-8
main([]) ->
    Sql = ` + erlang.literal(sql) + `,
    ok = file:write_file("literal.bin", Sql).
`
		dir := t.TempDir()
		runScript(t, "SQLC_YDB_ESCRIPT", dir, "literal.escript", program)
		got, err := os.ReadFile(filepath.Join(dir, "literal.bin"))
		require.NoError(t, err)
		require.Equal(t, []byte(sql), got)
	})
	t.Run("Elixir", func(t *testing.T) {
		program := "sql = " + elixir.literal(sql) + "\nFile.write!(\"literal.bin\", sql)\n"
		dir := t.TempDir()
		runScript(t, "SQLC_YDB_ELIXIR", dir, "literal.exs", program)
		got, err := os.ReadFile(filepath.Join(dir, "literal.bin"))
		require.NoError(t, err)
		require.Equal(t, []byte(sql), got)
	})
}

func runScript(t *testing.T, env, dir, name, program string) {
	t.Helper()
	executable := os.Getenv(env)
	if executable == "" {
		t.Skipf("set %s to verify the generated BEAM source", env)
	}
	script := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(script, []byte(program), 0600))
	cmd := exec.Command(executable, script)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s", out)
}
