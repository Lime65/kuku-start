package cli

import (
	"fmt"
	"os"
	"runtime"

	"github.com/spf13/cobra"

	"github.com/Lime65/kuku-start/internal/core"
	"github.com/Lime65/kuku-start/internal/version"
)

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			fmt.Fprintln(cmd.OutOrStdout(), version.String())
			return nil
		},
	}
}

func newInitCmd() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Create a default configuration file",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			store, path, err := newStore()
			if err != nil {
				return failf(exitError, "%v", err)
			}
			if _, err := os.Stat(path); err == nil && !force {
				return failf(exitUsage, "%s already exists (use --force to overwrite)", path)
			}
			cfg := core.Config{Version: core.CurrentVersion, Options: core.DefaultOptions()}
			if err := store.Save(ctx, cfg); err != nil {
				return failf(exitError, "%v", err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "created %s\n", path)
			if runtime.GOOS == "windows" {
				fmt.Fprintln(cmd.OutOrStdout(), `next: kuku add ctrl+shift+o --path "C:\Path\App.exe"`)
			} else {
				fmt.Fprintln(cmd.OutOrStdout(), "next: kuku add cmd+shift+o --app com.apple.Safari")
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "overwrite an existing config")
	return cmd
}
