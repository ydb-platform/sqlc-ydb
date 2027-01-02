#include <sql.h>
#include <sqlext.h>
#include <stdio.h>
#include <stdbool.h>

// Inject failures only in this translation unit. All other calls go to unixODBC.
static SQLUSMALLINT fail_bind;
static SQLRETURN fetch_result = SQL_SUCCESS;
static bool duplicate;

static SQLRETURN fetch(SQLHSTMT stmt) {
    if (fetch_result != SQL_SUCCESS) return fetch_result;
    SQLRETURN rc = SQLFetch(stmt);
    return duplicate && rc == SQL_NO_DATA ? SQL_SUCCESS : rc;
}

#define SQLBindParameter(stmt, i, ...) \
    ((i) == fail_bind ? SQL_ERROR : SQLBindParameter(stmt, i, __VA_ARGS__))
#define SQLFetch(stmt) fetch(stmt)
#include "queries.h"

static bool visited;

#define REJECT_ROW(name) \
    static void reject_##name(const sqlc_row_##name *row, void *ctx) { \
        (void)row; (void)ctx; \
        fputs("unexpected callback for " #name "\n", stderr); \
        visited = true; \
    }
REJECT_ROW(GetAuthor)
REJECT_ROW(ListAuthors)
REJECT_ROW(FindAuthorByName)
REJECT_ROW(DeleteAuthor)
REJECT_ROW(CapturedValue)
REJECT_ROW(EchoValues)

#define EXPECT(call, expected) do { \
    if ((call) != (expected) || visited) { \
        fprintf(stderr, "%s did not return %s\n", #call, #expected); \
        return false; \
    } \
} while (0)

bool failure_cases(SQLHDBC db) {
    const sqlc_bytes x = {"x", 1};
    EXPECT(sqlc_UpsertAuthor(NULL, 3, x, x, NULL), SQLC_ERROR);
    EXPECT(sqlc_DeleteAuthor(db, 3, NULL, NULL, NULL), SQLC_ERROR);
    for (fail_bind = 1; fail_bind <= 4; ++fail_bind) {
        if (fail_bind == 1) {
            EXPECT(sqlc_GetAuthor(db, 3, reject_GetAuthor, NULL, NULL), SQLC_ERROR);
            EXPECT(sqlc_FindAuthorByName(db, x, reject_FindAuthorByName, NULL, NULL), SQLC_ERROR);
            EXPECT(sqlc_DeleteAuthor(db, 3, reject_DeleteAuthor, NULL, NULL), SQLC_ERROR);
        }
        if (fail_bind <= 2) {
            EXPECT(sqlc_CapturedValue(db, 7, 3, reject_CapturedValue, NULL, NULL), SQLC_ERROR);
        }
        if (fail_bind <= 3) EXPECT(sqlc_UpsertAuthor(db, 3, x, x, NULL), SQLC_ERROR);
        EXPECT(sqlc_EchoValues(db, 7, 1, x, NULL, reject_EchoValues, NULL, NULL), SQLC_ERROR);
    }
    fail_bind = 0;
    EXPECT(sqlc_GetAuthor(db, 3, reject_GetAuthor, NULL, NULL), SQLC_NO_ROWS);
    EXPECT(sqlc_UpsertAuthor(db, 3, x, x, NULL), SQLC_OK);
    duplicate = true;
    EXPECT(sqlc_GetAuthor(db, 3, reject_GetAuthor, NULL, NULL), SQLC_TOO_MANY_ROWS);
    EXPECT(sqlc_CapturedValue(db, 7, 3, reject_CapturedValue, NULL, NULL), SQLC_TOO_MANY_ROWS);
    EXPECT(sqlc_EchoValues(db, 7, 1, x, NULL, reject_EchoValues, NULL, NULL), SQLC_TOO_MANY_ROWS);
    EXPECT(sqlc_DeleteAuthor(db, 3, reject_DeleteAuthor, NULL, NULL), SQLC_TOO_MANY_ROWS);
    duplicate = false;
    EXPECT(sqlc_FindAuthorByName(db, x, reject_FindAuthorByName, NULL, NULL), SQLC_NO_ROWS);
    EXPECT(sqlc_CapturedValue(db, 7, 3, reject_CapturedValue, NULL, NULL), SQLC_NO_ROWS);
    EXPECT(sqlc_DeleteAuthor(db, 3, reject_DeleteAuthor, NULL, NULL), SQLC_NO_ROWS);
    fetch_result = SQL_NO_DATA;
    EXPECT(sqlc_EchoValues(db, 7, 1, x, NULL, reject_EchoValues, NULL, NULL), SQLC_NO_ROWS);
    fetch_result = SQL_ERROR;
    EXPECT(sqlc_ListAuthors(db, reject_ListAuthors, NULL, NULL), SQLC_ERROR);
    return true;
}
