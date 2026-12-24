// Package gitview reads git status and diffs without modifying repositories
// or executing repository-configured filters and diff drivers.
package gitview

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// ErrUnsafePath means a diff target was a symlink or otherwise unsafe file.
var ErrUnsafePath = errors.New("unsafe path")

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

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (c contextReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}
