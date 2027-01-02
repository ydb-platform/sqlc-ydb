# Built-in targets

## Generator options

Use `sqlc-ydb init --help` to list languages and their runtimes. For the options of a specific generator, run `sqlc-ydb init --language go --runtime ydb --help`. The help describes YAML keys, their defaults and effects; edit these keys in `sqlc.yaml`.

`sqlc-ydb init --language go --runtime ydb` creates a configuration with every option of the selected generator and explanatory comments. `--all-options` explicitly requests the same full output. When `--runtime` is omitted, the selected language uses its default from the tables below. Without `--language`, `init` creates a Go YDB and Python YDB configuration. Existing files are never overwritten.

<!-- BEGIN GENERATED GENERATOR OPTIONS -->

### gen.go

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `out` | string | Required | Output directory, relative to sqlc.yaml. |
| `package` | string | `basename(out)` | Generated Go package name; defaults to the output directory's base name. |
| `rename` | map | `{}` | Map SQL column and table names to exported Go struct field and model names; single scalar arguments are unchanged. |
| `overrides` | list | `[]` | Override supported scalar Go types by YQL db_type or physical table.column; see compatibility for binding and decoding limits. |
| `build_tags` | string | `(empty)` | Go build expression added to every generated Go file; empty emits no constraint. |
| `emit_db_tags` | boolean | `false` | Add DB tags to generated struct fields. |
| `emit_json_tags` | boolean | `false` | Add JSON tags to generated struct fields. |
| `json_tags_case_style` | enum | `none` | Case style for JSON tags from SQL names (not rename) when emit_json_tags is true; none preserves names, camel keeps the first segment and uses Id for later id segments, pascal uses ID for id segments, and snake inserts underscores at case boundaries only when the SQL name has no underscores already. Values: `none`, `camel`, `pascal`, `snake`. |
| `emit_interface` | boolean | `false` | Generate the Querier interface implemented by Queries. |
| `emit_empty_slices` | boolean | `false` | Return empty slices instead of nil for successful :many queries with no rows. |
| `emit_exported_queries` | boolean | `false` | Export each query's executable YQL as a Go constant named after the query. |
| `query_parameter_limit` | integer | `1` | Maximum number of positional query arguments; 0 always uses a Params struct for queries with parameters. |
| `sql_package` | enum | `database/sql` | SDK or framework used by the generated helpers. Values: `database/sql`, `ydb`. |

### gen.python

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `out` | string | Required | Output directory, relative to sqlc.yaml. |
| `emit_sync_querier` | boolean | `true` | Generate synchronous query helpers as Querier; at least one querier mode must be enabled. |
| `emit_async_querier` | boolean | `false` | Generate AsyncQuerier for the native ydb runtime; DB-API and SQLAlchemy runtimes reject this option. |
| `runtime` | enum | `ydb` | SDK or framework used by the generated helpers. Values: `ydb`, `dbapi`, `sqlalchemy`. |

### gen.cpp

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `out` | string | Required | Output directory, relative to sqlc.yaml. |
| `namespace` | string | `db` | Namespace containing the generated C++ types and helpers. |
| `runtime` | enum | `ydb` | SDK or framework used by the generated helpers. native is an alias for ydb. Values: `ydb`, `userver`, `native`. |

### gen.csharp

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `out` | string | Required | Output directory, relative to sqlc.yaml. |
| `namespace` | string | `Db` | Namespace containing the generated C# types and helpers. |
| `runtime` | enum | `adonet` | SDK or framework used by the generated helpers. Values: `adonet`, `dapper`. |

### gen.java

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `out` | string | Required | Output directory, relative to sqlc.yaml. |
| `package` | string | `db` | Package containing the generated Java types and helpers. |
| `runtime` | enum | `ydb` | SDK or framework used by the generated helpers. native is an alias for ydb. Values: `ydb`, `jdbc`, `jooq`, `native`. |

