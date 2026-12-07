package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/r1resume/r1resume-cli/internal/db"
	"github.com/spf13/cobra"
)

// getCmd represents the get command.
var getCmd = &cobra.Command{
	Use:   "get",
	Short: "View a saved job or your default resume",
	Args:  cobra.NoArgs,
}

// getJobCmd represents the get job command.
var getJobCmd = &cobra.Command{
	Use:   "job <id>",
	Short: "View a saved job and its tailored resume and cover letter, if available",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		dbPool, err := db.Init()
		if err != nil {
			return fmt.Errorf("failed to open database: %w", err)
		}
		defer func() {
			err := dbPool.Close()
			if err != nil {
				cmd.PrintErrf("Error closing database: %v\n", err)
			}
		}()

		dbClient := db.New(dbPool)

		listing, err := dbClient.GetJobListing(cmd.Context(), args[0])
		if err != nil {
			return fmt.Errorf("failed to get job listing %q: %w", args[0], err)
		}

		output := listing.String()
		if listing.IsTailored {
			resumePath, err := db.CreateResumePDF(cmd.Context(), dbPool, args[0])
			if err != nil {
				return err
			}

			output += "\nResume PDF: " + resumePath

			coverLetterPath, err := db.CreateCoverLetterPDF(cmd.Context(), dbPool, args[0])
			if err != nil {
				return err
			}

			output += "\nCover letter PDF: " + coverLetterPath
		}

		_, err = fmt.Fprintln(cmd.OutOrStdout(), output)

		return err
	},
}

// getResumeCmd represents the get resume command.
var getResumeCmd = &cobra.Command{
	Use:   "resume",
	Short: "Show the paths to your default resume files",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("failed to find home directory: %w", err)
		}

		for _, path := range []string{
			filepath.Join(home, ".r1r", "resume.json"),
			filepath.Join(home, ".r1r", "resume.pdf"),
		} {
			_, err = os.Stat(path)
			if err != nil {
				return fmt.Errorf("failed to find default resume file %q: %w", path, err)
			}

			_, err = fmt.Fprintln(cmd.OutOrStdout(), path)
			if err != nil {
				return fmt.Errorf("failed to write resume path: %w", err)
			}
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(getCmd)
	getCmd.AddCommand(getJobCmd, getResumeCmd)
}
