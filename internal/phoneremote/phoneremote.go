// Package phoneremote serves the page that controls MixMusic from a phone's
// browser (#560): a phone on the same network opens it by a QR code or an
// address, pairs once with the computer's approval, and then plays, pauses,
// skips, seeks, sets the volume, steers the queue and searches, with
// nothing to install.
//
// The page is plain HTTP, which a phone's browser opens without a
// warning: someone on the same network could read what plays and a
// phone's token. So the server is off at first, listens on one address of
// a private network, pairs a phone only as the user allows it on the
// computer, keeps only a hash of each phone's token, and refuses what a
// page of another site, or another name of the computer, sends.
// docs/remote-control.md gives the threat model.
package phoneremote

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/fzn0x/mixmusic/internal/remote"
)

// Host is MixMusic as the page controls it.
type Host interface {
	// State is what the player does now, and Do runs a command on it.
	State() remote.State
	Do(remote.Command)
	// Watch has fn told as the state changes, until stop.
	Watch(fn func()) (stop func())
	// Cover is the cover of the queue's entry, or the track that plays for
	// "", and its type.
	Cover(ctx context.Context, entry string) (data []byte, err error)
	// Search finds songs, albums, artists and playlists, as JSON, and Play
	// plays one it found, "now", "next" or "last".
	Search(ctx context.Context, query string) (json.RawMessage, error)
	Play(ctx context.Context, id, when string) error
	// Look is the computer's name, colors and words, which the page shows
	// in the language of MixMusic's interface.
	Look() Look
	// Ask asks the user whether the phone named name may control this
	// computer, until they answer or ctx ends.
	Ask(ctx context.Context, name string) (bool, error)
	// ShowCode shows the code a phone named name types to pair, until
	// hide: the user's Cancel calls cancel.
	ShowCode(name, code string, until time.Time, cancel func()) (hide func())
}

// Look is what the page looks like: the computer's name, the language and
// direction of its words, its colors as CSS ones, and its words by key.
type Look struct {
	Computer string            `json:"computer"`
	Lang     string            `json:"lang"`
	Dir      string            `json:"dir"`
	Colors   map[string]string `json:"colors"`
	Words    map[string]string `json:"words"`
}

// Phone is a phone paired: its ID, the name given on its page, the hash of
// its token, when it paired and when it was last heard from.
type Phone struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	Hash   string    `json:"hash"`
	Paired time.Time `json:"paired"`
	Used   time.Time `json:"used"`
}

// Timing is how long things last; the zero value is the issue's.
type Timing struct {
	// Pairing is how long a QR code's secret, a code and an approval
	// hold, and Unused how long a phone stays paired without a call, unless
	// phones are kept.
	Pairing, Unused time.Duration
	// Every is the time a phone's burst of calls refills one call by.
	Every time.Duration
}

func (t Timing) pairing() time.Duration { return orDefault(t.Pairing, 2*time.Minute) }
func (t Timing) unused() time.Duration  { return orDefault(t.Unused, 30*time.Minute) }
func (t Timing) every() time.Duration   { return orDefault(t.Every, 200*time.Millisecond) }

func orDefault(d, def time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return def
}

// The limits on what reaches the server.
const (
	// maxHeader is the most the headers of a call take, and headerWithin
	// the time they come in.
	maxHeader    = 8 << 10
	headerWithin = 2 * time.Second
	// maxBody is the most a call's body takes.
	maxBody = 1 << 10
	// burst is the calls a phone makes at once, which then come back one
	// each Timing.Every.
	burst = 10
	// maxStreams is the most event streams open at once.
	maxStreams = 16
	// keptIDs is how many command IDs the server keeps, so that a command
	// sent again runs once.
	keptIDs = 64
	// maxName is the most characters a phone's name takes.
	maxName = 40
)

// Errors of pairing.
var (
	ErrBusy     = errors.New("another phone is pairing")
	ErrExpired  = errors.New("the code or the QR code ran out")
	ErrWrong    = errors.New("that code isn't the one shown")
	ErrRefused  = errors.New("the computer didn't allow this phone")
	ErrCanceled = errors.New("the pairing was canceled on the computer")
)

// newSecret is 256 random bits, as URL-safe base64.
func newSecret() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// newCode is a code of 6 random digits.
func newCode() string {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	n := (uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])) % 1000000
	out := []byte("000000")
	for i := 5; i >= 0; i-- {
		out[i] = byte('0' + n%10)
		n /= 10
	}
	return string(out)
}

// hashOf is the hash remote.json keeps of a token.
func hashOf(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// same tells whether a and b are the same, in time that doesn't tell
// where they differ.
func same(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
