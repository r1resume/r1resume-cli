//go:build integration

package agentbridge

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

type stubResumeHarness func(context.Context, string) (json.RawMessage, error)

func (s stubResumeHarness) extractResume(ctx context.Context, text string) (json.RawMessage, error) {
	return s(ctx, text)
}

func (s stubResumeHarness) matchResume(ctx context.Context, input tailoringInput) (json.RawMessage, error) {
	return s(ctx, input.JobDescription)
}

func (s stubResumeHarness) generateCoverLetter(ctx context.Context, input tailoringInput) (json.RawMessage, error) {
	return s(ctx, input.JobDescription)
}

func TestTailoringBridgeRequests(t *testing.T) {
	page := extractTestPage(t)
	bridge := listenForTest(t, page)
	cancel := cancelExtractions(t, bridge)

	var calls atomic.Int32
	bridge.harness = stubResumeHarness(func(_ context.Context, job string) (json.RawMessage, error) {
		calls.Add(1)

		switch job {
		case "match":
			return json.RawMessage(validResume), nil
		case "letter":
			return json.RawMessage(`"Dear Hiring Manager,"`), nil
		case "invalid":
			return json.RawMessage(`{}`), nil
		default:
			return nil, errors.New("agent failed")
		}
	})

	done := make(chan error, 1)
	go func() { done <- bridge.Serve(io.Discard) }()
	defer func() { cancel(); <-done }()

	page.MustWait(`() => !!window.r1resumeAgent`)
	if !page.MustEval(`() => typeof window.r1resumeAgent.matchResume === 'function'`).Bool() {
		t.Fatal("missing match method")
	}

	page.MustEval(`(resume) => { window.inputResume = JSON.parse(resume); }`, validResume)

	for _, method := range []string{"matchResume", "generateCoverLetter"} {
		for _, job := range []string{"", "invalid", "failure"} {
			if !page.Timeout(5*time.Second).MustEval(`async (method, job) => {
				try { await window.r1resumeAgent[method]({jobDescription: job, originalResume: window.inputResume, resume: window.inputResume}); return false; }
				catch (error) { return error instanceof Error && !!error.message; }
			}`, method, job).Bool() {
				t.Fatalf("%s accepted %q", method, job)
			}
		}
	}

	if calls.Load() != 4 {
		t.Fatalf("empty jobs reached agent: calls=%d", calls.Load())
	}

	if !page.Timeout(5 * time.Second).MustEval(`async () => {
		const resume = await window.r1resumeAgent.matchResume({jobDescription: 'match', originalResume: window.inputResume});
		const letter = await window.r1resumeAgent.generateCoverLetter({jobDescription: 'letter', resume});
		return resume.name === 'Applicant' && letter === 'Dear Hiring Manager,';
	}`).Bool() {
		t.Fatal("tailoring did not recover after failures")
	}
}

