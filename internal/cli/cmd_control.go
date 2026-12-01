package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/Lime65/kuku-start/internal/adapter/control"
	"github.com/Lime65/kuku-start/internal/platform"
)

func daemonSocket() (string, error) {
	return platform.SocketPath()
}

func newStatusCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show the running daemon and binding state",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !control.Available() {
				return failf(exitError, "control channel is not available on this platform yet")
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), 3*time.Second)
			defer cancel()

			sock, err := daemonSocket()
			if err != nil {
				return failf(exitError, "%v", err)
			}
			st, err := control.Status(ctx, sock)
			if err != nil {
				return failf(exitError, "%v", err)
			}

			out := cmd.OutOrStdout()
			if asJSON {
				enc := json.NewEncoder(out)
				enc.SetIndent("", "  ")
				return enc.Encode(st)
			}

			fmt.Fprintf(out, "kuku %s  pid %d  up %s",
				st.Version, st.PID, (time.Duration(st.UptimeSec) * time.Second).Round(time.Second))
			if st.Paused {
				fmt.Fprint(out, "  [paused]")
			}
			fmt.Fprintf(out, "\nconfig: %s\n\n", st.ConfigPath)

			tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "HOTKEY\tTARGET\tSTATUS")
			for _, b := range st.Bindings {
				state := "ok"
				if !b.Registered {
					state = "FAILED: " + b.Error
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\n", b.Hotkey, b.Target, state)
			}
			if err := tw.Flush(); err != nil {
				return failf(exitError, "%v", err)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable output")
	return cmd
}

func newReloadCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "reload",
		Short: "Ask the running daemon to re-read the config",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !control.Available() {
				return failf(exitError, "control channel is not available on this platform yet")
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), 3*time.Second)
			defer cancel()
			sock, err := daemonSocket()
			if err != nil {
				return failf(exitError, "%v", err)
			}
			if err := control.Reload(ctx, sock); err != nil {
				return failf(exitError, "%v", err)
			}
			fmt.Fprintln(cmd.OutOrStdout(), "reloaded")
			return nil
		},
	}
}

func newPauseCmd(resume bool) *cobra.Command {
	name := "pause"
	short := "Ignore hotkey presses until `kuku resume`"
	if resume {
		name = "resume"
		short = "Resume hotkey dispatch after a pause"
	}
	return &cobra.Command{
		Use:   name,
		Short: short,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !control.Available() {
				return failf(exitError, "control channel is not available on this platform yet")
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), 3*time.Second)
			defer cancel()
			sock, err := daemonSocket()
			if err != nil {
				return failf(exitError, "%v", err)
			}
			if err := control.SetPaused(ctx, sock, !resume); err != nil {
				return failf(exitError, "%v", err)
			}
			state := "paused"
			if resume {
				state = "resumed"
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s\n", strings.TrimSpace(state))
			return nil
		},
	}
}
