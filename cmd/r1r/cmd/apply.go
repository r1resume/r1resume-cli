/*
Copyright © 2026 R1Resume support@r1resume.com
*/

package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/r1resume/r1resume-cli/internal/apply"
	"github.com/spf13/cobra"
)

// applyCmd represents the apply command
var applyCmd = &cobra.Command{
	Use:   "apply",
	Short: "Fill a job application and review it before submitting",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := cmd.Flags().GetString("id")
		if err != nil {
			return err
		}
		if strings.TrimSpace(id) == "" {
			return fmt.Errorf("id is required")
		}

		headed, err := cmd.Flags().GetBool("headed")
		if err != nil {
			return err
		}

		ctx := cmd.Context()
		runner, err := apply.NewRunner(ctx, apply.RunnerParams{
			JobID:  id,
			Headed: headed,
		})
		if err != nil {
			return fmt.Errorf("failed to initialize application runner: %w", err)
		}

		defer func() {
			err := runner.Close()
			if err != nil {
				cmd.PrintErrf("Error closing application runner: %v\n", err)
			}
		}()

		return runApplication(cmd, runner)
	},
}

type applyRunner interface {
	Fill(context.Context) (*apply.Result, error)
	Respond(context.Context, string) (*apply.Result, error)
	Submit(context.Context) error
}

func runApplication(cmd *cobra.Command, runner applyRunner) error {
	terminal := newApplyTerminal(cmd)
	ctx := cmd.Context()

	var result *apply.Result
	err := terminal.working("Filling application...", func() error {
		var err error
		result, err = runner.Fill(ctx)
		return err
	})
	if err != nil {
		return fmt.Errorf("failed to fill application: %w", err)
	}

	for {
		decision, err := terminal.decision(result)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("failed to read application answer: %w", err)
		}
		err = ctx.Err()
		if err != nil {
			return err
		}

		switch decision.action {
		case cancelReview:
			return nil
		case submitApplication:
			err := terminal.working("Submitting application...", func() error {
				return runner.Submit(ctx)
			})
			if err != nil {
				return fmt.Errorf("failed to submit application: %w", err)
			}
			jobID := cmd.Flag("id").Value.String()
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Application submitted successfully for job %s.\n", jobID)
			return err
		case respondToApplication:
			err := terminal.working("Updating application...", func() error {
				var err error
				result, err = runner.Respond(ctx, decision.feedback)
				return err
			})
			if err != nil {
				return fmt.Errorf("failed to continue application: %w", err)
			}
		}
	}
}

func init() {
	rootCmd.AddCommand(applyCmd)

	applyCmd.Flags().String("id", "", "Job listing ID to apply for")
	applyCmd.Flags().Bool("headed", false, "Show the browser window while applying")

	cobra.CheckErr(applyCmd.MarkFlagRequired("id"))
}
