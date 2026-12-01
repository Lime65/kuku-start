//go:build !windows

package control

// Available reports whether the control channel is implemented on this OS.
func Available() bool { return true }
