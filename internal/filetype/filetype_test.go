package filetype

import "testing"

func TestIsText(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		want bool
	}{
		{name: "utf8", data: []byte("привет\nмир\n"), want: true},
		{name: "empty", data: nil, want: true},
		{name: "nul byte", data: []byte{'a', 0, 'b'}, want: false},
		{name: "invalid utf8", data: []byte{0xff, 0xfe}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsText(tt.data); got != tt.want {
				t.Fatalf("IsText(%q) = %v, want %v", tt.data, got, tt.want)
			}
		})
	}
}

func TestImageMIME(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		want string
	}{
		{name: "png", data: []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}, want: "image/png"},
		{name: "jpeg", data: []byte{0xff, 0xd8, 0xff, 0xe0, 0, 0, 0, 0}, want: "image/jpeg"},
		{name: "gif", data: []byte("GIF89a\x01\x00\x01\x00"), want: "image/gif"},
		{name: "webp", data: []byte{'R', 'I', 'F', 'F', 0, 0, 0, 0, 'W', 'E', 'B', 'P', 'V', 'P', '8', ' '}, want: "image/webp"},
		{name: "html", data: []byte("<!DOCTYPE html><html><body>hi</body></html>"), want: ""},
		{name: "svg", data: []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`), want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ImageMIME(tt.data); got != tt.want {
				t.Fatalf("ImageMIME(%q) = %q, want %q", tt.data, got, tt.want)
			}
		})
	}
}

func TestSearchSkippedDirs(t *testing.T) {
	for _, name := range []string{".git", "node_modules", "vendor"} {
		if !IsSearchSkippedDir(name) {
			t.Errorf("IsSearchSkippedDir(%q) = false, want true", name)
		}
	}
	for _, name := range []string{"src", ".github"} {
		if IsSearchSkippedDir(name) {
			t.Errorf("IsSearchSkippedDir(%q) = true, want false", name)
		}
	}
}
