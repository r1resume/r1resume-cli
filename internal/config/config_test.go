package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

func TestSettingsPersistTypedValuesAndPreserveUnrelatedSettings(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	viper.Reset()
	t.Cleanup(viper.Reset)
	err := Init()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, ".r1r", "config.yaml")
	err = os.WriteFile(path, []byte("other: keep\nscrape:\n  keywords: original\n  limit: 10\n  headed: false\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	viper.Set("scrape.keywords", "temporary override")
	t.Setenv("SCRAPE.KEYWORDS", "environment override")
	for key, value := range map[string]any{"scrape.keywords": "engineer", "scrape.limit": 25, "scrape.headed": true} {
		err := Set(key, value)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Get(key)
		if err != nil || !reflect.DeepEqual(got, value) {
			t.Fatalf("Get(%q) = %v, %v; want %v", key, got, err, value)
		}
	}
	v := viper.New()
	v.SetConfigFile(path)
	err = v.ReadInConfig()
	if err != nil {
		t.Fatal(err)
	}
	if v.GetString("other") != "keep" || v.GetString("scrape.keywords") != "engineer" || v.GetInt("scrape.limit") != 25 || !v.GetBool("scrape.headed") {
		t.Fatalf("unexpected persisted config: %v", v.AllSettings())
	}
}

func TestSettingsRejectInvalidWritesWithoutChangingFile(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	err := Init()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(os.Getenv("HOME"), ".r1r", "config.yaml")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range []struct {
		key   string
		value any
	}{
		{"unknown", "value"}, {"scrape.limit", -1}, {"scrape.limit", 1.5},
		{"scrape.limit", "25"}, {"scrape.limit", nil}, {"scrape.headed", "true"}, {"scrape.keywords", true},
	} {
		err := Set(input.key, input.value)
		if err == nil {
			t.Errorf("Set(%q, %v) accepted invalid value", input.key, input.value)
		}
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(before) {
		t.Fatalf("invalid writes changed config: %q, %v", after, err)
	}
	_, err = Get("unknown")
	if err == nil {
		t.Fatal("accepted unknown setting")
	}
}

func TestSetTextParsesCLIValues(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	err := Init()
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range []struct {
		key, text string
		want      any
	}{
		{"scrape.keywords", "", ""}, {"scrape.limit", "0", 0}, {"scrape.headed", "false", false},
		{"analytics.enabled", "false", false},
	} {
		err := SetText(input.key, input.text)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Get(input.key)
		if err != nil || !reflect.DeepEqual(got, input.want) {
			t.Fatalf("got %v, %v; want %v", got, err, input.want)
		}
	}
	for key, value := range map[string]string{"scrape.limit": "many", "scrape.headed": "maybe", "unknown": "value"} {
		err := SetText(key, value)
		if err == nil {
			t.Fatalf("accepted %s = %s", key, value)
		}
	}
}

func TestAnalyticsDefaultAndValidation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	value, err := Get("analytics.enabled")
	if err != nil || value != true {
		t.Fatalf("default = %v, %v; want true", value, err)
	}
	err = Set("analytics.enabled", "false")
	if err == nil {
		t.Fatal("accepted non-boolean preference")
	}
}

func TestSettingsReportUnreadableConfigWithoutReplacingIt(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	err := Init()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(os.Getenv("HOME"), ".r1r", "config.yaml")
	const invalid = "scrape: [invalid\n"
	err = os.WriteFile(path, []byte(invalid), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Get("scrape.limit")
	if err == nil {
		t.Fatal("read accepted malformed config")
	}
	err = Set("scrape.limit", 25)
	if err == nil {
		t.Fatal("write accepted malformed config")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != invalid {
		t.Fatalf("config replaced: %q, %v", data, err)
	}
}

func TestInitCreatesConfigWithoutOverwritingIt(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	viper.Reset()
	t.Cleanup(viper.Reset)

	err := Init()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, ".r1r", "config.yaml")
	err = viper.ReadInConfig()
	if err != nil {
		t.Fatalf("created config is not readable: %v", err)
	}
	if viper.ConfigFileUsed() != path || viper.GetInt("scrape.limit") != defaultScrapeLimit {
		t.Fatalf("unexpected config path or default: %q, %d", viper.ConfigFileUsed(), viper.GetInt("scrape.limit"))
	}

	const existing = "scrape:\n  keywords: engineer\n"
	err = os.WriteFile(path, []byte(existing), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	err = Init()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != existing {
		t.Fatalf("Init replaced existing config: %q", data)
	}
}

func TestInitDoesNotPersistCLIFlags(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	viper.Reset()
	t.Cleanup(viper.Reset)

	flags := pflag.NewFlagSet("scrape", pflag.ContinueOnError)
	flags.String("keywords", "", "")
	err := viper.BindPFlag("scrape.keywords", flags.Lookup("keywords"))
	if err != nil {
		t.Fatal(err)
	}
	err = flags.Set("keywords", "engineer")
	if err != nil {
		t.Fatal(err)
	}

	err = Init()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, ".r1r", "config.yaml")
	created := viper.New()
	created.SetConfigFile(path)
	err = created.ReadInConfig()
	if err != nil {
		t.Fatal(err)
	}
	if created.GetString("scrape.keywords") != "" {
		t.Fatalf("CLI flag was saved in the config file: %q", created.GetString("scrape.keywords"))
	}
	if created.GetInt("scrape.limit") != defaultScrapeLimit {
		t.Fatalf("default limit missing from config file: %d", created.GetInt("scrape.limit"))
	}
}
