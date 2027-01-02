# sqlc-ydb

[![License](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](LICENSE) 
[![Release](https://img.shields.io/github/v/release/ydb-platform/sqlc-ydb.svg?style=flat-square)](https://github.com/ydb-platform/sqlc-ydb/releases) 
[![PkgGoDev](https://pkg.go.dev/badge/github.com/ydb-platform/sqlc-ydb/cmd/sqlc-ydb)](https://pkg.go.dev/github.com/ydb-platform/sqlc-ydb/cmd/sqlc-ydb) 
[![CI](https://github.com/ydb-platform/sqlc-ydb/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/ydb-platform/sqlc-ydb/actions/workflows/ci.yml) 
[![lint](https://github.com/ydb-platform/sqlc-ydb/actions/workflows/lint.yml/badge.svg?branch=main)](https://github.com/ydb-platform/sqlc-ydb/actions/workflows/lint.yml) 
[![codecov](https://codecov.io/gh/ydb-platform/sqlc-ydb/branch/main/graph/badge.svg?precision=2)](https://app.codecov.io/gh/ydb-platform/sqlc-ydb) 
![Code lines](https://sloc.xyz/github/ydb-platform/sqlc-ydb/?category=code) 
[![View examples](https://img.shields.io/badge/learn-examples-brightgreen.svg)](examples/README.md) 
[![Telegram](https://img.shields.io/badge/chat-on%20Telegram-2ba2d9.svg)](https://t.me/ydb_en) 
[![WebSite](https://img.shields.io/badge/website-ydb.tech-blue.svg)](https://ydb.tech) [![PRs Welcome](https://img.shields.io/badge/PRs-welcome-brightgreen.svg)](CONTRIBUTING.md)

Inspired by [sqlc](https://github.com/sqlc-dev/sqlc), sqlc-ydb brings its SQL-first, typed query workflow to YDB as an independent implementation. Read [the project history](docs/history.md) for the upstream YDB proposals, engine-plugin discussions, and the decision to build a standalone tool.

Generate typed query code from YQL for YDB in Go, Python, C++, C#, Java, Kotlin, TypeScript, Rust, PHP, Haskell, Ruby, R, Erlang, Elixir, Lua and C. One executable contains the parser, semantic analyzer and generators. Generation works offline and does not require a running YDB, Python, or any separately installed codegen plugin.

Supported YQL and configuration options are listed in the [compatibility contract](docs/compatibility.md). See the [changelog](CHANGELOG.md) and [GitHub Releases](https://github.com/ydb-platform/sqlc-ydb/releases) for release status. Installation and artifact verification are described in [installation](docs/installation.md).

## Install

Linux and macOS:

```sh
curl -fsSL https://raw.githubusercontent.com/ydb-platform/sqlc-ydb/main/install.sh | bash
```

See [installation](docs/installation.md) for pinned versions, release candidates, Windows downloads and PATH setup.

Run `sqlc-ydb version` to check for a newer release and `sqlc-ydb version --upgrade` to update the installed executable in place. Automatic in-place upgrades are supported on Linux and macOS. On Windows, `version --upgrade` prints manual upgrade instructions.

## Feature parity with sqlc

The core `generate`, `compile`, `diff`, `verify`, `vet`, `init` and `version` workflow is supported. Configuration is a subset of sqlc v2; queries use YQL parameters and `:one`, `:many`, or `:exec` annotations. [Database-assisted analysis](docs/database-analysis.md) optionally reads live table metadata and checks queries with YDB. [`verify`](docs/schema-verification.md) checks released queries against a proposed schema, and [`vet`](docs/vet.md) checks selected CEL rules and YDB query plans. Other database engines, external plugins and cloud workflows are not supported.

See the [first-release summary](CHANGELOG.md) for the comparison and known limitations, and the [compatibility contract](docs/compatibility.md) for the exact CLI, option and YQL coverage.

## Supported targets

| Language | Framework | Single Query | Multiple Queries in One Transaction |
| --- | --- | --- | --- |
| Go | YDB Query SDK | [Test](tests/examples/go/authors/smoke_test.go#L18) | [Test](tests/examples/go/authors/smoke_test.go#L94) |
| Go | database/sql | [Test](tests/examples/go/authors/smoke_test.go#L45) | [Test](tests/examples/go/authors/smoke_test.go#L120) |
| Python | YDB Query SDK (sync) | [Test](examples/authors/python/smoke.py#L125) | [Test](examples/authors/python/smoke.py#L46) |
| Python | YDB Query SDK (async) | [Test](examples/authors/python/smoke.py#L62) | [Test](examples/authors/python/smoke.py#L71) |
| Python | DB-API | [Test](examples/authors/python/smoke.py#L134) | [Test](examples/authors/python/smoke.py#L138) |
| Python | SQLAlchemy | [Test](examples/authors/python/smoke.py#L148) | [Test](examples/authors/python/smoke.py#L152) |
| C++ | YDB Query SDK | [Test](examples/authors/cpp/native/main.cpp#L100) | [Test](examples/authors/cpp/native/main.cpp#L116) |
| C++ | userver | [Test](examples/authors/cpp/userver/smoke_handler.cpp#L60) | [Test](examples/authors/cpp/userver/smoke_handler.cpp#L80) |
| C# | ADO.NET | [Test](examples/authors/csharp/adonet/Smoke.cs#L14) | [Test](examples/authors/csharp/adonet/Smoke.cs#L34) |
| C# | Dapper | [Test](tests/examples/csharp/Program.cs#L220) | [Test](tests/examples/csharp/Program.cs#L240) |
| Java | YDB Query SDK | [Test](examples/authors/java/native/src/test/java/authors/nativeapi/Smoke.java#L42) | [Test](examples/authors/java/native/src/test/java/authors/nativeapi/Smoke.java#L31) |
| Java | JDBC | [Test](examples/authors/java/jdbc/src/test/java/authors/jdbc/Smoke.java#L39) | [Test](examples/authors/java/jdbc/src/test/java/authors/jdbc/Smoke.java#L27) |
| Java | jOOQ | [Test](tests/examples/java/jooq/src/test/java/LiveTest.java#L73) | [Test](tests/examples/java/jooq/src/test/java/LiveTest.java#L84) |
| Kotlin | YDB Query SDK | [Test](examples/authors/kotlin/src/test/kotlin/authors/smoke/Smoke.kt#L37) | [Test](examples/authors/kotlin/src/test/kotlin/authors/smoke/Smoke.kt#L63) |
| Kotlin | JDBC | [Test](examples/authors/kotlin/src/test/kotlin/authors/smoke/Smoke.kt#L94) | [Test](examples/authors/kotlin/src/test/kotlin/authors/smoke/Smoke.kt#L95) |
| Kotlin | Exposed | [Test](examples/authors/kotlin/src/test/kotlin/authors/smoke/Smoke.kt#L122) | [Test](examples/authors/kotlin/src/test/kotlin/authors/smoke/Smoke.kt#L129) |
| TypeScript | YDB Query SDK | [Test](tests/examples/typescript/smoke.mjs#L34) | [Test](tests/examples/typescript/smoke.mjs#L48) |
| Rust | YDB Query SDK | [Test](tests/examples/rust/tests/live_smoke.rs#L77) | [Test](tests/examples/rust/tests/live_smoke.rs#L94) |
| PHP | YDB SDK | [Test](tests/examples/php/live.php#L63) | [Test](tests/examples/php/live.php#L86) |
| Haskell | [HDBC-odbc](docs/haskell.md) | [Test](tests/examples/haskell/Main.hs#L31) | [Test](tests/examples/haskell/Main.hs#L59) |
| Ruby | [ruby-odbc](docs/ruby.md) | [Test](tests/examples/ruby/main.rb#L7) | [Test](tests/examples/ruby/main.rb#L44) |
| R | [DBI and odbc](docs/r.md) | [Test](tests/examples/r/main.R#L8) | [Test](tests/examples/r/main.R#L44) |
| Erlang | [erlang_otp_odbc](docs/beam.md#erlang) | [Test](tests/examples/erlang/main.escript#L33) | [Test](tests/examples/erlang/main.escript#L62) |
| Elixir | [erlang_otp_odbc](docs/beam.md#elixir) | [Test](tests/examples/elixir/main.exs#L39) | [Test](tests/examples/elixir/main.exs#L71) |
| Lua | [Lua-ODBC](docs/lua.md) | [Test](tests/examples/lua/main.lua#L14) | [Test](tests/examples/lua/main.lua#L55) |
| C | [unixODBC](docs/c.md) | [Test](tests/examples/c/main.c#L173) | [Test](tests/examples/c/main.c#L224) |

Links open integration tests using generated helpers. A single-query example shows an individual helper call; a transaction example shares one transaction across several calls. The caller owns transaction boundaries and retries. These suites run in [CI](.github/workflows/ci.yml) against disposable YDB; locally, live tests require `YDB_CONNECTION_STRING` or `ODBC_CONNECTION_STRING` for the ODBC targets.

[PHP transaction support](docs/php.md#caller-owned-transactions) binds generated calls to an explicit session and transaction ID.

All targets are built into the executable. Only the generated application needs the selected runtime library. Configuration, generated APIs and type coverage are documented in the [target reference](docs/targets.md).

## Playground

Run the playground from the repository root with Go 1.26 and open [http://127.0.0.1:8080](http://127.0.0.1:8080). Use `-addr` to change the listen address.

```sh
go run ./cmd/playground
```

Edit `schema.sql` and `query.sql`, then switch languages and frameworks to compare the generated files. Each preset loads the corresponding `sqlc-ydb init` configuration. On the `sqlc.yaml` tab, choose **Visual** for the selected generators’ options or **YAML** to edit the full configuration, including multiple languages under `gen`. Use **YAML** for generators with anchors, aliases or merge keys and for `rename` or `overrides` entries with comments. **Docs** opens the [generator reference](docs/targets.md) on GitHub. Select **Custom config** to return to your edited YAML after trying another preset.

The playground runs the built-in generator offline in memory. It accepts one SQL query set with the two filenames above, relative output paths using `/` and no database connection settings. The JSON request limit is 256 KiB. **Copy link** includes all three inputs in the URL fragment. Share it only with people who should see the inputs and can reach a playground server.

### MCP for coding agents

The same process serves [Streamable HTTP](https://modelcontextprotocol.io/specification/2025-11-25/basic/transports#streamable-http) at `http://127.0.0.1:8080/mcp`. To let an agent work from a query and a language alone, start the playground with your schema and connect your client. For Codex, run the second command in another terminal.

```sh
go run ./cmd/playground -mcp-schema examples/authors/schema.sql
codex mcp add sqlc-ydb --url http://127.0.0.1:8080/mcp
```

- **`sqlc_ydb_generate_from_yql`** accepts plain YQL. For example, `{"language":"go","query":"SELECT id, name FROM authors WHERE id = $id;"}` generates a `RunQuery` helper. Set `name` to rename it, `runtime` to select a [framework](docs/targets.md) (defaults match `sqlc-ydb init --language`) and `single_row: true` to request one row. SELECT and DML with RETURNING default to a collection. Writes without results use `:exec`. Multiple SELECTs use [`:multi`](docs/multiple-result-sets.md) on supported targets. The response includes the annotated `query` and generated `config` for further editing.
- **`sqlc_ydb_generate`** accepts `schema`, `query` and `config` as the complete text of the three playground files. Use this for named queries, custom options or several generators.

Both tools return `files` with relative `name` and full `contents`. The agent chooses which files to save. The server never executes YQL or writes project files.

The plain YQL tool accepts inline `schema` DDL in place of the startup schema. Tableless queries need neither. For tables, provide the real definitions so the analyzer can resolve column and parameter types. The server reads `-mcp-schema` once at startup. Keep it on a trusted interface because any connected client can obtain generated models for that schema. Browser edits stay separate from MCP calls.

## Quick start

Build with Go 1.26:

```sh
go build -o bin/sqlc-ydb ./cmd/sqlc-ydb
./bin/sqlc-ydb generate -f examples/authors/sqlc.yaml
./bin/sqlc-ydb compile -f examples/authors/sqlc.yaml
./bin/sqlc-ydb diff -f examples/authors/sqlc.yaml
```

The authors example shares one [schema](examples/authors/schema.sql), [query file](examples/authors/queries.sql) and [configuration](examples/authors/sqlc.yaml) across all targets except the ODBC targets. The [ODBC example](examples/odbc) uses signed `Int64` author IDs for Haskell, Ruby, R, Erlang, Elixir, Lua and C.

[All upstream example families](examples/README.md) are also adapted for YDB: authors, batch, booktest, jets and ondeck. Run `make generate` to regenerate them and `make check-examples` to verify analysis, generated outputs, Go builds and Python syntax.

```yaml
version: "2"
sql:
  - engine: ydb
    schema: schema.sql
    queries: query.sql
    gen:
      go:
        package: db
        out: db
        sql_package: ydb
      python:
        out: queries
        runtime: ydb
```

```sql
-- name: GetAuthor :one
SELECT name FROM authors WHERE id = $author_id;
```

Use `sqlc-ydb init --help` to choose a language and runtime, then create a configuration with, for example, `sqlc-ydb init --language go --runtime ydb`. See the [generator options](docs/targets.md#generator-options) for configuration details and help commands.

Input and output paths are relative to the configuration file. `generate` completes analysis and rendering before writing any files; `compile` writes nothing; `diff` writes nothing and exits with status 1 if generated contents differ. Renamed queries or models can leave obsolete generated files: `generate` and `diff` report these for manual removal in their current output directories. See [output ownership](docs/compatibility.md#output-ownership) when moving outputs or sharing directories between configurations.

## References

- [Compatibility](docs/compatibility.md): supported SQL, configuration and output ownership.
- [Installation](docs/installation.md): source builds, platform archives and version checks.
- [Targets](docs/targets.md): generated APIs, types and runtime contracts.
- [History](docs/history.md): upstream proposals and the standalone project's origins.
- [Source provenance](docs/provenance.md): adapted sources and attribution.
- [Third-party notices](THIRD_PARTY_NOTICES): retained upstream copyright and license notices.
- [Contributing](CONTRIBUTING.md): contribution workflow and validation requirements.
- [Code of Conduct](CODE_OF_CONDUCT.md): participation standards and enforcement process.
- [Security](SECURITY.md): supported versions and private vulnerability reporting.
