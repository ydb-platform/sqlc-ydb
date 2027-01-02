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

func TestLiveYDBODBC(t *testing.T) {
	if os.Getenv("ODBC_CONNECTION_STRING") == "" {
		t.Skip("set ODBC_CONNECTION_STRING to run the ODBC examples")
	}

	dir := t.TempDir()
	for _, name := range []string{"schema.sql", "queries.sql", "sqlc.yaml"} {
		write(t, filepath.Join(dir, name), mustRead(t, filepath.Join("../../examples/odbc", name)))
	}
	var out, stderr bytes.Buffer
	code := cli.Run([]string{"generate", "-f", filepath.Join(dir, "sqlc.yaml")}, &out, &stderr)
	require.Zero(t, code, stderr.String())

	for _, tc := range []struct {
		language, env string
		args          []string
	}{
		{"Haskell", "SQLC_YDB_HASKELL_RUNGHC", []string{"-Wall", "-Werror", "-i" + filepath.Join(dir, "haskell"), "tests/examples/haskell/Main.hs"}},
		{"Ruby", "SQLC_YDB_RUBY", []string{"tests/examples/ruby/main.rb", filepath.Join(dir, "ruby", "queries.rb")}},
		{"R", "SQLC_YDB_RSCRIPT", []string{"--vanilla", "tests/examples/r/main.R", filepath.Join(dir, "r", "queries.R")}},
		{"Erlang", "SQLC_YDB_ESCRIPT", []string{"tests/examples/erlang/main.escript", filepath.Join(dir, "erlang", "queries.erl")}},
		{"Elixir", "SQLC_YDB_ELIXIR", []string{"tests/examples/elixir/main.exs", filepath.Join(dir, "elixir", "queries.ex")}},
		{"Lua", "SQLC_YDB_LUA", []string{"tests/examples/lua/main.lua", filepath.Join(dir, "lua", "queries.lua")}},
	} {
		t.Run(tc.language, func(t *testing.T) {
			runtime := os.Getenv(tc.env)
			if runtime == "" {
				t.Skipf("set %s to run the %s example", tc.env, tc.language)
			}
			cmd := exec.Command(runtime, tc.args...)
			cmd.Dir = "../.."
			log, err := cmd.CombinedOutput()
			require.NoError(t, err, "%s", log)
		})
	}

	t.Run("C", func(t *testing.T) {
		cc := os.Getenv("SQLC_YDB_CC")
		if cc == "" {
			t.Skip("set SQLC_YDB_CC to run the C example")
		}
		binary := filepath.Join(dir, "odbc-c")
		cmd := exec.Command(cc, "-std=c11", "-Wall", "-Wextra", "-Werror", "-I"+filepath.Join(dir, "c"),
			"tests/examples/c/main.c", "tests/examples/c/failures.c", "-lodbc", "-o", binary)
		cmd.Dir = "../.."
		log, err := cmd.CombinedOutput()
		require.NoError(t, err, "%s", log)

		schema := mustRead(t, filepath.Join(dir, "schema.sql"))
		log, err = exec.Command(binary, string(schema)).CombinedOutput()
		require.NoError(t, err, "%s", log)
	})
}
