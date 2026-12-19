package radio

import (
	"net/url"
	"slices"
	"testing"
)

func TestParsePlaylist(t *testing.T) {
	base, _ := url.Parse("http://radio.example/listen/list.m3u")
	for _, c := range []struct {
		name, in string
		want     []string
		hls      bool
	}{
		{"pls", "[playlist]\r\nNumberOfEntries=2\r\nFile1=http://a.example:8000/live\r\nTitle1=A\r\nLength1=-1\r\nFile2=https://b.example/live.mp3\r\nVersion=2\r\n",
			[]string{"http://a.example:8000/live", "https://b.example/live.mp3"}, false},
		{"m3u", "#EXTM3U\n#EXTINF:-1,A\nhttp://a.example/live\n\nhttp://b.example/x\n",
			[]string{"http://a.example/live", "http://b.example/x"}, false},
		{"relative", "live.mp3\n/other\n", []string{"http://radio.example/listen/live.mp3", "http://radio.example/other"}, false},
		{"bom", "\xef\xbb\xbfhttp://a.example/live\n", []string{"http://a.example/live"}, false},
		{"files and other schemes dropped", "file:///c:/x.mp3\nrtsp://a.example/x\nmms://a.example/x\nhttp://ok.example/\n", []string{"http://ok.example/"}, false},
		{"hls", "#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-TARGETDURATION:6\nseg0.aac\n", nil, true},
		{"empty", "", nil, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, hls := ParsePlaylist([]byte(c.in), base)
			if !slices.Equal(got, c.want) || hls != c.hls {
				t.Fatalf("got %q hls %v; want %q hls %v", got, hls, c.want, c.hls)
			}
		})
	}
}

func TestLooksLikePlaylist(t *testing.T) {
	for _, c := range []struct {
		address, ct string
		want        bool
	}{
		{"http://a.example/live.pls", "", true},
		{"http://a.example/Live.M3U?x=1", "text/plain", true},
		{"http://a.example/live", "audio/x-scpls; charset=utf-8", true},
		{"http://a.example/live", "audio/mpeg", false},
		{"http://a.example/live.mp3", "", false},
	} {
		if got := LooksLikePlaylist(c.address, c.ct); got != c.want {
			t.Errorf("LooksLikePlaylist(%q, %q) = %v", c.address, c.ct, got)
		}
	}
}
