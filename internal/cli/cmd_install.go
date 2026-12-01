package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/Lime65/kuku-start/internal/core"
	"github.com/Lime65/kuku-start/internal/platform"
	"github.com/Lime65/kuku-start/internal/port"
)

func newInstallCmd() *cobra.Command {
	var (
		dryRun bool
		noLink bool
	)
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Set up config, autostart and the kuku command",
		Long: "One-shot setup: creates a default config when missing, copies the kuku binary into the " +
			"per-user support directory, registers it to start at login, and adds `kuku` to PATH. " +
			"Existing configs are never overwritten.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			out := cmd.OutOrStdout()

			store, cfgPath, err := newStore()
			if err != nil {
				return failf(exitError, "%v", err)
			}
			binPath, err := platform.BinaryPath()
			if err != nil {
				return failf(exitError, "%v", err)
			}
			logDir, err := platform.LogDir()
			if err != nil {
				return failf(exitError, "%v", err)
			}
			logPath := filepath.Join(logDir, "daemon.log")

			autostart, err := newAutostart()
			if err != nil {
				return failf(exitError, "%v", err)
			}
			spec := port.AutostartSpec{
				Label:      platform.Label,
				Binary:     binPath,
				ConfigPath: cfgPath,
				LogPath:    logPath,
			}

			if dryRun {
				text, err := autostart.Describe(spec)
				if err != nil {
					return failf(exitError, "%v", err)
				}
				fmt.Fprint(out, text)
				return nil
			}

			cfg, err := store.Load(ctx)
			switch {
			case errors.Is(err, os.ErrNotExist):
				cfg = core.Config{Version: core.CurrentVersion, Options: core.DefaultOptions()}
				if saveErr := store.Save(ctx, cfg); saveErr != nil {
					return failf(exitError, "create config: %v", saveErr)
				}
				fmt.Fprintf(out, "created %s\n", cfgPath)
			case err != nil:
				return failf(exitUsage, "%v", err)
			}
			if len(cfg.Bindings) == 0 {
				fmt.Fprintln(cmd.ErrOrStderr(), "note: no bindings yet; add one with `kuku tui` or `kuku add`")
			}

			exe, err := os.Executable()
			if err != nil {
				return failf(exitError, "locate executable: %v", err)
			}
			if !sameFile(exe, binPath) {
				if err := copyFile(exe, binPath, 0o755); err != nil {
					return failf(exitError, "install binary: %v", err)
				}
			}

			if err := autostart.Install(ctx, spec); err != nil {
				return failf(exitError, "%v", err)
			}
			if err := autostart.Start(ctx, spec); err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: autostart configured but the daemon did not start: %v\n", err)
			}
			fmt.Fprintln(out, "installed autostart")
			fmt.Fprintf(out, "  binary: %s\n  config: %s\n  log:    %s\n", binPath, cfgPath, logPath)

			if noLink {
				return nil
			}
			res, linkErr := platform.EnsureCommand(binPath)
			if linkErr != nil {
				fmt.Fprintf(out, "  command: could not add kuku to PATH: %v\n", linkErr)
				return nil
			}
			switch {
			case res.Path != "" && res.Already:
				fmt.Fprintf(out, "  command: %s (already linked)\n", res.Path)
			case res.Path != "":
				fmt.Fprintf(out, "  command: %s\n", res.Path)
			case res.Hint != "":
				fmt.Fprintf(out, "  command: not on PATH; run:\n    %s\n", res.Hint)
			}
			if flagVerbose {
				for _, skipped := range res.Skipped {
					fmt.Fprintf(out, "  skipped: %s\n", skipped)
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print the autostart definition instead of installing")
	cmd.Flags().BoolVar(&noLink, "no-link", false, "do not add kuku to PATH")
	return cmd
}

func newUninstallCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "uninstall",
		Short: "Stop and remove autostart",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			autostart, err := newAutostart()
			if err != nil {
				return failf(exitError, "%v", err)
			}
			binPath, _ := platform.BinaryPath()
			spec := port.AutostartSpec{Label: platform.Label, Binary: binPath}
			if err := autostart.Uninstall(cmd.Context(), spec); err != nil {
				return failf(exitError, "%v", err)
			}
			fmt.Fprintln(out, "removed autostart")
			for _, removed := range platform.RemoveCommand(binPath) {
				fmt.Fprintf(out, "removed command %s\n", removed)
			}
			return nil
		},
	}
}

func sameFile(a, b string) bool {
	ai, err := os.Stat(a)
	if err != nil {
		return false
	}
	bi, err := os.Stat(b)
	if err != nil {
		return false
	}
	return os.SameFile(ai, bi)
}

func copyFile(src, dst string, perm os.FileMode) error {
	//nolint:gosec // src is the path of the running executable
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	dir := filepath.Dir(dst)
	//nolint:gosec // the installed binary's directory is world-readable by convention
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".kuku-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}()
	if err := tmp.Chmod(perm); err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, dst)
}
