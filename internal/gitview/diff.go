package gitview

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/asdozzz/unitman-differ/internal/filetype"
	"github.com/asdozzz/unitman-differ/internal/safefs"
)

// Line is one line inside a diff hunk.
type Line struct {
	Kind    string `json:"kind"`
	OldLine *int   `json:"old_line,omitempty"`
	NewLine *int   `json:"new_line,omitempty"`
	Text    string `json:"text"`
}

// Hunk is one unified-diff hunk.
type Hunk struct {
	OldStart int    `json:"old_start"`
	OldLines int    `json:"old_lines"`
	NewStart int    `json:"new_start"`
	NewLines int    `json:"new_lines"`
	Header   string `json:"header"`
	Lines    []Line `json:"lines"`
}

// Diff is the rendered change for one file.
type Diff struct {
	Path     string `json:"path"`
	Status   string `json:"status"`
	Binary   bool   `json:"binary"`
	TooLarge bool   `json:"too_large"`
	Hunks    []Hunk `json:"hunks"`
}

var hunkHeaderRe = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

type fileContent struct {
	exists   bool
	tooLarge bool
	binary   bool
	data     []byte
}

// Diff returns the diff for one changed file. Untracked files and repositories
// without a HEAD are rendered as fully added files. Repository clean/process
// filters and diff drivers are never invoked.
func (s *Service) Diff(ctx context.Context, dir string, change FileChange, worktree *safefs.Root) (Diff, error) {
	diff := Diff{Path: change.Path, Status: change.Status, Hunks: make([]Hunk, 0)}
	if worktree == nil {
		return Diff{}, fmt.Errorf("nil worktree")
	}
	if _, err := safefs.CleanRel(change.Path); err != nil {
		return Diff{}, fmt.Errorf("%w: %v", ErrUnsafePath, err)
	}

	headExists := true
	if _, err := s.run(ctx, dir, "rev-parse", "--verify", "--quiet", "HEAD^{commit}"); err != nil {
		if ctx.Err() != nil {
			return Diff{}, ctx.Err()
		}
		headExists = false
	}

	var base fileContent
	var err error
	if headExists {
		base, err = s.readHeadContent(ctx, dir, change.Path)
		if err != nil {
			return Diff{}, err
		}
	}
	current, err := readWorktreeContent(ctx, worktree, change.Path)
	if err != nil {
		return Diff{}, err
	}

	if base.tooLarge || current.tooLarge {
		diff.TooLarge = true
		return diff, nil
	}
	if base.binary || current.binary {
		diff.Binary = true
		return diff, nil
	}
	if bytes.Equal(base.data, current.data) {
		return diff, nil
	}

	raw, err := runNoIndexDiff(ctx, base.data, current.data)
	if err != nil {
		return Diff{}, err
	}
	rawText := string(raw)
	for _, line := range strings.Split(rawText, "\n") {
		if strings.HasPrefix(line, "Binary files ") || strings.HasPrefix(line, "GIT binary patch") {
			diff.Binary = true
			return diff, nil
		}
	}
	return parseUnifiedDiff(change.Status, change.Path, rawText), nil
}

func readWorktreeContent(ctx context.Context, worktree *safefs.Root, rel string) (fileContent, error) {
	f, info, err := worktree.Open(rel)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fileContent{}, nil
		}
		if errors.Is(err, safefs.ErrInvalidPath) {
			return fileContent{}, fmt.Errorf("%w: %v", ErrUnsafePath, err)
		}
		return fileContent{}, err
	}
	defer f.Close()
	if !info.Mode().IsRegular() {
		return fileContent{}, fmt.Errorf("%w: not a regular file", ErrUnsafePath)
	}
	if info.Size() > filetype.MaxTextSize {
		return fileContent{exists: true, tooLarge: true}, nil
	}
	data, err := io.ReadAll(io.LimitReader(contextReader{ctx: ctx, r: f}, filetype.MaxTextSize+1))
	if err != nil {
		return fileContent{}, err
	}
	if int64(len(data)) > filetype.MaxTextSize {
		return fileContent{exists: true, tooLarge: true}, nil
	}
	if !filetype.IsText(data) {
		return fileContent{exists: true, binary: true}, nil
	}
	return fileContent{exists: true, data: data}, nil
}

