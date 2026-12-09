package apply

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	defaultAgentTemplate = "docker/docker-agent-sbx-templates:1.150.0"
	defaultAgentModel    = "auto"
)

func workspaceDir(jobID string) string {
	return filepath.Join(os.TempDir(), "r1r", "workspace", jobID)
}

func openApplyLog(jobID string) (*os.File, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}

	dir := filepath.Join(home, ".r1r", "logs")
	err = os.MkdirAll(dir, 0o700)
	if err != nil {
		return nil, err
	}

	return os.OpenFile(filepath.Join(dir, "apply-"+jobID+".log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
}

func prepareWorkspace(dir, resumeDir string) error {
	resume, err := os.ReadFile(filepath.Join(resumeDir, "resume.json"))
	if err != nil {
		return fmt.Errorf("failed to read resume.json: %w", err)
	}

	var object map[string]json.RawMessage
	err = json.Unmarshal(resume, &object)
	if err != nil || object == nil {
		return errors.New("resume.json must contain a JSON object")
	}

	err = os.Mkdir(filepath.Join(dir, "output"), 0o700)
	if err != nil {
		return err
	}
	files := map[string][]byte{"resume.json": resume}
	pdf, err := os.ReadFile(filepath.Join(resumeDir, "resume.pdf"))
	if err == nil {
		files["resume.pdf"] = pdf
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to read resume.pdf: %w", err)
	}
	for name, data := range files {
		err = os.WriteFile(filepath.Join(dir, name), data, 0o600)
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *Runner) execHarness(ctx context.Context, dir, prompt string) (*applicationResult, error) {
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve Docker Agent workspace: %w", err)
	}

	browserEndpoint, err := sandboxBrowserEndpoint(r.Browser.Endpoint)
	if err != nil {
		return nil, err
	}

	_, err = exec.LookPath("sbx")
	if err != nil {
		return nil, fmt.Errorf("docker Agent sandbox mode requires the sbx CLI: %w", err)
	}

	config := agentConfig(browserEndpoint, dir)

	configPath := filepath.Join(dir, "docker-agent.yaml")

	err = os.WriteFile(configPath, config, 0o600)
	if err != nil {
		return nil, fmt.Errorf("write Docker Agent config: %w", err)
	}

	configPath, err = filepath.Abs(configPath)
	if err != nil {
		return nil, err
	}

	args := []string{
		"run", "--sandbox", "--exec", "--last", "--json", "--no-kit",
		"--working-dir", dir,
		"--session", "r1r-" + r.jobID,
		"--template", defaultAgentTemplate,
		"--safety", "autonomous",
		configPath, "-",
	}

	cmd := exec.CommandContext(ctx, "docker-agent", args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(prompt)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	logFile, err := openApplyLog(r.jobID)
	if err != nil {
		return nil, fmt.Errorf("open Docker Agent log: %w", err)
	}
	cmd.Stderr = logFile
	r.lastResult = nil

	err = errors.Join(cmd.Run(), logFile.Close())
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		return nil, fmt.Errorf("error running Docker Agent (see %s): %w", logFile.Name(), err)
	}

	result, err := decodeResult(stdout.Bytes())
	if err != nil {
		return nil, fmt.Errorf("%w (see %s)", err, logFile.Name())
	}

	return result, nil
}

func agentConfig(endpoint browserEndpoint, dir string) []byte {
	wsHeaders := fmt.Sprintf(`{"Host":"localhost:%s"}`, endpoint.port)

	config := fmt.Sprintf(`version: 15
runtime:
  sandbox: true
  safety: autonomous
  network_allowlist:
    - localhost:%s
    - registry.npmjs.org
agents:
  root:
    model: %q
    redact_secrets: false
    description: Complete and review a job application using the provided resume.
    instruction: |
      Follow the application workflow in each user message. Use only explicit user answers and resume facts.
      Never submit until the user has reviewed and approved the completed application.
      Call __structured_output__ alone as the only tool call in your final response, with arguments matching its schema.
      Use this tool for every outcome, including questions and blockers. Do not return the final result as text or a JSON code block.
    toolsets:
      - type: filesystem
        allow_list: ["."]
      - type: mcp
        command: npx
        env:
          TMPDIR: %q
        args: ["-y", "--prefix=/usr/local", "chrome-devtools-mcp@1.10.1", "--wsEndpoint", %q, "--wsHeaders", %q, "--no-usage-statistics"]
    structured_output:
      mode: tool
      name: application_result
      description: Application progress, questions, or blockers.
      schema: %s
`, endpoint.port, defaultAgentModel, dir, endpoint.endpoint, wsHeaders, compactJSON(screenshotSchema))

	return []byte(config)
}

func compactJSON(data string) string {
	var compact bytes.Buffer
	err := json.Compact(&compact, []byte(data))
	if err != nil {
		return data
	}
	return compact.String()
}

type browserEndpoint struct {
	endpoint string
	port     string
}

func sandboxBrowserEndpoint(endpoint string) (browserEndpoint, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "ws" && parsed.Scheme != "wss") {
		return browserEndpoint{}, fmt.Errorf("invalid Chrome DevTools WebSocket endpoint: %q", endpoint)
	}

	if parsed.Hostname() != "127.0.0.1" && parsed.Hostname() != "localhost" && parsed.Hostname() != "::1" {
		return browserEndpoint{}, fmt.Errorf("chrome DevTools endpoint must use host loopback: %q", endpoint)
	}

	port := parsed.Port()
	if port == "" {
		return browserEndpoint{}, fmt.Errorf("chrome DevTools endpoint has no port: %q", endpoint)
	}

	parsed.Host = "host.docker.internal:" + port

	return browserEndpoint{endpoint: parsed.String(), port: port}, nil
}

