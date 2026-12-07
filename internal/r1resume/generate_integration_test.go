//go:build integration

package r1resume

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

func TestResumeDownloadWaitsForCompletedResume(t *testing.T) {
	page := generateTestPage(t)
	release := make(chan struct{})
	started := make(chan struct{})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, `<a id="cover" href="/cover-letter.pdf">Cover</a><a id="resume" href="/resume.pdf">Resume</a>`)

			return
		}

		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", `attachment; filename="`+r.URL.Path[1:]+`"`)
		_, _ = io.WriteString(w, "%PDF-start")
		w.(http.Flusher).Flush()

		if r.URL.Path == "/resume.pdf" {
			close(started)

			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}

		_, _ = io.WriteString(w, "-finished")
	}))
	defer server.Close()
	defer close(release)

	capture, err := captureResumeDownload(page, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	defer capture.Close()

	done := make(chan []byte, 1)
	failed := make(chan error, 1)
	go func() {
		pdf, err := capture.Wait()
		if err != nil {
			failed <- err

			return
		}

		done <- pdf
	}()

	page.MustNavigate(server.URL).MustWaitLoad()
	page.MustReload().MustWaitLoad()
	page.MustElement("#cover").MustClick()

	select {
	case <-done:
		t.Fatal("cover letter finished resume capture")
	case err := <-failed:
		t.Fatal(err)
	case <-time.After(200 * time.Millisecond):
	}

	page.MustElement("#resume").MustClick()
	<-started

	select {
	case <-done:
		t.Fatal("unfinished download finished resume capture")
	case err := <-failed:
		t.Fatal(err)
	case <-time.After(200 * time.Millisecond):
	}

	release <- struct{}{}

	select {
	case pdf := <-done:
		if string(pdf) != "%PDF-start-finished" {
			t.Fatalf("PDF = %q", pdf)
		}
	case err := <-failed:
		t.Fatal(err)
	case <-time.After(5 * time.Second):
		t.Fatal("completed resume was not captured")
	}
}

func TestResumeDownloadAutomaticallyDownloadsAtExportStep(t *testing.T) {
	page := generateTestPage(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, `<button id="next" onclick="this.outerHTML = '<a id=resume-builder-export-resume-pdf-download href=/resume.pdf>Download</a>'">Next</button>`)

			return
		}

		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", `attachment; filename="resume.pdf"`)
		_, _ = io.WriteString(w, "%PDF-resume")
	}))
	defer server.Close()

	capture, err := captureResumeDownload(page, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer capture.Close()

	page.MustNavigate(server.URL).MustWaitLoad()
	done := make(chan error, 1)
	go func() {
		pdf, err := capture.Download(page)
		if err == nil && string(pdf) != "%PDF-resume" {
			err = errors.New("downloaded PDF does not match resume")
		}
		done <- err
	}()

	select {
	case err := <-done:
		t.Fatalf("download finished before Next: %v", err)
	case <-time.After(200 * time.Millisecond):
	}

	page.MustElement("#next").MustClick()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("resume was not automatically downloaded after Next")
	}
}

func generateTestPage(t *testing.T) *rod.Page {
	t.Helper()

	bin, found := launcher.LookPath()
	if !found {
		t.Fatal("Chrome/Chromium is required for this integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)

	chrome := launcher.New().Bin(bin).UserDataDir(t.TempDir()).Headless(true).Leakless(false)
	t.Cleanup(chrome.Kill)

	endpoint, err := chrome.Context(ctx).Launch()
	if err != nil {
		t.Fatal(err)
	}
	browser := rod.New().ControlURL(endpoint).Context(ctx)
	err = browser.Connect()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = browser.Close() })

	page, err := browser.Page(proto.TargetCreateTarget{URL: "about:blank"})
	if err != nil {
		t.Fatal(err)
	}

	return page
}

func TestExistingResumeReopensBeforeExport(t *testing.T) {
	page := generateTestPage(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "<html></html>")
	}))
	defer server.Close()
	page.MustNavigate(server.URL).MustWaitLoad()

	for _, step := range []int{0, 1, 2, 5} {
		page.MustEval(`(step) => localStorage.setItem("bound-storage", JSON.stringify({state: {
			currentResumeId: "other", resumes: {saved: {
				title: "r1resume-cli", currentStep: step, maxStep: step, original: {name: "Saved Name"}
			}}
		}}))`, step)
		page.MustEval(ensureDefaultResume, defaultResumeDataJSON)
		got := page.MustEval(`() => {
			const state = JSON.parse(localStorage.getItem("bound-storage")).state;
			return {id: state.currentResumeId, ...state.resumes.saved};
		}`)
		if got.Get("currentStep").Int() != min(step, 1) {
			t.Errorf("step %d reopened at %d, want %d", step, got.Get("currentStep").Int(), min(step, 1))
		}
		if got.Get("id").Str() != "saved" || got.Get("original.name").Str() != "Saved Name" || got.Get("maxStep").Int() != step {
			t.Fatalf("saved resume was changed: %s", got.JSON("", ""))
		}
	}

	page.MustEval(`() => localStorage.setItem("bound-storage", JSON.stringify({state: {resumes: {}}}))`)
	page.MustEval(ensureDefaultResume, defaultResumeDataJSON)
	step := page.MustEval(`() => {
		const state = JSON.parse(localStorage.getItem("bound-storage")).state;
		return state.resumes[state.currentResumeId].currentStep;
	}`).Int()
	if step != 0 {
		t.Fatalf("new resume opened at step %d, want 0", step)
	}

	page.MustEval(ensureDefaultResume, defaultResumeDataJSON)
	count := page.MustEval(`() => Object.keys(JSON.parse(localStorage.getItem("bound-storage")).state.resumes).length`).Int()
	if count != 1 {
		t.Fatalf("reopening the new default resume left %d resumes, want 1", count)
	}
}

func TestResumeDownloadCancellation(t *testing.T) {
	page := generateTestPage(t)
	ctx, cancel := context.WithCancel(page.GetContext())
	defer cancel()

	capture, err := captureResumeDownload(page.Context(ctx), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer capture.Close()
	cancel()

	if _, err := capture.Wait(); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled capture = %v", err)
	}

	var behavior proto.BrowserSetDownloadBehavior
	capture.Close()

	if !page.Browser().LoadState("", &behavior) || behavior.Behavior != proto.BrowserSetDownloadBehaviorBehaviorDefault {
		t.Fatal("capture did not restore browser download behavior")
	}
}

func TestResumeDownloadCanceledByBrowser(t *testing.T) {
	page := generateTestPage(t)
	release := make(chan struct{})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, `<a href="/resume.pdf">Download</a>`)

			return
		}

		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", `attachment; filename="resume.pdf"`)
		_, _ = io.WriteString(w, "%PDF-start")
		w.(http.Flusher).Flush()

		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer server.Close()
	defer close(release)

	capture, err := captureResumeDownload(page, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer capture.Close()

	var began proto.BrowserDownloadWillBegin
	waitBegin := page.Browser().WaitEvent(&began)

	page.MustNavigate(server.URL).MustWaitLoad()
	page.MustElement("a").MustClick()
	waitBegin()

	if err := (proto.BrowserCancelDownload{GUID: began.GUID, BrowserContextID: page.Browser().BrowserContextID}).Call(page.Browser()); err != nil {
		t.Fatal(err)
	}
	if pdf, err := capture.Wait(); err == nil || len(pdf) != 0 {
		t.Fatalf("canceled download returned PDF %q, error %v", pdf, err)
	}
}
