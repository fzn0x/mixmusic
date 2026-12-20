// Package webdav reads a folder of a WebDAV server (RFC 4918), as the
// files of a Nextcloud, for the folders of music on a network share
// (#925): what a folder holds, by PROPFIND, and the bytes of a file, by
// ranged GETs, with net/http and encoding/xml alone. It talks to servers
// the user names, so it trusts none of their answers: it reads nothing
// beyond its folder, sends the sign-in to the folder's own host alone,
// follows no redirect to another host or from https to http, verifies
// certificates, refuses XML that declares entities or nests too deep, and
// bounds what a listing may make it read.
package webdav

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

// What a server's answers may make the client read: maxListing bytes of a
// listing, maxItems items in a folder, maxDepth elements in one another of
// its XML and maxText bytes of an element's text. maxRedirects bounds the
// redirects followed, and callTimeout a listing or a block of a file.
var (
	maxListing   int64 = 32 << 20
	maxItems           = 50000
	maxDepth           = 32
	maxText            = 64 << 10
	maxRedirects       = 5
	callTimeout        = 30 * time.Second
)

// The client's errors.
var (
	// ErrAddress is New's error for what isn't the address of a folder of
	// a server.
	ErrAddress = errors.New("webdav: not the address of a folder on a server")
	// ErrRefused is the server refusing the user name or the password.
	ErrRefused = errors.New("webdav: the server refused the user name or the password")
	// ErrNotFound is the server having no file or folder at a path: it is
	// fs.ErrNotExist too.
	ErrNotFound = fmt.Errorf("webdav: no such file or folder: %w", fs.ErrNotExist)
	// ErrNotWebDAV is a server that doesn't answer a listing as WebDAV
	// does at the address: no WebDAV server, or no folder of one.
	ErrNotWebDAV = errors.New("webdav: the server has no WebDAV folder at this address")
	// ErrRedirect is a server that sends the client to another host, or
	// from https to http, where it would send the sign-in elsewhere.
	ErrRedirect = errors.New("webdav: the server sent to another address")
	// ErrCertificate is a server whose certificate the system doesn't
	// trust.
	ErrCertificate = errors.New("webdav: the server's certificate isn't trusted")
	// ErrTooBig is a listing past the bounds the client reads.
	ErrTooBig = errors.New("webdav: the folder lists more than MixMusic reads")
	// ErrNoRanges is a server that answers a file whole where a part of
	// it was asked for.
	ErrNoRanges = errors.New("webdav: the server doesn't answer byte ranges")
)

// StatusError is an answer of the server that isn't what was asked: its
// HTTP status.
type StatusError struct{ Status int }

func (e *StatusError) Error() string {
	return fmt.Sprintf("webdav: the server answered HTTP %d", e.Status)
}

// Item is a file or a folder of the folder of a Client.
type Item struct {
	// Path is its path from the client's folder, with slashes: "" for the
	// folder itself.
	Path string
	Dir  bool
	// Size is its size in bytes, -1 when the server doesn't tell, and
	// Modified its time of change, zero when it doesn't.
	Size     int64
	Modified time.Time
	// ETag tells its versions apart, as the server tells it: "" when it
	// doesn't.
	ETag string
}

// Name is the item's name, the last part of its path.
func (it Item) Name() string { return path.Base("/" + it.Path) }

// Client reads the folder of a WebDAV server at its address, signed in as
// a user. It is safe for concurrent use.
type Client struct {
	base           *url.URL
	user, password string
	hc             *http.Client
}

// New returns the client of the folder at address, of http or https,
// which signs in as user with password, unless both are "". transport
// makes its requests, as http.DefaultTransport does when it's nil.
func New(address, user, password string, transport http.RoundTripper) (*Client, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.Host == "" || u.User != nil || u.Opaque != "" || u.Scheme != "https" && u.Scheme != "http" {
		return nil, ErrAddress
	}
	u.Scheme, u.Host = strings.ToLower(u.Scheme), strings.ToLower(u.Host)
	u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = "", false, "", ""
	u.Path = strings.TrimRight(u.Path, "/") + "/"
	u.RawPath = ""
	if transport == nil {
		transport = http.DefaultTransport.(*http.Transport).Clone()
	}
	c := &Client{base: u, user: user, password: password}
	c.hc = &http.Client{Transport: transport, CheckRedirect: c.checkRedirect}
	return c, nil
}

