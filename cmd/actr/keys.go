package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/registration"
	"github.com/adrijshikhar/actr/internal/webauth"
	"github.com/spf13/cobra"
)

func newKeysCmd() *cobra.Command {
	var configDirFlag string

	cmd := &cobra.Command{
		Use:   "keys",
		Short: "Manage the access keys of the web dashboard",
	}
	cmd.PersistentFlags().StringVar(&configDirFlag, "config-dir", config.DefaultConfigDir(), "path to configuration directory")
	_ = cmd.MarkPersistentFlagDirname("config-dir")

	open := func(cmd *cobra.Command) (*webauth.Store, error) {
		return openKeyStore(resolveConfigDir(configDirFlag, cmd.Flags().Changed("config-dir")))
	}
	cmd.AddCommand(
		newKeysCreateCmd(open),
		newKeysListCmd(open),
		newKeysRotateCmd(open),
		newKeysRevokeCmd(open),
	)
	return cmd
}

type keyStoreOpener func(*cobra.Command) (*webauth.Store, error)

func newKeysCreateCmd(open keyStoreOpener) *cobra.Command {
	var role, expires string
	cmd := &cobra.Command{
		Use:   "create <name>",
		Short: "Make a new access key and show it once",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			parsed, err := webauth.ParseRole(role)
			if err != nil {
				return err
			}
			var lifetime time.Duration
			if cmd.Flags().Changed("expires") {
				if lifetime, err = parseLifetime(expires); err != nil {
					return err
				}
			}
			store, err := open(cmd)
			if err != nil {
				return err
			}
			key, err := store.CreateKey(args[0], parsed, lifetime)
			if err != nil {
				return err
			}
			return printKey(cmd.OutOrStdout(), fmt.Sprintf("Access key %q, %s", args[0], parsed), key)
		},
	}
	cmd.Flags().StringVar(&role, "role", string(webauth.Observer), "observer (may only look) or admin")
	cmd.Flags().StringVar(&expires, "expires", "", "lifetime in days, for example 90d (default: never)")
	return cmd
}

func parseLifetime(s string) (time.Duration, error) {
	number, found := strings.CutSuffix(s, "d")
	days, err := strconv.Atoi(number)
	if !found || err != nil || days < 1 || days > 3650 {
		return 0, fmt.Errorf("invalid --expires %q: use 1d to 3650d", s)
	}
	return time.Duration(days) * 24 * time.Hour, nil
}

func newKeysListCmd(open keyStoreOpener) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the access keys",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			store, err := open(cmd)
			if err != nil {
				return err
			}
			keys, err := store.Keys()
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(map[string][]webauth.Key{"keys": append([]webauth.Key{}, keys...)})
			}
			return printKeyTable(cmd.OutOrStdout(), keys, time.Now())
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON")
	return cmd
}

func printKeyTable(out io.Writer, keys []webauth.Key, now time.Time) error {
	w := tabwriter.NewWriter(out, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "NAME\tROLE\tCREATED\tEXPIRES\tLAST USED")
	for _, key := range keys {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", key.Name, key.Role,
			formatKeyDate(key.Created, "-"), formatKeyDate(key.Expires, "never"), formatLastUsed(key.LastUsed, now))
	}
	return w.Flush()
}

func formatKeyDate(t time.Time, zero string) string {
	if t.IsZero() {
		return zero
	}
	return t.Local().Format(time.DateOnly)
}

func formatLastUsed(used, now time.Time) string {
	if used.IsZero() {
		return "never"
	}
	ago := now.Sub(used)
	count, unit := int(ago/(24*time.Hour)), "day"
	switch {
	case ago < time.Minute:
		return "just now"
	case ago < time.Hour:
		count, unit = int(ago/time.Minute), "minute"
	case ago < 24*time.Hour:
		count, unit = int(ago/time.Hour), "hour"
	}
	if count != 1 {
		unit += "s"
	}
	return fmt.Sprintf("%d %s ago", count, unit)
}

