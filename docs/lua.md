# Lua via YDB ODBC

Run `sqlc-ydb init --language lua` or add this target to a YDB entry in `sqlc.yaml`.

```yaml
gen:
  lua:
    out: lua
    runtime: odbc
```

Only `out` is required. Run `sqlc-ydb generate -f examples/odbc/sqlc.yaml` from the repository root to reproduce [queries.lua](../examples/odbc/lua/queries.lua). Generation runs offline without Lua or an ODBC driver.

## Dependencies

The runtime example uses 64-bit Lua 5.3, [Lua-ODBC 0.3.1-1](https://luarocks.org/modules/moteus/odbc/0.3.1-1), unixODBC and [YDB ODBC 3.31.0](https://github.com/ydb-platform/ydb-cpp-sdk/releases/tag/v3.31.0) on Ubuntu 24.04 amd64. With the Lua development headers and unixODBC installed, install the binding with `luarocks --lua-version=5.3 install odbc 0.3.1-1`.

## Generated API

Load `queries.lua` with `require("queries")` when its directory is on the Lua module path. Each function keeps its query annotation name and takes a caller-owned Lua-ODBC connection followed by one argument per distinct parameter in first-use order.

```lua
local odbc = require("odbc")
local queries = require("queries")
local db, env = odbc.assert(odbc.driverconnect(assert(os.getenv("ODBC_CONNECTION_STRING"))))

queries.UpsertAuthor(db, 1, "Ada", nil)
local author = queries.GetAuthor(db, 1)
local authors = queries.ListAuthors(db)

odbc.assert(db:destroy())
odbc.assert(env:destroy())
```

`:one` returns a row table or `nil` and raises an error on a second row. `:many` returns an array of row tables. `:exec` returns `nil`. A row is keyed by its resolved column names and SQL NULL appears as an absent key. Generated functions release their statement on success and on error. The caller manages the connection, auto-commit, commit, rollback and retries. To share a transaction, disable auto-commit and pass the same connection to each call. Roll back on failure. See the [live example](../tests/examples/lua/main.lua).

`Int32` and `Int64` use Lua integers, `Bool` uses booleans, `Double` uses numbers, and `Utf8` and binary `String` use Lua strings. One optional layer accepts `nil` for SQL NULL. Other types fail generation. In particular, the binding reads `SQL_BIGINT` into a signed integer, so `Uint64` results such as `COUNT(*)` cannot represent the full YQL range.

The generator supports up to 190 distinct parameters per query. Use bound values for embedded NUL bytes in text or binary data. See [ODBC query limits](compatibility.md#odbc-queries).
