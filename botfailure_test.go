package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/player"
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

// TestBotCheckFailureToastAndDetails shows the device-appropriate bot-check
// alert and What to try checklist in the failure details dialog, while
// keeping Copy focused and the copied report in plain English (#1416).
func TestBotCheckFailureToastAndDetails(t *testing.T) {
	botErr := resolveBotError(t)
	err := bothFailed{
		errors.New("YouTube's player API answered LOGIN_REQUIRED: Sign in to confirm you're not a bot"),
		botErr,
	}

	for _, tc := range []struct {
		name       string
		phone      bool
		toast      string
		otherToast string
		wantTips   []string
		forbidTips []string
	}{
		{
			name:       "computer",
			phone:      false,
			toast:      locales.ErrorStreamBot(),
			otherToast: locales.ErrorStreamBotDevice(),
			wantTips: []string{
				locales.FailureBotSignIn(),
				locales.FailureBotAsAccount(),
				locales.FailureBotUpdateYTDLP(),
				locales.FailureBotNetwork(),
			},
		},
		{
			name:       "phone",
			phone:      true,
			toast:      locales.ErrorStreamBotDevice(),
			otherToast: locales.ErrorStreamBot(),
			wantTips:   []string{locales.FailureBotNetwork()},
			forbidTips: []string{
				locales.FailureBotSignIn(),
				locales.FailureBotAsAccount(),
				locales.FailureBotUpdateYTDLP(),
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = tc.phone
			var copied []string
			was := copyText
			copyText = func(text string) { copied = append(copied, text) }
			t.Cleanup(func() { copyText = was })

			s, tt := failedShellOf(t, err)
			if !tc.phone {
				// Root tests cannot flip internal/app's unexported onPhone;
				// TestBotCheckErrorNamesDeviceSteps covers the phone alert text.
				if !tt.HasText(tc.toast) || tt.HasText(tc.otherToast) {
					t.Fatalf("toast wants %q, not %q: %q", tc.toast, tc.otherToast, tt.Texts())
				}
			}
			if err := tt.Click("details"); err != nil {
				t.Fatalf("click details: %v", err)
			}
			s.drain()
			tt.Frame()
			if !tt.HasText(locales.FailureBotTryTitle()) {
				t.Fatalf("details miss %q: %q", locales.FailureBotTryTitle(), tt.Texts())
			}
			for _, tip := range tc.wantTips {
				if !tt.HasText(tip) {
					t.Errorf("details miss tip %q: %q", tip, tt.Texts())
				}
			}
			for _, bad := range tc.forbidTips {
				if tt.HasText(bad) {
					t.Errorf("details show %q: %q", bad, tt.Texts())
				}
			}
			if !tt.Focused("copy the details") {
				t.Errorf("Copy lost initial focus: %q", tt.Texts())
			}
			if err := tt.Click("copy the details"); err != nil {
				t.Fatalf("click copy: %v", err)
			}
			s.drain()
			tt.Frame()
			if len(copied) != 1 || strings.Contains(copied[0], locales.FailureBotTryTitle()) {
				t.Errorf("copied report = %q, should stay plain English without checklist", copied)
			}
		})
	}
}

// TestIsBotFailure checks which step sequences show the bot-check checklist,
// skipping trailing "not asked: ..." account steps (#1416).
func TestIsBotFailure(t *testing.T) {
	for _, tc := range []struct {
		name  string
		steps []player.Step
		want  bool
	}{
		{
			name: "direct and yt-dlp bot check",
			steps: []player.Step{
				{What: "YouTube's player API", Why: "LOGIN_REQUIRED: Sign in to confirm you're not a bot"},
				{What: "yt-dlp", Why: "YouTube asks to confirm this is not a bot; try again in a while"},
			},
			want: true,
		},
		{
			name: "bot check followed by skipped account step",
			steps: []player.Step{
				{What: "yt-dlp", Why: "YouTube asks to confirm this is not a bot; try again in a while"},
				{What: "as your account", Why: "not asked: MixMusic isn't signed in to YouTube Music"},
			},
			want: true,
		},
		{
			name: "bot check followed by private error",
			steps: []player.Step{
				{What: "YouTube's player API", Why: "LOGIN_REQUIRED: Sign in to confirm you're not a bot"},
				{What: "yt-dlp", Why: "this track is private"},
			},
			want: false,
		},
		{
			name: "private track",
			steps: []player.Step{
				{What: "yt-dlp", Why: "this track is private"},
			},
			want: false,
		},
		{
			name:  "only skipped steps",
			steps: []player.Step{{What: "as your account", Why: "not asked: Play audio as your account is off"}},
			want:  false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := isBotFailure(player.Failure{Steps: tc.steps}); got != tc.want {
				t.Errorf("isBotFailure = %v, want %v", got, tc.want)
			}
		})
	}
}
