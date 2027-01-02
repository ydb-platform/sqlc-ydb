package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/ydb-platform/sqlc-ydb/internal/config"
)

func TestEditConfigCatalogProfiles(t *testing.T) {
	server := handler("")
	for _, generator := range config.Generators() {
		for _, runtime := range generator.Runtimes {
			t.Run(generator.Language+"/"+runtime, func(t *testing.T) {
				profiles, err := config.InitProfiles(generator.Language, runtime)
				require.NoError(t, err)
				data, err := config.InitYAML(profiles)
				require.NoError(t, err)

				recorder := post(t, server, "/api/config", configEdit{Config: string(data)})
				require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
				var targets []target
				require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &targets))
				require.Len(t, targets, 1)
				got := targets[0]
				require.Equal(t, generator.Language, got.Language)
				require.Equal(t, generator.Options, got.Options)
				require.Equal(t, runtime, got.Values[generator.RuntimeKey])
				for _, option := range generator.Options {
					require.Contains(t, got.Values, option.Name)
				}
			})
		}
	}
}

func TestVisualConfigUsesGeneratorTypes(t *testing.T) {
	const input = `version: "2"
sql:
  - engine: ydb
    schema: schema.sql
    queries: query.sql
    gen:
      go:
        out: 2027-01-02
        package: data
        emit_interface: yes
        rename: {1: First}
        overrides:
          - {db_type: Utf8, go_type: string, nullable: on}
`
	recorder := post(t, handler(""), "/api/config", configEdit{Config: input})
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var targets []target
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &targets))
	require.Len(t, targets, 1)
	values := targets[0].Values
	require.Equal(t, "2027-01-02", values["out"])
	require.Equal(t, true, values["emit_interface"])
	require.Equal(t, map[string]any{"1": "First"}, values["rename"])
	require.Equal(t, true, values["overrides"].([]any)[0].(map[string]any)["nullable"])
}

func TestEditConfigPreservesYAMLAndAppliesChanges(t *testing.T) {
	const input = `version: "2"
sql: # root comment
  - engine: ydb
    schema: schema.sql
    queries: query.sql
    analyzer:
      parameters:
        GetAuthor:
          id: Int64 # analyzer comment
    gen:
      go:
        out: db # output comment
        emit_interface: false # option comment
      python:
        out: py
`
	recorder := post(t, handler(""), "/api/config", configEdit{
		Config: input,
		Changes: map[string]map[string]any{
			"go": {
				"emit_interface":        true,
				"build_tags":            "integration",
				"json_tags_case_style":  "snake",
				"query_parameter_limit": 0,
				"rename":                map[string]any{"author_id": "AuthorID"},
				"overrides":             []any{map[string]any{"db_type": "Utf8", "go_type": "string"}},
			},
			"python": {"emit_async_querier": true},
		},
	})
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var output string
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &output))
	for _, comment := range []string{"# root comment", "# analyzer comment", "# output comment", "# option comment"} {
		require.Contains(t, output, comment)
	}
	c, err := config.Parse([]byte(output))
	require.NoError(t, err)
	sql := c.SQL[0]
	require.Equal(t, "Int64", sql.Analyzer.Parameters["GetAuthor"]["id"])
	g := sql.Gen.Go
	require.True(t, g.EmitInterface)
	require.Equal(t, "integration", g.BuildTags)
	require.Equal(t, "snake", g.JSONTagsCaseStyle)
	require.EqualValues(t, 0, *g.QueryParameterLimit)
	require.Equal(t, "AuthorID", g.Rename["author_id"])
	require.Len(t, g.Overrides, 1)
	require.Equal(t, "string", g.Overrides[0].GoType.Type)
	require.True(t, sql.Gen.Python.EmitAsyncQuerier)
}

func TestCommentedCollectionsStayInYAML(t *testing.T) {
	const input = `version: "2"
sql:
  - engine: ydb
    schema: schema.sql
    queries: query.sql
    gen:
      go:
        out: db
        rename:
          id: AuthorID # keep the public name
        overrides:
          - db_type: Utf8
            go_type: string # keep the binding
`
	server := handler("")
	edit := configEdit{Config: input, Changes: map[string]map[string]any{"go": {"rename": map[string]string{"id": "NewID"}}}}
	recorder := post(t, server, "/api/config", edit)
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Contains(t, recorder.Body.String(), "use YAML mode")

	recorder = post(t, server, "/api/config", configEdit{Config: input})
	require.Equal(t, http.StatusOK, recorder.Code)
	var targets []target
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &targets))
	require.Len(t, targets, 1)
	require.ElementsMatch(t, []string{"rename", "overrides"}, targets[0].YAMLOnly)

	edit.Changes["go"] = map[string]any{"out": "client"}
	recorder = post(t, server, "/api/config", edit)
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Body.String(), "out: client")
	require.Contains(t, recorder.Body.String(), "id: AuthorID # keep the public name")
	require.Contains(t, recorder.Body.String(), "go_type: string # keep the binding")
}

func TestEditConfigErrors(t *testing.T) {
	const querySet = `  - engine: ydb
    schema: schema.sql
    queries: query.sql
    gen:
      go: {out: db}
`
	const valid = "version: \"2\"\nsql:\n" + querySet
	linked := strings.Replace(valid, "{out: db}", "{out: db, rename: {id: &id MyID}, overrides: [{db_type: Int32, go_type: *id}]}", 1)
	server := handler("")
	for _, tc := range []struct {
		edit configEdit
		want string
	}{
		{configEdit{Config: "version: ["}, "yaml:"},
		{configEdit{Config: "version: \"2\"\nsql: []"}, "no SQL query sets"},
		{configEdit{Config: valid + querySet}, "one SQL query set"},
		{configEdit{Config: "version: \"2\"\n<<:\n  sql:\n" + querySet}, "use YAML mode"},
		{configEdit{Config: strings.Replace(valid, "go: {out: db}", "{}", 1)}, "add a generator"},
		{configEdit{Config: strings.Replace(valid, "{out: db}", "null", 1)}, "use YAML mode to edit gen.go"},
		{configEdit{Config: strings.Replace(valid, "{out: db}", "{}", 1)}, "gen.go.out is required"},
		{configEdit{Config: valid + "      python: {}\n"}, "gen.python.out is required"},
		{configEdit{Config: linked}, "use YAML mode"},
		{configEdit{Config: linked, Changes: map[string]map[string]any{"go": {"rename": map[string]string{"id": "OtherName"}}}}, "use YAML mode"},
		{configEdit{Config: valid, Changes: map[string]map[string]any{"go": {"runtime": "ydb"}}}, "gen.go.runtime"},
		{configEdit{Config: valid, Changes: map[string]map[string]any{"python": {"out": "py"}}}, "no generator configured for python"},
	} {
		recorder := post(t, server, "/api/config", tc.edit)
		require.Equal(t, http.StatusBadRequest, recorder.Code, tc.edit.Config)
		require.Contains(t, recorder.Body.String(), "sqlc.yaml: ")
		require.Contains(t, recorder.Body.String(), tc.want)
	}
}
