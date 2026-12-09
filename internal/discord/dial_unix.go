//go:build unix

package discord

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

// sandboxes are the folders, under a temporary or runtime folder, where
// the Discord app packaged as a Flatpak or a Snap puts its socket: Discord,
// its Canary build, and Vesktop.
var sandboxes = []string{
	"",
	"app/com.discordapp.Discord",
	"app/com.discordapp.DiscordCanary",
	"app/dev.vencord.Vesktop",
	"snap.discord",
	".flatpak/com.discordapp.Discord/xdg-run",
	".flatpak/com.discordapp.DiscordCanary/xdg-run",
}

// listDir returns the names of the folders in dir, which tests replace.
var listDir = func(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names
}

// dial connects to the first socket of the Discord app that answers.
func dial(ctx context.Context) (io.ReadWriteCloser, error) {
	return dialSockets(ctx, socketPaths(os.Getenv))
}

// socketPaths returns where the Discord app may have its socket,
// discord-ipc-0 to discord-ipc-9, in the order to try them: in
// $XDG_RUNTIME_DIR, $TMPDIR, $TMP, $TEMP and /tmp, and in the sandboxes
// under each. Under $XDG_RUNTIME_DIR it also lists every folder of app/,
// every .flatpak/<id>/xdg-run and every snap.*, so that other packaged
// Discord clients are found (#682).
func socketPaths(getenv func(string) string) []string {
	var paths []string
	seen := map[string]bool{}
	for _, base := range []string{getenv("XDG_RUNTIME_DIR"), getenv("TMPDIR"), getenv("TMP"), getenv("TEMP"), "/tmp"} {
		if base == "" || seen[filepath.Clean(base)] {
			continue
		}
		seen[filepath.Clean(base)] = true
		folders := slices.Clone(sandboxes)
		if base == getenv("XDG_RUNTIME_DIR") {
			folders = append(folders, packagedClients(base)...)
		}
		for _, sandbox := range folders {
			for i := range 10 {
				p := filepath.Join(base, sandbox, "discord-ipc-"+strconv.Itoa(i))
				if !slices.Contains(paths, p) {
					paths = append(paths, p)
				}
			}
		}
	}
	return paths
}

// packagedClients returns the folders under the runtime folder base where
// a packaged Discord client may keep its socket, relative to base: each
// folder of app/, the xdg-run of each folder of .flatpak/, and each snap.*.
func packagedClients(base string) []string {
	var folders []string
	for _, id := range listDir(filepath.Join(base, "app")) {
		folders = append(folders, filepath.Join("app", id))
	}
	for _, id := range listDir(filepath.Join(base, ".flatpak")) {
		folders = append(folders, filepath.Join(".flatpak", id, "xdg-run"))
	}
	for _, name := range listDir(base) {
		if strings.HasPrefix(name, "snap.") {
			folders = append(folders, name)
		}
	}
	return folders
}

// dialSockets connects to the first of the sockets that answers. It
// returns ErrNotRunning when none exists, or when the only ones are left
// behind by a Discord app that quit.
func dialSockets(ctx context.Context, paths []string) (io.ReadWriteCloser, error) {
	var d net.Dialer
	var failed error
	for _, path := range paths {
		if _, err := os.Stat(path); err != nil {
			continue
		}
		c, err := d.DialContext(ctx, "unix", path)
		if err == nil {
			return c, nil
		}
		if ctx.Err() != nil {
			return nil, fmt.Errorf("discord: %w", ctx.Err())
		}
		if failed == nil && !errors.Is(err, syscall.ECONNREFUSED) && !errors.Is(err, os.ErrNotExist) {
			failed = err
		}
	}
	if failed != nil {
		return nil, fmt.Errorf("discord: %w", failed)
	}
	return nil, ErrNotRunning
}
