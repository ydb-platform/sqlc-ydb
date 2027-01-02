package config

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFormatsAndDefaults(t *testing.T) {
	for _, s := range []string{
		`version: "2"
sql:
- engine: ydb
  schema: schema.sql
  queries: [a.sql, b.sql]
  gen:
    go:
      out: db
    python:
      out: py
`,
		`{"version":"2","sql":[{"engine":"ydb","schema":"schema.sql","queries":["a.sql","b.sql"],"gen":{"go":{"out":"db"}}}]}`,
	} {
		c, err := Parse([]byte(s))
		require.NoError(t, err)
		require.Len(t, c.SQL, 1)
		require.Equal(t, "db", c.SQL[0].Gen.Go.Package)
		require.Equal(t, "database/sql", c.SQL[0].Gen.Go.SQLPackage)
		require.Len(t, c.SQL[0].Queries, 2)
	}
}

func TestPythonQuerierModes(t *testing.T) {
	base := "version: '2'\nsql:\n- engine: ydb\n  schema: schema.sql\n  queries: queries.sql\n  gen:\n    python:\n      out: py\n"
	for _, tc := range []struct {
		name, options       string
		wantSync, wantAsync bool
	}{
		{"default", "", true, false},
		{"async only", "      emit_sync_querier: false\n      emit_async_querier: true\n", false, true},
		{"both", "      emit_sync_querier: true\n      emit_async_querier: true\n", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := Parse([]byte(base + tc.options))
			require.NoError(t, err)
			require.Equal(t, tc.wantSync, *c.SQL[0].Gen.Python.EmitSyncQuerier)
			require.Equal(t, tc.wantAsync, c.SQL[0].Gen.Python.EmitAsyncQuerier)
		})
	}
	_, err := Parse([]byte(base + "      emit_sync_querier: false\n      emit_async_querier: false\n"))
	require.ErrorContains(t, err, "Python requires emit_sync_querier or emit_async_querier")
}

func TestVetRuleConfiguration(t *testing.T) {
	base := "version: '2'\nsql:\n- engine: ydb\n  schema: schema.sql\n  queries: queries.sql\n  rules: [no-scan]\nrules:\n- name: no-scan\n  rule: query.cmd == 'many'\n"
	c, err := Parse([]byte(base))
	require.NoError(t, err)
	require.Equal(t, []string{"no-scan"}, c.SQL[0].Rules)
	require.Equal(t, "query.cmd == 'many'", c.Rules[0].Rule)
	for _, tc := range []struct {
		config, want string
	}{
		{strings.Replace(base, "[no-scan]", "[missing]", 1), `references unknown rule "missing"`},
		{strings.Replace(base, "[no-scan]", "[no-scan, no-scan]", 1), `repeats "no-scan"`},
		{strings.Replace(base, "- name: no-scan", "- name: ''", 1), "name must be non-empty"},
		{strings.Replace(base, "- name: no-scan", "- name: ' no-scan '", 1), "no surrounding whitespace"},
		{base + "- name: no-scan\n  rule: 'true'\n", `name "no-scan" is repeated`},
		{strings.Replace(base, "query.cmd == 'many'", "'   '", 1), "requires a CEL expression"},
		{strings.Replace(base, "- name: no-scan", "- name: sqlc/db-prepare", 1), `name "sqlc/db-prepare" is repeated or reserved`},
	} {
		_, err := Parse([]byte(tc.config))
		require.ErrorContains(t, err, tc.want)
	}
	c, err = Parse([]byte(strings.Replace(base, "[no-scan]", "[sqlc/db-prepare]", 1)))
	require.NoError(t, err)
	require.Equal(t, []string{"sqlc/db-prepare"}, c.SQL[0].Rules)
}

