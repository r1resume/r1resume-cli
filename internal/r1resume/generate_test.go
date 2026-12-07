package r1resume

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/r1resume/r1resume-cli/internal/browser"
)

func TestGeneratorReportsClosedBrowser(t *testing.T) {
	var output bytes.Buffer
	g := generator{browser: &browser.Browser{}, writer: &output}

	err := g.run()
	if err == nil {
		t.Fatal("generation accepted a closed browser")
	}
	if output.Len() != 0 {
		t.Fatalf("generation reported progress before opening a page: %q", output.String())
	}
}

func TestAppURLIncludesCLIAttribution(t *testing.T) {
	want := "https://app.r1resume.com/?utm_source=r1resume-cli"
	if appURL != want {
		t.Errorf("appURL = %q, want %q", appURL, want)
	}
}

func TestDefaultResumeDataJSON(t *testing.T) {
	var got map[string]any
	err := json.Unmarshal([]byte(defaultResumeDataJSON), &got)
	if err != nil {
		t.Fatalf("defaultResumeDataJSON is invalid: %v", err)
	}

	want := map[string]any{
		"title":          "r1resume-cli",
		"currentStep":    float64(0),
		"maxStep":        float64(0),
		"jobDescription": "",
		"matched":        nil,
		"coverLetter":    nil,
		"original": map[string]any{
			"name":           "",
			"title":          "",
			"email":          "",
			"phone":          "",
			"location":       "",
			"socialNetworks": []any{},
			"sections": map[string]any{
				"experience":   []any{},
				"education":    []any{},
				"projects":     []any{},
				"publications": []any{},
			},
			"customSections": map[string]any{},
			"order":          []any{"experience", "education", "projects", "publications"},
		},
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("defaultResumeDataJSON = %#v, want %#v", got, want)
	}
}

func TestOriginalResumeJSON(t *testing.T) {
	resume := `{"name":"Applicant","sections":{"experience":[]}}`

	got, err := originalResumeJSON(resume)
	if err != nil {
		t.Fatalf("originalResumeJSON returned error: %v", err)
	}
	if string(got) != resume {
		t.Fatalf("originalResumeJSON returned %q, want %q", got, resume)
	}
}

func TestOriginalResumeJSONRejectsInvalidValues(t *testing.T) {
	for _, raw := range []string{"", "null", "[]", `{"name":`} {
		t.Run(raw, func(t *testing.T) {
			_, err := originalResumeJSON(raw)
			if err == nil {
				t.Fatal("originalResumeJSON returned nil error")
			}
		})
	}
}

func TestSaveFiles(t *testing.T) {
	dir := t.TempDir()
	err := saveFiles(filepath.Join(dir, ".r1r"), []byte(`{"name":"Applicant"}`), []byte("pdf"))
	if err != nil {
		t.Fatalf("saveFiles returned error: %v", err)
	}

	for name, want := range map[string]string{
		"resume.json": `{"name":"Applicant"}`,
		"resume.pdf":  "pdf",
	} {
		got, err := os.ReadFile(filepath.Join(dir, ".r1r", name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if string(got) != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}
