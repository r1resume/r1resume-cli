package browser

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-rod/rod/lib/launcher"
	"golang.org/x/sys/unix"
)

func reserveTestBrowser() (*Browser, error) {
	profile, err := loadProfile()
	if err != nil {
		return nil, err
	}
	lock, err := lockProfile(profile)
	if err != nil {
		return nil, err
	}
	return &Browser{lock: lock}, nil
}

func TestBrowserRejectsConcurrentOwners(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	first, err := reserveTestBrowser()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = first.Close() })

	_, err = reserveTestBrowser()
	if !errors.Is(err, ErrBrowserBusy) {
		t.Fatalf("expected browser busy, got %v", err)
	}
	_, err = New(context.Background(), true)
	if !errors.Is(err, ErrBrowserBusy) {
		t.Fatalf("browser startup bypassed ownership: %v", err)
	}

	err = first.Close()
	if err != nil {
		t.Fatal(err)
	}
	err = first.Close()
	if err != nil {
		t.Fatalf("repeated close: %v", err)
	}
	second, err := reserveTestBrowser()
	if err != nil {
		t.Fatalf("ownership was not released: %v", err)
	}
	t.Cleanup(func() { _ = second.Close() })
}

func TestBrowserCloseWaitsForProcessExit(t *testing.T) {
	for _, failedStartup := range []bool{false, true} {
		t.Run(fmt.Sprintf("failed startup=%t", failedStartup), func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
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
			_, err = process.Launch()
			if (err != nil) != failedStartup {
				t.Fatalf("unexpected launch result: %v", err)
			}
			session.launcher = process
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

func TestBrowserOwnershipAcrossProcesses(t *testing.T) {
	if mode := os.Getenv("R1RESUME_LOCK_TEST"); mode != "" {
		_, err := reserveTestBrowser()
		if mode == "busy" {
			if !errors.Is(err, ErrBrowserBusy) {
				t.Fatalf("expected browser busy in child, got %v", err)
			}
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		os.Exit(0)
	}

	t.Setenv("HOME", t.TempDir())
	owner, err := reserveTestBrowser()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = owner.Close() })
	run := func(mode string) {
		t.Helper()
		cmd := exec.Command(os.Args[0], "-test.run=^TestBrowserOwnershipAcrossProcesses$")
		cmd.Env = append(os.Environ(), fmt.Sprintf("R1RESUME_LOCK_TEST=%s", mode))
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("child %s: %v\n%s", mode, err, output)
		}
	}
	run("busy")
	err = owner.Close()
	if err != nil {
		t.Fatal(err)
	}
	run("exit")
	session, err := reserveTestBrowser()
	if err != nil {
		t.Fatalf("exited process retained ownership: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
}

func TestBrowserStartupFailureReleasesOwnership(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := New(ctx, true)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected canceled startup, got %v", err)
	}
	next, err := reserveTestBrowser()
	if err != nil {
		t.Fatalf("failed startup retained ownership: %v", err)
	}
	t.Cleanup(func() { _ = next.Close() })
}
