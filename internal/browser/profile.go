package browser

import (
	"os"
	"path/filepath"
)

const defaultProfilePath = ".r1r/browser"

func loadProfile() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	profile := filepath.Join(home, defaultProfilePath)

	err = os.MkdirAll(profile, 0o700)
	if err != nil {
		return "", err
	}

	err = os.Chmod(profile, 0o700)
	if err != nil {
		return "", err
	}

	return profile, nil
}
