package library

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestLikeRecordsTheTime is #1249: a like records when it was made, as
// does an import's, and a library kept before the times were recorded still
// opens, its likes with none.
func TestLikeRecordsTheTime(t *testing.T) {
	l := open(t)
	at := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return at }
	if err := l.SetLiked(media.Track{ID: "a", Title: "A", Added: 5}, true); err != nil {
		t.Fatal(err)
	}
	if got := l.Liked()[0].Added; got != at.UnixMilli() {
		t.Errorf("a liked song's time is %d, want %d", got, at.UnixMilli())
	}
	at = at.Add(time.Hour)
	added, err := l.LikeAll([]media.Track{{ID: "b"}, {ID: "a"}, {ID: "c"}})
	if err != nil || len(added) != 2 {
		t.Fatalf("LikeAll = %v, %v", added, err)
	}
	for _, tr := range l.Liked() {
		want := at.UnixMilli()
		if tr.ID == "a" {
			want = at.Add(-time.Hour).UnixMilli()
		}
		if tr.Added != want {
			t.Errorf("%s: time %d, want %d", tr.ID, tr.Added, want)
		}
	}
}

// TestOldLibraryHasNoTimes loads a library file written before the times
// were recorded: the likes open, with the time 0 (unknown), and written
// again without a field for it.
func TestOldLibraryHasNoTimes(t *testing.T) {
	var d Data
	old := `{"liked":[{"id":"a","source":"youtube","title":"A","artists":null,"durationMs":1,"artwork":null}],"playlists":null,"history":null,"searches":null}`
	if err := json.Unmarshal([]byte(old), &d); err != nil {
		t.Fatal(err)
	}
	if len(d.Liked) != 1 || d.Liked[0].Added != 0 {
		t.Fatalf("liked = %+v", d.Liked)
	}
	b, _ := json.Marshal(d.Liked[0])
	if containsKey(b, "added") {
		t.Errorf("a track without a time writes %s", b)
	}
}

func containsKey(b []byte, key string) bool {
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	_, ok := m[key]
	return ok
}

// TestMergeKeepsTheEarlierTime: a song liked on both computers keeps the
// earlier time, a time beats none, and a song only the backup holds comes
// with its own.
func TestMergeKeepsTheEarlierTime(t *testing.T) {
	tr := func(id string, added int64) media.Track { return media.Track{ID: id, Title: id, Added: added} }
	here := Data{Liked: []media.Track{tr("a", 200), tr("b", 0), tr("c", 50)}}
	file := Data{Liked: []media.Track{tr("a", 100), tr("b", 70), tr("c", 0), tr("d", 30)}}
	got, added := MergeData(here, file)
	want := map[string]int64{"a": 100, "b": 70, "c": 50, "d": 30}
	if added.Liked != 1 || len(got.Liked) != 4 {
		t.Fatalf("added %d, liked %d", added.Liked, len(got.Liked))
	}
	for _, x := range got.Liked {
		if x.Added != want[x.ID] {
			t.Errorf("%s: time %d, want %d", x.ID, x.Added, want[x.ID])
		}
	}
	if here.Liked[0].Added != 200 {
		t.Error("the merge changed the library here's own list")
	}
}
