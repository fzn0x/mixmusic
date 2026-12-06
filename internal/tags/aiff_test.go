package tags

import "testing"

// aiffChunk is a chunk of an AIFF file, padded to an even size.
func aiffChunk(id string, body []byte) []byte {
	c := cat([]byte(id), be32(len(body)), body)
	if len(body)%2 != 0 {
		c = append(c, 0)
	}
	return c
}

// TestAIFF reads an AIFF file's NAME and AUTH chunks, and its ID3 chunk,
// which comes first though it follows them, and an AIFF-C file's.
func TestAIFF(t *testing.T) {
	v2 := id3(3, 0, cat(frame3("TALB", 0, append([]byte{0}, "Outdoors"...)), frame3("TIT2", 0, append([]byte{0}, "From the tag"...))))
	for _, kind := range []string{"AIFF", "AIFC"} {
		body := cat([]byte(kind), aiffChunk("COMM", make([]byte, 18)), aiffChunk("NAME", []byte("Field Recording")),
			aiffChunk("AUTH", []byte("Orin Vale\x00")), aiffChunk("ANNO", []byte("a note")), aiffChunk("SSND", make([]byte, 9)),
			aiffChunk("ID3 ", v2))
		check(t, read(t, cat([]byte("FORM"), be32(len(body)), body)), Tags{
			Title: "From the tag", Artists: []string{"Orin Vale"}, Album: "Outdoors",
		})
	}
	// Without the tag, the NAME, in ISO-8859-1.
	body := cat([]byte("AIFF"), aiffChunk("NAME", []byte("Caf\xe9")), aiffChunk("SSND", make([]byte, 8)))
	check(t, read(t, cat([]byte("FORM"), be32(len(body)), body)), Tags{Title: "Café"})
}
