// Package search implements literal filename and content search without an
// index, reading directly from the mounted workspace through safe filesystem
// handles.
package search

import (
	"context"
	"io"
	"strings"

	"github.com/asdozzz/unitman-differ/internal/filetype"
	"github.com/asdozzz/unitman-differ/internal/safefs"
)

// Root is one project filesystem to search.
type Root struct {
	ProjectID   string
	ProjectName string
	FS          *safefs.Root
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
	stop := false

	for _, root := range roots {
		if stop || ctx.Err() != nil {
			break
		}
		if root.FS == nil {
			continue
		}

		var walk func(relDir string)
		walk = func(relDir string) {
			if stop || ctx.Err() != nil {
				return
			}
			entries, err := root.FS.ReadDir(relDir)
			if err != nil {
				return
			}
			for _, entry := range entries {
				if stop || ctx.Err() != nil {
					return
				}
				rel := entry.Name
				if relDir != "" {
					rel = relDir + "/" + entry.Name
				}
				if entry.IsDir {
					if filetype.IsSearchSkippedDir(entry.Name) {
						continue
					}
					walk(rel)
					continue
				}
				if !entry.Regular {
					continue
				}

				if strings.Contains(strings.ToLower(entry.Name), lowerQuery) {
					if len(results) >= limit {
						truncated = true
						stop = true
						return
					}
					results = append(results, Result{
						ProjectID:   root.ProjectID,
						ProjectName: root.ProjectName,
						Path:        rel,
						Kind:        "name",
					})
					continue
				}

				if entry.Size > filetype.MaxTextSize {
					continue
				}
				f, info, err := root.FS.Open(rel)
				if err != nil {
					continue
				}
				if !info.Mode().IsRegular() {
					f.Close()
					continue
				}
				data, err := io.ReadAll(io.LimitReader(f, filetype.MaxTextSize+1))
				f.Close()
				if err != nil || int64(len(data)) > filetype.MaxTextSize || !filetype.IsText(data) {
					continue
				}
				for i, line := range strings.Split(string(data), "\n") {
					line = strings.TrimSuffix(line, "\r")
					if !strings.Contains(strings.ToLower(line), lowerQuery) {
						continue
					}
					if len(results) >= limit {
						truncated = true
						stop = true
						return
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
			}
		}
		walk("")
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