func (r *Runner) result(ctx context.Context, output *applicationResult) (*Result, error) {
	r.lastResult = nil
	if output.Questions != nil {
		r.lastResult = output
		return &Result{Questions: output.Questions}, nil
	}
	if output.Error != nil {
		return nil, errors.New(*output.Error)
	}
	screenshots, err := r.storeScreenshots(ctx, workspaceDir(r.jobID), *output.Screenshots)
	if err != nil {
		return nil, err
	}
	result := &Result{}
	for _, screenshot := range screenshots {
		filename, err := screenshot.ToTempDirFile()
		if err != nil {
			return nil, err
		}
		result.Screenshots = append(result.Screenshots, filename)
	}
	r.lastResult = output
	return result, nil
}

type applicationResult struct {
	Screenshots *[]string `json:"screenshots,omitempty"`
	Questions   *string   `json:"questions,omitempty"`
	Error       *string   `json:"error,omitempty"`
}

func decodeResult(data []byte) (*applicationResult, error) {
	var envelope struct {
		Result map[string]json.RawMessage `json:"result"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&envelope)
	if err != nil {
		return nil, fmt.Errorf("decode Docker Agent result: %w", err)
	}
	err = decoder.Decode(new(any))
	if err != io.EOF {
		return nil, errors.New("unexpected trailing Docker Agent output")
	}
	if len(envelope.Result) != 1 {
		return nil, errors.New("docker Agent result must contain exactly one of screenshots, questions, or error")
	}
	var result applicationResult
	for key, value := range envelope.Result {
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return nil, errors.New("docker Agent result must not be null")
		}
		var err error
		switch key {
		case "screenshots":
			err = json.Unmarshal(value, &result.Screenshots)
		case "questions":
			err = json.Unmarshal(value, &result.Questions)
		case "error":
			err = json.Unmarshal(value, &result.Error)
		default:
			return nil, fmt.Errorf("unknown Docker Agent result variant: %s", key)
		}
		if err != nil {
			return nil, fmt.Errorf("decode Docker Agent result: %w", err)
		}
	}
	if result.Screenshots != nil && len(*result.Screenshots) == 0 {
		return nil, errors.New("docker Agent returned no screenshots")
	}
	for _, text := range []*string{result.Questions, result.Error} {
		if text != nil && strings.TrimSpace(*text) == "" {
			return nil, errors.New("docker Agent returned empty questions or error")
		}
	}
	return &result, nil
}

func removeWorkspaceSandbox(ctx context.Context, workspace string) error {
	_, err := os.Stat(filepath.Join(workspace, "docker-agent.yaml"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil {
		return err
	}

	workspace, err = filepath.EvalSymlinks(workspace)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}

		return err
	}

	_, err = exec.LookPath("sbx")
	if err != nil {
		return fmt.Errorf("find sbx CLI for Docker sandbox cleanup: %w", err)
	}

	args := []string{"ls", "--json"}

	cmd := exec.CommandContext(ctx, "sbx", args...)

	output, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("list Docker sandboxes: %w", err)
	}

	var listing struct {
		Sandboxes []struct {
			Name       string   `json:"name"`
			Workspaces []string `json:"workspaces"`
		} `json:"sandboxes"`
	}

	err = json.Unmarshal(output, &listing)
	if err != nil {
		return fmt.Errorf("decode Docker sandbox list: %w", err)
	}

	for _, sandbox := range listing.Sandboxes {
		if len(sandbox.Workspaces) == 0 || sandbox.Name == "" {
			continue
		}

		primary, err := filepath.EvalSymlinks(strings.TrimSuffix(sandbox.Workspaces[0], ":ro"))
		if err != nil || primary != workspace || !strings.HasPrefix(sandbox.Name, "docker-agent-") {
			continue
		}

		args = []string{"rm", "--force", sandbox.Name}
		cmd = exec.CommandContext(ctx, "sbx", args...)

		output, err = cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("remove Docker sandbox %q: %w: %s", sandbox.Name, err, strings.TrimSpace(string(output)))
		}
	}

	return nil
}
