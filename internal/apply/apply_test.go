package apply

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/r1resume/r1resume-cli/internal/browser"
	"golang.org/x/sys/unix"
)

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()

	err := os.WriteFile(path, data, 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

func lockTestBrowser(t *testing.T) {
	t.Helper()
	path := filepath.Join(os.Getenv("HOME"), ".r1r", "browser.lock")
	err := os.MkdirAll(filepath.Dir(path), 0o700)
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	err = unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if err != nil {
		t.Fatal(err)
	}
}

func TestNewRunnerRejectsInvalidJobID(t *testing.T) {
	for _, jobID := range []string{"", ".", "..", "../job", "nested/job", "/job"} {
		_, err := NewRunner(context.Background(), RunnerParams{JobID: jobID})
		if err == nil || !strings.Contains(err.Error(), "invalid job ID") {
			t.Fatalf("job ID %q: expected validation error, got %v", jobID, err)
		}
	}
}

func TestNewRunnerBrowserFailurePreservesWorkspace(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	workspace := workspaceDir("job")
	err := os.MkdirAll(workspace, 0o700)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(workspace, "active"), []byte("existing application"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = NewRunner(ctx, RunnerParams{JobID: "job"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected browser startup cancellation, got %v", err)
	}
	data, err := os.ReadFile(filepath.Join(workspace, "active"))
	if err != nil || string(data) != "existing application" {
		t.Fatalf("failed browser startup changed workspace: %q, %v", data, err)
	}
	lockTestBrowser(t)
}

func TestNewRunnerBusyPreservesWorkspace(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	workspace := workspaceDir("job")
	err := os.MkdirAll(workspace, 0o700)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(workspace, "docker-agent.yaml"), []byte("agents: {}"))
	writeFile(t, filepath.Join(workspace, "active"), []byte("active application"))
	marker := filepath.Join(bin, "sandbox-called")
	script := "#!/bin/sh\n/usr/bin/touch " + marker + "\nexit 1\n"
	err = os.WriteFile(filepath.Join(bin, "sbx"), []byte(script), 0o700)
	if err != nil {
		t.Fatal(err)
	}
	lockTestBrowser(t)

	_, err = NewRunner(context.Background(), RunnerParams{JobID: "job"})
	if !errors.Is(err, browser.ErrBrowserBusy) {
		t.Fatalf("expected browser busy, got %v", err)
	}
	data, err := os.ReadFile(filepath.Join(workspace, "active"))
	if err != nil || string(data) != "active application" {
		t.Fatalf("active workspace changed: %q, %v", data, err)
	}
	_, err = os.Stat(marker)
	if !os.IsNotExist(err) {
		t.Fatalf("busy workflow touched sandbox: %v", err)
	}
}
