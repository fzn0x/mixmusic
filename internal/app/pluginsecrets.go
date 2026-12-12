package app

// The secrets plugins keep with api.secrets (#918): a sign-in to a
// service, as a source of music needs, or a key the user brings, kept in
// the system's credential store as MixMusic keeps its own (secrets.go),
// not in the plugin's storage, a file. Each value is a secret of its own,
// under "plugin <plugin> <key>", of mygo.MaxSecretSize bytes at most;
// where the system has no store, it is kept as MixMusic's own are: sealed
// for the Windows user, or in a file of the plugin-secrets folder readable
// by the user alone. Backups carry none. The credential store can't list
// its keys, so each plugin has one more secret, "plugin <plugin>", that
// lists the keys it kept; removing the plugin deletes each, and the list
// (SecretsForget). Turning a plugin off keeps them.

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"sync"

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

// secretKeys guards the lists of keys.
var secretKeys sync.Mutex

// pluginSecretKeys is the store of the list of the keys of plugin: its name
// has a character no key has, so that no key is it.
func (a *App) pluginSecretKeys(plugin string) *secretStore {
	name := plugin + "~keys"
	s := newSecretStore(filepath.Join(a.opts.DataDir, "plugin-secrets"), "plugin "+plugin, name+".json", name+".dpapi")
	if a.opts.PluginSecrets != nil {
		s.keep = a.opts.PluginSecrets
	}
	return s
}

// loadSecretKeys reads the keys plugin kept.
func (a *App) loadSecretKeys(list *secretStore) ([]string, error) {
	data, err := list.Load()
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var keys []string
	if json.Unmarshal(data, &keys) != nil {
		return nil, nil
	}
	return keys, nil
}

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
	// The key is listed before the value is kept, so that none is kept
	// unlisted.
	secretKeys.Lock()
	defer secretKeys.Unlock()
	list := s.a.pluginSecretKeys(plugin)
	keys, err := s.a.loadSecretKeys(list)
	if err != nil {
		return err
	}
	if !slices.Contains(keys, key) {
		data, _ := json.Marshal(append(keys, key))
		if err := list.Save(data); err != nil {
			return err
		}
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

// SecretsForget deletes every secret a plugin kept, as the plugin is
// removed, and the list of their keys.
func (s *Addons) SecretsForget(plugin string) error {
	if !settings.ValidID(plugin) {
		return errors.New("not a plugin's id")
	}
	secretKeys.Lock()
	defer secretKeys.Unlock()
	list := s.a.pluginSecretKeys(plugin)
	keys, err := s.a.loadSecretKeys(list)
	if err != nil {
		return err
	}
	for _, key := range keys {
		store, kerr := s.a.pluginSecret(plugin, key)
		if kerr == nil {
			kerr = store.Clear()
		}
		err = errors.Join(err, kerr)
	}
	if err != nil {
		// The list stays, so that a retry finds the keys.
		return err
	}
	return list.Clear()
}