### gen.kotlin

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `out` | string | Required | Output directory, relative to sqlc.yaml. |
| `package` | string | `db` | Package containing the generated Kotlin types and helpers. |
| `runtime` | enum | `ydb` | SDK or framework used by the generated helpers. native is an alias for ydb. Values: `ydb`, `jdbc`, `exposed`, `native`. |

### gen.typescript

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `out` | string | Required | Output directory, relative to sqlc.yaml. |
| `runtime` | enum | `ydb` | SDK or framework used by the generated helpers. Values: `ydb`. |

### gen.rust

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `out` | string | Required | Output directory, relative to sqlc.yaml. |
| `runtime` | enum | `ydb` | SDK or framework used by the generated helpers. Values: `ydb`. |

### gen.php

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `out` | string | Required | Output directory, relative to sqlc.yaml. |
| `namespace` | string | `Db` | Namespace containing the generated PHP types and helpers. |
| `runtime` | enum | `ydb` | SDK or framework used by the generated helpers. Values: `ydb`. |

### gen.haskell

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `out` | string | Required | Output directory, relative to sqlc.yaml. |
| `module` | string | `Queries` | Single capitalized Haskell module name for the generated types and helpers. Main and Prelude are reserved. |
| `runtime` | enum | `odbc` | SDK or framework used by the generated helpers. Values: `odbc`. |

### gen.ruby

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `out` | string | Required | Output directory, relative to sqlc.yaml. |
| `runtime` | enum | `odbc` | SDK or framework used by the generated helpers. Values: `odbc`. |

### gen.r

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `out` | string | Required | Output directory, relative to sqlc.yaml. |
| `runtime` | enum | `odbc` | SDK or framework used by the generated helpers. Values: `odbc`. |

### gen.erlang

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `out` | string | Required | Output directory, relative to sqlc.yaml. |
| `runtime` | enum | `odbc` | SDK or framework used by the generated helpers. Values: `odbc`. |

### gen.elixir

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `out` | string | Required | Output directory, relative to sqlc.yaml. |
| `runtime` | enum | `odbc` | SDK or framework used by the generated helpers. Values: `odbc`. |

### gen.lua

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `out` | string | Required | Output directory, relative to sqlc.yaml. |
| `runtime` | enum | `odbc` | SDK or framework used by the generated helpers. Values: `odbc`. |

### gen.c

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `out` | string | Required | Output directory, relative to sqlc.yaml. |
| `runtime` | enum | `odbc` | SDK or framework used by the generated helpers. Values: `odbc`. |

<!-- END GENERATED GENERATOR OPTIONS -->

## Runtime contracts

`gen.go.build_tags` accepts a Go build expression such as `linux && !cgo`. When set, it places `//go:build <expression>` before the generated header in every Go file for that profile, followed by a blank line. An empty value leaves files unconstrained; invalid or multiline expressions are errors. See the [booktest example](../examples/booktest/sqlc.yaml) for both Go runtimes.

`gen.go.rename` maps a SQL column name to the exact exported Go field name in result rows, parameter structs, YQL `Struct` inputs and embedded table models. It also maps an embedded table's basename to its Go model type and `sqlc.embed` row field. Keys apply throughout one `sql[].gen.go` entry, so the same source name cannot have different Go names in separate tables or queries. Positional argument identifiers for a single parameter remain `arg`; with multiple positional parameters, they follow the mapped field names. SQL text, YDB parameter/result/Struct member names, and JSON tags retain their original names. Empty source names, invalid Go identifiers and colliding generated names are errors; unused keys are accepted, as in upstream sqlc. For example, `rename: {accounts: Account, account_id: AccountID, display_name: Label}` produces the [renaming example](../examples/renaming). Query methods and row/parameter struct type names are unchanged.

`gen.go.query_parameter_limit` defaults to `1`: queries with one parameter take a single `arg` value, while queries with more parameters take a `<QueryName>Params` struct. Set it to `0` to use a Params struct for every parameterized query, or to a larger number to allow that many positional arguments (`argID`, `argLabel`, and so on). Queries without parameters never get a Params struct. Negative values are errors. The setting applies to both `sql_package: ydb` and `database/sql`, including generated `Querier` interfaces; it changes the Go method signature and argument source without changing SQL parameter names or binding order. See the [parameter-limit fixture](../internal/endtoend/testdata/go_query_parameter_limit/sqlc.yaml) for both profiles.

