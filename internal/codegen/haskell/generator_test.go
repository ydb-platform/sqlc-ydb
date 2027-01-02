package haskell

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/ydb-platform/sqlc-ydb/internal/analyzer"
	"github.com/ydb-platform/sqlc-ydb/internal/model"
)

func analyze(t *testing.T, sql string) *model.AnalysisResult {
	t.Helper()
	result, err := analyzer.Analyze([]model.Source{{Name: "schema.sql", Text: `CREATE TABLE items (
        id Int64 NOT NULL, name Utf8 NOT NULL, data String, active Bool NOT NULL,
        score Double, count Int32 NOT NULL, PRIMARY KEY (id)
    );`}}, []model.Source{{Name: "queries.sql", Text: sql}})
	require.NoError(t, err)
	return result
}

func TestGenerateEmptyModule(t *testing.T) {
	files, err := Generate(&model.AnalysisResult{}, Options{Module: "Empty", Runtime: "odbc"})
	require.NoError(t, err)
	require.Len(t, files, 1)
	require.Equal(t, "Empty.hs", files[0].Name)
	require.Regexp(t, `module Empty\s*\(\s*\) where\s*$`, string(files[0].Content))
}

func TestRejectInvalidAnalysis(t *testing.T) {
	t.Run("nil", func(t *testing.T) {
		files, err := Generate(nil, Options{})
		require.ErrorContains(t, err, "analysis result is nil")
		require.Empty(t, files)
	})
	t.Run("diagnostic", func(t *testing.T) {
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
		files, err := Generate(in, Options{})
		require.ErrorIs(t, err, in.Diagnostics[0])
		require.ErrorContains(t, err, `queries.sql:4:8: unknown column "missing"`)
		require.Empty(t, files)
	})

	for _, tc := range []struct {
		name   string
		change func(*model.AnalyzedQuery)
		want   string
	}{
		{"missing results", func(q *model.AnalyzedQuery) { q.ResultSets = nil }, ":one requires one non-empty result set"},
		{"missing binding", func(q *model.AnalyzedQuery) { q.Syntax.BindNames = nil }, "missing binding for $id"},
		{"invalid SQL encoding", func(q *model.AnalyzedQuery) { q.SQL += "\xff" }, "SQL is not valid UTF-8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := analyze(t, "-- name: Get :one\nSELECT id FROM items WHERE id = $id;")
			tc.change(&in.Queries[0])
			files, err := Generate(in, Options{})
			require.ErrorContains(t, err, `query "Get": `+tc.want)
			require.Empty(t, files)
		})
	}
}

func TestODBCBindings(t *testing.T) {
	in := analyze(t, `-- name: SaveItem :exec
UPSERT INTO items (id, name, data, active, score, count)
VALUES ($id, $name, $data, $active, $score, $count);

-- name: ReadItem :one
SELECT * FROM items WHERE id = $id;

-- name: ReadAll :many
SELECT id FROM items;`)
	files, err := Generate(in, Options{})
	require.NoError(t, err)
	require.Len(t, files, 1)
	require.Equal(t, "Queries.hs", files[0].Name)
	source := string(files[0].Content)
	for _, want := range []string{
		"saveItem :: Connection -> Int64 -> Text -> Maybe ByteString -> Bool -> Maybe Double -> Int32 -> IO ()",
		"readItem :: Connection -> Int64 -> IO (Maybe ReadItemRow)",
		"readAll :: Connection -> IO [ReadAllRow]",
		"readItemData :: Maybe ByteString",
		"readItemScore :: Maybe Double",
		"maybe Database.HDBC.SqlNull Database.HDBC.SqlByteString _pData",
		"maybe Database.HDBC.SqlNull sqlcBindDouble _pScore",
		"$id = Unwrap(CAST(? AS Int64));",
		"$name = Unwrap(CAST(? AS Utf8));",
		"$data = CAST(? AS String?);",
		"$active = Unwrap(CAST(? AS Bool));",
		"$score = CAST(? AS Double?);",
		"$count = Unwrap(CAST(? AS Int32));",
	} {
		require.Contains(t, source, want)
	}
}

