// Command altstore checks the IPA of a version, MixMusic for iPhone and
// iPad (#1463), and writes the source that AltStore and SideStore read it
// from, mixmusic-altstore.json, which release.yml attaches to each release:
// a listener adds releases/latest/download/mixmusic-altstore.json once, and
// is offered each version after it.
//
// Both apps compare the IPA they download with its source, and refuse one
// whose version, build number or SHA-256 differs, or that asks for a
// permission the source doesn't name; SideStore refuses one of another size
// too. So all of those are read from the IPA itself.
//
//	go run ./tools/altstore -version 0.5.15 -ipa release/mixmusic-0.5.15-ios.ipa -o release/mixmusic-altstore.json
package main

import (
	"archive/zip"
	"bytes"
	"cmp"
	"crypto/sha256"
	"debug/macho"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	repo = "https://github.com/fzn0x/mixmusic"
	raw  = "https://raw.githubusercontent.com/fzn0x/mixmusic"
	// bundle is the app's folder in the IPA, and identifier the app's
	// (mygo.config.ts), which AltStore knows it by: a source that named
	// another would be another app to it.
	bundle     = "Payload/MixMusic.app/"
	identifier = "app.mixmusic.desktop"
	about      = `MixMusic is a free, open-source music player for YouTube Music and Spotify: one search, one queue, mixed playlists, synced lyrics and podcasts.

YouTube Music needs no account. Spotify plays with your own Spotify account, free or Premium.

Guides: https://mixmusic.functionx.dev/docs/`
)

// source is an AltStore source of one app, with the fields that AltStore
// and SideStore read
// (https://faq.altstore.io/developers/make-a-source). It has no
// marketplaceID: AltStore Classic refuses a source with one.
type source struct {
	Name        string `json:"name"`
	Subtitle    string `json:"subtitle"`
	Description string `json:"description"`
	IconURL     string `json:"iconURL"`
	Website     string `json:"website"`
	TintColor   string `json:"tintColor"`
	Apps        []app  `json:"apps"`
}

type app struct {
	Name             string      `json:"name"`
	BundleIdentifier string      `json:"bundleIdentifier"`
	DeveloperName    string      `json:"developerName"`
	Subtitle         string      `json:"subtitle"`
	Description      string      `json:"localizedDescription"`
	IconURL          string      `json:"iconURL"`
	TintColor        string      `json:"tintColor"`
	Category         string      `json:"category"`
	Versions         []version   `json:"versions"`
	Permissions      permissions `json:"appPermissions"`
}

type version struct {
	Version      string `json:"version"`
	BuildVersion string `json:"buildVersion"`
	Date         string `json:"date"`
	Description  string `json:"localizedDescription"`
	DownloadURL  string `json:"downloadURL"`
	Size         int64  `json:"size"`
	SHA256       string `json:"sha256"`
	MinOSVersion string `json:"minOSVersion"`
}

// permissions are what the app may ask for: the app is unsigned, so it has
// no entitlements, and its privacy permissions are its Info.plist's reasons.
type permissions struct {
	Entitlements []string          `json:"entitlements"`
	Privacy      map[string]string `json:"privacy"`
}

func main() {
	want := flag.String("version", "", "the version the IPA must carry, as 0.5.15")
	ipa := flag.String("ipa", "", "the IPA, mixmusic-<version>-ios.ipa")
	out := flag.String("o", "", "the file to write; standard output when empty")
	flag.Parse()
	b, err := sourceOf(*want, *ipa, time.Now())
	if err != nil {
		log.Fatal(err)
	}
	if *out == "" {
		_, err = os.Stdout.Write(b)
	} else {
		err = os.WriteFile(*out, b, 0o644)
	}
	if err != nil {
		log.Fatal(err)
	}
}

