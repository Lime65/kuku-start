package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/Lime65/kuku-start/internal/adapter/launchd"
	"github.com/Lime65/kuku-start/internal/core"
	platform "github.com/Lime65/kuku-start/internal/platform/darwin"
)

func newInstallCmd() *cobra.Command {
	var (
		dryRun bool
		noLink bool
	)
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Set up config, autostart and the kuku command",
		Long: "One-shot setup: creates a default config when missing, copies the kuku binary into " +
			"~/Library/Application Support/kuku-start/bin, installs the LaunchAgent, and links " +
			"`kuku` into a writable PATH directory. Existing configs are never overwritten.",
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

			if err := launchd.Install(ctx, spec, plistPath); err != nil {
				return failf(exitError, "%v", err)
			}
			fmt.Fprintf(out, "installed LaunchAgent %s\n", platform.Label)
			fmt.Fprintf(out, "  binary: %s\n  config: %s\n  log:    %s\n", binPath, cfgPath, logPath)

			if !noLink {
				home, _ := os.UserHomeDir()
				res, linkErr := platform.LinkBinary(binPath, os.Getenv("PATH"), platform.LinkCandidates(home))
				if linkErr != nil {
					fmt.Fprintf(out, "  command: could not add kuku to PATH: %v\n", linkErr)
				} else {
					switch {
					case res.Linked != "" && res.Existed:
						fmt.Fprintf(out, "  command: %s (already linked)\n", res.Linked)
					case res.Linked != "":
						fmt.Fprintf(out, "  command: %s\n", res.Linked)
					default:
						fmt.Fprintf(out, "  command: not on PATH; run:\n    sudo ln -sf %q /usr/local/bin/kuku\n", binPath)
					}
					if flagVerbose {
						for _, skipped := range res.Skipped {
							fmt.Fprintf(out, "  skipped: %s\n", skipped)
						}
					}
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print the plist instead of installing")
	cmd.Flags().BoolVar(&noLink, "no-link", false, "do not add kuku to PATH")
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
			binPath, _ := platform.BinaryPath()
			home, _ := os.UserHomeDir()
			removed := platform.RemoveLink(binPath, platform.LinkCandidates(home))
			fmt.Fprintf(cmd.OutOrStdout(), "removed LaunchAgent %s\n", platform.Label)
			for _, link := range removed {
				fmt.Fprintf(cmd.OutOrStdout(), "removed command %s\n", link)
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
