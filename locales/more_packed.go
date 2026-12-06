//go:build packedlocales

package locales

import (
	_ "embed"
	"io/fs"
)

// morePacked holds the catalogs of more/, packed by go run
// ./tools/packlocales (Pack), which a build with this tag runs first:
// .github/scripts/packedlocales.sh.
//
//go:embed more.zip
var morePacked string

// moreCatalogs returns the catalogs of more/, at its root.
func moreCatalogs() (fs.FS, error) { return unpack(morePacked) }
