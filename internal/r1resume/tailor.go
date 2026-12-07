package r1resume

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/cdp"
	"github.com/go-rod/rod/lib/proto"
	"github.com/r1resume/r1resume-cli/internal/analytics"
	"github.com/r1resume/r1resume-cli/internal/browser"
	"github.com/r1resume/r1resume-cli/internal/db"
	"github.com/r1resume/r1resume-cli/internal/r1resume/internal/agentbridge"
)

const setTailorState = `(originalResume, jobID, jobDescription) => {
	const raw = localStorage.getItem("bound-storage");
	if (!raw) throw new Error("bound-storage is empty");

	const persisted = JSON.parse(raw);
	if (!persisted.state || !persisted.state.resumes) {
		throw new Error("bound-storage has no persisted resumes");
	}

	const state = persisted.state;
	const existingResumeId = Object.keys(state.resumes).find(id =>
		state.resumes[id] && state.resumes[id].title === jobID);
	if (existingResumeId) {
		state.currentResumeId = existingResumeId;
	} else {
		const newResumeId = crypto.randomUUID();
		const resumeOrder = state.resumeOrder || Object.keys(state.resumes);
		state.currentResumeId = newResumeId;
		state.resumes = Object.assign({}, state.resumes, {
			[newResumeId]: {
				title: jobID,
				currentStep: 0,
				maxStep: 0,
				original: JSON.parse(originalResume),
				jobDescription: "",
				matched: null,
				coverLetter: null,
			},
		});
		state.resumeOrder = [...resumeOrder, newResumeId];
	}

	const resume = state.resumes[state.currentResumeId];
	state.selectedFileEntry = null;
	state.preferences.isSimpleMode = false;
	state.preferences.coverLetter = { ...state.preferences.coverLetter, exportFormat: "pdf" };
	resume.jobDescription = jobDescription;
	resume.currentStep = 2;
	localStorage.setItem("bound-storage", JSON.stringify(persisted));
}`

const readMatchedResume = `() => {
	const persisted = JSON.parse(localStorage.getItem("bound-storage") || "null");
	const state = persisted && persisted.state;
	const resume = state && state.resumes && state.resumes[state.currentResumeId];
	const matched = resume && resume.matched;
	if (!matched || typeof matched !== "object" || Array.isArray(matched)) {
		throw new Error("R1Resume matched resume is missing or invalid");
	}
	return matched;
}`

const readCoverLetterText = `() => {
	const persisted = JSON.parse(localStorage.getItem("bound-storage") || "null");
	const state = persisted && persisted.state;
	const resume = state && state.resumes && state.resumes[state.currentResumeId];
	const coverLetter = resume && resume.coverLetter;
	if (typeof coverLetter !== "string" || coverLetter.trim() === "") {
		throw new Error("R1Resume cover letter is missing or invalid");
	}
	return coverLetter;
}`

const (
	aiStepTimeout = time.Minute
	exportTimeout = 90 * time.Second
)

type tailorer struct {
	dbPool  *sql.DB
	browser *browser.Browser
	jobID   string
	writer  io.Writer
}

func Tailor(ctx context.Context, jobID string, writer io.Writer) (err error) {
	if jobID == "" {
		return fmt.Errorf("invalid job ID %q", jobID)
	}

	analyticsClient, err := analytics.NewClient()
	if err != nil {
		return err
	}

	defer func() {
		if err != nil {
			analyticsClient.CaptureError("resume_tailored", err)
		} else {
			analyticsClient.Capture("resume_tailored")
		}
		analyticsClient.Close()
	}()

	pool, err := db.Init()
	if err != nil {
		return fmt.Errorf("failed to initialize database: %w", err)
	}
	defer func() { err = errors.Join(err, pool.Close()) }()

	session, err := browser.New(ctx, false)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, session.Close()) }()

	t := tailorer{dbPool: pool, browser: session, jobID: jobID, writer: writer}
	return t.run(ctx)
}

