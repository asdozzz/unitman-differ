package search

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/asdozzz/unitman-differ/internal/filetype"
	"github.com/asdozzz/unitman-differ/internal/safefs"
)

func openSearchRoot(t *testing.T, dir string) *safefs.Root {
	t.Helper()
	root, err := safefs.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return root
}

func writeSearchTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSearchNameAndContent(t *testing.T) {
	dir := t.TempDir()
	writeSearchTestFile(t, filepath.Join(dir, "README.md"), "Hello World\nsecond line with Needle here\nthird line\n")
	writeSearchTestFile(t, filepath.Join(dir, "NeedleFile.txt"), "needle in content too\n")
	roots := []Root{{ProjectID: "p1", ProjectName: "Project One", FS: openSearchRoot(t, dir)}}
	results, truncated := Search(context.Background(), roots, "nEeDlE", 10)
	if truncated {
		t.Fatal("truncated = true, want false")
	}
	var nameResult, contentResult *Result
	for i := range results {
		r := &results[i]
		switch {
		case r.Kind == "name" && r.Path == "NeedleFile.txt":
			nameResult = r
		case r.Kind == "content" && r.Path == "README.md":
			contentResult = r
		case r.Path == "NeedleFile.txt":
			t.Errorf("name-matched file should not also produce content result: %+v", *r)
		}
	}
	if nameResult == nil || nameResult.ProjectID != "p1" || nameResult.ProjectName != "Project One" {
		t.Fatalf("name result = %+v, want NeedleFile.txt in Project One", nameResult)
	}
	if contentResult == nil || contentResult.Line != 2 || !strings.Contains(contentResult.Text, "Needle") {
		t.Fatalf("content result = %+v, want README.md line 2 snippet with Needle", contentResult)
	}
}

func TestSearchAcrossProjects(t *testing.T) {
	dirA, dirB := t.TempDir(), t.TempDir()
	writeSearchTestFile(t, filepath.Join(dirA, "a.txt"), "shared value")
	writeSearchTestFile(t, filepath.Join(dirB, "b.txt"), "shared value")
	roots := []Root{
		{ProjectID: "a", ProjectName: "Alpha", FS: openSearchRoot(t, dirA)},
		{ProjectID: "b", ProjectName: "Beta", FS: openSearchRoot(t, dirB)},
	}
	results, truncated := Search(context.Background(), roots, "shared", 10)
	if truncated || len(results) != 2 {
		t.Fatalf("Search() = %d results, truncated=%v, want 2 non-truncated", len(results), truncated)
	}
	got := map[string]Result{}
	for _, r := range results {
		got[r.ProjectID] = r
	}
	if got["a"].ProjectName != "Alpha" || got["a"].Path != "a.txt" {
		t.Fatalf("project a result = %+v", got["a"])
	}
	if got["b"].ProjectName != "Beta" || got["b"].Path != "b.txt" {
		t.Fatalf("project b result = %+v", got["b"])
	}
}

func TestSearchSkipsBinaryLargeAndIgnored(t *testing.T) {
	dir := t.TempDir()
	writeSearchTestFile(t, filepath.Join(dir, ".git", "config"), "needle")
	writeSearchTestFile(t, filepath.Join(dir, "node_modules", "mod.txt"), "needle")
	writeSearchTestFile(t, filepath.Join(dir, "vendor", "v.txt"), "needle")
	writeSearchTestFile(t, filepath.Join(dir, "bin.dat"), "\x00needle")
	writeSearchTestFile(t, filepath.Join(dir, "src", "ok.txt"), "a needle here")
	big := "needle" + strings.Repeat("a", int(filetype.MaxTextSize))
	writeSearchTestFile(t, filepath.Join(dir, "big.txt"), big)
	writeSearchTestFile(t, filepath.Join(dir, "big-needle.txt"), "x")
	gitFileDir := t.TempDir()
	writeSearchTestFile(t, filepath.Join(gitFileDir, ".git"), "gitdir: /outside/private-needle")

	roots := []Root{
		{ProjectID: "p", ProjectName: "P", FS: openSearchRoot(t, dir)},
		{ProjectID: "p2", ProjectName: "P2", FS: openSearchRoot(t, gitFileDir)},
	}
	results, truncated := Search(context.Background(), roots, "needle", 50)
	if truncated {
		t.Fatal("truncated = true, want false")
	}
	got := map[string][]string{}
	for _, r := range results {
		if r.ProjectID == "p2" {
			t.Fatalf("search returned result from project containing regular .git file: %+v", r)
		}
		got[r.Path] = append(got[r.Path], r.Kind)
	}
	wantPaths := []string{"big-needle.txt", "src/ok.txt"}
	if len(got) != len(wantPaths) {
		t.Fatalf("results by path = %v, want only %v", got, wantPaths)
	}
	if len(got["big-needle.txt"]) != 1 || got["big-needle.txt"][0] != "name" {
		t.Fatalf("big-needle.txt results = %v, want [name]", got["big-needle.txt"])
	}
	if len(got["src/ok.txt"]) != 1 || got["src/ok.txt"][0] != "content" {
		t.Fatalf("src/ok.txt results = %v, want [content]", got["src/ok.txt"])
	}
}

func TestSearchLimitAndTruncated(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		writeSearchTestFile(t, filepath.Join(dir, name), "match")
	}
	roots := []Root{{ProjectID: "p", ProjectName: "P", FS: openSearchRoot(t, dir)}}
	results, truncated := Search(context.Background(), roots, "match", 2)
	if len(results) != 2 || !truncated {
		t.Fatalf("limit 2: results=%d truncated=%v, want 2 and true", len(results), truncated)
	}
	results, truncated = Search(context.Background(), roots, "match", 3)
	if len(results) != 3 || truncated {
		t.Fatalf("limit 3: results=%d truncated=%v, want 3 and false", len(results), truncated)
	}
}

func TestSearchCanceledContext(t *testing.T) {
	dir := t.TempDir()
	writeSearchTestFile(t, filepath.Join(dir, "a.txt"), "match")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	results, _ := Search(ctx, []Root{{ProjectID: "p", ProjectName: "P", FS: openSearchRoot(t, dir)}}, "match", 10)
	if len(results) != 0 {
		t.Fatalf("results = %+v, want none for canceled context", results)
	}
}
