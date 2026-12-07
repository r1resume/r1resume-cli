package cmd

import (
	"errors"

	"github.com/r1resume/r1resume-cli/internal/doctor"
	"github.com/spf13/cobra"
)

func init() {
	var verbose bool
	command := &cobra.Command{
		Use:               "doctor",
		Short:             "Diagnose dependencies and configuration",
		Args:              cobra.NoArgs,
		SilenceUsage:      true,
		PersistentPreRunE: func(*cobra.Command, []string) error { return nil },
		RunE: func(cmd *cobra.Command, _ []string) error {
			report := doctor.Run(cmd.Context())
			cmd.Print(formatDoctor(report, doctorStyle{
				verbose: verbose,
				color:   doctorColor(cmd.OutOrStdout()),
			}))

			if report.Failed() {
				return errors.New("doctor found unresolved problems; follow the reported steps and rerun doctor")
			}

			return nil
		},
	}
	command.Flags().BoolVarP(&verbose, "verbose", "v", false, "Show all check details and state locations")

	rootCmd.AddCommand(command)
}