func TestGoRenameConfiguration(t *testing.T) {
	c, err := Parse([]byte(`version: "2"
sql:
- engine: ydb
  schema: schema.sql
  queries: queries.sql
  gen:
    go:
      out: generated
      rename:
        spotify_url: SpotifyURL
        id: Identifier
`))
	require.NoError(t, err)
	require.Equal(t, map[string]string{"spotify_url": "SpotifyURL", "id": "Identifier"}, c.SQL[0].Gen.Go.Rename)
}

func TestGoJSONTagCaseStyleConfiguration(t *testing.T) {
	base := "version: '2'\nsql:\n- engine: ydb\n  schema: schema.sql\n  queries: queries.sql\n  gen:\n    go:\n      out: db\n"
	c, err := Parse([]byte(base))
	require.NoError(t, err)
	require.Equal(t, "none", c.SQL[0].Gen.Go.JSONTagsCaseStyle)
	for _, style := range []string{"none", "camel", "pascal", "snake"} {
		t.Run(style, func(t *testing.T) {
			c, err := Parse([]byte(base + "      json_tags_case_style: " + style + "\n"))
			require.NoError(t, err)
			require.Equal(t, style, c.SQL[0].Gen.Go.JSONTagsCaseStyle)
		})
	}
	_, err = Parse([]byte(base + "      json_tags_case_style: kebab\n"))
	require.ErrorContains(t, err, `json_tags_case_style "kebab" must be none, camel, pascal, or snake`)
}

func TestGoDBTagsConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name, option string
		want         bool
	}{
		{"default", "", false},
		{"enabled", "      emit_db_tags: true\n", true},
		{"disabled", "      emit_db_tags: false\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := Parse([]byte("version: '2'\nsql:\n- engine: ydb\n  schema: schema.sql\n  queries: queries.sql\n  gen:\n    go:\n      out: db\n" + tc.option))
			require.NoError(t, err)
			require.Equal(t, tc.want, c.SQL[0].Gen.Go.EmitDBTags)
		})
	}
}

func TestGoQueryParameterLimit(t *testing.T) {
	base := "version: '2'\nsql:\n- engine: ydb\n  schema: schema.sql\n  queries: queries.sql\n  gen:\n    go:\n      out: db\n"
	for _, tc := range []struct {
		name, option string
		want         int32
	}{
		{"default", "", 1},
		{"struct for all parameters", "      query_parameter_limit: 0\n", 0},
		{"two positional parameters", "      query_parameter_limit: 2\n", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := Parse([]byte(base + tc.option))
			require.NoError(t, err)
			require.Equal(t, tc.want, *c.SQL[0].Gen.Go.QueryParameterLimit)
		})
	}
	_, err := Parse([]byte(base + "      query_parameter_limit: -1\n"))
	require.ErrorContains(t, err, "sql[0].gen.go.query_parameter_limit must not be negative")
}

func TestGoEmitExportedQueriesConfiguration(t *testing.T) {
	base := "version: '2'\nsql:\n- engine: ydb\n  schema: schema.sql\n  queries: queries.sql\n  gen:\n    go:\n      out: db\n"
	for _, tc := range []struct {
		name, option string
		want         bool
	}{
		{"default", "", false},
		{"enabled", "      emit_exported_queries: true\n", true},
		{"disabled", "      emit_exported_queries: false\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := Parse([]byte(base + tc.option))
			require.NoError(t, err)
			require.Equal(t, tc.want, c.SQL[0].Gen.Go.EmitExportedQueries)
		})
	}
}

func TestGoBuildTagsConfiguration(t *testing.T) {
	base := "version: '2'\nsql:\n- engine: ydb\n  schema: schema.sql\n  queries: queries.sql\n  gen:\n    go:\n      out: db\n"
	c, err := Parse([]byte(base))
	require.NoError(t, err)
	require.Empty(t, c.SQL[0].Gen.Go.BuildTags)
	c, err = Parse([]byte(base + "      build_tags: 'linux && !cgo'\n"))
	require.NoError(t, err)
	require.Equal(t, "linux && !cgo", c.SQL[0].Gen.Go.BuildTags)
	_, err = Parse([]byte(base + "      build_tags: 'linux &&'\n"))
	require.ErrorContains(t, err, "gen.go.build_tags")
}

