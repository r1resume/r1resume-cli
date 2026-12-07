package doctor

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/r1resume/r1resume-cli/internal/config"
	"go.yaml.in/yaml/v3"
)

func configuration() Report {
	home, err := os.UserHomeDir()
	c := Check{ID: "config", Status: "verified", Message: "Application configuration is valid; absent first-run state uses defaults. Database and browser profile contents were not probed."}
	r := Report{Checks: []Check{c}, Locations: []string{}}
	if err != nil {
		r.Checks[0].Status = "failed"
		r.Checks[0].Message = "Cannot locate home directory. Set HOME to your user home and rerun doctor."
		return r
	}

	root := filepath.Join(home, ".r1r")
	r.Locations = []string{
		filepath.Join(root, "config.yaml"),
		filepath.Join(root, "database.db"),
		filepath.Join(root, "browser"),
		filepath.Join(home, ".config", "cagent", "config.yaml"),
	}

	if config.ValidateSaved() != nil {
		r.Checks[0].Status = "failed"
		r.Checks[0].Message = "Cannot read, parse or validate application config.yaml. Check file permissions and YAML; scrape.keywords must be a string, scrape.headed a boolean, and scrape.limit a non-negative integer. Repair manually; existing settings were preserved."
	}

	return r
}

func model() Check {
	c := Check{ID: "model", Status: "failed", Message: "Sandbox runs require a file-based default_model in ~/.config/cagent/config.yaml. Run docker-agent setup in a terminal to choose/authenticate a model, then set default_model: provider/model, preserving other settings. DOCKER_AGENT_DEFAULT_MODEL alone is not forwarded into sandbox runs."}
	home, err := os.UserHomeDir()
	if err != nil {
		return c
	}

	path := filepath.Join(home, ".config", "cagent", "config.yaml")
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return c
	}

	var values map[string]any
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	err = decoder.Decode(&values)
	if err != nil && !errors.Is(err, io.EOF) {
		return c
	}

	var extra any
	if !errors.Is(decoder.Decode(&extra), io.EOF) {
		return c
	}

	selectedModel, _ := values["default_model"].(string)
	if validModel(selectedModel) {
		c.Status = "verified"
		c.Message = "File-based default_model is configured for sandbox runs; model usability is reported separately by Docker Agent."
		return c
	}

	return c
}

func validModel(value string) bool {
	provider, name, ok := strings.Cut(value, "/")
	return ok && provider != "" && name != "" && !strings.ContainsAny(value, " \t\r\n")
}
