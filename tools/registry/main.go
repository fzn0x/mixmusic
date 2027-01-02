// Command registry builds the index of the community's themes and plugins
// that MixMusic's marketplace reads, community/registry-2.json, of
// community/themes and community/plugins, and checks every add-on on the
// way: the contrast of the themes' colours too, and what they tell of
// themselves. Apps download the add-ons from the registry branch, where the
// Registry workflow publishes them: the plugins' JavaScript, compiled from
// their TypeScript by `bun run build:plugins`, which main doesn't keep.
// That workflow writes registry-2.json to main too, once a pull request's
// add-ons are merged, so a pull request needn't write it: one sent from the
// website's Make a theme page can't. One that does writes it as this does,
// which CI checks with -exact.
//
// Each entry keeps the day it reached the registry, "added", which the
// marketplace sorts the newest first by: a new one is dated the day the
// registry is written.
//
// community/registry.json is the registry of the web interface of MixMusic
// 0.4 and before, which keep reading it: it stays as it is, with its
// add-ons in web/ of the registry branch.
//
//	go run ./tools/registry                 # write registry-2.json
//	go run ./tools/registry -check          # fail when an add-on is invalid; tell whether registry-2.json lists them as they are
//	go run ./tools/registry -check -exact   # fail when registry-2.json doesn't list them as they are, too
//	go run ./tools/registry -publish <dir>  # copy the files apps download into dir
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/addons"
)

// baseURL is where the app downloads the add-ons listed: the registry
// branch, which the Registry workflow publishes them to.
const baseURL = addons.CommunityFilesURL

// webBaseURL is where MixMusic 0.4 and before download the add-ons of
// registry.json.
const webBaseURL = baseURL + "web/"

// maxAddonSize bounds the files of one add-on, in bytes.
const maxAddonSize = 4 << 20

