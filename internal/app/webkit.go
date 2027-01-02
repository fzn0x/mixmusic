package app

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// webKitLibraries are the libraries a web view needs on Linux, by the names
// MyGo opens them under.
var webKitLibraries = []string{"libwebkitgtk-6.0.so.4", "libjavascriptcoregtk-6.0.so.1", "libsoup-3.0.so.0"}

// webKitInstalled reports whether Linux has WebKitGTK, without loading it:
// its files are where the system's loader looks, or this is the Flatpak,
// whose runtime brings it. False on other systems. A variable for tests.
var webKitInstalled = func() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	if inFlatpak() {
		return true
	}
	cache, _ := os.ReadFile("/etc/ld.so.cache")
	folders := append(filepath.SplitList(os.Getenv("LD_LIBRARY_PATH")), "/lib64", "/usr/lib64", "/lib", "/usr/lib")
	return !slices.ContainsFunc(webKitLibraries, func(name string) bool { return !hasLibrary(name, cache, folders) })
}

// hasLibrary reports whether the library name is in one of folders, or at a
// path that cache, the loader's list of the system's libraries, gives for
// it. The list's paths each end with a zero byte.
func hasLibrary(name string, cache []byte, folders []string) bool {
	there := func(path string) bool {
		info, err := os.Stat(path)
		return err == nil && info.Mode().IsRegular()
	}
	for _, folder := range folders {
		if folder != "" && there(filepath.Join(folder, name)) {
			return true
		}
	}
	for path := range bytes.SplitSeq(cache, []byte{0}) {
		if p := string(path); strings.HasSuffix(p, "/"+name) && there(p) {
			return true
		}
	}
	return false
}
