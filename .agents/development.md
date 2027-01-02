# Development

Release artifact builds and the manual workflow's dry-run mode are described in [releasing](releasing.md); product readiness and responsibilities are in [the release plan](release-plan.md).

```sh
make test
make build
make generate
make check
```

`make test`, `make coverage`, and `make check` generate example outputs locally before running tests. Generated sources, configurations, dependency manifests and handwritten harnesses are committed together. Review and stage regenerated outputs before running `make check`; it rejects both drift and untracked example files.

The fast suite includes a YDB-only golden fixture runner under `internal/endtoend`: real CLI generation must match committed output filenames, contents and expected diagnostics. Fixture updates are explicit, never an automatic part of tests. Semantic unit tests independently assert resolved parameters, result columns and errors in their owning analyzer and builtins suites. Adapted CLI fixtures use the same runner; source references are recorded in [provenance](../docs/provenance.md).

Review `git diff --cached --check` after staging new files: an unstaged diff does not include untracked generated outputs. If significant whitespace inside SQL triggers a warning, escape it in the source literal without trimming or otherwise changing the runtime SQL text.

CI separates offline checks from Linux acceptance jobs. Each acceptance host uses one pinned YDB service.

## Lint

`make lint` checks the generator module and handwritten Go example code; `make check` includes it. Generated files are excluded by their standard header. The version is pinned in Makefile and shared with the lint and publish workflows. Install the official binary at that version:

```sh
curl -sSfL "https://raw.githubusercontent.com/golangci/golangci-lint/$(make lint-version)/install.sh" |
  sh -s -- -b ./bin "$(make lint-version)"
export GOLANGCI_LINT="$PWD/bin/golangci-lint"
make lint
```

The configuration enables error handling, unused-code, vet and static analysis checks, plus gofmt/goimports. Optional staticcheck style and quick-fix checks are excluded; SQL diagnostics and identifier guards retain their intended form. Suppressions must name a linter and explain the exception.

## Code coverage

```sh
make coverage
go tool cover -html=coverage.out -o coverage.html
```

`make coverage` runs the root Go module's tests without caching and writes `coverage.out` in atomic mode. `-coverpkg=./...` includes calls across package boundaries, so CLI and golden tests contribute to analyzer and generator coverage. The final `total` from `go tool cover` is the combined statement coverage; the per-test-package percentages are not independent package coverage figures. The denominator contains only sqlc-ydb runtime code, including the CLI entry point even when untested. Unit and end-to-end tests run and contribute coverage of that code, but their own source is not measured. Examples, the `internal/endtoend` harness, `*_test.go` files, golden outputs, `.github` tooling and the external ANTLR parser dependency are outside this scope. Go already excludes test source and the separate examples module from the profile; `codecov.yml` also explicitly excludes the repository's non-runtime paths. This local profile excludes live YDB tests unless their environment variables are set, and excludes optional SDK checks unless explicitly enabled.

CI saves the offline profile together with `coverage-sdk.out` and `coverage-typescript.out` from compiler/SDK-backed generator tests as the `generator-coverage` artifact and uploads them to Codecov with the `unit` flag on pushes to `main` and pull requests. The `ydb-acceptance` job also instruments the semantic, integer pagination, table-path-prefix, callback, shared-expression, IN-subquery, DML-script, Go, Python and ODBC generator live tests and uploads their ten profiles with the `integration` flag, saving them as the `generator-integration-coverage` artifact. Codecov merges these profiles; generated application runtime coverage is not measured. SDK checks contribute coverage of the generator code they execute. The PR comment updates as reports arrive, so the first report can show only offline coverage. [codecov.yml](../codecov.yml) compares project coverage with the base commit (allowing a one percentage point drop) and requires 80% patch coverage. It enables one updated PR comment with the coverage difference and impacted files, including on the first PR without a base report. A successful `main` upload establishes the comparison baseline and populates the README badge. Codecov reports line coverage, including partially covered lines; its percentages are not directly comparable to Go's statement coverage. Verify the updated Codecov report for the final PR head before claiming that a coverage regression is fixed.

