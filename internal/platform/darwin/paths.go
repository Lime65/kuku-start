// Package darwin holds macOS-specific path conventions and the single-instance
// lock. It is deliberately tiny and has no business logic.
package darwin

import (
	"os"
	"path/filepath"
)

const (
	appDirName = "kuku-start"
	// Label is the launchd job label and the reverse-DNS identity of the tool.
	Label = "com.lime65.kuku-start"
)

// homeOverride lets tests (and users who want a self-contained install) keep
// all state under $KUKU_HOME instead of the usual Library directories.
func homeOverride() (string, bool) {
	v := os.Getenv("KUKU_HOME")
	return v, v != ""
}

// SupportDir is ~/Library/Application Support/kuku-start, or $KUKU_HOME.
func SupportDir() (string, error) {
	if dir, ok := homeOverride(); ok {
		return dir, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, appDirName), nil
}

// ConfigPath is $KUKU_CONFIG when set, otherwise the default location.
func ConfigPath() (string, error) {
	if p := os.Getenv("KUKU_CONFIG"); p != "" {
		return p, nil
	}
	dir, err := SupportDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.toml"), nil
}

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

// LockPath is the single-instance lock file.
func LockPath() (string, error) {
	dir, err := SupportDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "daemon.lock"), nil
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

// SocketPath is the Unix domain socket used by `kuku status`, `kuku reload` and
// the TUI. It lives beside the lock file and is chmod 0600.
func SocketPath() (string, error) {
	dir, err := SupportDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "run.sock"), nil
}
