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

	"github.com/asdozzz/unitman-differ/internal/safefs"
)

var (
	// ErrInvalidPath means a requested project or path would escape the
	// workspace or points at forbidden metadata such as .git.
	ErrInvalidPath = safefs.ErrInvalidPath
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
	Root string
	root *safefs.Root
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
	root, err := safefs.Open(abs)
	if err != nil {
		return nil, fmt.Errorf("open workspace %q: %w", dir, err)
	}
	return &Workspace{Root: abs, root: root}, nil
}

// Close releases the workspace root descriptor.
func (w *Workspace) Close() error {
	if w == nil || w.root == nil {
		return nil
	}
	return w.root.Close()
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

func projectPrefix(project Project) string {
	if project.ID == "." {
		return ""
	}
	return project.ID
}

func joinRel(base, rel string) string {
	switch {
	case base == "":
		return rel
	case rel == "":
		return base
	default:
		return base + "/" + rel
	}
}

func cleanRelPath(relPath string) (string, error) {
	return safefs.CleanRel(relPath)
}

// ProjectFS opens the project directory itself as a safe filesystem root.
func (w *Workspace) ProjectFS(projectID string) (*safefs.Root, error) {
	project, err := w.Project(projectID)
	if err != nil {
		return nil, err
	}
	return w.root.Sub(projectPrefix(project))
}

// OpenPath safely opens a file or directory relative to a project root.
// The returned string is the cleaned path relative to the project.
func (w *Workspace) OpenPath(projectID, relPath string) (*os.File, fs.FileInfo, string, error) {
	project, err := w.Project(projectID)
	if err != nil {
		return nil, nil, "", err
	}
	clean, err := cleanRelPath(relPath)
	if err != nil {
		return nil, nil, "", err
	}
	full := joinRel(projectPrefix(project), clean)
	f, info, err := w.root.Open(full)
	if err != nil {
		return nil, nil, "", err
	}
	return f, info, clean, nil
}

// Resolve returns the lexical absolute path of relPath inside the project
// after safely validating every component. Handlers should use OpenPath or
// ProjectFS for actual reads so that validation and opening are not separated.
func (w *Workspace) Resolve(projectID, relPath string) (string, error) {
	project, err := w.Project(projectID)
	if err != nil {
		return "", err
	}
	clean, err := cleanRelPath(relPath)
	if err != nil {
		return "", err
	}
	full := joinRel(projectPrefix(project), clean)
	f, _, err := w.root.Open(full)
	if err != nil {
		return "", err
	}
	f.Close()
	return filepath.Join(project.Dir, filepath.FromSlash(clean)), nil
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
	full := joinRel(projectPrefix(project), clean)
	rawEntries, err := w.root.ReadDir(full)
	if err != nil {
		if errors.Is(err, safefs.ErrNotDir) {
			return "", nil, ErrWrongType
		}
		return "", nil, err
	}
	entries := make([]Entry, 0, len(rawEntries))
	for _, entry := range rawEntries {
		rel := entry.Name
		if clean != "" {
			rel = path.Join(clean, entry.Name)
		}
		switch {
		case entry.IsDir:
			entries = append(entries, Entry{Name: entry.Name, Path: rel, Type: "dir"})
		case entry.Regular:
			entries = append(entries, Entry{Name: entry.Name, Path: rel, Type: "file", Size: entry.Size})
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
