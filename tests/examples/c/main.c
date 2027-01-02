#include "queries.h"

#include <math.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define BYTES(s) ((sqlc_bytes){(s), (SQLLEN)(sizeof(s) - 1)})
#define NULL_BYTES ((sqlc_bytes){0})

#define CHECK(condition) do { \
    if (!(condition)) { \
        fprintf(stderr, "line %d: %s\n", __LINE__, #condition); \
        return false; \
    } \
} while (0)

#define EXPECT_STATUS(query, expected) do { \
    sqlc_status status = (query); \
    if (status != (expected)) { \
        fprintf(stderr, "line %d: expected status %d, got %d [%s] %s\n", \
                __LINE__, (expected), status, (char *)error.state, (char *)error.message); \
        return false; \
    } \
} while (0)

static bool odbc_ok(SQLRETURN status, SQLSMALLINT type, SQLHANDLE handle, const char *action) {
    if (SQL_SUCCEEDED(status)) {
        return true;
    }
    SQLCHAR state[6] = {0};
    SQLCHAR message[SQL_MAX_MESSAGE_LENGTH + 1] = {0};
    SQLGetDiagRec(type, handle, 1, state, NULL, message, sizeof(message), NULL);
    fprintf(stderr, "%s: ODBC status %d [%s] %s\n", action, status, (char *)state, (char *)message);
    return false;
}

static SQLHDBC connect(SQLHENV env, const char *dsn) {
    SQLHDBC db;
    if (!odbc_ok(SQLAllocHandle(SQL_HANDLE_DBC, env, &db), SQL_HANDLE_ENV, env,
                 "allocate connection")) {
        return SQL_NULL_HDBC;
    }
    if (!odbc_ok(SQLDriverConnect(db, NULL, (SQLCHAR *)dsn, SQL_NTS, NULL, 0, NULL,
                                 SQL_DRIVER_NOPROMPT),
                 SQL_HANDLE_DBC, db, "connect")) {
        SQLFreeHandle(SQL_HANDLE_DBC, db);
        return SQL_NULL_HDBC;
    }
    return db;
}

static void disconnect(SQLHDBC db) {
    SQLDisconnect(db);
    SQLFreeHandle(SQL_HANDLE_DBC, db);
}

static bool execute(SQLHDBC db, const char *sql) {
    SQLHSTMT stmt;
    if (!odbc_ok(SQLAllocHandle(SQL_HANDLE_STMT, db, &stmt), SQL_HANDLE_DBC, db,
                 "allocate statement")) {
        return false;
    }
    bool ok = odbc_ok(SQLExecDirect(stmt, (SQLCHAR *)sql, SQL_NTS), SQL_HANDLE_STMT, stmt, sql);
    SQLFreeHandle(SQL_HANDLE_STMT, stmt);
    return ok;
}

static bool same_bytes(sqlc_bytes actual, sqlc_bytes expected) {
    if (!actual.data || !expected.data) {
        return actual.data == expected.data && actual.len == expected.len;
    }
    return actual.len == expected.len && memcmp(actual.data, expected.data, (size_t)expected.len) == 0;
}

struct author {
    SQLBIGINT id;
    sqlc_bytes name;
    sqlc_bytes bio;
    bool matched;
};

static void check_author(const sqlc_row_GetAuthor *row, void *ctx) {
    struct author *expected = ctx;
    expected->matched = row->col_id == expected->id && same_bytes(row->col_name, expected->name) &&
                        same_bytes(row->col_bio, expected->bio);
}

static bool get_author(SQLHDBC db, SQLBIGINT id, sqlc_bytes name, sqlc_bytes bio) {
    sqlc_error error = {0};
    struct author expected = {id, name, bio, false};
    EXPECT_STATUS(sqlc_GetAuthor(db, id, check_author, &expected, &error), SQLC_OK);
    CHECK(expected.matched);
    return true;
}

struct author_list {
    const struct author *authors;
    size_t count;
    size_t seen;
    bool matched;
};

static void check_list_author(const sqlc_row_ListAuthors *row, void *ctx) {
    struct author_list *list = ctx;
    if (list->seen < list->count) {
        const struct author *expected = &list->authors[list->seen];
        list->matched &= row->col_id == expected->id && same_bytes(row->col_name, expected->name);
    }
    ++list->seen;
}

static void read_found_id(const sqlc_row_FindAuthorByName *row, void *ctx) {
    *(SQLBIGINT *)ctx = row->col_id;
}

static void read_deleted_id(const sqlc_row_DeleteAuthor *row, void *ctx) {
    *(SQLBIGINT *)ctx = row->col_id;
}

