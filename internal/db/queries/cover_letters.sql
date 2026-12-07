-- name: UpsertCoverLetter :exec
INSERT INTO cover_letters (job_listing_id, cover_letter_text, cover_letter_pdf)
VALUES (?, ?, ?)
ON CONFLICT (job_listing_id) DO UPDATE SET
    cover_letter_text = excluded.cover_letter_text,
    cover_letter_pdf = excluded.cover_letter_pdf,
    updated_at = CURRENT_TIMESTAMP;

-- name: GetCoverLetter :one
SELECT * FROM cover_letters WHERE job_listing_id = ?;

-- name: DeleteCoverLetter :exec
DELETE FROM cover_letters WHERE job_listing_id = ?;
