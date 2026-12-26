// Command mygocli builds MyGo's command, mygo, from the source of the module
// go.mod names, with one change: to make an update's patches, it looks for
// the release before by the names that MixMusic's update files have.
//
// `mygo build` makes a patch (a delta, as MyGo calls it) from each of the
// three versions before, which installed copies download in place of the
// whole app. It finds those versions in the update file of the latest
// release, named for the build's target, as update-linux-amd64.json. Since
// 0.5.15 the Linux and macOS files have names of their own (desktop-apps.yml,
// internal/app/updates.go), so mygo found none, and went back to the last
// release that had the old names: 0.5.16 had a patch from 0.5.14 but none
// from 0.5.15 (#1759).
//
// desktop-apps.yml builds the Linux and macOS apps with it, by
// MYGO_CLI_BINARY, which mygo-cli runs in place of its own command. Windows'
// files keep MyGo's names, and mygo-cli's command does.
//
//	go run ./tools/mygocli -o mygo
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// module is MyGo's.
const module = "github.com/egoist/mygo"

// source is the file of the module that finds the release before.
const source = "cmd/mygo/updates.go"

// lookup begins the function of source that finds it, which takes target only
// to name the update file it reads.
const lookup = "func fetchDeltaManifest(c *Config, target string) (*update.Manifest, error) {\n"

// linuxFiles and macFiles are what the names of the Linux and macOS files
// begin with, in place of linux- and darwin-.
const (
	linuxFiles = "linux-gtk4-"
	macFiles   = "darwin-macos13-"
)

// names are what a target begins with, each followed by what the names of its
// files begin with, as strings.NewReplacer takes them.
var names = []string{"linux-", linuxFiles, "darwin-", macFiles}

// renamed is lookup, with target named as MixMusic's files are.
var renamed = lookup + fmt.Sprintf("\ttarget = strings.NewReplacer(%q, %q, %q, %q).Replace(target)\n",
	names[0], names[1], names[2], names[3])

// patch returns src, the text of source, with the change.
func patch(src []byte) ([]byte, error) {
	if n := bytes.Count(src, []byte(lookup)); n != 1 {
		return nil, fmt.Errorf("%s has %d of %q, not one: MyGo finds the release before otherwise now, so change tools/mygocli too",
			source, n, strings.TrimSpace(lookup))
	}
	return bytes.Replace(src, []byte(lookup), []byte(renamed), 1), nil
}

// moduleDir is where Go keeps the source of the module, at go.mod's version.
func moduleDir() (string, error) {
	cmd := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", module)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("go list -m %s: %w", module, err)
	}
	dir := strings.TrimSpace(string(out))
	if dir == "" {
		return "", errors.New("Go has no source of " + module + ": run go mod download")
	}
	return dir, nil
}

// build writes the command to the file out. It builds a copy of the module,
// as Go's own is not to be changed, the way mygo-cli's command is built.
func build(out string) error {
	out, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	dir, err := moduleDir()
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp("", "mygocli-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	if err := os.CopyFS(work, os.DirFS(dir)); err != nil {
		return err
	}
	file := filepath.Join(work, filepath.FromSlash(source))
	src, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if src, err = patch(src); err != nil {
		return err
	}
	if err := os.WriteFile(file, src, 0o644); err != nil {
		return err
	}
	cmd := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w", "-o", out, "./cmd/mygo")
	cmd.Dir = work
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go build ./cmd/mygo: %w", err)
	}
	return nil
}

func main() {
	log.SetFlags(0)
	log.SetPrefix("mygocli: ")
	out := flag.String("o", "", "the file to write mygo to")
	flag.Parse()
	if *out == "" || flag.NArg() > 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := build(*out); err != nil {
		log.Fatal(err)
	}
}
