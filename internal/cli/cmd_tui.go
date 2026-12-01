package cli

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/Lime65/kuku-start/internal/adapter/control"
	"github.com/Lime65/kuku-start/internal/adapter/tui"
	"github.com/Lime65/kuku-start/internal/platform"
	"github.com/Lime65/kuku-start/internal/port"
)

func newTUICmd() *cobra.Command {
	return &cobra.Command{
		Use:   "tui",
		Short: "Edit bindings in a terminal UI",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			store, _, err := newStore()
			if err != nil {
				return failf(exitError, "%v", err)
			}

			var loadStatus func(context.Context) (port.Status, error)
			var reloadDaemon func(context.Context) error
			var running func() bool
			if control.Available() {
				sock, sockErr := platform.SocketPath()
				if sockErr != nil {
					sock = ""
				}
				if sock != "" {
					loadStatus = func(ctx context.Context) (port.Status, error) {
						return control.Status(ctx, sock)
					}
					reloadDaemon = func(ctx context.Context) error {
						return control.Reload(ctx, sock)
					}
				}
			} else if lockPath, lockErr := platform.LockPath(); lockErr == nil {
				// No control channel (Windows), but the instance lock still
				// tells the TUI whether the daemon is alive.
				running = func() bool { return platform.LockHeld(lockPath) }
			}

			if err := tui.Run(cmd.Context(), tui.Deps{
				Store:        store,
				LoadStatus:   loadStatus,
				ReloadDaemon: reloadDaemon,
				Running:      running,
			}); err != nil {
				return failf(exitError, "%v", err)
			}
			return nil
		},
	}
}