func TestParameterScopes(t *testing.T) {
	body := "$inc = ($id) -> ($id + 1l);\n" +
		"-- Привет $id $p1 ?\n" +
		"SELECT $inc(id) AS value, '$p2?'u AS label FROM items\n" +
		"WHERE$`id` = id OR count = $count OR id = $ /* keep */ id;"
	in := analyze(t, "-- name: Check :many\n"+body)
	files, err := Generate(in, Options{})
	require.NoError(t, err)
	sql, args := statement(in.Queries[0])
	require.Equal(t, "$id = Unwrap(CAST(? AS Int64));\n$count = Unwrap(CAST(? AS Int32));\n"+body, sql)
	require.Equal(t, []string{"Database.HDBC.SqlInt64 _pId", "Database.HDBC.SqlInt32 _pCount"}, args)
	require.Contains(t, string(files[0].Content), literal(sql))
}

func TestParameterMarkerNames(t *testing.T) {
	for _, tc := range []struct {
		name      string
		predicate string
		binding   string
	}{
		{"bare first", "id = $p2 OR id = $`p2`", "$p2"},
		{"quoted first", "id = $`p2` OR id = $p2", "$p2"},
		{"leading zero", "id = $`p02`", "$`p02`"},
		{"identifier suffix", "id = $`p2_name`", "$`p2_name`"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := "SELECT id FROM items WHERE " + tc.predicate + ";"
			in := analyze(t, "-- name: Read :many\n"+body)
			files, err := Generate(in, Options{})
			require.NoError(t, err)
			sql, args := statement(in.Queries[0])
			want := tc.binding + " = Unwrap(CAST(? AS Int64));\n" + body
			require.Equal(t, want, sql)
			require.Len(t, args, 1)
			require.Contains(t, string(files[0].Content), literal(want))
		})
	}
}

func TestOptionalParameterNextToKeyword(t *testing.T) {
	in := analyze(t, "-- name: Read :many\n$p2 = 1l; SELECT $p2 AS v FROM items WHERE$score = score;")
	files, err := Generate(in, Options{})
	require.NoError(t, err)
	require.Contains(t, string(files[0].Content), "$score = CAST(? AS Double?);")
	require.Contains(t, string(files[0].Content), "WHERE$score = score;")
}

func TestRejectUnsupportedQueries(t *testing.T) {
	for _, tc := range []struct{ sql, want string }{
		{"-- name: Get :one\n$p1 = 1l; SELECT $p1 AS v FROM items WHERE id = $id;", "ODBC marker $p1"},
		{"-- name: Get :one\nSELECT id FROM items WHERE id = $p1;", "ODBC marker $p1"},
		{"-- name: Get :one\nSELECT id FROM items WHERE id = $p2 OR id = $`p2` OR id = $id;", "ODBC marker $p2"},
		{"-- name: Get :one\n$f = ($p2) -> ($p2 + 1l); SELECT $f(id) AS v FROM items WHERE id = $id AND count = $n;", "ODBC marker $p2"},
		{"-- name: CountAll :one\nSELECT COUNT(*) AS n FROM items;", "column \"n\": unsupported HDBC type Uint64"},
		{"-- name: List :many\nSELECT id FROM items LIMIT $n;", "parameter $n: unsupported HDBC type Uint64"},
		{"-- name: Get :one\nDECLARE $id AS Int64; SELECT name FROM items WHERE id = $id;", "analyzer.parameters"},
		{"-- name: Run :exec\nDELETE FROM items; DELETE FROM items;", "single data statement"},
		{"-- name: Stream :each\nSELECT id FROM items;", "unsupported ODBC command"},
		{"-- name: Embedded :many\nSELECT sqlc.embed(items) FROM items;", "sqlc.embed"},
		{"-- name: Case :one\nSELECT id FROM items;", "reserved Haskell identifier"},
		{"-- name: Map :many\nSELECT id AS m FROM items;", "reserved Haskell identifier"},
		{"-- name: Get :one\nSELECT id AS a_b, count AS aB FROM items;", "collision"},
		{"-- name: Get :one\nSELECT id FROM items WHERE id = $a_b OR id = $aB;", "collision"},
		{"-- name: Get :one\nSELECT id FROM items;\n-- name: GetId :one\nSELECT name FROM items;", "collision"},
		{"-- name: Get :one\nSELECT id AS `bad-name` FROM items;", "invalid Haskell identifier"},
		{"-- name: Get :one\nSELECT id AS `_` FROM items;", `column "_": invalid Haskell identifier "_"`},
	} {
		t.Run(tc.want, func(t *testing.T) {
			_, err := Generate(analyze(t, tc.sql), Options{})
			require.ErrorContains(t, err, tc.want)
		})
	}
}

