package app

import (
	"os"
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