func extractTestPage(t *testing.T) *rod.Page {
	t.Helper()

	bin, found := launcher.LookPath()
	if !found {
		t.Fatal("Chrome/Chromium is required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	t.Cleanup(cancel)

	chrome := launcher.New().Bin(bin).UserDataDir(t.TempDir()).Headless(true).Leakless(false)
	t.Cleanup(chrome.Kill)
	endpoint, err := chrome.Context(ctx).Launch()
	if err != nil {
		t.Fatal(err)
	}

	browser := rod.New().ControlURL(endpoint).Context(ctx)
	if err = browser.Connect(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = browser.Close() })

	page, err := browser.Page(proto.TargetCreateTarget{URL: "about:blank"})
	if err != nil {
		t.Fatal(err)
	}

	return page
}

func TestAccountFreeExtractionBrowser(t *testing.T) {
	for _, failure := range []string{"", "agent", "schema", "empty text"} {
		t.Run(failure, func(t *testing.T) {
			page := extractTestPage(t)
			bridge := listenForTest(t, page)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/html")
				_, _ = io.WriteString(w, `<button id="resume-builder-import-next"><span>Import</span></button><button id="resume-builder-build-next">Build next</button><button id="skip">Skip</button>`)
			}))
			defer server.Close()

			if err := page.Navigate(server.URL); err != nil {
				t.Fatal(err)
			}
			page.MustWaitLoad()
			page.MustEval(`(failure) => {
				window.calls = []; window.uiCalls = []; window.step = 0; window.appRequests = 0; window.failure = failure;
				window.fetch = () => { window.appRequests++; return Promise.resolve({}); };
				document.getElementById('resume-builder-import-next').onclick = () => {
					if (window.uiPending) return;
					if (!window.r1resumeAgent?.extractResume) { fetch('/ai/extract-resume'); return; }
					window.uiPending = true;
					window.r1resumeAgent.extractResume(window.failure === 'empty text' ? ' ' : 'Applicant resume')
						.then(resume => { window.original = resume; window.step = 1; })
                        .catch(error => { window.lastToast = {title: 'Resume extraction failed', description: error.message}; })
                        .finally(() => { window.uiPending = false; });
				};
				document.getElementById('skip').onclick = () => { window.step = 1; };
				document.getElementById('resume-builder-build-next').onclick = () => { window.step = 2; };
				Object.defineProperty(document, 'modelContext', {configurable:true, get() { throw Error('Agent must not access WebMCP'); }});
			}`, failure)

			var attempts atomic.Int32
			var fail atomic.Bool
			fail.Store(failure != "")
			harness := stubResumeHarness(func(_ context.Context, text string) (json.RawMessage, error) {
				if text != "Applicant resume" {
					return nil, errors.New("unexpected extracted resume text")
				}

				attempts.Add(1)
				page.MustEval(`() => window.calls.push('agent')`)
				if fail.Load() && failure == "agent" {
					return nil, errors.New("fixture agent failure")
				}
				if fail.Load() && failure == "schema" {
					return json.RawMessage(`{}`), nil
				}

				return json.RawMessage(validResume), nil
			})

			done := make(chan error, 1)
			cancel := cancelExtractions(t, bridge)
			bridge.harness = harness
			go func() { done <- bridge.Serve(io.Discard) }()
			page.MustWait(`() => !!window.r1resumeAgent`)
			page.MustEval(`() => { const target = document.querySelector('#resume-builder-import-next span'); target.click(); target.click(); target.click(); }`)

			if failure != "" {
				page.MustWait(`() => window.lastToast?.title === 'Resume extraction failed' && !window.uiPending`)
				if page.MustEval(`() => window.step`).Int() != 0 {
					t.Fatal("failure advanced upload")
				}
				want := []string{}
				if failure != "empty text" {
					want = append(want, "agent")
				}
				var got []string
				if err := json.Unmarshal([]byte(page.MustEval(`() => window.calls`).JSON("", "")), &got); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("failed attempt calls=%v, want %v", got, want)
				}
				fail.Store(false)
				page.MustEval(`() => { window.failure = ''; document.querySelector('#resume-builder-import-next span').click(); }`)
			}

			if err := page.Timeout(5 * time.Second).Wait(rod.Eval(`() => window.step === 1 && !window.uiPending`)); err != nil {
				t.Fatalf("extraction did not finish: %v; state=%s", err, page.MustEval(`() => ({step:window.step,calls:window.calls,toast:window.lastToast})`).JSON("", ""))
			}
			if page.MustEval(`() => window.appRequests`).Int() != 0 {
				t.Fatal("authenticated handler reached")
			}

			wantAttempts := int32(1)
			if failure == "agent" || failure == "schema" {
				wantAttempts = 2
			}
			if attempts.Load() != wantAttempts {
				t.Fatalf("agent attempts=%d, want %d", attempts.Load(), wantAttempts)
			}

			calls := page.MustEval(`() => window.calls.join(',')`).Str()
			if !strings.HasSuffix(calls, "agent") {
				t.Fatalf("wrong ordering: %s", calls)
			}
			if page.MustEval(`() => window.original.name`).Str() != "Applicant" {
				t.Fatal("extraction did not return the validated resume")
			}

			page.MustEval(`() => { window.original.name = 'Edited by user'; localStorage.setItem('bound-storage', JSON.stringify({state:{currentResumeId:'test',resumes:{test:{original:window.original}}}})); document.getElementById('resume-builder-build-next').click(); }`)
			cancel()

			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}

			resume := page.MustEval(`() => JSON.parse(localStorage.getItem('bound-storage')).state.resumes.test.original`).JSON("", "")
			if !strings.Contains(resume, "Edited by user") {
				t.Fatal("review edit was lost")
			}
		})
	}
}