func TestGoOverrideConfiguration(t *testing.T) {
	c, err := Parse([]byte(`version: "2"
sql:
- engine: ydb
  schema: schema.sql
  queries: queries.sql
  gen:
    go:
      out: generated
      overrides:
      - db_type: Utf8
        go_type: CustomerName
      - db_type: Utf8
        nullable: true
        go_type:
          import: example.com/domain
          package: domain
          type: Note
      - column: customers.id
        go_type: CustomerID
`))
	require.NoError(t, err)
	require.Equal(t, []GoOverride{
		{DBType: "Utf8", GoType: GoType{Type: "CustomerName"}},
		{DBType: "Utf8", Nullable: true, GoType: GoType{Import: "example.com/domain", Package: "domain", Type: "Note"}},
		{Column: "customers.id", GoType: GoType{Type: "CustomerID"}},
	}, c.SQL[0].Gen.Go.Overrides)
}

func TestGoOverrideConfigurationErrors(t *testing.T) {
	base := "version: '2'\nsql:\n- engine: ydb\n  schema: s.sql\n  queries: q.sql\n  gen:\n    go:\n      out: db\n      overrides:\n      - "
	for _, tc := range []struct{ entry, want string }{
		{"db_type: Utf8\n        column: users.name\n        go_type: Name", "exactly one"},
		{"go_type: Name", "exactly one"},
		{"db_type: Utf8", "go_type is required"},
		{"db_type: Utf8\n        go_type: 42", "go_type must be a string or mapping"},
		{"db_type: Utf8\n        go_type: [Name]", "go_type must be a string or mapping"},
		{"Name", "override must be a mapping"},
		{"db_type: Utf8\n        go_type: {type: Name, pointer: true}", "pointer"},
		{"db_type: Utf8\n        go_type: {type: Name, pointer: false}", "pointer"},
		{"db_type: Utf8\n        go_type: {type: Name, slice: false}", "slice"},
		{"db_type: Utf8\n        go_type: Name\n        unsigned: false", "unsigned"},
		{"db_type: Utf8\n        go_type: Name\n        go_struct_tag: ''", "go_struct_tag"},
		{"column: users.name\n        nullable: true\n        go_type: Name", "nullable applies only"},
		{"column: users.name\n        nullable: false\n        go_type: Name", "nullable applies only"},
		{"db_type: Utf8\n        go_type: {type: Name, unknown: true}", "unsupported go_type option"},
		{"db_type: Utf8\n        go_type: Name\n        unknown: true", "unknown override option"},
	} {
		_, err := Parse([]byte(base + tc.entry + "\n"))
		require.ErrorContains(t, err, tc.want)
	}
}

func TestRejectUnsupportedConfiguration(t *testing.T) {
	base := "version: '2'\nsql:\n- engine: ydb\n  schema: s.sql\n  queries: q.sql\n"
	for _, tc := range []struct{ name, input, want string }{
		{"unsupported version", strings.Replace(base, "version: '2'", "version: '1'", 1), `version must be "2"`},
		{"legacy packages", "version: '1'\npackages: []\n", "field packages"},
		{"plugin", base + "plugins: []\n", "migrate"},
		{"codegen", base + "  codegen: []\n", "migrate"},
		{"unknown", base + "  surprise: true\n", "field surprise"},
		{"option", base + "  gen:\n    go:\n      out: db\n      emit_prepared_queries: true\n", "field emit_prepared_queries"},
		{"unknown Haskell option", base + "  gen:\n    haskell:\n      out: hs\n      namespace: Db\n", "field namespace"},
		{"removed JavaScript target", base + "  gen:\n    javascript:\n      out: js\n", "field javascript"},
		{"ignored Python package", base + "  gen:\n    python:\n      out: py\n      package: ignored\n", "Python package directory is selected with out"},
		{"engine", strings.Replace(base, "ydb", "postgresql", 1), "engine must be ydb"},
		{"documents", base + "---\nversion: '2'\n", "exactly one"},
		{"empty path", strings.Replace(base, "s.sql", "''", 1), "non-empty path"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse([]byte(tc.input))
			require.ErrorContains(t, err, tc.want)
		})
	}
}

