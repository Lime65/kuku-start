//go:build !darwin && !windows

package platform

import (
	"os"
	"path/filepath"
)

// LogDir is $XDG_STATE_HOME/kuku-start on non-Apple Unix systems.
func LogDir() (string, error) {
	if dir, ok := homeOverride(); ok {
		return filepath.Join(dir, "logs"), nil
	}
	base := os.Getenv("XDG_STATE_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(base, appDirName), nil
}

// BinaryPath is <support dir>/bin/kuku.
func BinaryPath() (string, error) {
	dir, err := SupportDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "bin", "kuku"), nil
}

// SocketPath is the control socket next to the config.
func SocketPath() (string, error) {
	dir, err := SupportDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "run.sock"), nil
}
