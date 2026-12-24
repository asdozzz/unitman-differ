//go:build linux

// Package safefs provides descriptor-relative, no-follow filesystem access
// anchored at a root directory.
package safefs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
)

var (
	// ErrInvalidPath means a path attempted to escape the root, traverse a
	// symlink, or access forbidden .git metadata.
	ErrInvalidPath = errors.New("invalid path")
	// ErrNotDir means ReadDir was called on something that is not a directory.
	ErrNotDir = errors.New("not a directory")
)

// Entry is one safely inspected directory entry.
type Entry struct {
	Name    string
	IsDir   bool
	Regular bool
	Size    int64
}

// Root is an open directory tree. All operations are relative to this
// directory descriptor and never follow symlinks.
type Root struct {
	fd   int
	name string
}

// Open anchors a Root at dir.
func Open(dir string) (*Root, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve root %q: %w", dir, err)
	}
	fd, err := syscall.Open(abs, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open root %q: %w", dir, err)
	}
	return &Root{fd: fd, name: abs}, nil
}

// Close releases the root directory descriptor.
func (r *Root) Close() error {
	if r == nil || r.fd < 0 {
		return nil
	}
	err := syscall.Close(r.fd)
	r.fd = -1
	return err
}

// CleanRel validates and normalizes a slash-separated relative path.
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

const oPath = 0x200000

func isSymlinkAt(dirFD int, name string) bool {
	fd, err := syscall.Openat(dirFD, name, oPath|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return false
	}
	defer syscall.Close(fd)
	var st syscall.Stat_t
	if err := syscall.Fstat(fd, &st); err != nil {
		return false
	}
	return st.Mode&syscall.S_IFMT == syscall.S_IFLNK
}

func wrapOpenError(rel string, err error) error {
	switch {
	case errors.Is(err, syscall.ELOOP):
		return fmt.Errorf("%w: %s", ErrInvalidPath, rel)
	case errors.Is(err, syscall.ENOENT), errors.Is(err, syscall.ENOTDIR):
		return fmt.Errorf("%w: %s", fs.ErrNotExist, rel)
	default:
		return fmt.Errorf("open %q: %w", rel, err)
	}
}

func (r *Root) openFD(rel string, finalFlags int) (int, error) {
	clean, err := CleanRel(rel)
	if err != nil {
		return -1, err
	}
	if clean == "" {
		fd, err := syscall.Openat(r.fd, ".", finalFlags, 0)
		if err != nil {
			return -1, wrapOpenError(rel, err)
		}
		return fd, nil
	}

	components := strings.Split(clean, "/")
	current := r.fd
	owned := false
	for i, component := range components {
		flags := finalFlags
		if i < len(components)-1 {
			flags = syscall.O_RDONLY | syscall.O_DIRECTORY | syscall.O_NOFOLLOW | syscall.O_CLOEXEC
		}
		fd, err := syscall.Openat(current, component, flags, 0)
		if err != nil {
			symlink := isSymlinkAt(current, component)
			if owned {
				syscall.Close(current)
			}
			if symlink {
				return -1, fmt.Errorf("%w: %s", ErrInvalidPath, rel)
			}
			return -1, wrapOpenError(rel, err)
		}
		if owned {
			syscall.Close(current)
		}
		current = fd
		owned = true
	}
	return current, nil
}

// Open opens a file or directory relative to the root without following
// symlinks in any component.
func (r *Root) Open(rel string) (*os.File, fs.FileInfo, error) {
	fd, err := r.openFD(rel, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK)
	if err != nil {
		return nil, nil, err
	}
	clean, _ := CleanRel(rel)
	display := clean
	if display == "" {
		display = "."
	}
	f := os.NewFile(uintptr(fd), display)
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return f, info, nil
}

// Sub opens a subdirectory relative to the root and returns it as a new Root.
func (r *Root) Sub(rel string) (*Root, error) {
	clean, err := CleanRel(rel)
	if err != nil {
		return nil, err
	}
	fd, err := r.openFD(clean, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC)
	if err != nil {
		return nil, err
	}
	return &Root{fd: fd, name: clean}, nil
}

// ReadDir lists entries of rel, skipping .git, symlinks and non-regular
// non-directory entries. Child metadata is obtained through dirfd-relative
// no-follow opens so it cannot race into another tree.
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
	dirFD := int(f.Fd())
	entries := make([]Entry, 0, len(dirEntries))
	for _, de := range dirEntries {
		name := de.Name()
		if name == ".git" {
			continue
		}
		childFD, err := syscall.Openat(dirFD, name, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
		if err != nil {
			continue
		}
		var st syscall.Stat_t
		statErr := syscall.Fstat(childFD, &st)
		syscall.Close(childFD)
		if statErr != nil {
			continue
		}
		switch st.Mode & syscall.S_IFMT {
		case syscall.S_IFDIR:
			entries = append(entries, Entry{Name: name, IsDir: true})
		case syscall.S_IFREG:
			entries = append(entries, Entry{Name: name, Regular: true, Size: st.Size})
		}
	}
	return entries, nil
}
