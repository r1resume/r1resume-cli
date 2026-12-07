package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSkillCLI(t *testing.T) {
	if os.Getenv("R1R_TEST_SKILL_CLI") == "1" {
		for i, arg := range os.Args {
			if arg == "--" {
				rootCmd.SetArgs(os.Args[i+1:])
				Execute()
				os.Exit(0)
			}
		}
		t.Fatal("missing CLI arguments")
	}

	t.Run("default destination and repeated calls", func(t *testing.T) {
		home := t.TempDir()
		run := skillCLI(t, home)
		path := filepath.Join(home, ".agents", "skills", "r1r", "SKILL.md")

		output, err := run("setup")
		if err != nil || !strings.Contains(output, path) {
			t.Fatalf("setup = %q, %v; want destination %q", output, err, path)
		}
		if guide := readSkillTestFile(t, path); !strings.Contains(guide, "name: r1r") {
			t.Fatalf("installed file is missing skill metadata: %q", guide)
		}

		stamp := time.Unix(1_000_000, 0)
		err = os.Chtimes(path, stamp, stamp)
		if err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{{"setup"}, {"setup", "--force"}} {
			output, err := run(args...)
			if err != nil {
				t.Fatalf("repeat %v = %q, %v", args, output, err)
			}
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if !info.ModTime().Equal(stamp) {
			t.Fatal("repeat setup rewrote the guide")
		}

		for range 2 {
			output, err := run("remove")
			if err != nil {
				t.Fatalf("remove = %q, %v", output, err)
			}
		}
		for _, absent := range []string{filepath.Dir(path), filepath.Join(home, ".r1r")} {
			_, err := os.Stat(absent)
			if !os.IsNotExist(err) {
				t.Fatalf("%s should be absent: %v", absent, err)
			}
		}
	})

	t.Run("custom destination, modified file, and siblings", func(t *testing.T) {
		run := skillCLI(t, t.TempDir())
		dir := filepath.Join(t.TempDir(), "custom skills")
		path := filepath.Join(dir, "r1r", "SKILL.md")
		sibling := filepath.Join(dir, "r1r", "notes.md")

		output, err := run("setup", "--dir", dir)
		if err != nil || !strings.Contains(output, path) {
			t.Fatalf("custom setup = %q, %v; want destination %q", output, err, path)
		}
		bundled := readSkillTestFile(t, path)
		writeSkillTestFile(t, sibling)
		writeSkillTestFile(t, path)

		for _, action := range []string{"setup", "remove"} {
			output, err := run(action, "--dir", dir)
			if err == nil || !strings.Contains(output, "--force") {
				t.Fatalf("%s with a modified guide = %q, %v; want a --force error", action, output, err)
			}
			if got := readSkillTestFile(t, path); got != "local content" {
				t.Fatalf("%s changed the modified guide to %q", action, got)
			}
		}
		output, err = run("setup", "--dir", dir, "--force")
		if err != nil {
			t.Fatalf("forced setup = %q, %v", output, err)
		}
		if got := readSkillTestFile(t, path); got != bundled {
			t.Fatal("forced setup did not restore the bundled guide")
		}
		writeSkillTestFile(t, path)
		output, err = run("remove", "--dir", dir, "--force")
		if err != nil {
			t.Fatalf("forced remove = %q, %v", output, err)
		}
		_, err = os.Stat(path)
		if !os.IsNotExist(err) {
			t.Fatalf("guide should have been removed: %v", err)
		}
		if got := readSkillTestFile(t, sibling); got != "local content" {
			t.Fatalf("sibling changed to %q", got)
		}
	})

	t.Run("invalid destinations", func(t *testing.T) {
		run := skillCLI(t, t.TempDir())
		file := filepath.Join(t.TempDir(), "file")
		writeSkillTestFile(t, file)
		dir := t.TempDir()
		err := os.MkdirAll(filepath.Join(dir, "r1r", "SKILL.md"), 0o755)
		if err != nil {
			t.Fatal(err)
		}
		for _, destination := range []string{"", file, dir} {
			for _, action := range []string{"setup", "remove"} {
				output, err := run(action, "--dir", destination, "--force")
				if err == nil {
					t.Fatalf("%s accepted invalid destination %q: %s", action, destination, output)
				}
			}
		}
		if got := readSkillTestFile(t, file); got != "local content" {
			t.Fatalf("destination file changed to %q", got)
		}
		info, err := os.Stat(filepath.Join(dir, "r1r", "SKILL.md"))
		if err != nil || !info.IsDir() {
			t.Fatalf("directory at guide path was altered: %v, %v", info, err)
		}
	})

	t.Run("malformed config", func(t *testing.T) {
		home := t.TempDir()
		configDir := filepath.Join(home, ".r1r")
		err := os.Mkdir(configDir, 0o700)
		if err != nil {
			t.Fatal(err)
		}
		const malformed = "scrape: [\n"
		path := filepath.Join(configDir, "config.yaml")
		err = os.WriteFile(path, []byte(malformed), 0o600)
		if err != nil {
			t.Fatal(err)
		}
		run := skillCLI(t, home)
		for _, action := range []string{"setup", "remove"} {
			output, err := run(action)
			if err != nil {
				t.Fatalf("%s with malformed config = %q, %v", action, output, err)
			}
		}
		if got := readSkillTestFile(t, path); got != malformed {
			t.Fatalf("config changed to %q", got)
		}
	})
}

func skillCLI(t *testing.T, home string) func(...string) (string, error) {
	t.Helper()
	return func(args ...string) (string, error) {
		command := exec.CommandContext(t.Context(), os.Args[0], append([]string{"-test.run=^TestSkillCLI$", "--", "skill"}, args...)...)
		command.Env = append(os.Environ(), "R1R_TEST_SKILL_CLI=1", "HOME="+home, "USERPROFILE="+home)
		output, err := command.CombinedOutput()
		return string(output), err
	}
}

func readSkillTestFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func writeSkillTestFile(t *testing.T, path string) {
	t.Helper()
	err := os.WriteFile(path, []byte("local content"), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}
