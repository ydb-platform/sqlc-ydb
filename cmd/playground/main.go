// Command playground serves the offline sqlc-ydb editor and MCP tools.
package main

import (
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ydb-platform/sqlc-ydb/internal/cli"
	"github.com/ydb-platform/sqlc-ydb/internal/config"
	"github.com/ydb-platform/sqlc-ydb/internal/model"
	"github.com/ydb-platform/sqlc-ydb/internal/source"
)

const maxRequestBytes = 256 << 10

//go:embed web
var web embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	schemaPath := flag.String("mcp-schema", "", "YQL schema file to load at startup for plain YQL MCP calls")
	flag.Parse()
	server, err := newServer(*addr, *schemaPath)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("sqlc-ydb playground at http://%s", server.Addr)
	log.Fatal(server.ListenAndServe())
}

func newServer(addr, schemaPath string) (*http.Server, error) {
	var schema string
	if schemaPath != "" {
		data, err := os.ReadFile(schemaPath)
		if err != nil {
			return nil, err
		}
		schema = string(data)
	}
	return &http.Server{
		Addr:         addr,
		Handler:      handler(schema),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  time.Minute,
	}, nil
}

type profile struct {
	Language string `json:"language"`
	Runtime  string `json:"runtime"`
	Config   string `json:"config"`
}

func preset(language, runtime string) (string, error) {
	profiles, err := config.InitProfiles(language, runtime)
	if err != nil {
		return "", err
	}
	data, err := config.InitYAML(profiles)
	return string(data), err
}

func handler(mcpSchema string) http.Handler {
	var profiles []profile
	for _, g := range config.Generators() {
		for _, runtime := range g.Runtimes {
			yaml, err := preset(g.Language, runtime)
			if err != nil {
				panic(err)
			}
			profiles = append(profiles, profile{g.Language, runtime, yaml})
		}
	}
	assets, err := fs.Sub(web, "web")
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mcp := mcpHandler(mcpSchema)
	mux.Handle("GET /mcp", mcp)
	mux.Handle("POST /mcp", mcp)
	mux.Handle("GET /", http.FileServerFS(assets))
	mux.HandleFunc("GET /api/profiles", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(profiles)
	})
	mux.HandleFunc("POST /api/config", editConfig)
	mux.HandleFunc("POST /generate", generate)
	return http.NewCrossOriginProtection().Handler(mux)
}

type input struct {
	Schema string `json:"schema" jsonschema:"Contents of schema.sql (YQL DDL). Use an empty string for tableless queries."`
	Query  string `json:"query" jsonschema:"Contents of query.sql including -- name: annotations for each query."`
	Config string `json:"config" jsonschema:"Contents of sqlc.yaml v2 with one YDB SQL set using schema.sql and query.sql. Use relative output paths and no database settings."`
}

type file struct {
	Name     string `json:"name"`
	Contents string `json:"contents"`
}

func readRequest(w http.ResponseWriter, r *http.Request, dst any) bool {
	if mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mediaType != "application/json" {
		http.Error(w, "Expected application/json", http.StatusUnsupportedMediaType)
		return false
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "Playground input exceeds 256 KiB", http.StatusRequestEntityTooLarge)
			return false
		}
		http.Error(w, err.Error(), http.StatusBadRequest)
		return false
	}
	if err := json.Unmarshal(body, dst); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return false
	}
	return true
}

func generate(w http.ResponseWriter, r *http.Request) {
	var in input
	if !readRequest(w, r, &in) {
		return
	}
	files, err := in.generate()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(files)
}

func (in input) generate() ([]file, error) {
	c, err := config.Parse([]byte(in.Config))
	if err != nil {
		return nil, fmt.Errorf("sqlc.yaml: %w", err)
	}
	if len(c.SQL) != 1 {
		return nil, errors.New("playground requires one SQL query set; put multiple generators under gen")
	}
	s := c.SQL[0]
	if s.Database != nil || s.DatabaseEnabled() {
		return nil, errors.New("playground runs offline; remove database settings from sqlc.yaml")
	}
	if !slices.Equal(s.Schema, config.Paths{"schema.sql"}) || !slices.Equal(s.Queries, config.Paths{"query.sql"}) {
		return nil, errors.New("playground requires schema: schema.sql and queries: query.sql")
	}
	schemas := []model.Source{{Name: "schema.sql", Text: source.UpMigration(in.Schema)}}
	queries := []model.Source{{Name: "query.sql", Text: in.Query}}
	files, err := cli.GenerateOffline(s, schemas, queries)
	if err != nil {
		return nil, err
	}
	out := make([]file, 0, len(files))
	for _, f := range files {
		name := filepath.ToSlash(f.Name)
		if !filepath.IsLocal(f.Name) || strings.ContainsAny(name, "\\:\x00") {
			return nil, fmt.Errorf("playground requires portable relative output paths, got %q", name)
		}
		root, _, _ := strings.Cut(name, "/")
		if root == "schema.sql" || root == "query.sql" || root == "sqlc.yaml" {
			return nil, fmt.Errorf("output path %q conflicts with input file %s", name, root)
		}
		out = append(out, file{name, string(f.Content)})
	}
	return out, nil
}
