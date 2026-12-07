// Package agentbridge serves R1Resume AI requests using Docker Agent.
package agentbridge

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

//go:embed bridge.js
var bridgeScript string

type Bridge struct {
	page    *rod.Page
	harness resumeHarness
	script  proto.PageScriptIdentifier
}

type resumeHarness interface {
	extractResume(context.Context, string) (json.RawMessage, error)
	matchResume(context.Context, tailoringInput) (json.RawMessage, error)
	generateCoverLetter(context.Context, tailoringInput) (json.RawMessage, error)
}

var bindings = []string{"r1resumeExtractBinding", "r1resumeMatchBinding", "r1resumeCoverLetterBinding"}

func New(page *rod.Page) *Bridge {
	return &Bridge{page: page, harness: dockerAgent{}}
}

// Serve processes requests until interrupted. The caller must Close
// the bridge after serving stops to remove it and reject pending work.
func (b *Bridge) Serve(writer io.Writer) error {
	ctx, cancel := context.WithCancel(b.page.GetContext())
	defer cancel()

	page := b.page.Context(ctx)
	requests := make(chan *proto.RuntimeBindingCalled, 1)
	wait := page.EachEvent(func(event *proto.RuntimeBindingCalled) {
		if event.Name == bindings[0] || event.Name == bindings[1] || event.Name == bindings[2] {
			select {
			case requests <- event:
			case <-ctx.Done():
			}
		}
	})

	listenerDone := make(chan struct{})
	go func() { defer close(listenerDone); wait() }()
	defer func() { cancel(); <-listenerDone }()

	err := b.install(page)
	if err != nil {
		return err
	}

	waitClosed := page.Browser().Context(ctx).EachEvent(func(event *proto.TargetTargetDestroyed) bool {
		if event.TargetID != page.TargetID {
			return false
		}

		cancel()

		return true
	})
	go func() { waitClosed(); cancel() }()

	for {
		var event *proto.RuntimeBindingCalled
		select {
		case <-ctx.Done():
			return ctx.Err()
		case event = <-requests:
		}

		window, err := (proto.RuntimeEvaluate{Expression: "window", ContextID: event.ExecutionContextID}).Call(page)
		if err != nil {
			continue
		}

		attempt := requestAttempt{page: page, window: window.Result}
		resume, extractionErr := attempt.run(func(ctx context.Context) (json.RawMessage, error) {
			return b.handleRequest(ctx, event)
		})
		if ctx.Err() != nil {
			return ctx.Err()
		}

		description := ""
		var logErr error
		if extractionErr != nil {
			description = fmt.Sprintf("%v\nCheck the input or Docker Agent setup, then retry.", extractionErr)
			_, logErr = fmt.Fprintln(writer, "Agent request failed:", description)
		}

		cleanup := page.Context(context.WithoutCancel(ctx)).Timeout(time.Second)
		attempt.page = cleanup
		_, _ = attempt.eval(`(resume, message) => window.r1resumeAgent?.finish(resume, message)`, resume, description)
		_ = cleanup.Release(window.Result)
		cleanup.CancelTimeout()

		if logErr != nil {
			return errors.Join(extractionErr, logErr)
		}
	}
}

func (b *Bridge) install(page *rod.Page) error {
	for _, name := range bindings {
		err := (proto.RuntimeAddBinding{Name: name}).Call(page)
		if err != nil {
			return err
		}
	}

	source := "(" + bridgeScript + ")()"
	installed, err := (proto.PageAddScriptToEvaluateOnNewDocument{Source: source}).Call(page)
	if err != nil {
		return err
	}

	b.script = installed.Identifier

	_, err = page.Eval(bridgeScript)

	return err
}

func (b *Bridge) Close() {
	cleanup := b.page.Context(context.WithoutCancel(b.page.GetContext())).Timeout(time.Second)
	defer cleanup.CancelTimeout()

	if b.script != "" {
		_ = (proto.PageRemoveScriptToEvaluateOnNewDocument{Identifier: b.script}).Call(cleanup)
		b.script = ""
	}

	_, _ = cleanup.Eval(`() => window.r1resumeAgent?.close()`)

	for _, name := range bindings {
		_ = (proto.RuntimeRemoveBinding{Name: name}).Call(cleanup)
	}
}

type requestAttempt struct {
	page   *rod.Page
	window *proto.RuntimeRemoteObject
}

func (a requestAttempt) eval(js string, args ...any) (*proto.RuntimeRemoteObject, error) {
	return a.page.Evaluate(rod.Eval(js, args...).This(a.window).ByPromise())
}

func (a requestAttempt) run(handle func(context.Context) (json.RawMessage, error)) (json.RawMessage, error) {
	ctx, cancel := context.WithCancel(a.page.GetContext())
	defer cancel()

	a.page = a.page.Context(ctx)
	wait := a.page.EachEvent(func(event *proto.PageFrameNavigated) {
		if event.Frame.ParentID == "" {
			cancel()
		}
	})
	go wait()

	type result struct {
		resume json.RawMessage
		err    error
	}

	done := make(chan result, 1)
	go func() {
		resume, err := handle(ctx)
		done <- result{resume, err}
	}()

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case result := <-done:
		return result.resume, result.err
	}
}
