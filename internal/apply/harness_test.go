package apply

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/r1resume/r1resume-cli/internal/browser"
)

func TestPrepareWorkspace(t *testing.T) {
	for _, tc := range []struct {
		name, resume   string
		pdf, wantError bool
	}{
		{"missing", "", false, true},
		{"invalid", "{", false, true},
		{"null", "null", false, true},
		{"array", "[]", false, true},
		{"without PDF", `{"name":"Applicant"}`, false, false},
		{"with PDF", `{"name":"Applicant"}`, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source, dir := t.TempDir(), t.TempDir()
			if tc.resume != "" {
				writeFile(t, filepath.Join(source, "resume.json"), []byte(tc.resume))
			}
			if tc.pdf {
				writeFile(t, filepath.Join(source, "resume.pdf"), []byte("PDF contents"))
			}

			err := prepareWorkspace(dir, source)
			if (err != nil) != tc.wantError {
				t.Fatalf("prepareWorkspace error = %v", err)
			}
			if tc.wantError {
				return
			}

			resume, err := os.ReadFile(filepath.Join(dir, "resume.json"))
			if err != nil || string(resume) != tc.resume {
				t.Fatalf("resume copy = %q, error = %v", resume, err)
			}
			_, err = os.Stat(filepath.Join(dir, "output"))
			if err != nil {
				t.Fatalf("output directory missing: %v", err)
			}
			_, err = os.Stat(filepath.Join(dir, ".agent-state"))
			if !os.IsNotExist(err) {
				t.Fatalf("unexpected host-side agent state directory: %v", err)
			}
			_, err = os.Stat(filepath.Join(dir, "screenshots-schema.json"))
			if !os.IsNotExist(err) {
				t.Fatalf("unexpected schema file: %v", err)
			}

			pdf, err := os.ReadFile(filepath.Join(dir, "resume.pdf"))
			if tc.pdf {
				if err != nil || string(pdf) != "PDF contents" {
					t.Fatalf("PDF copy = %q, error = %v", pdf, err)
				}
			} else if !os.IsNotExist(err) {
				t.Fatalf("unexpected PDF: %v", err)
			}
		})
	}
}

func TestDecodeResult(t *testing.T) {
	for _, tc := range []struct {
		name      string
		response  string
		wantError bool
	}{
		{"screenshots", `{"result":{"screenshots":["output/page-001.png"]}}`, false},
		{"questions", `{"result":{"questions":"Nationality?"}}`, false},
		{"error", `{"result":{"error":"CAPTCHA required"}}`, false},
		{"malformed", `{`, true},
		{"unknown field", `{"result":{"questions":"?","extra":true}}`, true},
		{"trailing JSON", `{"result":{"questions":"?"}} {}`, true},
		{"empty screenshots", `{"result":{"screenshots":[]}}`, true},
		{"mixed variants", `{"result":{"questions":"?","error":"blocked"}}`, true},
		{"trailing text", `{"result":{"questions":"?"}} diagnostics`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodeResult([]byte(tc.response))
			if (err != nil) != tc.wantError {
				t.Fatalf("decodeResult error = %v", err)
			}
		})
	}
}

func TestAgentConfigDelegatesModelSelectionToDockerAgent(t *testing.T) {
	config := agentConfig(browserEndpoint{"ws://host.docker.internal:54321/devtools/browser/test", "54321"}, t.TempDir())
	if !strings.Contains(string(config), `model: "auto"`) {
		t.Fatalf("expected automatic model selection: %s", config)
	}
}

func TestApplicationInstructionsRequireStructuredOutputTool(t *testing.T) {
	config := agentConfig(browserEndpoint{"ws://host.docker.internal:54321/devtools/browser/test", "54321"}, t.TempDir())
	for _, tc := range []struct {
		name, instructions string
	}{
		{"agent", string(config)},
		{"fill", fillPrompt},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(tc.instructions, "Call __structured_output__ alone") {
				t.Fatalf("instructions must require the structured output tool: %s", tc.instructions)
			}
		})
	}
}

