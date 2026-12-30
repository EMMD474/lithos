package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/EMMD474/lithos/internal/config"
	"github.com/EMMD474/lithos/internal/git"
	"github.com/EMMD474/lithos/internal/scheduler"
)

func main() {
	if err := newRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "lithos",
		Short:         "Sync Obsidian vaults across devices with Git",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetOut(os.Stdout) // cobra's Print helpers default to stderr
	root.AddCommand(newInitCmd(), newSyncCmd(), newSchedulerCmd())
	return root
}

func newSyncCmd() *cobra.Command {
	var verbose bool
	cmd := &cobra.Command{
		Use:   "sync",
		Short: "Sync now",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			return git.Sync(cfg, cmd.OutOrStdout(), verbose)
		},
	}
	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "print git output")
	return cmd
}

func newSchedulerCmd() *cobra.Command {
	parent := &cobra.Command{Use: "scheduler", Short: "Manage automatic background sync"}
	var interval int
	install := &cobra.Command{
		Use:   "install",
		Short: "Install or update the scheduler entry",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			if cmd.Flags().Changed("interval") {
				cfg.SyncIntervalMinutes = interval
				if err := cfg.Save(); err != nil {
					return err
				}
			}
			name, err := scheduler.Install(cfg.SyncIntervalMinutes)
			if err != nil {
				return err
			}
			cmd.Printf("Syncing every %d min via %s\n", cfg.SyncIntervalMinutes, name)
			return nil
		},
	}
	install.Flags().IntVar(&interval, "interval", 0, "minutes between syncs (also saved to the config)")
	remove := &cobra.Command{
		Use:   "remove",
		Short: "Remove the scheduler entry",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			removed, err := scheduler.Remove()
			if err != nil {
				return err
			}
			if removed {
				cmd.Println("Automatic sync removed")
			} else {
				cmd.Println("Automatic sync was not installed")
			}
			return nil
		},
	}
	parent.AddCommand(install, remove)
	return parent
}
