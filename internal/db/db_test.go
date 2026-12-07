package db

import (
	"context"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func TestInitKeepsConnectionSettingsOnExistingDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "database.db")
	for i := 0; i < 2; i++ {
		pool, err := Init(WithPath(path))
		if err != nil {
			t.Fatal(err)
		}
		var foreignKeys, busyTimeout int
		err = pool.QueryRow("PRAGMA foreign_keys").Scan(&foreignKeys)
		if err != nil {
			t.Fatal(err)
		}
		err = pool.QueryRow("PRAGMA busy_timeout").Scan(&busyTimeout)
		if err != nil {
			t.Fatal(err)
		}
		if foreignKeys != 1 || busyTimeout != 5000 {
			t.Fatalf("connection settings: foreign_keys=%d, busy_timeout=%d", foreignKeys, busyTimeout)
		}
		err = pool.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestUpsertsPreserveInternalIDsBySourceID(t *testing.T) {
	pool, err := Init(WithPath(":memory:"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = pool.Close()
	}()

	ctx := context.Background()
	queries := New(pool)
	companyID, err := queries.UpsertCompany(ctx, UpsertCompanyParams{
		ID:        "company1",
		SourceID:  "acme",
		Name:      "Acme",
		ScrapedAt: "2026-01-01T00:00:00Z",
	})
	if err != nil {
		t.Fatal(err)
	}
	if companyID != "company1" {
		t.Fatalf("expected company1, got %q", companyID)
	}
	company, err := queries.GetCompany(ctx, companyID)
	if err != nil {
		t.Fatal(err)
	}
	if company.Source != "linkedin" {
		t.Fatalf("expected default company source linkedin, got %q", company.Source)
	}

	companyID, err = queries.UpsertCompany(ctx, UpsertCompanyParams{
		ID:        "otherco",
		SourceID:  "acme",
		Name:      "Acme Updated",
		ScrapedAt: "2026-01-02T00:00:00Z",
	})
	if err != nil {
		t.Fatal(err)
	}
	if companyID != "company1" {
		t.Fatalf("company ID changed during upsert: %q", companyID)
	}

	err = queries.UpsertJobListing(ctx, UpsertJobListingParams{
		ID:        "job0001",
		SourceID:  "123",
		Url:       "https://www.linkedin.com/jobs/view/123/",
		ScrapedAt: "2026-01-01T00:00:00Z",
		Title:     "Engineer",
		CompanyID: &companyID,
	})
	if err != nil {
		t.Fatal(err)
	}

	err = queries.UpsertJobListing(ctx, UpsertJobListingParams{
		ID:        "otherjob",
		SourceID:  "123",
		Url:       "https://www.linkedin.com/jobs/view/123/",
		ScrapedAt: "2026-01-02T00:00:00Z",
		Title:     "Engineer Updated",
		CompanyID: &companyID,
	})
	if err != nil {
		t.Fatal(err)
	}

	listing, err := queries.GetJobListing(ctx, "job0001")
	if err != nil {
		t.Fatal(err)
	}
	if listing.ID != "job0001" || listing.Title != "Engineer Updated" {
		t.Fatalf("unexpected listing after upsert: %+v", listing)
	}
	if listing.CompanyName == nil || *listing.CompanyName != "Acme Updated" {
		t.Fatalf("unexpected company name: %v", listing.CompanyName)
	}

	err = queries.UpsertCoverLetter(ctx, UpsertCoverLetterParams{
		JobListingID:    "job0001",
		CoverLetterText: "Dear hiring manager,\n\nI am excited to apply.",
		CoverLetterPdf:  []byte("cover letter pdf"),
	})
	if err != nil {
		t.Fatal(err)
	}
	coverLetter, err := queries.GetCoverLetter(ctx, "job0001")
	if err != nil {
		t.Fatal(err)
	}
	if coverLetter.CoverLetterText != "Dear hiring manager,\n\nI am excited to apply." {
		t.Fatalf("unexpected cover letter text: %q", coverLetter.CoverLetterText)
	}
}

func TestListJobListingsPagination(t *testing.T) {
	pool, err := Init(WithPath(":memory:"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = pool.Close()
	}()

	ctx := context.Background()
	queries := New(pool)
	for _, listing := range []UpsertJobListingParams{
		{ID: "job0001", SourceID: "1", ScrapedAt: "2026-01-01T00:00:00Z", Title: "First"},
		{ID: "job0002", SourceID: "2", ScrapedAt: "2026-01-02T00:00:00Z", Title: "Second"},
		{ID: "job0003", SourceID: "3", ScrapedAt: "2026-01-03T00:00:00Z", Title: "Third"},
	} {
		err = queries.UpsertJobListing(ctx, listing)
		if err != nil {
			t.Fatal(err)
		}
	}

	listings, err := queries.ListJobListings(ctx, ListJobListingsParams{Skip: 1, Take: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(listings) != 1 || listings[0].ID != "job0002" {
		t.Fatalf("unexpected paginated listings: %+v", listings)
	}

	listings, err = queries.ListJobListings(ctx, ListJobListingsParams{Take: -1})
	if err != nil {
		t.Fatal(err)
	}
	if len(listings) != 3 {
		t.Fatalf("expected all listings with unlimited take, got %d", len(listings))
	}
}

func TestSavedRecordsPreservedWithDeletedJobListing(t *testing.T) {
	pool, err := Init(WithPath(":memory:"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = pool.Close()
	}()

	ctx := context.Background()
	queries := New(pool)
	err = queries.UpsertJobListing(ctx, UpsertJobListingParams{
		ID:        "job0001",
		SourceID:  "1",
		Url:       "https://www.linkedin.com/jobs/view/1/",
		ScrapedAt: "2026-01-01T00:00:00Z",
		Title:     "Engineer",
	})
	if err != nil {
		t.Fatal(err)
	}

	filename := "application.png"
	screenshot, err := queries.CreateScreenshot(ctx, CreateScreenshotParams{
		JobListingID: "job0001",
		ImageData:    []byte("image data"),
		Filename:     &filename,
	})
	if err != nil {
		t.Fatal(err)
	}
	if screenshot.ID == 0 || screenshot.JobListingID != "job0001" || string(screenshot.ImageData) != "image data" {
		t.Fatalf("unexpected screenshot: %+v", screenshot)
	}

	screenshots, err := queries.ListScreenshots(ctx, "job0001")
	if err != nil {
		t.Fatal(err)
	}
	if len(screenshots) != 1 || screenshots[0].ID != screenshot.ID {
		t.Fatalf("unexpected screenshots: %+v", screenshots)
	}

	err = queries.DeleteScreenshot(ctx, screenshot.ID)
	if err != nil {
		t.Fatal(err)
	}

	screenshot, err = queries.CreateScreenshot(ctx, CreateScreenshotParams{
		JobListingID: "job0001",
		ImageData:    []byte("image data"),
	})
	if err != nil {
		t.Fatal(err)
	}

	err = queries.UpsertResume(ctx, UpsertResumeParams{
		JobListingID: "job0001", ResumeJson: "{}", ResumePdf: []byte("resume pdf"),
	})
	if err != nil {
		t.Fatal(err)
	}
	err = queries.UpsertCoverLetter(ctx, UpsertCoverLetterParams{
		JobListingID: "job0001", CoverLetterText: "Dear hiring manager", CoverLetterPdf: []byte("cover letter pdf"),
	})
	if err != nil {
		t.Fatal(err)
	}

	err = queries.DeleteJobListing(ctx, "job0001")
	if err != nil {
		t.Fatal(err)
	}

	var screenshotCount int
	err = pool.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM screenshots WHERE job_listing_id = ?", "job0001",
	).Scan(&screenshotCount)
	if err != nil {
		t.Fatal(err)
	}
	if screenshotCount != 1 {
		t.Fatalf("expected screenshot to remain after soft deletion, got %d", screenshotCount)
	}
	resume, err := queries.GetResume(ctx, "job0001")
	if err != nil {
		t.Fatal(err)
	}
	if string(resume.ResumePdf) != "resume pdf" {
		t.Fatalf("unexpected resume after soft deletion: %+v", resume)
	}

	coverLetter, err := queries.GetCoverLetter(ctx, "job0001")
	if err != nil {
		t.Fatal(err)
	}
	if string(coverLetter.CoverLetterPdf) != "cover letter pdf" {
		t.Fatalf("unexpected cover letter after soft deletion: %+v", coverLetter)
	}
}

func TestDeletedJobListingStaysHiddenAfterRescraping(t *testing.T) {
	pool, err := Init(WithPath(":memory:"))
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = pool.Close() })
	ctx := context.Background()
	queries := New(pool)
	job := UpsertJobListingParams{
		ID: "hidden-job", SourceID: "1", Title: "Engineer",
		Url: "https://www.linkedin.com/jobs/view/1/", ScrapedAt: "2026-01-01T00:00:00Z",
	}
	err = queries.UpsertJobListing(ctx, job)
	if err != nil {
		t.Fatal(err)
	}
	listing, err := queries.GetJobListing(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if listing.IsDeleted {
		t.Fatal("new listing should not be deleted")
	}
	err = queries.UpsertJobListing(ctx, UpsertJobListingParams{
		ID: "visible-job", SourceID: "2", Title: "Visible",
		Url: "https://www.linkedin.com/jobs/view/2/", ScrapedAt: "2026-01-01T00:00:00Z",
	})
	if err != nil {
		t.Fatal(err)
	}
	err = queries.DeleteJobListing(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}

	assertHidden := func(t *testing.T) {
		t.Helper()
		listing, err := queries.GetJobListing(ctx, "hidden-job")
		if err != nil {
			t.Fatal(err)
		}
		if !listing.IsDeleted {
			t.Fatal("listing should remain accessible by ID and marked deleted")
		}
		listings, err := queries.ListJobListings(ctx, ListJobListingsParams{Take: 1})
		if err != nil {
			t.Fatal(err)
		}
		if len(listings) != 1 || listings[0].ID != "visible-job" {
			t.Fatalf("expected only visible job in paginated list, got %+v", listings)
		}
		results, err := queries.ListJobListingsBySourceIDs(ctx, []string{"1", "2"})
		if err != nil {
			t.Fatal(err)
		}
		if len(results) != 1 || results[0].ID != "visible-job" {
			t.Fatalf("expected only visible job in scrape results, got %+v", results)
		}
	}
	assertHidden(t)

	job.ID = "new-scrape-id"
	job.Title = "Engineer Updated"
	job.ScrapedAt = "2026-01-02T00:00:00Z"
	err = queries.UpsertJobListing(ctx, job)
	if err != nil {
		t.Fatal(err)
	}
	assertHidden(t)
	listing, err = queries.GetJobListing(ctx, "hidden-job")
	if err != nil {
		t.Fatal(err)
	}
	if listing.Title != job.Title || listing.ScrapedAt != job.ScrapedAt {
		t.Fatalf("expected scraped fields to refresh, got %+v", listing)
	}
}
