package playlistio

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

// utf16le is text as the Music app writes its text exports: UTF-16 of
// little endian, after a byte order mark.
func utf16le(s string) []byte {
	out := []byte{0xFF, 0xFE}
	for _, u := range utf16.Encode([]rune(s)) {
		out = append(out, byte(u), byte(u>>8))
	}
	return out
}

// appleExportHeader is the first line of a text export of the Music app
// in English, as Apple's columns come.
var appleExportHeader = strings.Join([]string{"Name", "Artist", "Composer", "Album", "Grouping", "Work", "Movement Number",
	"Movement Count", "Movement Name", "Genre", "Size", "Time", "Disc Number", "Disc Count", "Track Number", "Track Count",
	"Year", "Date Modified", "Date Added", "Bit Rate", "Sample Rate", "Volume Adjustment", "Kind", "Equalizer", "Comments",
	"Plays", "Last Played", "Skips", "Last Skipped", "My Rating", "Location"}, "\t")

// appleRow is a row of a text export: the fields Apple's columns hold, the
// others as they are written, empty or a number.
func appleRow(title, artist, album, time, location string) string {
	cells := make([]string, 31)
	for i := range cells {
		cells[i] = "0"
	}
	cells[0], cells[1], cells[2], cells[3] = title, artist, "", album
	cells[4], cells[5], cells[8], cells[9] = "", "", "", "Pop"
	cells[11], cells[30] = time, location
	cells[17], cells[18], cells[26], cells[28] = "12/3/25, 9:41 AM", "12/3/25, 9:41 AM", "", ""
	cells[22], cells[23], cells[24] = "Apple Music AAC audio file", "", ""
	return strings.Join(cells, "\t")
}

// TestReadAppleTextExport reads a text export of the Music app as it
// writes it: UTF-16 with a mark, tabs, and a carriage return alone ending
// each line. Without the line breaks read, the whole file is one row.
func TestReadAppleTextExport(t *testing.T) {
	text := strings.Join([]string{
		appleExportHeader,
		appleRow("Harbour Lights", "Ola Brine", "Coastline", "3:35", "/Users/ola/Music/Harbour Lights.m4a"),
		appleRow("灯台守", "海野", "", "4:01", ""),
		appleRow("No Artist Song", "", "", "2:10", "Macintosh HD:Users:ola:Music:No Artist Song.mp3"),
		"",
	}, "\r")
	for _, name := range []string{"Road Trip.txt", "Road Trip"} {
		src, err := Read(filepath.Join(t.TempDir(), name), utf16le(text))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		l := only(t, src)
		if len(l.Entries) != 3 {
			t.Fatalf("%s: %d songs: %+v", name, len(l.Entries), l.Entries)
		}
		want := []Entry{
			{Title: "Harbour Lights", Artists: []string{"Ola Brine"}, Album: "Coastline", Duration: 215 * time.Second,
				Path: filepath.FromSlash("/Users/ola/Music/Harbour Lights.m4a")},
			{Title: "灯台守", Artists: []string{"海野"}, Duration: 241 * time.Second},
			{Title: "No Artist Song", Duration: 130 * time.Second, Path: filepath.FromSlash("/Users/ola/Music/No Artist Song.mp3")},
		}
		for i, w := range want {
			if !sameEntry(l.Entries[i], w) {
				t.Errorf("%s: song %d is %+v, want %+v", name, i, l.Entries[i], w)
			}
		}
	}
}

// TestReadAppleTextExportWindows reads the export of iTunes on Windows:
// CR LF lines and Windows' paths, which read on every system.
func TestReadAppleTextExportWindows(t *testing.T) {
	text := appleExportHeader + "\r\n" +
		appleRow("Harbour Lights", "Ola Brine", "Coastline", "215", `C:\Users\Ola\Music\iTunes\Harbour Lights.mp3`) + "\r\n"
	l := only(t, mustRead(t, "Road Trip.txt", utf16le(text)))
	if len(l.Entries) != 1 || l.Entries[0].Duration != 215*time.Second {
		t.Fatalf("reads %+v", l.Entries)
	}
	if got := l.Entries[0].Path; runtime.GOOS == "windows" && got != `C:\Users\Ola\Music\iTunes\Harbour Lights.mp3` ||
		runtime.GOOS != "windows" && got != `C:\Users\Ola\Music\iTunes\Harbour Lights.mp3` {
		t.Errorf("path %q", got)
	}
}

func mustRead(t *testing.T, name string, data []byte) Source {
	t.Helper()
	src, err := Read(filepath.Join(t.TempDir(), name), data)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return src
}

// TestReadAppleLocalizedHeader reads exports of systems in other languages:
// a header whose names MixMusic has no word for (Japanese here) is read by
// where Apple puts its columns, and German names by their words.
func TestReadAppleLocalizedHeader(t *testing.T) {
	cells := strings.Split(appleExportHeader, "\t")
	for i := range cells {
		cells[i] = "列" + string(rune('A'+i%26))
	}
	row := appleRow("Harbour Lights", "Ola Brine", "Coastline", "3:35", "file:///Users/ola/Music/H%C3%A9llo.m4a")
	l := only(t, mustRead(t, "ja.txt", utf16le(strings.Join(cells, "\t")+"\r"+row+"\r")))
	if len(l.Entries) != 1 || !sameEntry(l.Entries[0], Entry{Title: "Harbour Lights", Artists: []string{"Ola Brine"},
		Album: "Coastline", Duration: 215 * time.Second, Path: filepath.FromSlash("/Users/ola/Music/Héllo.m4a")}) {
		t.Fatalf("positional header reads %+v", l.Entries)
	}

	de := strings.NewReplacer("Name", "Titel", "Artist", "Interpret", "Time", "Zeit", "Location", "Speicherort").Replace(appleExportHeader)
	l = only(t, mustRead(t, "de.txt", utf16le(de+"\r"+row+"\r")))
	if len(l.Entries) != 1 || l.Entries[0].Title != "Harbour Lights" || l.Entries[0].Duration != 215*time.Second ||
		l.Entries[0].Path == "" {
		t.Fatalf("German header reads %+v", l.Entries)
	}
}

