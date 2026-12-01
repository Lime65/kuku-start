//go:build !darwin

// Package feedback is a no-op on platforms without afplay.
package feedback

// Player is a silent no-op on platforms without afplay.
type Player struct{}

// New returns a silent player.
func New() *Player { return &Player{} }

// Play does nothing.
func (p *Player) Play() error { return nil }
