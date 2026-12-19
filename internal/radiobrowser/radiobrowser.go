// Package radiobrowser is a client of Radio Browser, the free, open-source
// and community directory of radio stations that needs no key (#924).
//
// As its documentation asks, a client finds the servers of the directory
// by a DNS lookup of all.api.radio-browser.info, with a reverse lookup of
// each address, sends a User-Agent that names the app, and calls
// /json/url/{stationuuid} when a station starts, which counts it.
//
// The documentation states no licence for the directory's data, so this
// package keeps none of it: a result is held in memory for the page that
// asked, and what the user saves of a station is theirs.
package radiobrowser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DNSName is the name whose addresses are the directory's servers.
const DNSName = "all.api.radio-browser.info"

const (
	// maxBody bounds an answer: a page of stations is some 100 kB.
	maxBody = 8 << 20
	// serversFor is how long the servers found are used before a new
	// lookup.
	serversFor = time.Hour
	// tries is how many servers a call asks at most.
	tries = 3
	// DefaultLimit is how many stations a search returns, at most, by
	// default, and MaxLimit the most it may ask for.
	DefaultLimit = 30
	MaxLimit     = 100
)

// ErrNoServers is returned when the lookup finds no server of the
// directory.
var ErrNoServers = errors.New("radiobrowser: no server of the directory answered the DNS lookup")

// StatusError is the answer of a server that is no answer: its HTTP
// status.
type StatusError struct{ Status int }

func (e *StatusError) Error() string { return fmt.Sprintf("Radio Browser answered HTTP %d", e.Status) }

// Station is a station of the directory.
type Station struct {
	// UUID names the station in the directory.
	UUID string
	Name string
	// URL is the stream's address as the station gave it, and Resolved
	// the one the directory found behind a playlist, "" if none.
	URL, Resolved string
	Homepage      string
	// Favicon is the address of the station's logo.
	Favicon     string
	Tags        []string
	Country     string
	CountryCode string
	Language    string
	// Codec is the stream's, as MP3 or AAC+, and Bitrate its kbit/s.
	Codec   string
	Bitrate int
	// Votes and Clicks are how the community rates and plays it.
	Votes, Clicks int
	// Working is false for a station the directory's last check failed.
	Working bool
	// HLS is set for a stream of HLS, which MixMusic doesn't play as radio.
	HLS bool
}

// Address is the address to play: the resolved one, else the station's.
func (s Station) Address() string {
	if s.Resolved != "" {
		return s.Resolved
	}
	return s.URL
}

// wire is a station as the API sends it.
type wire struct {
	UUID        string `json:"stationuuid"`
	Name        string `json:"name"`
	URL         string `json:"url"`
	Resolved    string `json:"url_resolved"`
	Homepage    string `json:"homepage"`
	Favicon     string `json:"favicon"`
	Tags        string `json:"tags"`
	Country     string `json:"country"`
	CountryCode string `json:"countrycode"`
	Language    string `json:"language"`
	Codec       string `json:"codec"`
	Bitrate     int    `json:"bitrate"`
	Votes       int    `json:"votes"`
	Clicks      int    `json:"clickcount"`
	LastCheckOK int    `json:"lastcheckok"`
	HLS         int    `json:"hls"`
}

func (w wire) station() Station {
	s := Station{UUID: w.UUID, Name: strings.TrimSpace(w.Name), URL: strings.TrimSpace(w.URL), Resolved: strings.TrimSpace(w.Resolved),
		Homepage: strings.TrimSpace(w.Homepage), Favicon: strings.TrimSpace(w.Favicon), Country: w.Country, CountryCode: w.CountryCode,
		Language: w.Language, Codec: w.Codec, Bitrate: w.Bitrate, Votes: w.Votes, Clicks: w.Clicks, Working: w.LastCheckOK == 1, HLS: w.HLS == 1}
	for _, t := range strings.Split(w.Tags, ",") {
		if t = strings.TrimSpace(t); t != "" {
			s.Tags = append(s.Tags, t)
		}
	}
	return s
}

// Query is a search of the directory: every field filled narrows it.
type Query struct {
	// Name is part of the station's name, Country part of its country's
	// name, or CountryCode its ISO 3166-1 code exactly.
	Name, Country, CountryCode string
	Language, Tag, Codec       string
	// Limit is how many stations at most, DefaultLimit for 0, and Offset
	// where the page starts.
	Limit, Offset int
	// ByName sorts by name; else the most played come first.
	ByName bool
}

