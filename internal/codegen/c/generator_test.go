package c

import (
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
CREATE TABLE items (id Int64 NOT NULL, label Utf8, score Double, PRIMARY KEY (id));`}}, []model.Source{{Name: "queries.sql", Text: sql}})
	require.NoError(t, err)
	return in
}

func TestGenerate(t *testing.T) {
	in := analyze(t, `-- name: Save :exec
UPSERT INTO items(id, label, score) VALUES ($id, $label, $score);
-- name: Get :one
SELECT id, label, score FROM items WHERE id = $id OR id = $id;
-- name: List :many
SELECT id AS `+"`switch`"+` FROM items;`)
	files, err := Generate(in, Options{Runtime: "odbc"})
	require.NoError(t, err)
	require.Len(t, files, 1)
	require.Equal(t, "queries.h", files[0].Name)
	source := string(files[0].Content)
	require.Equal(t, 2, strings.Count(source, "$id = Unwrap(CAST(? AS Int64));"))
	for _, want := range []string{
		"sqlc_Save(\n    SQLHDBC db,\n    SQLBIGINT p_id,\n    sqlc_bytes p_label,\n    const SQLDOUBLE *p_score,",
		"void (*visit)(const sqlc_row_Get *, void *)",
		"void (*visit)(const sqlc_row_List *, void *)",
		"SQLBIGINT col_switch;",
		"struct { SQLDOUBLE value; bool is_null; } col_score;",
		`"$label = CAST(? AS Utf8?);\n"` + "\n        " + `"$score = CAST(? AS Double?);\n"`,
	} {
		require.Contains(t, source, want)
	}
}

func TestRejectUnsupportedQueries(t *testing.T) {
	_, err := Generate(nil, Options{})
	require.ErrorContains(t, err, "analysis result is nil")
	_, err = Generate(&model.AnalysisResult{}, Options{Runtime: "ydb"})
	require.ErrorContains(t, err, `unsupported C runtime "ydb", use odbc`)
	for _, tc := range []struct{ sql, want string }{
		{"-- name: Get :one\nSELECT COUNT(*) AS n FROM items;", `column "n": unsupported C ODBC type Uint64`},
		{"-- name: List :many\nSELECT id FROM items LIMIT $n;", "parameter $n: unsupported C ODBC type Uint64"},
		{"-- name: Get :one\nSELECT id FROM items WHERE id = $p1;", "ODBC marker $p1"},
		{"-- name: List :many\nSELECT id AS `bad-name` FROM items;", "invalid or duplicate C field"},
		{"-- name: bytes :one\nSELECT id FROM items;", "C identifier collision"},
		{"-- name: Get :one\nSELECT id FROM items;\n-- name: row_Get :exec\nDELETE FROM items;", "C identifier collision"},
		{"-- name: row_Get :exec\nDELETE FROM items;\n-- name: Get :one\nSELECT id FROM items;", "C identifier collision"},
	} {
		t.Run(tc.sql, func(t *testing.T) {
			files, err := Generate(analyze(t, tc.sql), Options{})
			require.ErrorContains(t, err, tc.want)
			require.Empty(t, files)
		})
	}
}

func TestRejectMalformedInput(t *testing.T) {
	for _, tc := range []struct {
		name   string
		modify func(in *model.AnalysisResult)
		want   string
	}{
		{"diagnostics", func(in *model.AnalysisResult) {
			in.Diagnostics = []model.Diagnostic{{Message: "unknown column"}}
		}, "unknown column"},
		{"invalid query", func(in *model.AnalysisResult) {
			in.Queries[0].Name = "bad-name"
		}, "invalid C query name"},
		{"duplicate parameter", func(in *model.AnalysisResult) {
			q := &in.Queries[0]
			q.Parameters = append(q.Parameters, q.Parameters[0])
		}, "invalid or duplicate C parameter"},
		{"duplicate field", func(in *model.AnalysisResult) {
			in.Queries[0].ResultSets[0].Columns[1].Name = "id"
		}, "invalid or duplicate C field"},
		{"nested optional", func(in *model.AnalysisResult) {
			c := &in.Queries[0].ResultSets[0].Columns[1]
			c.Type = model.Optional(c.Type)
		}, "unsupported C ODBC type"},
		{"parameter count", func(in *model.AnalysisResult) {
			q := &in.Queries[0]
			q.Parameters = make([]model.Parameter, 32768)
			for i := range q.Parameters {
				q.Parameters[i].Name = "id"
			}
		}, "at most 32767 parameters"},
		{"column count", func(in *model.AnalysisResult) {
			in.Queries[0].ResultSets[0].Columns = make([]model.Column, 32768)
		}, "at most 32767 result columns"},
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

func TestSQLLiteralWithC(t *testing.T) {
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("cc is unavailable")
	}
	sql := "\nSELECT '\"\\' AS `name`\r\n-- Привет 🌍 ??/ ??= ???! " +
		"\x007\x01A\x1f0\x7f5\t\r\n  SELECT 2;\n"
	files, err := Generate(&model.AnalysisResult{Queries: []model.AnalyzedQuery{
		{Name: "Run", Command: model.Exec, SQL: "-- name: Run :exec\n" + sql},
	}}, Options{})
	require.NoError(t, err)
	_, source, found := strings.Cut(string(files[0].Content), "static const char sql[] =")
	require.True(t, found)
	expr, _, found := strings.Cut(source, ";\n")
	require.True(t, found)
	require.Contains(t, expr, "\n        \"SELECT")
	program := `#include <stdio.h>
int main(void) {
    static const char sql[] = ` + expr + `;
    return fwrite(sql, 1, sizeof(sql)-1, stdout) != sizeof(sql)-1;
}
`
	require.Equal(t, sql, compileAndRun(t, cc, program))
}

func TestExecutionStatusWithODBC(t *testing.T) {
	cc := os.Getenv("SQLC_YDB_CC")
	if cc == "" {
		t.Skip("set SQLC_YDB_CC to compile with unixODBC")
	}
	clear, err := Generate(analyze(t, "-- name: Clear :exec\nDELETE FROM items;"), Options{})
	require.NoError(t, err)
	list, err := Generate(analyze(t, "-- name: List :many\nSELECT id FROM items;"), Options{})
	require.NoError(t, err)
	program := `#include <assert.h>
#include <sql.h>
#include <sqlext.h>

static SQLRETURN result;
static int released;
#define SQLAllocHandle(kind, db, stmt) (*(stmt) = (SQLHSTMT)&result, SQL_SUCCESS)
#define SQLFreeHandle(kind, stmt) (++released, SQL_SUCCESS)
#define SQLExecDirect(stmt, text, size) ((void)(text), result)
#define SQLNumResultCols(stmt, count) (abort(), SQL_ERROR)
#include "clear.h"
#include "list.h"
#include "clear.h"

static void unexpected(const sqlc_row_List *row, void *ctx) {
    (void)row;
    (void)ctx;
    abort();
}

int main(void) {
    result = SQL_SUCCESS_WITH_INFO;
    assert(sqlc_List(NULL, unexpected, NULL, NULL) == SQLC_ERROR);
    result = SQL_NO_DATA;
    assert(sqlc_Clear(NULL, NULL) == SQLC_OK);
    result = SQL_ERROR;
    assert(sqlc_Clear(NULL, NULL) == SQLC_ERROR);
    assert(released == 3);
}
`
	require.Empty(t, compileAndRun(t, cc, program, model.File{Name: "clear.h", Content: clear[0].Content}, model.File{Name: "list.h", Content: list[0].Content}))
}

func compileAndRun(t *testing.T, cc, source string, headers ...model.File) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "test.c")
	bin := filepath.Join(dir, "test")
	require.NoError(t, os.WriteFile(path, []byte(source), 0600))
	args := []string{"-std=c11", "-Wall", "-Wextra", "-Werror", path, "-o", bin}
	for _, h := range headers {
		require.NoError(t, os.WriteFile(filepath.Join(dir, h.Name), h.Content, 0600))
	}
	if len(headers) != 0 {
		args = append(args, "-lodbc")
	}
	log, err := exec.Command(cc, args...).CombinedOutput()
	require.NoError(t, err, "%s", log)
	out, err := exec.Command(bin).CombinedOutput()
	require.NoError(t, err, "%s", out)
	return string(out)
}