func TestExtractionBridgePreservesManualSkip(t *testing.T) {
	page := extractTestPage(t)
	page.MustSetDocumentContent(`<button id="skip" onclick="window.skipped=true">Skip</button><button id="resume-builder-build-next">Next</button>`)
	bridge := listenForTest(t, page)
	cancel := cancelExtractions(t, bridge)
	done := make(chan error, 1)
	bridge.harness = stubResumeHarness(func(context.Context, string) (json.RawMessage, error) {
		t.Error("manual skip invoked agent")

		return nil, nil
	})

	go func() { done <- bridge.Serve(io.Discard) }()
	page.MustWait(`() => !!window.r1resumeAgent`)
	page.MustEval(`() => { document.getElementById('skip').click(); document.getElementById('resume-builder-build-next').click(); }`)
	cancel()

	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if !page.MustEval(`() => window.skipped === true`).Bool() {
		t.Fatal("manual skip intercepted")
	}
}

func TestExtractionBridgeHandoff(t *testing.T) {
	page := extractTestPage(t)
	page.MustEval(`() => {
		window.received = [];
		window.r1resumeExtractBinding = rawText => {
			window.received.push(rawText);
			window.r1resumeAgent.finish({name: 'Applicant'}, rawText === 'bad' ? 'fixture error' : '');
		};
	}`)
	page.MustEval(bridgeScript)
	page.MustEval(`() => {
        window.bridge = window.r1resumeAgent;
        window.request = window.r1resumeAgent.extractResume('Applicant resume');
        window.request.then(value => { window.resolved = value.name === 'Applicant'; });
    }`)
	page.MustEval(bridgeScript)

	if !page.MustEval(`() => {
		return window.request instanceof Promise && window.resolved &&
			window.received.join(',') === 'Applicant resume' &&
			window.r1resumeAgent === window.bridge;
	}`).Bool() {
		t.Fatal("bridge must forward raw text asynchronously and preserve its identity")
	}
	if !page.MustEval(`async () => { try { await window.r1resumeAgent.extractResume('bad'); return false; } catch (error) { return error instanceof Error && error.message === 'fixture error'; } }`).Bool() {
		t.Fatal("binding errors must reject as Error objects")
	}
}

func TestTailoringBridgeHandoff(t *testing.T) {
	page := extractTestPage(t)
	page.MustEval(`() => {
		window.received = [];
		window.r1resumeMatchBinding = input => {
			window.received.push(JSON.parse(input));
			window.r1resumeAgent.finish({name: 'Matched'}, '');
		};
		window.r1resumeCoverLetterBinding = input => {
			window.received.push(JSON.parse(input));
			window.r1resumeAgent.finish('Dear Hiring Manager,', '');
		};
	}`)
	page.MustEval(bridgeScript)

	if !page.MustEval(`() => typeof window.r1resumeAgent.matchResume === 'function' && typeof window.r1resumeAgent.generateCoverLetter === 'function'`).Bool() {
		t.Fatal("tailoring methods are missing")
	}

	if !page.MustEval(`async () => {
		const matched = await window.r1resumeAgent.matchResume({jobDescription: 'Engineer', originalResume: {name: 'Applicant'}});
		const letter = await window.r1resumeAgent.generateCoverLetter({jobDescription: 'Engineer', resume: matched});
		return matched.name === 'Matched' && letter === 'Dear Hiring Manager,' &&
			window.received[0].originalResume.name === 'Applicant' && window.received[1].resume.name === 'Matched';
	}`).Bool() {
		t.Fatal("tailoring inputs or results were lost")
	}
}

