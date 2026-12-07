package cmd

import (
	"os"
	"os/signal"
	"syscall"

	"github.com/r1resume/r1resume-cli/internal/r1resume"
	"github.com/spf13/cobra"
)

var tailorCmd = &cobra.Command{
	Use:   "tailor <jobID>",
	Short: "Create a job-specific resume and cover letter in R1Resume",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
		defer stop()

		return r1resume.Tailor(ctx, args[0], cmd.OutOrStdout())
	},
}

func init() {
	rootCmd.AddCommand(tailorCmd)
}