// Address is the address of the client's folder, ending in a slash.
func (c *Client) Address() string { return c.base.String() }

// HTTP is the client requests of the folder's files may be made with: it
// follows only the redirects the folder's own requests follow.
func (c *Client) HTTP() *http.Client { return c.hc }

// allowed reports whether u is of the folder's host, where the sign-in
// goes: of its scheme and port, or of https on any port of a folder of
// http, as a server that moves to https on its own port.
func (c *Client) allowed(u *url.URL) bool {
	if u == nil || !strings.EqualFold(u.Hostname(), c.base.Hostname()) {
		return false
	}
	switch {
	case u.Scheme == c.base.Scheme:
		return portOf(u) == portOf(c.base)
	case u.Scheme == "https":
		return c.base.Scheme == "http"
	}
	return false
}

// portOf is the port of u, of its scheme when it names none.
func portOf(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	if u.Scheme == "https" {
		return "443"
	}
	return "80"
}

// checkRedirect follows a redirect of a GET to the folder's host alone,
// with the sign-in, and hands one of a PROPFIND back, as Go would turn it
// into a GET: propfind follows it itself.
func (c *Client) checkRedirect(req *http.Request, via []*http.Request) error {
	switch {
	case via[0].Method != http.MethodGet && via[0].Method != http.MethodHead:
		return http.ErrUseLastResponse
	case len(via) >= maxRedirects || !c.allowed(req.URL):
		return ErrRedirect
	}
	c.Authorize(req)
	return nil
}

// Authorize signs req in, when it goes to the folder's host: a request of
// another host goes without the sign-in.
func (c *Client) Authorize(req *http.Request) {
	if (c.user != "" || c.password != "") && c.allowed(req.URL) {
		req.SetBasicAuth(c.user, c.password)
	}
}

// validPath reports whether p is a path in the folder: relative, with
// slashes, and no part that is empty, "." or "..".
func validPath(p string) bool {
	if p == "" {
		return true
	}
	for part := range strings.SplitSeq(p, "/") {
		if part == "" || part == "." || part == ".." || strings.ContainsRune(part, 0) {
			return false
		}
	}
	return true
}