func TestTailoringBridgePendingRequests(t *testing.T) {
	page := extractTestPage(t)
	page.MustEval(`() => { window.r1resumeMatchBinding = () => {}; }`)
	page.MustEval(bridgeScript)

	if !page.MustEval(`async () => {
		const bridge = window.r1resumeAgent;
		const match = bridge.matchResume({jobDescription: 'Engineer', originalResume: {name: 'Applicant'}});
		const duplicate = bridge.matchResume({jobDescription: 'Engineer', originalResume: {name: 'Applicant'}});
		let busy = false;
		try { await bridge.generateCoverLetter({jobDescription: 'Engineer', resume: {name: 'Applicant'}}); }
		catch (error) { busy = error instanceof Error && error.message.includes('in progress'); }
		bridge.close();
		let disconnected = false;
		try { await match; } catch (error) { disconnected = error.message.includes('disconnected'); }
		return match === duplicate && busy && disconnected && !window.r1resumeAgent;
	}`).Bool() {
		t.Fatal("overlapping operations or disconnect were not handled")
	}
}

func TestBridgeRejectsOverlappingDifferentInputs(t *testing.T) {
	page := extractTestPage(t)
	page.MustEval(`() => {
		window.r1resumeExtractBinding = window.r1resumeMatchBinding = window.r1resumeCoverLetterBinding = () => {};
	}`)
	page.MustEval(bridgeScript)

	for _, method := range []string{"extractResume", "matchResume", "generateCoverLetter"} {
		if !page.MustEval(`async method => {
			const bridge = window.r1resumeAgent;
			const first = bridge[method](method === 'extractResume' ? 'First' : {jobDescription:'First'});
			const second = bridge[method](method === 'extractResume' ? 'Second' : {jobDescription:'Second'})
				.then(() => false, error => error instanceof Error && error.message.includes('in progress'));
			bridge.finish('first result', '');
			return (await first) === 'first result' && await second;
		}`, method).Bool() {
			t.Fatalf("%s reused a result for different input", method)
		}
	}
}

func TestTailoringNavigationCancelsAgent(t *testing.T) {
	for _, method := range []string{"matchResume", "generateCoverLetter"} {
		t.Run(method, func(t *testing.T) {
			page := extractTestPage(t)
			bridge := listenForTest(t, page)
			cancel := cancelExtractions(t, bridge)
			started, stopped := make(chan struct{}), make(chan struct{})
			bridge.harness = stubResumeHarness(func(ctx context.Context, _ string) (json.RawMessage, error) {
				close(started)
				<-ctx.Done()
				close(stopped)

				return nil, ctx.Err()
			})

			done := make(chan error, 1)
			go func() { done <- bridge.Serve(io.Discard) }()
			defer func() { cancel(); <-done }()

			page.MustWait(`() => !!window.r1resumeAgent`)
			page.MustEval(`(method, resume) => {
				window.pending = window.r1resumeAgent[method]({jobDescription:'Engineer', originalResume:JSON.parse(resume), resume:JSON.parse(resume)}).catch(() => {});
			}`, method, validResume)

			select {
			case <-started:
			case <-time.After(5 * time.Second):
				t.Fatal("agent did not start")
			}

			page.MustNavigate("about:blank?reloaded").MustWaitLoad()

			select {
			case <-stopped:
			case <-time.After(5 * time.Second):
				t.Fatal("navigation left agent running")
			}

			page.MustWait(`() => !!window.r1resumeAgent?.matchResume && !!window.r1resumeAgent?.generateCoverLetter`)
		})
	}
}

