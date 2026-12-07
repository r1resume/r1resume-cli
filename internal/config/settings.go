package config

import (
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"

	"github.com/spf13/viper"
)

// ValidateSaved checks saved values without creating first-run state or applying overrides.
func ValidateSaved() error {
	v, err := readSettings()
	if err != nil {
		return err
	}

	for _, key := range []string{"scrape.keywords", "scrape.headed", "scrape.limit", "analytics.enabled"} {
		_, err := validateValue(key, v.Get(key))
		if err != nil {
			return err
		}
	}

	return nil
}

// Get reads a saved setting, falling back to its default.
func Get(key string) (any, error) {
	err := validateKey(key)
	if err != nil {
		return nil, err
	}

	v, err := readSettings()
	if err != nil {
		return nil, err
	}

	return v.Get(key), nil
}

// Set persists a typed setting without persisting runtime overrides.
func Set(key string, value any) error {
	value, err := validateValue(key, value)
	if err != nil {
		return err
	}

	v, err := readSettings()
	if err != nil {
		return err
	}

	v.Set(key, value)
	err = v.WriteConfig()
	if err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}

	return nil
}

// SetText parses a CLI value before persisting it.
func SetText(key, text string) error {
	var value any = text
	var err error

	switch key {
	case "scrape.limit":
		value, err = strconv.Atoi(text)
	case "scrape.headed", "analytics.enabled":
		value, err = strconv.ParseBool(text)
	}
	if err != nil {
		return fmt.Errorf("invalid value for %s: %w", key, err)
	}

	return Set(key, value)
}

func validateKey(key string) error {
	switch key {
	case "scrape.keywords", "scrape.limit", "scrape.headed", "analytics.enabled":
		return nil
	default:
		return fmt.Errorf("unsupported configuration key %q", key)
	}
}

func validateValue(key string, value any) (any, error) {
	err := validateKey(key)
	if err != nil {
		return nil, err
	}

	switch key {
	case "scrape.keywords":
		if text, ok := value.(string); ok {
			return text, nil
		}
		return nil, fmt.Errorf("%s must be a string", key)
	case "scrape.headed", "analytics.enabled":
		if headed, ok := value.(bool); ok {
			return headed, nil
		}
		return nil, fmt.Errorf("%s must be a boolean", key)
	default:
		switch limit := value.(type) {
		case int:
			if limit >= 0 {
				return limit, nil
			}
		case float64:
			if limit >= 0 && limit < float64(int(^uint(0)>>1)) && math.Trunc(limit) == limit {
				return int(limit), nil
			}
		}
		return nil, fmt.Errorf("%s must be a non-negative integer within the supported range", key)
	}
}

func readSettings() (*viper.Viper, error) {
	v := viper.New()
	err := setConfigFile(v)
	if err != nil {
		return nil, err
	}

	v.SetConfigPermissions(0o600)
	err = v.ReadInConfig()
	if err != nil {
		var missing viper.ConfigFileNotFoundError
		if errors.As(err, &missing) || errors.Is(err, os.ErrNotExist) {
			return v, nil
		}
		return nil, fmt.Errorf("failed to read configuration: %w", err)
	}

	return v, nil
}
