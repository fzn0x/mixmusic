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

// TestBotCheckFailureToastAndDetails shows the computer bot-check alert
// and the device-appropriate What to try checklist in failure details,
// while keeping Copy focused and the copied report in plain English.
// The phone alert text is covered by TestBotCheckErrorNamesDeviceSteps,
// because root tests cannot flip internal/app's unexported onPhone (#1416).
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
			if len(copied) != 1 {
				t.Fatalf("copied %d reports, want 1", len(copied))
			}
			for _, want := range []string{
				"1. YouTube's player API: YouTube's player API answered LOGIN_REQUIRED: Sign in to confirm you're not a bot",
				"2. yt-dlp: YouTube asks to confirm this is not a bot; try again in a while",
			} {
				if !strings.Contains(copied[0], want) {
					t.Errorf("copied report missing English step %q: %q", want, copied[0])
				}
			}
			for _, bad := range []string{
				locales.FailureBotTryTitle(),
				locales.FailureBotSignIn(),
				locales.FailureBotAsAccount(),
				locales.FailureBotUpdateYTDLP(),
				locales.FailureBotNetwork(),
			} {
				if strings.Contains(copied[0], bad) {
					t.Errorf("copied report contains UI tip %q: %q", bad, copied[0])
				}
			}
		})
	}
}

// TestIsBotFailure checks which step sequences show the bot-check checklist,
// skipping trailing skipped or failed account steps (#1416).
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
			name: "bot check followed by failed account step",
			steps: []player.Step{
				{What: "yt-dlp", Why: "YouTube asks to confirm this is not a bot; try again in a while"},
				{What: "as your account", Why: "yt-dlp gave no answer in 30s"},
			},
			want: true,
		},
		{
			name: "sign-in wall followed by failed account step",
			steps: []player.Step{
				{What: "yt-dlp", Why: "YouTube plays this track only to signed-in viewers"},
				{What: "as your account", Why: "yt-dlp gave no answer in 30s"},
			},
			want: false,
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

// TestBotTipsFiltersByAccountState omits sign-in and switch bullets when
// the account step shows they are already satisfied, and keeps only the
// network bullet on phones, tablets and TVs (#1416).
func TestBotTipsFiltersByAccountState(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	want := func(a, b []string) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i] != b[i] {
				return false
			}
		}
		return true
	}
	bot := player.Step{What: "yt-dlp", Why: "YouTube asks to confirm this is not a bot; try again in a while"}
	for _, tc := range []struct {
		name  string
		phone bool
		steps []player.Step
		want  []string
	}{
		{
			name:  "computer no account step",
			steps: []player.Step{bot},
			want:  []string{locales.FailureBotSignIn(), locales.FailureBotAsAccount(), locales.FailureBotUpdateYTDLP(), locales.FailureBotNetwork()},
		},
		{
			name:  "computer signed in with switch off",
			steps: []player.Step{{What: "as your account", Why: "not asked: Play audio as your account is off"}, bot},
			want:  []string{locales.FailureBotAsAccount(), locales.FailureBotUpdateYTDLP(), locales.FailureBotNetwork()},
		},
		{
			name:  "computer signed in and switch already on",
			steps: []player.Step{bot, {What: "as your account", Why: "yt-dlp gave no answer in 30s"}},
			want:  []string{locales.FailureBotUpdateYTDLP(), locales.FailureBotNetwork()},
		},
		{
			name:  "computer switch on while signed out",
			steps: []player.Step{{What: "as your account", Why: "not asked: MixMusic isn't signed in to YouTube Music"}, bot},
			want:  []string{locales.FailureBotSignIn(), locales.FailureBotUpdateYTDLP(), locales.FailureBotNetwork()},
		},
		{
			name:  "computer switch on with ended session",
			steps: []player.Step{{What: "as your account", Why: "not asked: YouTube ended the session, or it lacks its LOGIN_INFO or SAPISID cookie"}, bot},
			want:  []string{locales.FailureBotSignIn(), locales.FailureBotUpdateYTDLP(), locales.FailureBotNetwork()},
		},
		{
			name:  "phone",
			phone: true,
			steps: []player.Step{bot},
			want:  []string{locales.FailureBotNetwork()},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			onPhone = tc.phone
			got := botTips(player.Failure{Steps: tc.steps})
			if !want(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
