-- name: CreateScreenshot :one
INSERT INTO screenshots (job_listing_id, image_data, filename)
VALUES (?, ?, ?)
RETURNING *;

-- name: ListScreenshots :many
SELECT * FROM screenshots
WHERE job_listing_id = ?
ORDER BY id;

-- name: DeleteScreenshot :exec
DELETE FROM screenshots WHERE id = ?;

-- name: DeleteScreenshots :exec
DELETE FROM screenshots WHERE job_listing_id = ?;
