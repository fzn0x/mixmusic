// Command packlocales packs the catalogs of locales/more/ into
// locales/more.zip, which a build with the tag packedlocales embeds in
// their place (locales.Pack). Run it from the repository's root, before
// such a build:
//
//	go run ./tools/packlocales
package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/fzn0x/mixmusic/locales"
)

func main() {
	dir := filepath.Join("locales", "more")
	var b bytes.Buffer
	if err := locales.Pack(&b, os.DirFS(dir)); err != nil {
		fail(err)
	}
	var size int64
	err := fs.WalkDir(os.DirFS(dir), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(name) != ".json" {
			return err
		}
		info, err := d.Info()
		size += info.Size()
		return err
	})
	if err != nil {
		fail(err)
	}
	out := filepath.Join("locales", "more.zip")
	if err := os.WriteFile(out, b.Bytes(), 0o644); err != nil {
		fail(err)
	}
	fmt.Printf("%s: %.1f MB of catalogs in %.1f MB\n", out, float64(size)/1e6, float64(b.Len())/1e6)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "packlocales:", err)
	os.Exit(1)
}
