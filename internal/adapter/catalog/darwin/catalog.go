// Package darwin discovers installed applications by scanning the standard
// Application directories and reading each bundle's Info.plist. It avoids
// depending on the Spotlight index, which is often disabled on developer
// machines.
package darwin

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"howett.net/plist"

	"github.com/Lime65/kuku-start/internal/port"
)

const cacheTTL = 5 * time.Minute

// Catalog implements port.Catalog with a short-lived in-memory cache.
type Catalog struct {
	mu       sync.Mutex
	dirs     []string
	apps     []port.App
	loadedAt time.Time
	ttl      time.Duration
}

// New scans the conventional application directories.
func New() *Catalog {
	dirs := []string{
		"/Applications",
		"/System/Applications",
		"/Applications/Utilities",
		"/System/Applications/Utilities",
		"/System/Cryptexes/App/System/Applications",
	}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, "Applications"))
	}
	return &Catalog{dirs: dirs, ttl: cacheTTL}
}

// NewWithDirs is the seam used by tests.
func NewWithDirs(dirs ...string) *Catalog {
	return &Catalog{dirs: dirs, ttl: cacheTTL}
}

// List returns every discovered application, sorted by name.
func (c *Catalog) List(ctx context.Context) ([]port.App, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.apps != nil && time.Since(c.loadedAt) < c.ttl {
		return cloneApps(c.apps), nil
	}
	apps, err := scan(ctx, c.dirs)
	if err != nil {
		return nil, err
	}
	c.apps, c.loadedAt = apps, time.Now()
	return cloneApps(apps), nil
}

// Find returns exact bundle-ID matches when there are any, otherwise
// case-insensitive name matches.
func (c *Catalog) Find(ctx context.Context, query string) ([]port.App, error) {
	apps, err := c.List(ctx)
	if err != nil {
		return nil, err
	}
	q := strings.ToLower(strings.TrimSpace(query))
	var exact, fuzzy []port.App
	for _, a := range apps {
		if strings.ToLower(a.BundleID) == q {
			exact = append(exact, a)
			continue
		}
		if strings.Contains(strings.ToLower(a.Name), q) {
			fuzzy = append(fuzzy, a)
		}
	}
	if len(exact) > 0 {
		return exact, nil
	}
	return fuzzy, nil
}

func scan(ctx context.Context, roots []string) ([]port.App, error) {
	seen := make(map[string]struct{})
	var apps []port.App

	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				// Unreadable subdirectories are normal (permissions, stale
				// symlinks); skip them rather than failing the whole scan.
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			// /Applications/Safari.app is a symlink on modern macOS, so a
			// bundle check must not require d.IsDir(). Reading Info.plist
			// follows the link.
			if strings.HasSuffix(d.Name(), ".app") {
				if _, done := seen[path]; done {
					return nil
				}
				seen[path] = struct{}{}
				if app, ok := readApp(path); ok {
					apps = append(apps, app)
				}
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if !d.IsDir() {
				return nil
			}
			if _, done := seen[path]; done {
				return fs.SkipDir
			}
			// Allow one level of nesting (e.g. Utilities/), then prune.
			rel, relErr := filepath.Rel(root, path)
			if relErr == nil && rel != "." && strings.Count(rel, string(os.PathSeparator)) >= 1 {
				return fs.SkipDir
			}
			return nil
		})
		if err != nil && ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}

	sort.Slice(apps, func(i, j int) bool {
		a, b := strings.ToLower(apps[i].Name), strings.ToLower(apps[j].Name)
		if a == b {
			return apps[i].BundleID < apps[j].BundleID
		}
		return a < b
	})
	return apps, nil
}

type infoPlist struct {
	BundleID    string `plist:"CFBundleIdentifier"`
	DisplayName string `plist:"CFBundleDisplayName"`
	BundleName  string `plist:"CFBundleName"`
}

func readApp(path string) (port.App, bool) {
	//nolint:gosec // path comes from walking the known application directories
	data, err := os.ReadFile(filepath.Join(path, "Contents", "Info.plist"))
	if err != nil {
		return port.App{}, false
	}
	var info infoPlist
	if _, err := plist.Unmarshal(data, &info); err != nil {
		return port.App{}, false
	}
	if info.BundleID == "" {
		return port.App{}, false
	}
	name := info.DisplayName
	if name == "" {
		name = info.BundleName
	}
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(path), ".app")
	}
	return port.App{BundleID: info.BundleID, Name: name, Path: path}, true
}

func cloneApps(in []port.App) []port.App {
	return append([]port.App(nil), in...)
}
