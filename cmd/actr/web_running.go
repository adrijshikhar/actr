package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"
)

// webAddress is what a running dashboard leaves in web.lock for a second "actr web".
type webAddress struct {
	URL       string `json:"url"`
	PublicURL string `json:"public_url,omitempty"`
	Remote    bool   `json:"remote,omitempty"`
}

// Windows locks byte 0 against other handles, so the address starts at byte 1.
const webAddressOffset = 1

func (l *fileLock) writeWebAddress(a webAddress) error {
	data, err := json.Marshal(a)
	if err != nil {
		return err
	}
	if err := l.f.Truncate(0); err != nil {
		return err
	}
	_, err = l.f.WriteAt(data, webAddressOffset)
	return err
}

func readWebAddress(lockPath string) (webAddress, bool) {
	var a webAddress
	f, err := os.Open(lockPath)
	if err != nil {
		return a, false
	}
	defer func() { _ = f.Close() }()
	err = json.NewDecoder(io.NewSectionReader(f, webAddressOffset, 4096)).Decode(&a)
	return a, err == nil && a.URL != ""
}

// openRunningDashboard reports false when the address is unknown or the caller asked for
// another dashboard than the one that runs.
func openRunningDashboard(cmd *cobra.Command, opts webOptions, lockPath string) bool {
	for _, name := range []string{"host", "port", "public-url", "demo"} {
		if cmd.Flags().Changed(name) {
			return false
		}
	}
	a, ok := readWebAddress(lockPath)
	if !ok {
		return false
	}
	fmt.Fprintf(cmd.OutOrStdout(), "The dashboard already runs at %s\n", cmp.Or(a.PublicURL, a.URL))
	if !opts.noOpen && !opts.managed && !isHeadlessFunc() {
		open := a.PublicURL
		if open == "" {
			open = browserURL(opts.cfgDir, a.URL, a.Remote)
		}
		_ = openBrowserFunc(open)
	}
	return true
}
