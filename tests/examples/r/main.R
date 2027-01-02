source(commandArgs(trailingOnly = TRUE)[[1L]])

connect <- function() {
  DBI::dbConnect(odbc::odbc(), .connection_string = Sys.getenv("ODBC_CONNECTION_STRING"),
                 bigint = "integer64")
}

single_queries <- function(db) {
  low <- bit64::as.integer64("-9223372036854775807")
  high <- bit64::as.integer64("9223372036854775807")
  stopifnot(nrow(list_authors(db)) == 0L, is.null(get_author(db, low)))
  name <- "Книга 🌍"
  bio <- strrep("Я", 5000L)
  stopifnot(is.null(upsert_author(db, high, name, bio)))
  upsert_author(db, low, "x", NA_character_)
  row <- get_author(db, low)
  stopifnot(identical(row$id, low), identical(row$name, "x"), identical(row$bio, NA_character_))
  stopifnot(identical(captured_value(db, high, low)$value, high))
  row <- get_author(db, high)
  stopifnot(identical(row$id, high), identical(row$name, name), identical(row$bio, bio))
  rows <- list_authors(db)
  stopifnot(identical(rows$id, c(low, high)), identical(rows$name, c("x", name)))
  upsert_author(db, high, "x", NA_character_)
  duplicate <- tryCatch(find_author_by_name(db, "x"), error = conditionMessage)
  stopifnot(identical(duplicate, "find_author_by_name: expected at most one row"))
  stopifnot(identical(delete_author(db, high)$id, high), is.null(get_author(db, high)))
  upsert_author(db, low, "", "")
  row <- get_author(db, low)
  stopifnot(identical(row$name, ""), identical(row$bio, ""))

  echo <- function(number, flag, payload, score) {
    row <- echo_values(db, number, flag, payload, score)
    stopifnot(identical(row$number, number), identical(row$flag, flag),
              identical(row$payload[[1L]], payload), identical(row$score, score),
              identical(row$repeated, number))
  }
  echo(-2147483647L, TRUE, as.raw(c(0, 1, 128, 255)), 2.5)
  echo(2147483647L, FALSE, NULL, NA_real_)
  echo(0L, TRUE, raw(0), Inf)
  echo(-1L, FALSE, charToRaw("x"), -Inf)
  echo(1L, FALSE, as.raw(0:255), NaN)
}

transactions <- function(db) {
  tx <- connect()
  on.exit(DBI::dbDisconnect(tx))
  id <- bit64::as.integer64(2)
  failure <- tryCatch(DBI::dbWithTransaction(tx, {
    upsert_author(tx, id, "pending", NA_character_)
    stopifnot(identical(get_author(tx, id)$name, "pending"))
    stop("abort transaction")
  }), error = conditionMessage)
  stopifnot(identical(failure, "abort transaction"), is.null(get_author(db, id)))
  DBI::dbWithTransaction(tx, upsert_author(tx, id, "committed", NA_character_))
  stopifnot(identical(get_author(db, id)$name, "committed"))
}

main <- function() {
  db <- connect()
  on.exit(DBI::dbDisconnect(db))
  DBI::dbExecute(db, paste(readLines("examples/odbc/schema.sql"), collapse = "\n"))
  on.exit(DBI::dbExecute(db, "DROP TABLE odbc_authors"), add = TRUE, after = FALSE)
  single_queries(db)
  transactions(db)
}

main()