const lifecycleFixture = `<button id="resume-builder-import-next">Next</button><button id="resume-builder-build-next">Build</button><script>
window.writes = []; window.toasts = []; window.appRequests = 0; window.uiPending = false; window.finishes = 0;
document.getElementById('resume-builder-import-next').onclick = () => {
  if (window.uiPending) return;
  if (!window.r1resumeAgent?.extractResume) { window.appRequests++; return; }
  window.uiPending = true;
  window.r1resumeAgent.extractResume('Applicant resume')
    .then(resume => { window.original = resume; window.writes.push('resume', 'step'); })
    .catch(error => window.toasts.push({title: 'Resume extraction failed', description: error.message}))
    .finally(() => { window.uiPending = false; window.finishes++; });
};
Object.defineProperty(document, 'modelContext', {configurable:true, get() { throw Error('Agent must not access WebMCP'); }});
</script>`

func listenForTest(t *testing.T, page *rod.Page) *Bridge {
	t.Helper()

	bridge := New(page)
	t.Cleanup(bridge.Close)

	return bridge
}

func cancelExtractions(t *testing.T, bridge *Bridge) context.CancelFunc {
	t.Helper()

	ctx, cancel := context.WithCancel(bridge.page.GetContext())
	t.Cleanup(cancel)
	bridge.page = bridge.page.Context(ctx)

	return cancel
}

func lifecyclePage(t *testing.T) (*rod.Page, *Bridge) {
	t.Helper()

	page := extractTestPage(t)
	bridge := listenForTest(t, page)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, lifecycleFixture)
	}))
	t.Cleanup(server.Close)
	page.MustNavigate(server.URL).MustWaitLoad()

	return page, bridge
}

func TestExtractionReloadDuringExtraction(t *testing.T) {
	page, bridge := lifecyclePage(t)
	cancel := cancelExtractions(t, bridge)
	started := make(chan int32, 2)
	releaseOld := make(chan struct{}, 1)
	releaseNew := make(chan struct{}, 1)
	t.Cleanup(func() {
		select {
		case releaseOld <- struct{}{}:
		default:
		}
	})

	var calls atomic.Int32
	harness := stubResumeHarness(func(ctx context.Context, _ string) (json.RawMessage, error) {
		n := calls.Add(1)
		started <- n

		if n == 1 {
			<-releaseOld

			return json.RawMessage(validResume), nil
		}

		select {
		case <-releaseNew:
			return json.RawMessage(validResume), nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})

	done := make(chan error, 1)
	bridge.harness = harness
	go func() { done <- bridge.Serve(io.Discard) }()
	page.MustWait(`() => !!window.r1resumeAgent`)
	page.MustEval(`() => document.getElementById('resume-builder-import-next').click()`)
	<-started

	page.MustReload()
	page.MustWait(`() => !!document.getElementById('resume-builder-import-next')`)
	if !page.MustEval(`() => !window.uiPending && !window.__r1resumeAgent`).Bool() {
		t.Fatal("reload must start idle")
	}

	page.MustEval(`() => document.getElementById('resume-builder-import-next').click()`)

	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("new request remained blocked behind the interrupted document")
	}

	releaseOld <- struct{}{}

	if !page.MustEval(`() => window.uiPending && window.writes.length === 0 && window.toasts.length === 0`).Bool() {
		t.Fatal("old attempt wrote or cleared the new request")
	}

	releaseNew <- struct{}{}
	page.MustWait(`() => !window.uiPending && window.writes.length === 2`)

	if page.MustEval(`() => window.appRequests`).Int() != 0 {
		t.Fatal("external extraction invoked authenticated extraction")
	}

	page.MustReload()
	page.MustWait(`() => !!document.getElementById('resume-builder-build-next')`)
	page.MustEval(`() => document.getElementById('resume-builder-build-next').click()`)
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	bridge.Close()

	if !page.MustEval(`() => !window.r1resumeAgent && !window.uiPending`).Bool() {
		t.Fatal("controlled completion must remove its bridge")
	}
}

