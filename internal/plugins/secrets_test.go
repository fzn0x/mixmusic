package plugins

import (
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo"
)

// testSecrets is the credential store of the tests' plugins.
type testSecrets struct {
	mu   sync.Mutex
	kept map[string][]byte
}

func (s *testSecrets) Get(key string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.kept[key]
	if !ok {
		return nil, mygo.ErrSecretNotFound
	}
	return v, nil
}

func (s *testSecrets) Set(key string, v []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.kept[key] = append([]byte(nil), v...)
	return nil
}

func (s *testSecrets) Delete(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.kept[key]; !ok {
		return mygo.ErrSecretNotFound
	}
	delete(s.kept, key)
	return nil
}

// TestSecrets keeps a plugin's sign-in with api.secrets, reads it back and
// forgets it; a key the store can't take rejects.
func TestSecrets(t *testing.T) {
	h := newTestHost(t)
	h.install("keeper", manifest("keeper"), map[string]string{"index.js": `
export default async function activate(api) {
  const said = [];
  said.push(String(await api.secrets.get("token")));
  await api.secrets.set("token", "users-own-key");
  said.push(await api.secrets.get("token"));
  await api.secrets.delete("token");
  said.push(String(await api.secrets.get("token")));
  try {
    await api.secrets.set("a key", "x");
  } catch (e) {
    said.push("refused: " + e.message);
  }
  api.ui.toast(said.join(" | "));
}`})
	h.enable("keeper")
	h.wait("the secrets", func() bool { return h.ui.said("users-own-key") })
	h.ui.mu.Lock()
	toast := strings.Join(h.ui.toasts, "\n")
	h.ui.mu.Unlock()
	if !strings.Contains(toast, "undefined | users-own-key | undefined | refused: ") {
		t.Errorf("the plugin said %q", toast)
	}
}
