// Package zipstream writes directories or files as streaming zip archives.
package zipstream

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

// Write streams srcPath (a file or directory) as a zip archive into w.
// Directory entries are stored under baseName; .git directories, symlinks and
// other non-regular files are skipped.
func Write(ctx context.Context, w io.Writer, srcPath, baseName string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := os.Lstat(srcPath)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing symlink %q", srcPath)
	}
	if !info.IsDir() {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("not a regular file: %q", srcPath)
		}
		zw := zip.NewWriter(w)
		if err := addFile(ctx, zw, srcPath, baseName, info); err != nil {
			_ = zw.Close()
			return err
		}
		return zw.Close()
	}

	zw := zip.NewWriter(w)
	walkErr := filepath.WalkDir(srcPath, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if p == srcPath {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		fileInfo, err := d.Info()
		if err != nil {
			return err
		}
		if !fileInfo.Mode().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(srcPath, p)
		if err != nil {
			return err
		}
		name := path.Join(baseName, filepath.ToSlash(rel))
		return addFile(ctx, zw, p, name, fileInfo)
	})
	if walkErr != nil {
		_ = zw.Close()
		return walkErr
	}
	return zw.Close()
}

func addFile(ctx context.Context, zw *zip.Writer, srcPath, name string, info fs.FileInfo) error {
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
	f, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer f.Close()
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
