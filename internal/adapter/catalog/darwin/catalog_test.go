package darwin

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func writeApp(t *testing.T, root, name, bundleID, displayName string) {
	t.Helper()
	dir := filepath.Join(root, name+".app", "Contents")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleIdentifier</key>
	<string>` + bundleID + `</string>
	<key>CFBundleDisplayName</key>
	<string>` + displayName + `</string>
</dict>
</plist>`
	if err := os.WriteFile(filepath.Join(dir, "Info.plist"), []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCatalogScanAndFind(t *testing.T) {
	root := t.TempDir()
	writeApp(t, root, "Zeta", "com.example.Zeta", "Zeta")
	writeApp(t, root, "Alpha", "com.example.Alpha", "Alpha")
	// A nested bundle one level down (like /Applications/Utilities).
	writeApp(t, filepath.Join(root, "Utilities"), "Nested", "com.example.Nested", "Nested")

	// An app without Info.plist must be skipped, not crash.
	if err := os.MkdirAll(filepath.Join(root, "Broken.app", "Contents"), 0o755); err != nil {
		t.Fatal(err)
	}

	c := NewWithDirs(root)
	apps, err := c.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 3 {
		t.Fatalf("apps = %d, want 3: %+v", len(apps), apps)
	}
	if apps[0].BundleID != "com.example.Alpha" {
		t.Fatalf("apps are not sorted by name: %+v", apps)
	}

	found, err := c.Find(context.Background(), "com.example.Nested")
	if err != nil || len(found) != 1 {
		t.Fatalf("exact bundle lookup: %v %+v", err, found)
	}
	fuzzy, err := c.Find(context.Background(), "alph")
	if err != nil || len(fuzzy) != 1 {
		t.Fatalf("fuzzy lookup: %v %+v", err, fuzzy)
	}
}

func TestCatalogFindMiss(t *testing.T) {
	c := NewWithDirs(t.TempDir())
	found, err := c.Find(context.Background(), "com.example.Missing")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 0 {
		t.Fatalf("found = %+v", found)
	}
}

func TestCatalogCancelled(t *testing.T) {
	root := t.TempDir()
	writeApp(t, root, "Alpha", "com.example.Alpha", "Alpha")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewWithDirs(root).List(ctx); err == nil {
		t.Fatal("expected context error")
	}
}