// Client talks to the directory.
type Client struct {
	// HTTP makes the requests: http.DefaultClient where nil.
	HTTP *http.Client
	// UserAgent names the app to the directory, as "MixMusic/0.5.15".
	UserAgent string
	// Servers finds the base addresses of the directory's servers, as
	// "https://de1.api.radio-browser.info"; the DNS lookup, as the
	// directory documents, where nil.
	Servers func(ctx context.Context) ([]string, error)

	mu    sync.Mutex
	bases []string
	found time.Time
}

// LookupServers finds the directory's servers as its documentation says:
// the addresses of all.api.radio-browser.info, each turned back into the
// name of its server by a reverse lookup.
func LookupServers(ctx context.Context) ([]string, error) {
	return lookupServers(ctx, net.DefaultResolver)
}

// ServersURL is the page of the directory that lists its servers, for a
// client that can't do the DNS lookup itself or must not: one that connects
// through a proxy, or resolves by DNS over HTTPS, as MixMusic's settings
// say.
const ServersURL = "https://" + DNSName + "/json/servers"

// ServersOverHTTP finds the directory's servers by asking url, which lists
// them, through client, as the documentation allows a client that can't
// look up DNS. Only names of the directory are taken.
func ServersOverHTTP(ctx context.Context, client *http.Client, url, userAgent string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, &StatusError{resp.StatusCode}
	}
	var list []struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&list); err != nil {
		return nil, err
	}
	var out []string
	seen := map[string]bool{}
	for _, e := range list {
		n, ok := serverName(e.Name)
		if ok && !seen[n] {
			seen[n] = true
			out = append(out, "https://"+n)
		}
	}
	if len(out) == 0 {
		return nil, ErrNoServers
	}
	return out, nil
}

type resolver interface {
	LookupHost(ctx context.Context, host string) ([]string, error)
	LookupAddr(ctx context.Context, addr string) ([]string, error)
}

func lookupServers(ctx context.Context, r resolver) ([]string, error) {
	addrs, err := r.LookupHost(ctx, DNSName)
	if err != nil {
		return nil, err
	}
	var out []string
	seen := map[string]bool{}
	for _, a := range addrs {
		names, err := r.LookupAddr(ctx, a)
		if err != nil {
			continue
		}
		for _, n := range names {
			n, ok := serverName(n)
			if ok && !seen[n] {
				seen[n] = true
				out = append(out, "https://"+n)
			}
		}
	}
	if len(out) == 0 {
		return nil, ErrNoServers
	}
	return out, nil
}

// servers returns the base addresses to try, in a random order, found
// again once the last lookup is old, or when fresh asks for a new one.
func (c *Client) servers(ctx context.Context, fresh bool) ([]string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if fresh || len(c.bases) == 0 || time.Since(c.found) > serversFor {
		find := c.Servers
		if find == nil {
			find = LookupServers
		}
		bases, err := find(ctx)
		if err != nil {
			if len(c.bases) > 0 {
				return shuffled(c.bases), nil
			}
			return nil, err
		}
		c.bases, c.found = bases, time.Now()
	}
	return shuffled(c.bases), nil
}

// get asks a server for path, and decodes the JSON it answers into out; the
// next server when one doesn't answer.
func (c *Client) get(ctx context.Context, path string, query url.Values, out any) error {
	bases, err := c.servers(ctx, false)
	if err != nil {
		return err
	}
	var last error
	for i, base := range bases {
		if i >= tries {
			break
		}
		last = c.getFrom(ctx, base, path, query, out)
		if last == nil || ctx.Err() != nil {
			return last
		}
		// A refusal of the request isn't the server's trouble.
		var se *StatusError
		if errors.As(last, &se) && se.Status >= 400 && se.Status < 500 && se.Status != http.StatusTooManyRequests {
			return last
		}
	}
	// What was found may be old: look again next time.
	c.mu.Lock()
	c.found = time.Time{}
	c.mu.Unlock()
	return last
}

func (c *Client) getFrom(ctx context.Context, base, path string, query url.Values, out any) error {
	u := strings.TrimSuffix(base, "/") + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.UserAgent)
	client := c.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return &StatusError{resp.StatusCode}
	}
	return json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(out)
}

