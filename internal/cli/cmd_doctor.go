package cli

import (
	"context"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	catalogdarwin "github.com/Lime65/kuku-start/internal/adapter/catalog/darwin"
	"github.com/Lime65/kuku-start/internal/adapter/hotkey/carbon"
	"github.com/Lime65/kuku-start/internal/adapter/launchd"
	"github.com/Lime65/kuku-start/internal/app"
	platform "github.com/Lime65/kuku-start/internal/platform/darwin"
	"github.com/Lime65/kuku-start/internal/port"
)

func newDoctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Diagnose config, session, launchd and hotkey problems",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			store, path, err := newStore()
			if err != nil {
				return failf(exitError, "%v", err)
			}

			var registrar port.HotkeyRegistrar
			if reg, regErr := carbon.New(newLogger()); regErr == nil {
				registrar = reg
				defer func() { _ = reg.Close() }()
			}

			lockPath, _ := platform.LockPath()
			running := lockPath != "" && platform.LockHeld(lockPath)

			checks := app.Diagnose(ctx, app.DoctorDeps{
				Store:         store,
				Catalog:       catalogdarwin.New(),
				Registrar:     registrar,
				DaemonRunning: running,
				Launchd: func(ctx context.Context) (bool, string) {
					return launchd.Status(ctx, platform.Label)
				},
				LookupEnv: os.Getenv,
			})

			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintf(tw, "STATUS\tCHECK\tDETAIL\n")
			failed := false
			for _, c := range checks {
				if c.Status == app.CheckFail {
					failed = true
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\n", strings.ToUpper(string(c.Status)), c.Name, c.Detail)
			}
			if err := tw.Flush(); err != nil {
				return failf(exitError, "%v", err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "\nconfig: %s\n", path)
			if failed {
				return &ExitError{Code: exitError, Err: errSilent}
			}
			return nil
		},
	}
}
