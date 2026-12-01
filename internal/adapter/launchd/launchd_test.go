package launchd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testSpec(t *testing.T) Spec {
	t.Helper()
	dir := t.TempDir()
	return Spec{
		Label:      "com.example.test",
		Binary:     filepath.Join(dir, "kuku"),
		ConfigPath: filepath.Join(dir, "config.toml"),
		LogPath:    filepath.Join(dir, "logs", "daemon.log"),
	}
}

func TestRender(t *testing.T) {
	spec := testSpec(t)
	data, err := Render(spec)
	if err != nil {
		t.Fatal(err)
	}
	out := string(data)
	for _, want := range []string{
		"<string>" + spec.Binary + "</string>",
		"<string>run</string>",
		"<string>--config</string>",
		"<key>RunAtLoad</key>",
		"<key>KeepAlive</key>",
		"<key>SuccessfulExit</key>",
		"<false/>",
		"<string>" + spec.LogPath + "</string>",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("plist missing %q\n%s", want, out)
		}
	}
	// Windows temp paths contain short names like RUNNER~1, so only a
	// leading tilde (an unexpanded home) is a problem.
	if strings.Contains(out, "<string>~/") || strings.Contains(out, `<string>~\`) {
		t.Error("plist contains an unexpanded tilde home path")
	}
}

func TestRenderEscapes(t *testing.T) {
	spec := testSpec(t)
	spec.Binary = "/tmp/a&b<c>.app/kuku"
	data, err := Render(spec)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "a&amp;b&lt;c&gt;") {
		t.Fatalf("XML escaping missing:\n%s", data)
	}
}

func TestRenderIncomplete(t *testing.T) {
	if _, err := Render(Spec{Label: "x"}); err == nil {
		t.Fatal("expected error")
	}
}

func TestInstallSequence(t *testing.T) {
	orig := runCommand
	defer func() { runCommand = orig }()

	var calls [][]string
	runCommand = func(_ context.Context, name string, args ...string) ([]byte, error) {
		calls = append(calls, append([]string{name}, args...))
		if args[0] == "bootout" {
			return []byte("Could not find service"), errors.New("exit status 3")
		}
		return nil, nil
	}

	spec := testSpec(t)
	plistPath := filepath.Join(t.TempDir(), "agent.plist")
	if err := Install(context.Background(), spec, plistPath); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(plistPath); err != nil {
		t.Fatalf("plist not written: %v", err)
	}
	if len(calls) != 2 || calls[0][1] != "bootout" || calls[1][1] != "bootstrap" {
		t.Fatalf("unexpected launchctl calls: %v", calls)
	}
	if calls[1][2] != domain() {
		t.Fatalf("bootstrap domain = %q, want %q", calls[1][2], domain())
	}
}

func TestUninstallToleratesNotLoaded(t *testing.T) {
	orig := runCommand
	defer func() { runCommand = orig }()
	runCommand = func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return []byte("Could not find service"), errors.New("exit status 3")
	}
	plistPath := filepath.Join(t.TempDir(), "agent.plist")
	if err := os.WriteFile(plistPath, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Uninstall(context.Background(), "com.example.test", plistPath); err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	if _, err := os.Stat(plistPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("plist still present")
	}
}

func TestStatus(t *testing.T) {
	orig := runCommand
	defer func() { runCommand = orig }()
	runCommand = func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return []byte("gui/501/com.example.test = {\n\tstate = running\n}\n"), nil
	}
	loaded, detail := Status(context.Background(), "com.example.test")
	if !loaded || detail != "running" {
		t.Fatalf("status = %v %q", loaded, detail)
	}

	runCommand = func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return []byte("Could not find service"), errors.New("exit status 3")
	}
	loaded, _ = Status(context.Background(), "com.example.test")
	if loaded {
		t.Fatal("missing job reported as loaded")
	}
}
