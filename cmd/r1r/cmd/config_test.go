package cmd

import (
	"bytes"
	"strings"
	"testing"

	"github.com/r1resume/r1resume-cli/internal/config"
	"github.com/spf13/viper"
)

func TestConfigCommandSharesSavedSettings(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	viper.Reset()
	t.Cleanup(viper.Reset)
	err := config.Init()
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	configCmd.SetOut(&output)
	t.Cleanup(func() { configCmd.SetOut(nil) })
	err = configCmd.RunE(configCmd, []string{"scrape.limit", "25"})
	if err != nil {
		t.Fatal(err)
	}
	value, err := config.Get("scrape.limit")
	if err != nil || value != 25 {
		t.Fatalf("saved limit = %v, %v", value, err)
	}
	err = config.Set("scrape.limit", 30)
	if err != nil {
		t.Fatal(err)
	}
	output.Reset()
	err = configCmd.RunE(configCmd, []string{"scrape.limit"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "scrape.limit = 30") {
		t.Fatalf("CLI output = %q", output.String())
	}
	err = configCmd.RunE(configCmd, []string{"scrape.limit", "-1"})
	if err == nil {
		t.Fatal("CLI accepted negative limit")
	}
}
