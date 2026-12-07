package apply

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/r1resume/r1resume-cli/internal/analytics"
	"github.com/r1resume/r1resume-cli/internal/browser"
	"github.com/r1resume/r1resume-cli/internal/db"
)

func TestSubmitRequiresScreenshots(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())

	runner := &Runner{jobID: "job", analyticsClient: &analytics.Client{}}
	dir := workspaceDir(runner.jobID)
	err := os.MkdirAll(dir, 0o700)
	if err != nil {
		t.Fatal(err)
	}

	for _, output := range []*applicationResult{
		nil,
		{Questions: stringPointer("Nationality?")},
		{Error: stringPointer("Blocked")},
		{Screenshots: stringSlicePointer(nil)},
	} {
		runner.lastResult = output
		err = runner.Submit(context.Background())
		if err == nil {
			t.Fatalf("accepted Submit with result %+v", output)
		}
	}

}

func TestConfirmationScreenshotRejectsSymlinkToReviewImage(t *testing.T) {
	dir := t.TempDir()
	output := filepath.Join(dir, "output")
	err := os.Mkdir(output, 0o700)
	if err != nil {
		t.Fatal(err)
	}
	var imageData bytes.Buffer
	err = png.Encode(&imageData, image.NewRGBA(image.Rect(0, 0, 1, 1)))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(output, "page-001.png"), imageData.Bytes())
	err = os.Symlink(filepath.Join(output, "page-001.png"), filepath.Join(output, "confirmation.png"))
	if err != nil {
		t.Fatal(err)
	}
	err = validateConfirmationScreenshot(dir, []string{"output/confirmation.png"})
	if err == nil {
		t.Fatal("accepted a symlink to a review screenshot as confirmation")
	}
}

