package soloist

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// maxUnpacked bounds what an archive unpacks to: the builds of December 2026
// hold 24 to 35 MB.
const maxUnpacked = 256 << 20

// unpack writes the program in the archive called name, whose bytes are data,
// into dir, and nothing else of it: Windows would load a library that lies
// beside the program, which verify doesn't look at.
func unpack(name string, data []byte, dir string) error {
	found := false
	if strings.HasSuffix(name, ".zip") {
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return err
		}
		for _, f := range zr.File {
			if !isProgram(f.Name) {
				continue
			}
			found = true
			r, err := f.Open()
			if err != nil {
				return err
			}
			err = put(dir, f.Mode().IsRegular(), r)
			r.Close()
			if err != nil {
				return err
			}
		}
	} else {
		gz, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return err
		}
		all := io.LimitReader(gz, maxUnpacked)
		tr := tar.NewReader(all)
		for {
			h, err := tr.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return err
			}
			if !isProgram(h.Name) {
				continue
			}
			found = true
			if err := put(dir, h.Typeflag == tar.TypeReg, tr); err != nil {
				return err
			}
		}
		// To its end, where its checksum is.
		if _, err := io.Copy(io.Discard, all); err != nil {
			return err
		}
	}
	if !found {
		return fmt.Errorf("the archive has no %s", program())
	}
	return nil
}

// isProgram tells whether an archive's name is that of the program, at its top.
func isProgram(name string) bool { return path.Clean(name) == program() }

// put writes the program r holds into dir.
func put(dir string, regular bool, r io.Reader) error {
	if !regular {
		return fmt.Errorf("%s isn't a file in the archive", program())
	}
	f, err := os.OpenFile(filepath.Join(dir, program()), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o700)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(r, maxUnpacked+1))
	if err == nil && n > maxUnpacked {
		err = fmt.Errorf("the archive holds more than %d MB", maxUnpacked>>20)
	}
	return errors.Join(err, f.Close())
}
