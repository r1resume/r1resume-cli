package analytics

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/posthog/posthog-go"

	"github.com/r1resume/r1resume-cli/internal/config"
)

func TestCaptureUsesSDKMetadataWithoutRereadingPreference(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	err := config.Init()
	if err != nil {
		t.Fatal(err)
	}
	batches := make(chan map[string]any, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		err := json.NewDecoder(r.Body).Decode(&body)
		if err != nil {
			t.Error(err)
		}
		batches <- body
	}))
	defer server.Close()
	sdk, err := posthog.NewWithConfig("test", posthog.Config{Endpoint: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	c := &Client{sdk: sdk}
	c.CaptureError("resume_generated", nil)
	c.Capture("jobs_scraped")
	c.CaptureError("resume_generated", errors.New("generation failed: service unavailable"))
	err = config.SetText("analytics.enabled", "false")
	if err != nil {
		t.Fatal(err)
	}
	c.Capture("jobs_scraped")
	c.CaptureError("resume_generated", errors.New("generation failed: service unavailable"))
	c.Close()
	select {
	case body := <-batches:
		batch := body["batch"].([]any)
		if len(batch) != 4 {
			t.Fatalf("events = %v", batch)
		}
		success := batch[0].(map[string]any)
		if success["event"] != "jobs_scraped" {
			t.Fatalf("event = %v", success["event"])
		}
		if properties := success["properties"].(map[string]any); properties["outcome"] != "success" {
			t.Fatalf("outcome = %v", properties["outcome"])
		}

		event := batch[1].(map[string]any)
		properties := event["properties"].(map[string]any)
		if _, ok := properties["surface"]; ok {
			t.Fatal("events must not distinguish surfaces")
		}
		if properties["error"] != "generation failed: service unavailable" {
			t.Fatalf("error = %v", properties["error"])
		}
		if properties["outcome"] != "error" {
			t.Fatalf("outcome = %v", properties["outcome"])
		}
		if event["event"] != "resume_generated" {
			t.Fatalf("event = %v", event["event"])
		}
		if properties["$lib"] != "posthog-go" {
			t.Fatalf("SDK metadata missing: %v", properties)
		}
		if event["distinct_id"] != "r1resume-cli" {
			t.Fatal("events must use a shared application ID")
		}
	case <-time.After(time.Second):
		t.Fatal("no events sent")
	}
}

func TestNewClientSendsWithBuildKey(t *testing.T) {
	const key = "build-test-token"
	t.Setenv("HOME", t.TempDir())
	t.Setenv("POSTHOG_API_KEY", "runtime-test-token")
	setProjectKey(t, key)

	batches := make(chan map[string]any, 1)
	interceptPostHog(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "eu.i.posthog.com" {
			t.Errorf("host = %q", r.Host)
		}
		var body map[string]any
		err := json.NewDecoder(r.Body).Decode(&body)
		if err != nil {
			t.Error(err)
		}
		batches <- body
	}))

	c, err := NewClient()
	if err != nil {
		t.Fatal(err)
	}
	c.Capture("jobs_scraped")
	c.Close()

	select {
	case body := <-batches:
		if body["api_key"] != key {
			t.Fatal("event did not use the build-time project key")
		}
	case <-time.After(time.Second):
		t.Fatal("no events sent")
	}
}

func TestNewClientIgnoresRuntimeProjectKey(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("POSTHOG_API_KEY", "runtime-test-token")
	setProjectKey(t, "")
	received := make(chan struct{}, 1)
	interceptPostHog(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received <- struct{}{}
	}))

	c, err := NewClient()
	if err != nil {
		t.Fatal(err)
	}
	c.Capture("jobs_scraped")
	c.Close()

	select {
	case <-received:
		t.Fatal("events sent without a build-time project key")
	default:
	}
}

func TestNewClientRespectsDisabledPreference(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	setProjectKey(t, "build-test-token")
	received := make(chan struct{}, 1)
	interceptPostHog(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received <- struct{}{}
	}))

	err := config.Init()
	if err != nil {
		t.Fatal(err)
	}
	err = config.SetText("analytics.enabled", "false")
	if err != nil {
		t.Fatal(err)
	}

	c, err := NewClient()
	if err != nil {
		t.Fatal(err)
	}
	err = config.SetText("analytics.enabled", "true")
	if err != nil {
		c.Close()
		t.Fatal(err)
	}

	c.Capture("jobs_scraped")
	c.CaptureError("resume_generated", errors.New("generation failed"))
	c.Close()

	select {
	case <-received:
		t.Fatal("disabled client sent events after preference changed")
	default:
	}
}

func setProjectKey(t *testing.T, key string) {
	t.Helper()
	original := projectKey
	t.Cleanup(func() { projectKey = original })
	projectKey = key
}

func interceptPostHog(t *testing.T, handler http.Handler) {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	original := http.DefaultTransport
	http.DefaultTransport = &http.Transport{
		DialTLSContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", server.Listener.Addr().String())
		},
	}
	t.Cleanup(func() { http.DefaultTransport = original })
}

func TestNewClientReturnsConfigError(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	err := config.Init()
	if err != nil {
		t.Fatal(err)
	}
	err = os.WriteFile(filepath.Join(os.Getenv("HOME"), ".r1r", "config.yaml"), []byte("analytics: ["), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	c, err := NewClient()
	if c != nil {
		c.Close()
	}
	if err == nil || c != nil {
		t.Fatalf("client = %v, error = %v; want nil client and config error", c, err)
	}
}

func TestNewClientDoesNotCreateInstallationIdentity(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	setProjectKey(t, "build-test-token")
	c, err := NewClient()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_, err = os.Stat(filepath.Join(os.Getenv("HOME"), ".r1r", "installation-id"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("installation identity must not be created: %v", err)
	}
}
