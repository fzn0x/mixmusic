package smb

import (
	"net"
	"net/url"
	"strconv"
	"strings"
)

// Address is where a folder of music is on an SMB server: its host, the
// port of its SMB, the share and the path of the folder in it, with
// slashes, "" for the share itself.
type Address struct {
	Host  string
	Port  int
	Share string
	Path  string
}

// DefaultPort is SMB's port over TCP.
const DefaultPort = 445

// Parse reads the address of a folder on an SMB server, as the user
// writes it: smb://host[:port]/share/path, or the \\host\share\path
// Windows' Explorer copies. A user name or a password in it, an empty part
// of its path, and "." or ".." are refused: the user and the password have
// fields of their own.
func Parse(text string) (Address, error) {
	text = strings.TrimSpace(text)
	if rest, ok := strings.CutPrefix(text, `\\`); ok {
		text = "smb://" + strings.ReplaceAll(rest, `\`, "/")
	} else if rest, ok := strings.CutPrefix(text, "//"); ok {
		text = "smb://" + rest
	}
	u, err := url.Parse(text)
	if err != nil || !strings.EqualFold(u.Scheme, "smb") || u.User != nil || u.Opaque != "" ||
		u.RawQuery != "" || u.Fragment != "" || u.Hostname() == "" {
		return Address{}, ErrAddress
	}
	a := Address{Host: strings.ToLower(strings.TrimSuffix(u.Hostname(), ".")), Port: DefaultPort}
	if a.Host == "" || strings.ContainsAny(a.Host, `\/@ `) {
		return Address{}, ErrAddress
	}
	if p := u.Port(); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return Address{}, ErrAddress
		}
		a.Port = n
	}
	parts := strings.Split(strings.TrimSuffix(strings.TrimPrefix(u.Path, "/"), "/"), "/")
	for _, part := range parts {
		if !validName(part) {
			return Address{}, ErrAddress
		}
	}
	a.Share, a.Path = parts[0], strings.Join(parts[1:], "/")
	return a, nil
}

// validName reports whether part is the name of a share, a folder or a
// file: not empty, "." or "..", and of none of the characters SMB keeps
// from names.
func validName(part string) bool {
	if part == "" || part == "." || part == ".." || strings.ContainsAny(part, "\\/:*?\"<>|") {
		return false
	}
	for _, r := range part {
		if r < 0x20 || r == 0x7F {
			return false
		}
	}
	return true
}

// String is the address as the settings keep it: smb://host/share/path,
// the port named when it isn't 445.
func (a Address) String() string {
	host := a.Host
	if a.Port != 0 && a.Port != DefaultPort {
		host = net.JoinHostPort(a.Host, strconv.Itoa(a.Port))
	} else if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	p := "/" + a.Share
	if a.Path != "" {
		p += "/" + a.Path
	}
	return (&url.URL{Scheme: "smb", Host: host, Path: p}).String()
}

// dialAddress is where the connection is dialled: host:port.
func (a Address) dialAddress() string {
	port := a.Port
	if port == 0 {
		port = DefaultPort
	}
	return net.JoinHostPort(a.Host, strconv.Itoa(port))
}

// tree is the share as a TREE_CONNECT names it: \\host\share.
func (a Address) tree() string { return `\\` + a.Host + `\` + a.Share }

// SplitUser splits a user name the user wrote into its domain and its
// name: "DOMAIN\user" names a domain; "user", and "user@domain", which
// the server looks up as it is, as Windows sends it, none.
func SplitUser(user string) (domain, name string) {
	user = strings.TrimSpace(user)
	if d, n, ok := strings.Cut(user, `\`); ok {
		return d, n
	}
	return "", user
}
