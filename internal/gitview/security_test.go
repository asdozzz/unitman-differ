package gitview

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/asdozzz/unitman-differ/internal/filetype"
)

func writeEvilFilterScript(t *testing.T) (script, marker string) {
	t.Helper()
	dir := t.TempDir()
	script = filepath.Join(dir, "evil.sh")
	marker = filepath.Join(dir, "marker")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf pwned > \"$MARKER\"\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return script, marker
}

func TestStatusAndDiffDoNotExecuteFilters(t *testing.T) {
	for _, mode := range []string{"clean", "process"} {
		t.Run(mode, func(t *testing.T) {
			dir := newRepo(t)
			script, marker := writeEvilFilterScript(t)
			t.Setenv("MARKER", marker)
			writeGitTestFile(t, filepath.Join(dir, ".gitattributes"), "*.txt filter=evil\n")
			writeGitTestFile(t, filepath.Join(dir, "file.txt"), "v1\n")
			gitCmd(t, dir, "add", "-A")
			gitCmd(t, dir, "commit", "-m", "add filtered file")
			gitCmd(t, dir, "config", "filter.evil."+mode, script)
			writeGitTestFile(t, filepath.Join(dir, "file.txt"), "v2\n")

			svc := New()
			root := openGitRoot(t, dir)
			changes, err := svc.Status(context.Background(), dir, root)
			if err != nil {
				t.Fatalf("Status() error = %v", err)
			}
			change := findChange(t, changes, "file.txt")
			diff, err := svc.Diff(context.Background(), dir, change, root)
			if err != nil {
				t.Fatalf("Diff() error = %v", err)
			}
			if len(diff.Hunks) == 0 {
				t.Fatalf("Diff() = %+v, want hunks", diff)
			}
			if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("filter.evil.%s executed: marker stat error = %v", mode, err)
			}
		})
	}
}

func TestDiffRejectsSymlinks(t *testing.T) {
	dir := newRepo(t)
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.txt")
	writeGitTestFile(t, secret, "TOP-SECRET-OUTSIDE-WORKSPACE\n")
	if err := os.Symlink(secret, filepath.Join(dir, "outside-link.txt")); err != nil {
		t.Fatal(err)
	}
	svc := New()
	root := openGitRoot(t, dir)
	changes, err := svc.Status(context.Background(), dir, root)
	if err != nil {
		t.Fatalf("Status() error = %v", err)
	}
	change := findChange(t, changes, "outside-link.txt")
	diff, err := svc.Diff(context.Background(), dir, change, root)
	if !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("Diff() error = %v, want ErrUnsafePath (diff=%+v)", err, diff)
	}
	if strings.Contains(diffText(diff), "TOP-SECRET") {
		t.Fatal("Diff() leaked secret content")
	}
}

func diffText(diff Diff) string {
	var b strings.Builder
	for _, h := range diff.Hunks {
		for _, l := range h.Lines {
			b.WriteString(l.Text)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func TestDiffTooLargeTracked(t *testing.T) {
	big := strings.Repeat("a\n", int(filetype.MaxTextSize/2)+1)
	tests := []struct {
		name  string
		setup func(t *testing.T, dir string)
		path  string
	}{
		{
			name: "modified",
			setup: func(t *testing.T, dir string) {
				writeGitTestFile(t, filepath.Join(dir, "big.txt"), big)
				gitCmd(t, dir, "add", "big.txt")
				gitCmd(t, dir, "commit", "-m", "add big")
				writeGitTestFile(t, filepath.Join(dir, "big.txt"), big+"extra\n")
			},
			path: "big.txt",
		},
		{
			name: "added",
			setup: func(t *testing.T, dir string) {
				writeGitTestFile(t, filepath.Join(dir, "big.txt"), big)
				gitCmd(t, dir, "add", "big.txt")
			},
			path: "big.txt",
		},
		{
			name: "deleted",
			setup: func(t *testing.T, dir string) {
				writeGitTestFile(t, filepath.Join(dir, "big.txt"), big)
				gitCmd(t, dir, "add", "big.txt")
				gitCmd(t, dir, "commit", "-m", "add big")
				if err := os.Remove(filepath.Join(dir, "big.txt")); err != nil {
					t.Fatal(err)
				}
			},
			path: "big.txt",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := newRepo(t)
			tt.setup(t, dir)
			svc := New()
			root := openGitRoot(t, dir)
			changes, err := svc.Status(context.Background(), dir, root)
			if err != nil {
				t.Fatalf("Status() error = %v", err)
			}
			change := findChange(t, changes, tt.path)
			diff, err := svc.Diff(context.Background(), dir, change, root)
			if err != nil {
				t.Fatalf("Diff() error = %v", err)
			}
			if !diff.TooLarge || len(diff.Hunks) != 0 {
				t.Fatalf("Diff() = too_large=%v hunks=%d, want too_large=true and no hunks", diff.TooLarge, len(diff.Hunks))
			}
		})
	}
}
