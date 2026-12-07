package browser

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"testing"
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

func setTestHome(t *testing.T, home string) {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
}

func TestBrowserRejectsConcurrentOwners(t *testing.T) {
	setTestHome(t, t.TempDir())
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

	setTestHome(t, t.TempDir())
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
	setTestHome(t, t.TempDir())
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
