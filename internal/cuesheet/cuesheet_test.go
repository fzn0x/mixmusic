package cuesheet

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/encoding/unicode"
)

// sheetOf is a sheet as a ripper writes one, of an album and its tracks.
func sheetOf(file, title, performer string, tracks ...string) string {
	var b strings.Builder
	b.WriteString("REM GENRE Rock\r\nREM DATE 1997\r\nREM DISCID 860B640B\r\nREM COMMENT \"ExactAudioCopy v1.0\"\r\n")
	b.WriteString("PERFORMER \"" + performer + "\"\r\nTITLE \"" + title + "\"\r\nFILE \"" + file + "\" WAVE\r\n")
	for i, t := range tracks {
		n := string(rune('1' + i))
		b.WriteString("  TRACK 0" + n + " AUDIO\r\n    TITLE \"" + t + "\"\r\n    PERFORMER \"" + performer + "\"\r\n")
		if i > 0 {
			b.WriteString("    INDEX 00 0" + string(rune('0'+i)) + ":59:00\r\n")
		}
		b.WriteString("    INDEX 01 0" + string(rune('0'+2*i)) + ":00:10\r\n")
	}
	return b.String()
}

func TestParse(t *testing.T) {
	text := `REM GENRE "Art Rock"
REM DATE 1997-05-21
REM DISCNUMBER 2/3
CATALOG 0724385522925
PERFORMER "Radio "The" Heads"
TITLE "OK Computer"
FILE "D:\rips\OK Computer.wav" WAVE
  TRACK 01 AUDIO
    TITLE "Airbag"
    PERFORMER "Guests"
    ISRC GBAYE9700105
    REM REPLAYGAIN_TRACK_GAIN -7.5 dB
    INDEX 00 00:00:00
    INDEX 01 00:00:32
  TRACK 02 AUDIO
    TITLE Paranoid Android
    INDEX 00 04:44:00
    INDEX 01 04:44:42
    INDEX 02 05:00:00
  TRACK 03 MODE1/2352
    INDEX 01 120:08:74
`
	got, err := ParseText(text)
	if err != nil {
		t.Fatal(err)
	}
	want := Sheet{Title: "OK Computer", Performer: `Radio "The" Heads`, Genre: "Art Rock", Year: 1997, Disc: 2,
		Files: []File{{Name: "OK Computer.wav", Tracks: []Track{
			{Number: 1, Title: "Airbag", Performer: "Guests", Start: 32},
			{Number: 2, Title: "Paranoid Android", Start: (4*60+44)*75 + 42},
			{Number: 3, Start: (120*60+8)*75 + 74, Data: true},
		}}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

// A sheet of a file a track, as rippers write with the gap before a track
// at the end of the file before, gives each track to the file it starts in.
func TestParseFileEach(t *testing.T) {
	got, err := ParseText(`FILE "01.wav" WAVE
  TRACK 01 AUDIO
    INDEX 01 00:00:00
  TRACK 02 AUDIO
    INDEX 00 03:10:00
FILE 02.wav WAVE
    TITLE "Second"
    INDEX 01 00:00:00
`)
	if err != nil {
		t.Fatal(err)
	}
	want := []File{{Name: "01.wav", Tracks: []Track{{Number: 1}}}, {Name: "02.wav", Tracks: []Track{{Number: 2, Title: "Second"}}}}
	if !reflect.DeepEqual(got.Files, want) {
		t.Errorf("got %+v, want %+v", got.Files, want)
	}
}

func TestParseBroken(t *testing.T) {
	track := func(n, at string) string { return "TRACK " + n + " AUDIO\nINDEX 01 " + at + "\n" }
	for name, text := range map[string]string{
		"empty":          "",
		"no tracks":      `FILE "a.wav" WAVE`,
		"other text":     "Ripped with love.\nEnjoy!",
		"no index":       "FILE a.wav WAVE\nTRACK 01 AUDIO\nTITLE x\n" + track("02", "00:10:00"),
		"no last index":  "FILE a.wav WAVE\n" + track("01", "00:00:00") + "TRACK 02 AUDIO\nINDEX 00 00:10:00",
		"backwards":      "FILE a.wav WAVE\n" + track("01", "00:10:00") + track("02", "00:09:00"),
		"at once":        "FILE a.wav WAVE\n" + track("01", "00:10:00") + track("02", "00:10:00"),
		"same number":    "FILE a.wav WAVE\n" + track("01", "00:00:00") + track("01", "00:10:00"),
		"bad seconds":    "FILE a.wav WAVE\n" + track("01", "00:60:00"),
		"bad frames":     "FILE a.wav WAVE\n" + track("01", "00:00:75"),
		"negative":       "FILE a.wav WAVE\n" + track("01", "-1:00:00"),
		"endless":        "FILE a.wav WAVE\n" + track("01", "99999999999:00:00"),
		"no number":      "FILE a.wav WAVE\n" + track("x", "00:00:00"),
		"too many":       "FILE a.wav WAVE\n" + strings.Repeat("TRACK 01 AUDIO\nFILE b WAVE\nINDEX 01 00:00:00\n", maxTracks+1),
		"larger than it": strings.Repeat("REM x\n", MaxSize/6+1),
	} {
		if s, err := ParseText(text); err == nil {
			t.Errorf("%s: no error, but %+v", name, s)
		}
	}
	if _, err := Parse([]byte("FILE a.wav WAVE\x00\xC3\x28"), nil); err == nil {
		t.Error("binary data: no error")
	}
}

// Each encoding a sheet is found in is told by its letters alone.
func TestEncodings(t *testing.T) {
	for _, c := range []struct {
		name             string
		enc              encoding.Encoding
		title, performer string
		tracks           []string
	}{
		{"UTF-8", encoding.Nop, "二人の記憶", "宇多田ヒカル", []string{"Café", "はじまり"}},
		{"UTF-8 with a BOM", unicode.UTF8BOM, "二人の記憶", "宇多田ヒカル", []string{"Café", "はじまり"}},
		{"UTF-16", unicode.UTF16(unicode.LittleEndian, unicode.UseBOM), "二人の記憶", "宇多田ヒカル", []string{"はじまり"}},
		{"Shift JIS", japanese.ShiftJIS, "無限の彼方へ", "東京事変", []string{"群青日和", "能動的三分間", "ソーシャルゲーム", "Intro"}},
		{"Shift JIS, kanji alone", japanese.ShiftJIS, "東京事変", "椎名林檎", []string{"群青日和", "修羅場"}},
		{"GBK", simplifiedchinese.GBK, "我很忙", "周杰伦", []string{"牛仔很忙", "彩虹", "青花瓷", "阳光宅男"}},
		{"GBK, traditional", simplifiedchinese.GBK, "我很忙", "周杰倫", []string{"牛仔很忙", "蒲公英的約定", "陽光宅男", "最長的電影"}},
		{"Big5", traditionalchinese.Big5, "我很忙", "周杰倫", []string{"牛仔很忙", "蒲公英的約定", "陽光宅男", "最長的電影"}},
		{"EUC-KR", korean.EUCKR, "좋은 날", "아이유", []string{"잔소리", "너랑 나", "분홍신"}},
		{"Windows-1251", charmap.Windows1251, "Группа крови", "Кино", []string{"Закрой за мной дверь", "Война", "Спокойная ночь"}},
		{"Windows-1252", charmap.Windows1252, "Ágætis byrjun", "Sigur Rós", []string{"Svefn-g-englar", "Starálfur", "Flugufrelsarinn", "Ný batterí"}},
		{"Windows-1252, capitals alone", charmap.Windows1252, "Die Ärzte", "Die Ärzte", []string{"Intro", "Outro"}},
		{"Windows-1252, a capital first", charmap.Windows1252, "Live i Århus", "Ásgeir", []string{"Intro"}},
		{"Windows-1252, an accent for an apostrophe", charmap.Windows1252, "Don´t Stop", "Band", []string{"L´amour", "Intro"}},
		{"Windows-1252, Spanish", charmap.Windows1252, "¡Viva!", "Coro", []string{"¿Por Que", "Intro"}},
		{"Windows-1252, a quote", charmap.Windows1252, "Don’t Stop", "Mötley Crüe", []string{"Für Elise", "Über allen"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			data, err := c.enc.NewEncoder().Bytes([]byte(sheetOf("album.wav", c.title, c.performer, c.tracks...)))
			if err != nil {
				t.Fatal(err)
			}
			s, err := Parse(data, nil)
			if err != nil {
				t.Fatal(err)
			}
			if s.Title != c.title || s.Performer != c.performer || s.Year != 1997 || s.Genre != "Rock" {
				t.Errorf("the album reads %q by %q, %d, %q", s.Title, s.Performer, s.Year, s.Genre)
			}
			for i, tr := range s.Files[0].Tracks {
				if tr.Title != c.tracks[i] {
					t.Errorf("track %d reads %q, want %q", i+1, tr.Title, c.tracks[i])
				}
			}
		})
	}
}

// A sheet whose letters could be of two encodings is read in the one under
// which it names a file that's there.
func TestEncodingByFile(t *testing.T) {
	// Hanzi whose bytes are Hangul's as well.
	const file = "北京.wav"
	data, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(sheetOf(file, "北京", "北京", "北京")))
	if err != nil {
		t.Fatal(err)
	}
	s, err := Parse(data, func(name string) bool { return name == file })
	if err != nil || s.Files[0].Name != file || s.Title != "北京" {
		t.Errorf("read %+v, %v", s, err)
	}
}

func TestFramesDuration(t *testing.T) {
	for f, want := range map[Frames]time.Duration{0: 0, 75: time.Second, 1: 13333333, 74: 986666666, 75*60 + 3: time.Minute + 40*time.Millisecond} {
		if got := f.Duration(); got != want {
			t.Errorf("%d frames are %v, want %v", f, got, want)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte(sheetOf("a.wav", "b", "c", "d", "e")))
	sjis, _ := japanese.ShiftJIS.NewEncoder().Bytes([]byte(sheetOf("夜.wav", "夜", "夜", "夜")))
	f.Add(sjis)
	f.Fuzz(func(t *testing.T, data []byte) {
		s, err := Parse(data, func(string) bool { return true })
		if err != nil {
			return
		}
		for _, file := range s.Files {
			last := Frames(-1)
			for _, tr := range file.Tracks {
				if tr.Start <= last {
					t.Fatalf("the tracks of %q are out of order: %+v", file.Name, file.Tracks)
				}
				last = tr.Start
			}
		}
	})
}
