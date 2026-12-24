//go:build !linux

// Package safefs provides best-effort no-follow filesystem access for
// non-Linux development builds. Production images run the Linux
// descriptor-relative implementation.
package safefs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

var (
	ErrInvalidPath = errors.New("invalid path")
	ErrNotDir      = errors.New("not a directory")
)

type Entry struct {
	Name    string
	IsDir   bool
	Regular bool
	Size    int64
}

type Root struct {
	dir string
}

func Open(dir string) (*Root, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%q is not a directory", dir)
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, err
	}
	return &Root{dir: real}, nil
}

func (r *Root) Close() error { return nil }

func CleanRel(rel string) (string, error) {
	if strings.ContainsRune(rel, 0) || strings.HasPrefix(rel, "/") {
		return "", ErrInvalidPath
	}
	clean := path.Clean(rel)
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

func (r *Root) resolve(rel string) (string, string, error) {
	clean, err := CleanRel(rel)
	if err != nil {
		return "", "", err
	}
	full := filepath.Join(r.dir, filepath.FromSlash(clean))
	if clean != "" {
		parts := strings.Split(clean, "/")
		current := r.dir
		for _, part := range parts {
			current = filepath.Join(current, part)
			info, err := os.Lstat(current)
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					return "", "", fmt.Errorf("%w: %s", fs.ErrNotExist, rel)
				}
				return "", "", err
			}
			if info.Mode()&os.ModeSymlink != 0 {
				return "", "", fmt.Errorf("%w: %s", ErrInvalidPath, rel)
			}
		}
	}
	return clean, full, nil
}

func (r *Root) Open(rel string) (*os.File, fs.FileInfo, error) {
	clean, full, err := r.resolve(rel)
	if err != nil {
		return nil, nil, err
	}
	name := clean
	if name == "" {
		name = "."
	}
	f, err := os.Open(full)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil, fmt.Errorf("%w: %s", fs.ErrNotExist, rel)
		}
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return f, info, nil
}

func (r *Root) Sub(rel string) (*Root, error) {
	_, full, err := r.resolve(rel)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(full)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, ErrNotDir
	}
	return &Root{dir: full}, nil
}

func (r *Root) ReadDir(rel string) ([]Entry, error) {
	f, info, err := r.Open(rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if !info.IsDir() {
		return nil, ErrNotDir
	}
	dirEntries, err := f.ReadDir(-1)
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(dirEntries))
	for _, de := range dirEntries {
		name := de.Name()
		if name == ".git" {
			continue
		}
		info, err := os.Lstat(filepath.Join(f.Name(), name))
		if err != nil {
			continue
		}
		if info.IsDir() {
			entries = append(entries, Entry{Name: name, IsDir: true})
		} else if info.Mode().IsRegular() {
			entries = append(entries, Entry{Name: name, Regular: true, Size: info.Size()})
		}
	}
	return entries, nil
}
