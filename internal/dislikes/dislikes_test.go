package dislikes

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

const video = "dQw4w9WgXcQ"

// serve answers every request with status and body, and counts them.
func serve(t *testing.T, status int, body string, header http.Header, asked *atomic.Int32, last *atomic.Pointer[http.Request]) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if last != nil {
			last.Store(r)
		}
		for k, v := range header {
			w.Header()[k] = v
		}
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	c := New("test")
	c.Server = srv.URL
	return c
}

// TestDislikesSendsOnlyTheVideo asks for a count, and has the request
// carry the video's ID and nothing of the listener.
func TestDislikesSendsOnlyTheVideo(t *testing.T) {
	var asked atomic.Int32
	var last atomic.Pointer[http.Request]
	c := serve(t, 200, `{"id":"dQw4w9WgXcQ","likes":10,"dislikes":1234,"viewCount":99,"deleted":false}`, nil, &asked, &last)
	n, err := c.Dislikes(context.Background(), video)
	if err != nil || n != 1234 {
		t.Fatalf("Dislikes = %d, %v", n, err)
	}
	r := last.Load()
	if r.URL.Path != "/votes" || r.URL.Query().Get("videoId") != video || len(r.URL.Query()) != 1 {
		t.Errorf("asked %s", r.URL)
	}
	for _, h := range []string{"Cookie", "Authorization", "Referer"} {
		if r.Header.Get(h) != "" {
			t.Errorf("sent %s", h)
		}
	}
	if r.Header.Get("User-Agent") != "test" {
		t.Errorf("user agent %q", r.Header.Get("User-Agent"))
	}
}

// TestDislikesKeptPerVideo asks once a video, then from memory until a day
// passes.
func TestDislikesKeptPerVideo(t *testing.T) {
	var asked atomic.Int32
	c := serve(t, 200, `{"dislikes":5}`, nil, &asked, nil)
	now := time.Now()
	c.now = func() time.Time { return now }
	for range 3 {
		if n, err := c.Dislikes(context.Background(), video); err != nil || n != 5 {
			t.Fatalf("Dislikes = %d, %v", n, err)
		}
	}
	if asked.Load() != 1 {
		t.Errorf("asked %d times", asked.Load())
	}
	now = now.Add(foundFor + time.Second)
	c.Dislikes(context.Background(), video)
	if asked.Load() != 2 {
		t.Errorf("asked %d times after a day", asked.Load())
	}
}

// TestDislikesNotFound has a video with no count, and a malformed ID,
// ask nothing again, and nothing at all.
func TestDislikesNotFound(t *testing.T) {
	var asked atomic.Int32
	c := serve(t, 404, "Not Found", nil, &asked, nil)
	for range 2 {
		if _, err := c.Dislikes(context.Background(), video); !errors.Is(err, ErrNotFound) {
			t.Fatalf("err %v", err)
		}
	}
	if asked.Load() != 1 {
		t.Errorf("asked %d times", asked.Load())
	}
	for _, id := range []string{"", "short", "dQw4w9WgXc!", "dQw4w9WgXcQ&x=1", "../../etc/pa"} {
		if _, err := c.Dislikes(context.Background(), id); !errors.Is(err, ErrBadID) {
			t.Errorf("%q: err %v", id, err)
		}
	}
	if asked.Load() != 1 {
		t.Errorf("a bad ID was asked: %d", asked.Load())
	}
}

// TestDislikesBacksOff holds back after HTTP 429, for its Retry-After, and
// asks again once it passed.
func TestDislikesBacksOff(t *testing.T) {
	var asked atomic.Int32
	c := serve(t, 429, "slow down", http.Header{"Retry-After": {"120"}}, &asked, nil)
	now := time.Now()
	c.now = func() time.Time { return now }
	if _, err := c.Dislikes(context.Background(), video); !errors.Is(err, ErrLimited) {
		t.Fatalf("err %v", err)
	}
	now = now.Add(time.Minute)
	if _, err := c.Dislikes(context.Background(), "aaaaaaaaaaa"); !errors.Is(err, ErrLimited) || asked.Load() != 1 {
		t.Errorf("asked during the wait: %v, %d", err, asked.Load())
	}
	now = now.Add(61 * time.Second)
	c.Dislikes(context.Background(), "aaaaaaaaaaa")
	if asked.Load() != 2 {
		t.Errorf("asked %d times after the wait", asked.Load())
	}
	// Without a Retry-After, the wait starts at a minute and doubles.
	c2 := serve(t, 429, "", nil, &asked, nil)
	c2.now = func() time.Time { return now }
	c2.Dislikes(context.Background(), video)
	if got := c2.holdTill.Sub(now); got != backoff {
		t.Errorf("first wait %v", got)
	}
	now = now.Add(backoff)
	c2.Dislikes(context.Background(), video)
	if got := c2.holdTill.Sub(now); got != 2*backoff {
		t.Errorf("second wait %v", got)
	}
}

// TestDislikesOwnLimit stays under the service's limits.
func TestDislikesOwnLimit(t *testing.T) {
	var asked atomic.Int32
	c := serve(t, 200, `{"dislikes":1}`, nil, &asked, nil)
	ids := []string{}
	for i := range perMinute + 5 {
		id := []byte("aaaaaaaaaaa")
		id[0], id[1] = byte('a'+i%26), byte('a'+i/26)
		ids = append(ids, string(id))
	}
	limited := 0
	for _, id := range ids {
		if _, err := c.Dislikes(context.Background(), id); errors.Is(err, ErrLimited) {
			limited++
		}
	}
	if asked.Load() != int32(perMinute) || limited != 5 {
		t.Errorf("asked %d, held back %d", asked.Load(), limited)
	}
	if perMinute > 100 || perDay > 10000 {
		t.Error("over the service's limits")
	}
}

// TestDislikesBadAnswers fails on an HTTP error or a body that isn't a
// count, and keeps neither.
func TestDislikesBadAnswers(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
	}{
		"server error": {500, "oops"},
		"not JSON":     {200, "<html>"},
	} {
		var asked atomic.Int32
		c := serve(t, tc.status, tc.body, nil, &asked, nil)
		for range 2 {
			if _, err := c.Dislikes(context.Background(), video); err == nil || errors.Is(err, ErrNotFound) {
				t.Errorf("%s: err %v", name, err)
			}
		}
		if asked.Load() != 2 {
			t.Errorf("%s: a failure was kept", name)
		}
	}
	var asked atomic.Int32
	for _, body := range []string{`{}`, `{"dislikes":-1}`, `{"dislikes":3,"deleted":true}`} {
		c := serve(t, 200, body, nil, &asked, nil)
		if _, err := c.Dislikes(context.Background(), video); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: err %v", body, err)
		}
	}
}
