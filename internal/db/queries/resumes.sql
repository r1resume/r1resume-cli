-- name: UpsertResume :exec
INSERT INTO resumes (job_listing_id, resume_json, resume_pdf)
VALUES (?, ?, ?)
ON CONFLICT (job_listing_id) DO UPDATE SET
    resume_json = excluded.resume_json,
    resume_pdf = excluded.resume_pdf,
    updated_at = CURRENT_TIMESTAMP;

-- name: GetResume :one
SELECT * FROM resumes WHERE job_listing_id = ?;

-- name: DeleteResume :exec
DELETE FROM resumes WHERE job_listing_id = ?;
