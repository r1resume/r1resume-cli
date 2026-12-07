package browser

import (
	"errors"
	"fmt"
	"os"

	"github.com/go-rod/rod/lib/launcher"
	"golang.org/x/sys/unix"
)

// ErrBrowserBusy indicates that another workflow owns the shared browser profile.
var ErrBrowserBusy = errors.New("another browser workflow is active; finish or close it before starting another")

func lockProfile(profile string) (*os.File, error) {
	file, err := os.OpenFile(profile+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open browser ownership lock: %w", err)
	}
	err = unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if err != nil {
		closeErr := file.Close()
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, errors.Join(ErrBrowserBusy, closeErr)
		}
		return nil, errors.Join(fmt.Errorf("lock browser profile: %w", err), closeErr)
	}

	return file, nil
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
