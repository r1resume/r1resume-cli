package apply

import (
	"bytes"
	"context"
	"encoding/json"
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

func TestFillReusesResources(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())

	pool, err := db.Init(db.WithPath(":memory:"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = pool.Close()
	}()

	ctx := context.Background()
	dbClient := db.New(pool)
	err = dbClient.UpsertJobListing(ctx, db.UpsertJobListingParams{
		ID: "job", SourceID: "123", Url: "https://example.com/job", Title: "Engineer",
		ScrapedAt: "2026-01-01",
	})
	if err != nil {
		t.Fatal(err)
	}

	home, bin := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	err = os.Mkdir(filepath.Join(home, ".r1r"), 0o700)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(home, ".r1r", "resume.json"), []byte(`{"name":"Applicant"}`))

	var imageData bytes.Buffer
	err = png.Encode(&imageData, image.NewRGBA(image.Rect(0, 0, 1, 1)))
	if err != nil {
		t.Fatal(err)
	}
	imagePath := filepath.Join(home, "fixture.png")
	writeFile(t, imagePath, imageData.Bytes())
	t.Setenv("DOCKER_AGENT_TEST_SCREENSHOT", imagePath)
	t.Setenv("DOCKER_AGENT_TEST_EXIT", "0")

	const endpoint = "ws://127.0.0.1:54321/devtools/browser/persistent-session"
	script := `#!/bin/sh
set -eu
if [ "$DOCKER_AGENT_TEST_EXIT" != "0" ]; then exit "$DOCKER_AGENT_TEST_EXIT"; fi
prompt=$(cat)
case "$prompt" in
  *'Use chrome-devtools MCP to open the job application'*)
  cat > initial-prompt.txt
  cp "$DOCKER_AGENT_TEST_SCREENSHOT" output/page-001.png
  printf '%s' '{"result":{"questions":"Nationality?"}}'
  exit 0
  ;;
esac
test -f initial-prompt.txt
test -f output/page-001.png
case "$prompt" in *'Do not submit.'*) ;; *) exit 3 ;; esac
if [ ! -f answered ]; then
  case "$prompt" in *'Test nationality'*) ;; *) exit 4 ;; esac
  touch answered
  printf '%s' '{"result":{"questions":"Salary expectations?"}}'
  exit 0
fi
case "$prompt" in *'100000 EUR/year'*) ;; *) exit 5 ;; esac
cp "$DOCKER_AGENT_TEST_SCREENSHOT" output/page-001.png
printf '%s' '{"result":{"screenshots":["output/page-001.png"]}}'
`
	err = os.WriteFile(filepath.Join(bin, "docker-agent"), []byte(script), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(filepath.Join(bin, "sbx"), []byte("#!/bin/sh\nexit 0\n"), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	// No Chrome is needed: Fill passes the existing endpoint to Chrome DevTools MCP.
	browserSession := &browser.Browser{Endpoint: endpoint}
	runner := &Runner{DBPool: pool, Browser: browserSession, jobID: "job", analyticsClient: &analytics.Client{}}
	workspace := workspaceDir(runner.jobID)

	err = os.MkdirAll(workspace, 0o700)
	if err != nil {
		t.Fatal(err)
	}
	err = prepareWorkspace(workspace, filepath.Join(home, ".r1r"))
	if err != nil {
		t.Fatal(err)
	}

	_, err = runner.Respond(ctx, "answer")
	if err == nil {
		t.Fatal("accepted answer without a pending application")
	}

	for i := range 2 {
		result, err := runner.Fill(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if result.Questions == nil || *result.Questions != "Nationality?" {
			t.Fatalf("initial result = %+v", result)
		}

		workspace := workspaceDir(runner.jobID)
		if workspace != filepath.Join(os.TempDir(), "r1r", "workspace", "job") {
			t.Fatalf("unexpected workspace: %s", workspace)
		}

		result, err = runner.Respond(ctx, "Test nationality")
		if err != nil {
			t.Fatal(err)
		}
		if result.Questions == nil || *result.Questions != "Salary expectations?" {
			t.Fatalf("second result = %+v", result)
		}
		if workspaceDir(runner.jobID) != workspace {
			t.Fatalf("workspace changed: %s", workspaceDir(runner.jobID))
		}

		result, err = runner.Respond(ctx, "100000 EUR/year")
		if err != nil {
			t.Fatal(err)
		}
		if result.Questions != nil || len(result.Screenshots) != 1 {
			t.Fatalf("fill %d: result = %+v", i, result)
		}

		_, err = os.Stat(workspace)
		if err != nil {
			t.Fatalf("completed workspace was not retained: %v", err)
		}
		if runner.jobID != "job" {
			t.Fatalf("job ID changed: %s", runner.jobID)
		}

		filenames := result.Screenshots
		t.Cleanup(func() { _ = os.Remove(filenames[0]) })
		data, err := os.ReadFile(filenames[0])
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(data, imageData.Bytes()) {
			t.Fatalf("fill %d: temporary screenshot bytes mismatch", i)
		}

		// Review feedback can ask for clarification before producing new screenshots.
		err = os.Remove(filepath.Join(workspace, "answered"))
		if err != nil {
			t.Fatal(err)
		}
		result, err = runner.Respond(ctx, "Change to Test nationality")
		if err != nil || result.Questions == nil {
			t.Fatalf("review clarification = %+v, error = %v", result, err)
		}
		result, err = runner.Respond(ctx, "100000 EUR/year")
		if err != nil || len(result.Screenshots) != 1 {
			t.Fatalf("updated review = %+v, error = %v", result, err)
		}
		result, err = runner.Respond(ctx, "Keep 100000 EUR/year")
		if err != nil || len(result.Screenshots) != 1 {
			t.Fatalf("repeated review = %+v, error = %v", result, err)
		}

		runner = &Runner{DBPool: pool, Browser: browserSession, jobID: "job", analyticsClient: &analytics.Client{}}
		err = os.Remove(filepath.Join(workspace, "answered"))
		if err != nil {
			t.Fatal(err)
		}
	}

	_, err = runner.Fill(ctx)
	if err != nil {
		t.Fatal(err)
	}

	for _, answer := range []string{"  ", "Test nationality"} {
		workspace := workspaceDir(runner.jobID)
		answerCtx, cancel := context.WithCancel(ctx)
		cancel()

		_, err = runner.Respond(answerCtx, answer)
		if err == nil {
			t.Fatal("accepted blank or cancelled answer")
		}
		if strings.TrimSpace(answer) != "" && !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context cancellation, got %v", err)
		}

		_, statErr := os.Stat(workspace)
		if statErr != nil || runner.jobID != "job" {
			t.Fatalf("failed workspace was not retained: %v", statErr)
		}
	}

	t.Setenv("DOCKER_AGENT_TEST_EXIT", "1")
	runner.lastResult = &applicationResult{Questions: stringPointer("Nationality?")}

	_, err = runner.Respond(ctx, "Test nationality")
	if err == nil || !strings.Contains(err.Error(), "error running Docker Agent") {
		t.Fatalf("expected Docker Agent process failure, got %v", err)
	}

	if runner.lastResult != nil {
		t.Fatalf("failed revision retained review readiness: %+v", runner.lastResult)
	}

	if runner.Browser != browserSession {
		t.Fatal("Fill replaced the browser session")
	}

	err = pool.Ping()
	if err != nil {
		t.Fatalf("Fill closed the database: %v", err)
	}

	var count int
	err = pool.QueryRow("SELECT count(*) FROM screenshots").Scan(&count)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("stored %d screenshots, want 1", count)
	}
}

func TestStoreResult(t *testing.T) {
	for _, tc := range []struct {
		name          string
		paths         []string
		blocker       string
		invalidPNG    bool
		insertFailure bool
		wantCount     int
		wantError     bool
	}{
		{name: "single page", paths: []string{"output/one.png"}, wantCount: 1},
		{name: "multiple pages", paths: []string{"output/two.png", "output/one.png"}, wantCount: 2},
		{name: "blocked later page", paths: []string{"output/one.png"}, blocker: "Missing work authorization", wantError: true},
		{name: "blocked immediately", paths: []string{}, blocker: "Missing required resume.pdf", wantError: true},
		{name: "outside output", paths: []string{"outside.png"}, wantError: true},
		{name: "symlink escape", paths: []string{"output/link.png"}, wantError: true},
		{name: "duplicate", paths: []string{"output/one.png", "output/one.png"}, wantError: true},
		{name: "invalid second PNG", paths: []string{"output/one.png", "output/two.png"}, invalidPNG: true, wantError: true},
		{name: "insert failure", paths: []string{"output/one.png"}, insertFailure: true, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool, err := db.Init(db.WithPath(":memory:"))
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				_ = pool.Close()
			}()

			ctx := context.Background()
			dbClient := db.New(pool)
			err = dbClient.UpsertJobListing(ctx, db.UpsertJobListingParams{
				ID: "job", SourceID: "123", Url: "https://example.com/job", Title: "Engineer", ScrapedAt: "2026-01-01",
			})
			if err != nil {
				t.Fatal(err)
			}

			t.Setenv("TMPDIR", t.TempDir())
			dir := workspaceDir("job")
			err = os.MkdirAll(dir, 0o700)
			if err != nil {
				t.Fatal(err)
			}
			err = os.Mkdir(filepath.Join(dir, "output"), 0o700)
			if err != nil {
				t.Fatal(err)
			}

			var one, two bytes.Buffer
			err = png.Encode(&one, image.NewRGBA(image.Rect(0, 0, 1, 1)))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(&two, image.NewRGBA(image.Rect(0, 0, 2, 2)))
			if err != nil {
				t.Fatal(err)
			}

			writeFile(t, filepath.Join(dir, "output/one.png"), one.Bytes())
			writeFile(t, filepath.Join(dir, "output/two.png"), two.Bytes())
			writeFile(t, filepath.Join(dir, "outside.png"), one.Bytes())
			err = os.Symlink(filepath.Join(dir, "outside.png"), filepath.Join(dir, "output/link.png"))
			if err != nil {
				t.Fatal(err)
			}
			runner := &Runner{DBPool: pool, jobID: "job"}
			previous, err := runner.storeScreenshots(ctx, dir, []string{"output/two.png", "output/one.png"})
			if err != nil {
				t.Fatal(err)
			}
			if tc.insertFailure {
				_, err := pool.Exec(`CREATE TRIGGER fail_screenshot BEFORE INSERT ON screenshots BEGIN SELECT RAISE(ABORT, 'test failure'); END`)
				if err != nil {
					t.Fatal(err)
				}
			}
			if tc.invalidPNG {
				writeFile(t, filepath.Join(dir, "output/two.png"), []byte("not PNG"))
			}

			result := map[string]any{"screenshots": tc.paths}
			if tc.blocker != "" {
				result = map[string]any{"error": tc.blocker}
			}
			manifest, err := json.Marshal(map[string]any{"result": result})
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := decodeResult(manifest)
			if err != nil {
				t.Fatal(err)
			}
			output, err := runner.result(ctx, parsed)
			var screenshots []string
			if output != nil {
				screenshots = output.Screenshots
			}
			if (err != nil) != tc.wantError {
				t.Fatalf("screenshots = %v, error = %v", screenshots, err)
			}
			if tc.wantError && screenshots != nil {
				t.Fatalf("expected nil screenshots on error, got %v", screenshots)
			}
			if !tc.wantError && len(screenshots) != tc.wantCount {
				t.Fatalf("screenshots = %v, error = %v", screenshots, err)
			}
			if tc.blocker != "" {
				if !strings.Contains(err.Error(), tc.blocker) {
					t.Fatalf("lost blocker: %v", err)
				}
			}

			var count int
			err = pool.QueryRow("SELECT count(*) FROM screenshots").Scan(&count)
			if err != nil {
				t.Fatal(err)
			}
			wantCount := tc.wantCount
			if tc.wantError {
				wantCount = len(previous)
				stored, err := dbClient.ListScreenshots(ctx, "job")
				if err != nil {
					t.Fatal(err)
				}
				for i, screenshot := range stored {
					if i >= len(previous) || screenshot.ID != previous[i].ID || !bytes.Equal(screenshot.ImageData, previous[i].ImageData) {
						t.Fatal("previous screenshots changed after failure")
					}
				}
			}
			if count != wantCount {
				t.Fatalf("stored %d screenshots, want %d", count, wantCount)
			}

			for i, screenshot := range screenshots {
				t.Cleanup(func() { _ = os.Remove(screenshot) })
				data, err := os.ReadFile(screenshot)
				if err != nil {
					t.Fatal(err)
				}
				want, err := os.ReadFile(filepath.Join(dir, tc.paths[i]))
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(data, want) {
					t.Fatalf("page %d bytes/order mismatch", i+1)
				}
			}

			job, err := dbClient.GetJobListing(ctx, "job")
			if err != nil {
				t.Fatal(err)
			}
			if job.AppliedAt != nil {
				t.Fatal("job marked as applied")
			}
		})
	}
}
