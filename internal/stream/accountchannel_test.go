package stream

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

// syncArgs are the values of the --extractor-args of a run that name
// data_sync_id.
func syncArgs(args []string) []string {
	var got []string
	for i, a := range args {
		if a == "--extractor-args" && i+1 < len(args) && strings.Contains(args[i+1], "data_sync_id") {
			got = append(got, args[i+1])
		}
	}
	return got
}

// TestAccountStreamIsToldTheChannel hands yt-dlp the data sync ID of the
// brand channel chosen, beside the clients accountArgs keeps, and none for
// the account itself.
func TestAccountStreamIsToldTheChannel(t *testing.T) {
	for _, tc := range []struct {
		name, id string
		want     []string
	}{
		{"the account itself", "", nil},
		{"a brand channel", "100000000000000000002||100000000000000000001", []string{"youtube:data_sync_id=100000000000000000002||100000000000000000001"}},
	} {
		y := &accountYTDLP{
			asAccount: func(context.Context) ([]byte, error) { return premiumAnswer(t), nil },
			signedOut: func(context.Context) ([]byte, error) { return nil, errors.New("asked signed out") },
		}
		r := accountResolver(t, y)
		r.DataSyncID = func(context.Context) (string, error) { return tc.id, nil }
		s, err := r.Resolve(context.Background(), songID)
		if err != nil || !s.AsAccount {
			t.Errorf("%s: stream %+v, %v", tc.name, s, err)
			continue
		}
		runs := y.runs()
		if len(runs) != 1 || !slices.Contains(runs[0], accountArgs) || !slices.Equal(syncArgs(runs[0]), tc.want) {
			t.Errorf("%s: yt-dlp ran %q", tc.name, runs)
		}
	}
}

// TestAccountStreamWithoutTheChannel finds the stream signed out, as
// without the switch, when yt-dlp can't be told the channel: the ID can't
// be read, or is not one yt-dlp takes. yt-dlp never runs with the session,
// and the log says why once.
func TestAccountStreamWithoutTheChannel(t *testing.T) {
	for name, tc := range map[string]struct {
		id  string
		err error
	}{
		"no list":        {"", errors.New("the account list could not be read")},
		"a odd ID":       {"123;player_client=web", nil},
		"a comma":        {"123,456||789", nil},
		"a space":        {"123 || 456", nil},
		"a flag":         {"--cookies", nil},
		"only the split": {"||", nil},
	} {
		logs := captureLog(t)
		var runs atomic.Int32
		signedOut := fakeYTDLP("https://example.com/audio", &runs)
		y := &accountYTDLP{
			asAccount: func(context.Context) ([]byte, error) { return premiumAnswer(t), nil },
			signedOut: func(ctx context.Context) ([]byte, error) { return signedOut(ctx, "--") },
		}
		r := accountResolver(t, y)
		r.Direct = refusedDirect(t)
		r.DataSyncID = func(context.Context) (string, error) { return tc.id, tc.err }
		for range 2 {
			r.Forget(songID)
			if s, err := r.Resolve(context.Background(), songID); err != nil || s.AsAccount {
				t.Errorf("%s: stream %+v, %v", name, s, err)
			}
		}
		for _, args := range y.runs() {
			if slices.Contains(args, "--cookies") {
				t.Errorf("%s: a run had the session: %q", name, args)
			}
		}
		if n := strings.Count(logs.String(), "yt-dlp can't be told the brand channel"); n != 1 {
			t.Errorf("%s: the log tells %d times:\n%s", name, n, logs.String())
		}
	}
}

// TestForgetAccountStreams drops the streams found while the switch is on,
// as the account they were found as is another now, and keeps them while
// it is off, where every stream is found signed out.
func TestForgetAccountStreams(t *testing.T) {
	for _, on := range []bool{true, false} {
		y := &accountYTDLP{
			asAccount: func(context.Context) ([]byte, error) { return premiumAnswer(t), nil },
			signedOut: func(context.Context) ([]byte, error) { return premiumAnswer(t), nil },
		}
		r := accountResolver(t, y)
		r.SetAsAccount(on)
		r.Direct = refusedDirect(t)
		if _, err := r.Resolve(context.Background(), songID); err != nil {
			t.Fatal(err)
		}
		before := len(y.runs())
		r.ForgetAccountStreams()
		if _, err := r.Resolve(context.Background(), songID); err != nil {
			t.Fatal(err)
		}
		if again := len(y.runs()) > before; again != on {
			t.Errorf("switch %v: found again %v", on, again)
		}
	}
}
