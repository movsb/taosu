//go:build !externaldicts || testdicts

package external

import "io/fs"

// Files is nil when building without downloaded external dictionaries.
var Files fs.FS
