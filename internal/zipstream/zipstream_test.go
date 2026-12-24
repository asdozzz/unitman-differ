package zipstream

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/asdozzz/unitman-differ/internal/safefs"
)

func openZipRoot(t *testing.T, dir string) *safefs.Root {
	t.Helper()
	root, err := safefs.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return root
}

func writeZipTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readZipEntries(t *testing.T, data []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip.NewReader: %v", err)
	}
	entries := make(map[string]string, len(zr.File))
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open zip entry %q: %v", f.Name, err)
		}
		var buf bytes.Buffer
		if _, err := buf.ReadFrom(rc); err != nil {
			rc.Close()
			t.Fatalf("read zip entry %q: %v", f.Name, err)
		}
		rc.Close()
		entries[f.Name] = buf.String()
	}
	return entries
}

func TestWriteZipDirectory(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "project")
	writeZipTestFile(t, filepath.Join(project, "a.txt"), "alpha")
	writeZipTestFile(t, filepath.Join(project, "sub", "b.txt"), "beta")
	writeZipTestFile(t, filepath.Join(project, "empty.txt"), "")

	var buf bytes.Buffer
	if err := Write(context.Background(), &buf, openZipRoot(t, root), "project", "project"); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	entries := readZipEntries(t, buf.Bytes())
	want := map[string]string{
		"project/a.txt":     "alpha",
		"project/sub/b.txt": "beta",
		"project/empty.txt": "",
	}
	if len(entries) != len(want) {
		t.Fatalf("entries = %v, want %v", entries, want)
	}
	for name, content := range want {
		if got, ok := entries[name]; !ok || got != content {
			t.Errorf("entry %q = %q (present=%v), want %q", name, got, ok, content)
		}
	}
}

func TestWriteZipSkipsGitAndSymlinks(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "project")
	writeZipTestFile(t, filepath.Join(project, "real.txt"), "real")
	writeZipTestFile(t, filepath.Join(project, ".git", "config"), "secret")
	if err := os.Symlink(filepath.Join(project, "real.txt"), filepath.Join(project, "link.txt")); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := Write(context.Background(), &buf, openZipRoot(t, root), "project", "project"); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	entries := readZipEntries(t, buf.Bytes())
	if len(entries) != 1 || entries["project/real.txt"] != "real" {
		t.Fatalf("entries = %v, want only project/real.txt", entries)
	}
}

func TestWriteZipSkipsRegularGitFile(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "project")
	writeZipTestFile(t, filepath.Join(project, ".git"), "gitdir: /outside/private")
	writeZipTestFile(t, filepath.Join(project, "real.txt"), "real")

	var buf bytes.Buffer
	if err := Write(context.Background(), &buf, openZipRoot(t, root), "project", "project"); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	entries := readZipEntries(t, buf.Bytes())
	if len(entries) != 1 || entries["project/real.txt"] != "real" {
		t.Fatalf("entries = %v, want only project/real.txt", entries)
	}
}

func TestWriteZipSingleFile(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "notes.txt")
	writeZipTestFile(t, file, "hello")

	var buf bytes.Buffer
	if err := Write(context.Background(), &buf, openZipRoot(t, root), "notes.txt", "notes.txt"); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	entries := readZipEntries(t, buf.Bytes())
	if len(entries) != 1 || entries["notes.txt"] != "hello" {
		t.Fatalf("entries = %v, want notes.txt=hello", entries)
	}
}

func TestWriteZipStopsOnCanceledContext(t *testing.T) {
	root := t.TempDir()
	writeZipTestFile(t, filepath.Join(root, "a.txt"), "a")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var buf bytes.Buffer
	err := Write(ctx, &buf, openZipRoot(t, root), "", "root")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Write() error = %v, want context.Canceled", err)
	}
}
