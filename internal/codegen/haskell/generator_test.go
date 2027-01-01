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
		"maybe H.SqlNull H.SqlByteString pData",
		"maybe H.SqlNull sqlcBindDouble pScore",
		"Unwrap(CAST(? AS Int64)), Unwrap(CAST(? AS Utf8)), CAST(? AS String?), Unwrap(CAST(? AS Bool)), CAST(? AS Double?), Unwrap(CAST(? AS Int32))",
	} {
		require.Contains(t, source, want)
	}
}

func TestParameterScopes(t *testing.T) {
	in := analyze(t, "-- name: Check :many\n"+
		"$inc = ($id) -> ($id + 1l);\n"+
		"-- Привет $id ?\n"+
		"SELECT $inc(id) AS value, '$id?'u AS label FROM items\n"+
		"WHERE id = $`id` OR count = $count OR id = $ /* keep */ id;")
	sql, args := statement(in.Queries[0])
	require.Equal(t, "$inc = ($id) -> ($id + 1l);\n"+
		"-- Привет $id ?\n"+
		"SELECT $inc(id) AS value, '$id?'u AS label FROM items\n"+
		"WHERE id = Unwrap(CAST(? AS Int64)) OR count = Unwrap(CAST(? AS Int32)) OR id =  /* keep */ Unwrap(CAST(? AS Int64));", sql)
	require.Equal(t, []string{"H.SqlInt64 pId", "H.SqlInt32 pCount", "H.SqlInt64 pId"}, args)
}

func TestRejectUnsupportedQueries(t *testing.T) {
	for _, tc := range []struct{ sql, want string }{
		{"-- name: CountAll :one\nSELECT COUNT(*) AS n FROM items;", "column \"n\": unsupported HDBC type Uint64"},
		{"-- name: List :many\nSELECT id FROM items LIMIT $n;", "parameter $n: unsupported HDBC type Uint64"},
		{"-- name: Get :one\nDECLARE $id AS Int64; SELECT name FROM items WHERE id = $id;", "analyzer.parameters"},
		{"-- name: Run :exec\nDELETE FROM items; DELETE FROM items;", "single data statement"},
		{"-- name: Stream :each\nSELECT id FROM items;", "unsupported Haskell command"},
		{"-- name: Embedded :many\nSELECT sqlc.embed(items) FROM items;", "sqlc.embed"},
		{"-- name: Case :one\nSELECT id FROM items;", "reserved Haskell identifier"},
		{"-- name: Map :many\nSELECT id AS m FROM items;", "reserved Haskell identifier"},
		{"-- name: Get :one\nSELECT id AS a_b, count AS aB FROM items;", "collision"},
		{"-- name: Get :one\nSELECT id FROM items WHERE id = $a_b OR id = $aB;", "collision"},
		{"-- name: Get :one\nSELECT id FROM items;\n-- name: GetId :one\nSELECT name FROM items;", "collision"},
		{"-- name: Get :one\nSELECT id AS `bad-name` FROM items;", "invalid Haskell identifier"},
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

func TestHaskellSQLLiteral(t *testing.T) {
	sql := "SELECT \"$id\", '`', 'Привет 🌍';\r\n\n  -- \\ \t\x00f\x1b9\u2028\n"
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
