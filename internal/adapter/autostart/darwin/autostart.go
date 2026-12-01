//go:build darwin

// Package darwin implements port.Autostart with a user LaunchAgent.
package darwin

import (
	"context"

	"github.com/Lime65/kuku-start/internal/adapter/launchd"
	"github.com/Lime65/kuku-start/internal/port"
)

// Autostart manages the LaunchAgent plist at plistPath.
type Autostart struct{ plistPath string }

// New returns an Autostart for the given plist location.
func New(plistPath string) *Autostart { return &Autostart{plistPath: plistPath} }

// Install writes the plist and bootstraps the job.
func (a *Autostart) Install(ctx context.Context, spec port.AutostartSpec) error {
	return launchd.Install(ctx, launchd.Spec{
		Label:      spec.Label,
		Binary:     spec.Binary,
		ConfigPath: spec.ConfigPath,
		LogPath:    spec.LogPath,
	}, a.plistPath)
}

// Start is a no-op: bootstrap already launched the job.
func (a *Autostart) Start(context.Context, port.AutostartSpec) error { return nil }

// Uninstall stops the job and removes the plist.
func (a *Autostart) Uninstall(ctx context.Context, spec port.AutostartSpec) error {
	return launchd.Uninstall(ctx, spec.Label, a.plistPath)
}

// Status reports whether the job is loaded.
func (a *Autostart) Status(ctx context.Context, spec port.AutostartSpec) (bool, string) {
	return launchd.Status(ctx, spec.Label)
}

// Describe renders the plist without touching the system.
func (a *Autostart) Describe(spec port.AutostartSpec) (string, error) {
	data, err := launchd.Render(launchd.Spec{
		Label:      spec.Label,
		Binary:     spec.Binary,
		ConfigPath: spec.ConfigPath,
		LogPath:    spec.LogPath,
	})
	if err != nil {
		return "", err
	}
	return "# " + a.plistPath + "\n" + string(data), nil
}