// Search finds the stations of q that work, the most played first.
func (c *Client) Search(ctx context.Context, q Query) ([]Station, error) {
	v := url.Values{"hidebroken": {"true"}}
	set := func(k, s string) {
		if s = strings.TrimSpace(s); s != "" {
			v.Set(k, s)
		}
	}
	set("name", q.Name)
	set("country", q.Country)
	set("countrycode", q.CountryCode)
	set("language", q.Language)
	set("tag", q.Tag)
	set("codec", q.Codec)
	limit := q.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	v.Set("limit", strconv.Itoa(min(limit, MaxLimit)))
	if q.Offset > 0 {
		v.Set("offset", strconv.Itoa(q.Offset))
	}
	if q.ByName {
		v.Set("order", "name")
	} else {
		v.Set("order", "clickcount")
		v.Set("reverse", "true")
	}
	var ws []wire
	if err := c.get(ctx, "/json/stations/search", v, &ws); err != nil {
		return nil, err
	}
	out := make([]Station, 0, len(ws))
	for _, w := range ws {
		if s := w.station(); s.UUID != "" && s.Name != "" && s.Address() != "" {
			out = append(out, s)
		}
	}
	return out, nil
}

// Start tells the directory that a station starts to play, which counts
// it, and returns the address to play: the one it resolved behind a
// playlist, which may have changed since a search.
func (c *Client) Start(ctx context.Context, uuid string) (address string, err error) {
	if !validUUID(uuid) {
		return "", fmt.Errorf("radiobrowser: %q is no station's UUID", uuid)
	}
	var r struct {
		OK  bool   `json:"ok"`
		URL string `json:"url"`
	}
	if err := c.get(ctx, "/json/url/"+uuid, nil, &r); err != nil {
		return "", err
	}
	if !r.OK || r.URL == "" {
		return "", fmt.Errorf("radiobrowser: the station %s has no address", uuid)
	}
	return r.URL, nil
}

// validUUID reports whether s is a station UUID, as hex and dashes: what a
// path takes.
func validUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := range s {
		switch c := s[i]; {
		case c == '-' && (i == 8 || i == 13 || i == 18 || i == 23):
		case c >= '0' && c <= '9', c >= 'a' && c <= 'f', c >= 'A' && c <= 'F':
		default:
			return false
		}
	}
	return true
}

// IsUUID reports whether s is a station's UUID.
func IsUUID(s string) bool { return validUUID(s) }

// Name is an entry of a list the directory keeps, a tag, a country, a
// language or a codec, with how many stations are of it.
type Name struct {
	Name     string `json:"name"`
	Stations int    `json:"stationcount"`
}

// The lists the directory keeps.
const (
	Countries = "countries"
	Languages = "languages"
	Tags      = "tags"
	Codecs    = "codecs"
)

// Names returns a list of the directory, the one kind names, with the
// entries of the most stations first, at most limit of them with at least
// min stations.
func (c *Client) Names(ctx context.Context, kind string, limit, min int) ([]Name, error) {
	switch kind {
	case Countries, Languages, Tags, Codecs:
	default:
		return nil, fmt.Errorf("radiobrowser: no list of %q", kind)
	}
	v := url.Values{"order": {"stationcount"}, "reverse": {"true"}, "hidebroken": {"true"}}
	if limit > 0 {
		v.Set("limit", strconv.Itoa(limit))
	}
	var ns []Name
	if err := c.get(ctx, "/json/"+kind, v, &ns); err != nil {
		return nil, err
	}
	out := ns[:0]
	for _, n := range ns {
		if n.Name != "" && n.Stations >= min {
			out = append(out, n)
		}
	}
	return out, nil
}

// shuffled returns a copy of s in a random order, so that the servers share
// the load.
func shuffled(s []string) []string {
	out := append([]string(nil), s...)
	rand.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

// serverName reads the name of a server of the directory: a host of
// letters, digits, dots and hyphens under api.radio-browser.info, in lower
// case without its last dot. Nothing else is asked, whatever a lookup or a
// list says: a name with a slash or an at sign would name another host.
func serverName(n string) (string, bool) {
	const suffix = ".api.radio-browser.info"
	n = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(n)), ".")
	host, ok := strings.CutSuffix(n, suffix)
	if !ok || host == "" {
		return "", false
	}
	for _, c := range host {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '.') {
			return "", false
		}
	}
	return n, true
}
