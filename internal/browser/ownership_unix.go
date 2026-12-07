//go:build unix

package browser

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/go-rod/rod/lib/launcher"
	"golang.org/x/sys/unix"
)

func lockBrowserFile(file *os.File) error {
	err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) {
		return ErrBrowserBusy
	}
	return err
}

func closeBrowserFile(file *os.File) error {
	return file.Close()
}

func launchBrowser(ctx context.Context, l *launcher.Launcher) (string, func() error, error) {
	endpoint, err := l.Context(ctx).Launch()
	return endpoint, func() error { return stopBrowser(l) }, err
}

func stopBrowser(l *launcher.Launcher) error {
	if l.PID() == 0 {
		return nil
	}
	process, err := os.FindProcess(l.PID())
	if err != nil {
		return fmt.Errorf("find owned browser process: %w", err)
	}
	l.Kill()
	err = process.Kill()
	if err != nil && !errors.Is(err, os.ErrProcessDone) && !errors.Is(err, unix.ESRCH) {
		_ = process.Release()
		return fmt.Errorf("terminate owned browser: %w", err)
	}

	_, err = process.Wait()
	// Rod also waits on this child. ECHILD means it has already reaped the process.
	if err != nil && !errors.Is(err, unix.ECHILD) {
		return fmt.Errorf("wait for owned browser exit: %w", err)
	}
	return nil
}
