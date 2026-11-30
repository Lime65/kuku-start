// Package cli wires commands to adapters. It is the only layer that prints,
// parses flags, or exits the process.
package cli

import (
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/spf13/cobra"

	tomlstore "github.com/Lime65/kuku-start/internal/adapter/config/toml"
	platform "github.com/Lime65/kuku-start/internal/platform/darwin"
)

// Exit codes are part of the CLI contract (scripts depend on them).
const (
	exitOK             = 0
	exitError          = 1
	exitUsage          = 2
	exitAlreadyRunning = 3
	exitConflict       = 4
)

// ExitError carries a specific exit code without printing twice.
type ExitError struct {
	Code int
	Err  error
}

func (e *ExitError) Error() string {
	if e.Err == nil {
		return ""
	}
	return e.Err.Error()
}

func (e *ExitError) Unwrap() error { return e.Err }

var errSilent = errors.New("silent exit")

func failf(code int, format string, args ...any) error {
	return &ExitError{Code: code, Err: fmt.Errorf(format, args...)}
}

var (
	flagConfig  string
	flagVerbose bool
)

// Execute runs the CLI and returns the process exit code.
func Execute() int {
	root := newRootCmd()
	if err := root.Execute(); err != nil {
		code := exitError
		var ee *ExitError
		if errors.As(err, &ee) {
			code = ee.Code
		}
		if !errors.Is(err, errSilent) && err.Error() != "" {
			fmt.Fprintf(os.Stderr, "kuku: %v\n", err)
		}
		return code
	}
	return exitOK
}

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "kuku",
		Short:         "Global hotkeys that launch macOS applications",
		Long:          "kuku turns modifier chords into application launchers.\nIt runs as a background agent, is configured with TOML, and needs no GUI or privacy permissions.",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().StringVar(&flagConfig, "config", "", "config file (default: ~/Library/Application Support/kuku-start/config.toml)")
	root.PersistentFlags().BoolVarP(&flagVerbose, "verbose", "v", false, "enable debug logging")

	root.AddCommand(
		newVersionCmd(),
		newInitCmd(),
		newValidateCmd(),
		newListCmd(),
		newAddCmd(),
		newRemoveCmd(),
		newRunCmd(),
		newStatusCmd(),
		newReloadCmd(),
		newPauseCmd(false),
		newPauseCmd(true),
		newTUICmd(),
		newDoctorCmd(),
		newInstallCmd(),
		newUninstallCmd(),
	)
	return root
}

func resolveConfigPath() (string, error) {
	if flagConfig != "" {
		return flagConfig, nil
	}
	return platform.ConfigPath()
}

func newStore() (*tomlstore.Store, string, error) {
	path, err := resolveConfigPath()
	if err != nil {
		return nil, "", err
	}
	return tomlstore.NewStore(path), path, nil
}

func newLogger() *slog.Logger {
	level := slog.LevelInfo
	if flagVerbose {
		level = slog.LevelDebug
	}
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
}