// sourceOf returns the source of the version want, whose IPA is the file
// ipa, released at now. The IPA has the name it has in the release, which
// the source's address ends in.
func sourceOf(want, ipa string, now time.Time) ([]byte, error) {
	name := "mixmusic-" + want + "-ios.ipa"
	if want == "" || filepath.Base(ipa) != name {
		return nil, fmt.Errorf("-ipa %q is not the release's %s", ipa, name)
	}
	f, err := os.Open(ipa)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sum := sha256.New()
	size, err := io.Copy(sum, f)
	if err != nil {
		return nil, err
	}
	z, err := zip.NewReader(f, size)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	info, err := infoOf(z)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	for key, value := range map[string]string{
		"CFBundleIdentifier":         identifier,
		"CFBundleShortVersionString": want,
	} {
		if info[key] != value {
			return nil, fmt.Errorf("%s: its %s is %q, not %q", name, key, info[key], value)
		}
	}
	for _, key := range []string{"CFBundleVersion", "MinimumOSVersion"} {
		if info[key] == "" {
			return nil, fmt.Errorf("%s: its Info.plist has no %s", name, key)
		}
	}
	privacy := map[string]string{}
	for key, value := range info {
		if strings.Contains(key, "UsageDescription") {
			privacy[key] = value
		}
	}
	const (
		subtitle = "YouTube Music and Spotify in one player"
		tint     = "#e6007e"
	)
	tag := "v" + want
	icon := raw + "/" + tag + "/brand/ios-icon.png"
	s := source{
		Name:        "MixMusic",
		Subtitle:    subtitle,
		Description: about,
		IconURL:     icon,
		Website:     "https://mixmusic.functionx.dev",
		TintColor:   tint,
		Apps: []app{{
			Name:             "MixMusic",
			BundleIdentifier: identifier,
			DeveloperName:    "fzn0x",
			Subtitle:         subtitle,
			Description:      about,
			IconURL:          icon,
			TintColor:        tint,
			Category:         "entertainment",
			Versions: []version{{
				Version:      want,
				BuildVersion: info["CFBundleVersion"],
				Date:         now.UTC().Format(time.RFC3339),
				Description:  "What's new: " + repo + "/releases/tag/" + tag,
				DownloadURL:  repo + "/releases/download/" + tag + "/" + name,
				Size:         size,
				SHA256:       hex.EncodeToString(sum.Sum(nil)),
				MinOSVersion: info["MinimumOSVersion"],
			}},
			Permissions: permissions{Entitlements: []string{}, Privacy: privacy},
		}},
	}
	b, err := json.MarshalIndent(s, "", "  ")
	return append(b, '\n'), err
}

// infoOf returns the strings of the Info.plist of the IPA's app, once it
// has found that the app's executable is a program for arm64.
func infoOf(z *zip.Reader) (map[string]string, error) {
	b, err := read(z, bundle+"Info.plist")
	if err != nil {
		return nil, err
	}
	info, err := plistStrings(b)
	if err != nil {
		return nil, fmt.Errorf("its Info.plist: %w", err)
	}
	exe := cmp.Or(info["CFBundleExecutable"], "MixMusic")
	if b, err = read(z, bundle+exe); err != nil {
		return nil, err
	}
	m, err := macho.NewFile(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("its executable, %s: %w", exe, err)
	}
	if m.Cpu != macho.CpuArm64 || m.Type != macho.TypeExec {
		return nil, fmt.Errorf("its executable, %s, is of the kind %v for %v, not a program for arm64", exe, m.Type, m.Cpu)
	}
	return info, nil
}

func read(z *zip.Reader, name string) ([]byte, error) {
	f, err := z.Open(name)
	if err != nil {
		return nil, fmt.Errorf("it holds no %s", name)
	}
	defer f.Close()
	return io.ReadAll(f)
}

// plistStrings returns the strings of the dictionary that an XML property
// list is, by their keys, and leaves out its values of other kinds.
func plistStrings(b []byte) (map[string]string, error) {
	var plist struct {
		XMLName xml.Name `xml:"plist"`
		Dict    struct {
			Items []struct {
				XMLName xml.Name
				Text    string `xml:",chardata"`
			} `xml:",any"`
		} `xml:"dict"`
	}
	if err := xml.Unmarshal(b, &plist); err != nil {
		return nil, err
	}
	out := map[string]string{}
	items := plist.Dict.Items
	for i := 0; i+1 < len(items); i += 2 {
		if items[i].XMLName.Local != "key" {
			return nil, errors.New("a value of its dictionary has no key")
		}
		if v := items[i+1]; v.XMLName.Local == "string" {
			out[items[i].Text] = v.Text
		}
	}
	return out, nil
}
