package app

// The secrets plugins keep with api.secrets (#918): a sign-in to a
// service, as a source of music needs, or a key the user brings, kept in
// the system's credential store as MixMusic keeps its own (secrets.go),
// not in the plugin's storage, a file. Each value is a secret of its own,
// under "plugin <plugin> <key>", of mygo.MaxSecretSize bytes at most;
// where the system has no store, it is kept as MixMusic's own are: sealed
// for the Windows user, or in a file of the plugin-secrets folder readable
// by the user alone. They stay as the plugin is removed, as its storage
// does, so that a reinstall keeps the sign-in, and backups carry none.

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/settings"
)

// SecretKeeper is a credential store, as mygo.Secrets is: tests give one
// of their own (Options.PluginSecrets).
type SecretKeeper interface {
	Get(key string) ([]byte, error)
	Set(key string, value []byte) error
	Delete(key string) error
}

// secretKeyRe matches the keys of the secrets of a plugin.
var secretKeyRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// pluginSecret is the store of the secret key of plugin.
func (a *App) pluginSecret(plugin, key string) (*secretStore, error) {
	switch {
	case !settings.ValidID(plugin):
		return nil, errors.New("not a plugin's id")
	case !secretKeyRe.MatchString(key):
		return nil, fmt.Errorf("the secret's key %q is not letters, digits, dots, dashes and underscores, 64 at most", key)
	}
	name := plugin + "." + key
	s := newSecretStore(filepath.Join(a.opts.DataDir, "plugin-secrets"), "plugin "+plugin+" "+key, name+".json", name+".dpapi")
	if a.opts.PluginSecrets != nil {
		s.keep = a.opts.PluginSecrets
	}
	return s, nil
}

// SecretGet returns the secret key a plugin keeps, and whether it keeps
// one.
func (s *Addons) SecretGet(plugin, key string) (string, bool, error) {
	store, err := s.a.pluginSecret(plugin, key)
	if err != nil {
		return "", false, err
	}
	data, err := store.Load()
	switch {
	case errors.Is(err, mygo.ErrSecretNotFound):
		return "", false, nil
	case err != nil:
		return "", false, err
	}
	return string(data), true, nil
}

// SecretSet keeps a secret of a plugin, of mygo.MaxSecretSize bytes at
// most.
func (s *Addons) SecretSet(plugin, key, value string) error {
	if len(value) > mygo.MaxSecretSize {
		return fmt.Errorf("a secret is %d bytes at most", mygo.MaxSecretSize)
	}
	store, err := s.a.pluginSecret(plugin, key)
	if err != nil {
		return err
	}
	return store.Save([]byte(value))
}

// SecretDelete forgets a secret of a plugin.
func (s *Addons) SecretDelete(plugin, key string) error {
	store, err := s.a.pluginSecret(plugin, key)
	if err != nil {
		return err
	}
	return store.Clear()
}
