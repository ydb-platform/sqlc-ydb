-- name: Lookup :many
SELECT * FROM contacts
WHERE email = sqlc.arg(search) OR nickname = $search
ORDER BY id;
