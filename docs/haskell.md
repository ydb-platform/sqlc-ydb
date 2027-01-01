# Haskell via YDB ODBC

Run `sqlc-ydb init --language haskell` to create a configuration or add this target to a YDB entry in `sqlc.yaml`.

```yaml
gen:
  haskell:
    out: haskell
    module: Queries
    runtime: odbc
```

Only `out` is required. The module name must be a single capitalized identifier other than `Main` or `Prelude`. Run `sqlc-ydb generate -f examples/odbc/sqlc.yaml` from the repository root to reproduce [Queries.hs](../examples/odbc/haskell/Queries.hs). Generation runs offline without GHC or a driver.

## Dependencies

**Use the patched HDBC-odbc build.** The unmodified HDBC-odbc revision below can return a NUL byte for a one-byte `Utf8` value such as `x`. The [installer](../.github/scripts/install-haskell-odbc) corrects the character buffer length check before building the package. Generated code cannot distinguish a corrupted byte from a real NUL.

The tested environment is Ubuntu 24.04 amd64 with GHC 9.4.7, `text`, `bytestring`, HDBC 2.4.0.4, [HDBC-odbc 2.6.0.0](https://github.com/hdbc/hdbc-odbc/tree/059a78a797f0ed3c0b3097b73f644e2012dc7efc) with that fix, unixODBC and [YDB ODBC 3.31.0](https://github.com/ydb-platform/ydb-cpp-sdk/releases/tag/v3.31.0). Run `bash .github/scripts/install-haskell-odbc` in a disposable Ubuntu environment to install the system packages and register the patched library with the system GHC.

## Generated API

Functions take a caller-owned `Database.HDBC.ODBC.Connection` followed by one argument per distinct parameter in first-use order. The [example queries](../examples/odbc/queries.sql) generate functions such as the following.

```haskell
upsertAuthor :: Connection -> Int64 -> Text -> Maybe Text -> IO ()
getAuthor :: Connection -> Int64 -> IO (Maybe GetAuthorRow)
listAuthors :: Connection -> IO [ListAuthorsRow]
```

`:one` returns `Nothing` for no rows and fails on a second row. `:many` reads all rows before returning. `:exec` returns unit. Each function prepares and finishes its statement, including on failure. The caller manages the connection, autocommit mode, commit, rollback and retries. To share a transaction, disable autocommit and pass the same connection to each call. See the [live example](../tests/examples/haskell/Main.hs).

`Int32`, `Int64`, `Bool` and `Double` keep their Haskell names. `Utf8` maps to `Text`, binary `String` to strict `ByteString`, and one optional layer to `Maybe`. Other types fail generation. In particular, HDBC-odbc reads `SQL_BIGINT` into a signed `Int64`, so the full `Uint64` range cannot round-trip. This also affects `COUNT(*)` results.

Use one data statement per named query. Use inferred parameter types or [`analyzer.parameters`](../examples/odbc/sqlc.yaml) instead of `DECLARE`. Each external parameter occurrence becomes a typed positional ODBC marker, with values bound separately. The generator rejects `sqlc.embed`, scripts, `:each`, `:multi` and `:execrows`.
