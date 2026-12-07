package db

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestListJobListingsBySourceIDsRowString(t *testing.T) {
	company := "Nike"
	location := "Remote"
	listing := ListJobListingsBySourceIDsRow{
		ID:           "job-1",
		Title:        "Software Engineer",
		CompanyName:  &company,
		LocationText: &location,
	}

	want := "Software Engineer\n   Company: Nike\n   Location: Remote\n   Status: Not tailored\n   ID: job-1"
	if got := listing.String(); got != want {
		t.Fatalf("listing string = %q, want %q", got, want)
	}
	listing.IsTailored = true
	want = "Software Engineer\n   Company: Nike\n   Location: Remote\n   Status: Tailored\n   ID: job-1"
	if got := listing.String(); got != want {
		t.Fatalf("tailored listing string = %q, want %q", got, want)
	}
}

func TestGetJobListingRowString(t *testing.T) {
	company := "Nike"
	description := "Build reliable systems."
	listing := GetJobListingRow{
		ID:              "job-1",
		Title:           "Software Engineer",
		CompanyName:     &company,
		DescriptionText: &description,
	}

	text := listing.String()
	for _, expected := range []string{
		"Software Engineer",
		"Company: Nike",
		"ID: job-1",
		"Description:\nBuild reliable systems.",
		"Tailor status: Not tailored",
	} {
		if !strings.Contains(text, expected) {
			t.Errorf("listing string does not contain %q: %s", expected, text)
		}
	}
}

func TestResourceTempDirFiles(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())

	resume := Resume{
		JobListingID: "job0001",
		ResumeJson:   `{"name":"Ada"}`,
		ResumePdf:    []byte("resume pdf"),
	}
	paths, err := resume.ToTempDirFiles()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"resume.json", "resume.pdf"}; len(paths) != len(want) {
		t.Fatalf("got %d resume paths, want %d", len(paths), len(want))
	} else {
		for i, filename := range want {
			if filepath.Base(paths[i]) != filename {
				t.Fatalf("path %q has filename %q, want %q", paths[i], filepath.Base(paths[i]), filename)
			}
		}
	}

	data, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != resume.ResumeJson {
		t.Fatalf("resume JSON = %q, want %q", data, resume.ResumeJson)
	}

	coverLetter := CoverLetter{
		JobListingID:    "job0001",
		CoverLetterText: "Dear hiring manager.",
		CoverLetterPdf:  []byte("cover letter pdf"),
	}
	coverPaths, err := coverLetter.ToTempDirFiles()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"cover-letter.txt", "cover-letter.pdf"}; len(coverPaths) != len(want) {
		t.Fatalf("got %d cover letter paths, want %d", len(coverPaths), len(want))
	} else {
		for i, filename := range want {
			if filepath.Base(coverPaths[i]) != filename {
				t.Fatalf("path %q has filename %q, want %q", coverPaths[i], filepath.Base(coverPaths[i]), filename)
			}
		}
	}

	coverText, err := os.ReadFile(coverPaths[0])
	if err != nil {
		t.Fatal(err)
	}
	if string(coverText) != coverLetter.CoverLetterText {
		t.Fatalf("cover letter text = %q, want %q", coverText, coverLetter.CoverLetterText)
	}

	screenshotFilename := "page-001.png"
	screenshot := Screenshot{
		JobListingID: "job0001",
		ImageData:    []byte("image data"),
		Filename:     &screenshotFilename,
	}
	screenshotPath, err := screenshot.ToTempDirFile()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(screenshotPath) != screenshotFilename {
		t.Fatalf("screenshot path = %q", screenshotPath)
	}
}

func TestResourceTempDirFilesRejectUnsafeJobID(t *testing.T) {
	_, err := (&CoverLetter{JobListingID: "../job"}).ToTempDirFiles()
	if err == nil {
		t.Fatal("expected unsafe job ID to be rejected")
	}
}
