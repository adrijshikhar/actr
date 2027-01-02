package main

import (
	"fmt"
	"io"
	"os"

	"github.com/adrijshikhar/actr/internal/webauth"
	"github.com/spf13/cobra"
)

const unencryptedWarning = "Others in this network can read your access key. Use an HTTPS address (--public-url), or set allow_http in web.yaml if you trust the network."

func printKey(w io.Writer, heading, key string) error {
	if _, err := fmt.Fprintf(w, "%s (shown one time, save it now):\n  %s\n", heading, key); err != nil {
		return fmt.Errorf("show the new access key: %w", err)
	}
	return nil
}

// printFirstKey makes and prints the key "main" when nobody can log in yet.
func printFirstKey(w io.Writer, store *webauth.Store) (created bool, err error) {
	key, err := store.CreateFirstKey()
	if err != nil || key == "" {
		return false, err
	}
	if err := printKey(w, `Access key "main"`, key); err != nil {
		return false, fmt.Errorf(`%w; run "actr keys rotate main" to get another one`, err)
	}
	return true, nil
}

// isRemoteWeb reports whether people on other machines are meant to reach the server.
func isRemoteWeb(host, publicURL string) bool {
	return publicURL != "" || !isLoopbackHost(host)
}

// A key goes only to a person: the output of a service ends in a log file.
func shouldShowFirstKey(remote, managed, terminal bool) bool {
	return remote && !managed && terminal
}

// showFirstKey never stops the start: the page says what is wrong with the key file.
func showFirstKey(cmd *cobra.Command, opts webOptions) {
	if !shouldShowFirstKey(isRemoteWeb(opts.host, opts.publicURL), opts.managed, isTerminalFunc(os.Stdout.Fd())) {
		return
	}
	if _, err := printFirstKey(cmd.OutOrStdout(), webauth.Open(opts.cfgDir)); err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "Access key: %v\n", err)
	}
}

func warnUnencrypted(w io.Writer, opts webOptions) {
	if isRemoteWeb(opts.host, opts.publicURL) && !opts.allowHTTP && opts.publicURL == "" {
		fmt.Fprintln(w, unencryptedWarning)
	}
}
