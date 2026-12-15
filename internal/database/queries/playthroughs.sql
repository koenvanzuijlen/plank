-- name: ListPlaythroughsForUserID :many
SELECT
  sqlc.embed(pt),
  p.name AS platform_name,
  p.igdb_id AS platform_igdb_id
FROM
  playthroughs pt
  JOIN user_games ug ON ug.id = pt.user_game_id
  LEFT JOIN platforms p ON pt.platform_id = p.id
WHERE
  ug.user_id = ?
ORDER BY
  pt.started_at ASC NULLS LAST,
  pt.id;

-- name: ListPlaythroughsForUserGameID :many
SELECT
  sqlc.embed(pt),
  p.name AS platform_name,
  p.igdb_id AS platform_igdb_id
FROM
  playthroughs pt
  LEFT JOIN platforms p ON pt.platform_id = p.id
WHERE
  pt.user_game_id = ?
ORDER BY
  pt.started_at DESC,
  pt.id DESC;

-- name: ListPlaythroughDates :many
SELECT
  pt.user_game_id,
  pt.started_at,
  pt.finished_at
FROM
  playthroughs pt
  JOIN user_games ug ON pt.user_game_id = ug.id
WHERE
  ug.user_id = ?;

-- name: GetPlaythrough :one
SELECT
  *
FROM
  playthroughs
WHERE
  id = ?
  AND user_game_id = ?;

-- name: CountPlayingPlaythroughs :one
SELECT
  COUNT(*)
FROM
  playthroughs
WHERE
  user_game_id = ?
  AND outcome = 'playing';

-- name: CreatePlaythrough :one
INSERT INTO
  playthroughs (
    user_game_id,
    platform_id,
    name,
    started_at,
    outcome
  )
VALUES
  (?, ?, ?, ?, 'playing')
RETURNING
  *;

-- name: UpdatePlaythroughOutcome :exec
UPDATE playthroughs
SET
  outcome = ?,
  finished_at = ?
WHERE
  id = ?;

-- name: UpdatePlaythroughDetails :exec
UPDATE playthroughs
SET
  platform_id = ?,
  name = ?,
  started_at = ?,
  finished_at = ?
WHERE
  id = ?;

-- name: DeletePlaythrough :execrows
DELETE FROM playthroughs
WHERE
  id = ?
  AND user_game_id = ?;

-- name: ListPlaythroughsInPeriod :many
SELECT
  sqlc.embed(pt),
  sqlc.embed(g),
  ug.rating,
  p.name AS platform_name
FROM
  playthroughs pt
  JOIN user_games ug ON pt.user_game_id = ug.id
  JOIN games g ON ug.game_id = g.id
  LEFT JOIN platforms p ON pt.platform_id = p.id
WHERE
  ug.user_id = sqlc.arg(user_id)
  AND (
    pt.started_at < sqlc.arg(period_end)
    OR (
      pt.started_at IS NULL
      AND pt.finished_at < sqlc.arg(period_end)
    )
  )
  AND (
    pt.finished_at >= sqlc.arg(period_start)
    OR (
      pt.finished_at IS NULL
      AND (
        pt.outcome = 'playing'
        OR pt.started_at >= sqlc.arg(period_start)
      )
    )
  )
ORDER BY
  pt.id;

-- name: ListCompletedPlaythroughFinishDates :many
SELECT
  pt.finished_at
FROM
  playthroughs pt
  JOIN user_games ug ON pt.user_game_id = ug.id
WHERE
  ug.user_id = ?
  AND pt.outcome = 'completed'
  AND pt.finished_at IS NOT NULL
ORDER BY
  pt.finished_at;
