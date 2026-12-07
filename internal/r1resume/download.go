package r1resume

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

type resumeDownload struct {
	wait  func() ([]byte, error)
	close func()
}

func captureResumeDownload(page *rod.Page, dir string) (*resumeDownload, error) {
	ctx, cancel := context.WithCancel(page.GetContext())
	browser := page.Browser().Context(ctx)
	previous := proto.BrowserSetDownloadBehavior{
		Behavior:         proto.BrowserSetDownloadBehaviorBehaviorDefault,
		BrowserContextID: browser.BrowserContextID,
	}
	browser.LoadState("", &previous)

	err := (proto.BrowserSetDownloadBehavior{
		Behavior:         proto.BrowserSetDownloadBehaviorBehaviorAllowAndName,
		BrowserContextID: browser.BrowserContextID,
		DownloadPath:     dir,
		EventsEnabled:    true,
	}).Call(browser)
	if err != nil {
		cancel()

		return nil, err
	}

	var once sync.Once
	closeCapture := func() {
		once.Do(func() {
			cancel()

			cleanup := browser.Context(context.WithoutCancel(ctx)).Timeout(time.Second)
			defer cleanup.CancelTimeout()

			_ = previous.Call(cleanup)
		})
	}

	resumes := make(map[string]bool)
	completed := ""
	var downloadErr error

	wait := browser.EachEvent(func(event *proto.BrowserDownloadWillBegin) {
		if event.SuggestedFilename == "resume.pdf" && event.FrameID == page.FrameID {
			resumes[event.GUID] = true
		}
	}, func(event *proto.BrowserDownloadProgress) bool {
		if !resumes[event.GUID] {
			return false
		}

		switch event.State {
		case proto.BrowserDownloadProgressStateCompleted:
			completed = event.GUID

			return true
		case proto.BrowserDownloadProgressStateCanceled:
			downloadErr = errors.New("resume PDF download canceled")

			return true
		}

		return false
	}, func(event *proto.TargetTargetDestroyed) bool {
		if event.TargetID != page.TargetID {
			return false
		}

		downloadErr = errors.New("browser was closed before resume download completed")

		return true
	})

	return &resumeDownload{wait: func() ([]byte, error) {
		wait()
		if downloadErr != nil {
			return nil, downloadErr
		}

		if completed == "" {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}

			return nil, errors.New("browser disconnected before resume download completed")
		}

		pdf, err := os.ReadFile(filepath.Join(dir, completed))
		if err != nil {
			return nil, fmt.Errorf("read downloaded resume PDF: %w", err)
		}

		return pdf, nil
	}, close: closeCapture}, nil
}

func (d *resumeDownload) Wait() ([]byte, error) { return d.wait() }

func (d *resumeDownload) Download(page *rod.Page) ([]byte, error) {
	button, err := page.Element(`#resume-builder-export-resume-pdf-download`)
	if err != nil {
		return nil, fmt.Errorf("find resume download button: %w", err)
	}

	err = button.Click(proto.InputMouseButtonLeft, 1)
	if err != nil {
		return nil, fmt.Errorf("click resume download button: %w", err)
	}

	return d.Wait()
}

func (d *resumeDownload) Close() { d.close() }
