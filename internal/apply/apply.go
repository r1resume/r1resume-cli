// Package apply fills application forms with Docker Agent and stores screenshots for review.
package apply

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/r1resume/r1resume-cli/internal/analytics"
	"github.com/r1resume/r1resume-cli/internal/browser"
	"github.com/r1resume/r1resume-cli/internal/db"
)

const screenshotSchema = `{
  "type": "object",
  "properties": {
    "result": {
      "anyOf": [
        {
          "type": "object",
          "properties": { "screenshots": { "type": "array", "items": { "type": "string" } } },
          "required": ["screenshots"],
          "additionalProperties": false
        },
        {
          "type": "object",
          "properties": { "questions": { "type": "string" } },
          "required": ["questions"],
          "additionalProperties": false
        },
        {
          "type": "object",
          "properties": { "error": { "type": "string" } },
          "required": ["error"],
          "additionalProperties": false
        }
      ]
    }
  },
  "required": ["result"],
  "additionalProperties": false
}`

type Runner struct {
	DBPool          *sql.DB
	Browser         *browser.Browser
	jobID           string
	lastResult      *applicationResult
	analyticsClient *analytics.Client
}

type RunnerParams struct {
	JobID  string
	Headed bool
}

func NewRunner(ctx context.Context, params RunnerParams) (_ *Runner, err error) {
	if !filepath.IsLocal(params.JobID) || filepath.Base(params.JobID) != params.JobID || params.JobID == "." {
		return nil, fmt.Errorf("invalid job ID: %q", params.JobID)
	}

	browserSession, err := browser.New(ctx, !params.Headed)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, browserSession.Close())
		}
	}()

	dir := workspaceDir(params.JobID)
	err = os.MkdirAll(filepath.Dir(dir), 0o700)
	if err != nil {
		return nil, err
	}

	err = removeWorkspaceSandbox(ctx, dir)
	if err != nil {
		return nil, fmt.Errorf("failed to clean up existing Docker sandbox: %w", err)
	}

	err = os.RemoveAll(dir)
	if err != nil {
		return nil, fmt.Errorf("failed to remove stale application workspace: %w", err)
	}

	err = os.Mkdir(dir, 0o700)
	if err != nil {
		return nil, err
	}

	defer func() {
		if err != nil {
			removalErr := os.RemoveAll(dir)
			err = errors.Join(err, removalErr)
		}
	}()

	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}

	resumeDir := filepath.Join(home, ".r1r")
	err = prepareWorkspace(dir, resumeDir)
	if err != nil {
		return nil, err
	}

	analyticsClient, err := analytics.NewClient()
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			analyticsClient.Close()
		}
	}()

	pool, err := db.Init()
	if err != nil {
		return nil, err
	}

	return &Runner{
		DBPool:          pool,
		Browser:         browserSession,
		jobID:           params.JobID,
		analyticsClient: analyticsClient,
	}, nil
}

func (r *Runner) Close() error {
	defer r.analyticsClient.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	dir := workspaceDir(r.jobID)

	sandboxErr := removeWorkspaceSandbox(ctx, dir)

	var browserErr, dbErr, removalErr error

	if r.DBPool != nil {
		dbErr = r.DBPool.Close()
	}

	if sandboxErr == nil {
		removalErr = os.RemoveAll(dir)
	}

	if r.Browser != nil {
		browserErr = r.Browser.Close()
	}

	return errors.Join(sandboxErr, browserErr, dbErr, removalErr)
}