func main() {
	check := flag.Bool("check", false, "check the add-ons, and tell whether the registry lists them as they are, instead of writing it")
	exact := flag.Bool("exact", false, "with -check, fail when the registry doesn't list them as they are: for a pull request that writes it")
	publish := flag.String("publish", "", "copy the files apps download into this folder instead of writing the registry")
	root := flag.String("root", ".", "the repository's root")
	flag.Parse()
	community := filepath.Join(*root, "community")
	out := filepath.Join(community, "registry-2.json")
	reg, current, err := build(*root, time.Now().UTC().Format(time.DateOnly))
	if err != nil {
		log.Fatal(err)
	}
	if *publish != "" {
		n, err := stage(community, *publish, slices.Concat(reg.Themes, reg.Plugins))
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("copied %d files of %d themes and %d plugins to %s\n", n, len(reg.Themes), len(reg.Plugins), *publish)
		return
	}
	data, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	data = append(data, '\n')
	if *check {
		said, err := checked(current, data, *exact)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("ok: %d themes, %d plugins, %s\n", len(reg.Themes), len(reg.Plugins), said)
		return
	}
	if err := os.WriteFile(out, data, 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("wrote %s: %d themes, %d plugins\n", out, len(reg.Themes), len(reg.Plugins))
}

// checked is what -check tells of current, the registry written before, and
// data, the one the add-ons make. One that lists them otherwise passes, as a
// pull request that adds a theme from the website leaves it, which the
// Registry workflow writes to main once it is merged; with exact, as a pull
// request that writes the registry itself, it fails, and so does none.
func checked(current, data []byte, exact bool) (string, error) {
	switch {
	case current == nil:
		return "", errors.New("community/registry-2.json is missing: run go run ./tools/registry")
	case listed(current, data):
		return "as registry-2.json lists them", nil
	case exact:
		return "", errors.New("community/registry-2.json doesn't list the add-ons as they are: with main merged in, run go run ./tools/registry; or, unless an add-on's file is removed or renamed, leave the file as main has it, for the Registry workflow to write once they are merged")
	}
	return "which registry-2.json lists otherwise: once they are merged, the Registry workflow writes it to main, as go run ./tools/registry writes it here", nil
}

// listed tells whether current, the registry written before, is data, the
// one the add-ons make, whatever line ends Git checked it out with.
func listed(current, data []byte) bool {
	return bytes.Equal(bytes.ReplaceAll(current, []byte("\r\n"), []byte("\n")), data)
}

// build reads the add-ons of the repository at root, checks them and dates
// them, today for a new one, and returns the registry and the one written
// before, current, none if there is none yet. It fails on an add-on that
// doesn't hold, and on a registry written before that can't be read.
func build(root, today string) (reg addons.Registry, current []byte, err error) {
	community := filepath.Join(root, "community")
	builtin, err := builtinIDs(filepath.Join(root, "builtin"))
	if err != nil {
		return reg, nil, err
	}
	reg = addons.Registry{Version: 2, BaseURL: baseURL}
	themes, terr := collect(community, addons.KindTheme, builtin, 0)
	plugins, perr := collect(community, addons.KindPlugin, builtin, addons.PluginAPI)
	reg.Themes, reg.Plugins = themes, plugins
	if err := errors.Join(terr, perr, reg.Validate(), checkWeb(community)); err != nil {
		return reg, nil, fmt.Errorf("invalid add-ons:\n%w", err)
	}
	current, err = os.ReadFile(filepath.Join(community, "registry-2.json"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return reg, nil, err
	}
	return reg, current, date(&reg, current, today)
}

// date gives each entry of reg the day it reached the registry: the one the
// registry written before, current, says, or today for one it lacks. A
// registry it can't read, as one a merge left its conflict's marks in, fails:
// every add-on would be dated today.
func date(reg *addons.Registry, current []byte, today string) error {
	var before addons.Registry
	if len(current) > 0 {
		if err := json.Unmarshal(current, &before); err != nil {
			return fmt.Errorf("community/registry-2.json can't be read, to keep the days of its add-ons: %w", err)
		}
	}
	for _, d := range []struct{ now, was []addons.Entry }{{reg.Themes, before.Themes}, {reg.Plugins, before.Plugins}} {
		for i := range d.now {
			d.now[i].Added = today
			for _, e := range d.was {
				if _, err := time.Parse(time.DateOnly, e.Added); e.ID == d.now[i].ID && err == nil {
					d.now[i].Added = e.Added
				}
			}
		}
	}
	return nil
}

// checkWeb checks registry.json, the frozen registry of MixMusic 0.4 and
// before: that it reads, and sends them to web/ of the registry branch.
func checkWeb(community string) error {
	data, err := os.ReadFile(filepath.Join(community, "registry.json"))
	if err != nil {
		return err
	}
	var reg addons.Registry
	if err := json.Unmarshal(data, &reg); err != nil {
		return fmt.Errorf("registry.json: %w", err)
	}
	if reg.BaseURL != webBaseURL {
		return fmt.Errorf("registry.json: its baseUrl is %s, not %s", reg.BaseURL, webBaseURL)
	}
	return nil
}

// stage copies the files of entries, as apps download them, from
// community into dir, under the entries' paths.
func stage(community, dir string, entries []addons.Entry) (int, error) {
	n := 0
	for _, e := range entries {
		for _, f := range e.Files {
			data, err := os.ReadFile(filepath.Join(community, filepath.FromSlash(e.Path), filepath.FromSlash(f)))
			if err != nil {
				return n, err
			}
			out := filepath.Join(dir, filepath.FromSlash(e.Path), filepath.FromSlash(f))
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return n, err
			}
			if err := os.WriteFile(out, data, 0o644); err != nil {
				return n, err
			}
			n++
		}
	}
	return n, nil
}

// builtinIDs returns the IDs of the themes MixMusic ships with, which
// community themes may not take.
func builtinIDs(dir string) (map[string]bool, error) {
	ids := map[string]bool{}
	entries, err := os.ReadDir(filepath.Join(dir, "themes"))
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() {
			ids[e.Name()] = true
		}
	}
	return ids, nil
}

// collect reads and checks the add-ons of a kind in a folder of the
// community's; plugins must be made for the plugin API api.
func collect(community string, kind addons.Kind, builtin map[string]bool, api int) ([]addons.Entry, error) {
	folder := string(kind) + "s"
	dirs, err := os.ReadDir(filepath.Join(community, folder))
	if errors.Is(err, fs.ErrNotExist) {
		return []addons.Entry{}, nil
	}
	if err != nil {
		return nil, err
	}
	entries := []addons.Entry{}
	var errs []error
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		dir := filepath.Join(community, folder, d.Name())
		e, err := entry(dir, kind, d.Name())
		switch {
		case err != nil:
		case kind == addons.KindTheme && builtin[e.ID]:
			err = errors.New("a theme MixMusic ships with has this id")
		case kind == addons.KindTheme && strings.HasPrefix(e.ID, addons.SavedPrefix):
			err = fmt.Errorf("an id that starts with %s is of a look somebody saved", addons.SavedPrefix)
		case kind == addons.KindPlugin && max(e.API, 1) != api:
			err = fmt.Errorf(`plugins here are made for the plugin API %d: "api": %d`, api, api)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s/%s: %w", folder, d.Name(), err))
			continue
		}
		entries = append(entries, e)
	}
	slices.SortFunc(entries, func(a, b addons.Entry) int { return strings.Compare(a.ID, b.ID) })
	return entries, errors.Join(errs...)
}

