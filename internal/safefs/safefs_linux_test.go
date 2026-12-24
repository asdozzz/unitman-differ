//go:build linux

package safefs

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCleanRel(t *testing.T) {
	valid := map[string]string{
		"":               "",
		".":              "",
		"a.txt":          "a.txt",
		"a/b/../c.txt":   "a/c.txt",
		"dir with space": "dir with space",
	}
	for input, want := range valid {
		got, err := CleanRel(input)
		if err != nil || got != want {
			t.Errorf("CleanRel(%q) = %q, %v, want %q, nil", input, got, err, want)
		}
	}
	for _, input := range []string{"..", "../x", "a/../../x", "/abs", "a/../.git/config", ".git", "dir/.git/x", "bad\x00name"} {
		if _, err := CleanRel(input); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("CleanRel(%q) error = %v, want ErrInvalidPath", input, err)
		}
	}
}

func TestRootOpenReadDirAndNoFollow(t *testing.T) {
	base := t.TempDir()
	rootDir := filepath.Join(base, "root")
	outside := filepath.Join(base, "outside")
	if err := os.MkdirAll(filepath.Join(rootDir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootDir, "a.txt"), []byte("alpha"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootDir, "sub", "b.txt"), []byte("beta"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootDir, ".git"), []byte("gitdir: /secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(rootDir, "link.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(rootDir, "linkdir")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(".git", filepath.Join(rootDir, "meta")); err != nil {
		t.Fatal(err)
	}

	root, err := Open(rootDir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()

	entries, err := root.ReadDir("")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Entry{}
	for _, e := range entries {
		got[e.Name] = e
	}
	if len(got) != 2 || !got["sub"].IsDir || !got["a.txt"].Regular || got["a.txt"].Size != 5 {
		t.Fatalf("ReadDir() = %+v, want only sub dir and a.txt file", entries)
	}
	if _, ok := got[".git"]; ok {
		t.Fatal(".git must not be listed")
	}
	if _, ok := got["link.txt"]; ok {
		t.Fatal("symlink must not be listed")
	}

	for _, rel := range []string{"link.txt", "linkdir", "linkdir/secret.txt", "meta", "meta/config", ".git", ".git/config", "../outside/secret.txt"} {
		if _, _, err := root.Open(rel); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("Open(%q) error = %v, want ErrInvalidPath", rel, err)
		}
	}
	f, info, err := root.Open("sub/b.txt")
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != 4 {
		t.Errorf("sub/b.txt size = %d, want 4", info.Size())
	}
	f.Close()
	if _, _, err := root.Open("missing"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Open(missing) error = %v, want fs.ErrNotExist", err)
	}
	if _, err := root.ReadDir("a.txt"); !errors.Is(err, ErrNotDir) {
		t.Errorf("ReadDir(a.txt) error = %v, want ErrNotDir", err)
	}

	sub, err := root.Sub("sub")
	if err != nil {
		t.Fatal(err)
	}
	subEntries, err := sub.ReadDir("")
	sub.Close()
	if err != nil || len(subEntries) != 1 || subEntries[0].Name != "b.txt" {
		t.Fatalf("Sub(sub).ReadDir = %+v, %v", subEntries, err)
	}
}

func TestRootIsAnchoredAgainstPathSwap(t *testing.T) {
	base := t.TempDir()
	rootDir := filepath.Join(base, "root")
	outside := filepath.Join(base, "outside")
	if err := os.MkdirAll(filepath.Join(rootDir, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootDir, "dir", "file.txt"), []byte("inside"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "file.txt"), []byte("outside-secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	root, err := Open(rootDir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()

	if err := os.Rename(filepath.Join(rootDir, "dir"), filepath.Join(rootDir, "moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(rootDir, "dir")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := root.Open("dir/file.txt"); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("Open after swap error = %v, want ErrInvalidPath", err)
	}
	f, _, err := root.Open("moved/file.txt")
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(data)) != "inside" {
		t.Fatalf("opened moved file = %q, want inside", data)
	}
}
