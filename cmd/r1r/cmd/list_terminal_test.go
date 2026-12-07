//go:build darwin || linux

package cmd

import (
	"bufio"
	"strings"
	"testing"

	"github.com/creack/pty"
	"github.com/r1resume/r1resume-cli/internal/db"
)

func TestListJobListingsTerminal(t *testing.T) {
	company, location, empty := "Acme", "Amsterdam", ""
	multilineCompany, multilineLocation := "Acme\nResearch", "Amsterdam\r\nNetherlands"
	title := "Senior Backend Engineer for Distributed Systems"
	id := "linkedin-123456789012345678901234567890"
	listing := db.ListJobListingsBySourceIDsRow{
		ID: id, Title: title, CompanyName: &company, LocationText: &location, IsTailored: true,
	}
	for _, tc := range []struct {
		name, term, noColor string
		listings            []db.ListJobListingsBySourceIDsRow
		want                string
	}{
		{
			name: "monochrome", term: "xterm-256color", noColor: "1",
			listings: []db.ListJobListingsBySourceIDsRow{
				listing,
				{ID: "linkedin-2", CompanyName: &empty, LocationText: &location},
				{ID: "linkedin-3", Title: "Engineer", CompanyName: &company},
			},
			want: title + " — Acme\nAmsterdam · Tailored\nID: " + id +
				"\n\nUntitled job\nAmsterdam · Not tailored\nID: linkedin-2" +
				"\n\nEngineer — Acme\nNot tailored\nID: linkedin-3\n",
		},
		{
			name: "bold title", term: "xterm-256color",
			listings: []db.ListJobListingsBySourceIDsRow{listing},
			want:     "\x1b[1m" + title + "\x1b[0m — Acme\nAmsterdam · Tailored\nID: " + id + "\n",
		},
		{
			name: "multiline fields", term: "xterm-256color", noColor: "1",
			listings: []db.ListJobListingsBySourceIDsRow{
				{ID: "linkedin-4", Title: "Backend\n Engineer", CompanyName: &multilineCompany, LocationText: &multilineLocation},
			},
			want: "Backend Engineer — Acme Research\nAmsterdam Netherlands · Not tailored\nID: linkedin-4\n",
		},
		{name: "empty", term: "xterm-256color", want: "No jobs found.\n"},
		{
			name: "dumb terminal", term: "dumb",
			listings: []db.ListJobListingsBySourceIDsRow{listing},
			want:     "1. " + title + "\n   Company: Acme\n   Location: Amsterdam\n   Status: Tailored\n   ID: " + id + "\n",
		},
		{name: "empty dumb terminal", term: "dumb"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TERM", tc.term)
			t.Setenv("NO_COLOR", tc.noColor)
			if got := jobListingsOnTerminal(t, tc.listings); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func jobListingsOnTerminal(t *testing.T, listings []db.ListJobListingsBySourceIDsRow) string {
	t.Helper()
	master, output, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = master.Close() })
	t.Cleanup(func() { _ = output.Close() })
	err = pty.Setsize(output, &pty.Winsize{Rows: 24, Cols: 24})
	if err != nil {
		t.Fatal(err)
	}
	err = listJobListings(output, listings)
	if err != nil {
		t.Fatal(err)
	}
	_, err = output.WriteString("\x00")
	if err != nil {
		t.Fatal(err)
	}
	got, err := bufio.NewReader(master).ReadString(0)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(strings.TrimSuffix(got, "\x00"), "\r\n", "\n")
}
