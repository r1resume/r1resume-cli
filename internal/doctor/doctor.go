// Package doctor provides bounded, read-only dependency diagnostics.
package doctor

import (
	"context"
	"encoding/json"
	"os/exec"
	"time"

	"github.com/go-rod/rod/lib/launcher"
)

type Check struct {
	ID      string
	Status  string
	Message string
}

type Report struct {
	Checks    []Check
	Locations []string
}

func (r Report) Failed() bool {
	for _, c := range r.Checks {
		if c.Status == "failed" {
			return true
		}
	}

	return false
}

type service struct {
	chrome func() (string, bool)
	lookup func(string) (string, error)
	run    func(context.Context, []string) ([]byte, error)
}

func Run(ctx context.Context) Report {
	s := service{chrome: launcher.LookPath, lookup: exec.LookPath, run: runCommand}
	return s.check(ctx)
}

func (s *service) check(ctx context.Context) Report {
	r := configuration()

	c := Check{ID: "chrome", Status: "installed", Message: "Chrome/Chromium found using browser startup discovery. Used for scraping and browser workflows; launch and sign-in were not tested."}
	if _, ok := s.chrome(); !ok {
		c.Status = "failed"
		c.Message = "Install Google Chrome or Chromium for scraping and browser workflows: https://www.google.com/chrome/"
	}

	r.Checks = append(r.Checks, c)
	r.Checks = append(r.Checks, model())
	r.Checks = append(r.Checks, s.agent(ctx))
	r.Checks = append(r.Checks, s.sandbox(ctx)...)

	return r
}

func (s *service) agent(ctx context.Context) Check {
	c := Check{ID: "agent", Status: "failed", Message: "Install Docker Agent for resume extraction, matching, cover letters and applying: https://docs.docker.com/ai/docker-agent/"}
	_, err := s.lookup("docker-agent")
	if err != nil {
		return c
	}

	c.Message = "Docker Agent diagnostics failed or timed out. In a terminal, run docker-agent setup to choose/authenticate a model, then docker-agent doctor. Setup may offer model downloads; review its choices."
	data, err := s.run(ctx, []string{"docker-agent", "doctor", "--json"})
	if err != nil {
		return c
	}

	var result struct {
		AutoModel struct {
			Usable bool `json:"usable"`
		} `json:"auto_model"`
	}
	if json.Unmarshal(data, &result) != nil {
		c.Status = "not_verified"
		c.Message = "Installed Docker Agent did not return supported JSON diagnostics. Run docker-agent doctor in a terminal."
		return c
	}

	if result.AutoModel.Usable {
		c.Status = "verified"
		c.Message = "Docker Agent doctor reports a usable selected model and credential setup. No model request was sent; sandbox authentication is separate."
	}

	return c
}

func (s *service) sandbox(ctx context.Context) []Check {
	c := Check{ID: "sandbox", Status: "installed", Message: "Docker Sandboxes is installed. Required for applying only; sandbox creation and execution were not tested. Host npx is not required."}
	_, err := s.lookup("sbx")
	if err != nil {
		c.Status = "failed"
		c.Message = "Install Docker Sandboxes (sbx) to apply for jobs: https://docs.docker.com/ai/sandboxes/"
		return []Check{c}
	}

	// Policy inspection lets sbx start its daemon before authentication diagnostics.
	policy := s.sandboxPolicy(ctx)
	return []Check{c, s.sandboxAuth(ctx), policy}
}

func (s *service) sandboxAuth(ctx context.Context) Check {
	c := Check{ID: "sandbox_auth", Status: "not_verified", Message: "Authentication could not be confirmed by sbx diagnose. This does not mean you are signed out. Run sbx diagnose for details; use sbx login if authentication is needed."}
	// Diagnose can exit nonzero for unrelated checks while authentication passes.
	data, _ := s.run(ctx, []string{"sbx", "diagnose", "--json"})
	var result struct {
		Checks []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"checks"`
	}
	if json.Unmarshal(data, &result) != nil {
		return c
	}

	for _, check := range result.Checks {
		if check.Name != "Authentication" {
			continue
		}

		switch check.Status {
		case "pass":
			c.Status = "verified"
			c.Message = "sbx diagnose reports authentication configured. Sandbox creation and execution were not tested."
		case "fail":
			c.Status = "failed"
			c.Message = "sbx diagnose reports an authentication problem. Run sbx login in a terminal, then rerun doctor."
		}
		return c
	}

	return c
}

func (s *service) sandboxPolicy(ctx context.Context) Check {
	c := Check{ID: "policy", Status: "not_verified", Message: "Policy inspection failed, timed out, or returned unsupported output. Run sbx policy ls for details; existing policy may already be configured."}
	data, err := s.run(ctx, []string{"sbx", "policy", "ls", "--json"})
	var result struct {
		Rules []struct {
			Scope    string `json:"scope"`
			Resource string `json:"resource_type"`
			Status   string `json:"status"`
		} `json:"rules"`
	}
	if err != nil || json.Unmarshal(data, &result) != nil || result.Rules == nil {
		return c
	}

	for _, rule := range result.Rules {
		if rule.Scope == "global" && rule.Resource == "network" && rule.Status == "active" {
			c.Status = "verified"
			c.Message = "Active global network policy found. Access to individual endpoints and sandbox execution were not tested."
			return c
		}
	}

	c.Status = "failed"
	c.Message = "No active global network policy was found. Review sbx policy ls; for first-time setup, run sbx policy init balanced. Preserve existing policy choices."
	return c
}

type cappedOutput struct{ data []byte }

func (w *cappedOutput) Write(p []byte) (int, error) {
	n := len(p)
	remaining := 1024*1024 - len(w.data)
	if remaining > 0 {
		w.data = append(w.data, p[:min(n, remaining)]...)
	}

	return n, nil
}

func runCommand(ctx context.Context, args []string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.WaitDelay = time.Second
	output := &cappedOutput{}
	cmd.Stdout = output

	// No terminal stdin or stderr: external output may contain credentials.
	err := cmd.Run()
	return output.data, err
}
