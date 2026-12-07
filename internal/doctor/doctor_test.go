package doctor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T) *service {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("DOCKER_AGENT_DEFAULT_MODEL", "")
	return &service{chrome: func() (string, bool) { return "chrome", true }, lookup: func(name string) (string, error) { return name, nil }, run: func(_ context.Context, args []string) ([]byte, error) {
		switch strings.Join(args, " ") {
		case "docker-agent doctor --json":
			return []byte(`{"auto_model":{"usable":true}}`), nil
		case "sbx diagnose --json":
			return []byte(`{"checks":[]}`), nil
		case "sbx policy ls --json":
			return nil, errors.New("daemon unavailable")
		default:
			t.Fatalf("unexpected command: %v", args)
			return nil, nil
		}
	}}
}

func check(t *testing.T, r Report, id string) Check {
	t.Helper()
	for _, c := range r.Checks {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("missing %s", id)
	return Check{}
}

func TestDiagnosticOnlyAndMissingState(t *testing.T) {
	s := fixture(t)
	t.Setenv("DOCKER_AGENT_DEFAULT_MODEL", "chosen/model")
	r := s.check(context.Background())
	for id, status := range map[string]string{"config": "verified", "chrome": "installed", "agent": "verified", "sandbox": "installed", "policy": "not_verified", "model": "failed"} {
		if c := check(t, r, id); c.Status != status {
			t.Fatalf("%s: %+v", id, c)
		}
	}
	entries, err := os.ReadDir(os.Getenv("HOME"))
	if err != nil || len(entries) != 0 {
		t.Fatalf("doctor created state: %v, %v", entries, err)
	}
	for guidance, id := range map[string]string{"docker-agent setup": "model", "default_model: provider/model": "model", "sbx login": "sandbox_auth", "sbx policy ls": "policy"} {
		if !strings.Contains(check(t, r, id).Message, guidance) {
			t.Fatalf("missing guidance: %s", guidance)
		}
	}
}

func TestFailuresAreSanitized(t *testing.T) {
	s := fixture(t)
	s.chrome = func() (string, bool) { return "", false }
	s.lookup = func(string) (string, error) { return "", errors.New("secret") }
	r := s.check(context.Background())
	if !r.Failed() || check(t, r, "chrome").Status != "failed" || check(t, r, "agent").Status != "failed" {
		t.Fatal(r)
	}
	for _, c := range r.Checks {
		if strings.Contains(c.Message, "secret") {
			t.Fatal("leaked error")
		}
	}
}

func TestMalformedConfigAndValidation(t *testing.T) {
	s := fixture(t)
	dir := filepath.Join(os.Getenv("HOME"), ".r1r")
	err := os.MkdirAll(dir, 0700)
	if err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{"scrape: [secret", "scrape:\n  limit: -1\n", "scrape:\n  headed: invalid\n"} {
		err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(data), 0600)
		if err != nil {
			t.Fatal(err)
		}
		r := s.check(context.Background())
		if c := check(t, r, "config"); c.Status != "failed" || strings.Contains(c.Message, "secret") {
			t.Fatal(r)
		}
	}
}

func TestModelConfigurationIsReadOnly(t *testing.T) {
	for _, tc := range []struct{ data, status string }{
		{"default_model: chosen/model\n", "verified"},
		{"default_model: &selected ''\nother_setting: *selected\n", "failed"},
		{"default_model: [existing-choice]\n", "failed"},
		{"default_model: {choice: existing}\n", "failed"},
		{"default_model: ''\ndefault_model: chosen/model\n", "failed"},
		{"other: value\n---\ndefault_model: chosen/model\n", "failed"},
		{"<<: {default_model: chosen/model}\n", "verified"},
		{"default_model: [secret", "failed"},
	} {
		t.Run(tc.data, func(t *testing.T) {
			s := fixture(t)
			t.Setenv("DOCKER_AGENT_DEFAULT_MODEL", "other/model")
			path := filepath.Join(os.Getenv("HOME"), ".config/cagent/config.yaml")
			err := os.MkdirAll(filepath.Dir(path), 0700)
			if err != nil {
				t.Fatal(err)
			}
			err = os.WriteFile(path, []byte(tc.data), 0600)
			if err != nil {
				t.Fatal(err)
			}
			r := s.check(context.Background())
			got, err := os.ReadFile(path)
			if err != nil || string(got) != tc.data {
				t.Fatalf("configuration changed: %s, %v", got, err)
			}
			if c := check(t, r, "model"); c.Status != tc.status || strings.Contains(c.Message, "secret") {
				t.Fatal(c)
			}
		})
	}
}

func TestAgentDiagnosticFailures(t *testing.T) {
	for _, data := range []string{`{"auto_model":{"usable":false}}`, `secret`, `{}`} {
		t.Run(data, func(t *testing.T) {
			s := fixture(t)
			s.run = func(context.Context, []string) ([]byte, error) { return []byte(data), nil }
			c := check(t, s.check(context.Background()), "agent")
			if c.Status == "verified" || strings.Contains(c.Message, "secret") {
				t.Fatal(c)
			}
		})
	}
}

func TestCommandCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := runCommand(ctx, []string{"sh", "-c", "sleep 60"})
	if err == nil {
		t.Fatal("ignored cancellation")
	}
}

func TestSandboxAuthentication(t *testing.T) {
	for _, tc := range []struct {
		name, data, status string
		err                error
	}{
		{"signed in", `{"checks":[{"name":"Authentication","status":"pass"}]}`, "verified", nil},
		{"unrelated diagnostic failure", `{"checks":[{"name":"Authentication","status":"pass"}]}`, "verified", errors.New("secret")},
		{"auth failure", `{"checks":[{"name":"Authentication","status":"fail"}]}`, "failed", errors.New("secret")},
		{"warning", `{"checks":[{"name":"Authentication","status":"warn"}]}`, "not_verified", nil},
		{"missing check", `{"checks":[]}`, "not_verified", nil},
		{"unsupported output", `secret`, "not_verified", nil},
		{"timeout", ``, "not_verified", context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := fixture(t)
			s.run = func(_ context.Context, args []string) ([]byte, error) {
				switch strings.Join(args, " ") {
				case "sbx diagnose --json":
					return []byte(tc.data), tc.err
				case "sbx policy ls --json":
					return []byte(`{"rules":[]}`), nil
				case "docker-agent doctor --json":
					return []byte(`{"auto_model":{"usable":true}}`), nil
				default:
					t.Fatalf("unexpected command: %v", args)
					return nil, nil
				}
			}

			c := check(t, s.check(context.Background()), "sandbox_auth")
			if c.Status != tc.status || strings.Contains(c.Message, "secret") {
				t.Fatal(c)
			}
			if c.Status == "verified" && strings.Contains(c.Message, "sbx login") {
				t.Fatal("signed-in user was asked to log in again")
			}
		})
	}
}

func TestSandboxChecksWithStoppedDaemon(t *testing.T) {
	s := fixture(t)
	running := false
	s.run = func(_ context.Context, args []string) ([]byte, error) {
		switch strings.Join(args, " ") {
		case "docker-agent doctor --json":
			return []byte(`{"auto_model":{"usable":true}}`), nil
		case "sbx policy ls --json":
			running = true
			return []byte(`{"rules":[{"scope":"global","resource_type":"network","status":"active"}]}`), nil
		case "sbx diagnose --json":
			if running {
				return []byte(`{"checks":[{"name":"Authentication","status":"pass"}]}`), nil
			}
			return []byte(`{"checks":[{"name":"Authentication","status":"skip"}]}`), errors.New("daemon stopped")
		default:
			t.Fatalf("unexpected command: %v", args)
			return nil, nil
		}
	}

	r := s.check(context.Background())
	for _, id := range []string{"sandbox_auth", "policy"} {
		if c := check(t, r, id); c.Status != "verified" {
			t.Fatal(c)
		}
	}
}

func TestSandboxPolicy(t *testing.T) {
	for _, tc := range []struct {
		name, policy, status string
		err                  error
	}{
		{"configured", `{"rules":[{"scope":"global","resource_type":"network","status":"active"}]}`, "verified", nil},
		{"no rules", `{"rules":[]}`, "failed", nil},
		{"inactive", `{"rules":[{"scope":"global","resource_type":"network","status":"inactive"}]}`, "failed", nil},
		{"sandbox scoped", `{"rules":[{"scope":"sandbox","resource_type":"network","status":"active"}]}`, "failed", nil},
		{"filesystem only", `{"rules":[{"scope":"global","resource_type":"filesystem","status":"active"}]}`, "failed", nil},
		{"unknown schema", `{}`, "not_verified", nil},
		{"invalid output", `secret`, "not_verified", nil},
		{"query failed", `secret`, "not_verified", errors.New("secret")},
		{"startup timeout", ``, "not_verified", context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := fixture(t)
			s.run = func(_ context.Context, args []string) ([]byte, error) {
				switch strings.Join(args, " ") {
				case "sbx diagnose --json":
					return []byte(`{"checks":[]}`), nil
				case "sbx policy ls --json":
					return []byte(tc.policy), tc.err
				case "docker-agent doctor --json":
					return []byte(`{"auto_model":{"usable":true}}`), nil
				default:
					t.Fatalf("unexpected command: %v", args)
					return nil, nil
				}
			}

			c := check(t, s.check(context.Background()), "policy")
			if c.Status != tc.status || strings.Contains(c.Message, "secret") {
				t.Fatal(c)
			}
			if c.Status == "verified" && strings.Contains(c.Message, "sbx policy init") {
				t.Fatal("configured user was asked to initialize policy again")
			}
		})
	}
}
