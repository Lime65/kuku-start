//go:build windows

package platform

import (
	"errors"

	"golang.org/x/sys/windows"
)

// ErrLocked means another kuku daemon already holds the instance mutex.
var ErrLocked = errors.New("another kuku daemon is already running")

const mutexName = `Local\kuku-start`

// Lock is a named mutex held for the daemon's lifetime.
type Lock struct {
	handle windows.Handle
	path   string
}

// AcquireLock takes the per-session mutex without blocking.
func AcquireLock(path string) (*Lock, error) {
	name, err := windows.UTF16PtrFromString(mutexName)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateMutex(nil, false, name)
	if err != nil {
		return nil, err
	}
	// CreateMutex succeeds when the mutex already exists; GetLastError tells
	// us whether we created it. This is the documented Windows idiom.
	if windows.GetLastError() == windows.ERROR_ALREADY_EXISTS {
		_ = windows.CloseHandle(handle)
		return nil, ErrLocked
	}
	return &Lock{handle: handle, path: path}, nil
}

// Release closes the mutex handle.
func (l *Lock) Release() error {
	if l == nil || l.handle == 0 {
		return nil
	}
	err := windows.CloseHandle(l.handle)
	l.handle = 0
	return err
}

// LockHeld reports whether the instance mutex is currently owned.
func LockHeld(string) bool {
	name, err := windows.UTF16PtrFromString(mutexName)
	if err != nil {
		return false
	}
	handle, err := windows.OpenMutex(windows.SYNCHRONIZE, false, name)
	if err != nil {
		return false
	}
	_ = windows.CloseHandle(handle)
	return true
}

// ReadPID has no portable meaning on Windows; the status command reports the
// live PID instead.
func ReadPID(string) int { return 0 }
