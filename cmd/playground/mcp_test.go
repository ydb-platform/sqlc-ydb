package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
	"github.com/ydb-platform/sqlc-ydb/internal/config"
)

const (
	fromYQL   = "sqlc_ydb_generate_from_yql"
	fromFiles = "sqlc_ydb_generate"
)

func connectPlayground(t *testing.T, h http.Handler) *mcp.ClientSession {
	t.Helper()
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	client := mcp.NewClient(&mcp.Implementation{Name: "playground-test", Version: "test"}, nil)
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: server.URL + "/mcp"}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, session.Close()) })
	return session
}

func callTool(t *testing.T, session *mcp.ClientSession, name string, args any) generated {
	t.Helper()
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	require.NoError(t, err)
	require.Len(t, result.Content, 1)
	text := result.Content[0].(*mcp.TextContent).Text
	require.False(t, result.IsError, text)
	data, err := json.Marshal(result.StructuredContent)
	require.NoError(t, err)
	require.JSONEq(t, text, string(data))
	var out generated
	require.NoError(t, json.Unmarshal(data, &out))
	require.NotEmpty(t, out.Files)
	return out
}

func TestMCPGenerate(t *testing.T) {
	session := connectPlayground(t, handler(playgroundSchema))
	listed, err := session.ListTools(t.Context(), nil)
	require.NoError(t, err)
	var names []string
	for _, tool := range listed.Tools {
		names = append(names, tool.Name)
		if tool.Name == fromYQL {
			require.Contains(t, tool.Description, "c (odbc, default odbc)")
		}
		require.True(t, tool.Annotations.ReadOnlyHint)
		require.NotNil(t, tool.OutputSchema)
	}
	require.ElementsMatch(t, []string{fromFiles, fromYQL}, names)

	const query = "SELECT id, name FROM authors WHERE id = $id;"
	for _, g := range config.Generators() {
		for _, runtime := range g.Runtimes {
			t.Run(g.Language+"/"+runtime, func(t *testing.T) {
				quick := callTool(t, session, fromYQL, yqlInput{
					Language: g.Language, Runtime: runtime, Name: "GetAuthor", Query: query, SingleRow: true,
				})
				require.Equal(t, "-- name: GetAuthor :one\n"+query, quick.Query)
				yaml, err := preset(g.Language, runtime)
				require.NoError(t, err)
				require.Equal(t, yaml, quick.Config)
				in := input{Schema: playgroundSchema, Query: quick.Query, Config: quick.Config}
				require.ElementsMatch(t, generateCLI(t, in), quick.Files)
				require.Equal(t, quick.Files, callTool(t, session, fromFiles, in).Files)
			})
		}
	}
}

func TestMCPPlainYQL(t *testing.T) {
	server, err := newServer("127.0.0.1:0", "")
	require.NoError(t, err)
	session := connectPlayground(t, server.Handler)
	out := callTool(t, session, fromYQL, yqlInput{Language: "go", Query: "SELECT 1 AS value;"})
	require.Equal(t, "-- name: RunQuery :many\nSELECT 1 AS value;", out.Query)
	require.Contains(t, out.Config, "sql_package: database/sql")
	out = callTool(t, session, fromYQL, yqlInput{Language: "c", Query: "SELECT 1 AS value;"})
	require.Contains(t, out.Config, "runtime: odbc")
	require.Equal(t, "db/queries.h", out.Files[0].Name)
	const query = "DELETE FROM authors WHERE id = $id;"
	in := yqlInput{Language: "python", Query: query}
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: fromYQL, Arguments: in})
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Contains(t, result.Content[0].(*mcp.TextContent).Text, "schema")
	in.Schema = playgroundSchema
	out = callTool(t, session, fromYQL, in)
	require.Equal(t, "-- name: RunQuery :exec\n"+query, out.Query)
}

func TestMCPStartupSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "schema.sql")
	_, err := newServer("127.0.0.1:0", path)
	require.ErrorIs(t, err, os.ErrNotExist)

	require.NoError(t, os.WriteFile(path, []byte(playgroundSchema), 0600))
	server, err := newServer("127.0.0.1:0", path)
	require.NoError(t, err)
	require.NoError(t, os.Remove(path))
	session := connectPlayground(t, server.Handler)
	in := yqlInput{Language: "go", Query: "SELECT name FROM authors;"}
	out := callTool(t, session, fromYQL, in)
	require.Equal(t, "-- name: RunQuery :many\n"+in.Query, out.Query)

	in.Schema = "CREATE TABLE books (id Int64 NOT NULL, PRIMARY KEY (id));"
	in.Query = "SELECT id FROM books;"
	callTool(t, session, fromYQL, in)
}

func TestMCPMixedScript(t *testing.T) {
	session := connectPlayground(t, handler(playgroundSchema))
	const query = "DECLARE $id AS Int64; DELETE FROM authors WHERE id = $id; SELECT name FROM authors;"
	out := callTool(t, session, fromYQL, yqlInput{Language: "go", Query: query})
	require.Equal(t, "-- name: RunQuery :many\n"+query, out.Query)
	full := callTool(t, session, fromFiles, input{Schema: playgroundSchema, Query: out.Query, Config: out.Config})
	require.Equal(t, full.Files, out.Files)
}

func TestMCPRejectsInvalidInputs(t *testing.T) {
	session := connectPlayground(t, handler(playgroundSchema))
	yaml, err := preset("go", "ydb")
	require.NoError(t, err)
	for _, tc := range []struct {
		tool string
		args any
		want string
	}{
		{fromFiles, input{Schema: playgroundSchema, Query: playgroundQuery, Config: strings.Replace(yaml, "    gen:", "    database: {uri: 'grpc://localhost:2136/db'}\n    gen:", 1)}, "offline"},
		{fromYQL, map[string]string{"query": "SELECT 1;"}, "language"},
		{fromYQL, yqlInput{Query: "SELECT 1;"}, "specify a target language"},
		{fromYQL, yqlInput{Language: "go", Query: "-- name: Existing :one\nSELECT 1;"}, "expected plain YQL"},
		{fromYQL, yqlInput{Language: "go", Runtime: "jdbc", Query: "SELECT 1;"}, "jdbc"},
		{fromYQL, yqlInput{Language: "go", Name: "Bad\nSELECT 1;", Query: "SELECT 2;"}, "identifier"},
		{fromYQL, yqlInput{Language: "go", Query: "DELETE FROM authors;", SingleRow: true}, "single_row"},
		{fromYQL, yqlInput{Language: "go", Query: "UPSERT INTO authors (id, name) VALUES ($id, $name, $bio);"}, "VALUES has 3 expressions for 2 target columns"},
		{fromYQL, yqlInput{Language: "go", Query: "UPDATE authors SET title = $title;"}, `unknown column "title"`},
		{fromYQL, yqlInput{Language: "go", Query: "DELETE FROM authors RETURNING title;"}, `unknown RETURNING column "title"`},
		{fromYQL, yqlInput{Language: "go", Query: "SELECT $id AS id;"}, "DECLARE"},
		{fromYQL, yqlInput{Language: "go", Query: "SELECT * FROM authors;", Schema: "CREATE TABLE books (id Int64, PRIMARY KEY (id));"}, "unknown table"},
	} {
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
		require.NoError(t, err)
		require.True(t, result.IsError, tc.want)
		require.Nil(t, result.StructuredContent)
		require.Contains(t, result.Content[0].(*mcp.TextContent).Text, tc.want)
	}
}

func TestMCPRequestLimit(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(strings.Repeat("x", maxRequestBytes+1)))
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler("").ServeHTTP(recorder, req)
	require.Equal(t, http.StatusRequestEntityTooLarge, recorder.Code)
}
