// Package shared embeds the same reviewed facts imported by the frontend.
package shared

import "embed"

//go:embed facts.json song-variants.json image-compositions.json
var files embed.FS

func Bytes(name string) ([]byte, error) { return files.ReadFile(name) }
