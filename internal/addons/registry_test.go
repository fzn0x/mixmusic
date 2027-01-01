package addons

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// registryServer serves a registry listing the theme "ocean" and the
// plugin "hello", whose files are those of files.
func registryServer(t *testing.T, files map[string]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/community/registry.json" {
			w.Write([]byte(`{"version": 1,
				"themes": [
					{"id": "ocean", "name": "Ocean", "version": "1.0.0", "author": "A", "path": "themes/ocean", "files": ["theme.json", "theme.css"],
						"scheme": "dim", "tags": ["cool", "holographic"], "license": "Apache-2.0", "homepage": "javascript:alert(1)",
						"basedOn": {"name": "Sea", "author": "B", "url": "https://example.com/sea", "license": "MIT"}},
					{"id": "bad", "name": "Bad", "version": "1.0.0", "author": "A", "path": "../../etc", "files": ["theme.json"]}
				],
				"plugins": [{"id": "hello", "name": "Hello", "version": "1.0.0", "author": "A", "path": "plugins/hello", "files": ["plugin.json", "index.js"]}]}`))
			return
		}
		data, ok := files[strings.TrimPrefix(r.URL.Path, "/community/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(data))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestInstallFromRegistry(t *testing.T) {
	srv := registryServer(t, map[string]string{
		"themes/ocean/theme.json":   themeJSON("ocean"),
		"themes/ocean/theme.css":    "body{}",
		"plugins/hello/plugin.json": strings.Replace(pluginJSON, `"main"`, `"files": ["plugin.json", "index.js"], "main"`, 1),
		"plugins/hello/index.js":    "export default () => {}",
	})
	m := NewManager(t.TempDir(), nil)
	m.HTTP = srv.Client()
	r, err := m.FetchRegistry(context.Background(), srv.URL+"/community/registry.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Themes) != 1 || r.BaseURL != srv.URL+"/community/" {
		t.Fatalf("registry = %+v", r)
	}
	// What this version doesn't know of a theme, or doesn't hold, is left out.
	sea := Origin{Name: "Sea", Author: "B", URL: "https://example.com/sea", License: "MIT"}
	if e := r.Themes[0]; e.Scheme != "" || !slices.Equal(e.Tags, []string{"cool"}) || e.License != "Apache-2.0" || e.Homepage != "" || e.BasedOn == nil || *e.BasedOn != sea {
		t.Errorf("ocean tells %q, %+v", e.Scheme, e.Facts)
	}
	if err := m.Install(context.Background(), r, KindTheme, "ocean"); err != nil {
		t.Fatal(err)
	}
	if err := m.Install(context.Background(), r, KindPlugin, "hello"); err != nil {
		t.Fatal(err)
	}
	c := m.List()
	if len(c.Themes) != 1 || len(c.Plugins) != 1 || len(c.Problems) != 0 {
		t.Errorf("installed = %+v", c)
	}
	// Installing again replaces the installed version.
	if err := m.Install(context.Background(), r, KindTheme, "ocean"); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(filepath.Join(m.Dir, "themes"))
	if len(entries) != 1 {
		t.Errorf("leftovers: %v", entries)
	}
}

// TestRegistryOfOtherTypes keeps a registry that tells a thing of an add-on in
// another type than this version reads: that add-on goes without it, or is left
// out alone, where it needs it.
func TestRegistryOfOtherTypes(t *testing.T) {
	const plain = `"name": "Sea", "version": "1.0.0", "author": "A", "files": ["theme.json"]`
	fetch := func(themes, more string) (Registry, error) {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Write([]byte(`{"version": 1, "themes": [` + themes + `, {"id": "last", "path": "themes/last", "tags": ["calm"], ` + plain + `}],
				"plugins": [{"id": "hello", "name": "Hello", "version": "1.0.0", "author": "A", "path": "plugins/hello", "files": ["plugin.json"]}]` + more + `}`))
		}))
		defer srv.Close()
		m := NewManager(t.TempDir(), nil)
		m.HTTP = srv.Client()
		return m.FetchRegistry(context.Background(), srv.URL+"/registry.json")
	}
	for field, listed := range map[string]bool{
		`"path": "themes/sea", "license": {"name": "MIT"}`:          true,
		`"path": "themes/sea", "tags": "calm"`:                      true,
		`"path": "themes/sea", "homepage": ["https://example.com"]`: true,
		`"path": "themes/sea", "basedOn": "Dracula"`:                true,
		`"path": "themes/sea", "basedOn": [{"name": "Dracula"}]`:    true,
		`"path": "themes/sea", "scheme": ["dark"]`:                  true,
		`"path": "themes/sea", "colors": {"bg": 5}`:                 true,
		`"path": 5`: false,
	} {
		r, err := fetch(`{"id": "sea", `+plain+`, `+field+`}`, "")
		if err != nil || len(r.Plugins) != 1 {
			t.Errorf("%s: %d plugins, %v", field, len(r.Plugins), err)
			continue
		}
		sea, ok := r.Find(KindTheme, "sea")
		if ok != listed || sea.Scheme != "" || !reflect.DeepEqual(sea.Facts, Facts{}) {
			t.Errorf("%s: the theme is listed: %v, as %+v", field, ok, sea)
		}
		if last, ok := r.Find(KindTheme, "last"); !ok || !slices.Equal(last.Tags, []string{"calm"}) {
			t.Errorf("%s: the theme after it is listed: %v, as %+v", field, ok, last)
		}
	}
	for _, wrong := range []string{`, "baseUrl": 5`, `, "themes": "none"`, `, "plugins"`} {
		if r, err := fetch(`{"id": "sea", "path": "themes/sea", `+plain+`}`, wrong); err == nil {
			t.Errorf("a registry that ends in %s reads: %+v", wrong, r)
		}
	}
}

