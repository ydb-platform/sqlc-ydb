# C via YDB ODBC

Run `sqlc-ydb init --language c` or add this target to a YDB entry in `sqlc.yaml`.

```yaml
gen:
  c:
    out: c
    runtime: odbc
```

Only `out` is required. Run `sqlc-ydb generate -f examples/odbc/sqlc.yaml` from the repository root to reproduce [queries.h](../examples/odbc/c/queries.h). Generation runs offline without a C compiler or ODBC driver.

## Dependencies

Include `queries.h` in a C11 translation unit and link with `-lodbc`. The [live example](../tests/examples/c/main.c) uses GCC, unixODBC development headers and [YDB ODBC 3.31.0](https://github.com/ydb-platform/ydb-cpp-sdk/releases/tag/v3.31.0) on Ubuntu 24.04 amd64.

## Generated API

Functions take a connected `SQLHDBC` followed by typed parameters in first-use order. A repeated parameter has one argument. Reads also take a row callback and a context pointer. The last argument is an optional diagnostic buffer.

```c
#include "queries.h"
#include <stdio.h>

static void print_name(const sqlc_row_GetAuthor *row, void *ctx) {
    fwrite(row->col_name.data, 1, (size_t)row->col_name.len, ctx);
}

sqlc_status save_and_read(SQLHDBC db, sqlc_error *error) {
    sqlc_bytes name = {"Ada", 3};
    sqlc_bytes bio = {0};
    sqlc_status status = sqlc_UpsertAuthor(db, 1, name, bio, error);
    if (status != SQLC_OK) return status;
    return sqlc_GetAuthor(db, 1, print_name, stdout, error);
}
```

| Command | Behavior |
| --- | --- |
| `:exec` | Returns `SQLC_OK` on success, including a write that affects no rows. |
| `:one` | Calls the callback once and returns `SQLC_OK` for exactly one row. Returns `SQLC_NO_ROWS` or `SQLC_TOO_MANY_ROWS` without calling it otherwise. |
| `:many` | Calls the callback for each row in order. Returns `SQLC_OK` on completion, including an empty result. Earlier callbacks may already have run if a later row fails. |

The row and its byte buffers are valid only during the callback. Copy any values you need afterwards. Functions release their statement and row buffers before returning. The caller manages the connection, transaction boundaries and retries. To share a transaction, disable autocommit, pass the same connection to each call and finish with `SQLEndTran`.

`SQLC_ERROR` reports execution, conversion or argument errors, including a result truncated by YDB. When available, `sqlc_error.state` and `sqlc_error.message` contain the first ODBC diagnostic. The buffer is cleared at the start of each call. Pass `NULL` to omit it.

## Types and names

| YQL | C |
| --- | --- |
| `Int32` | `SQLINTEGER` |
| `Int64` | `SQLBIGINT` |
| `Bool` | `SQLCHAR` with value 0 or 1 |
| `Double` | `SQLDOUBLE` |
| `Utf8`, `String` | `sqlc_bytes` with `const char *data` and `SQLLEN len` in bytes |

For nullable scalars, pass a pointer or `NULL`. Read the `is_null` flag before using a nullable field's `value`. For text and binary fields, `{NULL, 0}` represents SQL NULL and `{"", 0}` represents an empty value. Use explicit byte lengths, including embedded NULs. Text uses UTF-8.

Names keep their original spelling after the `sqlc_` function, `sqlc_row_` type, `p_` parameter or `col_` field prefix. Use ASCII letters, digits and underscores. Alias conflicting columns explicitly. A query supports up to 32767 parameters and 32767 columns. See [ODBC query limits](compatibility.md#odbc-queries).
