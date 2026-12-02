package app

import "testing"

func TestPhoneOS(t *testing.T) {
	for goos, want := range map[string]bool{
		"ios":     true,
		"android": true,
		"darwin":  false,
		"linux":   false,
		"windows": false,
		"freebsd": false,
	} {
		if got := phoneOS(goos); got != want {
			t.Errorf("phoneOS(%q) = %v, want %v", goos, got, want)
		}
	}
}

func TestOnPhone(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, want := range []bool{true, false} {
		onPhone = want
		if got := OnPhone(); got != want {
			t.Errorf("with onPhone %v, OnPhone() = %v", want, got)
		}
	}
}
