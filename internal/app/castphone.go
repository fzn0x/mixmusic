package app

// Finding the cast devices from a phone (#1303). On Android, mDNS and
// SSDP work as on a computer once Wi-Fi's multicast lock is held, which
// browseCast does (multicast.go). On iPhone and iPad, raw multicast needs
// Apple's multicast entitlement, so Google Cast devices and FCast
// receivers are found by the system's Bonjour, which the services of
// NSBonjourServices allow once the user lets MixMusic use the local
// network (bonjour.go). DLNA and UPnP renderers are found by SSDP, which
// Bonjour doesn't speak: an iPhone lists none.

import (
	"context"
	"strings"

	"github.com/fzn0x/mixmusic/internal/cast"
	"github.com/fzn0x/mixmusic/internal/dnssd"
	"github.com/fzn0x/mixmusic/internal/fcast"
	"github.com/fzn0x/mixmusic/internal/upnp"
)

// castService is the Google Cast service as Bonjour names it.
const castService = "_googlecast._tcp"

// bonjourInstances browses service by the system's Bonjour, with the TXT
// keys lowercased as mDNS's are.
func bonjourInstances(ctx context.Context, service string) ([]dnssd.Instance, error) {
	b, err := newBonjour()
	if err != nil {
		return nil, err
	}
	insts, err := b.Browse(ctx, strings.TrimSuffix(strings.TrimSuffix(service, "."), ".local"), bonjourWait)
	if err != nil {
		return nil, err
	}
	out := make([]dnssd.Instance, 0, len(insts))
	for _, in := range insts {
		text := make(map[string]string, len(in.Text))
		for k, v := range in.Text {
			text[strings.ToLower(k)] = v
		}
		out = append(out, dnssd.Instance{Name: in.Name, Host: in.Host, Port: in.Port, Text: text})
	}
	return out, nil
}

// defaultCastBrowse finds the Google Cast devices: by Bonjour on iOS, else
// by mDNS.
func defaultCastBrowse(ctx context.Context) ([]cast.Device, error) {
	if !browsesBonjour {
		return cast.Browse(ctx, cast.BrowseOptions{})
	}
	insts, err := bonjourInstances(ctx, castService)
	if err != nil {
		return nil, err
	}
	found := make([]cast.Instance, 0, len(insts))
	for _, in := range insts {
		found = append(found, cast.Instance{Name: in.Name, Host: in.Host, Port: in.Port, Text: in.Text})
	}
	return cast.DevicesOf(found), nil
}

// defaultFarBrowse finds the FCast receivers: by Bonjour on iOS, else by
// mDNS.
func defaultFarBrowse(ctx context.Context) ([]fcast.Receiver, error) {
	if !browsesBonjour {
		return fcast.Browse(ctx, fcast.BrowseOptions{})
	}
	insts, err := bonjourInstances(ctx, fcast.Service)
	if err != nil {
		return nil, err
	}
	return fcast.ReceiversOf(insts), nil
}

// defaultFarSearch finds the DLNA and UPnP renderers by SSDP: none on iOS,
// which has no multicast to send it by.
func defaultFarSearch(ctx context.Context) ([]upnp.Renderer, error) {
	if browsesBonjour {
		return nil, nil
	}
	return upnp.Search(ctx, upnp.SearchOptions{})
}
