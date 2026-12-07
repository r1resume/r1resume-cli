// Package r1resume extracts a resume from the R1Resume web application.
package r1resume

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/cdp"
	"github.com/r1resume/r1resume-cli/internal/analytics"
	"github.com/r1resume/r1resume-cli/internal/browser"
	"github.com/r1resume/r1resume-cli/internal/r1resume/internal/agentbridge"
)

const (
	appURL = "https://app.r1resume.com/?utm_source=r1resume-cli"

	storageReady = `() => {
		const raw = localStorage.getItem("bound-storage");
		if (!raw) return false;
		try {
			const persisted = JSON.parse(raw);
			return !!persisted.state && !!persisted.state.preferences &&
				!!persisted.state.resumes && !!persisted.state.currentResumeId;
		} catch (_) {
			return false;
		}
	}`

	setSimpleMode = `() => {
		const raw = localStorage.getItem("bound-storage");
		if (!raw) throw new Error("bound-storage is empty");

		const persisted = JSON.parse(raw);
		if (!persisted.state || !persisted.state.preferences) {
			throw new Error("bound-storage has no persisted state");
		}

		persisted.state.preferences = Object.assign({}, persisted.state.preferences, {
			isSimpleMode: true,
		});
		localStorage.setItem("bound-storage", JSON.stringify(persisted));
	}`

	ensureDefaultResume = `(defaultResumeDataJSON) => {
		const raw = localStorage.getItem("bound-storage");
		if (!raw) throw new Error("bound-storage is empty");

		const persisted = JSON.parse(raw);
		if (!persisted.state || !persisted.state.resumes) {
			throw new Error("bound-storage has no persisted resumes");
		}

		const state = persisted.state;
		const defaultResume = JSON.parse(defaultResumeDataJSON);
		const existingResumeId = Object.keys(state.resumes).find(id => {
			return state.resumes[id]?.title === defaultResume.title;
		});
		if (existingResumeId) {
			state.currentResumeId = existingResumeId;
			const resume = state.resumes[existingResumeId];
			if (resume.currentStep >= 2) resume.currentStep = 1;
		} else {
			const newResumeId = crypto.randomUUID();
			const resumeOrder = state.resumeOrder || Object.keys(state.resumes);
			state.currentResumeId = newResumeId;
			state.resumes = Object.assign({}, state.resumes, {
				[newResumeId]: defaultResume,
			});
			state.resumeOrder = [...resumeOrder, newResumeId];
		}
		state.selectedFileEntry = null;
		localStorage.setItem("bound-storage", JSON.stringify(persisted));
	}`

	readOriginalResume = `() => {
		const persisted = JSON.parse(localStorage.getItem("bound-storage") || "null");
		const state = persisted && persisted.state;
		const resume = state && state.resumes && state.resumes[state.currentResumeId];
		return resume ? resume.original : null;
	}`
)

const defaultResumeDataJSON = `{"title":"r1resume-cli","currentStep":0,"maxStep":0,"original":{"name":"","title":"","email":"","phone":"","location":"","socialNetworks":[],"sections":{"experience":[],"education":[],"projects":[],"publications":[]},"customSections":{},"order":["experience","education","projects","publications"]},"jobDescription":"","matched":null,"coverLetter":null}`

type generator struct {
	browser *browser.Browser
	writer  io.Writer
}

func Generate(ctx context.Context, writer io.Writer) (err error) {
	analyticsClient, err := analytics.NewClient()
	if err != nil {
		return err
	}

	defer func() {
		if err != nil {
			analyticsClient.CaptureError("resume_generated", err)
		} else {
			analyticsClient.Capture("resume_generated")
		}

		analyticsClient.Close()
	}()

	session, err := browser.New(ctx, false)
	if err != nil {
		return err
	}
	defer func() {
		closeErr := session.Close()
		err = errors.Join(err, closeErr)
	}()

	g := generator{browser: session, writer: writer}
	return g.run()
}

