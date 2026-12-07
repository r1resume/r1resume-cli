package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/launcher/flags"
	"golang.org/x/sys/windows"
)

func lockBrowserFile(file *os.File) error {
	err := windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{})
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return ErrBrowserBusy
	}
	return err
}

func closeBrowserFile(file *os.File) error {
	err := windows.UnlockFileEx(windows.Handle(file.Fd()), 0, 1, 0, &windows.Overlapped{})
	return errors.Join(err, file.Close())
}

func launchBrowser(ctx context.Context, l *launcher.Launcher) (string, func() error, error) {
	cmd := exec.Command(l.Get(flags.Bin), l.FormatArgs()...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
	return startWindowsBrowser(ctx, cmd)
}

func startWindowsBrowser(ctx context.Context, cmd *exec.Cmd) (string, func() error, error) {
	parseCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	parser := launcher.NewURLParser().Context(parseCtx)
	cmd.Stdout, cmd.Stderr = parser, parser
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Start(); err != nil {
		return "", nil, fmt.Errorf("start browser: %w", err)
	}

	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	stop := func() error { return stopWindowsBrowser(cmd.Process, exited) }
	select {
	case <-ctx.Done():
		return "", stop, ctx.Err()
	case endpoint := <-parser.URL:
		resolved, err := resolveWindowsBrowser(ctx, endpoint)
		return resolved, stop, err
	case <-exited:
		return "", stop, parser.Err()
	}
}

func resolveWindowsBrowser(ctx context.Context, endpoint string) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/json/version", nil)
	if err != nil {
		return "", err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("resolve browser endpoint: HTTP %s", response.Status)
	}

	var info struct {
		WebSocketURL string `json:"webSocketDebuggerUrl"`
	}
	if err := json.NewDecoder(response.Body).Decode(&info); err != nil {
		return "", fmt.Errorf("read browser endpoint: %w", err)
	}
	resolved, err := url.Parse(info.WebSocketURL)
	if err != nil || resolved.Scheme != "ws" || resolved.Host == "" {
		return "", errors.New("browser did not return a valid WebSocket URL")
	}
	resolved.Host = request.URL.Host
	return resolved.String(), nil
}

func stopWindowsBrowser(process *os.Process, exited <-chan struct{}) error {
	select {
	case <-exited:
		return nil
	case <-time.After(time.Second):
	}

	var terminateErr error
	err := process.WithHandle(func(handle uintptr) {
		terminateErr = windows.TerminateProcess(windows.Handle(handle), 1)
		if terminateErr != nil {
			status, _ := windows.WaitForSingleObject(windows.Handle(handle), 0)
			if status == windows.WAIT_OBJECT_0 {
				terminateErr = nil
			}
		}
	})
	if errors.Is(err, os.ErrNoHandle) {
		return fmt.Errorf("access owned browser process: %w", err)
	}
	if terminateErr != nil {
		return fmt.Errorf("terminate owned browser: %w", terminateErr)
	}
	<-exited
	return nil
}
