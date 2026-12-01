package discord

import (
	"context"
	"encoding/json"
	"testing"
)

// TestSetActivityName sends Discord an activity's name in SET_ACTIVITY's
// payload, and leaves out "name" when Name is empty so Discord falls back
// to the application's own name.
func TestSetActivityName(t *testing.T) {
	c, f := newFake(t)
	a := Activity{
		Type:    Listening,
		Name:    "Let It Happen",
		Details: "Let It Happen",
		State:   "Tame Impala",
	}
	done := async(func() error { return c.SetActivity(context.Background(), a) })
	p := f.accept(t)
	p.handshake()
	cmd := p.command()
	if err := wait(t, done); err != nil {
		t.Fatal(err)
	}
	want := `{"type":2,"name":"Let It Happen","details":"Let It Happen","state":"Tame Impala"}`
	if got := string(cmd.Args.Activity); got != want {
		t.Errorf("activity = %s\nwant %s", got, want)
	}

	// Empty Name omits the field so Discord shows the application's name.
	a.Name = ""
	done = async(func() error { return c.SetActivity(context.Background(), a) })
	cmd = p.command()
	if err := wait(t, done); err != nil {
		t.Fatal(err)
	}
	var again map[string]json.RawMessage
	if err := json.Unmarshal(cmd.Args.Activity, &again); err != nil {
		t.Fatal(err)
	}
	if _, ok := again["name"]; ok {
		t.Errorf("name stayed when empty: %s", cmd.Args.Activity)
	}
}
