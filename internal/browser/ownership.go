package browser

import (
	"errors"
	"fmt"
	"os"
)

// ErrBrowserBusy indicates that another workflow owns the shared browser profile.
var ErrBrowserBusy = errors.New("another browser workflow is active; finish or close it before starting another")

func lockProfile(profile string) (*os.File, error) {
	file, err := os.OpenFile(profile+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open browser ownership lock: %w", err)
	}
	err = lockBrowserFile(file)
	if err != nil {
		closeErr := file.Close()
		if errors.Is(err, ErrBrowserBusy) {
			return nil, errors.Join(ErrBrowserBusy, closeErr)
		}
		return nil, errors.Join(fmt.Errorf("lock browser profile: %w", err), closeErr)
	}

	return file, nil
}
