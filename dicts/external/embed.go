//go:build externaldicts && !testdicts

// Package external provides dictionaries read only by the on-demand query helper.
package external

import (
	"embed"
	"io/fs"
)

//go:embed bundle/*.txt
var files embed.FS

// Files contains only normalized external dictionary rows.
var Files fs.FS = files
