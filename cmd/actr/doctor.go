package main

import (
	"fmt"
	"os"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/diagnostics"
	"github.com/adrijshikhar/actr/internal/platform"
	"github.com/spf13/cobra"
)

var isHeadlessFunc = platform.IsHeadless

func newDoctorCmd() *cobra.Command {
	var configDirFlag string

	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check system prerequisites and runner dependencies",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfgDir := resolveConfigDir(configDirFlag, cmd.Flags().Changed("config-dir"))
			results := append(diagnostics.RunAllChecks(), diagnostics.CheckRegisteredWorkflowCaches(cfgDir)...)
			for _, res := range results {
				status := "✓"
				if !res.Passed {
					status = "✗"
				} else if res.Warning {
					status = "!"
				}
				fmt.Fprintf(cmd.OutOrStdout(), "[%s] %s: %s\n", status, res.Name, res.Message)
			}
			if isHeadlessFunc() && isTerminalFunc(os.Stdout.Fd()) {
				fmt.Fprintln(cmd.ErrOrStderr(), "Tip: Headless host detected; for remote web access run 'actr web --host 0.0.0.0 --no-open' or configure global.web in config.yaml")
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&configDirFlag, "config-dir", config.DefaultConfigDir(), "path to configuration directory")
	_ = cmd.MarkFlagDirname("config-dir")

	return cmd
}
