package cmd

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/r1resume/r1resume-cli/internal/db"
	"github.com/r1resume/r1resume-cli/internal/terminal"
	"github.com/spf13/cobra"
)

// listCmd represents the list command.
var listCmd = &cobra.Command{
	Use:   "list",
	Short: "Browse saved resources",
	Args:  cobra.NoArgs,
}

// listJobsCmd represents the list jobs command.
var listJobsCmd = &cobra.Command{
	Use:   "jobs",
	Short: "List saved job listings",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		status, err := cmd.Flags().GetString("status")
		if err != nil {
			return fmt.Errorf("failed to read status: %w", err)
		}

		switch status {
		case "active", "deleted", "applied", "all":
		default:
			return fmt.Errorf("status must be active, deleted, applied, or all")
		}

		skip, err := cmd.Flags().GetInt64("skip")
		if err != nil {
			return fmt.Errorf("failed to read skip: %w", err)
		}
		if skip < 0 {
			return fmt.Errorf("skip must be non-negative")
		}

		take, err := cmd.Flags().GetInt64("take")
		if err != nil {
			return fmt.Errorf("failed to read take: %w", err)
		}
		if take < 0 {
			return fmt.Errorf("take must be non-negative")
		}
		if take == 0 {
			// SQLite uses -1 to represent an unlimited LIMIT.
			take = -1
		}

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

		listings, err := dbClient.ListJobListings(cmd.Context(), db.ListJobListingsParams{
			Status: status,
			Skip:   skip,
			Take:   take,
		})
		if err != nil {
			return fmt.Errorf("failed to list job listings: %w", err)
		}

		parsedListings := make([]db.ListJobListingsBySourceIDsRow, len(listings))
		for i, listing := range listings {
			parsedListings[i] = listing.ToListJobListingsBySourceIDsRow()
		}

		out := cmd.OutOrStdout()
		err = listJobListings(out, parsedListings)
		if err != nil {
			return fmt.Errorf("failed to list job listings: %w", err)
		}

		return nil
	},
}

func listJobListings(out io.Writer, listings []db.ListJobListingsBySourceIDsRow) error {
	interactive := terminal.IsOutput(out)
	if interactive && len(listings) == 0 {
		_, err := fmt.Fprintln(out, "No jobs found.")
		return err
	}

	bold := interactive && os.Getenv("NO_COLOR") == ""
	for i, listing := range listings {
		if i > 0 {
			_, err := fmt.Fprintln(out)
			if err != nil {
				return fmt.Errorf("failed to write listing separator: %w", err)
			}
		}

		var err error
		if interactive {
			_, err = fmt.Fprintln(out, terminalJobListing(listing, bold))
		} else {
			_, err = fmt.Fprintf(out, "%d. %s\n", i+1, listing.String())
		}
		if err != nil {
			return fmt.Errorf("failed to print job listing: %w", err)
		}
	}

	return nil
}

func terminalJobListing(listing db.ListJobListingsBySourceIDsRow, bold bool) string {
	title := singleLineJobText(&listing.Title)
	if title == "" {
		title = "Untitled job"
	}
	if bold {
		title = "\x1b[1m" + title + "\x1b[0m"
	}
	if company := singleLineJobText(listing.CompanyName); company != "" {
		title += " — " + company
	}

	details := "Not tailored"
	if listing.IsTailored {
		details = "Tailored"
	}
	if location := singleLineJobText(listing.LocationText); location != "" {
		details = location + " · " + details
	}

	return title + "\n" + details + "\nID: " + listing.ID
}

func singleLineJobText(value *string) string {
	if value == nil {
		return ""
	}
	return strings.Join(strings.Fields(*value), " ")
}

func init() {
	rootCmd.AddCommand(listCmd)
	listCmd.AddCommand(listJobsCmd)
	listJobsCmd.Flags().String("status", "active", "job listings to show: active, deleted, applied, or all")
	listJobsCmd.Flags().Int64("skip", 0, "number of job listings to skip")
	listJobsCmd.Flags().Int64("take", 0, "maximum number of job listings to return (0 for all)")
}
