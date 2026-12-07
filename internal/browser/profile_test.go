package browser

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestLoadProfileLeavesStaleLocksForChrome(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	profile := filepath.Join(os.Getenv("HOME"), defaultProfilePath)
	err := os.MkdirAll(profile, 0o700)
	if err != nil {
		t.Fatal(err)
	}
	dead := exec.Command("sh", "-c", "exit 0")
	err = dead.Run()
	if err != nil {
		t.Fatal(err)
	}
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(profile, "SingletonLock")
	owner := fmt.Sprintf("%s-%d", host, dead.Process.Pid)
	err = os.Symlink(owner, lock)
	if err != nil {
		t.Fatal(err)
	}
	err = os.WriteFile(filepath.Join(profile, "Cookies"), []byte("saved sign-in"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	_, err = loadProfile()
	if err != nil {
		t.Fatal(err)
	}
	target, err := os.Readlink(lock)
	if err != nil || target != owner {
		t.Fatalf("Chrome's lock was changed: %q, %v", target, err)
	}
	data, err := os.ReadFile(filepath.Join(profile, "Cookies"))
	if err != nil || string(data) != "saved sign-in" {
		t.Fatalf("profile data was changed: %q, %v", data, err)
	}
}

func TestLoadProfileDoesNotStopBrowsers(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	marker := filepath.Join(bin, "called")
	script := fmt.Sprintf("#!/bin/sh\n/usr/bin/touch %q\nexit 1\n", marker)
	err := os.WriteFile(filepath.Join(bin, "pkill"), []byte(script), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	_, err = loadProfile()
	if err != nil {
		t.Fatal(err)
	}
	_, err = os.Stat(marker)
	if !os.IsNotExist(err) {
		t.Fatalf("profile loading attempted to kill a browser: %v", err)
	}
}
