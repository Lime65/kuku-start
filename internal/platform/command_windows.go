//go:build windows

//nolint:gosec // FFI boundary: SendMessageTimeoutW requires an unsafe pointer.
package platform

import (
	"fmt"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const envKeyPath = `Environment`

var (
	user32                 = windows.NewLazySystemDLL("user32.dll")
	procSendMessageTimeout = user32.NewProc("SendMessageTimeoutW")
)

// EnsureCommand adds the binary's directory to the per-user PATH. Unlike macOS
// there is no symlink: Windows resolves `kuku` to `kuku.exe` through PATH.
func EnsureCommand(binary string) (CommandResult, error) {
	dir := filepath.Dir(binary)
	current, err := readUserPath()
	if err != nil {
		return CommandResult{}, err
	}
	for _, entry := range strings.Split(current, ";") {
		if entry != "" && strings.EqualFold(filepath.Clean(entry), filepath.Clean(dir)) {
			return CommandResult{Path: binary, Already: true}, nil
		}
	}
	updated := dir
	if strings.TrimSpace(current) != "" {
		updated = strings.TrimRight(current, ";") + ";" + dir
	}
	if err := writeUserPath(updated); err != nil {
		return CommandResult{}, err
	}
	broadcastEnvironmentChange()
	return CommandResult{Path: binary}, nil
}

// RemoveCommand removes the binary's directory from the per-user PATH.
func RemoveCommand(binary string) []string {
	dir := filepath.Dir(binary)
	current, err := readUserPath()
	if err != nil {
		return nil
	}
	var kept []string
	removed := false
	for _, entry := range strings.Split(current, ";") {
		if entry == "" {
			continue
		}
		if strings.EqualFold(filepath.Clean(entry), filepath.Clean(dir)) {
			removed = true
			continue
		}
		kept = append(kept, entry)
	}
	if !removed {
		return nil
	}
	if err := writeUserPath(strings.Join(kept, ";")); err != nil {
		return nil
	}
	broadcastEnvironmentChange()
	return []string{dir}
}

func readUserPath() (string, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, envKeyPath, registry.QUERY_VALUE)
	if err != nil {
		if err == registry.ErrNotExist {
			return "", nil
		}
		return "", fmt.Errorf("open user environment: %w", err)
	}
	defer func() { _ = key.Close() }()
	value, _, err := key.GetStringValue("Path")
	if err != nil {
		if err == registry.ErrNotExist {
			return "", nil
		}
		return "", fmt.Errorf("read user PATH: %w", err)
	}
	return value, nil
}

func writeUserPath(value string) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, envKeyPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open user environment: %w", err)
	}
	defer func() { _ = key.Close() }()
	if err := key.SetExpandStringValue("Path", value); err != nil {
		return fmt.Errorf("write user PATH: %w", err)
	}
	return nil
}

// broadcastEnvironmentChange tells Explorer to reload the environment so newly
// launched terminals see the updated PATH.
func broadcastEnvironmentChange() {
	env, err := windows.UTF16PtrFromString("Environment")
	if err != nil {
		return
	}
	const (
		hwndBroadcast   = 0xFFFF
		wmSettingChange = 0x001A
		smtoAbortIfHung = 0x0002
	)
	var result uintptr
	_, _, _ = procSendMessageTimeout.Call(
		hwndBroadcast, wmSettingChange, 0,
		uintptr(unsafe.Pointer(env)), smtoAbortIfHung, 5000,
		uintptr(unsafe.Pointer(&result)),
	)
}
