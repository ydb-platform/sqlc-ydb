package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/require"
	"github.com/ydb-platform/sqlc-ydb/internal/cli"
	"github.com/ydb-platform/sqlc-ydb/internal/config"
)

const (
	playgroundSchema = "CREATE TABLE authors (id Int64 NOT NULL, name Utf8 NOT NULL, PRIMARY KEY (id));\n"
	playgroundQuery  = "-- name: GetAuthor :one\nSELECT id, name FROM authors WHERE id = $id;\n-- name: ListAuthors :many\nSELECT id, name FROM authors;\n"
)

func post(t *testing.T, server http.Handler, path string, in any) *httptest.ResponseRecorder {
	t.Helper()
	data, err := json.Marshal(in)
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, req)
	return recorder
}

func TestGenerateEveryProfileMatchesCLI(t *testing.T) {
	server := handler("")
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/profiles", nil))
	require.Equal(t, http.StatusOK, recorder.Code)
	var profiles []profile
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &profiles))
	var want, got []string
	for _, g := range config.Generators() {
		for _, runtime := range g.Runtimes {
			want = append(want, g.Language+"/"+runtime)
		}
	}
	for _, p := range profiles {
		got = append(got, p.Language+"/"+p.Runtime)
	}
	require.ElementsMatch(t, want, got)
	require.Contains(t, got, "c/odbc")

	for _, profile := range profiles {
		t.Run(profile.Language+"/"+profile.Runtime, func(t *testing.T) {
			in := input{Schema: playgroundSchema, Query: playgroundQuery, Config: profile.Config}
			recorder := post(t, server, "/generate", in)
			require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
			var got []file
			require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &got))
			require.NotEmpty(t, got)
			require.ElementsMatch(t, generateCLI(t, in), got)
		})
	}
}

func generateCLI(t *testing.T, in input) []file {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "schema.sql"), []byte(in.Schema), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "query.sql"), []byte(in.Query), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "sqlc.yaml"), []byte(in.Config), 0600))
	var stdout, stderr bytes.Buffer
	require.Zero(t, cli.Run([]string{"generate", "-f", filepath.Join(dir, "sqlc.yaml")}, &stdout, &stderr), stderr.String())
	var expected []file
	err := filepath.WalkDir(filepath.Join(dir, "db"), func(path string, entry os.DirEntry, err error) error {
		require.NoError(t, err)
		if !entry.IsDir() {
			name, err := filepath.Rel(dir, path)
			require.NoError(t, err)
			data, err := os.ReadFile(path)
			require.NoError(t, err)
			expected = append(expected, file{filepath.ToSlash(name), string(data)})
		}
		return nil
	})
	require.NoError(t, err)
	return expected
}

func TestGenerateMultipleTargets(t *testing.T) {
	in := input{
		Schema: playgroundSchema + "-- +goose Down\nDROP TABLE authors;",
		Query:  playgroundQuery,
		Config: `version: "2"
sql:
  - engine: ydb
    schema: schema.sql
    queries: query.sql
    gen:
      go: {out: db, emit_interface: true}
      python: {out: py, emit_async_querier: true}
`,
	}
	recorder := post(t, handler(""), "/generate", in)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var files []file
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &files))
	output := map[string]string{}
	for _, f := range files {
		output[f.Name] = f.Contents
	}
	require.Contains(t, output["db/models.go"], "type Querier interface")
	require.Contains(t, output["py/queries.py"], "class AsyncQuerier")
}

func TestGenerateRejectsInvalidRequests(t *testing.T) {
	server := handler("")
	const valid = `version: "2"
sql:
  - engine: ydb
    schema: schema.sql
    queries: query.sql
    gen:
      go: {out: db}
`
	for _, tc := range []struct {
		name, query, config, want string
	}{
		{"config", playgroundQuery, "version: [", "sqlc.yaml"},
		{"sql", "-- name: Broken :one\nSELECT * FROM missing;", valid, "missing"},
		{"unsupported command", "-- name: Remove :execrows\nDELETE FROM authors;", valid, "Go generation: Remove: :execrows"},
		{"schema path", playgroundQuery, strings.Replace(valid, "schema.sql", "../schema.sql", 1), "schema: schema.sql"},
		{"database", playgroundQuery, valid + "    database: {uri: 'grpc://localhost:2136/db'}", "offline"},
		{"output path", playgroundQuery, strings.Replace(valid, "out: db", "out: ../db", 1), "relative output"},
		{"input as directory", playgroundQuery, strings.Replace(valid, "out: db", "out: schema.sql/generated", 1), "schema.sql"},
		{"config as directory", playgroundQuery, strings.Replace(valid, "out: db", "out: sqlc.yaml, package: db", 1), "sqlc.yaml"},
		{"file as directory", playgroundQuery, valid + "      python: {out: db/models.go/nested}\n", "output path conflict"},
		{"directory as file", playgroundQuery, strings.Replace(valid, "out: db", "out: py/models.py/sub", 1) + "      python: {out: py}\n", "output path conflict"},
		{"Windows path", playgroundQuery, strings.Replace(valid, "out: db", `out: 'C:\app\src', package: db`, 1), "relative output"},
		{"extra query set", playgroundQuery, valid + strings.TrimPrefix(valid, "version: \"2\"\nsql:\n"), "one SQL query set"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := post(t, server, "/generate", input{Schema: playgroundSchema, Query: tc.query, Config: tc.config})
			require.Equal(t, http.StatusBadRequest, recorder.Code, recorder.Body.String())
			require.Contains(t, recorder.Body.String(), tc.want)
		})
	}
}

func TestPlaygroundHTTP(t *testing.T) {
	server := handler("")
	for _, path := range []string{"/", "/style.css", "/playground.js", "/config.js"} {
		recorder := httptest.NewRecorder()
		server.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		require.Equal(t, http.StatusOK, recorder.Code, path)
		require.NotEmpty(t, recorder.Body.String())
	}
	for _, tc := range []struct {
		method, contentType string
		status              int
	}{
		{http.MethodPut, "application/json", http.StatusMethodNotAllowed},
		{http.MethodPost, "text/plain", http.StatusUnsupportedMediaType},
		{http.MethodPost, "application/json", http.StatusBadRequest},
	} {
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, "/generate", strings.NewReader("{"))
		req.Header.Set("Content-Type", tc.contentType)
		server.ServeHTTP(recorder, req)
		require.Equal(t, tc.status, recorder.Code)
	}
	recorder := post(t, server, "/generate", input{Query: strings.Repeat("x", 256<<10)})
	require.Equal(t, http.StatusRequestEntityTooLarge, recorder.Code)
}

func TestEditConfigInterruptedUpload(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/config", iotest.ErrReader(io.ErrUnexpectedEOF))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler("").ServeHTTP(recorder, req)
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Contains(t, recorder.Body.String(), io.ErrUnexpectedEOF.Error())
}
