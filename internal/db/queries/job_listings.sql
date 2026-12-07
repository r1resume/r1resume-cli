-- name: UpsertJobListing :exec
INSERT INTO job_listings (
    id, source_id, url, scraped_at, title, company_id, location_text,
    workplace_type, employment_type, posted_text, is_reposted, is_promoted,
    is_verified, applicant_activity_text, description_text, compensation_text,
    application_method, application_button_label, external_url
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (source, source_id) DO UPDATE SET
    url = excluded.url, scraped_at = excluded.scraped_at, title = excluded.title,
    company_id = excluded.company_id, location_text = excluded.location_text,
    workplace_type = excluded.workplace_type, employment_type = excluded.employment_type,
    posted_text = excluded.posted_text, is_reposted = excluded.is_reposted,
    is_promoted = excluded.is_promoted, is_verified = excluded.is_verified,
    applicant_activity_text = excluded.applicant_activity_text,
    description_text = excluded.description_text, compensation_text = excluded.compensation_text,
    application_method = excluded.application_method, application_button_label = excluded.application_button_label,
    external_url = excluded.external_url;

-- name: GetJobListing :one
SELECT job_listings.*,
    companies.name AS company_name,
    companies.url AS company_url,
    companies.industry AS company_industry,
    companies.size_text AS company_size_text,
    companies.employee_count_min AS company_employee_count_min,
    companies.employee_count_max AS company_employee_count_max,
    EXISTS (SELECT 1 FROM resumes WHERE resumes.job_listing_id = job_listings.id) AS is_tailored
FROM job_listings
LEFT JOIN companies ON companies.id = job_listings.company_id
WHERE job_listings.id = ?;

-- name: DeleteJobListing :exec
UPDATE job_listings SET is_deleted = TRUE WHERE id = ?;

-- name: MarkJobListingApplied :execrows
UPDATE job_listings SET applied_at = CURRENT_TIMESTAMP WHERE id = ? AND applied_at IS NULL;

-- name: ListJobListings :many
SELECT job_listings.id, job_listings.title, job_listings.location_text, job_listings.is_deleted,
    job_listings.applied_at IS NOT NULL AS is_applied,
    companies.name AS company_name,
    EXISTS (SELECT 1 FROM resumes WHERE resumes.job_listing_id = job_listings.id) AS is_tailored
FROM job_listings LEFT JOIN companies ON companies.id = job_listings.company_id
WHERE CASE CAST(sqlc.arg(status) AS TEXT)
    WHEN 'all' THEN TRUE
    WHEN 'applied' THEN job_listings.applied_at IS NOT NULL
    WHEN 'deleted' THEN job_listings.is_deleted = TRUE AND job_listings.applied_at IS NULL
    ELSE job_listings.is_deleted = FALSE AND job_listings.applied_at IS NULL
END
ORDER BY job_listings.scraped_at DESC, job_listings.id
LIMIT sqlc.arg(take) OFFSET sqlc.arg(skip);

-- name: ListJobListingsBySourceIDs :many
SELECT job_listings.id, job_listings.source_id, job_listings.title,
    companies.name AS company_name, job_listings.location_text,
    EXISTS (SELECT 1 FROM resumes WHERE resumes.job_listing_id = job_listings.id) AS is_tailored
FROM job_listings LEFT JOIN companies ON companies.id = job_listings.company_id
WHERE job_listings.is_deleted = FALSE
    AND job_listings.applied_at IS NULL
    AND job_listings.source_id IN (sqlc.slice('source_ids'));
