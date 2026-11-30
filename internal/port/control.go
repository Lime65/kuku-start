package port

import (
	"context"
	"time"
)

// Status is a snapshot of a running daemon, returned over the control socket
// and rendered by `kuku status` / the TUI.
type Status struct {
	PID        int             `json:"pid"`
	Version    string          `json:"version"`
	ConfigPath string          `json:"config_path"`
	Paused     bool            `json:"paused"`
	StartedAt  time.Time       `json:"started_at"`
	UptimeSec  int64           `json:"uptime_seconds"`
	Bindings   []BindingStatus `json:"bindings"`
}

// BindingStatus describes one configured binding and whether macOS accepted it.
type BindingStatus struct {
	Hotkey     string `json:"hotkey"`
	Target     string `json:"target"`
	Registered bool   `json:"registered"`
	Error      string `json:"error,omitempty"`
}

// Controller is the daemon API exposed over the local control socket.
type Controller interface {
	Status(ctx context.Context) (Status, error)
	Reload(ctx context.Context) error
	SetPaused(ctx context.Context, paused bool) error
}
