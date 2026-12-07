package apply

import (
	"context"
	"errors"
	"strings"
)

func (r *Runner) Respond(ctx context.Context, input string) (result *Result, err error) {
	if r.lastResult == nil || (r.lastResult.Questions == nil && r.lastResult.Screenshots == nil) {
		return nil, errors.New("no application is awaiting an answer or review")
	}

	if strings.TrimSpace(input) == "" {
		return nil, errors.New("application cancelled: no answer provided")
	}
	prompt := "Continue filling or revising the existing application using this user-provided answer or requested changes. Use explicit user answers as factual input. Update the actual form and verify the values. Do not submit. Ask questions if clarification is needed; otherwise refresh screenshots of changed pages and return the complete ordered screenshot list, leaving the application at the final submission boundary. Return the same schema-defined result.\n\n" + input

	r.lastResult = nil
	output, err := r.execHarness(ctx, workspaceDir(r.jobID), prompt)
	if err != nil {
		return nil, err
	}

	return r.result(ctx, output)
}
