package app

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/tools"
	"github.com/fzn0x/mixmusic/locales"
)

// TestRemoteErrorsNameTheDevice has remote control's errors of the device
// it runs on say this device on a phone, a tablet or a TV, which pair with
// computers too, and this computer on a computer (#1418).
func TestRemoteErrorsNameTheDevice(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, tc := range []struct {
		phone                            bool
		busy, read, keep, nothing, wrong string
	}{
		{false, locales.RemoteErrorKeyBusy(), locales.RemoteErrorKeyRead("x"), locales.RemoteErrorKeyKeep("x"), locales.RemoteErrorNothingPlays(), "device"},
		{true, locales.RemoteErrorKeyBusyDevice(), locales.RemoteErrorKeyReadDevice("x"), locales.RemoteErrorKeyKeepDevice("x"), locales.RemoteErrorNothingPlaysDevice(), "computer"},
	} {
		onPhone = tc.phone
		for name, got := range map[string][2]string{
			"room busy":    {RoomErrorText(errKeyBusy), tc.busy},
			"remote busy":  {RemoteErrorText(errKeyBusy), tc.busy},
			"read":         {remoteKeyReadWords("x"), tc.read},
			"keep":         {remoteKeyKeepWords("x"), tc.keep},
			"nothing":      {RemoteErrorText(errNothingPlays), tc.nothing},
			"nothing room": {RoomErrorText(errNothingPlays), tc.nothing},
		} {
			if got[0] != got[1] {
				t.Errorf("phone %v, %s: %q, want %q", tc.phone, name, got[0], got[1])
			}
			if strings.Contains(got[0], tc.wrong) {
				t.Errorf("phone %v, %s names a %s: %q", tc.phone, name, tc.wrong, got[0])
			}
		}
	}
}

// TestReportNotesOnAPhone has the report of a problem tell a phone, a
// tablet or a TV to save the log and memory.log from Settings › About,
// which have no folder to open, and a computer where the folder is
// (#1418).
func TestReportNotesOnAPhone(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	dir := t.TempDir()
	file, err := store.Open(filepath.Join(dir, "settings.json"), settings.Default())
	if err != nil {
		t.Fatal(err)
	}
	logs := filepath.Join(dir, "logs")
	if err := os.MkdirAll(logs, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(logs, "memory.log"), []byte("Recording\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// The profile recording saved past 1 GB: a computer's report names it,
	// a phone's can't, as it stays on the device.
	profile := filepath.Join(logs, "heap-20261219-120000.pprof")
	if err := os.WriteFile(profile, []byte("pprof"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := &App{opts: Options{Version: "9.9.9", LogsDir: logs}, settings: file, tools: tools.New(filepath.Join(dir, "bin"))}
	t.Setenv("PATH", "")
	for _, tc := range []struct {
		phone       bool
		want, wrong []string
	}{
		{false, []string{"the folder Settings › About opens", "in the same folder", "heap-20261219-120000.pprof"}, []string{"save the log"}},
		{true, []string{"Settings › About › save the log", "Recording memory use left memory.log on this device", "Memory use › save the memory log"}, []string{"folder", "heap-", ".pprof"}},
	} {
		onPhone = tc.phone
		u, err := url.Parse((&System{a}).ReportURL(context.Background()))
		if err != nil {
			t.Fatal(err)
		}
		more := u.Query().Get("more")
		for _, w := range tc.want {
			if !strings.Contains(more, w) {
				t.Errorf("phone %v: the report lacks %q:\n%s", tc.phone, w, more)
			}
		}
		for _, w := range tc.wrong {
			if strings.Contains(more, w) {
				t.Errorf("phone %v: the report says %q:\n%s", tc.phone, w, more)
			}
		}
	}
	// With only the profile left, a phone's report has no memory note.
	if err := os.Remove(filepath.Join(logs, "memory.log")); err != nil {
		t.Fatal(err)
	}
	onPhone = true
	if note := (&System{a}).memoryNote(); note != "" {
		t.Errorf("a phone with only a profile left notes %q", note)
	}
}

// TestRemoteKeyFailsOnAPhone reads and keeps a phone's remote control key
// in a credential store that refuses, and words the failure as of this
// device, through identity itself (#1418).
func TestRemoteKeyFailsOnAPhone(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	for _, tc := range []struct {
		name string
		fail func(k *fakeKeeper)
		want func(string) string
	}{
		{"read", func(k *fakeKeeper) { k.getErr = errRefused }, locales.RemoteErrorKeyReadDevice},
		{"keep", func(k *fakeKeeper) { k.setErr = errRefused }, locales.RemoteErrorKeyKeepDevice},
	} {
		a := newQuietApp(t, nil)
		k := newKeeper()
		tc.fail(k)
		a.remote.keys = &secretStore{key: remoteSecret, keep: k}
		_, err := a.identity(false)
		if err == nil {
			t.Fatalf("%s: the key was %sed", tc.name, tc.name)
		}
		if got, want := RemoteErrorText(err), tc.want(ErrorText(errRefused)); got != want {
			t.Errorf("%s: %q, want %q", tc.name, got, want)
		}
		if strings.Contains(RemoteErrorText(err), "computer") {
			t.Errorf("%s names a computer: %q", tc.name, RemoteErrorText(err))
		}
	}
}

// TestSaveMemoryLogMissing words a save of memory.log where no memory use
// was recorded, which a phone's Memory use offers while it isn't recording
// (#1418).
func TestSaveMemoryLogMissing(t *testing.T) {
	defer func(was func(string, string) (string, error)) { saveCopy = was }(saveCopy)
	saveCopy = func(path, _ string) (string, error) {
		t.Errorf("the picker opened for %s, which isn't there", path)
		return "", nil
	}
	s := &System{newQuietApp(t, func(o *Options) { o.LogsDir = t.TempDir() })}
	_, err := s.SaveLogCopy("memory.log")
	if !errors.Is(err, errNoMemoryLog) || ErrorText(err) != locales.MemoryNoLog() {
		t.Errorf("saving a memory.log that isn't there: %v, %q", err, ErrorText(err))
	}
}
