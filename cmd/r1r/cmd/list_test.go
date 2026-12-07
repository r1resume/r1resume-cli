package cmd

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/r1resume/r1resume-cli/internal/db"
	"github.com/spf13/cobra"
)

func TestListJobListingsRedirected(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	out, err := os.Create(filepath.Join(t.TempDir(), "jobs.txt"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = out.Close() })

	company, location := "Acme", "Amsterdam"
	listings := []db.ListJobListingsBySourceIDsRow{
		{ID: "linkedin-123456", Title: "Senior Backend Engineer", CompanyName: &company, LocationText: &location, IsTailored: true},
		{ID: "linkedin-789"},
	}
	err = listJobListings(out, listings)
	if err != nil {
		t.Fatal(err)
	}
	err = listJobListings(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(out.Name())
	if err != nil {
		t.Fatal(err)
	}
	want := "1. Senior Backend Engineer\n   Company: Acme\n   Location: Amsterdam\n   Status: Tailored\n   ID: linkedin-123456\n\n" +
		"2. Untitled job\n   Company: -\n   Location: -\n   Status: Not tailored\n   ID: linkedin-789\n"
	if string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestListJobsStatus(t *testing.T) {
	if listJobsCmd.Flags().Lookup("status").DefValue != "active" {
		t.Fatal("status flag should default to active")
	}
	t.Setenv("HOME", t.TempDir())
	pool, err := db.Init()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	queries := db.New(pool)
	for _, id := range []string{"active-job", "deleted-job", "applied-job", "applied-deleted-job"} {
		err = queries.UpsertJobListing(context.Background(), db.UpsertJobListingParams{
			ID: id, SourceID: id, Url: "https://example.com/" + id,
			Title: id, ScrapedAt: "2026-01-01T00:00:00Z",
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	err = queries.DeleteJobListing(context.Background(), "deleted-job")
	if err != nil {
		t.Fatal(err)
	}
	err = queries.DeleteJobListing(context.Background(), "applied-deleted-job")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"applied-job", "applied-deleted-job"} {
		_, err = queries.MarkJobListingApplied(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, status := range []string{"active", "deleted", "applied", "all", "invalid"} {
		t.Run(status, func(t *testing.T) {
			cmd := &cobra.Command{}
			cmd.SetContext(context.Background())
			cmd.Flags().String("status", status, "")
			cmd.Flags().Int64("skip", 0, "")
			cmd.Flags().Int64("take", 0, "")
			var output bytes.Buffer
			cmd.SetOut(&output)
			err := listJobsCmd.RunE(cmd, nil)
			if status == "invalid" {
				if err == nil {
					t.Fatal("expected invalid status to fail")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			for _, id := range []string{"active-job", "deleted-job", "applied-job", "applied-deleted-job"} {
				want := status == "all" || strings.HasPrefix(id, status)
				if strings.Contains(output.String(), "ID: "+id) != want {
					t.Errorf("unexpected listing for %s: %s", id, output.String())
				}
			}
		})
	}
}
