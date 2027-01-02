package main

import (
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
)

// A new command or option, hidden or not, fails here until somebody adds it on purpose.
func TestCommandsAndOptions(t *testing.T) {
	var got []string
	var walk func(*cobra.Command)
	walk = func(c *cobra.Command) {
		got = append(got, c.CommandPath())
		add := func(f *pflag.Flag) {
			if f.Name != "help" && f.Name != "version" {
				got = append(got, c.CommandPath()+" --"+f.Name)
			}
		}
		c.LocalFlags().VisitAll(add)
		c.PersistentFlags().VisitAll(add)
		for _, sub := range c.Commands() {
			if sub.Name() != "help" {
				walk(sub)
			}
		}
	}
	walk(newRootCmd(io.Discard, io.Discard))
	slices.Sort(got)

	want := strings.Split(strings.TrimSpace(wantCommands), "\n")
	assert.Equal(t, want, slices.Compact(got))
}

const wantCommands = `
actr
actr --debug
actr cache
actr cache --config-dir
actr cache clean
actr cache clean --dry-run
actr cache clean --include-host-go-cache
actr cache clean --json
actr cache clean --kind
actr cache status
actr cache status --json
actr completion
actr completion install
actr doctor
actr doctor --config-dir
actr keys
actr keys --config-dir
actr keys create
actr keys create --expires
actr keys create --role
actr keys list
actr keys list --json
actr keys revoke
actr keys revoke --yes
actr keys rotate
actr keys rotate --yes
actr monitor
actr monitor --config-dir
actr monitor --demo
actr monitor --mouse
actr monitor --no-mouse
actr monitor --runs-dir
actr monitor --sock
actr register
actr register --config-dir
actr register --force
actr register --labels
actr register --limit-cpu
actr register --limit-memory
actr register --name
actr register --prompt-service
actr register --repo-alias
actr register --token
actr register --token-stdin
actr register --url
actr register --work-folder
actr run
actr run --config-dir
actr run --driver
actr run --host-telemetry-interval
actr run --limit-cpu
actr run --limit-memory
actr run --limit-pids
actr run --once
actr run --otel-endpoint
actr run --otel-headers
actr run --otel-protocol
actr run --pprof-addr
actr run --runs-dir
actr run --trace
actr runner
actr runner --config-dir
actr runner install
actr runner install --bin
actr runner start
actr runner status
actr runner stop
actr runner uninstall
actr secrets
actr secrets --config-dir
actr secrets delete
actr secrets get
actr secrets list
actr secrets set
actr secrets set --value
actr web
actr web --config-dir
actr web --demo
actr web --host
actr web --managed
actr web --no-open
actr web --port
actr web --public-url
actr web install
actr web install --bin
actr web install --config-dir
actr web install --host
actr web install --name
actr web install --port
actr web install --public-url
actr web start
actr web status
actr web stop
actr web uninstall
`