`gen.go.overrides` changes supported scalar field and parameter types; its selector, nullability, conversion and diagnostic rules are in [Go type overrides](compatibility.md#go-type-overrides).

| Target | Configuration | Generated API |
|---|---|---|
| Go native SDK | `gen.go.sql_package: ydb` | `New`, `Queries`, context-aware query methods |
| Go database/sql | `gen.go.sql_package: database/sql` | `New`, `DBTX`, `Queries`, `WithTx` |
| Python native SDK | `gen.python.runtime: ydb` | dataclasses and `Querier(QuerySessionPool | QueryTxContext)` |
| Python DB-API | `gen.python.runtime: dbapi` | dataclasses and a connection-based `Querier` |
| Python SQLAlchemy | `gen.python.runtime: sqlalchemy` | dataclasses and synchronous `Querier` |
| C++ native SDK | `gen.cpp.runtime: ydb` | `Queries(TQueryClient&)` or `Queries(TTransaction&)`, structs, optional/vector results |
| C++ userver | `gen.cpp.runtime: userver` | `Queries(TableClient&)` or `Queries(TxActor&)`, userver YDB bindings |
| C# ADO.NET | `gen.csharp.runtime: adonet` | async `Queries(YdbConnection)`, records, cancellation and transactions |
| C# Dapper | `gen.csharp.runtime: dapper` | async query methods on a borrowed `YdbConnection` |
| TypeScript | `gen.typescript.runtime: ydb` | query classes, row and parameter type aliases |
| Rust | `gen.rust.runtime: ydb` | async methods on a borrowed `QueryExecutor` (client or transaction) |
| PHP | `gen.php.runtime: ydb` | typed query methods for the YDB SDK |
| [Haskell](haskell.md) | `gen.haskell.runtime: odbc` | typed functions and row records on a borrowed HDBC connection |
| [Ruby](ruby.md) | `gen.ruby.runtime: odbc` | `Queries` methods and named Struct rows on a borrowed ruby-odbc connection |
| [R](r.md) | `gen.r.runtime: odbc` | functions returning data frames on a borrowed DBI connection |
| [Erlang](beam.md#erlang) | `gen.erlang.runtime: odbc` | `queries.erl` with typespecs and map rows on an erlang_otp_odbc connection |
| [Elixir](beam.md#elixir) | `gen.elixir.runtime: odbc` | `queries.ex` with typespecs and map rows on an erlang_otp_odbc connection |
| [Lua](lua.md) | `gen.lua.runtime: odbc` | `queries.lua` with typed positional bindings and table rows on a Lua-ODBC connection |
| [C](c.md) | `gen.c.runtime: odbc` | `queries.h` with C11 functions and typed row callbacks on a borrowed `SQLHDBC` |
| Kotlin Query SDK | `gen.kotlin.runtime: ydb` | data classes and `Queries(SessionRetryContext)` or `Queries(QueryTransaction)` |
| Kotlin JDBC | `gen.kotlin.runtime: jdbc` | typed query methods on a borrowed `Connection` |
| Kotlin Exposed | `gen.kotlin.runtime: exposed` | typed SQL methods on a borrowed `JdbcTransaction` |
| Java native SDK | `gen.java.runtime: ydb` | `Queries(QueryTransaction)`, Java 17 records |
| Java JDBC | `gen.java.runtime: jdbc` | `Queries(Connection)`, positional prepared statements |
| Java jOOQ | `gen.java.runtime: jooq` | `Queries(YdbDSLContext)`, typed jOOQ DSL queries and projection records |

`Utf8` and its `Text` alias are text (`string` / `str`); `String` and its `Bytes` alias are binary (`[]byte` / `bytes`). Optional values preserve nullability. Go integers retain their widths and signedness; Python integers bind using the resolved YQL type. Query results reflect actual selected columns, including aliases. Unsupported type/runtime combinations are errors; no generic `Any` fallback is generated.

For `:one`, Go returns a row and error; Python returns a row or `None` when no row exists. `:many` returns a Go slice or Python list. [`:each`](streaming.md) consumes SELECT rows through a synchronous typed callback in Go and Java JDBC. [`:multi`](multiple-result-sets.md) returns typed slices in Go or typed lists in native Python and Java JDBC for multiple SELECT result sets from one request. `:exec` returns only execution status. The selected YDB SDK/driver APIs do not expose a portable affected-row count, so all generators reject `:execrows`.

C++ and Java `:one` results are optional; C# throws `InvalidOperationException` when no row exists. C++, Java native/JDBC and C# return the first row when present. Rust and jOOQ reject multiple rows for `:one`; Rust reports `YdbError::NoRows` for an empty result. `:many` returns a typed collection. Java native/JDBC represent `Uint64` as the full 64-bit `long` bit pattern; use `Long.toUnsignedString` for unsigned decimal formatting. C++ uses `uint64_t` and C# uses `ulong`; jOOQ uses `ULong`. Binary YQL `String` stays binary in every target.

Type coverage differs by target. Unsupported temporal, decimal, container or other unmapped types fail explicitly; see the individual target docs. See the [C#](csharp.md), [TypeScript](typescript.md), [Rust](rust.md) and [PHP](php.md) contracts for supported types and API details.

Generated code uses caller-provided clients/connections. The caller controls connection lifetime and credentials. Transaction behavior is target-specific. Python native, both C++ profiles and Kotlin native accept transaction-scoped executors in addition to their standalone retry clients. C#, native Java and JDBC use the caller's connection or transaction. Generated DB-API code closes its own cursors and does not commit caller-owned transactions. The language-specific pages document the remaining runtime ownership contracts. The [README matrix](../README.md#supported-targets) links directly to integration tests for individual calls and multiple calls in one transaction.

For Python DB-API, select `IsolationLevel.SERIALIZABLE` and call `begin()` before constructing or using the transaction's `Querier`; the driver's default is `AUTOCOMMIT`. For SQLAlchemy, set `isolation_level="SERIALIZABLE"` on the connection before `begin()`. A transaction block alone does not override the YDB driver's autocommit isolation. The [Python smoke](../examples/authors/python/smoke.py) checks read-your-writes and rollback for all three runtimes.

Python row decoding follows the selected runtime: native YDB rows are indexed by column name, DB-API rows by position, and SQLAlchemy rows through `row._mapping`. Custom wrappers must provide that same contract. Missing result sets or columns raise errors; they are not converted into empty results or tried as other row shapes.

Python names support Unicode letters. Names that normalize to invalid Python identifiers (for example, a leading digit) are rejected, as are model names that conflict with Python keywords or the imported `Optional` type. Parameter names such as `ydb`, `models`, and `text` do not shadow the generated runtime imports.

Native Python with `emit_async_querier: true` generates `AsyncQuerier` alongside `Querier`; set `emit_sync_querier: false` to generate only the async class. `AsyncQuerier` takes a caller-owned `ydb.aio.QuerySessionPool` or `ydb.aio.QueryTxContext` and exposes `async def` methods with the same typed parameters and results as `Querier`. Pool calls await `execute_with_retries`; transaction calls fully consume the async result stream before returning, so late execution errors are raised. The same retry policy applies: pool calls default to zero retries, while transaction retries belong to the caller's surrounding `retry_tx_async`. The verified DB-API and `ydb-sqlalchemy` profiles have no generated async adapter; `emit_async_querier: true` with either runtime fails explicitly. Pydantic, custom naming/type overrides and additional framework profiles remain subsequent work.

Verified runtime versions: Go SDK 3.151.1; Python SDK 3.29.7, ydb-dbapi 0.1.23, ydb-sqlalchemy 0.1.22, SQLAlchemy 2.0.52. Live tests cover both Go adapters and all three Python adapters on YDB 26.3.1.8, including high Uint64, binary/text, optional values and query cardinalities. Both Go adapters support scalar list parameters, including optional elements and empty lists with an explicit element type. Extended temporal list elements (`Date32`, `Datetime64`, `Timestamp64`, `Interval64`) are rejected because the pinned SDK lacks their list-builder methods. `Optional<List>`, nested lists, and list elements with more than one `Optional` wrapper remain errors. Both Go adapters also support root `Struct<...>` parameters and `List<Struct<...>>` parameters with named Go structs and typed YDB values; Struct members bind by their YQL field names rather than declaration order. Native Go supports scalar list results, while database/sql still rejects list results. Complex container and temporal boundary coverage remains incomplete.

Both Go adapters map `Decimal(P,S)` to `types.Decimal` and `Uuid` to `uuid.UUID`; optional values use pointers. Decimal carriers must have the precision and scale declared in the SQL model. A mismatch returns an error before execution, including for Decimal list elements. The generator does not reinterpret bytes using a different scale. database/sql uses typed YDB values for Decimal/UUID parameters rather than generic driver conversion.

Native Go query methods and generated interfaces accept trailing `opts ...query.ExecuteOption`. Options are forwarded without changing the caller's slice. Generated typed parameters are applied last, so a caller option cannot replace the bindings represented by the method arguments.

Native Go methods wrap returned errors with the SDK's `xerrors.WithStackTrace`, including execution, row decoding and Decimal validation errors. The error records the generated return location and preserves the original error for `errors.Is` and `errors.As`.

Kotlin types, nullable results and transaction ownership are documented in [Kotlin](kotlin.md). Kotlin examples use the shared authors schema and queries.

### Python result and retry contracts

Python native `Json` and `JsonDocument` results use the generated recursive `JSONValue` type: JSON objects, arrays, strings, numbers, booleans and `None`. This matches the SDK's default parsed JSON results; disabling native JSON decoding on the caller's client returns strings, which also belong to this type. Optional and collection result types retain this mapping recursively. JSON inputs remain serialized `str` values in every Python runtime. DB-API and SQLAlchemy results remain serialized `str` values.

All Python `:many` methods return an eagerly materialized `list`, not a stream. Use bounded queries or keyset pagination for large results. DB-API and SQLAlchemy `:one` methods fetch a single row and always close their cursor/result, including on conversion failure. Native methods validate that exactly one result set was returned. A result matching a complete table reuses the table dataclass; partial projections use query row dataclasses.

Native pool-backed helpers default to `RetrySettings(max_retries=0)`. SDK 3.29.7 retries `ConnectionLost` even with `idempotent=False`, so that flag alone does not protect a write whose commit response was lost. Opt in only for operations the application can safely repeat:

```python
reads = Querier(pool, retry_settings=ydb.RetrySettings(idempotent=True))
```

Settings apply to every call through that helper. Transaction-backed helpers never retry individual statements; pass retry settings to the surrounding SDK transaction operation. Supplying `retry_settings` to `Querier(transaction)` raises `ValueError` instead of silently ignoring them. The Python smoke suite covers `INSERT ... RETURNING`, composed rollback, and explicit versus default pool retries.

### Batch insert parameters

The [batch example](../examples/batch/README.md) declares `$books` as `List<Struct<...>>` and inserts its fields through `AS_TABLE($books)`. Go accepts `books []CreateBooksBooksItem`; Python accepts a list of generated `CreateBooksBooksItem` dataclasses. Field types follow each target's scalar mapping. The generated binder also preserves the full declared list/struct type for empty input and sends the query normally, returning the SDK's result or error. No client-side empty-batch shortcut changes SQL execution semantics.

Explicit `DECLARE` statements remain in generated SQL. Go string literals preserve the original SQL indentation, line breaks and whitespace rather than compacting lines; the query annotation is emitted as a Go comment outside the SQL string.
