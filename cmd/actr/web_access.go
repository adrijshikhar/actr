package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/webauth"
	"github.com/spf13/cobra"
)

const unencryptedWarning = "Others in this network can read your access key. Use an HTTPS address (--public-url), or add --allow-http if you trust the network."

func applyPublicDefaults(cmd *cobra.Command, cfgDir string, publicURL *string, allowHTTP *bool) error {
	yamlCfg, err := config.LoadWebYAMLConfig(cfgDir)
	if err != nil {
		return err
	}
	if publicURL != nil && !cmd.Flags().Changed("public-url") && strings.TrimSpace(yamlCfg.PublicURL) != "" {
		*publicURL = strings.TrimSpace(yamlCfg.PublicURL)
	}
	if allowHTTP != nil && !cmd.Flags().Changed("allow-http") && yamlCfg.AllowHTTP {
		*allowHTTP = true
	}
	return nil
}

// openKeyStore opens the access keys of a config folder with the token setting the server would use.
func openKeyStore(cfgDir string) (*webauth.Store, error) {
	yamlCfg, err := config.LoadWebYAMLConfig(cfgDir)
	if err != nil {
		return nil, err
	}
	setting := strings.TrimSpace(yamlCfg.AuthToken)
	if setting == "" {
		setting = resolveDefaultWebToken()
	}
	return webauth.Open(cfgDir, setting), nil
}

func printKey(w io.Writer, heading, key string) {
	fmt.Fprintf(w, "%s (shown one time, save it now):\n  %s\n", heading, key)
}

// printFirstKey makes and prints the key "main" when nobody can log in yet.
func printFirstKey(w io.Writer, store *webauth.Store) (created bool, err error) {
	key, err := store.CreateFirstKey()
	if err != nil || key == "" {
		return false, err
	}
	printKey(w, `Access key "main"`, key)
	return true, nil
}

// isRemoteWeb reports whether people on other machines are meant to reach the server.
func isRemoteWeb(host, publicURL string) bool {
	return publicURL != "" || !isLoopbackHost(host)
}

// A key goes only to a person: the output of a service or a background child ends in a log file.
func shouldShowFirstKey(remote, managed, terminal bool) bool {
	return remote && !managed && terminal
}

// showFirstKey never stops the start: the token setting works even when the key file does not.
func showFirstKey(cmd *cobra.Command, opts webStartOptions) {
	if !shouldShowFirstKey(isRemoteWeb(opts.host, opts.publicURL), opts.managed, isTerminalFunc(os.Stdout.Fd())) {
		return
	}
	if _, err := printFirstKey(cmd.OutOrStdout(), webauth.Open(opts.cfgDir, opts.authToken)); err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "Access key: %v\n", err)
	}
}

func warnUnencrypted(w io.Writer, opts webStartOptions) {
	if isRemoteWeb(opts.host, opts.publicURL) && !opts.allowHTTP && opts.publicURL == "" {
		fmt.Fprintln(w, unencryptedWarning)
	}
}