func TestAgentConfigUsesExistingSandboxNPMPrefix(t *testing.T) {
	config := agentConfig(browserEndpoint{"ws://host.docker.internal:54321/devtools/browser/test", "54321"}, t.TempDir())
	if !strings.Contains(string(config), `args: ["-y", "--prefix=/usr/local", "chrome-devtools-mcp@1.10.1"`) {
		t.Fatalf("MCP command must override the sandbox's inherited npm prefix: %s", config)
	}
}

func TestAgentConfigUsesLoopbackWebSocketHostHeader(t *testing.T) {
	config := agentConfig(browserEndpoint{"ws://host.docker.internal:54321/devtools/browser/test", "54321"}, t.TempDir())
	if !strings.Contains(string(config), `"--wsHeaders", "{\"Host\":\"localhost:54321\"}"`) {
		t.Fatalf("MCP connection must send a Host header accepted by Chrome: %s", config)
	}
}

func TestAgentConfigPreservesApplicationPersonalData(t *testing.T) {
	config := agentConfig(browserEndpoint{"ws://host.docker.internal:54321/devtools/browser/test", "54321"}, t.TempDir())
	if !strings.Contains(string(config), "    redact_secrets: false\n") {
		t.Fatalf("application agent must preserve resume details and user answers: %s", config)
	}
}