func TestInstallRejectsMismatchedManifest(t *testing.T) {
	srv := registryServer(t, map[string]string{
		"themes/ocean/theme.json": themeJSON("someone-else"),
		"themes/ocean/theme.css":  "body{}",
	})
	m := NewManager(t.TempDir(), nil)
	m.HTTP = srv.Client()
	r, err := m.FetchRegistry(context.Background(), srv.URL+"/community/registry.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Install(context.Background(), r, KindTheme, "ocean"); err == nil {
		t.Fatal("installed a theme whose manifest names another")
	}
	if entries, _ := os.ReadDir(filepath.Join(m.Dir, "themes")); len(entries) != 0 {
		t.Errorf("a failed install left %v", entries)
	}
}

// TestFetchTheme reads a theme of the registry without installing it, and
// refuses one whose manifest names another, or that the registry lacks.
func TestFetchTheme(t *testing.T) {
	srv := registryServer(t, map[string]string{"themes/ocean/theme.json": themeJSON("ocean")})
	m := NewManager(t.TempDir(), nil)
	m.HTTP = srv.Client()
	r, err := m.FetchRegistry(context.Background(), srv.URL+"/community/registry.json")
	if err != nil {
		t.Fatal(err)
	}
	th, err := m.FetchTheme(context.Background(), r, "ocean")
	if err != nil || th.ID != "ocean" || th.Options == nil {
		t.Fatalf("fetched %+v, %v", th, err)
	}
	if entries, _ := os.ReadDir(filepath.Join(m.Dir, "themes")); len(entries) != 0 {
		t.Errorf("fetching a theme installed %v", entries)
	}
	if _, err := m.FetchTheme(context.Background(), r, "nobody"); err == nil {
		t.Error("fetched a theme the registry lacks")
	}
	other := registryServer(t, map[string]string{"themes/ocean/theme.json": themeJSON("someone-else")})
	m.HTTP = other.Client()
	r, err = m.FetchRegistry(context.Background(), other.URL+"/community/registry.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.FetchTheme(context.Background(), r, "ocean"); err == nil {
		t.Error("fetched a theme whose manifest names another")
	}
}

func TestFetchRegistryNeedsHTTPS(t *testing.T) {
	m := NewManager(t.TempDir(), nil)
	if _, err := m.FetchRegistry(context.Background(), "http://example.com/registry.json"); err == nil {
		t.Error("fetched a registry over plain HTTP")
	}
}
