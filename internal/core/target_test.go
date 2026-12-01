package core

import (
	"path/filepath"
	"testing"
)

func testAppPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "Ghostty.app")
}

func TestNewTargetBranches(t *testing.T) {
	appPath := testAppPath(t)
	exePath := filepath.Join(t.TempDir(), "App.exe")
	lnkPath := filepath.Join(t.TempDir(), "App.lnk")
	tests := []struct {
		name   string
		bundle string
		path   string
		url    string
		args   []string
		kind   TargetKind
		value  string
		ok     bool
	}{
		{name: "bundle", bundle: "com.apple.Safari", kind: TargetAppBundle, value: "com.apple.Safari", ok: true},
		{name: "bundle with args", bundle: "com.google.Chrome", args: []string{"--incognito"}, kind: TargetAppBundle, value: "com.google.Chrome", ok: true},
		{name: "path", path: appPath, kind: TargetAppPath, value: appPath, ok: true},
		{name: "url", url: "https://github.com", kind: TargetURL, value: "https://github.com", ok: true},
		{name: "both", bundle: "com.a.b", path: "/x.app", ok: false},
		{name: "none", ok: false},
		{name: "bad bundle", bundle: "not a bundle", ok: false},
		{name: "relative path", path: "Applications/X.app", ok: false},
		{name: "non app path", path: "/usr/bin/true", ok: false},
		{name: "windows exe", path: exePath, kind: TargetAppPath, value: exePath, ok: true},
		{name: "windows lnk", path: lnkPath, kind: TargetAppPath, value: lnkPath, ok: true},
		{name: "bad scheme", url: "file:///etc/passwd", ok: false},
		{name: "url with args", url: "https://example.com", args: []string{"x"}, ok: false},
		{name: "url without host", url: "https://", ok: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewTarget(tt.bundle, tt.path, tt.url, tt.args)
			if tt.ok != (err == nil) {
				t.Fatalf("err = %v, want ok=%v", err, tt.ok)
			}
			if !tt.ok {
				return
			}
			if got.Kind != tt.kind || got.Value != tt.value {
				t.Fatalf("got %+v, want kind=%v value=%q", got, tt.kind, tt.value)
			}
		})
	}
}

func TestTargetString(t *testing.T) {
	tg, err := NewTarget("com.apple.Safari", "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := tg.String(), "app:com.apple.Safari"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
	if got, want := tg.Label(), "com.apple.Safari"; got != want {
		t.Errorf("Label() = %q, want %q", got, want)
	}

	tg, _ = NewTarget("", filepath.Join(t.TempDir(), "X.app"), "", nil)
	if got, want := tg.Label(), "X.app"; got != want {
		t.Errorf("Label() = %q, want %q", got, want)
	}
}
