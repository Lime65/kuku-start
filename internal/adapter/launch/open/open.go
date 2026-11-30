// Package open launches applications through LaunchServices by invoking
// /usr/bin/open. Using open (instead of NSWorkspace bindings) keeps the binary
// free of Objective-C and gives "activate if running, launch otherwise" for
// free.
package open

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/Lime65/kuku-start/internal/core"
)

// openPath is absolute on purpose: launchd starts the daemon with a minimal
// PATH, and this removes any dependence on it.
const openPath = "/usr/bin/open"

// Runner executes a command. It exists so tests can assert the exact argv
// without launching anything.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) (stdout, stderr []byte, err error)
}

// ExecRunner runs real processes.
type ExecRunner struct{}

// Run implements Runner.
func (ExecRunner) Run(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return []byte(stdout.String()), []byte(stderr.String()), err
}

// Error describes a failed launch with the child's stderr attached, which is
// usually the only actionable information ("Unable to find application named
// ...").
type Error struct {
	Target core.Target
	Stderr string
	Err    error
}

func (e *Error) Error() string {
	msg := fmt.Sprintf("launch %s: %v", e.Target.String(), e.Err)
	if e.Stderr != "" {
		msg += ": " + e.Stderr
	}
	return msg
}

func (e *Error) Unwrap() error { return e.Err }

// Launcher starts applications. The context controls the timeout; the daemon
// passes a deadline derived from options.launch_timeout.
type Launcher struct {
	runner     Runner
	retryDelay time.Duration
}

// New returns a launcher using real processes and a short retry delay.
func New() *Launcher {
	return &Launcher{runner: ExecRunner{}, retryDelay: 400 * time.Millisecond}
}

// NewWithRunner is the seam used by tests.
func NewWithRunner(r Runner, retryDelay time.Duration) *Launcher {
	return &Launcher{runner: r, retryDelay: retryDelay}
}

// Launch opens the target. A single retry covers the login race where
// LaunchServices is not ready yet when the daemon starts.
func (l *Launcher) Launch(ctx context.Context, target core.Target) error {
	args, err := argsFor(target)
	if err != nil {
		return err
	}

	_, stderr, err := l.runner.Run(ctx, openPath, args...)
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return &Error{Target: target, Stderr: strings.TrimSpace(string(stderr)), Err: ctx.Err()}
	}

	select {
	case <-ctx.Done():
		return &Error{Target: target, Stderr: strings.TrimSpace(string(stderr)), Err: ctx.Err()}
	case <-time.After(l.retryDelay):
	}

	_, stderr, err = l.runner.Run(ctx, openPath, args...)
	if err == nil {
		return nil
	}
	return &Error{Target: target, Stderr: strings.TrimSpace(string(stderr)), Err: err}
}

func argsFor(t core.Target) ([]string, error) {
	var args []string
	switch t.Kind {
	case core.TargetAppBundle:
		args = []string{"-b", t.Value}
	case core.TargetAppPath:
		args = []string{"-a", t.Value}
	case core.TargetURL:
		return []string{t.Value}, nil
	default:
		return nil, fmt.Errorf("unsupported target kind %d", t.Kind)
	}
	if len(t.Args) > 0 {
		// Everything after --args is passed to the application.
		args = append(args, "--args")
		args = append(args, t.Args...)
	}
	return args, nil
}
