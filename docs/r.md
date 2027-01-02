# R via YDB ODBC

Run `sqlc-ydb init --language r` or add the following target to a YDB entry in `sqlc.yaml`. Only `out` is required. Generation works offline without R.

```yaml
gen:
  r:
    out: r
    runtime: odbc
```

The [ODBC example](../examples/odbc/sqlc.yaml) generates [queries.R](../examples/odbc/r/queries.R). The [live test](../tests/examples/r/main.R) uses R 4.3, DBI, bit64, [odbc 1.7.2](https://github.com/cran/odbc/tree/1.7.2), unixODBC and [YDB ODBC 3.31.0](https://github.com/ydb-platform/ydb-cpp-sdk/releases/tag/v3.31.0) on Ubuntu 24.04 amd64. Use a UTF-8 locale. Pin `odbc` to 1.7.2 because parameterized calls use its internal `result_describe_parameters` function to supply the analyzed types. Without metadata this package assumes `VARCHAR(255)` for every marker.

Leave `AnsiSQL=0` (the YDB ODBC default) in the connection settings. With `AnsiSQL=1`, the driver can report a joined column such as `x.id` as `id`, causing the generated function to reject the result.

```r
source("r/queries.R")
db <- DBI::dbConnect(odbc::odbc(), .connection_string = Sys.getenv("ODBC_CONNECTION_STRING"),
                     bigint = "integer64")
tryCatch({
  id <- bit64::as.integer64("9223372036854775807")
  upsert_author(db, id, "Ada", NA_character_)
  author <- get_author(db, id)
  if (!is.null(author)) print(author$name)
}, finally = DBI::dbDisconnect(db))
```

Functions take a caller-owned connection and one scalar per distinct parameter in first-use order. Function and argument names use snake_case. `:one` returns a one-row data frame or `NULL` for no match and fails on a second row. `:many` returns a data frame with all rows. Column names match the YDB result. `:exec` returns invisible `NULL`. Each call clears its DBI result on exit. Use `DBI::dbWithTransaction` with the same connection across calls. The caller controls retries.

The `odbc` package allows one active result per connection. Starting a generated query cancels any open result on that connection. Finish reading it and call `DBI::dbClearResult()` first, or use a separate connection for interleaved reads.

| YDB type | R input | R result column |
| --- | --- | --- |
| `Int32` | integer | integer |
| `Int64` | `bit64::integer64` | `integer64` |
| `Bool` | logical | logical |
| `Double` | double | double |
| `Utf8` | character | character |
| `String` | raw vector | blob, extract bytes with `[[i]]` |

For optional values, use a typed `NA` such as `NA_character_` or `bit64::NA_integer64_`. For optional binary values, `NULL` means missing and `raw(0)` means empty.

R reserves the lowest `Int32` and bit64 reserves the lowest `Int64` for missing values. Use the ranges −2147483647 to 2147483647 and −9223372036854775807 to 9223372036854775807. Required columns reject missing values. For optional columns the driver cannot distinguish the excluded minima from SQL NULL. Construct large integers from decimal strings to avoid double rounding. R character strings cannot contain NUL and the driver truncates text at that byte. Use YDB `String` for such data. See [ODBC query limits](compatibility.md#odbc-queries).
