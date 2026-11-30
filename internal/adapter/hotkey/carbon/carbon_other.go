//go:build !darwin

// Package carbon provides a non-macOS stub so the CLI and its tests build on
// other platforms; every hotkey operation reports ErrUnsupportedPlatform.
package carbon

import (
	"log/slog"

	"github.com/Lime65/kuku-start/internal/core"
	"github.com/Lime65/kuku-start/internal/port"
)

// Registrar is a stub that cannot register hotkeys.
type Registrar struct{}

// New always reports that global hotkeys are unsupported on this platform.
func New(*slog.Logger) (*Registrar, error) {
	return nil, core.ErrUnsupportedPlatform
}

// Register always reports that global hotkeys are unsupported.
func (r *Registrar) Register(core.Chord, func()) (port.Registration, error) {
	return nil, core.ErrUnsupportedPlatform
}

// Close is a no-op.
func (r *Registrar) Close() error { return nil }

// RunMainLoop always reports that global hotkeys are unsupported.
func RunMainLoop() error { return core.ErrUnsupportedPlatform }
