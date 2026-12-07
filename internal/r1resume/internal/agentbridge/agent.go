package agentbridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/r1resume/r1resume-cli/internal/r1resume/internal/resumeschema"
)

type dockerAgent struct{}

func (dockerAgent) extractResume(ctx context.Context, text string) (json.RawMessage, error) {
	config, err := resumeConfig(extractInstruction)
	if err != nil {
		return nil, err
	}

	data, err := runAgent(ctx, agentTask{config: config, input: map[string]string{"resume_text": text}})
	if err != nil {
		return nil, err
	}

	return decodeResume(data)
}

type agentTask struct {
	config []byte
	input  any
}

func runAgent(ctx context.Context, task agentTask) ([]byte, error) {
	err := ctx.Err()
	if err != nil {
		return nil, err
	}

	dir, err := os.MkdirTemp("", "r1r-ai-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()

	configPath := filepath.Join(dir, "docker-agent.yaml")
	err = os.WriteFile(configPath, task.config, 0o600)
	if err != nil {
		return nil, err
	}

	data, err := json.Marshal(task.input)
	if err != nil {
		return nil, err
	}

	cmd := exec.CommandContext(ctx, "docker-agent", "run", "--exec", "--last", "--json", "--no-kit", "--working-dir", dir, configPath, "-")
	cmd.Dir = dir
	cmd.Stdin = bytes.NewReader(data)

	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = os.Stderr

	err = cmd.Run()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		return nil, fmt.Errorf("run Docker Agent: %w", err)
	}

	return stdout.Bytes(), nil
}

func decodeResume(data []byte) (json.RawMessage, error) {
	result, err := decodeResult(data)
	if err != nil {
		return nil, err
	}

	return resumeschema.ToCanonical(result)
}

func decodeResult(data []byte) (json.RawMessage, error) {
	var envelope map[string]json.RawMessage
	decoder := json.NewDecoder(bytes.NewReader(data))
	err := decoder.Decode(&envelope)
	if err != nil {
		return nil, fmt.Errorf("decode Docker Agent result: %w", err)
	}

	err = decoder.Decode(new(any))
	if err != io.EOF {
		return nil, errors.New("unexpected trailing Docker Agent output")
	}

	resume := json.RawMessage(bytes.TrimSpace(data))
	if result, ok := envelope["result"]; ok {
		if len(envelope) != 1 {
			return nil, errors.New("unexpected Docker Agent result envelope fields")
		}

		resume = result
	}

	return resume, nil
}

type tailoringInput struct {
	JobDescription string          `json:"jobDescription"`
	Resume         json.RawMessage `json:"resume"`
}

func (dockerAgent) matchResume(ctx context.Context, input tailoringInput) (json.RawMessage, error) {
	config, err := resumeConfig(matchInstruction)
	if err != nil {
		return nil, err
	}

	data, err := runAgent(ctx, agentTask{config: config, input: input})
	if err != nil {
		return nil, err
	}

	return decodeResume(data)
}

func (dockerAgent) generateCoverLetter(ctx context.Context, input tailoringInput) (json.RawMessage, error) {
	data, err := runAgent(ctx, agentTask{config: coverLetterConfig(), input: input})
	if err != nil {
		return nil, err
	}

	result, err := decodeResult(data)
	if err != nil {
		return nil, err
	}

	var output struct {
		CoverLetter string `json:"coverLetter"`
	}

	err = json.Unmarshal(result, &output)
	if err != nil {
		return nil, fmt.Errorf("decode cover letter: %w", err)
	}

	if strings.TrimSpace(output.CoverLetter) == "" {
		return nil, errors.New("agent returned an empty cover letter")
	}

	return json.Marshal(output.CoverLetter)
}
