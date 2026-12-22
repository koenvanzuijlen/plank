-- name: ListGenresForGame :many
SELECT
  ge.*
FROM
  genres ge
  JOIN game_genres gg ON gg.genre_id = ge.id
WHERE
  gg.game_id = ?
ORDER BY
  ge.name;

-- name: UpsertGenre :one
INSERT INTO
  genres (igdb_id, fetched_at, name)
VALUES
  (?, ?, ?)
ON CONFLICT (igdb_id) DO UPDATE
SET
  fetched_at = excluded.fetched_at,
  name = excluded.name
RETURNING
  *;

-- name: CreateGameGenre :exec
INSERT INTO
  game_genres (game_id, genre_id)
VALUES
  (?, ?)
ON CONFLICT (game_id, genre_id) DO NOTHING;

-- name: DeleteGameGenres :exec
DELETE FROM game_genres
WHERE
  game_id = ?;

-- name: ListGenres :many
SELECT
  *
FROM
  genres
ORDER BY
  name;

-- name: ListGameIDsByGenreIGDBID :many
SELECT
  gg.game_id
FROM
  game_genres gg
  JOIN genres ge ON ge.id = gg.genre_id
WHERE
  ge.igdb_id = ?;

-- name: ListGenreNamesForGameIDs :many
SELECT
  gg.game_id,
  ge.name
FROM
  game_genres gg
  JOIN genres ge ON ge.id = gg.genre_id
WHERE
  gg.game_id IN (sqlc.slice(game_ids))
ORDER BY
  gg.game_id,
  ge.name;
