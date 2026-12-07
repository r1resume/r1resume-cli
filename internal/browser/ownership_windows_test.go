package browser

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestBrowserCloseWaitsForProcessExit(t *testing.T) {
	if endpoint := os.Getenv("R1R_BROWSER_TEST_ENDPOINT"); endpoint != "" {
		mode := os.Getenv("R1R_BROWSER_TEST_MODE")
		if mode == "startup failure" {
			os.Exit(23)
		}
		fmt.Fprintf(os.Stderr, "DevTools listening on %s/devtools/browser/test\n", endpoint)
		if mode == "graceful close" {
			time.Sleep(400 * time.Millisecond)
			return
		}
		time.Sleep(time.Minute)
		return
	}

	for _, test := range []struct {
		mode     string
		exitCode int
	}{
		{mode: "forced close", exitCode: 1},
		{mode: "graceful close", exitCode: 0},
		{mode: "startup failure", exitCode: 23},
		{mode: "startup canceled", exitCode: 1},
	} {
		t.Run(test.mode, func(t *testing.T) {
			setTestHome(t, t.TempDir())
			session, err := reserveTestBrowser()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = session.Close() })

			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
				if test.mode == "startup canceled" {
					cancel()
					<-request.Context().Done()
					return
				}
				_, _ = fmt.Fprint(w, `{"webSocketDebuggerUrl":"ws://127.0.0.1/devtools/browser/test"}`)
			}))
			t.Cleanup(server.Close)

			endpoint := strings.Replace(server.URL, "http://", "ws://", 1)
			cmd := exec.Command(os.Args[0], "-test.run=^TestBrowserCloseWaitsForProcessExit$")
			cmd.Env = append(os.Environ(), "R1R_BROWSER_TEST_ENDPOINT="+endpoint, "R1R_BROWSER_TEST_MODE="+test.mode)
			resolved, stop, err := startWindowsBrowser(ctx, cmd)
			session.stop = stop
			failedStartup := test.mode == "startup failure" || test.mode == "startup canceled"
			if (err != nil) != failedStartup || (!failedStartup && resolved != endpoint+"/devtools/browser/test") {
				t.Fatalf("unexpected launch result: %q, %v", resolved, err)
			}
			if test.mode == "startup canceled" && !errors.Is(err, context.Canceled) {
				t.Fatalf("startup ignored cancellation: %v", err)
			}

			if err := session.Close(); err != nil {
				t.Fatal(err)
			}
			if cmd.ProcessState.ExitCode() != test.exitCode {
				t.Fatalf("expected browser exit code %d before releasing ownership, got %v", test.exitCode, cmd.ProcessState)
			}
			next, err := reserveTestBrowser()
			if err != nil {
				t.Fatalf("exited browser retained ownership: %v", err)
			}
			t.Cleanup(func() { _ = next.Close() })
		})
	}
}
