package backup

import (
	"reflect"
	"testing"

	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestKeepNetworkShares keeps this computer's network shares (#925) over
// a backup's: their passwords are in its credential store alone.
func TestKeepNetworkShares(t *testing.T) {
	here := settings.Default()
	here.NetworkShares = []settings.NetworkShare{{ID: "0123456789abcdef", Kind: settings.ShareWebDAV, Address: "https://nas.local/music/"}}
	from := settings.Default()
	from.NetworkShares = []settings.NetworkShare{{ID: "fedcba9876543210", Kind: settings.ShareNextcloud, Address: "https://cloud.example.com/remote.php/dav/files/bo/"}}
	if got := KeepLocal(from, here).NetworkShares; !reflect.DeepEqual(got, here.NetworkShares) {
		t.Errorf("the shares after a restore = %+v, want this computer's %+v", got, here.NetworkShares)
	}
}
