CREATE TABLE IF NOT EXISTS companies (
    id TEXT PRIMARY KEY,
    source TEXT NOT NULL DEFAULT 'linkedin' CHECK (source = 'linkedin'),
    source_id TEXT NOT NULL,
    name TEXT NOT NULL,
    url TEXT,
    industry TEXT,
    size_text TEXT,
    employee_count_min INTEGER,
    employee_count_max INTEGER,
    scraped_at TEXT NOT NULL,
    UNIQUE (source, source_id)
);

CREATE TABLE IF NOT EXISTS job_listings (
    id TEXT PRIMARY KEY,
    source TEXT NOT NULL DEFAULT 'linkedin' CHECK (source = 'linkedin'),
    source_id TEXT NOT NULL,
    url TEXT NOT NULL,
    scraped_at TEXT NOT NULL,
    title TEXT NOT NULL,
    company_id TEXT REFERENCES companies(id),
    location_text TEXT,
    workplace_type TEXT,
    employment_type TEXT,
    posted_text TEXT,
    is_reposted BOOLEAN,
    is_promoted BOOLEAN,
    is_verified BOOLEAN,
    applicant_activity_text TEXT,
    description_text TEXT,
    compensation_text TEXT,
    application_method TEXT,
    application_button_label TEXT,
    external_url TEXT,
    applied_at TIMESTAMP,
    is_deleted BOOLEAN NOT NULL DEFAULT FALSE,
    UNIQUE (source, source_id)
);

CREATE INDEX IF NOT EXISTS job_listings_company_id_idx ON job_listings(company_id);

CREATE TABLE IF NOT EXISTS screenshots (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    job_listing_id TEXT NOT NULL,
    image_data BLOB NOT NULL,
    filename TEXT,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (job_listing_id) REFERENCES job_listings(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS screenshots_job_listing_id_idx
    ON screenshots(job_listing_id);

CREATE TABLE IF NOT EXISTS resumes (
    job_listing_id TEXT PRIMARY KEY NOT NULL,
    resume_json TEXT NOT NULL,
    resume_pdf BLOB NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (job_listing_id) REFERENCES job_listings(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS cover_letters (
    job_listing_id TEXT PRIMARY KEY NOT NULL,
    cover_letter_text TEXT NOT NULL,
    cover_letter_pdf BLOB NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (job_listing_id) REFERENCES job_listings(id) ON DELETE CASCADE
);
