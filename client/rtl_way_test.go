package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// directionReads are the files that may read the window's direction
// themselves, and why: each reads it in a handler or a drawing, which MyGo
// follows in no binding. Everything else reads it by lineWay.
var directionReads = map[string]string{
	"abloop.go":     "handleAt runs in the seek bar's pointer handler",
	"wavy.go":       "the wave reads it in its Draw",
	"windowedge.go": "toRight runs in the strip's drag handler",
}

// TestDirectionReadOnceByLineWay keeps the reads of the window's direction
// to lineWay: a binding or an island that follows it is made again without
// end, as MyGo tells all that read it of each element given a direction of
// its own (egoist/mygo#4388), which froze the phone's sheet and the seek
// bar's row.
func TestDirectionReadOnceByLineWay(t *testing.T) {
	call := regexp.MustCompile(`\.Direction\(\)`)
	value := regexp.MustCompile(`(\(\)|\bc|\bctx)\.Direction\)`)
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(b), "\n") {
			if code, _, _ := strings.Cut(line, "//"); call.MatchString(code) || value.MatchString(code) {
				if _, ok := directionReads[f]; ok || (f == "rtl.go" && strings.Contains(code, "func lineWay()")) {
					continue
				}
				t.Errorf("%s:%d reads the window's direction itself: read it by lineWay(), or, in a handler or a drawing, add the file to directionReads", f, i+1)
			}
		}
	}
	// lineWay reads it, once.
	if b, err := os.ReadFile("rtl.go"); err != nil || !strings.Contains(string(b), "ui.Untrack(ui.Current().Direction)") {
		t.Errorf("lineWay no longer reads the direction untracked: %v", err)
	}
}
