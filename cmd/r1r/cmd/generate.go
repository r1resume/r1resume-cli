/*
Copyright © 2026 R1Resume support@r1resume.com
*/

package cmd

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/r1resume/r1resume-cli/internal/r1resume"
	"github.com/spf13/cobra"
)

var generateCmd = &cobra.Command{
	Use:   "generate",
	Short: "Create your default resume in R1Resume for future applications",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()

		return r1resume.Generate(ctx, cmd.OutOrStdout())
	},
}

func init() {
	rootCmd.AddCommand(generateCmd)
}
