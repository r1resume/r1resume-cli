/*
Copyright © 2026 R1Resume support@r1resume.com
*/

package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/r1resume/r1resume-cli/internal/linkedin"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// scrapeCmd represents the scrape command
var scrapeCmd = &cobra.Command{
	Use:   "scrape",
	Short: "Find and save LinkedIn job listings",
	RunE: func(cmd *cobra.Command, args []string) error {
		keywords := viper.GetString("scrape.keywords")
		limit := viper.GetInt("scrape.limit")
		headed := viper.GetBool("scrape.headed")

		if keywords == "" {
			return fmt.Errorf("keywords are required")
		}

		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()

		listings, err := linkedin.ScrapeJobListings(ctx, linkedin.ScrapeJobListingsParams{
			Keywords: keywords,
			Limit:    limit,
			Headed:   headed,
		}, cmd.OutOrStdout())
		if err != nil {
			if ctx.Err() == context.Canceled {
				cmd.PrintErrln("\nScraping canceled by user (Ctrl+C). Cleaning up...")
				return nil
			}

			return fmt.Errorf("failed to scrape job listings: %w", err)
		}

		out := cmd.OutOrStdout()
		if len(listings) > 0 {
			_, err := fmt.Fprintln(out)
			if err != nil {
				return fmt.Errorf("failed to write listing separator: %w", err)
			}
		}

		return listJobListings(out, listings)
	},
}

func init() {
	rootCmd.AddCommand(scrapeCmd)

	scrapeCmd.Flags().StringP("keywords", "k", "", "Keywords to search for")
	scrapeCmd.Flags().IntP("limit", "l", 0, "Max number of job listings to retrieve")
	scrapeCmd.Flags().Bool("headed", false, "Show the browser window while scraping")

	err := viper.BindPFlag("scrape.keywords", scrapeCmd.Flags().Lookup("keywords"))
	cobra.CheckErr(err)

	err = viper.BindPFlag("scrape.limit", scrapeCmd.Flags().Lookup("limit"))
	cobra.CheckErr(err)

	err = viper.BindPFlag("scrape.headed", scrapeCmd.Flags().Lookup("headed"))
	cobra.CheckErr(err)
}
