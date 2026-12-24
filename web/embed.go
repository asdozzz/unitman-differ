// Package web embeds the browser UI into the binary.
package web

import "embed"

// Assets contains index.html and the static asset directory.
//
//go:embed index.html static
var Assets embed.FS
