// Package config configures Viper for r1resume-cli settings.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/viper"
)

const defaultScrapeLimit = 10

func Init() error {
	err := ensureGlobalConfigFile()
	if err != nil {
		return err
	}

	v := viper.GetViper()

	err = setConfigFile(v)
	if err != nil {
		return err
	}

	v.AutomaticEnv()

	return nil
}

func ensureGlobalConfigFile() error {
	// The shared Viper instance may contain parsed CLI flags; only write globals.
	globals := viper.New()

	err := setConfigFile(globals)
	if err != nil {
		return err
	}

	configDir, err := getConfigDir()
	if err != nil {
		return err
	}

	err = os.MkdirAll(configDir, 0o700)
	if err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	globals.SetConfigPermissions(0o600)

	err = globals.SafeWriteConfigAs(filepath.Join(configDir, "config.yaml"))
	var exists viper.ConfigFileAlreadyExistsError
	if errors.As(err, &exists) || errors.Is(err, os.ErrExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("failed to create config file: %w", err)
	}

	return nil
}

func setConfigFile(v *viper.Viper) error {
	configDir, err := getConfigDir()
	if err != nil {
		return err
	}

	v.AddConfigPath(configDir)
	v.SetConfigName("config")
	v.SetConfigType("yaml")
	v.SetDefault("scrape.headed", false)
	v.SetDefault("scrape.keywords", "")
	v.SetDefault("scrape.limit", defaultScrapeLimit)
	v.SetDefault("analytics.enabled", true)

	return nil
}

func getConfigDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to find home directory: %w", err)
	}

	configDir := filepath.Join(home, ".r1r")

	return configDir, nil
}
