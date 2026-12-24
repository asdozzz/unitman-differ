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

func intPtr(v int) *int { return &v }

func findChange(t *testing.T, changes []FileChange, path string) FileChange {
	t.Helper()
	for _, change := range changes {
		if change.Path == path {
			return change
		}
	}
	t.Fatalf("change %q not found in %+v", path, changes)
	return FileChange{}
}

func statusOf(t *testing.T, svc *Service, dir string) []FileChange {
	t.Helper()
	changes, err := svc.Status(context.Background(), dir, openGitRoot(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	return changes
}

func diffOf(t *testing.T, svc *Service, dir string, change FileChange) (Diff, error) {
	t.Helper()
	return svc.Diff(context.Background(), dir, change, openGitRoot(t, dir))
}

func TestDiffModifiedFile(t *testing.T) {
	dir := newRepo(t)
	writeGitTestFile(t, filepath.Join(dir, "file.txt"), "line1\nline2\nline3\n")
	gitCmd(t, dir, "add", "file.txt")
	gitCmd(t, dir, "commit", "-m", "add file")
	writeGitTestFile(t, filepath.Join(dir, "file.txt"), "line1\nchanged\nline3\nline4\n")

	svc := New()
	change := findChange(t, statusOf(t, svc, dir), "file.txt")
	diff, err := diffOf(t, svc, dir, change)
	if err != nil {
		t.Fatal(err)
	}
	if diff.Path != "file.txt" || diff.Status != "modified" || diff.Binary || diff.TooLarge {
		t.Fatalf("Diff header = %+v", diff)
	}
	if len(diff.Hunks) != 1 {
		t.Fatalf("hunks = %+v, want 1", diff.Hunks)
	}
	h := diff.Hunks[0]
	if !strings.HasPrefix(h.Header, "@@") || h.OldStart != 1 || h.OldLines != 3 || h.NewStart != 1 || h.NewLines != 4 {
		t.Fatalf("hunk = %+v", h)
	}
	wantLines := []Line{
		{Kind: "context", OldLine: intPtr(1), NewLine: intPtr(1), Text: "line1"},
		{Kind: "del", OldLine: intPtr(2), Text: "line2"},
		{Kind: "add", NewLine: intPtr(2), Text: "changed"},
		{Kind: "context", OldLine: intPtr(3), NewLine: intPtr(3), Text: "line3"},
		{Kind: "add", NewLine: intPtr(4), Text: "line4"},
	}
	if len(h.Lines) != len(wantLines) {
		t.Fatalf("lines = %+v, want %+v", h.Lines, wantLines)
	}
	for i, want := range wantLines {
		got := h.Lines[i]
		if got.Kind != want.Kind || got.Text != want.Text || !intPtrEqual(got.OldLine, want.OldLine) || !intPtrEqual(got.NewLine, want.NewLine) {
			t.Errorf("line %d = %+v, want %+v", i, got, want)
		}
	}
}

func intPtrEqual(a, b *int) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func TestDiffStagedNewFile(t *testing.T) {
	dir := newRepo(t)
	writeGitTestFile(t, filepath.Join(dir, "newfile.txt"), "one\ntwo\n")
	gitCmd(t, dir, "add", "newfile.txt")

	svc := New()
	change := findChange(t, statusOf(t, svc, dir), "newfile.txt")
	if change.Status != "added" {
		t.Fatalf("change = %+v, want added", change)
	}
	diff, err := diffOf(t, svc, dir, change)
	if err != nil {
		t.Fatal(err)
	}
	if diff.Status != "added" || diff.Binary || diff.TooLarge || len(diff.Hunks) != 1 {
		t.Fatalf("Diff = %+v", diff)
	}
	h := diff.Hunks[0]
	if h.OldStart != 0 || h.OldLines != 0 || h.NewStart != 1 || h.NewLines != 2 {
		t.Fatalf("hunk range = %+v", h)
	}
	if len(h.Lines) != 2 || h.Lines[0].Kind != "add" || h.Lines[0].Text != "one" || h.Lines[0].NewLine == nil || *h.Lines[0].NewLine != 1 || h.Lines[0].OldLine != nil {
		t.Fatalf("hunk lines = %+v", h.Lines)
	}
	if h.Lines[1].Kind != "add" || h.Lines[1].Text != "two" || h.Lines[1].NewLine == nil || *h.Lines[1].NewLine != 2 {
		t.Fatalf("hunk second line = %+v", h.Lines[1])
	}
}

func TestDiffUntrackedFile(t *testing.T) {
	dir := newRepo(t)
	writeGitTestFile(t, filepath.Join(dir, "untracked.txt"), "hello\nworld\n")
	svc := New()
	change := findChange(t, statusOf(t, svc, dir), "untracked.txt")
	diff, err := diffOf(t, svc, dir, change)
	if err != nil {
		t.Fatal(err)
	}
	if diff.Status != "untracked" || diff.Binary || diff.TooLarge || len(diff.Hunks) != 1 {
		t.Fatalf("Diff = %+v", diff)
	}
	h := diff.Hunks[0]
	if h.OldStart != 0 || h.OldLines != 0 || h.NewStart != 1 || h.NewLines != 2 || !strings.HasPrefix(h.Header, "@@ -0,0 +1,2 @@") {
		t.Fatalf("hunk = %+v", h)
	}
	if len(h.Lines) != 2 || h.Lines[0].Kind != "add" || h.Lines[0].Text != "hello" || h.Lines[1].Text != "world" {
		t.Fatalf("hunk lines = %+v", h.Lines)
	}
	if *h.Lines[1].NewLine != 2 || h.Lines[1].OldLine != nil {
		t.Fatalf("line numbers = %+v", h.Lines[1])
	}
}

func TestDiffUnbornRepo(t *testing.T) {
	dir := newEmptyRepo(t)
	writeGitTestFile(t, filepath.Join(dir, "staged.txt"), "staged\n")
	gitCmd(t, dir, "add", "staged.txt")
	writeGitTestFile(t, filepath.Join(dir, "untracked.txt"), "untracked\n")
	svc := New()
	changes := statusOf(t, svc, dir)
	for _, path := range []string{"staged.txt", "untracked.txt"} {
		change := findChange(t, changes, path)
		diff, err := diffOf(t, svc, dir, change)
		if err != nil {
			t.Fatalf("Diff(%s): %v", path, err)
		}
		if len(diff.Hunks) != 1 || len(diff.Hunks[0].Lines) != 1 || diff.Hunks[0].Lines[0].Kind != "add" {
			t.Errorf("Diff(%s) = %+v, want one added line", path, diff)
		}
	}
}

func TestDiffDeletedAndBinary(t *testing.T) {
	dir := newRepo(t)
	writeGitTestFile(t, filepath.Join(dir, "deleted.txt"), "a\nb\n")
	writeGitTestFile(t, filepath.Join(dir, "image.bin"), string([]byte{0x00, 0x01, 0x02}))
	gitCmd(t, dir, "add", "-A")
	gitCmd(t, dir, "commit", "-m", "add files")
	if err := os.Remove(filepath.Join(dir, "deleted.txt")); err != nil {
		t.Fatal(err)
	}
	writeGitTestFile(t, filepath.Join(dir, "image.bin"), string([]byte{0x00, 0x03, 0x04}))

	svc := New()
	changes := statusOf(t, svc, dir)
	deletedDiff, err := diffOf(t, svc, dir, findChange(t, changes, "deleted.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if len(deletedDiff.Hunks) != 1 || len(deletedDiff.Hunks[0].Lines) != 2 {
		t.Fatalf("deleted diff = %+v", deletedDiff)
	}
	for i, line := range deletedDiff.Hunks[0].Lines {
		if line.Kind != "del" || line.OldLine == nil || *line.OldLine != i+1 || line.NewLine != nil {
			t.Errorf("deleted line %d = %+v", i, line)
		}
	}
	binaryDiff, err := diffOf(t, svc, dir, findChange(t, changes, "image.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if !binaryDiff.Binary || len(binaryDiff.Hunks) != 0 {
		t.Fatalf("binary diff = %+v, want Binary with no hunks", binaryDiff)
	}
}

func TestDiffTooLargeAndEmptyUntracked(t *testing.T) {
	dir := newRepo(t)
	writeGitTestFile(t, filepath.Join(dir, "big.txt"), strings.Repeat("a", int(filetype.MaxTextSize)+1))
	writeGitTestFile(t, filepath.Join(dir, "empty.txt"), "")
	svc := New()
	changes := statusOf(t, svc, dir)

	bigDiff, err := diffOf(t, svc, dir, findChange(t, changes, "big.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !bigDiff.TooLarge || len(bigDiff.Hunks) != 0 {
		t.Fatalf("big diff = %+v, want TooLarge with no hunks", bigDiff)
	}
	emptyDiff, err := diffOf(t, svc, dir, findChange(t, changes, "empty.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if emptyDiff.Binary || emptyDiff.TooLarge || len(emptyDiff.Hunks) != 0 {
		t.Fatalf("empty diff = %+v, want no hunks", emptyDiff)
	}
}

func TestParseUnifiedDiffEdgeCases(t *testing.T) {
	raw := strings.Join([]string{
		"diff --git a/x.txt b/x.txt",
		"--- a/x.txt",
		"+++ b/x.txt",
		"@@ -1 +1,2 @@",
		" same",
		"+added",
		`\ No newline at end of file`,
		"@@ -10,0 +11,0 @@",
		"? unknown",
	}, "\n")
	diff := parseUnifiedDiff("modified", "x.txt", raw)
	if len(diff.Hunks) != 2 {
		t.Fatalf("hunks = %+v, want 2", diff.Hunks)
	}
	h := diff.Hunks[0]
	if h.OldStart != 1 || h.OldLines != 1 || h.NewStart != 1 || h.NewLines != 2 || h.Header != "@@ -1 +1,2 @@" {
		t.Fatalf("first hunk = %+v", h)
	}
	if len(h.Lines) != 3 {
		t.Fatalf("first hunk lines = %+v, want 3", h.Lines)
	}
	if h.Lines[0].Kind != "context" || *h.Lines[0].OldLine != 1 || *h.Lines[0].NewLine != 1 {
		t.Fatalf("context line = %+v", h.Lines[0])
	}
	if h.Lines[1].Kind != "add" || h.Lines[1].OldLine != nil || *h.Lines[1].NewLine != 2 || h.Lines[1].Text != "added" {
		t.Fatalf("add line = %+v", h.Lines[1])
	}
	if h.Lines[2].Kind != "meta" || !strings.Contains(h.Lines[2].Text, "No newline") {
		t.Fatalf("meta line = %+v", h.Lines[2])
	}
	h2 := diff.Hunks[1]
	if h2.OldStart != 10 || h2.OldLines != 0 || h2.NewStart != 11 || h2.NewLines != 0 || len(h2.Lines) != 1 || h2.Lines[0].Kind != "meta" {
		t.Fatalf("second hunk = %+v", h2)
	}

	empty := parseUnifiedDiff("modified", "x.txt", "")
	if len(empty.Hunks) != 0 || empty.Hunks == nil {
		t.Fatalf("empty diff = %+v, want empty non-nil hunks", empty)
	}
}

func TestDiffDoesNotExecuteRepoCommands(t *testing.T) {
	dir := newRepo(t)
	scripts := t.TempDir()
	marker := filepath.Join(scripts, "marker")
	evil := filepath.Join(scripts, "evil.sh")
	script := "#!/bin/sh\necho pwned > \"$MARKER\"\nexit 0\n"
	if err := os.WriteFile(evil, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MARKER", marker)

	writeGitTestFile(t, filepath.Join(dir, ".gitattributes"), "*.txt diff=evil\n")
	writeGitTestFile(t, filepath.Join(dir, "file.txt"), "v1\n")
	gitCmd(t, dir, "add", "-A")
	gitCmd(t, dir, "commit", "-m", "add diff driver attrs")
	gitCmd(t, dir, "config", "diff.evil.command", evil)
	gitCmd(t, dir, "config", "diff.evil.textconv", evil)
	writeGitTestFile(t, filepath.Join(dir, "file.txt"), "v2\n")

	svc := New()
	change := findChange(t, statusOf(t, svc, dir), "file.txt")
	diff, err := diffOf(t, svc, dir, change)
	if err != nil {
		t.Fatal(err)
	}
	if len(diff.Hunks) == 0 {
		t.Fatalf("Diff = %+v, want hunks", diff)
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("external diff command executed: marker stat error = %v", err)
	}
}