static void read_captured_value(const sqlc_row_CapturedValue *row, void *ctx) {
    *(SQLBIGINT *)ctx = row->col_value;
}

struct echo {
    SQLINTEGER number;
    SQLCHAR flag;
    sqlc_bytes payload;
    const SQLDOUBLE *score;
    bool matched;
};

static void check_echo(const sqlc_row_EchoValues *row, void *ctx) {
    struct echo *expected = ctx;
    expected->matched = row->col_number == expected->number && row->col_repeated == expected->number &&
                        row->col_flag == expected->flag && same_bytes(row->col_payload, expected->payload) &&
                        (expected->score ? !row->col_score.is_null && row->col_score.value == *expected->score
                                         : row->col_score.is_null);
}

static bool echo_values(SQLHDBC db) {
    char binary[12000];
    for (size_t i = 0; i < sizeof(binary); i += 4) {
        memcpy(binary + i, "\0\1\200\377", 4);
    }
    const SQLDOUBLE finite = 2.5;
    const SQLDOUBLE positive = INFINITY;
    const SQLDOUBLE negative = -INFINITY;
    struct echo cases[] = {
        {INT32_MIN, 1, {binary, sizeof(binary)}, &finite, false},
        {INT32_MAX, 0, NULL_BYTES, NULL, false},
        {0, 1, BYTES(""), &positive, false},
        {-1, 0, BYTES("x"), &negative, false},
    };

    sqlc_error error = {0};
    for (size_t i = 0; i < sizeof(cases) / sizeof(cases[0]); ++i) {
        struct echo *sample = &cases[i];
        EXPECT_STATUS(sqlc_EchoValues(db, sample->number, sample->flag, sample->payload,
                                     sample->score, check_echo, sample, &error), SQLC_OK);
        CHECK(sample->matched);
    }
    return true;
}

static void unexpected_author(const sqlc_row_GetAuthor *row, void *ctx) {
    (void)row;
    *(bool *)ctx = true;
}

static bool single_queries(SQLHDBC db) {
    sqlc_error error = {0};
    struct author_list empty = {NULL, 0, 0, true};
    EXPECT_STATUS(sqlc_ListAuthors(db, check_list_author, &empty, &error), SQLC_OK);
    CHECK(empty.seen == 0);
    bool called = false;
    EXPECT_STATUS(sqlc_GetAuthor(db, 1, unexpected_author, &called, &error), SQLC_NO_ROWS);
    CHECK(!called);
    EXPECT_STATUS(sqlc_UpsertAuthor(db, 1, NULL_BYTES, NULL_BYTES, &error), SQLC_ERROR);
    EXPECT_STATUS(sqlc_UpsertAuthor(db, 1, BYTES("x"), ((sqlc_bytes){NULL, 1}), &error), SQLC_ERROR);
    EXPECT_STATUS(sqlc_UpsertAuthor(db, 1, ((sqlc_bytes){"x", -1}), NULL_BYTES, &error), SQLC_ERROR);

    char long_text[15000];
    for (size_t i = 0; i < sizeof(long_text); i += 3) {
        memcpy(long_text + i, "Я\0", 3);
    }
    sqlc_bytes name = BYTES("Книга 🌍 '); DROP TABLE odbc_authors; --");
    sqlc_bytes bio = {long_text, sizeof(long_text)};
    EXPECT_STATUS(sqlc_UpsertAuthor(db, INT64_MAX, name, bio, &error), SQLC_OK);
    EXPECT_STATUS(sqlc_UpsertAuthor(db, INT64_MIN, BYTES("x"), NULL_BYTES, &error), SQLC_OK);
    CHECK(get_author(db, INT64_MIN, BYTES("x"), NULL_BYTES));
    CHECK(get_author(db, INT64_MAX, name, bio));

    SQLBIGINT value = 0;
    EXPECT_STATUS(sqlc_CapturedValue(db, 42, INT64_MIN, read_captured_value, &value, &error), SQLC_OK);
    CHECK(value == 42);
    EXPECT_STATUS(sqlc_FindAuthorByName(db, name, read_found_id, &value, &error), SQLC_OK);
    CHECK(value == INT64_MAX);
    const struct author authors[] = {
        {INT64_MIN, BYTES("x"), NULL_BYTES, false},
        {INT64_MAX, name, bio, false},
    };
    struct author_list list = {authors, sizeof(authors) / sizeof(authors[0]), 0, true};
    EXPECT_STATUS(sqlc_ListAuthors(db, check_list_author, &list, &error), SQLC_OK);
    CHECK(list.seen == list.count && list.matched);

    EXPECT_STATUS(sqlc_UpsertAuthor(db, INT64_MAX, BYTES("x"), NULL_BYTES, &error), SQLC_OK);
    value = 0;
    EXPECT_STATUS(sqlc_FindAuthorByName(db, BYTES("x"), read_found_id, &value, &error), SQLC_TOO_MANY_ROWS);
    CHECK(value == 0);
    EXPECT_STATUS(sqlc_DeleteAuthor(db, INT64_MAX, read_deleted_id, &value, &error), SQLC_OK);
    CHECK(value == INT64_MAX);
    EXPECT_STATUS(sqlc_GetAuthor(db, INT64_MAX, unexpected_author, &called, &error), SQLC_NO_ROWS);
    CHECK(!called);

    EXPECT_STATUS(sqlc_UpsertAuthor(db, INT64_MIN, BYTES(""), BYTES("\0"), &error), SQLC_OK);
    CHECK(get_author(db, INT64_MIN, BYTES(""), BYTES("\0")));
    CHECK(echo_values(db));
    return true;
}

