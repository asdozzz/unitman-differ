package gitview

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/asdozzz/unitman-differ/internal/filetype"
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

// Diff returns the diff for one changed file. Untracked files and repositories
// without a HEAD are rendered as fully added files.
func (s *Service) Diff(ctx context.Context, dir string, change FileChange) (Diff, error) {
	diff := Diff{Path: change.Path, Status: change.Status, Hunks: make([]Hunk, 0)}

	headExists := true
	if _, err := s.run(ctx, dir, "rev-parse", "--verify", "--quiet", "HEAD^{commit}"); err != nil {
		if ctx.Err() != nil {
			return Diff{}, ctx.Err()
		}
		headExists = false
	}
	if change.Status == "untracked" || !headExists {
		return diffFromWorktree(dir, diff)
	}

	fullPath := filepath.Join(dir, filepath.FromSlash(change.Path))
	rel, err := filepath.Rel(dir, fullPath)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return Diff{}, fmt.Errorf("invalid change path %q", change.Path)
	}
	raw, err := s.run(ctx, dir, "diff", "--no-color", "--unified=3", "--no-ext-diff", "--no-textconv", "HEAD", "--", change.Path)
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

func diffFromWorktree(dir string, diff Diff) (Diff, error) {
	fullPath := filepath.Join(dir, filepath.FromSlash(diff.Path))
	rel, err := filepath.Rel(dir, fullPath)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return Diff{}, fmt.Errorf("invalid change path %q", diff.Path)
	}
	info, err := os.Stat(fullPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return diff, nil
		}
		return Diff{}, err
	}
	if !info.Mode().IsRegular() {
		return diff, nil
	}
	if info.Size() > filetype.MaxTextSize {
		diff.TooLarge = true
		return diff, nil
	}
	data, err := os.ReadFile(fullPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return diff, nil
		}
		return Diff{}, err
	}
	if !filetype.IsText(data) {
		diff.Binary = true
		return diff, nil
	}
	lines := splitNewFileLines(string(data))
	if len(lines) == 0 {
		return diff, nil
	}
	hunk := Hunk{
		OldStart: 0,
		OldLines: 0,
		NewStart: 1,
		NewLines: len(lines),
		Header:   fmt.Sprintf("@@ -0,0 +1,%d @@", len(lines)),
		Lines:    make([]Line, 0, len(lines)),
	}
	for i, text := range lines {
		lineNumber := i + 1
		hunk.Lines = append(hunk.Lines, Line{Kind: "add", NewLine: &lineNumber, Text: text})
	}
	diff.Hunks = append(diff.Hunks, hunk)
	return diff, nil
}

func splitNewFileLines(text string) []string {
	if text == "" {
		return nil
	}
	text = strings.TrimSuffix(text, "\n")
	return strings.Split(text, "\n")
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
