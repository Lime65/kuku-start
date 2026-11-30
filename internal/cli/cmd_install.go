package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/Lime65/kuku-start/internal/adapter/launchd"
	platform "github.com/Lime65/kuku-start/internal/platform/darwin"
)

func newInstallCmd() *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Install and start the per-user LaunchAgent",
		Long: "Copies the kuku binary into ~/Library/Application Support/kuku-start/bin, writes a " +
			"LaunchAgent and boots it. The agent keeps the daemon alive across logins.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			out := cmd.OutOrStdout()

			store, cfgPath, err := newStore()
			if err != nil {
				return failf(exitError, "%v", err)
			}
			cfg, err := store.Load(ctx)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					return failf(exitUsage, "no config at %s; run `kuku init` first", cfgPath)
				}
				return failf(exitUsage, "%v", err)
			}
			if len(cfg.Bindings) == 0 {
				fmt.Fprintln(cmd.ErrOrStderr(), "warning: config has no bindings yet")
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
			plistPath, err := platform.PlistPath()
			if err != nil {
				return failf(exitError, "%v", err)
			}
			spec := launchd.Spec{
				Label:      platform.Label,
				Binary:     binPath,
				ConfigPath: cfgPath,
				LogPath:    logPath,
			}
			plist, err := launchd.Render(spec)
			if err != nil {
				return failf(exitError, "%v", err)
			}
			if dryRun {
				fmt.Fprintf(out, "# %s\n%s", plistPath, plist)
				return nil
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

			if err := launchd.Install(ctx, spec, plistPath); err != nil {
				return failf(exitError, "%v", err)
			}
			fmt.Fprintf(out, "installed LaunchAgent %s\n", platform.Label)
			fmt.Fprintf(out, "  binary: %s\n  config: %s\n  log:    %s\n", binPath, cfgPath, logPath)
			fmt.Fprintf(out, "  status: launchctl print %s\n", "gui/$UID/"+platform.Label)
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print the plist instead of installing")
	return cmd
}

func newUninstallCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "uninstall",
		Short: "Stop and remove the LaunchAgent",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			plistPath, err := platform.PlistPath()
			if err != nil {
				return failf(exitError, "%v", err)
			}
			if err := launchd.Uninstall(cmd.Context(), platform.Label, plistPath); err != nil {
				return failf(exitError, "%v", err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "removed LaunchAgent %s\n", platform.Label)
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
