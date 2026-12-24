package workspace

import (
	"bytes"
	"errors"
	"path/filepath"
	"testing"

	"github.com/asdozzz/unitman-differ/internal/filetype"
)

func TestPreviewText(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "proj", "hello.txt"), "hello\nworld\n")
	w, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := w.Preview("proj", "hello.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != "text" || got.Path != "hello.txt" || got.Size != int64(len("hello\nworld\n")) || got.Content != "hello\nworld\n" {
		t.Fatalf("Preview() = %+v", got)
	}
}

func TestPreviewEmptyFileIsText(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "proj", "empty.txt"), "")
	w, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := w.Preview("proj", "empty.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != "text" || got.Size != 0 || got.Content != "" {
		t.Fatalf("Preview() = %+v, want empty text", got)
	}
}

func TestPreviewTooLarge(t *testing.T) {
	root := t.TempDir()
	data := bytes.Repeat([]byte("a"), int(filetype.MaxTextSize)+1)
	writeTestFile(t, filepath.Join(root, "proj", "big.txt"), string(data))
	w, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := w.Preview("proj", "big.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != "too_large" || got.Content != "" || got.Size != int64(len(data)) {
		t.Fatalf("Preview() = kind=%q content len=%d size=%d, want too_large", got.Kind, len(got.Content), got.Size)
	}
}

func TestPreviewBinary(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "proj", "bin.dat"), string([]byte{0x00, 0x01, 0x02, 0xff}))
	w, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := w.Preview("proj", "bin.dat")
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != "binary" || got.Content != "" {
		t.Fatalf("Preview() = %+v, want binary", got)
	}
}

func TestPreviewImage(t *testing.T) {
	root := t.TempDir()
	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}
	writeTestFile(t, filepath.Join(root, "proj", "pic.png"), string(png))
	w, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := w.Preview("proj", "pic.png")
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != "image" || got.MIME != "image/png" || got.Size != int64(len(png)) {
		t.Fatalf("Preview() = %+v, want image/png", got)
	}
}

func TestPreviewDirectory(t *testing.T) {
	root := t.TempDir()
	mkdirTest(t, filepath.Join(root, "proj", "dir"))
	w, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Preview("proj", "dir"); !errors.Is(err, ErrWrongType) {
		t.Fatalf("Preview(dir) error = %v, want ErrWrongType", err)
	}
}
