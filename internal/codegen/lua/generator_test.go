package lua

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

func analyze(t *testing.T, sql string) *model.AnalysisResult {
	t.Helper()
	in, err := analyzer.Analyze([]model.Source{{Name: "schema.sql", Text: `
CREATE TABLE items (id Int64 NOT NULL, label Utf8, PRIMARY KEY (id));`}}, []model.Source{{Name: "queries.sql", Text: sql}})
	require.NoError(t, err)
	return in
}

func TestGenerateODBC(t *testing.T) {
	in := analyze(t, `-- name: Save :exec
UPSERT INTO items(id, label) VALUES ($id, $label);
-- name: Get :one
SELECT id, label FROM items WHERE id = $id OR id = $id;
-- name: List :many
SELECT id AS `+"`some key`"+` FROM items;`)
	files, err := Generate(in, Options{Runtime: "odbc"})
	require.NoError(t, err)
	require.Len(t, files, 1)
	require.Equal(t, "queries.lua", files[0].Name)
	source := string(files[0].Content)
	require.Equal(t, 2, strings.Count(source, "$id = Unwrap(CAST(? AS Int64));"))
	for _, want := range []string{
		`function queries.Save(db, p_id, p_label)`,
		`function queries.Get(db, p_id)`,
		`function queries.List(db)`,
		`$label = CAST(? AS Utf8?);`,
		`odbc.sbigint(check(p_id, "id", "Int64", false))`,
		`odbc.char(check(p_label, "label", "Utf8", true))`,
		`["some key"] = check(row[1], "some key", "Int64", false)`,
		`return run(db, sql, "List", {}, true, function(row)`,
	} {
		require.Contains(t, source, want)
	}
}

func TestRejectUnsupportedQueries(t *testing.T) {
	for _, tc := range []struct{ sql, want string }{
		{"-- name: Get :one\nSELECT COUNT(*) AS n FROM items;", `column "n": unsupported Lua ODBC type Uint64`},
		{"-- name: List :many\nSELECT id FROM items LIMIT $n;", `parameter $n: unsupported Lua ODBC type Uint64`},
		{"-- name: Get :one\nSELECT id FROM items WHERE id = $p1;", `ODBC marker $p1`},
		{"-- name: Get :one\nDECLARE $id AS Int64; SELECT id FROM items WHERE id = $id;", `analyzer.parameters`},
		{"-- name: Run :exec\nDELETE FROM items; DELETE FROM items;", `single data statement`},
		{"-- name: Get :each\nSELECT id FROM items;", `unsupported ODBC command`},
		{"-- name: Get :many\nSELECT sqlc.embed(items) FROM items;", `sqlc.embed`},
		{"-- name: end :one\nSELECT id FROM items;", `reserved Lua function name "end"`},
	} {
		t.Run(tc.want, func(t *testing.T) {
			files, err := Generate(analyze(t, tc.sql), Options{})
			require.ErrorContains(t, err, tc.want)
			require.Empty(t, files)
		})
	}
}

func TestRejectMalformedInput(t *testing.T) {
	_, err := Generate(nil, Options{})
	require.ErrorContains(t, err, "analysis result is nil")
	_, err = Generate(&model.AnalysisResult{}, Options{Runtime: "grpc"})
	require.ErrorContains(t, err, `unsupported Lua runtime "grpc", use odbc`)
	for _, tc := range []struct {
		name   string
		modify func(in *model.AnalysisResult)
		want   string
	}{
		{"analysis errors", func(in *model.AnalysisResult) {
			in.Diagnostics = []model.Diagnostic{{Message: "unknown column"}}
		}, "unknown column"},
		{"invalid parameter", func(in *model.AnalysisResult) {
			q := &in.Queries[0]
			q.Parameters[0].Name = "invalid-name"
			q.Syntax.BindNames["invalid-name"] = "invalid-name"
		}, "invalid Lua parameter name"},
		{"duplicate parameter", func(in *model.AnalysisResult) {
			q := &in.Queries[0]
			q.Parameters = append(q.Parameters, q.Parameters[0])
		}, "Lua parameter name collision"},
		{"empty key", func(in *model.AnalysisResult) {
			in.Queries[0].ResultSets[0].Columns[0].Name = ""
		}, "invalid Lua row key"},
		{"invalid identifier", func(in *model.AnalysisResult) { in.Queries[0].Name = "Bad-Name" }, `invalid Lua function name`},
		{"duplicate method", func(in *model.AnalysisResult) { in.Queries = append(in.Queries, in.Queries[0]) }, `Lua function name collision`},
		{"duplicate key", func(in *model.AnalysisResult) {
			set := &in.Queries[0].ResultSets[0]
			set.Columns[1].Name = set.Columns[0].Name
		}, `Lua row key collision`},
		{"nested optional", func(in *model.AnalysisResult) {
			col := &in.Queries[0].ResultSets[0].Columns[1]
			col.Type = model.Optional(col.Type)
		}, `unsupported Lua ODBC type`},
		{"NUL in SQL", func(in *model.AnalysisResult) { in.Queries[0].SQL += "\x00" }, `NUL-terminated SQL`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := analyze(t, "-- name: Get :one\nSELECT id, label FROM items WHERE id = $id;")
			tc.modify(in)
			files, err := Generate(in, Options{})
			require.ErrorContains(t, err, tc.want)
			require.Empty(t, files)
		})
	}
}

