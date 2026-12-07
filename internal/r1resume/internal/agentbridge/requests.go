package agentbridge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/go-rod/rod/lib/proto"
	"github.com/r1resume/r1resume-cli/internal/r1resume/internal/resumeschema"
)

func (b *Bridge) handleRequest(ctx context.Context, event *proto.RuntimeBindingCalled) (json.RawMessage, error) {
	var result json.RawMessage
	var err error

	if event.Name == "r1resumeExtractBinding" {
		if strings.TrimSpace(event.Payload) == "" {
			return nil, errors.New("resume text is empty; select a readable PDF or DOCX and retry")
		}

		result, err = b.harness.extractResume(ctx, event.Payload)
	} else {
		input, inputErr := parseTailoringInput(event)
		if inputErr != nil {
			return nil, inputErr
		}

		switch event.Name {
		case "r1resumeMatchBinding":
			result, err = b.harness.matchResume(ctx, input)
		case "r1resumeCoverLetterBinding":
			result, err = b.harness.generateCoverLetter(ctx, input)
		default:
			return nil, errors.New("unknown agent request")
		}
	}

	if err != nil {
		return nil, fmt.Errorf("agent request (check docker-agent doctor): %w", err)
	}

	if event.Name == "r1resumeCoverLetterBinding" {
		var text string
		err = json.Unmarshal(result, &text)
		if err != nil || strings.TrimSpace(text) == "" {
			return nil, errors.New("agent returned an invalid or empty cover letter")
		}
	} else {
		err = resumeschema.Validate(result)
		if err != nil {
			return nil, err
		}
	}

	return result, nil
}

func parseTailoringInput(event *proto.RuntimeBindingCalled) (tailoringInput, error) {
	var input struct {
		tailoringInput
		OriginalResume json.RawMessage `json:"originalResume"`
	}

	err := json.Unmarshal([]byte(event.Payload), &input)
	if err != nil {
		return tailoringInput{}, fmt.Errorf("invalid tailoring input: %w", err)
	}

	if strings.TrimSpace(input.JobDescription) == "" {
		return tailoringInput{}, errors.New("job description is empty")
	}

	if event.Name == "r1resumeMatchBinding" {
		input.Resume = input.OriginalResume
	}

	err = resumeschema.Validate(input.Resume)
	if err != nil {
		return tailoringInput{}, fmt.Errorf("invalid input resume: %w", err)
	}

	return input.tailoringInput, nil
}
