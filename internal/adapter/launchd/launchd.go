// Package launchd renders and controls the per-user LaunchAgent that keeps the
// daemon alive across logins.
package launchd

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Spec is everything the plist needs. Paths must be absolute: launchd does not
// expand ~ and starts jobs with a minimal environment.
type Spec struct {
	Label      string
	Binary     string
	ConfigPath string
	LogPath    string
}

// Render produces the plist. It is deterministic so it can be golden-tested.
func Render(spec Spec) ([]byte, error) {
	if spec.Label == "" || spec.Binary == "" || spec.ConfigPath == "" || spec.LogPath == "" {
		return nil, errors.New("launchd: incomplete spec")
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>`)
	b.WriteString(esc(spec.Label))
	b.WriteString(`</string>
	<key>ProgramArguments</key>
	<array>
		<string>`)
	b.WriteString(esc(spec.Binary))
	b.WriteString(`</string>
		<string>run</string>
		<string>--config</string>
		<string>`)
	b.WriteString(esc(spec.ConfigPath))
	b.WriteString(`</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<dict>
		<key>SuccessfulExit</key>
		<false/>
	</dict>
	<key>ProcessType</key>
	<string>Interactive</string>
	<key>ThrottleInterval</key>
	<integer>5</integer>
	<key>StandardOutPath</key>
	<string>`)
	b.WriteString(esc(spec.LogPath))
	b.WriteString(`</string>
	<key>StandardErrorPath</key>
	<string>`)
	b.WriteString(esc(spec.LogPath))
	b.WriteString(`</string>
	<key>EnvironmentVariables</key>
	<dict>
		<key>PATH</key>
		<string>/usr/bin:/bin:/usr/sbin:/sbin</string>
	</dict>
</dict>
</plist>
`)
	return []byte(b.String()), nil
}

func esc(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// installRunner is a test seam for launchctl calls.
var runCommand = func(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	return out, err
}

func domain() string { return fmt.Sprintf("gui/%d", os.Getuid()) }

// Install writes the plist, then reloads the job: bootout (tolerating "not
// loaded") followed by bootstrap, which is the modern replacement for
// load/unload.
func Install(ctx context.Context, spec Spec, plistPath string) error {
	data, err := Render(spec)
	if err != nil {
		return err
	}
	//nolint:gosec // ~/Library/LaunchAgents is world-readable by convention
	if err := os.MkdirAll(filepath.Dir(plistPath), 0o755); err != nil {
		return fmt.Errorf("create LaunchAgents dir: %w", err)
	}
	//nolint:gosec // log directories are world-readable by convention
	if err := os.MkdirAll(filepath.Dir(spec.LogPath), 0o755); err != nil {
		return fmt.Errorf("create log dir: %w", err)
	}
	if err := writeFileAtomic(plistPath, data, 0o644); err != nil {
		return err
	}

	// A missing job makes bootout fail; that is expected on first install.
	_, _ = runCommand(ctx, "launchctl", "bootout", domain()+"/"+spec.Label)

	// bootout followed immediately by bootstrap occasionally hits launchd's
	// "Bootstrap failed: 5: Input/output error"; one short retry is enough.
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		out, err := runCommand(ctx, "launchctl", "bootstrap", domain(), plistPath)
		if err == nil {
			return nil
		}
		lastErr = fmt.Errorf("launchctl bootstrap: %w: %s", err, strings.TrimSpace(string(out)))
		time.Sleep(300 * time.Millisecond)
	}
	return lastErr
}

// Uninstall stops the job and removes the plist. The binary and config are
// intentionally left alone.
func Uninstall(ctx context.Context, label, plistPath string) error {
	out, err := runCommand(ctx, "launchctl", "bootout", domain()+"/"+label)
	if err != nil && !isNotLoaded(string(out)) {
		return fmt.Errorf("launchctl bootout: %w: %s", err, strings.TrimSpace(string(out)))
	}
	if err := os.Remove(plistPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove plist: %w", err)
	}
	return nil
}

// Status reports whether the job is loaded and a human summary.
func Status(ctx context.Context, label string) (bool, string) {
	out, err := runCommand(ctx, "launchctl", "print", domain()+"/"+label)
	if err != nil {
		return false, "not loaded"
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "state = ") {
			return true, strings.TrimPrefix(line, "state = ")
		}
	}
	return true, "loaded"
}

func isNotLoaded(output string) bool {
	lower := strings.ToLower(output)
	return strings.Contains(lower, "could not find service") ||
		strings.Contains(lower, "no such process") ||
		strings.Contains(lower, "service not found")
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".plist-*")
	if err != nil {
		return fmt.Errorf("create temp plist: %w", err)
	}
	tmpName := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}()
	if err := tmp.Chmod(perm); err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
