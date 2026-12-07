-- name: UpsertCompany :one
INSERT INTO companies (id, source_id, name, url, industry, size_text, employee_count_min, employee_count_max, scraped_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (source, source_id) DO UPDATE SET
    name = excluded.name,
    url = COALESCE(excluded.url, companies.url),
    industry = COALESCE(excluded.industry, companies.industry),
    size_text = COALESCE(excluded.size_text, companies.size_text),
    employee_count_min = CASE WHEN excluded.size_text IS NOT NULL THEN excluded.employee_count_min ELSE companies.employee_count_min END,
    employee_count_max = CASE WHEN excluded.size_text IS NOT NULL THEN excluded.employee_count_max ELSE companies.employee_count_max END,
    scraped_at = excluded.scraped_at
RETURNING id;

-- name: GetCompany :one
SELECT * FROM companies WHERE id = ?;

-- name: ListCompanies :many
SELECT * FROM companies ORDER BY name, id;