// TestReadAppleTextBareCR is a table whose lines end with a carriage
// return alone, which no CSV reader parts.
func TestReadAppleTextBareCR(t *testing.T) {
	l := only(t, mustRead(t, "a.tsv", []byte("Name\tArtist\rOne\tA\rTwo\tB\r")))
	if len(l.Entries) != 2 || l.Entries[1].Title != "Two" {
		t.Fatalf("reads %+v", l.Entries)
	}
}

// TestReadAppleM3U reads an M3U8 of the Music app: #EXTINF lines of the
// length and "Artist - Title", then the file.
func TestReadAppleM3U(t *testing.T) {
	text := "#EXTM3U\r#EXTINF:215,Ola Brine - Harbour Lights\r/Users/ola/Music/Harbour Lights.m4a\r" +
		"#EXTINF:241,海野 - 灯台守\rMacintosh HD:Users:ola:Music:x.mp3\r"
	l := only(t, mustRead(t, "Road Trip.m3u8", []byte(text)))
	if len(l.Entries) != 2 || l.Entries[0].Title != "Harbour Lights" || l.Entries[0].Duration != 215*time.Second ||
		l.Entries[1].Title != "灯台守" {
		t.Fatalf("reads %+v", l.Entries)
	}
}

// TestReadAppleXML reads an XML export of the Music app and a library's:
// the playlists the user picks from, without the library's own, folders,
// and what isn't music, with the characters XML escapes.
func TestReadAppleXML(t *testing.T) {
	src := read(t, "apple/Road Trip.xml")
	if len(src.Lists) != 2 || src.Lists[0].Name != "Road Trip" || src.Lists[1].Name != "Rainy" {
		t.Fatalf("lists %+v", src.Lists)
	}
	got := src.Lists[0].Entries
	if len(got) != 3 {
		t.Fatalf("%d songs: %+v", len(got), got)
	}
	want := []Entry{
		{Title: `Tin Roof Rain <Live> "Take 2"`, Artists: []string{"Tam Reed"}, Album: "Rooftops", Duration: 198 * time.Second},
		{Title: "Harbour Lights & Fog", Artists: []string{"Ola Brine"}, Album: "Coastline", Duration: 215 * time.Second,
			Path: filepath.FromSlash("/Users/ola/Music/Music/Media.localized/Ola Brine/Coastline/01 Harbour Lights.m4a")},
		{Title: "灯台守", Artists: []string{"海野"}, Duration: 241500 * time.Millisecond},
	}
	for i, w := range want {
		if !sameEntry(got[i], w) {
			t.Errorf("song %d is %+v, want %+v", i, got[i], w)
		}
	}
	// The same bytes in UTF-16, and pasted, read alike.
	data, _ := os.ReadFile(filepath.Join("testdata", "apple", "Road Trip.xml"))
	if s := mustRead(t, "x.xml", utf16le(string(data))); len(s.Lists) != 2 {
		t.Errorf("UTF-16 reads %d lists", len(s.Lists))
	}
	if s, err := ReadText("pasted", string(data)); err != nil || len(s.Lists) != 2 {
		t.Errorf("pasted reads %d lists, %v", len(s.Lists), err)
	}
}

// TestReadAppleXMLBad is XML that is no list of the Music app's, or that
// nests too deep.
func TestReadAppleXMLBad(t *testing.T) {
	for name, text := range map[string]string{
		"html":  "<html><body>hi</body></html>",
		"empty": `<?xml version="1.0"?><plist version="1.0"><dict></dict></plist>`,
		"deep":  `<plist>` + strings.Repeat("<array>", 40) + strings.Repeat("</array>", 40) + `</plist>`,
		"cut":   `<plist version="1.0"><dict><key>Tracks</key><dict><key>1</key><dict>`,
	} {
		if _, err := Read("x.xml", []byte(text)); err == nil {
			t.Errorf("%s reads", name)
		}
	}
}

// TestLocationPath is where a Location cell points.
func TestLocationPath(t *testing.T) {
	for in, want := range map[string]string{
		"":                                     "",
		"https://example.com/a":                "",
		"Macintosh HD:Users:ola:Music:a.mp3":   filepath.FromSlash("/Users/ola/Music/a.mp3"),
		"/Users/ola/a b.mp3":                   filepath.FromSlash("/Users/ola/a b.mp3"),
		"file://localhost/Users/ola/a%20b.mp3": filepath.FromSlash("/Users/ola/a b.mp3"),
		"just a name":                          "",
	} {
		if got := locationPath(in); got != want {
			t.Errorf("locationPath(%q) = %q, want %q", in, got, want)
		}
	}
	if !slices.Equal([]string{"a"}, []string{"a"}) {
		t.Fatal()
	}
}