Repository administrators must enable `ydb-platform/sqlc-ydb` in Codecov and grant the [Codecov GitHub App](https://github.com/apps/codecov) access so it can post PR comments. Set the repository Actions secret `CODECOV_TOKEN` to the Codecov upload token, as in ydb-go-sdk. Alternatively, the organization can allow tokenless public uploads with **Global Upload Token → Not required** in Codecov; the action accepts an empty secret in that mode. Public fork PR uploads do not need access to the secret. See [Codecov token authentication](https://docs.codecov.com/docs/codecov-tokens) and [PR comments](https://docs.codecov.com/docs/pull-request-comments). An upload failure fails the CI job rather than silently leaving stale coverage.

## Generated code layout

SQL has two indentation levels: preserve the relative indentation from the input query, and indent its source representation to match the surrounding call or block. Keep explicit `DECLARE` statements and blank lines. Use language-native multiline literals when they support this layout without changing SQL values; otherwise emit aligned adjacent or concatenated string literals with explicit line endings. Do not place continuation lines at column zero merely to preserve runtime bytes.

Expand long batch type and value expressions by their structure: one field or map entry per line, nested constructor arguments one level deeper, and closing delimiters aligned with their opening expression. Place arguments following multiline SQL on separate lines where needed to make the call readable. Test both the generated source layout and the runtime SQL text; either check alone misses part of the contract.

## Test prerequisites

PHP CI installs the pinned gRPC 1.83.1 binary package with [`.github/scripts/install-php-grpc`](../.github/scripts/install-php-grpc). It downloads the PHP 8.2 package from the Ondřej Surý Ubuntu PPA, verifies its pinned SHA-256 and extracts `grpc.so` without requiring PHP packages in APT. It verifies the binary loads in PHP before installing it into PHP's extension directory, then enables it and checks the loaded version. Both PHP jobs use Ubuntu 24.04 amd64. Installation has a five-minute timeout and never falls back to compilation. Package updates require updating the revision and checksum in the script together and running the PHP checks and live smoke tests.

Generator tests compile generated Go against the selected SDK in a temporary module and execute generated code using mock adapters. Python 3.9 or newer must be available as `python3` for the Python generator's execution tests. Java 17+ (`javac` and `java`), a C11 compiler, a C++20 compiler, Node.js 22, Rust 1.95, and PHP 8.2 are used for exact SQL literal round-trip checks. A normal generator build needs only Go.

Published SDK checks are opt-in locally and enabled in CI:

```sh
SQLC_YDB_CSHARP_DOTNET=dotnet go test ./internal/codegen/csharp
SQLC_YDB_TEST_MAVEN=mvn go test ./internal/codegen/java
SQLC_YDB_RUST_SDK_CHECK=1 go test ./internal/codegen/rust
```

These compile generated scalar and nullable bindings using the real .NET, Java and Rust dependencies. C# also compiles and runs its SQL byte checks. No generated runtime imports are added to the generator's Go module.

## Golden fixtures

Generator option descriptions and defaults live in `internal/config`. After changing them, run `go generate ./internal/config` to refresh the tables in `docs/targets.md`. The Go suite rejects a stale reference; CLI tests exercise the generated configurations and profile-specific help.

Each directory in `internal/endtoend/testdata` is a standalone current YDB input. Positive fixtures contain `expected/` generated files; negative fixtures contain `stderr.txt`. The runner copies inputs into a temporary directory and invokes the real CLI, checking output filenames, contents and diagnostics together.

```sh
go test ./internal/analyzer ./internal/yql/builtins ./internal/endtoend
# Only after reviewing an intentional output change:
go test ./internal/endtoend -update
```

Review updated files alongside the SQL, configuration and implementation changes. Do not hand-edit generated files or accept a new baseline just to make a test pass. Tests never update goldens by default; update mode fails if a positive fixture fails generation. New negative fixtures must explicitly include `stderr.txt`. Assert distinct semantic behavior in the owning unit suite; add a CLI fixture when configuration, source loading or generated output needs joint coverage. Adapt historical scenarios to the current contracts rather than restoring bulk snapshots or obsolete options.

## Generated runtime checks

The [examples](../examples/README.md) share one Go module in `examples/`; generated code lives under each example's `go/` directory. Cross-example Go tests and database helpers live in `tests/examples/go`, with a scoped `go.work` connecting the example module without local replace directives. C# framework, TypeScript, Rust and PHP examples share dependencies and test harnesses in `tests/examples/csharp`, `tests/examples/typescript`, `tests/examples/rust` and `tests/examples/php`. TypeScript dependencies resolve from `tests/examples/typescript/package.json`; the shared jOOQ build lives in `tests/examples/java/jooq`. The authors example hosts the Python, Java native/JDBC, Kotlin and ADO.NET builds; its C++ CMake project compiles the five upstream-derived families and namespaces. The shared Java/Kotlin and .NET projects also compile the namespaces profiles; TypeScript, Rust and PHP include their namespaces modules in the existing build/load checks. Schema, queries and generator configuration are shared in each example root. The additional `records` and `counters` recipes generate both Go adapters and run in the same sequential Go acceptance step. The counters live tests also invoke `bin/sqlc-ydb` against the opt-in schema-check/discovery configurations, compile and execute the discovered client in a temporary directory, and verify schema drift and the offline override; run `make generate` first to build the CLI. `make generate` and `make check-examples` cover every offline `examples/*/sqlc.yaml` configuration; the release smoke test also compiles, generates and diffs all of them. `make check-examples` fails if generation changes tracked files or creates untracked files under `examples`, so a new generated source cannot be omitted from a commit unnoticed.

Check all generated example families against their pinned runtime dependencies:

```sh
make check-examples
dotnet build tests/examples/csharp/GeneratedProfiles.csproj
npm ci --prefix tests/examples/typescript --ignore-scripts
npm run check --prefix tests/examples/typescript
CARGO_BUILD_JOBS=1 cargo test --manifest-path tests/examples/rust/Cargo.toml --locked
composer install --working-dir=tests/examples/php
composer --working-dir=tests/examples/php check
```

Optional live generator tests use `YDB_CONNECTION_STRING` to select an isolated YDB database. Use a disposable development database: tests create and drop uniquely named tables. No live tests run when the variable is absent.

The database-analysis acceptance test creates a unique table, discovers its metadata without local DDL, checks non-executing query validation and schema drift, and executes generated Go/Python helpers against the pinned SDKs. Install the Python requirements in an activated virtual environment first:

```sh
python3 -m pip install -r examples/authors/python/requirements.txt
YDB_CONNECTION_STRING=grpc://localhost:2136/local \
  go test -p 1 -count=1 -timeout=240s ./internal/endtoend -run '^(TestLiveYDBDatabaseAnalysis|TestLiveYDBConfiguredParameterTypes)$' -v
```

`TestLiveYDBQueryMetadata` separately checks the public query-service contract with fixed test queries: EXPLAIN with explicit declarations requires no values, while execution with LIMIT 0 returns typed empty results and still needs parameter values. Run `go test -p 1 -count=1 -timeout=120s ./internal/database -run '^TestLiveYDBQueryMetadata$' -v` against the same disposable database. CI runs both database-analysis and query-metadata tests on the pinned stable image and in a separate lightweight job using `local-ydb:nightly`; the nightly job records the resolved image digest. `TestLiveYDBWildcardSchemaEvolution` generates clients from local schema and live metadata before adding an unrelated column, then executes SELECT and RETURNING queries through the pinned Go database/sql driver. CI includes it in stable and nightly acceptance. All suites run sequentially on each host.

`TestLiveYDBComputedDML` runs the generated counter fixture through both Go adapters and Python, including connected/offline output equality, constants, arithmetic, RETURNING, rollback and concurrent increments. Run `go test -p 1 -count=1 -timeout=240s ./internal/endtoend -run '^TestLiveYDBComputedDML$' -v` with the same DSN and Python requirements. CI runs this fixture on stable and nightly YDB; `TestComputedDMLGeneratedGoCompiles` compiles both generated Go profiles without a database.

`TestLiveYDBIndexes` compiles and executes both generated Go profiles for ordinary and covering index reads, empty results, nullable payloads and INSERT/UPSERT SELECT from an index. Its native async-index case verifies rejection under the default transaction mode and successful reads with an explicit Stale Read Only control. `TestLiveYDBIndexMetadata` checks real DescribeTable metadata, offline/connected query parity and index drift, including ordered keys and unordered covering columns. Run `go test -p 1 -count=1 -timeout=240s ./internal/endtoend -run '^(TestLiveYDBIndexes|TestLiveYDBIndexMetadata)$' -v` with the DSN and Python requirements above. CI includes both suites on stable and nightly YDB. The authors example supplies ordinary and covering queries for every runtime; its Go and jOOQ acceptance harnesses execute those generated methods, including mapped jOOQ tables.

`TestLiveYDBIntegerLimits` generates both Go adapters and verifies integer aliases, every supported required/optional pagination width, signed and NULL argument behavior, comma-form LIMIT ordering, and boundary values. It separately checks that YDB rejects unsupported count types and overflowing literals. Run `go test -p 1 -count=1 -timeout=240s ./internal/endtoend -run '^TestLiveYDBIntegerLimits$' -v` with the same disposable DSN. Set `SQLC_YDB_TEST_NIGHTLY=1` for nightly to require successful execution with non-nullable Int64 counts. Leave it unset for 26.3.1.8 to check the legacy rejection. Stable and nightly acceptance run this suite in a separate sequential step with its own 240-second Go test budget and five-minute step timeout; stable CI includes `coverage-integer-limits-live.out` in the integration coverage artifact and Codecov upload. `TestAuthorsPagination` additionally executes the checked-in authors pagination example through both Go adapters.

`TestLiveYDBTablePathPrefix` checks uniquely owned namespaced tables, offline/discovered/local-schema agreement, drift, indexed reads, writes and absolute-path bypass through generated Go native and database/sql clients. Set `SQLC_YDB_TEST_MAVEN=mvn` to include jOOQ runtime checks with the pinned SDK dependencies. Run `go test -p 1 -count=1 -timeout=240s ./internal/endtoend -run '^TestLiveYDBTablePathPrefix$' -v` with the disposable DSN. Stable and nightly CI give this suite its own sequential 240-second Go test budget and five-minute step timeout; stable CI enables the Maven checks and uploads `coverage-table-path-prefix-live.out` as its sixth integration coverage profile. The checked-in namespaces example additionally supplies all generated runtime profiles.

For a manually prepared development schema, see the [local-ydb initialization recipe](../docs/database-analysis.md#prepare-a-disposable-local-database). Automated acceptance uses uniquely named objects and cleans them up instead of sharing a fixed application schema.

The semantic metadata suite compares analyzer result types, nullability and column order directly with YDB, independently of generated code. Run it sequentially with the runtime suites after installing the pinned Python dependencies:

```sh
YDB_CONNECTION_STRING=grpc://localhost:2136/local \
  go test -p 1 -count=1 -timeout=180s ./internal/endtoend -run TestLiveYDBSemanticTypes -v
```

It creates and drops one uniquely named table. Its source and table-driven function probes document the executable coverage; offline diagnostic tests do not establish that the server accepts the SQL.

**Run local-ydb checks sequentially per host**, including image versions, runtime suites and Docker builds. Use `go test -p 1` and no `t.Parallel` in live tests; concurrent runs can exhaust host memory. `make test` and `make check` also serialize packages.

Recreate disposable local-ydb containers after stopping them when using `YDB_USE_IN_MEMORY_PDISKS=true`. Restarting the same container can retain storage metadata without the in-memory disk contents and fail schema operations.

C# and the three Java profiles (native, JDBC and jOOQ) run in successive acceptance steps too. C++ uses the pinned userver/SDK development image to compile both executables before starting local-ydb; native and userver runtime probes then execute sequentially. The test image and its CMake packaging workaround are in `examples/authors/cpp/Dockerfile`; see [C++ development](cpp-development.md) for commands.

```sh
YDB_CONNECTION_STRING=grpc://localhost:2136/local go test -p 1 -count=1 -timeout=180s ./internal/codegen/golang -run TestLiveYDB -v
```

For Python live generator tests, install the pinned example requirements for `python3`, then run `go test -p 1 ./internal/codegen/python -run TestLiveYDBGeneratedRuntimes -v` with the same DSN.

Each Go example executes the actual CLI-generated queries against a disposable database, including JSON and timestamp bindings, joins, aggregates and migrations. The database must not already contain any example tables. Cleanup is registered after successful schema files; a failed file can leave partially created tables, but must never drop a pre-existing table. Run all example packages sequentially:

```sh
cd tests/examples/go
YDB_CONNECTION_STRING=grpc://localhost:2136/local go test -p 1 -count=1 -timeout=180s -v ./...
cd ../../../examples/authors
YDB_CONNECTION_STRING=grpc://localhost:2136/local python -m python.smoke
cd ../booktest
YDB_CONNECTION_STRING=grpc://localhost:2136/local python -m python.smoke
```

The Python interpreter needs `pip install -r examples/authors/python/requirements.txt`. Run each smoke test as a module from its example directory so the generated `python/sqlalchemy` package does not shadow the installed SQLAlchemy library. Integration checks include the maximum Uint64 value, UTF-8 text, optional values, single-column projections, list queries, writes and missing rows.

From `examples/authors`, the additional live checks are:

```sh
YDB_CONNECTION_STRING='Host=localhost;Port=2136;Database=/local' \
  dotnet run --project csharp/adonet/Authors.AdoNet.csproj
YDB_CONNECTION_STRING=grpc://localhost:2136/local sh java/run-smoke.sh
```

Each creates and drops its own `authors` table only after a successful create. Use an otherwise empty disposable database. Java/.NET runtime builds and tests are separate from offline SQL generation.

Run the shared Dapper, TypeScript, Rust and PHP harnesses from the repository root. Each command covers all five example families:

```sh
YDB_CONNECTION_STRING='Host=localhost;Port=2136;Database=/local' \
  dotnet run --project tests/examples/csharp/GeneratedProfiles.csproj --no-build -- dapper
YDB_CONNECTION_STRING=grpc://localhost:2136/local npm run smoke --prefix tests/examples/typescript
YDB_CONNECTION_STRING=grpc://localhost:2136/local CARGO_BUILD_JOBS=1 \
  cargo test --manifest-path tests/examples/rust/Cargo.toml --locked --test live_smoke -- --nocapture
YDB_CONNECTION_STRING=grpc://localhost:2136/local composer --working-dir=tests/examples/php smoke
```

The [TypeScript](../docs/typescript.md), [Rust](../docs/rust.md) and [PHP](../docs/php.md) pages define their value representations, dependencies and runtime ownership.

On a disposable Ubuntu 24.04 amd64 host with Erlang/OTP 28.2 and Elixir 1.19.4 on PATH, run the ODBC checks from the repository root against an isolated local YDB instance. The [installer](../.github/scripts/install-odbc) installs the system runtimes and verifies the YDB ODBC 3.31.0 package, [HDBC-odbc build](../docs/haskell.md#dependencies), [Ruby gem](../docs/ruby.md), [R package](../docs/r.md), [erlang_otp_odbc](../docs/beam.md#dependencies) and [Lua-ODBC](../docs/lua.md#dependencies). Use the system executables below and a UTF-8 locale. `TestLiveYDBODBC` generates all clients in a temporary directory, then runs the enabled harnesses sequentially. Omit a runtime variable to skip that language.

```sh
beam_dir=$(mktemp -d)/odbc
bash .github/scripts/install-odbc "$beam_dir"
export ERL_AFLAGS="-pa $beam_dir/ebin"
export SQLC_YDB_ESCRIPT=escript SQLC_YDB_ELIXIR=elixir SQLC_YDB_LUA=/usr/bin/lua5.3
export SQLC_YDB_CC=gcc
export SQLC_YDB_HASKELL_RUNGHC=/usr/bin/runghc
export SQLC_YDB_RUBY=/usr/bin/ruby
export SQLC_YDB_RSCRIPT=/usr/bin/Rscript
go test -p 1 -count=1 ./internal/codegen/{haskell,ruby,r,beam,lua,c}
ODBC_CONNECTION_STRING='Driver=YDB;Endpoint=grpc://localhost:2136;Database=/local;AuthMode=Anonymous' \
  go test -p 1 -count=1 -timeout=180s ./internal/endtoend -run '^TestLiveYDBODBC$' -v
```

`TestLiveYDBEach` generates the callback fixture and runs both Go profiles sequentially using unique disposable tables. It checks full and empty results, a 16 MiB streaming result, cancellation, early termination, no replay of retryable callback errors, connection reuse, sessions and transactions. Run `YDB_CONNECTION_STRING=grpc://localhost:2136/local go test -p 1 -count=1 -timeout=240s ./internal/endtoend -run '^TestLiveYDBEach$' -v`. Stable and nightly CI run this suite in a separate sequential step with its own 240-second test budget; stable CI includes `coverage-each-live.out` in integration coverage. `TestEachGeneratedGoCompiles` checks the same harness offline; `TestEachRuntime` in the Go generator package covers deterministic error/cleanup paths and retained-memory bounds.

`TestLiveYDBSharedExpressions` checks Boolean values, conditional aggregates, string concatenation, verified casts, literal-aware COALESCE and implicit result names against server metadata and generated Go native/database/sql execution. Set `SQLC_YDB_TEST_NIGHTLY=1` for the nightly expectations for raw wildcard order, COUNT(*) without FROM and correlated IN subqueries. Wildcard collision checks compare original and normalized SQL metadata independently and verify positional decoding with distinct values and types. Run `YDB_CONNECTION_STRING=grpc://localhost:2136/local go test -p 1 -count=1 -timeout=240s ./internal/endtoend -run '^TestLiveYDBSharedExpressions$' -v` sequentially with the other live suites; set `SQLC_YDB_TEST_MAVEN=mvn` to include generated jOOQ execution for output-alias ordering and wildcard collisions. Stable and nightly CI run the suite in a separate step; stable CI enables jOOQ and uploads `coverage-shared-expressions-live.out` with the integration coverage. The authors examples additionally execute reporting, prefix search and export metadata through the generated clients.

`TestLiveYDBInSubqueries` checks noncorrelated scalar and tuple-key IN/NOT IN subqueries against YDB and both generated Go profiles. It covers single-column subquery contracts, full composite keys, empty inputs, nullable operands, alias scopes and mutations. Run `YDB_CONNECTION_STRING=grpc://localhost:2136/local go test -p 1 -count=1 -timeout=240s ./internal/endtoend -run '^TestLiveYDBInSubqueries$' -v` sequentially with the other live suites; set `SQLC_YDB_TEST_MAVEN=mvn` to include jOOQ execution and table mappings. Stable and nightly CI run the suite in its own step; stable CI enables jOOQ and uploads `coverage-in-subqueries-live.out`. `TestInSubqueriesGeneratedGoCompiles` checks the same generated clients without a database. See [YQL evidence](yql-evidence.md) for the pinned-server contracts and any observed server limitations.

`TestLiveYDBDMLScripts` executes result-free and single-result scripts through both generated Go profiles, checking shared parameters, INSERT/UPSERT/UPDATE/DELETE order, SELECT and RETURNING results, empty-result write effects, read-your-writes, caller transaction commit/rollback, later-statement failure, cancellation and reuse. It counts generated query/Exec calls to reject client-side statement splitting. Run `YDB_CONNECTION_STRING=grpc://localhost:2136/local go test -p 1 -count=1 -timeout=240s ./internal/endtoend -run '^TestLiveYDBDMLScripts$' -v` sequentially with other live suites; set `SQLC_YDB_TEST_MAVEN=mvn` for jOOQ script execution with mapped tables in buffered and streaming JDBC modes, and `SQLC_YDB_CSHARP_DOTNET=dotnet` for ADO.NET and Dapper result draining and caller transaction checks. Stable and nightly CI run the suite in a separate step; stable CI enables jOOQ, ADO.NET and Dapper and uploads `coverage-dml-scripts-live.out`. `TestDMLScriptsGeneratedGoCompiles` compiles the generated Go clients and execution harness without a database.

`TestLiveYDBJDBCMulti` generates a Java JDBC client from the multi-result example, compiles it against pinned dependencies and runs `MultiSmoke` against YDB in buffered and streaming result modes. Set `SQLC_YDB_TEST_MAVEN=mvn` and run `YDB_CONNECTION_STRING=grpc://localhost:2136/local go test -p 1 -count=1 -timeout=240s ./internal/endtoend -run '^TestLiveYDBJDBCMulti$' -v`; stable CI includes it in `coverage-dml-scripts-live.out`.