func TestExtractionRejectsInvalidInput(t *testing.T) {
	for _, input := range []string{"undefined", "null", "42", "{}", "''", "'  '"} {
		t.Run(input, func(t *testing.T) {
			page, bridge := lifecyclePage(t)
			cancel := cancelExtractions(t, bridge)
			var calls atomic.Int32
			harness := stubResumeHarness(func(context.Context, string) (json.RawMessage, error) {
				calls.Add(1)

				return json.RawMessage(validResume), nil
			})

			done := make(chan error, 1)
			bridge.harness = harness
			go func() { done <- bridge.Serve(io.Discard) }()
			page.MustWait(`() => !!window.r1resumeAgent`)
			if !page.MustEval(`async () => { try { await window.r1resumeAgent.extractResume(` + input + `); return false; } catch (error) { return error instanceof Error && !!error.message; } }`).Bool() {
				t.Fatal("invalid raw text must reject with a useful error")
			}
			if calls.Load() != 0 {
				t.Fatal("invalid input invoked agent")
			}

			page.MustEval(`() => document.getElementById('resume-builder-build-next').click()`)
			cancel()
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
		})
	}
}

func TestExtractionCancellationLeavesCleanupToCaller(t *testing.T) {
	page, bridge := lifecyclePage(t)
	ctx, cancel := context.WithCancel(page.GetContext())
	bridge.page = bridge.page.Context(ctx)
	done := make(chan error, 1)
	go func() { done <- bridge.Serve(io.Discard) }()
	page.MustWait(`() => !!window.r1resumeAgent`)
	cancel()

	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation error = %v", err)
	}
	if !page.MustEval(`() => !!window.r1resumeAgent`).Bool() {
		t.Fatal("stopping extractions removed the caller-owned bridge")
	}
	bridge.Close()

	if !page.MustEval(`() => !window.r1resumeAgent && !window.uiPending`).Bool() {
		t.Fatal("cancellation left the bridge available")
	}
}

func TestExtractionBridgeIsOnlyAvailableWhileReadyToServe(t *testing.T) {
	page, bridge := lifecyclePage(t)
	if page.MustEval(`() => !!window.r1resumeAgent`).Bool() {
		t.Fatal("bridge was exposed before serving could receive requests")
	}

	cancel := cancelExtractions(t, bridge)
	done := make(chan error, 1)
	bridge.harness = stubResumeHarness(func(context.Context, string) (json.RawMessage, error) {
		return json.RawMessage(validResume), nil
	})
	go func() { done <- bridge.Serve(io.Discard) }()
	page.MustWait(`() => !!window.r1resumeAgent`)
	page.MustEval(`() => document.getElementById('resume-builder-import-next').click()`)
	page.MustWait(`() => window.writes.length === 2`)
	cancel()
	<-done
	bridge.Close()
	page.MustReload().MustWaitLoad()
	if page.MustEval(`() => !!window.r1resumeAgent`).Bool() {
		t.Fatal("closed bridge was reinstalled on reload")
	}
}

func TestExtractionTabClosureCancelsExtraction(t *testing.T) {
	page, bridge := lifecyclePage(t)
	started := make(chan struct{})
	done := make(chan error, 1)
	harness := stubResumeHarness(func(ctx context.Context, _ string) (json.RawMessage, error) {
		close(started)
		<-ctx.Done()

		return nil, ctx.Err()
	})
	bridge.harness = harness
	go func() { done <- bridge.Serve(io.Discard) }()
	page.MustWait(`() => !!window.r1resumeAgent`)
	page.MustEval(`() => document.getElementById('resume-builder-import-next').click()`)
	<-started
	page.MustClose()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("closed tab did not stop serving extractions")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("closed tab left extraction running")
	}
}

type failedExtractionWriter struct{}

func TestExtractionCallerCancelsBeforeCloseRejectsPending(t *testing.T) {
	page, bridge := lifecyclePage(t)
	cancel := cancelExtractions(t, bridge)
	started := make(chan struct{})
	stopped := make(chan struct{})
	done := make(chan error, 1)
	bridge.harness = stubResumeHarness(func(ctx context.Context, _ string) (json.RawMessage, error) {
		close(started)
		<-ctx.Done()
		close(stopped)

		return nil, ctx.Err()
	})

	go func() { done <- bridge.Serve(io.Discard) }()
	page.MustWait(`() => !!window.r1resumeAgent`)
	page.MustEval(`() => document.getElementById('resume-builder-import-next').click()`)
	<-started
	cancel()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("caller cancellation left the agent running")
	}

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("caller cancellation left serving running")
	}

	if !page.MustEval(`() => !!window.r1resumeAgent && window.uiPending && window.toasts.length === 0`).Bool() {
		t.Fatal("serving must leave browser cleanup and pending rejection to Close")
	}

	bridge.Close()

	if !page.MustEval(`() => !window.r1resumeAgent && !window.uiPending && window.toasts[0]?.description.includes('disconnected')`).Bool() {
		t.Fatal("disconnect must reject pending requests and remove the public bridge")
	}
}