func TestSubmit(t *testing.T) {
	for _, tc := range []struct {
		name, result                                                                   string
		fail, cancel, alreadyApplied, failRecord, writeConfirmation, staleConfirmation bool
	}{
		{name: "confirmed", result: `{"result":{"screenshots":["output/confirmation.png"]}}`, writeConfirmation: true},
		{name: "missing confirmation artifact", result: `{"result":{"screenshots":["output/confirmation.png"]}}`},
		{name: "stale confirmation artifact", result: `{"result":{"screenshots":["output/confirmation.png"]}}`, staleConfirmation: true},
		{name: "review screenshot is not confirmation", result: `{"result":{"screenshots":["output/page-001.png"]}}`},
		{name: "outside screenshot", result: `{"result":{"screenshots":["../outside.png"]}}`},
		{name: "blocked", result: `{"result":{"error":"CAPTCHA required"}}`},
		{name: "unconfirmed", result: `{"result":{"questions":"Required answer?"}}`},
		{name: "malformed", result: `{`},
		{name: "missing"},
		{name: "process failure", fail: true},
		{name: "cancelled", cancel: true},
		{name: "already applied", alreadyApplied: true},
		{name: "record failure", result: `{"result":{"screenshots":["output/confirmation.png"]}}`, failRecord: true, writeConfirmation: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TMPDIR", t.TempDir())
			pool, err := db.Init(db.WithPath(":memory:"))
			if err != nil {
				t.Fatal(err)
			}
			pool.SetMaxOpenConns(1)
			t.Cleanup(func() { _ = pool.Close() })
			ctx := context.Background()
			queries := db.New(pool)
			err = queries.UpsertJobListing(ctx, db.UpsertJobListingParams{
				ID: "job", SourceID: "123", Url: "https://example.com/job", Title: "Engineer", ScrapedAt: "2026-01-01",
			})
			if err != nil {
				t.Fatal(err)
			}
			if tc.alreadyApplied {
				_, err = queries.MarkJobListingApplied(ctx, "job")
				if err != nil {
					t.Fatal(err)
				}
			}
			if tc.failRecord {
				_, err = pool.Exec(`CREATE TRIGGER fail_record BEFORE UPDATE OF applied_at ON job_listings BEGIN SELECT RAISE(ABORT, 'record failed'); END`)
				if err != nil {
					t.Fatal(err)
				}
			}
			dir := workspaceDir("job")
			err = os.MkdirAll(dir, 0o700)
			if err != nil {
				t.Fatal(err)
			}
			source := t.TempDir()
			writeFile(t, filepath.Join(source, "resume.json"), []byte(`{}`))
			err = prepareWorkspace(dir, source)
			if err != nil {
				t.Fatal(err)
			}
			var confirmation bytes.Buffer
			err = png.Encode(&confirmation, image.NewRGBA(image.Rect(0, 0, 1, 1)))
			if err != nil {
				t.Fatal(err)
			}
			if tc.staleConfirmation {
				writeFile(t, filepath.Join(dir, "output", "confirmation.png"), confirmation.Bytes())
			}
			if tc.writeConfirmation {
				imagePath := filepath.Join(t.TempDir(), "confirmation.png")
				writeFile(t, imagePath, confirmation.Bytes())
				t.Setenv("DOCKER_AGENT_TEST_CONFIRMATION", imagePath)
			} else {
				t.Setenv("DOCKER_AGENT_TEST_CONFIRMATION", "")
			}
			bin := t.TempDir()
			script := `#!/bin/sh
set -eu
test "$1" = run
cat > prompt.txt
printf '%s\n' "$@" > args.txt
if [ "$DOCKER_AGENT_TEST_EXIT" = 1 ]; then exit 1; fi
if [ -n "$DOCKER_AGENT_TEST_CONFIRMATION" ]; then cp "$DOCKER_AGENT_TEST_CONFIRMATION" output/confirmation.png; fi
if [ -n "$DOCKER_AGENT_TEST_RESULT" ]; then printf '%s' "$DOCKER_AGENT_TEST_RESULT"; fi
`
			err = os.WriteFile(filepath.Join(bin, "docker-agent"), []byte(script), 0o700)
			if err != nil {
				t.Fatal(err)
			}
			err = os.WriteFile(filepath.Join(bin, "sbx"), []byte("#!/bin/sh\nexit 0\n"), 0o700)
			if err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("DOCKER_AGENT_TEST_RESULT", tc.result)
			t.Setenv("DOCKER_AGENT_TEST_EXIT", "0")
			if tc.fail {
				t.Setenv("DOCKER_AGENT_TEST_EXIT", "1")
			}
			runner := &Runner{DBPool: pool, Browser: &browser.Browser{Endpoint: "ws://127.0.0.1:1234/devtools/browser/test"}, jobID: "job", lastResult: &applicationResult{Screenshots: stringSlicePointer([]string{"output/page-001.png"})}, analyticsClient: &analytics.Client{}}
			submitCtx, cancel := context.WithCancel(ctx)
			defer cancel()
			if tc.cancel {
				cancel()
			}
			err = runner.Submit(submitCtx)
			if (err == nil) != (tc.name == "confirmed") {
				t.Fatalf("Submit error = %v", err)
			}
			if !tc.cancel && !tc.alreadyApplied && runner.lastResult != nil {
				t.Fatalf("submission retained stale review readiness: %+v", runner.lastResult)
			}
			if tc.cancel && !errors.Is(err, context.Canceled) {
				t.Fatalf("expected cancellation: %v", err)
			}
			if tc.failRecord && !strings.Contains(err.Error(), "application submitted, but failed to record") {
				t.Fatal(err)
			}
			job, err := queries.GetJobListing(ctx, "job")
			if err != nil {
				t.Fatal(err)
			}
			if (job.AppliedAt != nil) != (tc.name == "confirmed" || tc.alreadyApplied) {
				t.Fatalf("unexpected applied_at: %v", job.AppliedAt)
			}
			if tc.name == "confirmed" {
				prompt, err := os.ReadFile(filepath.Join(dir, "prompt.txt"))
				if err != nil {
					t.Fatal(err)
				}
				if string(prompt) != submitPrompt {
					t.Fatalf("unexpected submission prompt: %s", prompt)
				}
				args, err := os.ReadFile(filepath.Join(dir, "args.txt"))
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(string(args), "--session-db") {
					t.Fatalf("unexpected session database override: %s", args)
				}
				for _, expected := range []string{"--sandbox", "--session", "r1r-job", "--template", defaultAgentTemplate} {
					if !strings.Contains(string(args), expected) {
						t.Fatalf("missing %q in submission args: %s", expected, args)
					}
				}
				err = runner.Submit(ctx)
				if err == nil {
					t.Fatal("accepted repeat submission")
				}
			}
		})
	}
}
