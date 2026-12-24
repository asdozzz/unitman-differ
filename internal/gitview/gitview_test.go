package gitview

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/asdozzz/unitman-differ/internal/safefs"
)

func openGitRoot(t *testing.T, dir string) *safefs.Root {
	t.Helper()
	root, err := safefs.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return root
}

func writeGitTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func gitCmd(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func newEmptyRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitCmd(t, dir, "init", "-b", "main")
	gitCmd(t, dir, "config", "user.name", "test")
	gitCmd(t, dir, "config", "user.email", "test@example.com")
	return dir
}

func newRepo(t *testing.T) string {
	t.Helper()
	dir := newEmptyRepo(t)
	writeGitTestFile(t, filepath.Join(dir, "README.md"), "init\n")
	gitCmd(t, dir, "add", "README.md")
	gitCmd(t, dir, "commit", "-m", "init")
	return dir
}

func changesByPath(changes []FileChange) map[string]FileChange {
	out := make(map[string]FileChange, len(changes))
	for _, change := range changes {
		out[change.Path] = change
	}
	return out
}

func TestBranch(t *testing.T) {
	svc := New()
	repo := newRepo(t)
	if got := svc.Branch(context.Background(), repo); got != "main" {
		t.Fatalf("Branch() = %q, want main", got)
	}

	unborn := newEmptyRepo(t)
	if got := svc.Branch(context.Background(), unborn); got != "main" {
		t.Fatalf("Branch(unborn) = %q, want main", got)
	}

	gitCmd(t, repo, "checkout", "--detach", "HEAD")
	want := strings.TrimSpace(gitCmd(t, repo, "rev-parse", "--short", "HEAD"))
	if got := svc.Branch(context.Background(), repo); got != want || got == "" {
		t.Fatalf("Branch(detached) = %q, want %q", got, want)
	}
}

func TestStatusParsesAllStates(t *testing.T) {
	dir := newEmptyRepo(t)
	for _, name := range []string{"modified-unstaged.txt", "staged-modified.txt", "both.txt", "deleted.txt"} {
		writeGitTestFile(t, filepath.Join(dir, name), "v1\n")
	}
	gitCmd(t, dir, "add", "-A")
	gitCmd(t, dir, "commit", "-m", "init")

	writeGitTestFile(t, filepath.Join(dir, "modified-unstaged.txt"), "v2\n")
	writeGitTestFile(t, filepath.Join(dir, "staged-modified.txt"), "v2\n")
	gitCmd(t, dir, "add", "staged-modified.txt")
	writeGitTestFile(t, filepath.Join(dir, "both.txt"), "v2\n")
	gitCmd(t, dir, "add", "both.txt")
	writeGitTestFile(t, filepath.Join(dir, "both.txt"), "v3\n")
	writeGitTestFile(t, filepath.Join(dir, "staged-new.txt"), "new\n")
	gitCmd(t, dir, "add", "staged-new.txt")
	if err := os.Remove(filepath.Join(dir, "deleted.txt")); err != nil {
		t.Fatal(err)
	}
	writeGitTestFile(t, filepath.Join(dir, "untracked-dir", "nested.txt"), "nested\n")

	svc := New()
	changes, err := svc.Status(context.Background(), dir, openGitRoot(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 6 {
		t.Fatalf("Status() = %+v, want 6 changes", changes)
	}
	byPath := changesByPath(changes)
	tests := []struct {
		path     string
		status   string
		staged   bool
		unstaged bool
	}{
		{path: "modified-unstaged.txt", status: "modified", unstaged: true},
		{path: "staged-modified.txt", status: "modified", staged: true},
		{path: "both.txt", status: "modified", staged: true, unstaged: true},
		{path: "staged-new.txt", status: "added", staged: true},
		{path: "deleted.txt", status: "deleted", unstaged: true},
		{path: "untracked-dir/nested.txt", status: "untracked", unstaged: true},
	}
	for _, tt := range tests {
		got, ok := byPath[tt.path]
		if !ok {
			t.Errorf("missing change for %s", tt.path)
			continue
		}
		if got.Status != tt.status || got.Staged != tt.staged || got.Unstaged != tt.unstaged {
			t.Errorf("change %s = %+v, want status=%q staged=%v unstaged=%v", tt.path, got, tt.status, tt.staged, tt.unstaged)
		}
	}
	for i := 1; i < len(changes); i++ {
		if changes[i-1].Path > changes[i].Path {
			t.Errorf("changes not sorted: %q before %q", changes[i-1].Path, changes[i].Path)
		}
	}
}

func TestStatusSkipsIgnored(t *testing.T) {
	dir := newEmptyRepo(t)
	writeGitTestFile(t, filepath.Join(dir, ".gitignore"), "ignored.txt\n")
	gitCmd(t, dir, "add", ".gitignore")
	gitCmd(t, dir, "commit", "-m", "ignore")
	writeGitTestFile(t, filepath.Join(dir, "ignored.txt"), "ignored\n")
	changes, err := New().Status(context.Background(), dir, openGitRoot(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 0 {
		t.Fatalf("Status() = %+v, want no changes", changes)
	}
}

func TestStatusUnbornRepo(t *testing.T) {
	dir := newEmptyRepo(t)
	writeGitTestFile(t, filepath.Join(dir, "staged.txt"), "staged\n")
	gitCmd(t, dir, "add", "staged.txt")
	writeGitTestFile(t, filepath.Join(dir, "untracked.txt"), "untracked\n")
	changes, err := New().Status(context.Background(), dir, openGitRoot(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	byPath := changesByPath(changes)
	got, ok := byPath["staged.txt"]
	if !ok || got.Status != "added" || !got.Staged || got.Unstaged {
		t.Errorf("staged.txt = %+v (present=%v), want added staged", got, ok)
	}
	got, ok = byPath["untracked.txt"]
	if !ok || got.Status != "untracked" || got.Staged || !got.Unstaged {
		t.Errorf("untracked.txt = %+v (present=%v), want untracked unstaged", got, ok)
	}
}

func TestGitCommandEnvironmentIsReadOnly(t *testing.T) {
	env := gitEnv()
	for _, want := range []string{
		"GIT_OPTIONAL_LOCKS=0",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_LITERAL_PATHSPECS=1",
	} {
		if !containsString(env, want) {
			t.Errorf("gitEnv() missing %q", want)
		}
	}
	dir := "/tmp/project"
	args := gitBaseArgs(dir)
	for _, want := range []string{"-C", dir, "safe.directory=" + dir, "core.fsmonitor=false"} {
		if !containsString(args, want) {
			t.Errorf("gitBaseArgs() = %v, missing %q", args, want)
		}
	}
}

func containsString(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}
