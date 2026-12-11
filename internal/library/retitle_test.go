package library

import "testing"

// TestRetitle renames the marks of an item of a service: its pin, its
// hiding, its folder and its tags, and none of another's.
func TestRetitle(t *testing.T) {
	l := open(t)
	mine := Mark{ID: "sp:p1", Kind: MarkPlaylist, Title: "Old", Account: "me"}
	other := Mark{ID: "sp:p2", Kind: MarkPlaylist, Title: "Other"}
	if err := l.SetPinned(mine, true); err != nil {
		t.Fatal(err)
	}
	if err := l.SetHidden(other, true); err != nil {
		t.Fatal(err)
	}
	if _, err := l.NewFolder("Road", mine); err != nil {
		t.Fatal(err)
	}
	tag, err := l.NewTag("Calm", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.ChangeTagged(tag.ID, []Mark{mine, other}, nil); err != nil {
		t.Fatal(err)
	}
	if err := l.Retitle("sp:p1", "New"); err != nil {
		t.Fatal(err)
	}
	if err := l.Retitle("sp:p2", ""); err != nil {
		t.Fatal(err)
	}
	if m := l.Pins()[0]; m.Title != "New" || m.Account != "me" {
		t.Errorf("the pin is %+v", m)
	}
	if m := l.Folders()[0].Items[0]; m.Title != "New" {
		t.Errorf("the folder holds %+v", m)
	}
	items := l.Tags()[0].Items
	if items[0].Title != "New" || items[1].Title != "Other" {
		t.Errorf("the tag holds %+v", items)
	}
	if m := l.Hidden()[0]; m.Title != "Other" {
		t.Errorf("the hidden one is %+v", m)
	}
}
