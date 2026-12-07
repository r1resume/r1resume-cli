//go:build integration

package browser

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestNewRejectsPreviousProfileBrowser(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	first, err := New(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = first.Close() })

	t.Setenv("HOME", t.TempDir())
	other, err := New(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = other.Close() })
	t.Setenv("HOME", home)

	second, err := New(ctx, true)
	if second != nil || !errors.Is(err, ErrBrowserBusy) {
		t.Fatalf("expected browser busy, got %v, %v", second, err)
	}
	_, err = first.NewPage()
	if err != nil {
		t.Fatalf("owned browser was disrupted: %v", err)
	}
	_, err = other.NewPage()
	if err != nil {
		t.Fatalf("unrelated profile browser was stopped: %v", err)
	}
	err = first.Close()
	if err != nil {
		t.Fatal(err)
	}
	err = first.Close()
	if err != nil {
		t.Fatalf("repeated close: %v", err)
	}
	second, err = New(ctx, true)
	if err != nil {
		t.Fatalf("closed browser retained ownership: %v", err)
	}
	t.Cleanup(func() { _ = second.Close() })
	_, err = second.NewPage()
	if err != nil {
		t.Fatalf("next browser is unusable: %v", err)
	}
}
