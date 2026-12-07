//go:build unix

package browser

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-rod/rod/lib/launcher"
	"golang.org/x/sys/unix"
)

func TestBrowserCloseWaitsForProcessExit(t *testing.T) {
	for _, failedStartup := range []bool{false, true} {
		t.Run(fmt.Sprintf("failed startup=%t", failedStartup), func(t *testing.T) {
			setTestHome(t, t.TempDir())
			session, err := reserveTestBrowser()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = session.Close() })
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if failedStartup {
					panic(http.ErrAbortHandler)
				}
				_, _ = fmt.Fprint(w, `{"webSocketDebuggerUrl":"ws://127.0.0.1/devtools/browser/test"}`)
			}))
			t.Cleanup(server.Close)
			bin := filepath.Join(t.TempDir(), "fake-chrome")
			script := fmt.Sprintf("#!/bin/sh\necho 'DevTools listening on %s/devtools/browser/test'\nexec /bin/sleep 60\n", strings.Replace(server.URL, "http://", "ws://", 1))
			err = os.WriteFile(bin, []byte(script), 0o700)
			if err != nil {
				t.Fatal(err)
			}
			process := launcher.New().Bin(bin).Leakless(false)
			t.Cleanup(process.Kill)
			_, session.stop, err = launchBrowser(context.Background(), process)
			if (err != nil) != failedStartup {
				t.Fatalf("unexpected launch result: %v", err)
			}
			_, err = reserveTestBrowser()
			if !errors.Is(err, ErrBrowserBusy) {
				t.Fatalf("ownership released before cleanup: %v", err)
			}

			err = session.Close()
			if err != nil {
				t.Fatal(err)
			}
			err = unix.Kill(process.PID(), 0)
			if !errors.Is(err, unix.ESRCH) {
				t.Fatalf("ownership released before browser exit: %v", err)
			}
			next, err := reserveTestBrowser()
			if err != nil {
				t.Fatalf("exited browser retained ownership: %v", err)
			}
			t.Cleanup(func() { _ = next.Close() })
		})
	}
}