func TestFunctionSignatureConfiguration(t *testing.T) {
	c, err := Parse([]byte(`version: "2"
sql:
- engine: ydb
  schema: schema.sql
  queries: queries.sql
  analyzer:
    functions:
    - name: Acme::Score
      args:
      - {name: value, type: Utf8, auto_map: true}
      - {name: mode, type: Uint32, optional: true}
      returns: Double
`))
	require.NoError(t, err)
	require.Len(t, c.SQL, 1)
	require.Len(t, c.SQL[0].Analyzer.Functions, 1)
	got := c.SQL[0].Analyzer.Functions[0]
	require.Equal(t, "Acme::Score", got.Name)
	require.Equal(t, "Double", got.Returns)
	require.Len(t, got.Args, 2)
	require.Equal(t, "value", got.Args[0].Name)
	require.True(t, got.Args[0].AutoMap)
	require.True(t, got.Args[1].Optional)
}

func TestRejectInvalidFunctionSignatureConfiguration(t *testing.T) {
	base := "version: '2'\nsql:\n- engine: ydb\n  schema: s.sql\n  queries: q.sql\n  analyzer:\n    functions:\n"
	for _, tc := range []struct{ name, input, want string }{
		{"empty function name", "    - name: ''\n      args: [{type: Utf8}]\n      returns: Uint64\n", "function name"},
		{"invalid function name", "    - name: Acme::bad-name\n      args: [{type: Utf8}]\n      returns: Uint64\n", "function name"},
		{"empty argument type", "    - name: Acme::Hash\n      args: [{type: ''}]\n      returns: Uint64\n", "argument 1 type"},
		{"invalid argument name", "    - name: Acme::Hash\n      args: [{name: bad-name, type: Utf8}]\n      returns: Uint64\n", "argument 1 name"},
		{"duplicate argument name", "    - name: Acme::Hash\n      args: [{name: value, type: Utf8}, {name: value, type: Uint64}]\n      returns: Uint64\n", "duplicate argument name"},
		{"empty return type", "    - name: Acme::Hash\n      args: [{type: Utf8}]\n      returns: ''\n", "return type"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse([]byte(base + tc.input))
			require.ErrorContains(t, err, tc.want)
		})
	}
}

