package app

// Finding the computers on iPhone and iPad (#982): iOS lets an app send raw
// multicast, as Go's own mDNS does, only with Apple's multicast
// entitlement, which a paid team asks Apple for. Its own Bonjour, Network's
// NWBrowser, browses the services NSBonjourServices names without it, once
// the user lets MixMusic use the local network. So on iOS remote control
// finds the computers by phonenet's Bonjour, and announces nothing, as a
// phone hosts no remote control (#900).

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/dnssd"
	"github.com/fzn0x/mixmusic/internal/phonenet"
	"github.com/fzn0x/mixmusic/internal/remote"
)

// Tests set browsesBonjour and newBonjour.
var (
	browsesBonjour = runtime.GOOS == "ios"
	newBonjour     = phonenet.NewBonjour
)

// bonjourWait is how long a look waits for the computers to answer, as
// mDNS's does.
const bonjourWait = time.Second

// bonjourDiscovery is remote.Discovery by the system's Bonjour.
type bonjourDiscovery struct{}

// Announce announces nothing: a phone hosts no remote control.
func (bonjourDiscovery) Announce(remote.Announcement) (func(), error) {
	return nil, errors.ErrUnsupported
}

// Browse finds the computers with remote control on, as Bonjour tells them.
func (bonjourDiscovery) Browse(ctx context.Context) ([]remote.Found, error) {
	b, err := newBonjour()
	if err != nil {
		return nil, err
	}
	service := strings.TrimSuffix(strings.TrimSuffix(remote.Service, "."), ".local")
	insts, err := b.Browse(ctx, service, bonjourWait)
	if err != nil {
		return nil, err
	}
	found := make([]dnssd.Instance, 0, len(insts))
	for _, in := range insts {
		// mDNS's TXT keys are lowercased, as DNS-SD's keys match whatever
		// their case.
		text := make(map[string]string, len(in.Text))
		for k, v := range in.Text {
			text[strings.ToLower(k)] = v
		}
		found = append(found, dnssd.Instance{Name: in.Name, Host: in.Host, Port: in.Port, Text: text})
	}
	return remote.FoundOf(found), nil
}
