package cmd

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/spf13/cobra"
)

func TestVersionCLI(t *testing.T) {
	if os.Getenv("R1R_TEST_VERSION_CLI") == "1" {
		rootCmd.SetArgs([]string{"--version"})
		Execute()
		os.Exit(0)
	}

	command := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestVersionCLI$")
	command.Env = append(os.Environ(), "R1R_TEST_VERSION_CLI=1", "HOME="+t.TempDir())
	output, err := command.CombinedOutput()
	if err != nil || string(output) != "r1r version dev\n" {
		t.Fatalf("--version = %q, %v; want %q", output, err, "r1r version dev\n")
	}
}

func TestExecuteCleansUpOnSignal(t *testing.T) {
	if os.Getenv("R1R_TEST_SIGNAL") == "1" {
		rootCmd.AddCommand(&cobra.Command{
			Use: "test-signal",
			RunE: func(cmd *cobra.Command, _ []string) error {
				defer fmt.Println("closed")
				fmt.Println("ready")
				<-cmd.Context().Done()
				return nil
			},
		})
		rootCmd.SetArgs([]string{"test-signal"})
		Execute()
		return
	}

	for _, signal := range []os.Signal{os.Interrupt, syscall.SIGTERM} {
		t.Run(signal.String(), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestExecuteCleansUpOnSignal$")
			command.Env = append(os.Environ(), "R1R_TEST_SIGNAL=1", "HOME="+t.TempDir())
			stdout, err := command.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			command.Stderr = os.Stderr
			err = command.Start()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = command.Process.Kill() })
			scanner := bufio.NewScanner(stdout)
			if !scanner.Scan() || scanner.Text() != "ready" {
				t.Fatalf("command did not become ready: %q, %v", scanner.Text(), scanner.Err())
			}
			err = command.Process.Signal(signal)
			if err != nil {
				t.Fatal(err)
			}
			closed := scanner.Scan() && scanner.Text() == "closed"
			err = command.Wait()
			if err != nil || !closed {
				t.Fatalf("signal skipped command cleanup: closed=%v, error=%v", closed, err)
			}
		})
	}
}
