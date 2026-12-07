package cmd

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/mattn/go-isatty"
	"github.com/r1resume/r1resume-cli/internal/doctor"
)

type doctorStyle struct {
	verbose bool
	color   bool
}

func formatDoctor(report doctor.Report, style doctorStyle) string {
	names := map[string]string{
		"config":       "Application configuration",
		"chrome":       "Chrome / Chromium",
		"model":        "Default model",
		"agent":        "Docker Agent",
		"sandbox":      "Docker Sandboxes",
		"sandbox_auth": "Sandbox authentication",
		"policy":       "Network policy",
	}
	var b strings.Builder
	b.WriteString("Dependency doctor\n\n")
	for _, check := range report.Checks {
		name := names[check.ID]
		if name == "" {
			name = strings.ReplaceAll(check.ID, "_", " ")
		}
		icon, status, color := "?", "Not verified", "33"
		switch check.Status {
		case "verified":
			icon, status, color = "✓", "Verified", "32"
		case "installed":
			icon, status, color = "✓", "Installed", "32"
		case "failed":
			icon, status, color = "✕", "Needs attention", "31"
		}

		if style.color {
			icon = "\x1b[" + color + "m" + icon + "\x1b[0m"
		}
		fmt.Fprintf(&b, "%s %s — %s\n", icon, name, status)
		if style.verbose || (check.Status != "verified" && check.Status != "installed") {
			fmt.Fprintf(&b, "  %s\n\n", strings.ReplaceAll(check.Message, "\n", "\n  "))
		}
	}

	if !style.verbose {
		b.WriteString("\nRun doctor --verbose for details and paths.\n")
		return b.String()
	}

	if len(report.Locations) > 0 {
		b.WriteString("State locations\n")
	}
	for _, path := range report.Locations {
		fmt.Fprintf(&b, "  %s\n", path)
	}
	return b.String()
}

func doctorColor(output io.Writer) bool {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	file, ok := output.(*os.File)
	return ok && isatty.IsTerminal(file.Fd())
}
