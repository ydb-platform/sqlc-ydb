package main

import (
	"context"
	"errors"
	"fmt"
	"go/token"
	"net/http"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/ydb-platform/sqlc-ydb/internal/analyzer"
	"github.com/ydb-platform/sqlc-ydb/internal/cli"
	"github.com/ydb-platform/sqlc-ydb/internal/config"
	"github.com/ydb-platform/sqlc-ydb/internal/model"
)

type yqlInput struct {
	Query     string `json:"query" jsonschema:"Plain YQL for one helper. Include DECLARE when parameter types are ambiguous. Do not add sqlc annotations."`
	Language  string `json:"language" jsonschema:"Target language, for example go or python."`
	Runtime   string `json:"runtime,omitempty" jsonschema:"SDK or framework for this language. Omit for the sqlc-ydb init default."`
	Schema    string `json:"schema,omitempty" jsonschema:"YQL CREATE TABLE statements for referenced tables. Overrides the server schema. Unnecessary for tableless queries."`
	Name      string `json:"name,omitempty" jsonschema:"Helper identifier, for example GetAuthor. Defaults to RunQuery."`
	SingleRow bool   `json:"single_row,omitempty" jsonschema:"Request a single row instead of a collection for a row-returning query. Does not add LIMIT."`
}

type generated struct {
	Files  []file `json:"files" jsonschema:"Generated source files with relative names and complete contents."`
	Query  string `json:"query,omitempty" jsonschema:"Annotated query.sql created from plain YQL."`
	Config string `json:"config,omitempty" jsonschema:"sqlc.yaml selected for plain YQL."`
}

func mcpHandler(schema string) http.Handler {
	server := mcp.NewServer(&mcp.Implementation{Name: "sqlc-ydb", Version: cli.Version}, nil)
	offline := &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: new(false), DestructiveHint: new(false)}
	mcp.AddTool(server, &mcp.Tool{
		Name:        "sqlc_ydb_generate",
		Description: "Generate files offline from all three playground inputs, including multiple targets. For plain YQL use sqlc_ydb_generate_from_yql.",
		Annotations: offline,
	}, func(_ context.Context, _ *mcp.CallToolRequest, in input) (*mcp.CallToolResult, generated, error) {
		files, err := in.generate()
		return nil, generated{Files: files}, err
	})

	var targets []string
	for _, g := range config.Generators() {
		targets = append(targets, fmt.Sprintf("%s (%s, default %s)", g.Language, strings.Join(g.Runtimes, ", "), g.DefaultRuntime))
	}
	mcp.AddTool(server, &mcp.Tool{
		Name:        "sqlc_ydb_generate_from_yql",
		Description: "Generate a typed YDB helper from plain YQL and a language. Returns source files, annotated query and config without executing YQL. Supported languages and runtimes: " + strings.Join(targets, "; "),
		Annotations: offline,
	}, func(_ context.Context, _ *mcp.CallToolRequest, in yqlInput) (*mcp.CallToolResult, generated, error) {
		if in.Schema == "" {
			in.Schema = schema
		}
		out, err := in.generate()
		return nil, out, err
	})
	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, MaxRequestBodyBytes: maxRequestBytes})
}

func (in yqlInput) generate() (generated, error) {
	if in.Language == "" {
		return generated{}, errors.New("specify a target language")
	}
	yaml, err := preset(in.Language, in.Runtime)
	if err != nil {
		return generated{}, err
	}
	if in.Name == "" {
		in.Name = "RunQuery"
	}
	if !token.IsIdentifier(in.Name) || in.Name == "_" {
		return generated{}, errors.New("name must be a helper identifier such as GetAuthor")
	}
	command, err := analyzer.InferCommand(model.Source{Name: "query.sql", Text: in.Query})
	if err != nil {
		return generated{}, err
	}
	if in.SingleRow {
		if command != model.Many {
			return generated{}, errors.New("single_row requires exactly one result set")
		}
		command = model.One
	}
	query := fmt.Sprintf("-- name: %s %s\n%s", in.Name, command, in.Query)
	files, err := (input{Schema: in.Schema, Query: query, Config: yaml}).generate()
	if err != nil {
		if in.Schema == "" {
			return generated{}, fmt.Errorf("%w\nFor table queries, supply the CREATE TABLE statements in schema", err)
		}
		return generated{}, err
	}
	return generated{Files: files, Query: query, Config: yaml}, nil
}
