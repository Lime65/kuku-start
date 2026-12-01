//go:build windows

package control

// Available reports whether the control channel is implemented on this OS.
// The Unix-socket transport does not exist on Windows; named pipes are future
// work, so the daemon simply runs without a control socket there.
func Available() bool { return false }
