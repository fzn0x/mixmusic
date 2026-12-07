package locales

import (
	"archive/zip"
	"io"
	"io/fs"
	"path"
	"strings"
	"time"
)

// Pack writes the catalogs at the root of fsys, "<tag>.json", to w as a
// zip archive, compressed, in the order of their names and dated alike,
// so that the same catalogs pack to the same bytes. A build with the tag
// packedlocales embeds more/ packed so (more_packed.go): 9 MB of JSON
// take under 2 MB of every binary (#1078).
func Pack(w io.Writer, fsys fs.FS) error {
	names, err := fs.Glob(fsys, "*.json")
	if err != nil {
		return err
	}
	z := zip.NewWriter(w)
	for _, name := range names {
		b, err := fs.ReadFile(fsys, name)
		if err != nil {
			return err
		}
		f, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate,
			Modified: time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)})
		if err != nil {
			return err
		}
		if _, err := f.Write(b); err != nil {
			return err
		}
	}
	return z.Close()
}

// unpack returns the catalogs of an archive Pack wrote, at its root.
func unpack(packed string) (fs.FS, error) {
	z, err := zip.NewReader(strings.NewReader(packed), int64(len(packed)))
	if err != nil {
		return nil, err
	}
	for _, f := range z.File {
		if path.Dir(f.Name) != "." {
			return nil, fs.ErrInvalid
		}
	}
	return z, nil
}
