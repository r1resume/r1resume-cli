package r1resume

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/r1resume/r1resume-cli/internal/config"
	"github.com/r1resume/r1resume-cli/internal/db"
)

func TestTailorRejectsEmptyJobID(t *testing.T) {
	err := Tailor(context.Background(), "", io.Discard)
	if err == nil {
		t.Fatal("accepted empty job ID")
	}
}

func TestTailorRespectsCancellation(t *testing.T) {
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
	err = Tailor(ctx, "job", io.Discard)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("tailor cancellation: %v", err)
	}
}

func TestParseCoverLetterText(t *testing.T) {
	got, err := parseCoverLetterText(`"Dear hiring manager,\\n\\nI am excited to apply."`)
	if err != nil {
		t.Fatalf("parseCoverLetterText returned error: %v", err)
	}
	if got != "Dear hiring manager,\\n\\nI am excited to apply." {
		t.Fatalf("cover letter text = %q", got)
	}

	for _, raw := range []string{``, `null`, `""`, `"   "`, `{}`} {
		_, err := parseCoverLetterText(raw)
		if err == nil {
			t.Errorf("parseCoverLetterText(%q) returned nil error", raw)
		}
	}
}

func TestTailorerReadsJobDescription(t *testing.T) {
	pool, err := db.Init(db.WithPath(":memory:"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Close() }()

	ctx := context.Background()
	description := "Build Go services"
	err = db.New(pool).UpsertJobListing(ctx, db.UpsertJobListingParams{
		ID: "job", SourceID: "123", Url: "https://example.com/job", Title: "Engineer", DescriptionText: &description,
	})
	if err != nil {
		t.Fatal(err)
	}

	r := tailorer{dbPool: pool, jobID: "job"}
	got, err := r.getJobDescription(ctx)
	if err != nil || got != description {
		t.Fatalf("description = %q, error = %v", got, err)
	}
}