static bool transactions(SQLHDBC db, SQLHDBC tx) {
    sqlc_error error = {0};
    CHECK(odbc_ok(SQLSetConnectAttr(tx, SQL_ATTR_AUTOCOMMIT, (SQLPOINTER)SQL_AUTOCOMMIT_OFF, 0),
                  SQL_HANDLE_DBC, tx, "disable autocommit"));
    EXPECT_STATUS(sqlc_UpsertAuthor(tx, 2, BYTES("pending"), NULL_BYTES, &error), SQLC_OK);
    CHECK(get_author(tx, 2, BYTES("pending"), NULL_BYTES));
    CHECK(odbc_ok(SQLEndTran(SQL_HANDLE_DBC, tx, SQL_ROLLBACK), SQL_HANDLE_DBC, tx, "rollback"));
    bool called = false;
    EXPECT_STATUS(sqlc_GetAuthor(db, 2, unexpected_author, &called, &error), SQLC_NO_ROWS);
    CHECK(!called);
    EXPECT_STATUS(sqlc_UpsertAuthor(tx, 2, BYTES("committed"), NULL_BYTES, &error), SQLC_OK);
    CHECK(odbc_ok(SQLEndTran(SQL_HANDLE_DBC, tx, SQL_COMMIT), SQL_HANDLE_DBC, tx, "commit"));
    CHECK(get_author(db, 2, BYTES("committed"), NULL_BYTES));
    return true;
}

static bool missing_table(SQLHDBC db) {
    sqlc_error error = {0};
    EXPECT_STATUS(sqlc_UpsertAuthor(db, 1, BYTES("x"), NULL_BYTES, &error), SQLC_ERROR);
    CHECK(error.state[0] && error.message[0]);
    return true;
}

bool failure_cases(SQLHDBC db);

static bool run(SQLHENV env, const char *dsn, const char *schema) {
    SQLHDBC db = connect(env, dsn);
    if (!db) {
        return false;
    }

    bool ok = execute(db, schema);
    if (ok) {
        ok = single_queries(db) && failure_cases(db);
        if (ok) {
            SQLHDBC tx = connect(env, dsn);
            ok = tx && transactions(db, tx);
            if (tx) {
                if (!ok) {
                    SQLEndTran(SQL_HANDLE_DBC, tx, SQL_ROLLBACK);
                }
                disconnect(tx);
            }
        }
        ok = execute(db, "DROP TABLE odbc_authors") && ok && missing_table(db);
    }

    disconnect(db);
    return ok;
}

int main(int argc, char **argv) {
    const char *dsn = getenv("ODBC_CONNECTION_STRING");
    if (argc != 2 || !dsn) {
        fputs("expected schema SQL and ODBC_CONNECTION_STRING\n", stderr);
        return EXIT_FAILURE;
    }
    SQLHENV env;
    if (!SQL_SUCCEEDED(SQLAllocHandle(SQL_HANDLE_ENV, SQL_NULL_HANDLE, &env))) {
        fputs("could not allocate ODBC environment\n", stderr);
        return EXIT_FAILURE;
    }
    bool ok = odbc_ok(SQLSetEnvAttr(env, SQL_ATTR_ODBC_VERSION, (SQLPOINTER)SQL_OV_ODBC3, 0),
                      SQL_HANDLE_ENV, env, "set ODBC version") &&
              run(env, dsn, argv[1]);
    SQLFreeHandle(SQL_HANDLE_ENV, env);
    return ok ? EXIT_SUCCESS : EXIT_FAILURE;
}
