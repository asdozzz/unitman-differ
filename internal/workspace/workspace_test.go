package workspace

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mkdirTest(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestOpenValidatesRoot(t *testing.T) {
	if _, err := Open(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("Open(missing) error = nil, want error")
	}
	file := filepath.Join(t.TempDir(), "file.txt")
	writeTestFile(t, file, "x")
	if _, err := Open(file); err == nil {
		t.Fatal("Open(file) error = nil, want error")
	}
}

func TestProjectsMulti(t *testing.T) {
	root := t.TempDir()
	mkdirTest(t, filepath.Join(root, "backend", ".git"))
	mkdirTest(t, filepath.Join(root, "frontend"))
	mkdirTest(t, filepath.Join(root, ".hidden"))
	writeTestFile(t, filepath.Join(root, "README.md"), "root file")

	w, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	projects, err := w.Projects()
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 2 {
		t.Fatalf("Projects() returned %+v, want 2 projects", projects)
	}
	if projects[0].ID != "backend" || projects[0].Name != "backend" || !projects[0].HasGit {
		t.Fatalf("projects[0] = %+v, want backend git project", projects[0])
	}
	if projects[0].Dir != filepath.Join(w.Root, "backend") {
		t.Fatalf("projects[0].Dir = %q, want %q", projects[0].Dir, filepath.Join(w.Root, "backend"))
	}
	if projects[1].ID != "frontend" || projects[1].Name != "frontend" || projects[1].HasGit {
		t.Fatalf("projects[1] = %+v, want frontend non-git project", projects[1])
	}
}

func TestProjectsSingleRepo(t *testing.T) {
	root := t.TempDir()
	mkdirTest(t, filepath.Join(root, ".git"))
	mkdirTest(t, filepath.Join(root, "subdir"))

	w, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	projects, err := w.Projects()
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 1 {
		t.Fatalf("Projects() returned %+v, want one project", projects)
	}
	p := projects[0]
	if p.ID != "." || p.Name != filepath.Base(root) || !p.HasGit || p.Dir != w.Root {
		t.Fatalf("project = %+v, want single repo with id '.'", p)
	}
}

func TestProjectRejectsInvalidIDs(t *testing.T) {
	root := t.TempDir()
	mkdirTest(t, filepath.Join(root, ".hidden"))
	mkdirTest(t, filepath.Join(root, "good"))
	w, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"", "..", ".git", "../x", ".hidden", "good/sub", "missing"} {
		_, err := w.Project(id)
		if err == nil {
			t.Errorf("Project(%q) error = nil, want error", id)
			continue
		}
		if !errors.Is(err, ErrInvalidPath) && !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Project(%q) error = %v, want ErrInvalidPath or fs.ErrNotExist", id, err)
		}
	}
	if _, err := w.Project("good"); err != nil {
		t.Fatalf("Project(good) error = %v", err)
	}
}

func TestListDirHidesGitAndSorts(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	mkdirTest(t, filepath.Join(proj, ".git"))
	writeTestFile(t, filepath.Join(proj, ".git", "config"), "secret")
	mkdirTest(t, filepath.Join(proj, "Beta"))
	mkdirTest(t, filepath.Join(proj, "alpha"))
	writeTestFile(t, filepath.Join(proj, "Zeta.txt"), "zzz")
	writeTestFile(t, filepath.Join(proj, "apple.go"), "package main")
	writeTestFile(t, filepath.Join(proj, "alpha", "nested.txt"), "nested")

	w, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	rel, entries, err := w.ListDir("proj", "")
	if err != nil {
		t.Fatal(err)
	}
	if rel != "" {
		t.Fatalf("ListDir rel = %q, want empty", rel)
	}
	wantNames := []string{"alpha", "Beta", "apple.go", "Zeta.txt"}
	if len(entries) != len(wantNames) {
		t.Fatalf("ListDir entries = %+v, want %v", entries, wantNames)
	}
	seen := make(map[string]Entry, len(entries))
	for i, name := range wantNames {
		if entries[i].Name != name {
			t.Fatalf("entries[%d].Name = %q, want %q (all=%+v)", i, entries[i].Name, name, entries)
		}
		seen[name] = entries[i]
	}
	if seen["alpha"].Type != "dir" || seen["alpha"].Path != "alpha" || seen["alpha"].Size != 0 {
		t.Fatalf("alpha entry = %+v", seen["alpha"])
	}
	if seen["apple.go"].Type != "file" || seen["apple.go"].Path != "apple.go" || seen["apple.go"].Size != int64(len("package main")) {
		t.Fatalf("apple.go entry = %+v", seen["apple.go"])
	}
	if _, _, err := w.ListDir("proj", "alpha"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.ListDir("proj", "apple.go"); !errors.Is(err, ErrWrongType) {
		t.Fatalf("ListDir(file) error = %v, want ErrWrongType", err)
	}
	nestedRel, nested, err := w.ListDir("proj", "alpha")
	if err != nil {
		t.Fatal(err)
	}
	if nestedRel != "alpha" || len(nested) != 1 || nested[0].Path != "alpha/nested.txt" {
		t.Fatalf("ListDir(alpha) = %q, %+v", nestedRel, nested)
	}
}

func TestResolveBlocksEscapes(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	writeTestFile(t, filepath.Join(proj, "sub", "ok.txt"), "ok")
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.txt")
	writeTestFile(t, secret, "secret")
	if err := os.Symlink(secret, filepath.Join(proj, "outside-link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(proj, "sub", "ok.txt"), filepath.Join(proj, "inside-link")); err != nil {
		t.Fatal(err)
	}
	mkdirTest(t, filepath.Join(proj, ".git"))
	writeTestFile(t, filepath.Join(proj, ".git", "config"), "secret")
	if err := os.Symlink(".git", filepath.Join(proj, "meta-link")); err != nil {
		t.Fatal(err)
	}

	w, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"../../secret", "/etc/passwd", "foo/../.git/config", ".git/config", "sub/ok.txt\x00", "outside-link", "inside-link", "meta-link/config"} {
		_, err := w.Resolve("proj", rel)
		if !errors.Is(err, ErrInvalidPath) {
			t.Errorf("Resolve(%q) error = %v, want ErrInvalidPath", rel, err)
		}
	}
	got, err := w.Resolve("proj", "sub/ok.txt")
	if err != nil {
		t.Fatalf("Resolve(ok) error = %v", err)
	}
	if got != filepath.Join(proj, "sub", "ok.txt") {
		t.Fatalf("Resolve(ok) = %q, want %q", got, filepath.Join(proj, "sub", "ok.txt"))
	}
	if _, err := w.Resolve("proj", "missing.txt"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Resolve(missing) error = %v, want fs.ErrNotExist", err)
	}
}
