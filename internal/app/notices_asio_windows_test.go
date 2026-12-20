//go:build windows && (amd64 || arm64) && !noasio

package app

import (
	"strings"
	"testing"
)

// TestASIONotice checks that a build for Windows, on x64 or Arm, which
// includes the ASIO host's definitions, under the GPL version 3 only, says
// so: it shows their license and the ASIO SDK's, and tells it is under the
// GPL.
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
		// The package's own license.
		"General Public License, version 3 only",
		"ASIO is a registered trademark of Steinberg Media Technologies GmbH.",
		// The SDK's, which only it has.
		"This Software Development Kit is licensed under the terms of the Steinberg ASIO License",
		"a) Proprietary Steinberg ASIO License",
	} {
		if !strings.Contains(found[0].Text, want) {
			t.Errorf("the notice lacks %q", want)
		}
	}
	if !gplBuild {
		t.Error("the build doesn't tell it is under the GPL")
	}
}
