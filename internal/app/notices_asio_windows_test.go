//go:build windows && amd64 && !noasio

package app

import (
	"strings"
	"testing"
)

// TestASIONotice checks that a build for Windows on x64, which includes the
// ASIO host's definitions, under the GPL version 3 only, says so: it shows
// their license and the ASIO SDK's, and tells it is under the GPL.
func TestASIONotice(t *testing.T) {
	var found []Notice
	for _, n := range (&System{}).Notices() {
		if n.Name == ASIONotice {
			found = append(found, n)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d notices of the ASIO SDK, want 1", len(found))
	}
	for _, want := range []string{
		"General Public License, version 3 only",
		"Steinberg ASIO License",
		"ASIO is a registered trademark of Steinberg Media Technologies GmbH.",
	} {
		if !strings.Contains(found[0].Text, want) {
			t.Errorf("the notice lacks %q", want)
		}
	}
	if !gplBuild {
		t.Error("the build doesn't tell it is under the GPL")
	}
}