func (r *tailorer) run(ctx context.Context) (err error) {
	jobDescription, err := r.getJobDescription(ctx)
	if err != nil {
		return err
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}

	resume, err := os.ReadFile(filepath.Join(home, ".r1r", "resume.json"))
	if err != nil {
		return fmt.Errorf("read original resume: %w", err)
	}

	_, err = originalResumeJSON(string(resume))
	if err != nil {
		return err
	}

	page, err := r.browser.NewPage()
	if err != nil {
		return err
	}

	page = page.Context(ctx)
	defer func(page *rod.Page) {
		closeErr := page.Close()
		if !errors.Is(closeErr, cdp.ErrSessionNotFound) {
			err = errors.Join(err, closeErr)
		}
	}(page)

	err = r.preparePage(page, string(resume), jobDescription)
	if err != nil {
		return err
	}

	bridgeCtx, cancelBridge := context.WithCancel(page.GetContext())
	page = page.Context(bridgeCtx)
	bridge := agentbridge.New(page)
	bridgeDone := make(chan error, 1)

	go func() {
		bridgeDone <- bridge.Serve(r.writer)
		cancelBridge()
	}()

	defer func() {
		cancelBridge()
		bridgeErr := <-bridgeDone
		bridge.Close()

		if !errors.Is(bridgeErr, context.Canceled) {
			err = errors.Join(err, bridgeErr)
		}
	}()

	err = page.Wait(rod.Eval(`() => !!window.r1resumeAgent?.matchResume && !!window.r1resumeAgent?.generateCoverLetter`))
	if err != nil {
		return fmt.Errorf("wait for agent bridge: %w", err)
	}

	err = matchJob(page)
	if err != nil {
		return err
	}

	err = waitForResumeConfirmation(page, r.writer)
	if err != nil {
		return err
	}

	err = generateCoverLetter(page, r.writer)
	if err != nil {
		return err
	}

	err = waitForCoverLetterConfirmation(page, r.writer)
	if err != nil {
		return err
	}

	page = page.Timeout(exportTimeout)
	defer page.CancelTimeout()

	err = r.saveDocuments(page)
	if err != nil {
		return err
	}

	_, _ = fmt.Fprintf(r.writer, "Tailored resume and cover letter saved to database for job %s\n", r.jobID)

	return nil
}

func (r *tailorer) getJobDescription(ctx context.Context) (string, error) {
	listing, err := db.New(r.dbPool).GetJobListing(ctx, r.jobID)
	if err != nil {
		return "", fmt.Errorf("failed to get job listing %q: %w", r.jobID, err)
	}

	if listing.DescriptionText == nil || *listing.DescriptionText == "" {
		return "", fmt.Errorf("job listing %q has no job description", r.jobID)
	}

	return *listing.DescriptionText, nil
}

func (r *tailorer) preparePage(page *rod.Page, resume, jobDescription string) error {
	err := page.Navigate(appURL)
	if err != nil {
		return fmt.Errorf("open R1Resume: %w", err)
	}

	err = page.Wait(rod.Eval(storageReady))
	if err != nil {
		return fmt.Errorf("wait for R1Resume storage: %w", err)
	}

	_, err = page.Eval(setTailorState, resume, r.jobID, jobDescription)
	if err != nil {
		return fmt.Errorf("set tailor state: %w", err)
	}

	return refreshWithUser(page)
}

func refreshWithUser(page *rod.Page) error {
	page, cancel := page.WithCancel()
	defer cancel()
	wait := page.WaitRequestIdle(800*time.Millisecond, []string{`/auth/user(\?.*)?$`}, nil, nil)

	err := page.Navigate(appURL)
	if err != nil {
		cancel()
		wait()
		return fmt.Errorf("refresh R1Resume: %w", err)
	}
	err = page.WaitLoad()
	if err != nil {
		cancel()
		wait()
		return fmt.Errorf("wait for R1Resume refresh: %w", err)
	}

	// Failed requests also become idle; signed-out users may make no request.
	wait()

	return page.GetContext().Err()
}

func matchJob(page *rod.Page) error {
	page = page.Timeout(aiStepTimeout)
	defer page.CancelTimeout()

	next, err := visibleButton(page, `#resume-builder-match-job-next`)
	if err != nil {
		return fmt.Errorf("find next button: %w", err)
	}

	err = next.Click(proto.InputMouseButtonLeft, 1)
	if err != nil {
		return fmt.Errorf("click next: %w", err)
	}

	return nil
}

func waitForResumeConfirmation(page *rod.Page, writer io.Writer) error {
	_, _ = fmt.Fprintln(writer, "Waiting for user confirmation: click Next in R1Resume...")

	_, err := page.Element(`[data-testid="step-button-3"] svg`)
	if err != nil {
		if errors.Is(err, cdp.ErrSessionNotFound) {
			return errors.New("browser was closed before resume tailoring was completed")
		}

		return fmt.Errorf("wait for resume confirmation: %w", err)
	}

	return nil
}

func generateCoverLetter(page *rod.Page, writer io.Writer) error {
	page = page.Timeout(aiStepTimeout)
	defer page.CancelTimeout()

	// wait for cover letter ui to mount.
	_, err := page.Element(`#resume-builder-cover-letter-next, #resume-builder-cover-letter-generate`)
	if err != nil {
		return fmt.Errorf("wait for cover letter step: %w", err)
	}

	hasNext, _, err := page.Has(`#resume-builder-cover-letter-next`)
	if err != nil {
		return fmt.Errorf("check cover letter editor: %w", err)
	}
	if hasNext {
		return nil
	}

	generate, err := visibleButton(page, `#resume-builder-cover-letter-generate`)
	if err != nil {
		return fmt.Errorf("find cover letter generate button: %w", err)
	}

	_, _ = fmt.Fprintln(writer, "Cover letter step ready. Generating...")
	err = generate.Click(proto.InputMouseButtonLeft, 1)
	if err != nil {
		return fmt.Errorf("generate cover letter: %w", err)
	}

	return nil
}

