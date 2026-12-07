package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/r1resume/r1resume-cli/skills/r1r"
	"github.com/spf13/cobra"
)

func init() {
	command := &cobra.Command{
		Use:               "skill",
		Short:             "Manage the bundled r1r agent skill",
		PersistentPreRunE: func(*cobra.Command, []string) error { return nil },
	}
	command.PersistentFlags().String("dir", "", "Parent skills directory (default ~/.agents/skills)")
	command.AddCommand(
		newSkillCommand(&cobra.Command{Use: "setup", Short: "Install the bundled agent skill"}, setupSkill),
		newSkillCommand(&cobra.Command{Use: "remove", Short: "Remove the installed agent skill"}, removeSkill),
	)
	rootCmd.AddCommand(command)
}

func newSkillCommand(command *cobra.Command, run func(skillTarget) error) *cobra.Command {
	var force bool
	command.Args = cobra.NoArgs
	command.SilenceUsage = true
	command.RunE = func(cmd *cobra.Command, _ []string) error {
		path, err := skillPath(cmd)
		if err != nil {
			return err
		}

		err = run(skillTarget{path: path, force: force})
		if err != nil {
			return fmt.Errorf("skill %s %q: %w", cmd.Name(), path, err)
		}
		if cmd.Name() == "setup" {
			_, err = fmt.Fprintln(cmd.OutOrStdout(), path)
		}
		return err
	}
	command.Flags().BoolVar(&force, "force", false, "Proceed even if the guide differs from the bundled copy")
	return command
}

func skillPath(cmd *cobra.Command) (string, error) {
	parent, err := cmd.Flags().GetString("dir")
	if err != nil {
		return "", err
	}
	if !cmd.Flags().Changed("dir") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("find home directory: %w", err)
		}
		parent = filepath.Join(home, ".agents", "skills")
	}
	if parent == "" {
		return "", errors.New("--dir must name a skills directory")
	}
	return filepath.Abs(filepath.Join(parent, "r1r", "SKILL.md"))
}

type skillTarget struct {
	path  string
	force bool
}

func (target skillTarget) read() (string, error) {
	dir := filepath.Dir(target.path)
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%q must be a directory", dir)
	}

	info, err = os.Lstat(target.path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("SKILL.md must be a regular file")
	}
	data, err := os.ReadFile(target.path)
	return string(data), err
}

func setupSkill(target skillTarget) error {
	content, err := target.read()
	switch {
	case errors.Is(err, os.ErrNotExist):
		err := os.MkdirAll(filepath.Dir(target.path), 0o755)
		if err != nil {
			return err
		}
	case err != nil:
		return err
	case content == r1r.Guide:
		return nil
	case !target.force:
		return errModifiedSkill
	}

	err = target.install()
	if !target.force && errors.Is(err, os.ErrExist) {
		content, readErr := target.read()
		if readErr != nil {
			return readErr
		}
		if content == r1r.Guide {
			return nil
		}
		return errModifiedSkill
	}
	return err
}

var errModifiedSkill = errors.New("guide differs from the bundled copy. Rerun setup with --force to replace it")

func (target skillTarget) install() error {
	var file *os.File
	var err error
	if target.force {
		file, err = os.CreateTemp(filepath.Dir(target.path), ".skill-*")
	} else {
		file, err = os.OpenFile(target.path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	}
	if err != nil {
		return err
	}

	installed := false
	defer func() {
		if !installed {
			_ = os.Remove(file.Name())
		}
	}()
	_, writeErr := file.WriteString(r1r.Guide)
	err = errors.Join(writeErr, file.Close())
	if err != nil {
		return err
	}
	if target.force {
		err = os.Rename(file.Name(), target.path)
		if err != nil {
			return err
		}
	}
	installed = true
	return nil
}

func removeSkill(target skillTarget) error {
	content, err := target.read()
	if err == nil {
		if content != r1r.Guide && !target.force {
			return errors.New("guide differs from the bundled copy. Rerun remove with --force to delete it")
		}
		err = os.Remove(target.path)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	err = os.Remove(filepath.Dir(target.path))
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrExist) || errors.Is(err, syscall.ENOTEMPTY) {
		return nil
	}
	return err
}
