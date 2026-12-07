package cmd

import (
	"fmt"

	"github.com/r1resume/r1resume-cli/internal/db"
	"github.com/spf13/cobra"
)

// deleteCmd represents the delete command.
var deleteCmd = &cobra.Command{
	Use:   "delete",
	Short: "Remove a saved resource",
	Args:  cobra.NoArgs,
}

// deleteJobCmd represents the delete job command.
var deleteJobCmd = &cobra.Command{
	Use:   "job <id>",
	Short: "Delete a saved job listing",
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

		err = dbClient.DeleteJobListing(cmd.Context(), args[0])
		if err != nil {
			return fmt.Errorf("failed to delete job listing %q: %w", args[0], err)
		}

		cmd.Printf("Deleted job listing %s\n", args[0])
		return nil
	},
}

func init() {
	rootCmd.AddCommand(deleteCmd)
	deleteCmd.AddCommand(deleteJobCmd)
}
