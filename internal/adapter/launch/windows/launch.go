//go:build windows

// Package windows launches applications with ShellExecuteW, which handles
// .exe files, .lnk shortcuts and URLs through the shell.
//
//nolint:gosec // FFI boundary: ShellExecuteW requires unsafe pointers.
package windows

import (
	"context"
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/Lime65/kuku-start/internal/core"
)

const swShownormal = 1

var (
	shell32           = windows.NewLazySystemDLL("shell32.dll")
	procShellExecuteW = shell32.NewProc("ShellExecuteW")
)

// Launcher starts or activates a target.
type Launcher struct{}

// New returns a launcher.
func New() *Launcher { return &Launcher{} }

// Launch opens the target. Bundle identifiers are macOS-only; Windows users
// point at an .exe or .lnk instead.
func (l *Launcher) Launch(ctx context.Context, t core.Target) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	switch t.Kind {
	case core.TargetAppBundle:
		return fmt.Errorf("bundle identifiers are not supported on Windows; use --path with an .exe or .lnk")
	case core.TargetAppPath:
		return shellExecute(t.Value, quoteArgs(t.Args))
	case core.TargetURL:
		return shellExecute(t.Value, "")
	default:
		return fmt.Errorf("unsupported target kind %d", t.Kind)
	}
}

func shellExecute(file, params string) error {
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	filePtr, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	var paramsPtr *uint16
	if params != "" {
		paramsPtr, err = windows.UTF16PtrFromString(params)
		if err != nil {
			return err
		}
	}
	ret, _, callErr := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(filePtr)),
		uintptr(unsafe.Pointer(paramsPtr)),
		0,
		swShownormal,
	)
	if ret <= 32 {
		return fmt.Errorf("ShellExecute(%s) failed with code %d: %v", file, ret, callErr)
	}
	return nil
}

func quoteArgs(args []string) string {
	quoted := make([]string, 0, len(args))
	for _, arg := range args {
		if arg == "" || strings.ContainsAny(arg, " \t\"") {
			quoted = append(quoted, `"`+strings.ReplaceAll(arg, `"`, `\"`)+`"`)
			continue
		}
		quoted = append(quoted, arg)
	}
	return strings.Join(quoted, " ")
}
