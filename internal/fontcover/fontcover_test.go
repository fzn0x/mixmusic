package fontcover

import (
	"slices"
	"sync"
	"testing"
	"time"
)

func TestFindTellsTheScriptsOfAText(t *testing.T) {
	for text, want := range map[string][]Script{
		"Hello, wörld ñ Привет Ελλάδα": nil,
		"夜に駆ける":     {Han, Kana},
		"한국어 Title": {Hangul},
		"สวัสดี नमस्ते বাংলা": {Thai, Devanagari, Bengali},
		"שלום مرحبا አማርኛ":     {Hebrew, Arabic, Ethiopic},
		"party \U0001F389":    {Emoji},
		"":                    nil,
	} {
		if got := Find(text); !slices.Equal(got, want) {
			t.Errorf("Find(%q) = %v, not %v", text, got, want)
		}
	}
}

func TestScriptsBelongToTheGroupOfTheirFont(t *testing.T) {
	for _, s := range []Script{Han, Kana, Hangul} {
		if s.Group() != CJK {
			t.Errorf("script %d is in group %d, not CJK", s, s.Group())
		}
	}
	seen := map[Group]bool{}
	for s := Han; s < scripts; s++ {
		g := s.Group()
		if g == NoGroup {
			t.Errorf("script %d has no group", s)
		}
		seen[g] = true
	}
	if len(seen) != int(groups)-1 {
		t.Errorf("the scripts reach %d groups, not %d", len(seen), groups-1)
	}
}

func TestDistroOf(t *testing.T) {
	for file, want := range map[string]Distro{
		"NAME=\"Ubuntu\"\nID=ubuntu\nID_LIKE=debian\n": Debian,
		"ID=linuxmint\nID_LIKE=\"ubuntu debian\"\n":    Debian,
		"ID=fedora\n": Fedora,
		"ID=\"rocky\"\nID_LIKE=\"rhel centos fedora\"\n": Fedora,
		"ID=arch\n":                      Arch,
		"ID=endeavouros\nID_LIKE=arch\n": Arch,
		"ID=\"opensuse-tumbleweed\"\nID_LIKE=\"opensuse suse\"\n": OpenSUSE,
		"ID=\"sles\"\nID_LIKE=\"suse opensuse\"\n":                OpenSUSE,
		"ID=nixos\n": OtherDistro,
		"":           OtherDistro,
		"PRETTY_NAME=\"Debian GNU/Linux\"\nVERSION_ID=\"12\"\nID=alpine\n": OtherDistro,
	} {
		if got := DistroOf(file); got != want {
			t.Errorf("DistroOf(%q) = %d, not %d", file, got, want)
		}
	}
}

func TestPackageNamesTheFontOfEveryGroupOnEveryDistro(t *testing.T) {
	if got := Package(Debian, CJK); got != "fonts-noto-cjk" {
		t.Errorf("Debian's CJK package is %q", got)
	}
	if got := Package(Fedora, CJK); got != "google-noto-sans-cjk-vf-fonts" {
		t.Errorf("Fedora's CJK package is %q", got)
	}
	if got := Package(Arch, CJK); got != "noto-fonts-cjk" {
		t.Errorf("Arch's CJK package is %q", got)
	}
	for _, d := range []Distro{Debian, Fedora, Arch, OpenSUSE} {
		for g := CJK; g < groups; g++ {
			if Package(d, g) == "" {
				t.Errorf("distro %d has no package for group %d", d, g)
			}
		}
	}
	if Package(OtherDistro, CJK) != "" || Package(Debian, NoGroup) != "" {
		t.Error("a package is named for no distribution or no group")
	}
}

// watchOf is a Watch whose computer has fonts for the scripts of have only,
// and counts its questions.
func watchOf(have map[Script]bool, asks *int, mu *sync.Mutex) *Watch {
	return &Watch{covers: func(s Script) (bool, bool) {
		mu.Lock()
		*asks++
		mu.Unlock()
		return have[s], true
	}}
}

func settle(w *Watch, want int) []Group {
	var got []Group
	for i := 0; i < 200 && len(got) < want; i++ {
		got = append(got, w.Take()...)
		time.Sleep(5 * time.Millisecond)
	}
	return got
}

func TestWatchAsksOnceForEachScriptAndTellsOnceForEachGroup(t *testing.T) {
	var asks int
	var mu sync.Mutex
	w := watchOf(map[Script]bool{Thai: true}, &asks, &mu)
	for i := 0; i < 50; i++ {
		w.See("夜に駆ける")
		w.See("สวัสดี")
		w.See("plain")
	}
	got := settle(w, 1)
	if !slices.Equal(got, []Group{CJK}) {
		t.Errorf("missing groups are %v, not CJK alone", got)
	}
	time.Sleep(30 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if asks != 3 {
		t.Errorf("fontconfig was asked %d times, not once for each of Han, Kana and Thai", asks)
	}
	if again := w.Take(); len(again) != 0 {
		t.Errorf("the group came again: %v", again)
	}
}

func TestWatchSaysNothingWhereTheComputerCannotTell(t *testing.T) {
	w := &Watch{covers: func(Script) (bool, bool) { return false, false }}
	w.See("夜に駆ける")
	time.Sleep(30 * time.Millisecond)
	if got := w.Take(); len(got) != 0 {
		t.Errorf("a computer that can't tell says %v", got)
	}
	var none *Watch
	none.See("夜")
	if none.Take() != nil {
		t.Error("a nil Watch took")
	}
}

func TestWatchWakesTheInterface(t *testing.T) {
	woke := make(chan struct{}, 1)
	w := &Watch{covers: func(Script) (bool, bool) { return false, true }, wake: func() { woke <- struct{}{} }}
	w.See("עברית")
	select {
	case <-woke:
	case <-time.After(2 * time.Second):
		t.Fatal("the answer did not wake the interface")
	}
}
