package apply

import (
	"context"
	"os"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()

	err := os.WriteFile(path, data, 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

func TestNewRunnerRejectsInvalidJobID(t *testing.T) {
	for _, jobID := range []string{"", ".", "..", "../job", "nested/job", "/job"} {
		_, err := NewRunner(context.Background(), RunnerParams{JobID: jobID})
		if err == nil || !strings.Contains(err.Error(), "invalid job ID") {
			t.Fatalf("job ID %q: expected validation error, got %v", jobID, err)
		}
	}
}