func TestExecHarness(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	logPath := filepath.Join(home, ".r1r", "logs", "apply-job.log")
	bin, dir := t.TempDir(), t.TempDir()
	canonicalDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	linkedDir := filepath.Join(t.TempDir(), "workspace")
	err = os.Symlink(dir, linkedDir)
	if err != nil {
		t.Fatal(err)
	}
	const endpoint = "ws://127.0.0.1:54321/devtools/browser/test-session"
	const response = `{"result":{"questions":"Nationality?"}}`

	script := `#!/bin/sh
set -eu
pwd > cwd.txt
cat > prompt.txt
printf '%s\n' "$@" > args.txt
echo "sandbox diagnostic" >&2
printf '%s' "$DOCKER_AGENT_TEST_RESULT"
exit "${DOCKER_AGENT_TEST_EXIT:-0}"
`
	err = os.WriteFile(filepath.Join(bin, "docker-agent"), []byte(script), 0o700)
	if err != nil {
		t.Fatal(err)
	}
	err = os.WriteFile(filepath.Join(bin, "sbx"), []byte("#!/bin/sh\nexit 0\n"), 0o700)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("DOCKER_AGENT_TEST_RESULT", response)
	t.Setenv("DOCKER_AGENT_TEST_EXIT", "0")

	terminal, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatal(err)
	}
	stderr := os.Stderr
	os.Stderr = terminal
	t.Cleanup(func() {
		os.Stderr = stderr
		err := terminal.Close()
		if err != nil {
			t.Error(err)
		}
	})

	runner := &Runner{Browser: &browser.Browser{Endpoint: endpoint}, jobID: "job"}
	result, err := runner.execHarness(context.Background(), linkedDir, "test prompt")
	if err != nil {
		t.Fatal(err)
	}
	if result.Questions == nil || *result.Questions != "Nationality?" {
		t.Fatalf("unexpected parsed result: %+v", result)
	}

	config, err := os.ReadFile(filepath.Join(dir, "docker-agent.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{"sandbox: true", `model: "auto"`, "type: filesystem", "allow_list:", "type: mcp", "chrome-devtools-mcp", "host.docker.internal:54321", "structured_output:", "mode: tool"} {
		if !strings.Contains(string(config), required) {
			t.Fatalf("generated config missing %q: %s", required, config)
		}
	}
	if strings.Contains(string(config), endpoint) {
		t.Fatal("generated config used host loopback endpoint")
	}
	if !strings.Contains(string(config), "        env:\n          TMPDIR: \""+canonicalDir+"\"\n") {
		t.Fatalf("MCP temporary root must be the canonical mounted workspace: %s", config)
	}
	if strings.Contains(string(config), "--allow-unrestricted-paths") {
		t.Fatal("MCP path validation must remain enabled")
	}

	args, err := os.ReadFile(filepath.Join(dir, "args.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{"--sandbox", "--exec", "--last", "--json", "--no-kit", "--session", "r1r-job", "--template", defaultAgentTemplate, "-"} {
		if !strings.Contains(string(args), required) {
			t.Fatalf("arguments missing %q: %s", required, args)
		}
	}
	if strings.Contains(string(args), "--session-db") {
		t.Fatalf("unexpected session database override: %s", args)
	}
	for _, required := range []string{
		"--working-dir\n" + canonicalDir + "\n",
		filepath.Join(canonicalDir, "docker-agent.yaml") + "\n",
	} {
		if !strings.Contains(string(args), required) {
			t.Fatalf("arguments missing expected path %q: %s", required, args)
		}
	}

	prompt, err := os.ReadFile(filepath.Join(dir, "prompt.txt"))
	if err != nil || string(prompt) != "test prompt" {
		t.Fatalf("prompt = %q, error = %v", prompt, err)
	}

	t.Setenv("DOCKER_AGENT_TEST_EXIT", "1")
	_, err = runner.execHarness(context.Background(), dir, "test prompt")
	if err == nil {
		t.Fatal("expected Docker Agent failure")
	}
	if !strings.Contains(err.Error(), logPath) {
		t.Fatalf("Docker Agent failure omitted diagnostic log: %v", err)
	}
	logData, err := os.ReadFile(logPath)
	if err != nil || string(logData) != "sandbox diagnostic\nsandbox diagnostic\n" {
		t.Fatalf("expected stderr from both commands in log, got %q, %v", logData, err)
	}
	info, err := terminal.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != 0 {
		t.Fatal("Docker Agent diagnostics leaked to terminal stderr")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = runner.execHarness(ctx, dir, "test prompt")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func TestHostEndpoint(t *testing.T) {
	for _, tc := range []struct {
		endpoint     string
		wantEndpoint string
		wantPort     string
	}{
		{"ws://127.0.0.1:1234/devtools/browser/id", "ws://host.docker.internal:1234/devtools/browser/id", "1234"},
		{"ws://localhost:1234/devtools/browser/id", "ws://host.docker.internal:1234/devtools/browser/id", "1234"},
	} {
		t.Run(tc.endpoint, func(t *testing.T) {
			got, err := sandboxBrowserEndpoint(tc.endpoint)
			if err != nil || got.endpoint != tc.wantEndpoint || got.port != tc.wantPort {
				t.Fatalf("sandboxBrowserEndpoint() = %+v, %v; want endpoint %q and port %q", got, err, tc.wantEndpoint, tc.wantPort)
			}
		})
	}
}

func TestRunnerCloseOnlyRemovesWorkspaceSandbox(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	bin, workspace, other := t.TempDir(), workspaceDir("job"), t.TempDir()
	err := os.MkdirAll(workspace, 0o700)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(workspace, "docker-agent.yaml"), []byte("agents: {}"))
	list, err := json.Marshal(map[string]any{"sandboxes": []any{
		map[string]any{"name": "docker-agent-owned", "workspaces": []string{workspace}},
		map[string]any{"name": "docker-agent-other", "workspaces": []string{other}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
set -eu
if [ "$1" = ls ]; then printf '%s' "$SBX_TEST_LIST"; exit 0; fi
if [ "$1" = rm ]; then
  if [ "$2" != --force ]; then echo 'stdin is not a terminal; use --force to skip confirmation' >&2; exit 1; fi
  printf '%s' "$3" >> "$SBX_TEST_REMOVED"
  exit 0
fi
exit 2
`
	err = os.WriteFile(filepath.Join(bin, "sbx"), []byte(script), 0o700)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("SBX_TEST_LIST", string(list))
	removed := filepath.Join(t.TempDir(), "removed.txt")
	t.Setenv("SBX_TEST_REMOVED", removed)

	runner := &Runner{jobID: "job"}
	err = runner.Close()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(removed)
	if err != nil || string(data) != "docker-agent-owned" {
		t.Fatalf("removed sandbox = %q, error = %v", data, err)
	}
	_, err = os.Stat(workspace)
	if !os.IsNotExist(err) {
		t.Fatalf("workspace retained after close: %v", err)
	}
}

func TestRunnerClosePreservesWorkspaceWhenSandboxCleanupFails(t *testing.T) {
	for _, tc := range []struct {
		name        string
		listing     string
		removeFails bool
		missingCLI  bool
	}{
		{name: "missing CLI", missingCLI: true},
		{name: "list failure", listing: `{"sandboxes":[]}`},
		{name: "invalid listing", listing: `{`},
		{name: "remove failure", listing: `{"sandboxes":[{"name":"docker-agent-job","workspaces":["WORKSPACE"]}]}`, removeFails: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TMPDIR", t.TempDir())
			bin := t.TempDir()
			t.Setenv("PATH", bin)
			workspace := workspaceDir("job")
			err := os.MkdirAll(workspace, 0o700)
			if err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(workspace, "docker-agent.yaml"), []byte("agents: {}"))

			if !tc.missingCLI {
				t.Setenv("SBX_TEST_LIST", strings.ReplaceAll(tc.listing, "WORKSPACE", workspace))
				script := `#!/bin/sh
set -eu
if [ "$1" = ls ]; then
  printf '%s' "$SBX_TEST_LIST"
  [ "${SBX_TEST_LS_EXIT:-0}" = 0 ] || exit "$SBX_TEST_LS_EXIT"
  exit 0
fi
if [ "$1" = rm ]; then [ "${SBX_TEST_REMOVE_FAIL:-0}" = 0 ] || exit 1; exit 0; fi
exit 2
`
				if tc.name == "list failure" {
					t.Setenv("SBX_TEST_LS_EXIT", "1")
				}
				if tc.removeFails {
					t.Setenv("SBX_TEST_REMOVE_FAIL", "1")
				}
				err = os.WriteFile(filepath.Join(bin, "sbx"), []byte(script), 0o700)
				if err != nil {
					t.Fatal(err)
				}
			}

			runner := &Runner{jobID: "job"}
			err = runner.Close()
			if err == nil {
				t.Fatal("expected sandbox cleanup error")
			}
			_, err = os.Stat(workspace)
			if err != nil {
				t.Fatalf("workspace removed after failed sandbox cleanup: %v", err)
			}
		})
	}
}

func TestRunnerCloseRemovesWorkspaceWithoutSandbox(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	workspace := workspaceDir("job")
	err := os.MkdirAll(workspace, 0o700)
	if err != nil {
		t.Fatal(err)
	}

	runner := &Runner{jobID: "job"}
	err = runner.Close()
	if err != nil {
		t.Fatal(err)
	}
	_, err = os.Stat(workspace)
	if !os.IsNotExist(err) {
		t.Fatalf("workspace retained after close: %v", err)
	}
}

func TestResultFailureDoesNotLeaveReviewReady(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	dir := workspaceDir("job")
	err := os.MkdirAll(filepath.Join(dir, "output"), 0o700)
	if err != nil {
		t.Fatal(err)
	}
	runner := &Runner{jobID: "job", lastResult: &applicationResult{Screenshots: stringSlicePointer([]string{"output/previous.png"})}}
	_, err = runner.result(context.Background(), &applicationResult{Screenshots: stringSlicePointer([]string{"output/missing.png"})})
	if err == nil {
		t.Fatal("accepted missing screenshot")
	}
	if runner.lastResult != nil {
		t.Fatalf("failed screenshot result retained review readiness: %+v", runner.lastResult)
	}
}

func stringPointer(value string) *string {
	return &value
}

func stringSlicePointer(value []string) *[]string {
	return &value
}
