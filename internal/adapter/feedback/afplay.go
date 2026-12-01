//go:build darwin

// Package feedback plays the optional launch sound with afplay. No permission
// is involved and a failure is cosmetic, so callers only log it at debug level.
package feedback

import (
	"context"
	"os/exec"
	"time"
)

const (
	afplayPath = "/usr/bin/afplay"
	soundPath  = "/System/Library/Sounds/Pop.aiff"
)

// Player plays a short system sound.
type Player struct{}

// New returns a Player.
func New() *Player { return &Player{} }

// Play blocks for roughly 100ms with the system "Pop" sound.
func (p *Player) Play() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, afplayPath, soundPath).Run()
}
