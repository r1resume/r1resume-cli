package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/r1resume/r1resume-cli/internal/doctor"
)

func TestDoctorSurvivesMalformedConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", t.TempDir())
	dir := filepath.Join(home, ".r1r")
	err := os.MkdirAll(dir, 0700)
	if err != nil {
		t.Fatal(err)
	}
	err = os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("scrape: [secret"), 0600)
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	rootCmd.SetOut(&output)
	rootCmd.SetErr(&output)
	t.Cleanup(func() { rootCmd.SetOut(nil); rootCmd.SetErr(nil); rootCmd.SetArgs(nil) })
	rootCmd.SetArgs([]string{"doctor"})
	err = rootCmd.Execute()
	if err == nil || !strings.Contains(output.String(), "✕ Application configuration — Needs attention") || !strings.Contains(output.String(), "docker-agent") || strings.Contains(output.String(), "secret") || strings.Contains(output.String(), "Usage:") {
		t.Fatalf("%v: %s", err, output.String())
	}
}

func TestDoctorCompactReport(t *testing.T) {
	r := doctor.Report{
		Checks: []doctor.Check{
			{ID: "chrome", Status: "installed", Message: "Successful check details"},
			{ID: "model", Status: "verified", Message: "Model details"},
			{ID: "agent", Status: "failed", Message: "Run docker-agent setup"},
			{ID: "policy", Status: "not_verified", Message: "Run sbx policy ls"},
		},
		Locations: []string{"/home/user/config.yaml"},
	}
	got := formatDoctor(r, doctorStyle{})
	for _, want := range []string{"✓ Chrome / Chromium — Installed\n✓ Default model — Verified", "✕ Docker Agent — Needs attention\n  Run docker-agent setup", "? Network policy — Not verified\n  Run sbx policy ls", "--verbose"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	for _, hidden := range []string{"Successful check details", "Model details", "/home/user/config.yaml", "\x1b["} {
		if strings.Contains(got, hidden) {
			t.Errorf("unexpected %q in %s", hidden, got)
		}
	}
	got = formatDoctor(r, doctorStyle{verbose: true})
	for _, want := range []string{"Successful check details", "Model details", "State locations\n  /home/user/config.yaml"} {
		if !strings.Contains(got, want) {
			t.Errorf("verbose output missing %q: %s", want, got)
		}
	}
}

func TestDoctorColoredReport(t *testing.T) {
	r := doctor.Report{Checks: []doctor.Check{
		{ID: "model", Status: "verified"},
		{ID: "chrome", Status: "installed"},
		{ID: "agent", Status: "failed"},
		{ID: "policy", Status: "not_verified"},
	}}
	got := formatDoctor(r, doctorStyle{color: true})
	for _, want := range []string{"\x1b[32m✓\x1b[0m", "\x1b[31m✕\x1b[0m", "\x1b[33m?\x1b[0m"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing colored status %q in %q", want, got)
		}
	}
}

func TestDoctorRejectsFix(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	var output bytes.Buffer
	rootCmd.SetOut(&output)
	rootCmd.SetErr(&output)
	t.Cleanup(func() { rootCmd.SetOut(nil); rootCmd.SetErr(nil); rootCmd.SetArgs(nil) })
	rootCmd.SetArgs([]string{"doctor", "--fix"})
	err := rootCmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "unknown flag: --fix") {
		t.Fatalf("expected unsupported fix flag, got %v", err)
	}
}

func TestDoctorOutputDetail(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	for _, verbose := range []bool{false, true} {
		var output bytes.Buffer
		rootCmd.SetOut(&output)
		rootCmd.SetErr(&output)
		args := []string{"doctor"}
		if verbose {
			args = append(args, "--verbose")
		}
		rootCmd.SetArgs(args)
		_, _ = rootCmd.ExecuteC()
		got := output.String()
		if strings.Contains(got, "State locations") != verbose || strings.Contains(got, "absent first-run") != verbose {
			t.Errorf("verbose=%v: unexpected details: %s", verbose, got)
		}
		if strings.Contains(got, "\x1b[") {
			t.Errorf("redirected output contains color: %q", got)
		}
	}
	t.Cleanup(func() {
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
		rootCmd.SetArgs(nil)
		command, _, _ := rootCmd.Find([]string{"doctor"})
		if flag := command.Flags().Lookup("verbose"); flag != nil {
			_ = flag.Value.Set("false")
		}
	})
}