// URL returns the address of the file at p, a path in the folder.
func (c *Client) URL(p string) (string, error) {
	u, err := c.urlOf(p, false)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

// urlOf is the address of the file or folder at p: a folder's ends in a
// slash.
func (c *Client) urlOf(p string, dir bool) (*url.URL, error) {
	if !validPath(p) {
		return nil, fmt.Errorf("webdav: not a path in the folder: %q", p)
	}
	u := *c.base
	u.Path = c.base.Path + p
	if dir && p != "" {
		u.Path += "/"
	}
	return &u, nil
}

// Stat returns the file or the folder at p, a path in the folder: "" for
// the folder itself.
func (c *Client) Stat(ctx context.Context, p string) (Item, error) {
	items, err := c.propfind(ctx, p, p == "", "0")
	if err != nil {
		return Item{}, err
	}
	for _, it := range items {
		if it.Path == p {
			return it, nil
		}
	}
	return Item{}, fmt.Errorf("%w: the listing of %q doesn't name it", ErrNotWebDAV, p)
}

// List returns what the folder at p, a path in the folder, holds, in the
// order of their names: its files and its folders, not those in them.
func (c *Client) List(ctx context.Context, p string) ([]Item, error) {
	items, err := c.propfind(ctx, p, true, "1")
	if err != nil {
		return nil, err
	}
	in := items[:0]
	found := false
	for _, it := range items {
		if it.Path == p {
			found = true
			continue
		}
		parent := path.Dir(it.Path)
		if parent == "." {
			parent = ""
		}
		// An item of another folder is no item of this one; a name with a
		// backslash would split on Windows.
		if parent != p || strings.Contains(it.Name(), `\`) {
			continue
		}
		in = append(in, it)
	}
	if !found && len(in) == 0 {
		return nil, fmt.Errorf("%w: the listing of %q doesn't name it", ErrNotWebDAV, p)
	}
	slices.SortFunc(in, func(a, b Item) int { return strings.Compare(a.Path, b.Path) })
	return slices.CompactFunc(in, func(a, b Item) bool { return a.Path == b.Path }), nil
}

// propfindBody asks for what a listing tells of each item.
const propfindBody = `<?xml version="1.0" encoding="utf-8"?>` +
	`<d:propfind xmlns:d="DAV:"><d:prop><d:resourcetype/><d:getcontentlength/><d:getlastmodified/><d:getetag/></d:prop></d:propfind>`

// propfind lists the file or folder at p, at depth, "0" or "1": a folder
// is asked for at its address with a slash. It follows a redirect to the
// folder's host itself, as a PROPFIND, which Go's client would turn into a
// GET.
func (c *Client) propfind(ctx context.Context, p string, dir bool, depth string) ([]Item, error) {
	u, err := c.urlOf(p, dir)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	for hop := 0; ; hop++ {
		req, err := http.NewRequestWithContext(ctx, "PROPFIND", u.String(), strings.NewReader(propfindBody))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Depth", depth)
		req.Header.Set("Content-Type", `application/xml; charset="utf-8"`)
		c.Authorize(req)
		res, err := c.hc.Do(req)
		if err != nil {
			return nil, netError(err)
		}
		switch res.StatusCode {
		case http.StatusMultiStatus:
			items, err := c.parse(res.Body, u, rootOf(u, p, c.base.Path))
			res.Body.Close()
			return items, err
		case http.StatusMovedPermanently, http.StatusFound, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
			loc, lerr := res.Location()
			res.Body.Close()
			if lerr != nil || hop+1 >= maxRedirects || !c.allowed(loc) {
				return nil, ErrRedirect
			}
			u = loc
			continue
		}
		res.Body.Close()
		return nil, statusError(res.StatusCode)
	}
}

// rootOf is the path of the client's folder as the answer to u, a request
// of p in it, has it: a redirect may have moved the folder, as to its
// address with a slash, or by another name. base is its path asked for.
func rootOf(u *url.URL, p, base string) string {
	got := strings.TrimRight(u.Path, "/")
	if p == "" {
		return got
	}
	if root, ok := strings.CutSuffix(got, "/"+p); ok {
		return root
	}
	return strings.TrimRight(base, "/")
}

// statusError is the error of an answer of status that isn't the one
// asked for.
func statusError(status int) error {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return ErrRefused
	case http.StatusNotFound, http.StatusGone:
		return ErrNotFound
	case http.StatusOK, http.StatusMethodNotAllowed, http.StatusNotImplemented:
		// A web server, or a folder of no WebDAV: it doesn't list.
		return ErrNotWebDAV
	}
	return &StatusError{Status: status}
}

// netError is err, of a request that got no answer, with what tells a
// certificate the system doesn't trust, and a redirect refused, apart.
func netError(err error) error {
	var verify *tls.CertificateVerificationError
	var authority x509.UnknownAuthorityError
	var host x509.HostnameError
	var invalid x509.CertificateInvalidError
	switch {
	case errors.Is(err, ErrRedirect):
		return ErrRedirect
	case errors.As(err, &verify) || errors.As(err, &authority) || errors.As(err, &host) || errors.As(err, &invalid):
		return fmt.Errorf("%w: %w", ErrCertificate, err)
	}
	return err
}

// response is a response of a multistatus answer, as parse reads it.
type response struct {
	href  string
	found bool
	item  Item
	// stat is the propstat read, which counts when its status is 200.
	stat    Item
	statDir bool
	status  string
}

// parse reads a multistatus answer, of the request of req, as the items
// it names in the folder, whose path root is: an item of another host, or
// beyond the folder, isn't one. The answer may declare nothing, as entities, nest no deeper
// than maxDepth, nor be longer than maxListing or name more than
// maxItems.
func (c *Client) parse(r io.Reader, req *url.URL, root string) ([]Item, error) {
	lr := &io.LimitedReader{R: r, N: maxListing + 1}
	d := xml.NewDecoder(lr)
	d.Strict = true
	var (
		items []Item
		stack []string
		text  strings.Builder
		cur   *response
	)
	bad := func(why string, args ...any) error {
		return fmt.Errorf("%w: %s", ErrNotWebDAV, fmt.Sprintf(why, args...))
	}
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			if lr.N <= 0 {
				return nil, ErrTooBig
			}
			return nil, bad("%v", err)
		}
		switch t := tok.(type) {
		case xml.Directive:
			// A DTD, which could declare entities: no WebDAV answer has one.
			return nil, bad("the answer declares a DTD")
		case xml.StartElement:
			if len(stack) >= maxDepth {
				return nil, bad("the answer nests deeper than %d", maxDepth)
			}
			name := t.Name.Local
			if t.Name.Space != "DAV:" {
				name = "?"
			}
			stack = append(stack, name)
			text.Reset()
			switch {
			case at(stack, "multistatus", "response"):
				if len(items) >= maxItems {
					return nil, ErrTooBig
				}
				cur = &response{item: Item{Size: -1}}
			case cur != nil && at(stack, "multistatus", "response", "propstat"):
				cur.stat, cur.statDir, cur.status = Item{Size: -1}, false, ""
			case cur != nil && at(stack, "multistatus", "response", "propstat", "prop", "resourcetype", "collection"):
				cur.statDir = true
			}
		case xml.CharData:
			if text.Len()+len(t) > maxText {
				return nil, bad("an element's text is longer than %d", maxText)
			}
			text.Write(t)
		case xml.EndElement:
			if len(stack) == 0 {
				return nil, bad("an element ends that didn't start")
			}
			if cur != nil {
				v := strings.TrimSpace(text.String())
				switch {
				case at(stack, "multistatus", "response", "href"):
					cur.href = v
				case at(stack, "multistatus", "response", "propstat", "status"):
					cur.status = v
				case at(stack, "multistatus", "response", "propstat", "prop", "getcontentlength"):
					if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 0 {
						cur.stat.Size = n
					}
				case at(stack, "multistatus", "response", "propstat", "prop", "getlastmodified"):
					if tm, err := http.ParseTime(v); err == nil {
						cur.stat.Modified = tm
					}
				case at(stack, "multistatus", "response", "propstat", "prop", "getetag"):
					cur.stat.ETag = v
				case at(stack, "multistatus", "response", "propstat"):
					if statusOK(cur.status) {
						cur.found = true
						cur.item.Dir = cur.item.Dir || cur.statDir
						if cur.stat.Size >= 0 {
							cur.item.Size = cur.stat.Size
						}
						if !cur.stat.Modified.IsZero() {
							cur.item.Modified = cur.stat.Modified
						}
						if cur.stat.ETag != "" {
							cur.item.ETag = cur.stat.ETag
						}
					}
				case at(stack, "multistatus", "response"):
					if p, ok := c.pathOf(cur.href, req, root); ok && cur.found {
						it := cur.item
						it.Path = p
						if it.Dir {
							it.Size = -1
						}
						items = append(items, it)
					}
					cur = nil
				}
			}
			stack = stack[:len(stack)-1]
			text.Reset()
		}
	}
	return items, nil
}

// at reports whether stack, the elements open, is path.
func at(stack []string, path ...string) bool { return slices.Equal(stack, path) }

// statusOK reports whether a propstat's status, as "HTTP/1.1 200 OK", is
// 200: one without a status is too.
func statusOK(status string) bool {
	if status == "" {
		return true
	}
	parts := strings.Fields(status)
	return len(parts) >= 2 && parts[1] == "200"
}

// pathOf returns the path in the folder, at root, of href, an item's
// address in an answer to req: false for one of another host, beyond the folder, or with
// a part "." or "..", which no listing needs.
func (c *Client) pathOf(href string, req *url.URL, root string) (string, bool) {
	h, err := url.Parse(href)
	if err != nil || href == "" {
		return "", false
	}
	for part := range strings.SplitSeq(h.Path, "/") {
		if part == "." || part == ".." || strings.ContainsRune(part, 0) {
			return "", false
		}
	}
	u := req.ResolveReference(h)
	if !c.allowed(u) {
		return "", false
	}
	base := strings.TrimRight(root, "/")
	p := strings.TrimRight(u.Path, "/")
	if len(p) < len(base) || !strings.EqualFold(p[:len(base)], base) || len(p) > len(base) && p[len(base)] != '/' {
		return "", false
	}
	rel := strings.TrimPrefix(p[len(base):], "/")
	if !validPath(rel) {
		return "", false
	}
	return rel, true
}
