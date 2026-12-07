/*
Copyright © 2026 R1Resume support@r1resume.com
*/

package cmd

import (
	"github.com/r1resume/r1resume-cli/internal/config"
	"github.com/spf13/cobra"
)

// configCmd represents the config command
var configCmd = &cobra.Command{
	Use:   "config <key> [value]",
	Short: "View or change r1resume-cli settings",
	Long: `Get or set saved scrape defaults using dot-notation keys.
Supported keys: scrape.keywords (string), scrape.limit (nonnegative integer),
scrape.headed (boolean), and analytics.enabled (boolean).

Examples:
  r1r config scrape.keywords "software engineer"
  r1r config scrape.limit 25
  r1r config scrape.keywords`,
	Args: cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		key := args[0]

		if len(args) == 2 {
			val := args[1]
			err := config.SetText(key, val)
			if err != nil {
				return err
			}

			cmd.Printf("Set %s = %s\n", key, val)
		} else {
			value, err := config.Get(key)
			if err != nil {
				return err
			}
			cmd.Printf("%s = %v\n", key, value)
		}

		return nil
	},
}

func init() {
	rootCmd.AddCommand(configCmd)
}