// entry reads an add-on's manifest and checks its files.
func entry(dir string, kind addons.Kind, name string) (addons.Entry, error) {
	data, err := os.ReadFile(filepath.Join(dir, string(kind)+".json"))
	if err != nil {
		return addons.Entry{}, err
	}
	var e addons.Entry
	var files []string
	switch kind {
	case addons.KindTheme:
		t, err := addons.ParseTheme(data)
		if err != nil {
			return e, err
		}
		facts, err := addons.ParseFacts(data)
		lyrics, lerr := addons.ParseLyrics(data)
		if lyrics != nil && lerr == nil {
			// The words sung read on every cover, a white one too.
			lerr = lyrics.CheckContrast(addons.DefaultLyricsShade)
		}
		if err := errors.Join(err, lerr, knownFields(data), t.CheckContrast()); err != nil {
			return e, err
		}
		e = addons.Entry{ID: t.ID, Name: t.Name, Version: t.Version, Author: t.Author, Description: t.Description, Preview: t.Preview, Scheme: t.Scheme, Facts: facts, Colors: t.Colors, Radius: t.Radius, Lyrics: t.Lyrics}
		if t.Fonts != (addons.Fonts{}) {
			e.Fonts = &t.Fonts
		}
		files = t.Files
	default:
		p, err := addons.ParsePlugin(data)
		if err != nil {
			return e, err
		}
		e = addons.Entry{ID: p.ID, Name: p.Name, Version: p.Version, Author: p.Author, Description: p.Description, Permissions: p.Permissions, API: p.API}
		files = p.Files
	}
	if e.ID != name {
		return e, fmt.Errorf("the folder must be named after the id, %s", e.ID)
	}
	if strings.TrimSpace(e.Description) == "" {
		return e, errors.New("a description is required")
	}
	if len(files) == 0 {
		return e, errors.New(`"files" must list every file of the add-on`)
	}
	onDisk, size, err := walk(dir)
	if err != nil {
		return e, err
	}
	if size > maxAddonSize {
		return e, fmt.Errorf("the add-on weighs %d KB; keep it under %d KB", size>>10, maxAddonSize>>10)
	}
	listed := slices.Sorted(slices.Values(files))
	for _, f := range listed {
		if strings.HasSuffix(f, ".js") && !slices.Contains(onDisk, f) && fileExists(filepath.Join(dir, strings.TrimSuffix(f, ".js")+".ts")) {
			return e, fmt.Errorf("%s isn't compiled from its TypeScript yet: run bun run build:plugins", f)
		}
	}
	if !slices.Equal(listed, onDisk) {
		return e, fmt.Errorf(`"files" lists %v, but the folder holds %v`, listed, onDisk)
	}
	e.Path = string(kind) + "s/" + e.ID
	e.Files = listed
	return e, nil
}

// knownFields refuses a theme's manifest with a field themes don't have, as one
// misspelt, which the app passes over.
func knownFields(manifest []byte) error {
	var theme struct {
		addons.Theme
		addons.Facts
		Lyrics *addons.Lyrics `json:"lyrics"`
	}
	d := json.NewDecoder(bytes.NewReader(manifest))
	d.DisallowUnknownFields()
	if err := d.Decode(&theme); err != nil {
		return fmt.Errorf("theme.json: %w", err)
	}
	return nil
}

// walk lists the files of a folder, as slash paths, and their total size:
// the files the add-on ships, without the TypeScript a plugin is written
// in, which compiles to the JavaScript beside it.
func walk(dir string) ([]string, int64, error) {
	sizes := map[string]int64{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		sizes[path.Clean(filepath.ToSlash(rel))] = info.Size()
		return nil
	})
	var files []string
	var size int64
	for f, n := range sizes {
		if _, compiled := sizes[strings.TrimSuffix(f, ".ts")+".js"]; compiled && strings.HasSuffix(f, ".ts") && !strings.HasSuffix(f, ".d.ts") {
			continue
		}
		files = append(files, f)
		size += n
	}
	slices.Sort(files)
	return files, size, err
}

// fileExists tells whether a file is there.
func fileExists(name string) bool {
	_, err := os.Stat(name)
	return err == nil
}
