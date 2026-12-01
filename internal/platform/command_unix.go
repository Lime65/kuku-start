//go:build !windows

package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// LinkResult reports where a `kuku` symlink was placed and what was skipped.
type LinkResult struct {
	Linked  string
	Existed bool
	Skipped []string
}

// LinkCandidates lists directories worth linking into, most preferred first.
// Only directories that are already on PATH and user-writable are used.
func LinkCandidates(home string) []string {
	out := []string{"/opt/homebrew/bin", "/usr/local/bin"}
	if home != "" {
		out = append(out,
			filepath.Join(home, ".local", "bin"),
			filepath.Join(home, "bin"),
		)
	}
	return out
}

// LinkBinary creates a `kuku` symlink to binary in the first candidate
// directory that is on PATH and writable. It never overwrites a regular file
// or a symlink owned by something else, and never invokes sudo: when nothing
// is usable it returns an empty result and the caller prints instructions.
func LinkBinary(binary, pathEnv string, candidates []string) (LinkResult, error) {
	var res LinkResult

	order := make(map[string]int, 16)
	for i, dir := range filepath.SplitList(pathEnv) {
		if dir == "" {
			continue
		}
		order[filepath.Clean(dir)] = i
	}

	type candidate struct {
		dir string
		pos int
	}
	var dirs []candidate
	for _, dir := range candidates {
		clean := filepath.Clean(dir)
		if pos, ok := order[clean]; ok {
			dirs = append(dirs, candidate{dir: clean, pos: pos})
		}
	}
	sort.SliceStable(dirs, func(i, j int) bool { return dirs[i].pos < dirs[j].pos })

	for _, c := range dirs {
		info, err := os.Stat(c.dir)
		if err != nil || !info.IsDir() {
			continue
		}
		if err := probeWritable(c.dir); err != nil {
			res.Skipped = append(res.Skipped, fmt.Sprintf("%s: %v", c.dir, err))
			continue
		}

		link := filepath.Join(c.dir, "kuku")
		if info, err := os.Lstat(link); err == nil {
			if info.Mode()&os.ModeSymlink == 0 {
				res.Skipped = append(res.Skipped, fmt.Sprintf("%s exists and is not a symlink", link))
				continue
			}
			dest, err := os.Readlink(link)
			if err == nil && filepath.Clean(dest) == filepath.Clean(binary) {
				res.Linked, res.Existed = link, true
				return res, nil
			}
			res.Skipped = append(res.Skipped, fmt.Sprintf("%s already points to %s", link, dest))
			continue
		}

		if err := os.Symlink(binary, link); err != nil {
			res.Skipped = append(res.Skipped, fmt.Sprintf("%s: %v", link, err))
			continue
		}
		res.Linked = link
		return res, nil
	}
	return res, nil
}

// probeWritable verifies a directory accepts new files without relying on
// permission bits alone (ACLs, mount options and sandboxes can disagree).
func probeWritable(dir string) error {
	f, err := os.CreateTemp(dir, ".kuku-probe-*")
	if err != nil {
		return err
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return nil
}

// RemoveLink deletes `kuku` symlinks in candidate directories when they point
// at binary. Foreign files and links are left alone; this is used by
// `kuku uninstall` so removing the agent does not leave a stale command behind.
func RemoveLink(binary string, candidates []string) []string {
	var removed []string
	seen := make(map[string]struct{}, len(candidates))
	for _, dir := range candidates {
		dir = filepath.Clean(dir)
		if _, ok := seen[dir]; ok {
			continue
		}
		seen[dir] = struct{}{}

		link := filepath.Join(dir, "kuku")
		info, err := os.Lstat(link)
		if err != nil || info.Mode()&os.ModeSymlink == 0 {
			continue
		}
		dest, err := os.Readlink(link)
		if err != nil || filepath.Clean(dest) != filepath.Clean(binary) {
			continue
		}
		if err := os.Remove(link); err == nil {
			removed = append(removed, link)
		}
	}
	return removed
}

// EnsureCommand links kuku into a writable PATH directory. When none is usable
// it returns a Hint with the exact sudo command instead of escalating.
func EnsureCommand(binary string) (CommandResult, error) {
	home, _ := os.UserHomeDir()
	res, err := LinkBinary(binary, os.Getenv("PATH"), LinkCandidates(home))
	out := CommandResult{Path: res.Linked, Already: res.Existed, Skipped: res.Skipped}
	if out.Path == "" {
		out.Hint = fmt.Sprintf("sudo ln -sf %q /usr/local/bin/kuku", binary)
	}
	return out, err
}

// RemoveCommand removes kuku symlinks that point at binary.
func RemoveCommand(binary string) []string {
	home, _ := os.UserHomeDir()
	return RemoveLink(binary, LinkCandidates(home))
}
