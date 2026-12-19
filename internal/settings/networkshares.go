package settings

import (
	"net/url"
	"regexp"
	"strings"
)

// NetworkShare is a folder of music on a server that MixMusic reads over
// the network (#925), of Settings › Playback › Music on this computer: a
// WebDAV folder, as a Nextcloud's files. Its password is kept in the
// system's credential store, by its ID, never here.
type NetworkShare struct {
	// ID tells the share apart, at random: the paths of its files and the
	// key of its password name it.
	ID string `json:"id"`
	// Kind is ShareWebDAV, or ShareNextcloud for a Nextcloud's files.
	Kind string `json:"kind"`
	// Address is the WebDAV address of its folder: of https, or of http
	// on the local network.
	Address string `json:"address"`
	// User is the user name it signs in as, "" for none.
	User string `json:"user,omitempty"`
}

// The kinds of network shares.
const (
	ShareWebDAV    = "webdav"
	ShareNextcloud = "nextcloud"
)

// maxNetworkShares bounds the shares, well past what a hand adds.
const maxNetworkShares = 64

// shareIDRe matches the IDs of the shares: 16 hex digits.
var shareIDRe = regexp.MustCompile(`^[0-9a-f]{16}$`)

// Name is how the share is named: its host and the path of its folder,
// as "nas.local/dav/music", or of a Nextcloud's files, its host and the
// user, as "cloud.example.com/alice".
func (n NetworkShare) Name() string {
	u, err := url.Parse(n.Address)
	if err != nil || u.Host == "" {
		return n.Address
	}
	p := strings.Trim(u.Path, "/")
	if i := strings.Index(p, "remote.php/dav/files/"); n.Kind == ShareNextcloud && i >= 0 {
		p = p[:i] + p[i+len("remote.php/dav/files/"):]
	} else if i := strings.Index(p, "remote.php/webdav"); n.Kind == ShareNextcloud && i >= 0 {
		// Nextcloud's older address of the user's files, which names no
		// user.
		p = p[:i] + n.User + p[i+len("remote.php/webdav"):]
	}
	if p == "" {
		return u.Host
	}
	return u.Host + "/" + p
}

// Host is the share's host, as its address names it: "nas.local:8080".
func (n NetworkShare) Host() string {
	if u, err := url.Parse(n.Address); err == nil && u.Host != "" {
		return u.Host
	}
	return n.Address
}

// cleanShares is shares each of a valid ID, once, of a kind it knows and
// an address of http or https, at most maxNetworkShares of them.
func cleanShares(shares []NetworkShare) []NetworkShare {
	out := []NetworkShare{}
	seen := map[string]bool{}
	for _, n := range shares {
		u, err := url.Parse(n.Address)
		if !shareIDRe.MatchString(n.ID) || seen[n.ID] || err != nil || u.Host == "" || u.User != nil ||
			u.Scheme != "https" && u.Scheme != "http" || len(out) == maxNetworkShares {
			continue
		}
		if n.Kind != ShareNextcloud {
			n.Kind = ShareWebDAV
		}
		seen[n.ID] = true
		out = append(out, n)
	}
	return out
}
