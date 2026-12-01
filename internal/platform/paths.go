// Package platform holds per-OS path conventions, the single-instance lock and
// the "put kuku on PATH" helper. Files are split by build tag; callers use one
// import path on every platform.
package platform

import (
	"os"
	"path/filepath"
)

const (
	appDirName = "kuku-start"
	// Label is the reverse-DNS identity of the tool (launchd job label on macOS).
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

// CommandResult reports how `kuku` was made available on PATH.
type CommandResult struct {
	Path    string
	Already bool
	Hint    string
	Skipped []string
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

// LockPath is the single-instance lock file (a named mutex name on Windows is
// derived separately; the file path is still reported for diagnostics).
func LockPath() (string, error) {
	dir, err := SupportDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "daemon.lock"), nil
}
