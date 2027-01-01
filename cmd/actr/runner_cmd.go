package main

import "github.com/spf13/cobra"

func newRunnerCmd() *cobra.Command {
	return newServiceLifecycleCmd("runner", "Manage the background runner OS service (launchd/systemd/runit)")
}
