package recognize

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The answers in testdata are the services' own examples: AudD's of its
// standard recognition at https://docs.audd.io, trimmed, and ACRCloud's
// of its identification at
// https://docs.acrcloud.com/reference/identification-api, made valid
// JSON; their errors as the docs list them.

func readAnswer(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseAudD(t *testing.T) {
	got, err := parseAudD(readAnswer(t, "audd-match.json"))
	if err != nil {
		t.Fatal(err)
	}
	want := Song{
		Title: "Warriors", Artist: "Imagine Dragons", Album: "Warriors", Genre: "Alternative",
		Released: "2014-09-18", Label: "Universal Music", ISRC: "USUM71414163",
		Cover:     "https://is2-ssl.mzstatic.com/image/thumb/Music128/v4/f4/78/f5/f478f58e-97cf-83b5-b5da-03d31f14e648/00602547623805.rgb.jpg/600x600bb.jpeg",
		Link:      "https://lis.tn/Warriors",
		LinkName:  "AudD",
		SpotifyID: "1lgN0A2Vki2FTON5PYq42m",
	}
	if got != want {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestParseAudDNoMatch(t *testing.T) {
	for _, body := range []string{string(readAnswer(t, "audd-none.json")), `{"status":"success","result":[]}`} {
		if _, err := parseAudD([]byte(body)); KindOf(err) != NoMatch {
			t.Errorf("%s: got %v, want no match", body, err)
		}
	}
}

func TestParseAudDErrors(t *testing.T) {
	_, err := parseAudD(readAnswer(t, "audd-error.json"))
	var e *Error
	if !asError(err, &e) || e.Kind != Refused || e.Code != 900 || !strings.Contains(e.Message, "wrong api_token") {
		t.Fatalf("got %v", err)
	}
	for code, want := range map[int]Kind{901: Refused, 902: Limit, 611: Busy, 300: NoMatch, 500: Unreadable, 700: Unreadable} {
		body := `{"status":"error","error":{"error_code":` + itoa(code) + `,"error_message":"x"}}`
		if _, err := parseAudD([]byte(body)); KindOf(err) != want {
			t.Errorf("#%d: got %v, want %v", code, err, want)
		}
	}
	for _, body := range []string{`<html>`, `{"status":"maybe"}`} {
		if _, err := parseAudD([]byte(body)); KindOf(err) != Unreadable {
			t.Errorf("%s: got %v, want unreadable", body, err)
		}
	}
}

// TestParseAudDUnsafe keeps no cover nor link off the services' hosts,
// and cleans the text.
func TestParseAudDUnsafe(t *testing.T) {
	body := `{"status":"success","result":{"title":"A\u202eB\n\tC","artist":"X","song_link":"http://lis.tn/x",
		"apple_music":{"artwork":{"url":"https://evil.example/{w}x{h}.jpg"},"isrc":"bad"},
		"spotify":{"id":"../../x","album":{"images":[{"url":"https://i.scdn.co.evil.example/a"}]}}}}`
	got, err := parseAudD([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	got = got.cleaned()
	if got.Title != "AB C" || got.Cover != "" || got.Link != "" || got.SpotifyID != "" || got.ISRC != "" {
		t.Errorf("got %+v", got)
	}
}

func TestAudDRequest(t *testing.T) {
	var form map[string][]string
	var clip []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
		}
		form = r.MultipartForm.Value
		f, h, err := r.FormFile("file")
		if err != nil {
			t.Fatal(err)
		}
		if h.Header.Get("Content-Type") != "audio/wav" {
			t.Errorf("the clip's type is %q", h.Header.Get("Content-Type"))
		}
		clip, _ = io.ReadAll(f)
		w.Write(readAnswer(t, "audd-match.json"))
	}))
	defer srv.Close()
	a := &AudD{Token: "tok", Endpoint: srv.URL, HTTP: srv.Client()}
	sent := wav(tone(4 * Rate))
	song, err := a.Identify(context.Background(), sent)
	if err != nil || song.Title != "Warriors" {
		t.Fatalf("got %+v, %v", song, err)
	}
	if form["api_token"][0] != "tok" || form["return"][0] != "apple_music,spotify" {
		t.Errorf("sent %v", form)
	}
	if string(clip) != string(sent) {
		t.Error("the clip changed on its way")
	}
}

// TestAudDStatus: an answer that isn't AudD's, as a proxy's page, tells
// the status.
func TestAudDStatus(t *testing.T) {
	for status, want := range map[int]Kind{429: Busy, 503: Busy, 403: Refused, 404: Unreadable} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
			w.Write([]byte("<html>no</html>"))
		}))
		_, err := (&AudD{Token: "t", Endpoint: srv.URL, HTTP: srv.Client()}).Identify(context.Background(), wav(tone(Rate)))
		srv.Close()
		var e *Error
		if !asError(err, &e) || e.Kind != want || (status == 429) != (e.status == 429) {
			t.Errorf("HTTP %d: got %v, want %v", status, err, want)
		}
	}
}

