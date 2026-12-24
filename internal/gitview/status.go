package gitview

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"sort"
	"strconv"
	"strings"

	"github.com/asdozzz/unitman-differ/internal/safefs"
)

type indexEntry struct {
	Mode  string
	OID   string
	Stage int
	Path  string
}

type treeEntry struct {
	Mode string
	Type string
	OID  string
}

type changeBuilder struct {
	path     string
	staged   string
	worktree string
	conflict bool
}

func (b *changeBuilder) build() (FileChange, bool) {
	if b.conflict {
		return FileChange{Path: b.path, Status: "conflict", Staged: true, Unstaged: true}, true
	}
	if b.staged == "" && b.worktree == "" {
		return FileChange{}, false
	}
	var status string
	switch {
	case b.staged == "":
		status = b.worktree
	case b.worktree == "":
		status = b.staged
	case b.worktree == "untracked":
		status = "untracked"
	case b.staged == "added" || b.worktree == "added":
		status = "added"
	case b.staged == "deleted" || b.worktree == "deleted":
		status = "deleted"
	default:
		status = "modified"
	}
	return FileChange{
		Path:     b.path,
		Status:   status,
		Staged:   b.staged != "",
		Unstaged: b.worktree != "",
	}, true
}

// Status returns staged, unstaged, untracked, deleted and conflicted changes
// without invoking repository clean/process filters. Ignored files are omitted.
func (s *Service) Status(ctx context.Context, dir string, worktree *safefs.Root) ([]FileChange, error) {
	if worktree == nil {
		return nil, fmt.Errorf("nil worktree")
	}
	index, conflicts, err := s.readIndex(ctx, dir)
	if err != nil {
		return nil, err
	}
	head, headExists, err := s.readHeadTree(ctx, dir)
	if err != nil {
		return nil, err
	}

	builders := make(map[string]*changeBuilder)
	get := func(path string) *changeBuilder {
		b := builders[path]
		if b == nil {
			b = &changeBuilder{path: path}
			builders[path] = b
		}
		return b
	}

	if headExists {
		for path, entry := range index {
			if conflicts[path] {
				continue
			}
			headEntry, ok := head[path]
			switch {
			case !ok:
				get(path).staged = "added"
			case headEntry.OID != entry.OID || headEntry.Mode != entry.Mode:
				get(path).staged = "modified"
			}
		}
		for path := range head {
			if _, ok := index[path]; ok {
				continue
			}
			if conflicts[path] {
				continue
			}
			get(path).staged = "deleted"
		}
	} else {
		for path := range index {
			if conflicts[path] {
				continue
			}
			get(path).staged = "added"
		}
	}

	for path := range conflicts {
		get(path).conflict = true
	}

	useSHA256 := s.usesSHA256(ctx, dir)
	for path, entry := range index {
		if conflicts[path] {
			continue
		}
		if entry.Mode == "160000" || entry.Mode == "120000" {
			// Submodules and tracked symlinks are not followed during worktree
			// comparison. Their staged changes are still reported above.
			continue
		}
		mark := func(status string) {
			b := get(path)
			if b.worktree == "" {
				b.worktree = status
			}
		}
		f, info, err := worktree.Open(path)
		if err != nil {
			switch {
			case errors.Is(err, safefs.ErrInvalidPath):
				mark("modified")
			case errors.Is(err, fs.ErrNotExist):
				mark("deleted")
			default:
				return nil, err
			}
			continue
		}
		if !info.Mode().IsRegular() {
			f.Close()
			mark("modified")
			continue
		}
		modeChanged := false
		if entry.Mode == "100755" {
			modeChanged = info.Mode().Perm()&0o111 == 0
		} else {
			modeChanged = info.Mode().Perm()&0o111 != 0
		}
		sum, err := hashGitBlob(ctx, f, info.Size(), useSHA256)
		f.Close()
		if err != nil {
			return nil, err
		}
		if modeChanged || !strings.EqualFold(sum, entry.OID) {
			mark("modified")
		}
	}

	others, err := s.run(ctx, dir, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	for _, record := range bytes.Split(others, []byte{0}) {
		if len(record) == 0 {
			continue
		}
		path := string(record)
		if conflicts[path] {
			continue
		}
		b := get(path)
		if b.worktree == "" {
			b.worktree = "untracked"
		}
	}

	changes := make([]FileChange, 0, len(builders))
	for _, b := range builders {
		if change, ok := b.build(); ok {
			changes = append(changes, change)
		}
	}
	sort.Slice(changes, func(i, j int) bool {
		return changes[i].Path < changes[j].Path
	})
	return changes, nil
}

func (s *Service) readIndex(ctx context.Context, dir string) (map[string]indexEntry, map[string]bool, error) {
	out, err := s.run(ctx, dir, "ls-files", "--stage", "-z")
	if err != nil {
		return nil, nil, err
	}
	index := make(map[string]indexEntry)
	conflicts := make(map[string]bool)
	for _, record := range bytes.Split(out, []byte{0}) {
		if len(record) == 0 {
			continue
		}
		tab := bytes.IndexByte(record, '\t')
		if tab < 0 {
			return nil, nil, fmt.Errorf("unexpected ls-files record %q", record)
		}
		fields := strings.Fields(string(record[:tab]))
		if len(fields) < 3 {
			return nil, nil, fmt.Errorf("unexpected ls-files record %q", record)
		}
		stage, err := strconv.Atoi(fields[2])
		if err != nil {
			return nil, nil, fmt.Errorf("parse ls-files stage: %w", err)
		}
		path := string(record[tab+1:])
		if stage != 0 {
			conflicts[path] = true
			continue
		}
		index[path] = indexEntry{Mode: fields[0], OID: fields[1], Stage: stage, Path: path}
	}
	for path := range conflicts {
		delete(index, path)
	}
	return index, conflicts, nil
}

func (s *Service) readHeadTree(ctx context.Context, dir string) (map[string]treeEntry, bool, error) {
	if _, err := s.run(ctx, dir, "rev-parse", "--verify", "--quiet", "HEAD^{commit}"); err != nil {
		if ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		return map[string]treeEntry{}, false, nil
	}
	out, err := s.run(ctx, dir, "ls-tree", "-r", "-z", "HEAD")
	if err != nil {
		return nil, false, err
	}
	entries := make(map[string]treeEntry)
	for _, record := range bytes.Split(out, []byte{0}) {
		if len(record) == 0 {
			continue
		}
		tab := bytes.IndexByte(record, '\t')
		if tab < 0 {
			return nil, false, fmt.Errorf("unexpected ls-tree record %q", record)
		}
		fields := strings.Fields(string(record[:tab]))
		if len(fields) < 3 {
			return nil, false, fmt.Errorf("unexpected ls-tree record %q", record)
		}
		entries[string(record[tab+1:])] = treeEntry{Mode: fields[0], Type: fields[1], OID: fields[2]}
	}
	return entries, true, nil
}

func (s *Service) usesSHA256(ctx context.Context, dir string) bool {
	out, err := s.run(ctx, dir, "config", "--get", "extensions.objectFormat")
	if err != nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(string(out)), "sha256")
}

func hashGitBlob(ctx context.Context, r io.Reader, size int64, useSHA256 bool) (string, error) {
	var h hash.Hash
	if useSHA256 {
		h = sha256.New()
	} else {
		h = sha1.New()
	}
	if _, err := fmt.Fprintf(h, "blob %d\x00", size); err != nil {
		return "", err
	}
	if _, err := io.Copy(h, contextReader{ctx: ctx, r: r}); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
