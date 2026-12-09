package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/r1resume/r1resume-cli/internal/apply"
	"github.com/spf13/cobra"
)

type testApplyRunner struct {
	initial     apply.Result
	answers     []string
	submissions int
}

func (r *testApplyRunner) Fill(context.Context) (*apply.Result, error) {
	return &r.initial, nil
}

func (r *testApplyRunner) Respond(_ context.Context, answer string) (*apply.Result, error) {
	r.answers = append(r.answers, answer)
	path := "initial.png"
	if len(r.answers) > 1 {
		path = "revised.png"
	}
	return &apply.Result{Screenshots: []string{path}}, nil
}

func (r *testApplyRunner) Submit(context.Context) error {
	r.submissions++
	return nil
}

func TestApplyReviewFromPipe(t *testing.T) {
	question := "Can you **relocate**?"
	runner := &testApplyRunner{initial: apply.Result{Questions: &question}}
	var output strings.Builder
	cmd := &cobra.Command{}
	cmd.Flags().String("id", "job-123", "Job listing ID")
	cmd.SetContext(context.Background())
	cmd.SetIn(strings.NewReader("yes\n change city \nY\n"))
	cmd.SetOut(&output)

	err := runApplication(cmd, runner)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(runner.answers, []string{"yes", "change city"}) || runner.submissions != 1 {
		t.Fatalf("answers = %q, submissions = %d", runner.answers, runner.submissions)
	}
	transcript := output.String()
	for _, status := range []string{"Filling application...", "Updating application...", "Submitting application..."} {
		if !slices.Contains(strings.Split(transcript, "\n"), status) {
			t.Fatalf("missing progress line %q in output %q", status, transcript)
		}
	}
	if strings.Contains(transcript, "\x1b") {
		t.Fatalf("escape sequence in redirected output %q", transcript)
	}
	for _, part := range []string{"Filling application", question, "Updating application", "initial.png", "Submit application?", "Updating application", "revised.png", "Submit application?", "Submitting application"} {
		_, after, ok := strings.Cut(transcript, part)
		if !ok {
			t.Fatalf("missing %q in remaining output %q", part, transcript)
		}
		transcript = after
	}
	if transcript != "...\nApplication submitted successfully for job job-123.\n" {
		t.Fatalf("unexpected submission output %q", transcript)
	}
}

func TestApplyQuestionPreview(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	got := renderQuestion("Can you **relocate**? Please share your availability.", 30)
	if strings.ContainsAny(got, "*\x1b") || !strings.Contains(got, "relocate?") {
		t.Fatalf("unexpected monochrome preview %q", got)
	}
	for _, line := range strings.Split(got, "\n") {
		if len(line) > 30 {
			t.Fatalf("line exceeds terminal width: %q", line)
		}
	}
}

func TestApplyReviewStopsWithoutSubmitting(t *testing.T) {
	for _, input := range []string{"", "\n", "n\n", "NO\n", "yes"} {
		t.Run(fmt.Sprintf("%q", input), func(t *testing.T) {
			runner := &testApplyRunner{initial: apply.Result{Screenshots: []string{"review.png"}}}
			cmd := &cobra.Command{}
			cmd.SetContext(context.Background())
			cmd.SetIn(strings.NewReader(input))
			cmd.SetOut(io.Discard)
			err := runApplication(cmd, runner)
			if err != nil || runner.submissions != 0 || len(runner.answers) != 0 {
				t.Fatalf("answers = %q, submissions = %d, err = %v", runner.answers, runner.submissions, err)
			}
		})
	}
}

func TestReviewCancellationWhileWaitingForInput(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	input, inputWriter := io.Pipe()
	defer func() { _ = input.Close() }()
	defer func() { _ = inputWriter.Close() }()
	output, outputWriter := io.Pipe()
	defer func() { _ = output.Close() }()
	defer func() { _ = outputWriter.Close() }()
	cmd := &cobra.Command{}
	cmd.SetContext(ctx)
	cmd.SetIn(input)
	cmd.SetOut(outputWriter)
	done := make(chan error, 1)
	go func() {
		done <- runApplication(cmd, &testApplyRunner{})
	}()

	_, err := bufio.NewReader(output).ReadString('>')
	if err != nil {
		t.Fatal(err)
	}
	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancellation, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("application review kept waiting for input after cancellation")
	}
}
