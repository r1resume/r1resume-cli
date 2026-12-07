//go:build integration

package apply

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/r1resume/r1resume-cli/internal/browser"
)

func TestNewRunnerFailedSetupReleasesBrowser(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	_, err := NewRunner(ctx, RunnerParams{JobID: "job"})
	if err == nil || !strings.Contains(err.Error(), "resume.json") {
		t.Fatalf("expected missing resume error, got %v", err)
	}
	_, err = os.Stat(workspaceDir("job"))
	if !os.IsNotExist(err) {
		t.Fatalf("failed constructor left workspace behind: %v", err)
	}
	session, err := browser.New(ctx, true)
	if err != nil {
		t.Fatalf("failed setup retained browser ownership: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
}

func TestNewRunnerPreservesWorkspaceOnSuccess(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	resumeDir := filepath.Join(os.Getenv("HOME"), ".r1r")
	err := os.MkdirAll(resumeDir, 0o700)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(resumeDir, "resume.json"), []byte(`{"name":"Applicant"}`))

	runner, err := NewRunner(ctx, RunnerParams{JobID: "job"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runner.Close() })
	data, err := os.ReadFile(filepath.Join(workspaceDir("job"), "resume.json"))
	if err != nil || string(data) != `{"name":"Applicant"}` {
		t.Fatalf("successful setup removed workspace: %q, %v", data, err)
	}
	err = runner.Close()
	if err != nil {
		t.Fatal(err)
	}
	_, err = os.Stat(workspaceDir("job"))
	if !os.IsNotExist(err) {
		t.Fatalf("runner close left workspace behind: %v", err)
	}
}

func TestNewRunnerRemovesStaleWorkspace(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	err := os.MkdirAll(workspaceDir("job"), 0o700)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, workspaceDir("job")+"/stale", []byte("old run"))

	_, err = NewRunner(ctx, RunnerParams{JobID: "job"})
	if err == nil || !strings.Contains(err.Error(), "resume.json") {
		t.Fatalf("expected setup to reach missing resume.json, got %v", err)
	}
	_, err = os.Stat(workspaceDir("job"))
	if !os.IsNotExist(err) {
		t.Fatalf("failed setup left workspace behind: %v", err)
	}
}

func TestNewRunnerDescribesSandboxCheckFailure(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	workspace := workspaceDir("job")
	err := os.MkdirAll(workspace, 0o700)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(workspace, "docker-agent.yaml"), []byte("agents: {}"))
	err = os.WriteFile(filepath.Join(bin, "sbx"), []byte("#!/bin/sh\nexit 1\n"), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	_, err = NewRunner(ctx, RunnerParams{JobID: "job"})
	if err == nil || !strings.Contains(err.Error(), "failed to clean up existing Docker sandbox") {
		t.Fatalf("expected descriptive sandbox cleanup error, got %v", err)
	}
}