func TestExtractionDuplicateCallsReusePendingPromise(t *testing.T) {
	page, bridge := lifecyclePage(t)
	cancel := cancelExtractions(t, bridge)
	done := make(chan error, 1)
	release := make(chan struct{})
	var calls atomic.Int32
	bridge.harness = stubResumeHarness(func(_ context.Context, text string) (json.RawMessage, error) {
		calls.Add(1)
		<-release

		return json.RawMessage(strings.Replace(validResume, "Applicant", text, 1)), nil
	})

	go func() { done <- bridge.Serve(io.Discard) }()
	page.MustWait(`() => !!window.r1resumeAgent`)
	same := page.MustEval(`() => {
		window.first = window.r1resumeAgent.extractResume('First');
		window.second = window.r1resumeAgent.extractResume('First');
		return window.first === window.second;
	}`).Bool()
	close(release)
	if !same {
		t.Fatal("duplicate calls must reuse the pending promise")
	}
	if !page.MustEval(`async () => {
		const resumes = await Promise.all([window.first, window.second]);
		return resumes.map(resume => resume.name).join(',') === 'First,First' && window.writes.length === 0;
	}`).Bool() {
		t.Fatal("duplicate calls must return the first resume without applying it")
	}
	if calls.Load() != 1 {
		t.Fatal("duplicate call invoked agent again")
	}

	cancel()
	<-done
}

func TestExtractionBrowserClosureCancelsExtraction(t *testing.T) {
	page, bridge := lifecyclePage(t)
	started := make(chan struct{})
	stopped := make(chan struct{})
	done := make(chan error, 1)
	harness := stubResumeHarness(func(ctx context.Context, _ string) (json.RawMessage, error) {
		close(started)
		<-ctx.Done()
		close(stopped)

		return nil, ctx.Err()
	})
	bridge.harness = harness
	go func() { done <- bridge.Serve(io.Discard) }()
	page.MustWait(`() => !!window.r1resumeAgent`)
	page.MustEval(`() => document.getElementById('resume-builder-import-next').click()`)
	<-started
	page.Browser().MustClose()

	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("browser disconnection left extraction running")
	}

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("browser disconnection did not terminate extractions")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("browser disconnection left extraction loop running")
	}
}

func (failedExtractionWriter) Write([]byte) (int, error) {
	return 0, errors.New("terminal disconnected")
}

func TestExtractionLoggingFailureStillCleansUp(t *testing.T) {
	page, bridge := lifecyclePage(t)
	done := make(chan error, 1)
	bridge.harness = stubResumeHarness(func(context.Context, string) (json.RawMessage, error) {
		return nil, errors.New("Docker Agent failed")
	})
	go func() { done <- bridge.Serve(failedExtractionWriter{}) }()
	page.MustWait(`() => !!window.r1resumeAgent`)
	page.MustEval(`() => document.getElementById('resume-builder-import-next').click()`)
	if err := <-done; err == nil || !strings.Contains(err.Error(), "terminal disconnected") || !strings.Contains(err.Error(), "Docker Agent failed") {
		t.Fatalf("original extraction/logging failure lost: %v", err)
	}
	bridge.Close()

	if !page.MustEval(`() => !window.r1resumeAgent && !window.uiPending && window.toasts[0]?.title === 'Resume extraction failed'`).Bool() {
		t.Fatal("logging failure prevented cleanup/toast")
	}
}
