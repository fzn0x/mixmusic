package app

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
)

// TestPluginSecrets keeps a plugin's secrets in the credential store, each
// apart, by the plugin and its key, and in no file while the store keeps
// them; a key or a value the store can't take is refused.
func TestPluginSecrets(t *testing.T) {
	keep := newKeeper()
	dir := t.TempDir()
	ad := &Addons{&App{opts: Options{DataDir: dir, PluginSecrets: keep}}}
	if v, ok, err := ad.SecretGet("seaside", "token"); v != "" || ok || err != nil {
		t.Errorf("a secret never kept: %q, %v, %v", v, ok, err)
	}
	if err := ad.SecretSet("seaside", "token", "users-own-key"); err != nil {
		t.Fatal(err)
	}
	if err := ad.SecretSet("harbour", "token", "another"); err != nil {
		t.Fatal(err)
	}
	if string(keep.kept["plugin seaside token"]) != "users-own-key" {
		t.Errorf("the store keeps %q", keep.kept)
	}
	if v, ok, err := ad.SecretGet("seaside", "token"); v != "users-own-key" || !ok || err != nil {
		t.Errorf("SecretGet = %q, %v, %v", v, ok, err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("the data folder holds %v", entries)
	}
	if err := ad.SecretDelete("seaside", "token"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := ad.SecretGet("seaside", "token"); ok {
		t.Error("the secret deleted stays")
	}
	if v, ok, _ := ad.SecretGet("harbour", "token"); v != "another" || !ok {
		t.Error("another plugin's secret of the same key went too")
	}
	for _, bad := range []struct{ plugin, key, value string }{
		{"../seaside", "token", "x"}, {"seaside", "a key", "x"}, {"seaside", "", "x"}, {"seaside", ".token", "x"},
		{"seaside", "token", strings.Repeat("x", mygo.MaxSecretSize+1)},
	} {
		if err := ad.SecretSet(bad.plugin, bad.key, bad.value); err == nil {
			t.Errorf("SecretSet(%q, %q) of %d bytes is taken", bad.plugin, bad.key, len(bad.value))
		}
	}
}

// TestPluginSecretsForgotten deletes every secret of a plugin as it is
// removed, with the list of their keys, in the store and in the files of
// a machine without one, and leaves another plugin's and MixMusic's own.
func TestPluginSecretsForgotten(t *testing.T) {
	keep := newKeeper()
	dir := t.TempDir()
	ad := &Addons{&App{opts: Options{DataDir: dir, PluginSecrets: keep}}}
	own := newSecretStore(dir, "MixMusic own", "own.json", "own.dpapi")
	own.keep = keep
	if err := own.Save([]byte("mixmusic's own")); err != nil {
		t.Fatal(err)
	}
	for _, s := range []struct{ plugin, key, value string }{
		{"seaside", "token", "a"}, {"seaside", "refresh", "b"}, {"seaside", "token", "c"}, {"harbour", "token", "d"},
	} {
		if err := ad.SecretSet(s.plugin, s.key, s.value); err != nil {
			t.Fatal(err)
		}
	}
	if err := ad.SecretsForget("seaside"); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"token", "refresh"} {
		if _, ok, _ := ad.SecretGet("seaside", key); ok {
			t.Errorf("the removed plugin's %s stays", key)
		}
	}
	if len(keep.kept) != 3 || string(keep.kept["plugin harbour token"]) != "d" || string(keep.kept["MixMusic own"]) != "mixmusic's own" {
		t.Errorf("the store keeps %q", keep.kept)
	}
	if v, ok, _ := ad.SecretGet("harbour", "token"); !ok || v != "d" {
		t.Error("another plugin's secret went too")
	}
	// A plugin of no secrets, and one removed twice, are no error.
	if err := ad.SecretsForget("seaside"); err != nil {
		t.Error(err)
	}
	if err := ad.SecretsForget("../x"); err == nil {
		t.Error("a bad id is taken")
	}
}

// TestPluginSecretsForgottenFiles deletes the files that kept the secrets
// where the store couldn't.
func TestPluginSecretsForgottenFiles(t *testing.T) {
	keep := unavailableKeeper()
	dir := t.TempDir()
	ad := &Addons{&App{opts: Options{DataDir: dir, PluginSecrets: keep}}}
	// Where the system seals no files (userSealer, Windows' alone), a
	// secret the store can't keep isn't kept at all: neither it nor its
	// plugin's list of keys may be left in a file then.
	err := ad.SecretSet("seaside", "token", "a")
	if userSealer != nil && err != nil {
		t.Fatal(err)
	}
	if userSealer == nil && err == nil {
		t.Fatal("kept a secret with neither a store nor a sealer")
	}
	if err := ad.SecretsForget("seaside"); err != nil && userSealer != nil {
		t.Fatal(err)
	}
	var left []string
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			left = append(left, p)
		}
		return nil
	})
	if len(left) != 0 {
		t.Errorf("files left: %v", left)
	}
}
