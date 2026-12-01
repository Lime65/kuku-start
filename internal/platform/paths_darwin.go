//go:build darwin

package platform

import (
	"os"
	"path/filepath"
)

// LogDir is ~/Library/Logs/kuku-start, the conventional place for user logs.
// With $KUKU_HOME it becomes $KUKU_HOME/logs.
func LogDir() (string, error) {
	if dir, ok := homeOverride(); ok {
		return filepath.Join(dir, "logs"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "Logs", appDirName), nil
}

// BinaryPath is where `kuku install` copies the executable so the LaunchAgent
// does not depend on the directory the user happened to build in.
func BinaryPath() (string, error) {
	dir, err := SupportDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "bin", "kuku"), nil
}

// PlistPath is the user LaunchAgent definition. With $KUKU_HOME it lives under
// $KUKU_HOME/LaunchAgents, which keeps tests out of the real login items.
func PlistPath() (string, error) {
	if dir, ok := homeOverride(); ok {
		return filepath.Join(dir, "LaunchAgents", Label+".plist"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", Label+".plist"), nil
}

// SocketPath is the Unix domain socket used by the control channel.
func SocketPath() (string, error) {
	dir, err := SupportDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "run.sock"), nil
}
