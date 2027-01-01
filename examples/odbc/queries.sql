-- name: UpsertAuthor :exec
UPSERT INTO odbc_authors (id, name, bio)
VALUES ($author_id, $name, $bio);

-- name: GetAuthor :one
SELECT * FROM odbc_authors WHERE id = $author_id;

-- name: ListAuthors :many
SELECT id, name FROM odbc_authors ORDER BY id;

-- name: FindAuthorByName :one
SELECT id FROM odbc_authors WHERE name = $name;

-- name: DeleteAuthor :one
DELETE FROM odbc_authors WHERE id = $author_id RETURNING id;

-- name: EchoValues :one
SELECT $number AS number, $flag AS flag, $payload AS payload,
       $score AS score, $number AS repeated;

-- name: CapturedValue :one
$f = () -> { RETURN $v; };
SELECT $f() AS value FROM odbc_authors WHERE$author_id = id;
