package workspace

import (
	"errors"
	"io"
	"os"

	"github.com/asdozzz/unitman-differ/internal/filetype"
)

// Preview describes how a file can be shown in the web UI.
type Preview struct {
	Kind    string `json:"kind"`
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	Content string `json:"content,omitempty"`
	MIME    string `json:"mime,omitempty"`
}

// Preview inspects a regular file and returns its preview representation.
func (w *Workspace) Preview(projectID, relPath string) (Preview, error) {
	project, err := w.Project(projectID)
	if err != nil {
		return Preview{}, err
	}
	clean, err := cleanRelPath(relPath)
	if err != nil {
		return Preview{}, err
	}
	abs, err := w.resolveProjectPath(project, clean)
	if err != nil {
		return Preview{}, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return Preview{}, err
	}
	if !info.Mode().IsRegular() {
		return Preview{}, ErrWrongType
	}

	f, err := os.Open(abs)
	if err != nil {
		return Preview{}, err
	}
	defer f.Close()

	header := make([]byte, 512)
	n, err := io.ReadFull(f, header)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return Preview{}, err
	}
	if mime := filetype.ImageMIME(header[:n]); mime != "" {
		return Preview{Kind: "image", Path: clean, Size: info.Size(), MIME: mime}, nil
	}
	if info.Size() > filetype.MaxTextSize {
		return Preview{Kind: "too_large", Path: clean, Size: info.Size()}, nil
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return Preview{}, err
	}
	data, err := io.ReadAll(io.LimitReader(f, filetype.MaxTextSize+1))
	if err != nil {
		return Preview{}, err
	}
	if int64(len(data)) > filetype.MaxTextSize {
		return Preview{Kind: "too_large", Path: clean, Size: int64(len(data))}, nil
	}
	if filetype.IsText(data) {
		return Preview{Kind: "text", Path: clean, Size: int64(len(data)), Content: string(data)}, nil
	}
	return Preview{Kind: "binary", Path: clean, Size: int64(len(data))}, nil
}
