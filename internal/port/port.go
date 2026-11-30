// Package port defines the boundaries between the domain/application layer and
// the platform. Interfaces are small and consumer-owned: the daemon declares
// what it needs, adapters implement it, and tests substitute fakes.
package port

import (
	"context"

	"github.com/Lime65/kuku-start/internal/core"
)

// Registration is one live global hotkey.
type Registration interface {
	// Close unregisters the hotkey. It is safe to call more than once.
	Close() error
}

// HotkeyRegistrar installs global hotkeys. On macOS the implementation must be
// used from the main thread (it installs a Carbon event handler on the
// application event target), while fire callbacks run on a worker goroutine.
type HotkeyRegistrar interface {
	Register(chord core.Chord, fire func()) (Registration, error)
	// Close releases every registration and stops background goroutines.
	Close() error
}

// Launcher starts or activates whatever a target points at.
type Launcher interface {
	Launch(ctx context.Context, target core.Target) error
}

// Store loads and persists configuration.
type Store interface {
	Path() string
	Load(ctx context.Context) (core.Config, error)
	Save(ctx context.Context, cfg core.Config) error
}

// Watcher reports file changes. Watch blocks until ctx is cancelled and must
// be run in its own goroutine.
type Watcher interface {
	Watch(ctx context.Context, changed func()) error
}

// App is one installed application discovered on disk.
type App struct {
	BundleID string
	Name     string
	Path     string
}

// Catalog enumerates installed applications, used by doctor and the TUI.
type Catalog interface {
	List(ctx context.Context) ([]App, error)
	// Find matches by exact bundle ID first, then by case-insensitive name.
	Find(ctx context.Context, query string) ([]App, error)
}

// Notifier plays optional feedback (a system sound) after a successful launch.
type Notifier interface {
	Play() error
}