func TestAdditionalBuiltinTargets(t *testing.T) {
	base := "version: '2'\nsql:\n- engine: ydb\n  schema: s.sql\n  queries: q.sql\n  gen:\n"
	c, err := Parse([]byte(base + "    cpp:\n      out: cpp\n    csharp:\n      out: cs\n    java:\n      out: java\n    typescript:\n      out: js\n    rust:\n      out: rust\n    php:\n      out: php\n    haskell:\n      out: hs\n    ruby:\n      out: ruby\n    r:\n      out: r\n    erlang:\n      out: erl\n    elixir:\n      out: ex\n    lua:\n      out: lua\n    c:\n      out: c\n"))
	require.NoError(t, err)
	g := c.SQL[0].Gen
	require.Equal(t, "db", g.CPP.Namespace)
	require.Equal(t, "ydb", g.CPP.Runtime)
	require.Equal(t, "Db", g.CSharp.Namespace)
	require.Equal(t, "db", g.Java.Package)
	require.Equal(t, "ydb", g.Java.Runtime)
	require.Equal(t, "adonet", g.CSharp.Runtime)
	require.Equal(t, "ydb", g.TypeScript.Runtime)
	require.Equal(t, "ydb", g.Rust.Runtime)
	require.Equal(t, "ydb", g.PHP.Runtime)
	require.Equal(t, "Db", g.PHP.Namespace)
	require.Equal(t, "Queries", g.Haskell.Module)
	require.Equal(t, "odbc", g.Haskell.Runtime)
	require.Equal(t, "odbc", g.Ruby.Runtime)
	require.Equal(t, "odbc", g.R.Runtime)
	require.Equal(t, "odbc", g.Erlang.Runtime)
	require.Equal(t, "odbc", g.Elixir.Runtime)
	require.Equal(t, "odbc", g.Lua.Runtime)
	require.Equal(t, "odbc", g.C.Runtime)
	for _, runtime := range []string{"adonet", "dapper"} {
		_, err = Parse([]byte(base + "    csharp:\n      out: cs\n      runtime: " + runtime + "\n"))
		require.NoError(t, err, "C# %s", runtime)
	}
	for _, target := range []string{"typescript", "rust", "php", "haskell", "ruby", "r", "erlang", "elixir", "lua", "c"} {
		for _, options := range []string{"{}", "{out: output, runtime: imaginary}"} {
			_, err = Parse([]byte(base + "    " + target + ": " + options + "\n"))
			assert.Error(t, err, "accepted invalid %s options: %s", target, options)
		}
	}
	for _, runtime := range []string{"native", "ydb", "jdbc", "jooq"} {
		_, err = Parse([]byte(base + "    java:\n      out: java\n      runtime: " + runtime + "\n"))
		require.NoError(t, err, "Java %s", runtime)
	}
	for _, runtime := range []string{"spring", "hibernate"} {
		_, err = Parse([]byte(base + "    java:\n      out: java\n      runtime: " + runtime + "\n"))
		assert.Error(t, err, "accepted removed Java runtime %s", runtime)
	}
	for _, runtime := range []string{"native", "ydb", "userver"} {
		_, err = Parse([]byte(base + "    cpp:\n      out: cpp\n      runtime: " + runtime + "\n"))
		require.NoError(t, err, "C++ %s", runtime)
	}
	for _, options := range []string{
		"    cpp:\n      namespace: db\n",
		"    csharp:\n      namespace: Db\n",
		"    java:\n      package: db\n",
		"    cpp:\n      out: cpp\n      runtime: imaginary\n",
		"    java:\n      out: java\n      runtime: imaginary\n",
		"    csharp:\n      out: cs\n      runtime: native\n",
	} {
		_, err = Parse([]byte(base + options))
		assert.Error(t, err, "expected invalid options to fail: %s", options)
	}
}

func TestKotlinConfiguration(t *testing.T) {
	base := "version: '2'\nsql:\n- engine: ydb\n  schema: s.sql\n  queries: q.sql\n  gen:\n    kotlin:\n"
	for _, runtime := range []string{"", "native", "ydb", "jdbc", "exposed"} {
		t.Run("runtime_"+runtime, func(t *testing.T) {
			options := "      out: generated/kotlin\n"
			if runtime != "" {
				options += "      runtime: " + runtime + "\n      package: example.db\n"
			}
			c, err := Parse([]byte(base + options))
			require.NoError(t, err)
			g := c.SQL[0].Gen.Kotlin
			wantRuntime, wantPackage := runtime, "example.db"
			if runtime == "" || runtime == "native" {
				wantRuntime = "ydb"
			}
			if runtime == "" {
				wantPackage = "db"
			}
			require.Equal(t, "generated/kotlin", g.Out)
			require.Equal(t, wantPackage, g.Package)
			require.Equal(t, wantRuntime, g.Runtime)
		})
	}
	for _, tc := range []struct{ name, options, want string }{
		{"missing output", "      package: db\n", "gen.kotlin.out is required"},
		{"unsupported runtime", "      out: kt\n      runtime: spring\n", "unsupported kotlin runtime"},
		{"unknown option", "      out: kt\n      emit_async: true\n", "field emit_async"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse([]byte(base + tc.options))
			require.ErrorContains(t, err, tc.want)
		})
	}
}
