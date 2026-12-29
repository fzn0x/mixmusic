// Package fonts holds the faces MixMusic draws its text in, and their
// licenses.
//
// The interface's face is Selawik, as the web interface's was, in
// TrueType, which MyGo reads: the WOFF2 files of the web interface
// unpacked. OFL.txt is their license. Mochi's round face, Quicksand, which
// no system has, comes along in its static weights, as MyGo reads no
// variable font; quicksand-OFL.txt is theirs. Roboto Flex, the Material
// themes' face, comes as static instances of its variable font, at the
// weights of Material's type scale, and Archivo SemiCondensed ExtraBold
// sets the Walnut themes' headings; robotoflex-OFL.txt and archivo-OFL.txt
// are their licenses. Inter Display Bold, Inter's cut for large text, sets
// the Glass style of the full-screen lyrics: its Latin, Greek and Cyrillic
// letters, from Inter 4.1, under interdisplay-OFL.txt.
package fonts

import "embed"

// Licenses are the faces' licenses.
//
//go:embed *.txt
var Licenses embed.FS

// The faces, each in a variable of its own: these are the program's own
// bytes, which MyGo reads where they are. Read from an embed.FS, each would
// be a copy, over a megabyte in all for as long as MixMusic runs (#1705).
// Nothing may write in them.
var (
	//go:embed selawkl.ttf
	SelawikLight []byte
	//go:embed selawk.ttf
	SelawikRegular []byte
	//go:embed selawksb.ttf
	SelawikSemibold []byte
	//go:embed selawkb.ttf
	SelawikBold []byte
	//go:embed selawksl.ttf
	SelawikSemilight []byte
	//go:embed quicksand-light.ttf
	QuicksandLight []byte
	//go:embed quicksand-regular.ttf
	QuicksandRegular []byte
	//go:embed quicksand-bold.ttf
	QuicksandBold []byte
	//go:embed robotoflex-regular.ttf
	RobotoFlexRegular []byte
	//go:embed robotoflex-medium.ttf
	RobotoFlexMedium []byte
	//go:embed robotoflex-bold.ttf
	RobotoFlexBold []byte
	//go:embed archivo-semicondensed-extrabold.ttf
	ArchivoExtraBold []byte
	//go:embed interdisplay-bold.ttf
	InterDisplayBold []byte
)
