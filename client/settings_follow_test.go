package main

import "testing"

// followApp has s refresh as the app tells of a change, as its window does
// (follow): a connected assistant, a rule of the firewall, a plugin's
// source of lyrics.
func followApp(t testing.TB, s *shell) {
	t.Helper()
	t.Cleanup(s.a.Watch(func() { s.update(s.refresh) }))
}
