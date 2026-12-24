// Package workspace provides safe, read-only access to projects below a root
// directory.
package workspace

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

var (
	// ErrInvalidPath means a requested project or path would escape the
	// workspace or points at forbidden metadata such as .git.
	ErrInvalidPath = errors.New("invalid path")
	// ErrWrongType means a file was requested where a directory was expected
	// (or the other way around).
	ErrWrongType = errors.New("wrong file type")
)

// Project describes a browsable project inside the workspace.
type Project struct {
	ID     string
	Name   string
	Dir    string
	HasGit bool
}

// Entry describes one directory entry relative to a project root.
type Entry struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Type string `json:"type"`
	Size int64  `json:"size,omitempty"`
}

// Workspace is a read-only view over a root directory.
type Workspace struct {
	Root     string
	rootReal string
}

// Open validates dir and creates a workspace rooted there.
func Open(dir string) (*Workspace, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve workspace %q: %w", dir, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("stat workspace %q: %w", dir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("workspace %q is not a directory", dir)
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, fmt.Errorf("resolve workspace symlinks %q: %w", dir, err)
	}
	return &Workspace{Root: abs, rootReal: real}, nil
}

func hasGit(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

// Projects lists top-level project directories, or the single project rooted
// at the workspace itself when that root is a git repository.
func (w *Workspace) Projects() ([]Project, error) {
	if hasGit(w.Root) {
		return []Project{{
			ID:     ".",
			Name:   projectNameForRoot(w.Root),
			Dir:    w.Root,
			HasGit: true,
		}}, nil
	}

	entries, err := os.ReadDir(w.Root)
	if err != nil {
		return nil, fmt.Errorf("read workspace %q: %w", w.Root, err)
	}
	projects := make([]Project, 0)
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") || entry.Type()&os.ModeSymlink != 0 || !entry.IsDir() {
			continue
		}
		dir := filepath.Join(w.Root, name)
		projects = append(projects, Project{
			ID:     name,
			Name:   name,
			Dir:    dir,
			HasGit: hasGit(dir),
		})
	}
	sort.Slice(projects, func(i, j int) bool {
		li, lj := strings.ToLower(projects[i].Name), strings.ToLower(projects[j].Name)
		if li != lj {
			return li < lj
		}
		return projects[i].Name < projects[j].Name
	})
	return projects, nil
}

func projectNameForRoot(root string) string {
	name := filepath.Base(root)
	if name == "." || name == string(filepath.Separator) || name == "" {
		return "workspace"
	}
	return name
}

// Project resolves one project ID from Projects.
func (w *Workspace) Project(id string) (Project, error) {
	if hasGit(w.Root) {
		if id != "." {
			return Project{}, ErrInvalidPath
		}
		return Project{
			ID:     ".",
			Name:   projectNameForRoot(w.Root),
			Dir:    w.Root,
			HasGit: true,
		}, nil
	}

	if id == "" || id == "." || id == ".." || strings.HasPrefix(id, ".") ||
		strings.ContainsAny(id, `/\`) || strings.ContainsRune(id, 0) {
		return Project{}, ErrInvalidPath
	}
	dir := filepath.Join(w.Root, id)
	info, err := os.Lstat(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Project{}, fmt.Errorf("project %q: %w", id, fs.ErrNotExist)
		}
		return Project{}, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return Project{}, ErrInvalidPath
	}
	return Project{ID: id, Name: id, Dir: dir, HasGit: hasGit(dir)}, nil
}

func cleanRelPath(relPath string) (string, error) {
	if strings.ContainsRune(relPath, 0) || strings.HasPrefix(relPath, "/") {
		return "", ErrInvalidPath
	}
	clean := path.Clean(relPath)
	if clean == "." {
		clean = ""
	}
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", ErrInvalidPath
	}
	for _, segment := range strings.Split(clean, "/") {
		if segment == ".git" {
			return "", ErrInvalidPath
		}
	}
	return clean, nil
}

// Resolve returns the absolute, symlink-resolved path of relPath inside the
// project. Paths outside the workspace, paths containing .git segments, and
// paths whose final component is a symlink are rejected.
func (w *Workspace) Resolve(projectID, relPath string) (string, error) {
	project, err := w.Project(projectID)
	if err != nil {
		return "", err
	}
	return w.resolveProjectPath(project, relPath)
}

func (w *Workspace) resolveProjectPath(project Project, relPath string) (string, error) {
	clean, err := cleanRelPath(relPath)
	if err != nil {
		return "", err
	}
	joined := filepath.Join(project.Dir, filepath.FromSlash(clean))
	resolved, err := filepath.EvalSymlinks(joined)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("file %q: %w", relPath, fs.ErrNotExist)
		}
		return "", fmt.Errorf("resolve %q: %w", relPath, err)
	}
	relToRoot, err := filepath.Rel(w.rootReal, resolved)
	if err != nil || relToRoot == ".." || strings.HasPrefix(relToRoot, ".."+string(filepath.Separator)) || filepath.IsAbs(relToRoot) {
		return "", ErrInvalidPath
	}
	info, err := os.Lstat(joined)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("file %q: %w", relPath, fs.ErrNotExist)
		}
		return "", err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return "", ErrInvalidPath
	}
	return resolved, nil
}

// ListDir lists one directory inside a project. The returned string is the
// cleaned path relative to the project root.
func (w *Workspace) ListDir(projectID, relPath string) (string, []Entry, error) {
	project, err := w.Project(projectID)
	if err != nil {
		return "", nil, err
	}
	clean, err := cleanRelPath(relPath)
	if err != nil {
		return "", nil, err
	}
	abs, err := w.resolveProjectPath(project, clean)
	if err != nil {
		return "", nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", nil, err
	}
	if !info.IsDir() {
		return "", nil, ErrWrongType
	}

	dirEntries, err := os.ReadDir(abs)
	if err != nil {
		return "", nil, err
	}
	entries := make([]Entry, 0, len(dirEntries))
	for _, entry := range dirEntries {
		name := entry.Name()
		if name == ".git" || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		rel := name
		if clean != "" {
			rel = path.Join(clean, name)
		}
		switch {
		case entry.IsDir():
			entries = append(entries, Entry{Name: name, Path: rel, Type: "dir"})
		case entry.Type().IsRegular():
			fileInfo, err := entry.Info()
			if err != nil {
				continue
			}
			entries = append(entries, Entry{Name: name, Path: rel, Type: "file", Size: fileInfo.Size()})
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		di, dj := entries[i].Type == "dir", entries[j].Type == "dir"
		if di != dj {
			return di
		}
		li, lj := strings.ToLower(entries[i].Name), strings.ToLower(entries[j].Name)
		if li != lj {
			return li < lj
		}
		return entries[i].Name < entries[j].Name
	})
	return clean, entries, nil
}
