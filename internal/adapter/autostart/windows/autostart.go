//go:build windows

// Package windows implements port.Autostart with the per-user Run key.
package windows

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/Lime65/kuku-start/internal/platform"
	"github.com/Lime65/kuku-start/internal/port"
)

const runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`

// Autostart manages one value under HKCU\...\Run.
type Autostart struct{ valueName string }

// New returns an Autostart writing the given registry value.
func New(valueName string) *Autostart { return &Autostart{valueName: valueName} }

func (a *Autostart) command(spec port.AutostartSpec) string {
	// Windows paths cannot contain quotes, so plain quoting is enough. Do not
	// use %q: it escapes backslashes for Go syntax and produces a Run value
	// like "C:\\Users\\..." that Explorer cannot launch.
	return quoteArg(spec.Binary) + " run --config " + quoteArg(spec.ConfigPath)
}

func quoteArg(s string) string { return `"` + s + `"` }

// Install writes the Run value; no administrator rights are needed.
func (a *Autostart) Install(_ context.Context, spec port.AutostartSpec) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open Run key: %w", err)
	}
	defer func() { _ = key.Close() }()
	if err := key.SetStringValue(a.valueName, a.command(spec)); err != nil {
		return fmt.Errorf("write Run value: %w", err)
	}
	return nil
}

// Start launches the daemon in the background with its output appended to the
// configured log file. A Run key only takes effect at the next sign-in, so this
// is what makes `kuku install` usable immediately.
func (a *Autostart) Start(_ context.Context, spec port.AutostartSpec) error {
	if platform.LockHeld("") {
		return nil // already running
	}
	if err := os.MkdirAll(filepath.Dir(spec.LogPath), 0o700); err != nil {
		return fmt.Errorf("create log dir: %w", err)
	}
	//nolint:gosec // log path comes from this tool's own support directory
	logFile, err := os.OpenFile(spec.LogPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open log: %w", err)
	}
	defer func() { _ = logFile.Close() }()

	cmd := exec.Command(spec.Binary, "run", "--config", spec.ConfigPath)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP,
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start daemon: %w", err)
	}
	return cmd.Process.Release()
}

// Uninstall removes the Run value if present.
func (a *Autostart) Uninstall(_ context.Context, _ port.AutostartSpec) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("open Run key: %w", err)
	}
	defer func() { _ = key.Close() }()
	if err := key.DeleteValue(a.valueName); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("delete Run value: %w", err)
	}
	return nil
}

// Status reports whether the Run value exists.
func (a *Autostart) Status(_ context.Context, _ port.AutostartSpec) (bool, string) {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return false, "not loaded"
	}
	defer func() { _ = key.Close() }()
	value, _, err := key.GetStringValue(a.valueName)
	if err != nil {
		return false, "not loaded"
	}
	return true, "Run key: " + value
}

// Describe prints the registry entry instead of writing it.
func (a *Autostart) Describe(spec port.AutostartSpec) (string, error) {
	return fmt.Sprintf("HKCU\\%s\n%s = %s\n", runKeyPath, a.valueName, a.command(spec)), nil
}
