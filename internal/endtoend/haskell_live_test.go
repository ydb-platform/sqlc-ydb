package endtoend

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/ydb-platform/sqlc-ydb/internal/cli"
)

func TestLiveYDBHaskell(t *testing.T) {
	runghc := os.Getenv("SQLC_YDB_HASKELL_RUNGHC")
	if runghc == "" || os.Getenv("ODBC_CONNECTION_STRING") == "" {
		t.Skip("set SQLC_YDB_HASKELL_RUNGHC and ODBC_CONNECTION_STRING to run the Haskell example")
	}

	dir := t.TempDir()
	for _, name := range []string{"schema.sql", "queries.sql", "sqlc.yaml"} {
		write(t, filepath.Join(dir, name), mustRead(t, filepath.Join("../../examples/odbc", name)))
	}
	var out, stderr bytes.Buffer
	code := cli.Run([]string{"generate", "-f", filepath.Join(dir, "sqlc.yaml")}, &out, &stderr)
	require.Zero(t, code, stderr.String())

	cmd := exec.Command(runghc, "-Wall", "-Werror", "-i"+filepath.Join(dir, "haskell"), "tests/examples/haskell/Main.hs")
	cmd.Dir = "../.."
	log, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s", log)
}
