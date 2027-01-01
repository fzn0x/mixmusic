package app

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// registryTTL is how long a fetched registry is reused.
const registryTTL = 10 * time.Minute

var registryCache struct {
	sync.Mutex
	url     string
	at      time.Time
	content addons.Registry
}

// Addons lists, installs and removes themes and plugins, and keeps what
// plugins store.
type Addons struct{ a *App }

// List returns the themes and plugins available, and those that could not
// load.
func (s *Addons) List() addons.Inventory { return s.a.addons.List() }

// Reload finds the add-ons again, after the user changed the add-ons
// folder, reads the colour file again, and tells every window.
func (s *Addons) Reload() addons.Inventory {
	inv := s.a.addons.List()
	s.a.rereadColorFile()
	notify()
	return inv
}

// Registry returns the community registry of themes and plugins.
func (s *Addons) Registry(ctx context.Context, refresh bool) (addons.Registry, error) {
	url := s.a.settings.Get().Clean().RegistryURL
	registryCache.Lock()
	defer registryCache.Unlock()
	if !refresh && registryCache.url == url && time.Since(registryCache.at) < registryTTL {
		return registryCache.content, nil
	}
	r, err := s.a.addons.FetchRegistry(ctx, url)
	if err != nil {
		return addons.Registry{}, err
	}
	registryCache.url, registryCache.at, registryCache.content = url, time.Now(), r
	return r, nil
}

// Install installs, or updates, an add-on of the community registry.
func (s *Addons) Install(ctx context.Context, kind addons.Kind, id string) (addons.Inventory, error) {
	r, err := s.Registry(ctx, false)
	if err != nil {
		return addons.Inventory{}, err
	}
	if err := s.a.addons.Install(ctx, r, kind, id); err != nil {
		return addons.Inventory{}, err
	}
	return s.Reload(), nil
}

// TryTheme downloads a theme of the community registry for the window to
// wear without installing it (addons.Manager.FetchTheme).
func (s *Addons) TryTheme(ctx context.Context, id string) (addons.Theme, error) {
	r, err := s.Registry(ctx, false)
	if err != nil {
		return addons.Theme{}, err
	}
	return s.a.addons.FetchTheme(ctx, r, id)
}

// SaveTheme writes t as a new theme of the user's, and returns its id
// (addons.Manager.SaveTheme).
func (s *Addons) SaveTheme(t addons.Theme) (id string, err error) {
	if id, err = s.a.addons.SaveTheme(t); err != nil {
		return "", err
	}
	s.Reload()
	return id, nil
}

// ThemeFile is the path of the theme.json of a theme of the user's.
func (s *Addons) ThemeFile(id string) (string, error) {
	dir, err := s.a.addons.FolderOf(addons.KindTheme)
	return filepath.Join(dir, id, "theme.json"), err
}

// Uninstall removes an add-on the user installed.
func (s *Addons) Uninstall(kind addons.Kind, id string) (addons.Inventory, error) {
	if err := s.a.addons.Uninstall(kind, id); err != nil {
		return addons.Inventory{}, err
	}
	if kind == addons.KindPlugin {
		// A plugin installed again later asks again.
		s.ForgetPluginPorts(id)
		// So do its secrets, unlike its storage: a sign-in isn't left in
		// the credential store of a plugin that is gone (#918).
		if err := s.SecretsForget(id); err != nil {
			log.Printf("mixmusic: forgetting the secrets of %s: %v", id, err)
		}
	}
	return s.Reload(), nil
}

// PluginPort tells what the user answered when the plugin asked to connect
// to a port of this computer: whether it may, and whether they answered.
func (s *Addons) PluginPort(plugin string, port int) (allowed, answered bool) {
	allowed, answered = s.a.settings.Get().PluginPorts[plugin][port]
	return allowed, answered
}

// SetPluginPort keeps the user's answer to a plugin that asked to connect
// to a port of this computer.
func (s *Addons) SetPluginPort(plugin string, port int, allowed bool) error {
	_, err := (&Preferences{s.a}).Update(func(st *settings.Settings) {
		if st.PluginPorts == nil {
			st.PluginPorts = map[string]map[int]bool{}
		}
		if st.PluginPorts[plugin] == nil {
			st.PluginPorts[plugin] = map[int]bool{}
		}
		st.PluginPorts[plugin][port] = allowed
	})
	return err
}

// ForgetPluginPort takes an answer back, so that the plugin asks again.
func (s *Addons) ForgetPluginPort(plugin string, port int) error {
	_, err := (&Preferences{s.a}).Update(func(st *settings.Settings) {
		delete(st.PluginPorts[plugin], port)
	})
	return err
}

// ForgetPluginPorts takes back every answer of a plugin.
func (s *Addons) ForgetPluginPorts(plugin string) error {
	_, err := (&Preferences{s.a}).Update(func(st *settings.Settings) { delete(st.PluginPorts, plugin) })
	return err
}

// OpenFolder opens the folder of the user's add-ons of a kind, where they
// can put add-ons they make.
func (s *Addons) OpenFolder(kind addons.Kind) error {
	dir, err := s.a.addons.FolderOf(kind)
	if err != nil {
		return err
	}
	return mygo.Shell.OpenPath(dir)
}

// AddonFiles returns the files of an add-on, for the native interface's
// plugins.
func (a *App) AddonFiles(kind addons.Kind, id string) (fs.FS, error) { return a.addons.Files(kind, id) }

// ReadCommunityFrom has the marketplace read the community registry, and
// the files of the add-ons it lists, from dir, a copy of the repository's
// community folder, instead of from GitHub: for screenshots of add-ons not
// published yet. Call it before the marketplace opens.
func (a *App) ReadCommunityFrom(dir string) {
	a.addons.HTTP.Transport = communityDir(dir)
}

// communityDir answers the requests for the community folder on GitHub,
// and for the add-ons the registry branch publishes from it, from a folder
// on disk, and passes the others on. The folder's plugins must be compiled
// (`bun run build:plugins`), as the registry branch's are.
type communityDir string

func (d communityDir) RoundTrip(r *http.Request) (*http.Response, error) {
	base := settings.DefaultRegistryURL[:strings.LastIndex(settings.DefaultRegistryURL, "/")+1]
	name, ok := strings.CutPrefix(r.URL.String(), base)
	if !ok {
		name, ok = strings.CutPrefix(r.URL.String(), addons.CommunityFilesURL)
	}
	if !ok {
		return http.DefaultTransport.RoundTrip(r)
	}
	if !filepath.IsLocal(filepath.FromSlash(name)) {
		return nil, fmt.Errorf("not a file of the community folder: %s", name)
	}
	data, err := os.ReadFile(filepath.Join(string(d), filepath.FromSlash(name)))
	status := http.StatusOK
	if err != nil {
		status, data = http.StatusNotFound, nil
	}
	return &http.Response{
		Status:        http.StatusText(status),
		StatusCode:    status,
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        http.Header{},
		Body:          io.NopCloser(bytes.NewReader(data)),
		ContentLength: int64(len(data)),
		Request:       r,
	}, nil
}

// Storage returns every value a plugin keeps.
func (s *Addons) Storage(plugin string) (map[string]string, error) { return s.a.storage.All(plugin) }

// StorageSet keeps a value of a plugin.
func (s *Addons) StorageSet(plugin, key, value string) error {
	return s.a.storage.Set(plugin, key, value)
}

// StorageDelete removes a value of a plugin.
func (s *Addons) StorageDelete(plugin, key string) error { return s.a.storage.Delete(plugin, key) }