func TestRejectOptions(t *testing.T) {
	in := analyze(t, "-- name: Get :one\nSELECT id FROM items;")
	for _, module := range []string{"../Db", "lower", "My.Db", "Main", "Prelude"} {
		_, err := Generate(in, Options{Module: module})
		require.ErrorContains(t, err, "invalid Haskell module")
	}
	_, err := Generate(in, Options{Runtime: "ydb"})
	require.ErrorContains(t, err, "use odbc")
}

func TestGeneratedNamesCompile(t *testing.T) {
	runghc := os.Getenv("SQLC_YDB_HASKELL_RUNGHC")
	if runghc == "" {
		t.Skip("set SQLC_YDB_HASKELL_RUNGHC to compile generated modules")
	}
	dir := t.TempDir()
	for _, tc := range []struct{ module, sql string }{
		{"H", `-- name: Execute :one
SELECT name FROM items WHERE id = $id;
-- name: Db :many
SELECT * FROM items;
-- name: Sql :one
SELECT id FROM items;
-- name: Stmt :many
SELECT id FROM items;
-- name: Decode :one
SELECT id FROM items;
-- name: PId :many
SELECT id FROM items;
-- name: V1 :many
SELECT id FROM items;`},
		{"T", "-- name: Unpack :one\nSELECT id FROM items WHERE name = $name;"},
	} {
		files, err := Generate(analyze(t, tc.sql), Options{Module: tc.module})
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(dir, files[0].Name), files[0].Content, 0600))
	}
	main := filepath.Join(dir, "Main.hs")
	require.NoError(t, os.WriteFile(main, []byte("import H ()\nimport T ()\nmain :: IO ()\nmain = pure ()\n"), 0600))
	cmd := exec.Command(runghc, "-Wall", "-Werror", main)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s", out)
}

func TestHaskellSQLLiteral(t *testing.T) {
	sql := "SELECT \"$id\", '`', 'Привет 🌍\U0001FAE8'u;\r\n\n  -- \U0001FAE8 \\ \t\x00f\x1b9\u2028\n"
	rendered := literal(sql)
	require.Contains(t, rendered, "\\r\\n\" ++\n          \"\\n")
	runghc := os.Getenv("SQLC_YDB_HASKELL_RUNGHC")
	if runghc == "" {
		t.Skip("set SQLC_YDB_HASKELL_RUNGHC to runghc to verify SQL literals")
	}
	path := filepath.Join(t.TempDir(), "Literal.hs")
	program := "import qualified Data.ByteString as B\nimport qualified Data.Text as T\nimport Data.Text.Encoding (encodeUtf8)\nmain :: IO ()\nmain = B.putStr (encodeUtf8 (T.pack sql))\n  where\n    sql = " + rendered + "\n"
	require.NoError(t, os.WriteFile(path, []byte(program), 0600))
	out, err := exec.Command(runghc, path).CombinedOutput()
	require.NoError(t, err, "%s", out)
	require.Equal(t, []byte(sql), out)
}
