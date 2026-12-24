// Package gitview reads git status and diffs without modifying repositories.
package gitview

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
)

// Service runs read-only git commands.
type Service struct{}

// New returns a git service.
func New() *Service {
	return &Service{}
}

// FileChange describes one changed path from git status.
type FileChange struct {
	Path     string
	Status   string
	Staged   bool
	Unstaged bool
}

// Branch returns the current branch name, or the short HEAD hash when HEAD is
// detached. It returns an empty string when neither can be determined.
func (s *Service) Branch(ctx context.Context, dir string) string {
	if out, err := s.run(ctx, dir, "symbolic-ref", "--quiet", "--short", "HEAD"); err == nil {
		if name := strings.TrimSpace(string(out)); name != "" {
			return name
		}
	}
	if out, err := s.run(ctx, dir, "rev-parse", "--quiet", "--short", "HEAD"); err == nil {
		return strings.TrimSpace(string(out))
	}
	return ""
}

// Status returns staged, unstaged, untracked, deleted and conflicted changes.
// Ignored files are omitted.
func (s *Service) Status(ctx context.Context, dir string) ([]FileChange, error) {
	out, err := s.run(ctx, dir, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames")
	if err != nil {
		return nil, err
	}
	changes := make([]FileChange, 0)
	for _, record := range bytes.Split(out, []byte{0}) {
		if len(record) == 0 {
			continue
		}
		if len(record) < 4 || record[2] != ' ' {
			return nil, fmt.Errorf("unexpected git status record %q", record)
		}
		xy := string(record[:2])
		changes = append(changes, FileChange{
			Path:     string(record[3:]),
			Status:   statusFromXY(xy),
			Staged:   xy[0] != ' ' && xy[0] != '?',
			Unstaged: xy[1] != ' ',
		})
	}
	sort.Slice(changes, func(i, j int) bool {
		return changes[i].Path < changes[j].Path
	})
	return changes, nil
}

func statusFromXY(xy string) string {
	switch xy {
	case "??":
		return "untracked"
	case "DD", "AU", "UD", "UA", "DU", "AA", "UU":
		return "conflict"
	}
	if strings.ContainsRune(xy, 'A') {
		return "added"
	}
	if strings.ContainsRune(xy, 'D') {
		return "deleted"
	}
	return "modified"
}

func gitBaseArgs(dir string) []string {
	return []string{
		"-C", dir,
		"-c", "safe.directory=" + dir,
		"-c", "core.fsmonitor=false",
		"-c", "core.quotepath=false",
		"-c", "core.pager=cat",
	}
}

func gitEnv() []string {
	env := os.Environ()
	env = setEnv(env, "GIT_OPTIONAL_LOCKS", "0")
	env = setEnv(env, "GIT_TERMINAL_PROMPT", "0")
	env = setEnv(env, "GIT_CONFIG_NOSYSTEM", "1")
	env = setEnv(env, "GIT_CONFIG_GLOBAL", os.DevNull)
	env = setEnv(env, "GIT_LITERAL_PATHSPECS", "1")
	env = setEnv(env, "LC_ALL", "C")
	return env
}

func setEnv(env []string, key, value string) []string {
	prefix := key + "="
	filtered := make([]string, 0, len(env)+1)
	for _, item := range env {
		if !strings.HasPrefix(item, prefix) {
			filtered = append(filtered, item)
		}
	}
	return append(filtered, prefix+value)
}

func (s *Service) run(ctx context.Context, dir string, args ...string) ([]byte, error) {
	fullArgs := append(gitBaseArgs(dir), args...)
	cmd := exec.CommandContext(ctx, "git", fullArgs...)
	cmd.Env = gitEnv()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		message := strings.TrimSpace(stderr.String())
		if message != "" {
			return nil, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, message)
		}
		return nil, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return out, nil
}
