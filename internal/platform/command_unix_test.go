//go:build !windows

package platform

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "kuku")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

func TestLinkBinaryCreates(t *testing.T) {
	bin := makeBinary(t)
	dir := t.TempDir()

	res, err := LinkBinary(bin, dir+":/usr/bin", []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	if res.Linked != filepath.Join(dir, "kuku") || res.Existed {
		t.Fatalf("result = %+v", res)
	}
	dest, err := os.Readlink(res.Linked)
	if err != nil {
		t.Fatal(err)
	}
	if dest != bin {
		t.Fatalf("link points to %q, want %q", dest, bin)
	}
}

func TestLinkBinaryPrefersPathOrder(t *testing.T) {
	bin := makeBinary(t)
	first, second := t.TempDir(), t.TempDir()

	res, err := LinkBinary(bin, second+":"+first, []string{first, second})
	if err != nil {
		t.Fatal(err)
	}
	if res.Linked != filepath.Join(second, "kuku") {
		t.Fatalf("linked at %q, want %q", res.Linked, filepath.Join(second, "kuku"))
	}
}

func TestLinkBinarySkipsForeignFile(t *testing.T) {
	bin := makeBinary(t)
	busy, free := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(busy, "kuku"), []byte("other"), 0o755); err != nil {
		t.Fatal(err)
	}

	res, err := LinkBinary(bin, busy+":"+free, []string{busy, free})
	if err != nil {
		t.Fatal(err)
	}
	if res.Linked != filepath.Join(free, "kuku") {
		t.Fatalf("linked at %q, want %q", res.Linked, filepath.Join(free, "kuku"))
	}
	if len(res.Skipped) == 0 || !strings.Contains(res.Skipped[0], "not a symlink") {
		t.Fatalf("skipped = %v", res.Skipped)
	}
	data, err := os.ReadFile(filepath.Join(busy, "kuku"))
	if err != nil || string(data) != "other" {
		t.Fatal("foreign file was modified")
	}
}

func TestLinkBinarySkipsForeignSymlink(t *testing.T) {
	bin := makeBinary(t)
	dir := t.TempDir()
	if err := os.Symlink("/usr/bin/true", filepath.Join(dir, "kuku")); err != nil {
		t.Fatal(err)
	}

	res, err := LinkBinary(bin, dir, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	if res.Linked != "" || len(res.Skipped) == 0 {
		t.Fatalf("result = %+v", res)
	}
}

func TestLinkBinaryIdempotent(t *testing.T) {
	bin := makeBinary(t)
	dir := t.TempDir()

	if _, err := LinkBinary(bin, dir, []string{dir}); err != nil {
		t.Fatal(err)
	}
	res, err := LinkBinary(bin, dir, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	if res.Linked == "" || !res.Existed {
		t.Fatalf("second run = %+v", res)
	}
}

func TestLinkBinaryIgnoresNonPathDirs(t *testing.T) {
	bin := makeBinary(t)
	dir := t.TempDir()

	res, err := LinkBinary(bin, "/usr/bin:/bin", []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	if res.Linked != "" {
		t.Fatalf("linked into a non-PATH directory: %+v", res)
	}
	if _, err := os.Lstat(filepath.Join(dir, "kuku")); !os.IsNotExist(err) {
		t.Fatal("link was created in a non-PATH directory")
	}
}

func TestLinkBinarySkipsReadOnly(t *testing.T) {
	bin := makeBinary(t)
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

	res, err := LinkBinary(bin, dir, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	if res.Linked != "" || len(res.Skipped) == 0 {
		t.Fatalf("result = %+v", res)
	}
}

func TestRemoveLink(t *testing.T) {
	bin := makeBinary(t)
	dir := t.TempDir()
	if _, err := LinkBinary(bin, dir, []string{dir}); err != nil {
		t.Fatal(err)
	}
	removed := RemoveLink(bin, []string{dir})
	if len(removed) != 1 {
		t.Fatalf("removed = %v", removed)
	}
	if _, err := os.Lstat(filepath.Join(dir, "kuku")); !os.IsNotExist(err) {
		t.Fatal("link still exists")
	}
}

func TestRemoveLinkLeavesForeignLinks(t *testing.T) {
	dir := t.TempDir()
	if err := os.Symlink("/usr/bin/true", filepath.Join(dir, "kuku")); err != nil {
		t.Fatal(err)
	}
	if removed := RemoveLink("/some/other/binary", []string{dir}); len(removed) != 0 {
		t.Fatalf("removed = %v", removed)
	}
	if _, err := os.Lstat(filepath.Join(dir, "kuku")); err != nil {
		t.Fatal("foreign link was removed")
	}
}
