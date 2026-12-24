// Package search implements literal filename and content search without an
// index, reading directly from the mounted workspace.
package search

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/asdozzz/unitman-differ/internal/filetype"
)

// Root is one project directory to search.
type Root struct {
	ProjectID   string
	ProjectName string
	Dir         string
}

// Result is one filename or content match.
type Result struct {
	ProjectID   string `json:"project"`
	ProjectName string `json:"project_name"`
	Path        string `json:"path"`
	Kind        string `json:"kind"`
	Line        int    `json:"line,omitempty"`
	Text        string `json:"text,omitempty"`
}

// Search scans roots for query in file names and UTF-8 contents. Results are
// limited; truncated reports that at least one more match existed.
func Search(ctx context.Context, roots []Root, query string, limit int) ([]Result, bool) {
	results := make([]Result, 0)
	if query == "" || limit <= 0 {
		return results, false
	}
	lowerQuery := strings.ToLower(query)
	truncated := false

	for _, root := range roots {
		if ctx.Err() != nil {
			break
		}
		_ = filepath.WalkDir(root.Dir, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				if p == root.Dir {
					return walkErr
				}
				return nil
			}
			if ctx.Err() != nil {
				return fs.SkipAll
			}
			if p == root.Dir {
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			if d.IsDir() {
				if filetype.IsSearchSkippedDir(d.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			rel, err := filepath.Rel(root.Dir, p)
			if err != nil {
				return nil
			}
			rel = filepath.ToSlash(rel)
			if strings.Contains(strings.ToLower(filepath.Base(p)), lowerQuery) {
				if len(results) >= limit {
					truncated = true
					return fs.SkipAll
				}
				results = append(results, Result{
					ProjectID:   root.ProjectID,
					ProjectName: root.ProjectName,
					Path:        rel,
					Kind:        "name",
				})
				return nil
			}
			info, err := d.Info()
			if err != nil || info.Size() > filetype.MaxTextSize {
				return nil
			}
			data, err := os.ReadFile(p)
			if err != nil || !filetype.IsText(data) {
				return nil
			}
			for i, line := range strings.Split(string(data), "\n") {
				line = strings.TrimSuffix(line, "\r")
				if !strings.Contains(strings.ToLower(line), lowerQuery) {
					continue
				}
				if len(results) >= limit {
					truncated = true
					return fs.SkipAll
				}
				snippet := strings.ReplaceAll(line, "\t", " ")
				results = append(results, Result{
					ProjectID:   root.ProjectID,
					ProjectName: root.ProjectName,
					Path:        rel,
					Kind:        "content",
					Line:        i + 1,
					Text:        truncateRunes(snippet, 300),
				})
			}
			return nil
		})
		if truncated || ctx.Err() != nil {
			break
		}
	}
	return results, truncated
}

func truncateRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	if max <= 1 {
		return string(runes[:max])
	}
	return string(runes[:max-1]) + "…"
}