func TestSQLLiteralWithLua(t *testing.T) {
	body := "\nSELECT '\"\\' AS `]===]`\r\n-- Привет 🌍\r" + "\x019\x1f0\x7f5\t\n" + strings.Repeat("-- comment\n", 350) + "\n"
	for i, sql := range []string{body, "\n", "SELECT 1;", "SELECT 1;\n"} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			files, err := Generate(&model.AnalysisResult{Queries: []model.AnalyzedQuery{{Name: "Test", Command: model.Exec, SQL: "-- name: Test :exec\n" + sql}}}, Options{})
			require.NoError(t, err)
			script := `
package.loaded.odbc = { assert = assert }
local queries = dofile(arg[1])
local db = {}
function db:statement()
    return {
        execute = function(_, sql) io.stdout:write(sql); return 0 end,
        destroy = function() return true end,
    }
end
queries.Test(db)
`
			require.Equal(t, sql, runLua(t, files[0], script))
		})
	}
}

func TestParameterLimitWithLua(t *testing.T) {
	q := model.AnalyzedQuery{
		Name: "Test", Command: model.Exec, SQL: "SELECT 1;",
		Syntax: &model.QuerySyntax{BindNames: map[string]string{}},
	}
	for i := 1; i <= 191; i++ {
		name := fmt.Sprintf("arg%d", i)
		q.Parameters = append(q.Parameters, model.Parameter{Name: name, Type: model.Type{Kind: "Int64"}})
		q.Syntax.BindNames[name] = name
	}
	in := &model.AnalysisResult{Queries: []model.AnalyzedQuery{q}}
	_, err := Generate(in, Options{})
	require.ErrorContains(t, err, "up to 190 parameters")
	in.Queries[0].Parameters = q.Parameters[:190]
	files, err := Generate(in, Options{})
	require.NoError(t, err)
	require.Empty(t, runLua(t, files[0], `package.loaded.odbc = {}; assert(dofile(arg[1]).Test)`))
}

func TestStatementsCloseWithLua(t *testing.T) {
	in := analyze(t, "-- name: Get :one\nSELECT id, label FROM items WHERE id = $id;\n-- name: List :many\nSELECT id, label FROM items;")
	files, err := Generate(in, Options{})
	require.NoError(t, err)
	script := `
local null = {}
package.loaded.odbc = {
    NULL = null, assert = assert,
    sbigint = function(value)
        return {bind_param = function(_, stmt, i) return stmt:bind(i, value) end}
    end,
}
local queries = dofile(arg[1])
local db, destroyed, n = {}, 0, 0
local rows, execute, bind, fetchError
function db:statement()
    n = 0
    return {
        bind = function(_, i, value)
            assert(i == 1 and value == math.maxinteger)
            return bind, "bind failed"
        end,
        execute = function(_, sql)
            assert(type(sql) == "string")
            return execute, "execute failed"
        end,
        fetch = function(_, row, mode)
            assert(type(row) == "table" and mode == "n")
            n = n + 1
            return rows[n], fetchError
        end,
        destroy = function() destroyed = destroyed + 1; return true end,
    }
end
local function expect_error(f, msg)
    local ok, err = pcall(f, db, math.maxinteger)
    assert(not ok and tostring(err):find(msg, 1, true), tostring(err))
end
rows, execute, bind = {}, true, true
assert(queries.Get(db, math.maxinteger) == nil)
rows = {{math.maxinteger, null}}
local row = queries.Get(db, math.maxinteger)
assert(row.id == math.maxinteger and row.label == nil)
rows = {{math.maxinteger, "one"}, {1, "two"}}
assert(#queries.List(db) == 2)
expect_error(queries.Get, "expected at most one row")
rows = {{null, "unexpected"}}
expect_error(queries.List, "expected non-null Int64")
rows, fetchError = {}, "fetch failed"
expect_error(queries.Get, fetchError)
execute = nil
expect_error(queries.Get, "execute failed")
bind = nil
expect_error(queries.Get, "bind failed")
assert(destroyed == 8)
`
	require.Empty(t, runLua(t, files[0], script))
}

func runLua(t *testing.T, file model.File, script string) string {
	t.Helper()
	lua := os.Getenv("SQLC_YDB_LUA")
	if lua == "" {
		t.Skip("set SQLC_YDB_LUA to run generated Lua")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, file.Name)
	require.NoError(t, os.WriteFile(path, file.Content, 0o600))
	scriptPath := filepath.Join(dir, "test.lua")
	require.NoError(t, os.WriteFile(scriptPath, []byte(script), 0o600))
	out, err := exec.Command(lua, scriptPath, path).CombinedOutput()
	require.NoError(t, err, "%s", out)
	return string(out)
}
