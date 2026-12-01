//go:build windows

// Package windows implements port.Autostart with the per-user Run key.
package windows

import (
	"context"
	"errors"
	"fmt"

	"golang.org/x/sys/windows/registry"

	"github.com/Lime65/kuku-start/internal/port"
)

const runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`

// Autostart manages one value under HKCU\...\Run.
type Autostart struct{ valueName string }

// New returns an Autostart writing the given registry value.
func New(valueName string) *Autostart { return &Autostart{valueName: valueName} }

func (a *Autostart) command(spec port.AutostartSpec) string {
	return fmt.Sprintf("%q run --config %q", spec.Binary, spec.ConfigPath)
}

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
