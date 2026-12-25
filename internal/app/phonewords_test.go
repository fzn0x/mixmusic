package app

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestPhoneWords gives the phone's page each word it asks for, with the room it
// fills in left in it (#1617).
func TestPhoneWords(t *testing.T) {
	js, err := os.ReadFile("../phoneremote/page/app.js")
	if err != nil {
		t.Fatal(err)
	}
	words := phoneWords("Desk")
	asked := regexp.MustCompile(`\bw\('(\w+)'`).FindAllStringSubmatch(string(js), -1)
	if len(asked) < 20 {
		t.Fatalf("the page asks for %d words", len(asked))
	}
	keys := strings.Fields("previous next shuffle mute seek volume repeatOne repeatAll repeatOff " +
		"busy expired wrong refused canceled name songs videos albums artists playlists") // those of its tables
	for _, m := range asked {
		keys = append(keys, m[1])
	}
	for _, key := range keys {
		if words[key] == "" {
			t.Errorf("the page asks for %q, which has no word", key)
		}
	}
	filled := map[string]string{
		"moveUp": "Move {title} up", "moveDown": "Move {title} down", "remove": "Remove {title} from the queue",
		"playNext": "Play {title} next", "addToQueue": "Add {title} to the queue", "seekAt": "{at} of {total}",
		"moved": "{title} moved to place {place} of {total}",
	}
	for key, want := range filled {
		if words[key] != want {
			t.Errorf("%s is %q, not %q", key, words[key], want)
		}
	}
	for key, word := range words {
		if strings.Contains(word, "{") && filled[key] == "" {
			t.Errorf("%s has room the page doesn't fill: %q", key, word)
		}
	}
}
