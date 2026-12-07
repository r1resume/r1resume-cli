package linkedin

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/r1resume/r1resume-cli/internal/config"
	"github.com/r1resume/r1resume-cli/internal/db"
)

func TestScrapeJobListingsRespectsCancellation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	err := config.Init()
	if err != nil {
		t.Fatal(err)
	}
	err = config.SetText("analytics.enabled", "false")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = ScrapeJobListings(ctx, ScrapeJobListingsParams{}, io.Discard)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("scrape cancellation: %v", err)
	}
}

func TestScraperCancellationPreservesDatabase(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	pool, err := db.Init(db.WithPath(":memory:"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Close() }()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s := scraper{queries: db.New(pool), output: io.Discard}
	_, err = s.run(ctx, ScrapeJobListingsParams{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("scrape cancellation: %v", err)
	}
	err = pool.Ping()
	if err != nil {
		t.Fatalf("scrape closed the supplied database: %v", err)
	}
}
