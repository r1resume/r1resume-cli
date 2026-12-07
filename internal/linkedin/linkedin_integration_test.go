//go:build integration

package linkedin

import (
	"context"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/r1resume/r1resume-cli/internal/db"
)

const integrationTimeout = 15 * time.Minute

var (
	internalID       = regexp.MustCompile(`^[0-9a-z]{7}$`)
	linkedinSourceID = regexp.MustCompile(`^[0-9]+$`)
)

func TestScrapeJobListings(t *testing.T) {
	pool, err := db.Init(db.WithPath(":memory:"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), integrationTimeout)
	defer cancel()
	startedAt := time.Now().UTC()

	s := scraper{queries: db.New(pool), output: os.Stdout}
	_, err = s.run(ctx, ScrapeJobListingsParams{
		Keywords: "software engineer",
		Limit:    3,
	})
	if err != nil {
		t.Fatal(err)
	}

	dbClient := db.New(pool)

	listings, err := dbClient.ListJobListings(ctx, db.ListJobListingsParams{
		Take: -1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(listings) == 0 {
		t.Fatal("scrape completed without storing any job listings")
	}

	finishedAt := time.Now().UTC()
	for _, listing := range listings {
		fullListing, err := dbClient.GetJobListing(ctx, listing.ID)
		if err != nil {
			t.Fatalf("get job listing %q: %v", listing.ID, err)
		}
		assertListing(t, fullListing, startedAt, finishedAt)
	}
}

func assertListing(t *testing.T, listing db.GetJobListingRow, startedAt, finishedAt time.Time) {
	t.Helper()

	if !internalID.MatchString(listing.ID) {
		t.Errorf("job ID %q is not a valid internal ID", listing.ID)
	}
	if !linkedinSourceID.MatchString(listing.SourceID) {
		t.Errorf("job source ID %q is not numeric", listing.SourceID)
	}
	if listing.Title == "" {
		t.Errorf("job %q has no title", listing.ID)
	}
	if listing.DescriptionText == nil || strings.TrimSpace(*listing.DescriptionText) == "" {
		t.Errorf("job %q has no description", listing.ID)
	}
	if listing.Url != "https://www.linkedin.com/jobs/view/"+listing.SourceID+"/" {
		t.Errorf("job %q has unexpected URL %q", listing.ID, listing.Url)
	}
	if listing.CompanyID == nil || *listing.CompanyID == "" {
		t.Errorf("job %q has no company ID", listing.ID)
	}
	if listing.CompanyName == nil || strings.TrimSpace(*listing.CompanyName) == "" {
		t.Errorf("job %q has no company name", listing.ID)
	}
	companyURL := ""
	if listing.CompanyUrl != nil {
		companyURL = *listing.CompanyUrl
	}
	if !isLinkedInURL(companyURL) {
		t.Errorf("job %q has invalid company URL %q", listing.ID, companyURL)
	}

	scrapedAt, err := time.Parse(time.RFC3339Nano, listing.ScrapedAt)
	if err != nil {
		t.Errorf("job %q has invalid scrape timestamp %q: %v", listing.ID, listing.ScrapedAt, err)
		return
	}
	if scrapedAt.Before(startedAt.Add(-time.Minute)) || scrapedAt.After(finishedAt.Add(time.Minute)) {
		t.Errorf("job %q has scrape timestamp outside test run: %s", listing.ID, scrapedAt)
	}
}

func isLinkedInURL(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	return err == nil && parsed.Scheme == "https" &&
		(parsed.Hostname() == "linkedin.com" || strings.HasSuffix(parsed.Hostname(), ".linkedin.com"))
}
