package app

import (
	"errors"
	"testing"

	"github.com/fzn0x/mixmusic/internal/firewall"
	"github.com/fzn0x/mixmusic/locales"
)

// TestCastErrorsNameTheDevice has the cast errors say this device, and a
// network and not a firewall, on a phone, a tablet or a TV, and this
// computer and its firewall on a computer (#1401).
func TestCastErrorsNameTheDevice(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	wantComputerUnreach := locales.CastUnreachable()
	if firewall.Supported {
		wantComputerUnreach = locales.CastUnreachableFirewall()
	}
	for _, tc := range []struct {
		phone                        bool
		localFiles, connect, unreach string
	}{
		{false, locales.CastLocalFiles(), locales.CastCouldntConnect("TV"), wantComputerUnreach},
		{true, locales.CastLocalFilesDevice(), locales.CastCouldntConnectDevice("TV"), locales.CastUnreachableDevice()},
	} {
		onPhone = tc.phone
		if _, _, err := videoOf("http://x/file/abc"); ErrorWords(err) != tc.localFiles {
			t.Errorf("phone %v: a local track says %q, want %q", tc.phone, ErrorWords(err), tc.localFiles)
		}
		if _, _, err := castFile("missing-song", "http://x/file/abc", nil, "TV", func(castFormat) string { return "audio/mpeg" }, nil); ErrorWords(err) != tc.localFiles || !errors.Is(err, errLocalCast) {
			t.Errorf("phone %v: castFile says %q (err=%v), want %q", tc.phone, ErrorWords(err), err, tc.localFiles)
		}
		if got := castCouldntConnectWords("TV"); got != tc.connect {
			t.Errorf("phone %v: %q, want %q", tc.phone, got, tc.connect)
		}
		if got := ErrorWords(castUnreachable()); got != tc.unreach {
			t.Errorf("phone %v: unreachable says %q, want %q", tc.phone, got, tc.unreach)
		}
	}
}
