package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/egoist/mygo/i18n"

	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/internal/tools"
	"github.com/fzn0x/mixmusic/locales"
)

func resolveBotError(t *testing.T) error {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(req.URL.Path, "visitor_id") {
			_, _ = w.Write([]byte(`{"responseContext":{"visitorData":"v1"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"playabilityStatus":{"status":"LOGIN_REQUIRED","reason":"Sign in to confirm you're not a bot"}}`))
	}))
	t.Cleanup(srv.Close)
	m := tools.New(t.TempDir())
	m.Phone = true
	r := stream.NewResolver(m, t.TempDir())
	r.Direct = stream.NewDirect()
	r.Direct.BaseURL = srv.URL
	r.Direct.HTTP = srv.Client()
	_, err := r.Resolve(context.Background(), "pFptt7Cargc")
	if stream.Reason(err) != stream.ReasonBot {
		t.Fatalf("got reason %q for %v, want %q", stream.Reason(err), err, stream.ReasonBot)
	}
	return err
}

// TestBotCheckErrorNamesDeviceSteps checks that YouTube's bot-check alert
// lists sign-in, Play audio as your account, yt-dlp and network steps on a
// computer, and only network steps on a phone, tablet or TV (#1416).
func TestBotCheckErrorNamesDeviceSteps(t *testing.T) {
	wasLocale := i18n.Locale()
	i18n.SetLocaleFunc(func() string { return "en" })
	t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return wasLocale }) })
	defer func(was bool) { onPhone = was }(onPhone)
	botErr := resolveBotError(t)

	onPhone = false
	got := ErrorText(botErr)
	if got != locales.ErrorStreamBot() {
		t.Errorf("computer: got %q, want %q", got, locales.ErrorStreamBot())
	}
	for _, want := range []string{"Settings › Accounts", "Play audio as your account", "yt-dlp", "VPN"} {
		if !strings.Contains(got, want) {
			t.Errorf("computer alert %q misses %q", got, want)
		}
	}

	onPhone = true
	got = ErrorText(botErr)
	if got != locales.ErrorStreamBotDevice() {
		t.Errorf("phone: got %q, want %q", got, locales.ErrorStreamBotDevice())
	}
	if !strings.Contains(got, "VPN") {
		t.Errorf("phone alert %q misses VPN", got)
	}
	for _, bad := range []string{"yt-dlp", "Play audio as your account"} {
		if strings.Contains(got, bad) {
			t.Errorf("phone alert %q names %q", got, bad)
		}
	}
}
