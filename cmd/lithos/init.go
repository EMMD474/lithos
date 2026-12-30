package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/EMMD474/lithos/internal/config"
	"github.com/EMMD474/lithos/internal/scheduler"
	"github.com/EMMD474/lithos/internal/vault"
)

func newInitCmd() *cobra.Command {
	var reconfigure, noScheduler bool
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Set up vault syncing on this device (safe to re-run)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runInit(cmd, reconfigure, noScheduler)
		},
	}
	cmd.Flags().BoolVar(&reconfigure, "reconfigure", false, "ask the setup questions again")
	cmd.Flags().BoolVar(&noScheduler, "no-scheduler", false, "do not install automatic sync")
	return cmd
}

func runInit(cmd *cobra.Command, reconfigure, noScheduler bool) error {
	say := func(format string, args ...any) { cmd.Printf(format+"\n", args...) }

	cfg, err := config.Load()
	missing := errors.Is(err, config.ErrNotFound)
	if err != nil && !missing {
		return err
	}
	if missing {
		if cfg, err = config.Default(); err != nil {
			return err
		}
	}
	if missing || reconfigure || cfg.Validate() != nil {
		if err := ask(cmd, &cfg); err != nil {
			return err
		}
	} else {
		say("Using existing config (change it with --reconfigure)")
	}

	if cfg.RemoteURL != "" {
		warnAuth(cfg.RemoteURL, say)
	}
	if err := vault.Setup(cfg, say); err != nil {
		return err
	}
	if err := cfg.Save(); err != nil {
		return err
	}
	path, err := config.Path()
	if err != nil {
		return err
	}
	say("Config saved to %s", path)

	switch {
	case cfg.RemoteURL == "":
		say("Warning: no remote set, so nothing will sync. Add one with: lithos init --reconfigure")
	case noScheduler:
		say("Automatic sync not installed. Sync manually with: lithos sync")
	default:
		name, err := scheduler.Install(cfg.SyncIntervalMinutes)
		if errors.Is(err, scheduler.ErrUnavailable) {
			say("Warning: automatic sync not installed: %v. Sync manually with: lithos sync", err)
			break
		}
		if err != nil {
			return err
		}
		say("Syncing every %d min via %s", cfg.SyncIntervalMinutes, name)
	}
	say("Done. Open a folder inside %s as a vault in Obsidian.", cfg.VaultsDir)
	return nil
}

// ask prompts for each setting until it is valid, offering cfg's values as defaults.
func ask(cmd *cobra.Command, cfg *config.Config) error {
	in := bufio.NewReader(cmd.InOrStdin())
	prompt := func(label, def string, set func(string) error) error {
		for {
			if def != "" {
				cmd.Printf("%s [%s]: ", label, def)
			} else {
				cmd.Printf("%s: ", label)
			}
			line, err := in.ReadString('\n')
			if err != nil && (!errors.Is(err, io.EOF) || line == "") {
				return fmt.Errorf("setup cancelled: %w", err)
			}
			value := strings.TrimSpace(line)
			if value == "" {
				value = def
			}
			if err := set(value); err != nil {
				cmd.Printf("  %v\n", err)
				continue
			}
			return nil
		}
	}

	return firstError(
		func() error {
			return prompt("Vaults directory", cfg.VaultsDir, func(v string) (err error) {
				cfg.VaultsDir, err = config.ExpandPath(v)
				return err
			})
		},
		func() error {
			return prompt("Private vaults repo URL (e.g. git@github.com:you/vaults.git)", cfg.RemoteURL, func(v string) error {
				if v != "" {
					if err := config.ValidateRemote(v); err != nil {
						return err
					}
				}
				cfg.RemoteURL = v
				return nil
			})
		},
		func() error {
			return prompt("Branch", cfg.Branch, func(v string) error {
				cfg.Branch = v
				return config.ValidateBranch(v)
			})
		},
		func() error {
			return prompt("Sync interval in minutes", strconv.Itoa(cfg.SyncIntervalMinutes), func(v string) error {
				n, err := strconv.Atoi(v)
				if err != nil {
					return fmt.Errorf("%q is not a number", v)
				}
				cfg.SyncIntervalMinutes = n
				return config.ValidateInterval(n)
			})
		},
		cfg.Validate,
	)
}

func firstError(steps ...func() error) error {
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

// warnAuth points out setups that work in a terminal but fail in the background.
func warnAuth(remote string, say func(string, ...any)) {
	if strings.HasPrefix(remote, "https://") {
		say("Warning: background sync cannot ask for a password; an SSH URL is recommended")
		return
	}
	if strings.HasPrefix(remote, "file://") || filepath.IsAbs(remote) {
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	pubs, _ := filepath.Glob(filepath.Join(home, ".ssh", "*.pub"))
	if len(pubs) == 0 {
		say("Warning: no SSH key found in ~/.ssh. Create one with: ssh-keygen -t ed25519")
		say("  then add the .pub file to your Git host. Background sync fails without it.")
		return
	}
	for _, pub := range pubs {
		// Succeeds only for a private key that has no passphrase.
		if exec.Command("ssh-keygen", "-y", "-P", "", "-f", strings.TrimSuffix(pub, ".pub")).Run() == nil {
			return
		}
	}
	say("Warning: your SSH keys seem to need a passphrase; background sync works only if an SSH agent is reachable")
}