func TestAudDOffline(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	_, err := (&AudD{Token: "t", Endpoint: url, HTTP: &http.Client{Timeout: time.Second}}).Identify(context.Background(), wav(tone(Rate)))
	if KindOf(err) != Offline {
		t.Errorf("got %v, want offline", err)
	}
}

func TestParseACRCloud(t *testing.T) {
	got, err := parseACRCloud(readAnswer(t, "acr-match.json"))
	if err != nil {
		t.Fatal(err)
	}
	want := Song{
		Title: "Hello", Artist: "Adele", Album: "Hello", Genre: "Pop", Released: "2015-10-23",
		Label: "XL Recording", ISRC: "GBBKS1500214",
		Link: "https://open.spotify.com/track/4aebBr4JAihzJQR0CiIZJv", LinkName: "Spotify",
		SpotifyID: "4aebBr4JAihzJQR0CiIZJv", YouTubeID: "YQHsXMglC9A",
	}
	if got != want {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestParseACRCloudStatus(t *testing.T) {
	if _, err := parseACRCloud(readAnswer(t, "acr-none.json")); KindOf(err) != NoMatch {
		t.Errorf("1001: got %v", err)
	}
	if _, err := parseACRCloud(readAnswer(t, "acr-key.json")); KindOf(err) != Refused {
		t.Errorf("3001: got %v", err)
	}
	for code, want := range map[int]Kind{3014: Refused, 3003: Limit, 3015: Busy, 2004: NoMatch, 3006: Unreadable} {
		body := `{"status":{"msg":"x","version":"1.0","code":` + itoa(code) + `}}`
		if _, err := parseACRCloud([]byte(body)); KindOf(err) != want {
			t.Errorf("%d: got %v, want %v", code, err, want)
		}
	}
	if _, err := parseACRCloud([]byte(`{}`)); KindOf(err) != Unreadable {
		t.Errorf("no status: got %v", err)
	}
}

// TestParseACRCloudLinks: without Spotify, the link is Deezer's, then
// YouTube Music's; external_metadata's entries may be lists.
func TestParseACRCloudLinks(t *testing.T) {
	body := `{"status":{"code":0},"metadata":{"music":[{"title":"T","artists":[{"name":"A"},{"name":"B"}],
		"external_metadata":{"deezer":[{"track":{"id":110265034}}],"youtube":{"vid":"YQHsXMglC9A"}}}]}}`
	got, err := parseACRCloud([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if got.Artist != "A, B" || got.Link != "https://www.deezer.com/track/110265034" || got.LinkName != "Deezer" || got.YouTubeID != "YQHsXMglC9A" {
		t.Errorf("got %+v", got)
	}
	body = `{"status":{"code":0},"metadata":{"music":[{"title":"T","external_metadata":{"youtube":{"vid":"YQHsXMglC9A"}}}]}}`
	if got, _ := parseACRCloud([]byte(body)); got.Link != "https://music.youtube.com/watch?v=YQHsXMglC9A" {
		t.Errorf("got %+v", got)
	}
}

// TestACRCloudSignature checks the signature against one Python's hmac
// and base64 made, as ACRCloud's sample signs.
func TestACRCloudSignature(t *testing.T) {
	a := &ACRCloud{AccessKey: "key123", AccessSecret: "secret456"}
	if got, want := a.sign("1700000000"), "mfb7zDTb/Y4AuFoDlzYhPIrp/AM="; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestACRCloudRequest(t *testing.T) {
	var form map[string][]string
	var path string
	var clip []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
		}
		form = r.MultipartForm.Value
		f, _, err := r.FormFile("sample")
		if err != nil {
			t.Fatal(err)
		}
		clip, _ = io.ReadAll(f)
		w.Write(readAnswer(t, "acr-match.json"))
	}))
	defer srv.Close()
	a := &ACRCloud{Host: strings.TrimPrefix(srv.URL, "http://"), AccessKey: "key123", AccessSecret: "secret456",
		HTTP: srv.Client(), scheme: "http", Now: func() time.Time { return time.Unix(1700000000, 0) }}
	sent := wav(tone(4 * Rate))
	song, err := a.Identify(context.Background(), sent)
	if err != nil || song.Title != "Hello" {
		t.Fatalf("got %+v, %v", song, err)
	}
	want := map[string]string{"access_key": "key123", "data_type": "audio", "signature_version": "1",
		"timestamp": "1700000000", "signature": "mfb7zDTb/Y4AuFoDlzYhPIrp/AM=", "sample_bytes": itoa(len(sent))}
	for k, v := range want {
		if got := form[k]; len(got) != 1 || got[0] != v {
			t.Errorf("%s: sent %v, want %s", k, got, v)
		}
	}
	if path != "/v1/identify" || string(clip) != string(sent) {
		t.Errorf("sent to %s, %d bytes", path, len(clip))
	}
}

func TestACRHost(t *testing.T) {
	for in, want := range map[string]string{
		"identify-eu-west-1.acrcloud.com":            "identify-eu-west-1.acrcloud.com",
		" https://Identify-US-West-2.acrcloud.com/ ": "identify-us-west-2.acrcloud.com",
		"identify-cn-north-1.acrcloud.cn":            "identify-cn-north-1.acrcloud.cn",
		"evil.example":                               "",
		"acrcloud.com.evil.example":                  "",
		"identify.acrcloud.com/v1":                   "",
		"user@identify.acrcloud.com":                 "",
		"http://identify.acrcloud.com":               "",
	} {
		got, err := ACRHost(in)
		if got != want || (err != nil) != (want == "") {
			t.Errorf("%q: got %q, %v", in, got, err)
		}
	}
	// A host off ACRCloud's is never asked.
	_, err := (&ACRCloud{Host: "evil.example"}).Identify(context.Background(), wav(tone(Rate)))
	if KindOf(err) != Refused {
		t.Errorf("got %v", err)
	}
}

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		"  Hello\n\tWorld  ":     "Hello World",
		"a\x00b\x1bc":            "abc",
		"\u202eevil\u2066x":      "evilx",
		strings.Repeat("é", 300): strings.Repeat("é", MaxText),
		"":                       "",
	} {
		if got := clean(in); got != want {
			t.Errorf("clean(%q) = %q, want %q", in, got, want)
		}
	}
	if got := clean(strings.Repeat("a ", 200)); len([]rune(got)) > MaxText || strings.HasSuffix(got, " ") {
		t.Errorf("got %d characters: %q", len([]rune(got)), got)
	}
}

func TestSafeURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://is1-ssl.mzstatic.com/a.jpg": "https://is1-ssl.mzstatic.com/a.jpg",
		"https://mzstatic.com/a.jpg":         "https://mzstatic.com/a.jpg",
		"http://is1-ssl.mzstatic.com/a.jpg":  "",
		"https://mzstatic.com.evil/a.jpg":    "",
		"https://evilmzstatic.com/a.jpg":     "",
		"https://u@mzstatic.com/a.jpg":       "",
		"javascript:alert(1)":                "",
	} {
		if got := safeURL(in, "mzstatic.com"); got != want {
			t.Errorf("safeURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestISRC(t *testing.T) {
	for in, want := range map[string]string{"USUM71414163": "USUM71414163", "us-um7-14-14163": "USUM71414163", "GBBKS1500214": "GBBKS1500214",
		"1SUM71414163": "", "USUM7141416": "", "USUM7141416X": ""} {
		if got := isrc(in); got != want {
			t.Errorf("isrc(%q) = %q, want %q", in, got, want)
		}
	}
}
