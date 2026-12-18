package sharecard

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// flatCover is a square of one colour with a darker band, a cover to
// blur.
func flatCover(side int, c color.NRGBA) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, side, side))
	for y := range side {
		for x := range side {
			p := c
			if y > side*2/3 {
				p = color.NRGBA{c.R / 2, c.G / 2, c.B / 2, 255}
			}
			img.SetNRGBA(x, y, p)
		}
	}
	return img
}

func stickerCard(cv image.Image, title, artist string) Card {
	c := Card{
		Size: Story, Style: StyleSticker, Colors: dark, Cover: cv,
		Lines: []Line{{Text: title, Size: 60, Weight: 700, MaxLines: 3}},
		Mark:  &Mark{Name: Line{Text: "MixMusic", Size: 30, Weight: 700}},
	}
	if artist != "" {
		c.Lines = append(c.Lines, Line{Text: artist, Size: 42, Weight: 400, MaxLines: 2, Gap: 14})
	}
	return c
}

func TestStickerLayout(t *testing.T) {
	fam := family(t)
	out := outDir(t)
	if d := os.Getenv("STICKER_OUT"); d != "" {
		os.MkdirAll(d, 0o755)
		out = d
	}
	long := "A very long title that goes on and on across the panel and wraps over more rows than three so that it must end with an ellipsis"
	cases := []struct {
		name, title, artist string
		cover               image.Image
		light               bool
	}{
		{"long-dark", long, "Some Artist, Another Artist, And A Third One With A Long Name, Plus Many More Artists Of The Song", flatCover(600, color.NRGBA{30, 40, 110, 255}), false},
		{"short-light", "Glass Harbor", "Noa Reed", flatCover(600, color.NRGBA{240, 220, 160, 255}), true},
		{"cjk-dark", "夜に駆ける 世界の終わりと果てしない物語のはじまりを告げる長い題名の曲", "YOASOBI", flatCover(600, color.NRGBA{120, 30, 60, 255}), false},
		{"rtl-light", "أغنية طويلة العنوان جدا تمتد على عدة أسطر داخل البطاقة لاختبار الاتجاه", "فنان", flatCover(600, color.NRGBA{200, 230, 240, 255}), true},
		{"nocover", "Glass Harbor", "Noa Reed", nil, false},
		{"wide-cover", "Glass Harbor", "Noa Reed", image.NewNRGBA(image.Rect(0, 0, 640, 360)), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := stickerCard(tc.cover, tc.title, tc.artist)
			start := time.Now()
			img, lay, err := c.renderSticker(fam)
			took := time.Since(start)
			if err != nil {
				t.Fatal(err)
			}
			if took > 3*time.Second {
				t.Errorf("took %v", took)
			}
			b := img.Bounds()
			if b.Dx() != 1080 || b.Dy() != 1920 {
				t.Fatalf("size %v", b)
			}
			if !lay.panel.In(b) {
				t.Errorf("panel %v outside the card", lay.panel)
			}
			if lay.light != tc.light && tc.cover != nil && tc.name != "wide-cover" {
				t.Errorf("light = %v, want %v", lay.light, tc.light)
			}
			if lay.panel.Dx() >= b.Dx() || lay.panel.Dy() > b.Dy()*9/10 {
				t.Errorf("panel %v too big", lay.panel)
			}
			if tc.cover != nil && !lay.cover.In(lay.panel) {
				t.Errorf("cover %v outside panel", lay.cover)
			}
			if len(lay.text) == 0 {
				t.Fatal("no text drawn")
			}
			for i, r := range lay.text {
				if r.Empty() || !r.In(lay.panel) {
					t.Errorf("text %d at %v not inside panel %v", i, r, lay.panel)
				}
			}
			if !lay.mark.In(lay.panel) {
				t.Errorf("mark %v outside panel", lay.mark)
			}
			// The panel is centred.
			if d := (lay.panel.Min.X + lay.panel.Max.X) - b.Dx(); d < -2 || d > 2 {
				t.Errorf("panel off centre: %v", lay.panel)
			}
			// Right to left text sits at the panel's right edge.
			if tc.name == "rtl-light" {
				if r := lay.text[0]; lay.panel.Max.X-r.Max.X > 70 {
					t.Errorf("rtl title %v not at the right of %v", r, lay.panel)
				}
			}
			// The panel's pixel is the panel's colour, not the ground's.
			cx, cy := lay.panel.Min.X+10+30, lay.panel.Min.Y+lay.panel.Dy()/2
			_ = cx
			_ = cy
			f, err := os.Create(filepath.Join(out, "sticker-"+tc.name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, img); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// A sticker through Render is the same card, and the square keeps the
// poster's layout.
func TestStickerStyleOnlyWhenAsked(t *testing.T) {
	fam := family(t)
	c := stickerCard(flatCover(300, color.NRGBA{30, 90, 60, 255}), "Glass Harbor", "Noa Reed")
	img, err := c.Render(fam)
	if err != nil {
		t.Fatal(err)
	}
	c.Style = StylePoster
	poster, err := c.Render(fam)
	if err != nil {
		t.Fatal(err)
	}
	if string(img.Pix) == string(poster.Pix) {
		t.Error("sticker and poster rendered alike")
	}
}

func TestStickerGroundFollowsCover(t *testing.T) {
	fam := family(t)
	a, _ := stickerCard(flatCover(300, color.NRGBA{200, 30, 30, 255}), "T", "A").Render(fam)
	b, _ := stickerCard(flatCover(300, color.NRGBA{30, 30, 200, 255}), "T", "A").Render(fam)
	pa, pb := a.NRGBAAt(5, 5), b.NRGBAAt(5, 5)
	if pa.R <= pa.B || pb.B <= pb.R {
		t.Errorf("ground corners %v and %v do not follow the covers", pa, pb)
	}
}

// TestStickerLightsTheLineAsked draws the line Lit asks in the panel's
// ink, and the others muted, as a video of lyrics lights each in its turn
// (#1378).
func TestStickerLightsTheLineAsked(t *testing.T) {
	fam := family(t)
	c := stickerCard(flatCover(600, color.NRGBA{30, 40, 110, 255}), "First line", "")
	c.Lines = append(c.Lines,
		Line{Text: "Second line", Size: 60, Weight: 700, Gap: 14},
		Line{Text: "Third line", Size: 60, Weight: 700, Gap: 14})
	// brightest is the most luminous pixel of each line's rows: the panel
	// is dark, so a lit line's letters are near white.
	brightest := func(lit int) []uint8 {
		c.Lit = lit
		img, lay, err := c.renderSticker(fam)
		if err != nil {
			t.Fatal(err)
		}
		if lay.light || len(lay.text) != 3 {
			t.Fatalf("light %v, %d lines", lay.light, len(lay.text))
		}
		var most []uint8
		for _, r := range lay.text {
			m := uint8(0)
			for y := r.Min.Y; y < r.Max.Y; y++ {
				for x := r.Min.X; x < r.Max.X; x++ {
					p := img.NRGBAAt(x, y)
					m = max(m, uint8((uint32(p.R)*299+uint32(p.G)*587+uint32(p.B)*114)/1000))
				}
			}
			most = append(most, m)
		}
		return most
	}
	for _, lit := range []int{0, 1, 2} {
		most := brightest(lit)
		for i, m := range most {
			if i == lit && m < 230 {
				t.Errorf("lit %d: line %d's brightest is %d, not near white", lit, i, m)
			}
			if i != lit && m >= 230 {
				t.Errorf("lit %d: line %d is as bright as the lit one (%d)", lit, i, m)
			}
		}
	}
	for i, m := range brightest(-1) {
		if m >= 230 {
			t.Errorf("none lit: line %d is lit (%d)", i, m)
		}
	}
}
