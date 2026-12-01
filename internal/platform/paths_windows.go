//go:build windows

package platform

import (
	"os"
	"path/filepath"
)

// LogDir is %LOCALAPPDATA%\kuku-start\logs.
func LogDir() (string, error) {
	if dir, ok := homeOverride(); ok {
		return filepath.Join(dir, "logs"), nil
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, appDirName, "logs"), nil
}

// BinaryPath is %LOCALAPPDATA%\kuku-start\bin\kuku.exe.
func BinaryPath() (string, error) {
	dir, err := SupportDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "bin", "kuku.exe"), nil
}

// SocketPath reports the named pipe the control channel will use once it is
// implemented on Windows. Until then control.Available reports false.
func SocketPath() (string, error) {
	return `\\.\pipe\kuku-start`, nil
}
