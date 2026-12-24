// Package filetype contains helpers for classifying files by their contents.
package filetype

import (
	"bytes"
	"net/http"
	"unicode/utf8"
)

// MaxTextSize is the largest file size treated as previewable/searchable text.
const MaxTextSize int64 = 2 << 20

// IsText reports whether data looks like UTF-8 text without NUL bytes.
func IsText(data []byte) bool {
	if bytes.IndexByte(data, 0) >= 0 {
		return false
	}
	return utf8.Valid(data)
}

// ImageMIME returns the MIME type for supported inline raster image formats,
// or an empty string for anything else.
func ImageMIME(header []byte) string {
	mime := http.DetectContentType(header)
	switch mime {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return mime
	}
	if len(header) >= 12 && string(header[0:4]) == "RIFF" && string(header[8:12]) == "WEBP" {
		return "image/webp"
	}
	return ""
}

// IsSearchSkippedDir reports whether a directory name should be skipped during
// content search because it normally contains generated or VCS data.
func IsSearchSkippedDir(name string) bool {
	switch name {
	case ".git", "node_modules", "vendor":
		return true
	default:
		return false
	}
}
