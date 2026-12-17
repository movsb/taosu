//go:build !testdicts

// Package dicts provides immutable dictionaries bundled into the executables.
package dicts

import (
	"embed"
	"io/fs"
)

//go:embed internal/characters/*.txt internal/words/*.tsv metadata/hanzi.tsv
var files embed.FS

// Files contains internal dictionaries and metadata, never external bundles.
var Files fs.FS = files
