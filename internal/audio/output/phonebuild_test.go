package output

import (
	"go/build"
	"slices"
	"testing"
)

// TestPhoneBuilds checks, from the build constraints alone, which of the
// output's files each phone build takes, as a computer without the NDK can.
// The 32-bit ARM phones (armeabi-v7a) once took the stub that has no audio
// engine, because the phone's files left GOARCH=arm out (#1218).
func TestPhoneBuilds(t *testing.T) {
	for _, c := range []struct{ goos, goarch string }{
		{"android", "arm64"}, {"android", "arm"}, {"android", "amd64"}, {"ios", "arm64"}, {"ios", "amd64"},
	} {
		ctx := build.Default
		ctx.GOOS, ctx.GOARCH, ctx.CgoEnabled = c.goos, c.goarch, false
		pkg, err := ctx.ImportDir(".", 0)
		if err != nil {
			t.Fatalf("%s/%s: %v", c.goos, c.goarch, err)
		}
		if !slices.Contains(pkg.GoFiles, "output_phone.go") {
			t.Errorf("%s/%s doesn't build output_phone.go: its phone has no audio engine", c.goos, c.goarch)
		}
		for _, f := range []string{"output_other.go", "watch_other.go", "output_linux.go"} {
			if slices.Contains(pkg.GoFiles, f) {
				t.Errorf("%s/%s builds %s beside the phone's output", c.goos, c.goarch, f)
			}
		}
	}
}
