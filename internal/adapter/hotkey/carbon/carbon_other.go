//go:build !darwin

package carbon

import (
	"log/slog"

	"github.com/Lime65/kuku-start/internal/core"
	"github.com/Lime65/kuku-start/internal/port"
)

// Registrar is a stub so the rest of the program (and its tests) build and run
// on non-macOS machines. Every operation reports ErrUnsupportedPlatform.
type Registrar struct{}

func New(*slog.Logger) (*Registrar, error) {
	return nil, core.ErrUnsupportedPlatform
}

func (r *Registrar) Register(core.Chord, func()) (port.Registration, error) {
	return nil, core.ErrUnsupportedPlatform
}

func (r *Registrar) Close() error { return nil }

func RunMainLoop() error { return core.ErrUnsupportedPlatform }
