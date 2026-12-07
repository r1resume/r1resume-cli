// Package linkedin authenticates LinkedIn searches and stores job listings.
package linkedin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"

	"github.com/r1resume/r1resume-cli/internal/analytics"
	"github.com/r1resume/r1resume-cli/internal/db"
)

const searchURL = "https://www.linkedin.com/jobs/search-results/"

type scraper struct {
	queries *db.Queries
	output  io.Writer
}

type ScrapeJobListingsParams struct {
	Keywords string
	Limit    int
	Headed   bool
}

func (params ScrapeJobListingsParams) BuildSearchURL() string {
	query := url.Values{}

	if params.Keywords != "" {
		query.Set("keywords", params.Keywords)
	}

	if len(query) == 0 {
		return searchURL
	}

	return searchURL + "?" + query.Encode()
}

func ScrapeJobListings(ctx context.Context, params ScrapeJobListingsParams, output io.Writer) (_ []db.ListJobListingsBySourceIDsRow, err error) {
	analyticsClient, err := analytics.NewClient()
	if err != nil {
		return nil, err
	}

	defer func() {
		if err != nil {
			analyticsClient.CaptureError("jobs_scraped", err)
		} else {
			analyticsClient.Capture("jobs_scraped")
		}
		analyticsClient.Close()
	}()

	pool, err := db.Init()
	if err != nil {
		return nil, fmt.Errorf("failed to initialize database: %w", err)
	}
	defer func() { err = errors.Join(err, pool.Close()) }()

	s := scraper{queries: db.New(pool), output: output}
	return s.run(ctx, params)
}

func (s *scraper) run(ctx context.Context, params ScrapeJobListingsParams) ([]db.ListJobListingsBySourceIDsRow, error) {
	_, _ = fmt.Fprintf(s.output, "Scraping jobs for %q (limit: %d)...\n", params.Keywords, params.Limit)

	listings, err := s.searchJobListings(ctx, params)
	if err == nil {
		return listings, nil
	}

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	if !errors.Is(err, errSignInRequired) {
		return nil, err
	}

	err = authenticateUser(ctx)
	if err != nil {
		return nil, err
	}

	return s.searchJobListings(ctx, params)
}
