package toml

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"

	"github.com/Lime65/kuku-start/internal/core"
)

func sampleConfig(t *testing.T) string {
	t.Helper()
	appPath := filepath.ToSlash(filepath.Join(t.TempDir(), "Ghostty.app"))
	return fmt.Sprintf(`
version = 1

[options]
feedback = "sound"
reload_on_change = false
launch_timeout = "1500ms"

[[bindings]]
hotkey = "cmd+shift+o"
app = "com.apple.Safari"

[[bindings]]
hotkey = "ctrl+opt+t"
path = %q

[[bindings]]
hotkey = "cmd+shift+g"
url = "https://github.com"
`, appPath)
}

func TestDecode(t *testing.T) {
	cfg, err := Decode([]byte(sampleConfig(t)))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Version != 1 || cfg.Options.Feedback != core.FeedbackSound ||
		cfg.Options.ReloadOnChange || cfg.Options.LaunchTimeout != 1500*time.Millisecond {
		t.Fatalf("unexpected options: %+v", cfg.Options)
	}
	if len(cfg.Bindings) != 3 {
		t.Fatalf("bindings = %d", len(cfg.Bindings))
	}
	if got := cfg.Bindings[0].Chord.String(); got != "cmd+shift+o" {
		t.Errorf("chord = %q", got)
	}
	if got := cfg.Bindings[1].Target.Kind; got != core.TargetAppPath {
		t.Errorf("kind = %v", got)
	}
	if got := cfg.Bindings[2].Target.Kind; got != core.TargetURL {
		t.Errorf("kind = %v", got)
	}
}

func TestDecodeDefaults(t *testing.T) {
	cfg, err := Decode([]byte("[[bindings]]\nhotkey = \"cmd+k\"\napp = \"com.apple.Safari\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Version != core.CurrentVersion {
		t.Errorf("version = %d", cfg.Version)
	}
	if !cfg.Options.ReloadOnChange || cfg.Options.LaunchTimeout != 5*time.Second ||
		cfg.Options.Feedback != core.FeedbackNone {
		t.Errorf("options = %+v", cfg.Options)
	}
}

func TestDecodeErrors(t *testing.T) {
	tests := map[string]string{
		"unknown field":  "nope = 1\n",
		"bad chord":      "[[bindings]]\nhotkey = \"hyper+o\"\napp = \"com.apple.Safari\"\n",
		"missing key":    "[[bindings]]\nhotkey = \"cmd\"\napp = \"com.apple.Safari\"\n",
		"missing target": "[[bindings]]\nhotkey = \"cmd+o\"\n",
		"two targets":    "[[bindings]]\nhotkey = \"cmd+o\"\napp = \"com.apple.Safari\"\npath = \"/X.app\"\n",
		"bad duration":   "[options]\nlaunch_timeout = \"soon\"\n",
		"bad version":    "version = 99\n",
		"duplicate":      "[[bindings]]\nhotkey = \"cmd+o\"\napp = \"com.apple.Safari\"\n\n[[bindings]]\nhotkey = \"cmd+o\"\napp = \"com.apple.TextEdit\"\n",
	}
	for name, doc := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := Decode([]byte(doc)); err == nil {
				t.Fatal("expected error")
			} else if !errors.Is(err, core.ErrValidation) {
				t.Fatalf("error does not wrap ErrValidation: %v", err)
			}
		})
	}
}

func TestEncodeRoundTrip(t *testing.T) {
	cfg, err := Decode([]byte(sampleConfig(t)))
	if err != nil {
		t.Fatal(err)
	}
	data, err := Encode(cfg)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Decode(data)
	if err != nil {
		t.Fatalf("re-decoding encoded config: %v\n%s", err, data)
	}
	if !reflect.DeepEqual(cfg, again) {
		t.Fatalf("round trip mismatch:\n%+v\n%+v\n%s", cfg, again, data)
	}
}

func TestSaveLoadAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	store := NewStore(path)

	cfg, err := Decode([]byte(sampleConfig(t)))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if got := info.Mode().Perm(); got != 0o600 {
			t.Fatalf("mode = %o, want 600", got)
		}
	}

	loaded, err := store.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cfg, loaded) {
		t.Fatal("loaded config differs from saved config")
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("temp files left behind: %v", entries)
	}
}

func TestLoadMissing(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "nope.toml"))
	_, err := store.Load(context.Background())
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("err = %v, want ErrNotExist", err)
	}
}

func TestWatch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte("version = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewStore(path)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changed := make(chan struct{}, 4)
	go func() {
		_ = store.Watch(ctx, func() { changed <- struct{}{} })
	}()

	time.Sleep(100 * time.Millisecond)
	if err := os.WriteFile(path, []byte("version = 1\n# touch\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	select {
	case <-changed:
	case <-time.After(3 * time.Second):
		t.Fatal("watcher did not report the change")
	}
}
