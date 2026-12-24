// Package zipstream writes files or directories as streaming zip archives
// using safe descriptor-relative filesystem access.
package zipstream

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"

	"github.com/asdozzz/unitman-differ/internal/safefs"
)

// Write streams root/relPath as a zip archive into w. Directories are stored
// under baseName; .git entries, symlinks and other non-regular files are
// skipped by safefs.
func Write(ctx context.Context, w io.Writer, root *safefs.Root, relPath, baseName string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if root == nil {
		return fmt.Errorf("nil filesystem root")
	}
	clean, err := safefs.CleanRel(relPath)
	if err != nil {
		return err
	}
	f, info, err := root.Open(clean)
	if err != nil {
		return err
	}
	if info.IsDir() {
		f.Close()
		zw := zip.NewWriter(w)
		if err := addDir(ctx, zw, root, clean, baseName, ""); err != nil {
			_ = zw.Close()
			return err
		}
		return zw.Close()
	}
	if !info.Mode().IsRegular() {
		f.Close()
		return fmt.Errorf("not a regular file")
	}
	zw := zip.NewWriter(w)
	if err := addOpenFile(ctx, zw, f, info, baseName); err != nil {
		f.Close()
		_ = zw.Close()
		return err
	}
	f.Close()
	return zw.Close()
}

func addDir(ctx context.Context, zw *zip.Writer, root *safefs.Root, fsDir, baseName, relFromBase string) error {
	entries, err := root.ReadDir(fsDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		childFS := entry.Name
		if fsDir != "" {
			childFS = fsDir + "/" + entry.Name
		}
		childRel := entry.Name
		if relFromBase != "" {
			childRel = path.Join(relFromBase, entry.Name)
		}
		if entry.IsDir {
			if err := addDir(ctx, zw, root, childFS, baseName, childRel); err != nil {
				return err
			}
			continue
		}
		if !entry.Regular {
			continue
		}
		f, info, err := root.Open(childFS)
		if err != nil {
			if errors.Is(err, safefs.ErrInvalidPath) || errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return err
		}
		if !info.Mode().IsRegular() {
			f.Close()
			continue
		}
		err = addOpenFile(ctx, zw, f, info, path.Join(baseName, childRel))
		f.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func addOpenFile(ctx context.Context, zw *zip.Writer, f *os.File, info fs.FileInfo, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	header.Name = name
	header.Method = zip.Deflate
	out, err := zw.CreateHeader(header)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, ctxReader{ctx: ctx, r: f})
	return err
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}