func (g *generator) run() (err error) {
	page, err := g.browser.NewPage()
	if err != nil {
		return err
	}

	defer func() {
		closeErr := page.Close()
		if !errors.Is(closeErr, cdp.ErrSessionNotFound) {
			err = errors.Join(err, closeErr)
		}
	}()

	pageCtx, cancelPageCtx := context.WithCancel(page.GetContext())
	defer cancelPageCtx()

	bridge := agentbridge.New(page.Context(pageCtx))
	defer bridge.Close()

	downloadDir, err := os.MkdirTemp("", "r1r-resume-download-")
	if err != nil {
		return fmt.Errorf("create resume download directory: %w", err)
	}

	defer func() {
		err = errors.Join(err, os.RemoveAll(downloadDir))
	}()

	capture, err := captureResumeDownload(page.Context(pageCtx), downloadDir)
	if err != nil {
		return fmt.Errorf("capture resume download: %w", err)
	}

	defer capture.Close()

	err = page.Navigate(appURL)
	if err != nil {
		return fmt.Errorf("open R1Resume: %w", err)
	}

	err = page.Wait(rod.Eval(storageReady))
	if err != nil {
		return fmt.Errorf("wait for R1Resume storage: %w", err)
	}

	_, err = page.Eval(ensureDefaultResume, defaultResumeDataJSON)
	if err != nil {
		return fmt.Errorf("select or create default resume: %w", err)
	}

	_, err = page.Eval(setSimpleMode)
	if err != nil {
		return fmt.Errorf("enable simple mode: %w", err)
	}

	err = page.Navigate(appURL)
	if err != nil {
		return fmt.Errorf("refresh R1Resume: %w", err)
	}

	_, err = fmt.Fprintln(g.writer, "Build the default resume and continue to the export step; its PDF will be downloaded automatically...")
	if err != nil {
		return err
	}

	extractionsDone := make(chan error, 1)
	go func() {
		extractionsDone <- bridge.Serve(g.writer)
		cancelPageCtx()
	}()

	pdf, downloadErr := capture.Download(page.Context(pageCtx))
	cancelPageCtx()

	extractionErr := <-extractionsDone
	if extractionErr != nil && !errors.Is(extractionErr, context.Canceled) {
		return fmt.Errorf("serve resume extractions: %w", errors.Join(extractionErr, downloadErr))
	}

	if downloadErr != nil {
		return fmt.Errorf("wait for resume download: %w", downloadErr)
	}

	resume, err := page.Eval(readOriginalResume)
	if err != nil {
		return fmt.Errorf("read original resume: %w", err)
	}

	resumeJSON, err := originalResumeJSON(resume.Value.JSON("", ""))
	if err != nil {
		return err
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}

	err = saveFiles(filepath.Join(home, ".r1r"), resumeJSON, pdf)
	if err != nil {
		return fmt.Errorf("save extracted resume: %w", err)
	}

	_, err = fmt.Fprintln(g.writer, "Default resume successfully saved.")

	return err
}

func originalResumeJSON(raw string) ([]byte, error) {
	if raw == "" || raw == "null" || !json.Valid([]byte(raw)) {
		return nil, errors.New("R1Resume original resume is missing or invalid")
	}

	var resume map[string]json.RawMessage
	err := json.Unmarshal([]byte(raw), &resume)
	if err != nil || resume == nil {
		return nil, errors.New("R1Resume original resume must be a JSON object")
	}

	return []byte(raw), nil
}

func saveFiles(dir string, resumeJSON, pdf []byte) error {
	err := os.MkdirAll(dir, 0o700)
	if err != nil {
		return err
	}

	err = os.WriteFile(filepath.Join(dir, "resume.json"), resumeJSON, 0o600)
	if err != nil {
		return err
	}

	err = os.WriteFile(filepath.Join(dir, "resume.pdf"), pdf, 0o600)
	if err != nil {
		return err
	}

	return nil
}
