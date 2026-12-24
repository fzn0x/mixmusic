package main

import (
	"archive/zip"
	"crypto/sha256"
	"debug/macho"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// root is the repository's, from this directory.
const root = "../.."

var released = time.Date(2026, 12, 25, 8, 30, 0, 0, time.FixedZone("", 7*3600))

// info is an Info.plist as MyGo writes it, with values of each kind.
const info = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleExecutable</key>
	<string>MixMusic</string>
	<key>CFBundleIdentifier</key>
	<string>app.mixmusic.desktop</string>
	<key>CFBundleShortVersionString</key>
	<string>1.2.3</string>
	<key>CFBundleURLTypes</key>
	<array>
		<dict>
			<key>CFBundleURLSchemes</key>
			<array>
				<string>mixmusic</string>
			</array>
		</dict>
	</array>
	<key>CFBundleVersion</key>
	<string>45</string>
	<key>LSRequiresIPhoneOS</key>
	<true/>
	<key>MinimumOSVersion</key>
	<string>17.0</string>
	<key>NSLocalNetworkUsageDescription</key>
	<string>Finds your speakers &amp; TVs.</string>
	<key>NSMicrophoneUsageDescription</key>
	<string>Hears a song.</string>
</dict>
</plist>
`

// program is the header of a Mach-O file of a kind for a processor.
func program(cpu macho.Cpu, kind macho.Type) string {
	var b []byte
	for _, v := range []uint32{macho.Magic64, uint32(cpu), 0, uint32(kind), 0, 0, 0, 0} {
		b = binary.LittleEndian.AppendUint32(b, v)
	}
	return string(b)
}

// ipaOf writes an IPA of files by its name in the release of 1.2.3.
func ipaOf(t *testing.T, files map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "mixmusic-1.2.3-ios.ipa")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z := zip.NewWriter(f)
	for name, content := range files {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func app123(info string) map[string]string {
	return map[string]string{bundle + "Info.plist": info, bundle + "MixMusic": program(macho.CpuArm64, macho.TypeExec)}
}

// What AltStore and SideStore compare with the IPA is the IPA's own.
func TestSourceTellsOfTheIPA(t *testing.T) {
	ipa := ipaOf(t, app123(info))
	b, err := sourceOf("1.2.3", ipa, released)
	if err != nil {
		t.Fatal(err)
	}
	var s source
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	if len(s.Apps) != 1 || len(s.Apps[0].Versions) != 1 {
		t.Fatalf("not one app of one version:\n%s", b)
	}
	file, err := os.ReadFile(ipa)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(file)
	want := version{
		Version:      "1.2.3",
		BuildVersion: "45",
		Date:         "2026-12-25T01:30:00Z",
		Description:  "What's new: https://github.com/fzn0x/mixmusic/releases/tag/v1.2.3",
		DownloadURL:  "https://github.com/fzn0x/mixmusic/releases/download/v1.2.3/mixmusic-1.2.3-ios.ipa",
		Size:         int64(len(file)),
		SHA256:       hex.EncodeToString(sum[:]),
		MinOSVersion: "17.0",
	}
	a := s.Apps[0]
	if a.Versions[0] != want {
		t.Errorf("the version is\n%+v, not\n%+v", a.Versions[0], want)
	}
	p := a.Permissions.Privacy
	if len(p) != 2 || p["NSLocalNetworkUsageDescription"] != "Finds your speakers & TVs." || p["NSMicrophoneUsageDescription"] != "Hears a song." {
		t.Errorf("the privacy permissions are %q", p)
	}
	// AltStore reads a list there, and refuses null.
	if !strings.Contains(string(b), `"entitlements": []`) {
		t.Errorf("no empty list of entitlements in\n%s", b)
	}
	// Both apps know MixMusic by its identifier, which must not move.
	config, err := os.ReadFile(filepath.Join(root, "mygo.config.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if a.BundleIdentifier != identifier || !strings.Contains(string(config), `identifier: "`+identifier+`"`) {
		t.Errorf("the source's identifier, %s, isn't mygo.config.ts's", a.BundleIdentifier)
	}
}

// The icon is a file of the repository, at the release's tag.
func TestIconIsThere(t *testing.T) {
	b, err := sourceOf("1.2.3", ipaOf(t, app123(info)), released)
	if err != nil {
		t.Fatal(err)
	}
	icons := regexp.MustCompile(`"iconURL": "https://raw\.githubusercontent\.com/fzn0x/mixmusic/v1\.2\.3/([^"]+)"`).FindAllSubmatch(b, -1)
	if len(icons) != 2 {
		t.Fatalf("%d icons at the tag, not the source's and the app's, in\n%s", len(icons), b)
	}
	for _, m := range icons {
		if _, err := os.Stat(filepath.Join(root, string(m[1]))); err != nil {
			t.Error(err)
		}
	}
}

// An IPA the two apps, or an iPhone, would refuse makes no source.
func TestRefusesAnotherIPA(t *testing.T) {
	without := func(key string) string {
		return regexp.MustCompile(`\t<key>`+key+`</key>\n\t<string>[^<]*</string>\n`).ReplaceAllString(info, "")
	}
	for name, c := range map[string]struct {
		files map[string]string
		err   string
	}{
		"another version":    {app123(strings.Replace(info, "1.2.3", "1.2.2", 1)), `CFBundleShortVersionString is "1.2.2"`},
		"another identifier": {app123(strings.Replace(info, "app.mixmusic.desktop", "app.mixmusic.test", 1)), `CFBundleIdentifier is "app.mixmusic.test"`},
		"no build number":    {app123(without("CFBundleVersion")), "no CFBundleVersion"},
		"no oldest iOS":      {app123(without("MinimumOSVersion")), "no MinimumOSVersion"},
		"no app":             {map[string]string{"MixMusic.app/Info.plist": info}, "holds no Payload/MixMusic.app/Info.plist"},
		"no executable":      {map[string]string{bundle + "Info.plist": info}, "holds no Payload/MixMusic.app/MixMusic"},
		"a Mac's chip": {map[string]string{bundle + "Info.plist": info, bundle + "MixMusic": program(macho.CpuAmd64, macho.TypeExec)},
			"not a program for arm64"},
		"a library": {map[string]string{bundle + "Info.plist": info, bundle + "MixMusic": program(macho.CpuArm64, macho.TypeDylib)},
			"not a program for arm64"},
		"no program":  {map[string]string{bundle + "Info.plist": info, bundle + "MixMusic": "#!/bin/sh"}, "its executable, MixMusic"},
		"not a plist": {map[string]string{bundle + "Info.plist": "bplist00"}, "its Info.plist"},
	} {
		if _, err := sourceOf("1.2.3", ipaOf(t, c.files), released); err == nil || !strings.Contains(err.Error(), c.err) {
			t.Errorf("%s: %v, not an error with %q", name, err, c.err)
		}
	}
	good := ipaOf(t, app123(info))
	for _, v := range []string{"", "1.2.4"} {
		if _, err := sourceOf(v, good, released); err == nil {
			t.Errorf("-version %q takes %s", v, filepath.Base(good))
		}
	}
}
