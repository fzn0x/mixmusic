package settings

// The shapes of the mini player (#608): a slim strip without the cover, the
// bar it always was, and a card led by the cover. The settings keep the
// shape it closed in.
const (
	MiniStrip = "strip"
	MiniBar   = "bar"
	MiniCard  = "card"
)

// MiniShapes are the shapes of the mini player, in the order they are
// offered.
var MiniShapes = []string{MiniStrip, MiniBar, MiniCard}

// cleanMiniShape is s, when it names a shape of the mini player, else
// MiniBar, which is the one it opens in at first.
func cleanMiniShape(s string) string {
	switch s {
	case MiniStrip, MiniBar, MiniCard:
		return s
	}
	return MiniBar
}
