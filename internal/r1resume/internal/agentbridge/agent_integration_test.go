//go:build integration

package agentbridge

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/r1resume/r1resume-cli/internal/r1resume/internal/resumeschema"
)

func TestNativeExtractionSmoke(t *testing.T) {
	if os.Getenv("R1RESUME_EXTRACT_SMOKE") != "1" {
		t.Skip("set R1RESUME_EXTRACT_SMOKE=1 to exercise the configured Docker Agent with synthetic resume text")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	start := time.Now()
	resume, err := (dockerAgent{}).extractResume(ctx, `Alex Example. Software Engineer. alex@example.com.
Experience: Example Inc, Engineer, January 2021 to December 2024. Built Go APIs and reduced request latency by 30 percent.
Education: Example University, BS Computer Science, September 2016 to June 2020.
Skills: Go, SQL, Docker. Professional Memberships: Example Engineering Society.`)
	t.Logf("native extraction elapsed: %s", time.Since(start))
	if err != nil {
		t.Fatal(err)
	}

	err = resumeschema.Validate(resume)
	if err != nil {
		t.Fatal(err)
	}
}
