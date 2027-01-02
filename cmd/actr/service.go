package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/registration"
	"github.com/adrijshikhar/actr/internal/service"
	"github.com/spf13/cobra"
)

var (
	serviceStatusFunc    = service.Status
	serviceStopFunc      = service.Stop
	serviceUninstallFunc = service.Uninstall
)

func newServiceCmd() *cobra.Command {
	return newServiceLifecycleCmd("service", "Manage the background OS service daemon (launchd/systemd/runit)")
}

func newServiceLifecycleCmd(use, short string) *cobra.Command {
	var configDirFlag string

	cmd := &cobra.Command{
		Use:       use,
		Short:     short,
		ValidArgs: []string{"install", "start", "status", "stop", "uninstall"},
	}

	cmd.PersistentFlags().StringVar(&configDirFlag, "config-dir", "", "path to runner configuration directory")

	cmd.AddCommand(&cobra.Command{
		Use:   "status",
		Short: "Show background runner daemon service status",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			status, err := serviceStatusFunc()
			if err != nil {
				return fmt.Errorf("get service status: %w", err)
			}
			if status == "" {
				status = "installed/stopped"
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Service status: %s\n", status)
			return nil
		},
	})

	var binPath string
	var headless *headlessOptions
	installCmd := &cobra.Command{
		Use:   "install",
		Short: "Install actr as a native OS service daemon",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if headless.headless {
				cfgDir := resolveConfigDir(configDirFlag, cmd.Flags().Changed("config-dir"))
				return runHeadlessInstall(cmd, cfgDir, binPath, headless)
			}
			if err := checkHeadlessFlags(cmd); err != nil {
				return err
			}
			if err := serviceInstallFunc(binPath, configDirFlag); err != nil {
				return fmt.Errorf("install service: %w", err)
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Service installed successfully")
			return nil
		},
	}
	installCmd.Flags().StringVar(&binPath, "bin", "", "Path to actr binary (defaults to current executable)")
	_ = installCmd.MarkFlagFilename("bin")
	headless = addHeadlessFlags(installCmd)
	cmd.AddCommand(installCmd)

	cmd.AddCommand(&cobra.Command{
		Use:   "start",
		Short: "Start the background runner daemon service",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfgDir := config.DefaultConfigDir()
			if configDirFlag != "" {
				cfgDir = configDirFlag
			}
			if !runnerConfigured(cfgDir) {
				if isTerminalFunc(os.Stdin.Fd()) {
					reader := bufio.NewReader(cmd.InOrStdin())
					registerNow, promptErr := registration.PromptConfirm(
						reader,
						cmd.OutOrStdout(),
						"Runner is not registered yet. Would you like to register now?",
						true,
					)
					if promptErr != nil {
						return promptErr
					}
					if !registerNow {
						return fmt.Errorf("runner is not registered; run 'actr register' first")
					}
					if err := runRegisterCmdFunc(cmd, cfgDir); err != nil {
						return err
					}
					// Ensure the background service is installed before starting if not already present
					status, _ := serviceStatusFunc()
					if status == "not installed" || configDirFlag != "" {
						if err := serviceInstallFunc("", cfgDir); err != nil {
							return fmt.Errorf("install service: %w", err)
						}
					}
				} else {
					return fmt.Errorf("runner is not registered; run 'actr register' first")
				}
			} else if configDirFlag != "" {
				if err := serviceInstallFunc("", cfgDir); err != nil {
					return fmt.Errorf("install service: %w", err)
				}
			}

			if err := serviceStartFunc(); err != nil {
				return fmt.Errorf("start service: %w", err)
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Service started successfully")
			return nil
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "stop",
		Short: "Stop the background runner daemon service",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := serviceStopFunc(); err != nil {
				return fmt.Errorf("stop service: %w", err)
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Service stopped successfully")
			return nil
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "uninstall",
		Short: "Uninstall the background runner daemon service",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := serviceUninstallFunc(); err != nil {
				return fmt.Errorf("uninstall service: %w", err)
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Service uninstalled successfully")
			return nil
		},
	})

	return cmd
}

func runnerConfigured(cfgDir string) bool {
	if _, err := os.Stat(filepath.Join(cfgDir, ".runner")); err == nil {
		return true
	}
	return config.IsMultiRepoConfig(filepath.Join(cfgDir, "config.yaml")) ||
		config.IsMultiRepoConfig(filepath.Join(cfgDir, "config.yml"))
}