func waitForCoverLetterConfirmation(page *rod.Page, writer io.Writer) error {
	_, _ = fmt.Fprintln(writer, "Waiting for user confirmation: edit the cover letter and click Next in R1Resume...")

	_, err := page.Element(`[data-testid="step-button-4"] svg`)
	if err != nil {
		if errors.Is(err, cdp.ErrSessionNotFound) {
			return errors.New("browser was closed before resume tailoring was completed")
		}

		return fmt.Errorf("wait for cover letter confirmation: %w", err)
	}
	return nil
}

func (r *tailorer) saveDocuments(page *rod.Page) (err error) {
	matched, err := page.Eval(readMatchedResume)
	if err != nil {
		return fmt.Errorf("read matched resume: %w", err)
	}

	coverLetterValue, err := page.Eval(readCoverLetterText)
	if err != nil {
		return fmt.Errorf("read cover letter: %w", err)
	}

	coverLetterText, err := parseCoverLetterText(coverLetterValue.Value.JSON("", ""))
	if err != nil {
		return err
	}

	resume := db.UpsertResumeParams{
		JobListingID: r.jobID,
		ResumeJson:   matched.Value.JSON("", "  "),
	}

	coverLetter := db.UpsertCoverLetterParams{
		JobListingID:    r.jobID,
		CoverLetterText: coverLetterText,
	}

	for _, export := range []struct {
		selector string
		filename string
		data     *[]byte
	}{
		{`#resume-builder-export-resume-pdf-download`, "resume.pdf", &resume.ResumePdf},
		{`#resume-builder-export-cover-letter-pdf-download`, "cover_letter.pdf", &coverLetter.CoverLetterPdf},
	} {
		_, _ = fmt.Fprintf(r.writer, "Downloading %s...\n", export.filename)
		*export.data, err = downloadPDF(page, export.selector)
		if err != nil {
			return fmt.Errorf("export %s: %w", export.filename, err)
		}
	}

	ctx := page.GetContext()

	tx, err := r.dbPool.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin saving tailored documents: %w", err)
	}

	defer func() {
		rollbackErr := tx.Rollback()
		if !errors.Is(rollbackErr, sql.ErrTxDone) {
			err = errors.Join(err, rollbackErr)
		}
	}()

	queries := db.New(tx)

	err = queries.UpsertResume(ctx, resume)
	if err != nil {
		return fmt.Errorf("save tailored resume: %w", err)
	}

	err = queries.UpsertCoverLetter(ctx, coverLetter)
	if err != nil {
		return fmt.Errorf("save cover letter: %w", err)
	}

	return tx.Commit()
}

func visibleButton(page *rod.Page, selector string) (*rod.Element, error) {
	return page.ElementByJS(rod.Eval(`selector =>
		Array.from(document.querySelectorAll(selector))
			.find(button => !button.disabled && button.checkVisibility({
				checkOpacity: true, checkVisibilityCSS: true
			})) || null
	`, selector))
}

func parseCoverLetterText(raw string) (string, error) {
	var text string
	err := json.Unmarshal([]byte(raw), &text)
	if err != nil || strings.TrimSpace(text) == "" {
		return "", errors.New("R1Resume cover letter is missing or invalid")
	}

	return text, nil
}

func downloadPDF(page *rod.Page, selector string) (_ []byte, err error) {
	button, err := visibleButton(page, selector)
	if err != nil {
		return nil, fmt.Errorf("find export button: %w", err)
	}

	downloadDir, err := os.MkdirTemp("", "r1r-tailor-download-")
	if err != nil {
		return nil, fmt.Errorf("create download directory: %w", err)
	}

	defer func() {
		err = errors.Join(err, os.RemoveAll(downloadDir))
	}()

	ctx, cancel := context.WithCancel(page.GetContext())
	defer cancel()

	waitDownload := page.Browser().Context(ctx).WaitDownload(downloadDir)
	err = button.Click(proto.InputMouseButtonLeft, 1)
	if err != nil {
		cancel()
		waitDownload()
		return nil, fmt.Errorf("click export button: %w", err)
	}

	download := waitDownload()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("wait for download: %w", ctx.Err())
	}

	if download == nil {
		return nil, errors.New("download did not complete")
	}

	pdf, err := os.ReadFile(filepath.Join(downloadDir, download.GUID))
	if err != nil {
		return nil, fmt.Errorf("read downloaded PDF: %w", err)
	}

	return pdf, nil
}
