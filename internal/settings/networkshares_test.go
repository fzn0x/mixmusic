package settings

import (
	"reflect"
	"testing"
)

// TestNetworkSharesClean keeps each network share once (#925), of an ID
// of its own, an address of http or https, or of SMB's, of the kind its
// address is, a guest's of SMB alone, and names it as its host and
// folder.
func TestNetworkSharesClean(t *testing.T) {
	ok := NetworkShare{ID: "0123456789abcdef", Kind: ShareWebDAV, Address: "https://nas.local/dav/music/", User: "alice"}
	cloud := NetworkShare{ID: "fedcba9876543210", Kind: ShareNextcloud, Address: "https://cloud.example.com/remote.php/dav/files/alice/", User: "alice"}
	got := (LocalFiles{NetworkShares: []NetworkShare{
		ok,
		cloud,
		ok, // once
		{ID: "not-an-id", Address: "https://nas.local/"},
		{ID: "1111111111111111", Address: "ftp://nas.local/"},
		{ID: "2222222222222222", Address: "https://alice:secret@nas.local/"},
		{ID: "3333333333333333", Address: "nas.local/music"},
		{ID: "4444444444444444", Kind: "smb", Address: "http://192.168.1.10/dav", Guest: true},
		{ID: "5555555555555555", Kind: ShareWebDAV, Address: "smb://nas/music/Albums", User: "alice"},
		{ID: "6666666666666666", Kind: ShareSMB, Address: "smb://nas/music", User: "guest", Guest: true},
		{ID: "7777777777777777", Kind: ShareSMB, Address: "smb://nas/"},
		{ID: "8888888888888888", Kind: ShareSMB, Address: "smb://alice@nas/music"},
	}}).clean().NetworkShares
	want := []NetworkShare{ok, cloud, {ID: "4444444444444444", Kind: ShareWebDAV, Address: "http://192.168.1.10/dav"},
		{ID: "5555555555555555", Kind: ShareSMB, Address: "smb://nas/music/Albums", User: "alice"},
		{ID: "6666666666666666", Kind: ShareSMB, Address: "smb://nas/music", User: "guest", Guest: true}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("clean = %+v, want %+v", got, want)
	}
	for n, name := range map[NetworkShare]string{ok: "nas.local/dav/music", cloud: "cloud.example.com/alice", want[2]: "192.168.1.10/dav",
		{Address: "https://nas.local:8443/"}: "nas.local:8443", want[3]: "nas/music/Albums",
		{Kind: ShareSMB, Address: "smb://nas.local:4450/My%20Music"}:                                            "nas.local:4450/My Music",
		{Kind: ShareNextcloud, Address: "https://cloud.example.com/remote.php/webdav/", User: "bo@example.com"}: "cloud.example.com/bo@example.com"} {
		if got := n.Name(); got != name {
			t.Errorf("Name of %s = %q, want %q", n.Address, got, name)
		}
	}
	if h := ok.Host(); h != "nas.local" {
		t.Errorf("Host = %q", h)
	}
	s, err := Decode([]byte(`{"musicFolders": []}`))
	if err != nil || s.NetworkShares == nil || len(s.NetworkShares) != 0 {
		t.Errorf("a file from before: %#v, %v", s.NetworkShares, err)
	}
}
