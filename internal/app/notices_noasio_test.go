//go:build !(windows && (amd64 || arm64)) || noasio

package app

import "testing"

// TestNoASIONotice checks that a build without the ASIO host's
// definitions, as on other systems and with -tags noasio, shows no notice
// of the ASIO SDK, and doesn't tell it is under the GPL alone.
func TestNoASIONotice(t *testing.T) {
	for _, n := range (&System{}).Notices() {
		if n.Name == ASIONotice {
			t.Error("a notice of the ASIO SDK")
		}
	}
	if gplBuild {
		t.Error("the build tells it is under the GPL alone")
	}
}