func newKeysRotateCmd(open keyStoreOpener) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "rotate <name>",
		Short: "Replace an access key with a new one",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			store, target, _, err := findKey(cmd, open, args[0])
			if err != nil {
				return err
			}
			ok, err := confirmKeyChange(cmd, yes, fmt.Sprintf("Rotate access key %q? The old key stops at once.", target.Name))
			if err != nil || !ok {
				return err
			}
			key, rotated, err := store.Rotate(target.Name)
			if err != nil {
				return err
			}
			if err := printKey(cmd.OutOrStdout(), fmt.Sprintf("Access key %q, %s", rotated.Name, rotated.Role), key); err != nil {
				return fmt.Errorf("the old key no longer works, run this command again to get a new one: %w", err)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "do not ask")
	return cmd
}

func newKeysRevokeCmd(open keyStoreOpener) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "revoke <name>",
		Short: "Remove an access key",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			store, target, keys, err := findKey(cmd, open, args[0])
			if err != nil {
				return err
			}
			dir, err := cmd.Flags().GetString("config-dir")
			if err != nil {
				return err
			}
			shellOnly, err := shellTokenOnly(resolveConfigDir(dir, cmd.Flags().Changed("config-dir")))
			if err != nil {
				return err
			}
			usable := func(k webauth.Key) bool { return k.Usable(time.Now()) && (!k.Setting || !shellOnly) }
			lastQuestion := fmt.Sprintf("%q is the last key that can log in. Revoke it?", target.Name)
			question := fmt.Sprintf("Revoke access key %q?", target.Name)
			last := usable(target) && !slices.ContainsFunc(keys, func(k webauth.Key) bool { return k.Name != target.Name && usable(k) })
			if last {
				question = lastQuestion
			}
			// One reader for both questions, so the first does not swallow the second answer.
			cmd.SetIn(bufio.NewReader(cmd.InOrStdin()))
			ok, err := confirmKeyChange(cmd, yes, question)
			if err != nil || !ok {
				return err
			}
			if yes || last {
				err = store.RevokeKey(target.Name)
			} else if err = store.RevokeKeyKeepingOne(target.Name, !shellOnly); errors.Is(err, webauth.ErrLastKey) {
				// Another command removed the other keys while the question waited.
				if ok, err = confirmKeyChange(cmd, false, lastQuestion); err != nil || !ok {
					return err
				}
				err = store.RevokeKey(target.Name)
			}
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Access key %q revoked.\n", target.Name)
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "do not ask")
	return cmd
}

// findKey fails before any question when the key cannot be changed.
func findKey(cmd *cobra.Command, open keyStoreOpener, name string) (*webauth.Store, webauth.Key, []webauth.Key, error) {
	if name == webauth.SettingName {
		return nil, webauth.Key{}, nil, webauth.ErrSettingKey
	}
	store, err := open(cmd)
	if err != nil {
		return nil, webauth.Key{}, nil, err
	}
	keys, err := store.Keys()
	if err != nil {
		return nil, webauth.Key{}, nil, err
	}
	i := slices.IndexFunc(keys, func(k webauth.Key) bool { return k.Name == name })
	if i < 0 {
		return nil, webauth.Key{}, nil, fmt.Errorf("%q: %w", name, webauth.ErrNoSuchKey)
	}
	return store, keys[i], keys, nil
}

// confirmKeyChange asks with "no" as the default answer and says so when nothing is to be done.
func confirmKeyChange(cmd *cobra.Command, yes bool, question string) (bool, error) {
	if yes {
		return true, nil
	}
	if !isTerminalFunc(os.Stdin.Fd()) {
		return false, errors.New("add --yes to do this without a terminal")
	}
	ok, err := registration.PromptConfirm(bufio.NewReader(cmd.InOrStdin()), cmd.OutOrStdout(), question, false)
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	if !ok {
		fmt.Fprintln(cmd.OutOrStdout(), "Nothing changed.")
	}
	return ok, nil
}