func (s *Service) readHeadContent(ctx context.Context, dir, rel string) (fileContent, error) {
	out, err := s.run(ctx, dir, "ls-tree", "-z", "HEAD", "--", rel)
	if err != nil {
		return fileContent{}, err
	}
	var oid string
	for _, record := range bytes.Split(out, []byte{0}) {
		if len(record) == 0 {
			continue
		}
		tab := bytes.IndexByte(record, '\t')
		if tab < 0 {
			continue
		}
		fields := strings.Fields(string(record[:tab]))
		if len(fields) < 3 {
			continue
		}
		if string(record[tab+1:]) != rel {
			continue
		}
		if fields[1] != "blob" {
			return fileContent{}, nil
		}
		oid = fields[2]
		break
	}
	if oid == "" {
		return fileContent{}, nil
	}
	sizeOut, err := s.run(ctx, dir, "cat-file", "-s", oid)
	if err != nil {
		return fileContent{}, err
	}
	size, err := strconv.ParseInt(strings.TrimSpace(string(sizeOut)), 10, 64)
	if err != nil {
		return fileContent{}, fmt.Errorf("parse blob size: %w", err)
	}
	if size > filetype.MaxTextSize {
		return fileContent{exists: true, tooLarge: true}, nil
	}
	data, err := s.run(ctx, dir, "cat-file", "blob", oid)
	if err != nil {
		return fileContent{}, err
	}
	if int64(len(data)) > filetype.MaxTextSize {
		return fileContent{exists: true, tooLarge: true}, nil
	}
	if !filetype.IsText(data) {
		return fileContent{exists: true, binary: true}, nil
	}
	return fileContent{exists: true, data: data}, nil
}

func noRepoGitEnv(ceiling string) []string {
	env := make([]string, 0, len(os.Environ())+6)
	for _, item := range os.Environ() {
		if strings.HasPrefix(item, "GIT_") {
			continue
		}
		env = append(env, item)
	}
	return append(env,
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_ATTR_NOSYSTEM=1",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_OPTIONAL_LOCKS=0",
		"GIT_CEILING_DIRECTORIES="+ceiling,
	)
}

func runNoIndexDiff(ctx context.Context, oldData, newData []byte) ([]byte, error) {
	tmp, err := os.MkdirTemp("", "unitman-diff-")
	if err != nil {
		return nil, fmt.Errorf("create diff temp dir: %w", err)
	}
	defer os.RemoveAll(tmp)
	if err := os.WriteFile(filepath.Join(tmp, "old"), oldData, 0o600); err != nil {
		return nil, fmt.Errorf("write diff base: %w", err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "new"), newData, 0o600); err != nil {
		return nil, fmt.Errorf("write diff target: %w", err)
	}
	cmd := exec.CommandContext(ctx, "git",
		"--no-pager", "diff", "--no-index", "--no-color", "--unified=3",
		"--no-ext-diff", "--no-textconv", "--", "old", "new")
	cmd.Dir = tmp
	cmd.Env = noRepoGitEnv(filepath.Dir(tmp))
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			return stdout.Bytes(), nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		message := strings.TrimSpace(stderr.String())
		if message != "" {
			return nil, fmt.Errorf("git diff --no-index: %w: %s", err, message)
		}
		return nil, fmt.Errorf("git diff --no-index: %w", err)
	}
	return stdout.Bytes(), nil
}

func parseUnifiedDiff(status, path, raw string) Diff {
	diff := Diff{Path: path, Status: status, Hunks: make([]Hunk, 0)}
	var current *Hunk
	oldLine, newLine := 0, 0
	for _, line := range strings.Split(raw, "\n") {
		if m := hunkHeaderRe.FindStringSubmatch(line); m != nil {
			oldStart, _ := strconv.Atoi(m[1])
			oldLines := 1
			if m[2] != "" {
				oldLines, _ = strconv.Atoi(m[2])
			}
			newStart, _ := strconv.Atoi(m[3])
			newLines := 1
			if m[4] != "" {
				newLines, _ = strconv.Atoi(m[4])
			}
			diff.Hunks = append(diff.Hunks, Hunk{
				OldStart: oldStart,
				OldLines: oldLines,
				NewStart: newStart,
				NewLines: newLines,
				Header:   line,
				Lines:    make([]Line, 0),
			})
			current = &diff.Hunks[len(diff.Hunks)-1]
			oldLine, newLine = oldStart, newStart
			continue
		}
		if current == nil || line == "" {
			continue
		}
		switch line[0] {
		case '+':
			n := newLine
			newLine++
			current.Lines = append(current.Lines, Line{Kind: "add", NewLine: &n, Text: line[1:]})
		case '-':
			o := oldLine
			oldLine++
			current.Lines = append(current.Lines, Line{Kind: "del", OldLine: &o, Text: line[1:]})
		case ' ':
			o, n := oldLine, newLine
			oldLine++
			newLine++
			current.Lines = append(current.Lines, Line{Kind: "context", OldLine: &o, NewLine: &n, Text: line[1:]})
		case '\\':
			current.Lines = append(current.Lines, Line{
				Kind: "meta",
				Text: strings.TrimSpace(strings.TrimPrefix(line, `\`)),
			})
		default:
			current.Lines = append(current.Lines, Line{Kind: "meta", Text: line})
		}
	}
	return diff
}
