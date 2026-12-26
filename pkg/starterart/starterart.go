// Package starterart cuts the pictures of the starter's front page out of the
// player's own installs: the golden frame of the first game's menu, the logo of
// each game and the parchment both show their documents on. Nothing of them is kept: a cut is made of the pixels the
// install holds, by their colour, each time the starter runs. The glow behind
// them, the starter's own letters and its own parchment are drawn here from numbers and hold no
// picture of a game.
package starterart

import (
	"fmt"
	"image"

	"againrom/pkg/formats/bmp"
)

// Source reads an entry of an install by its address: the archive's name
// without its extension, then the path inside it.
type Source interface {
	ReadFile(name string) ([]byte, error)
}

// logo is a picture that may hold a game's title: the part of it that holds the
// title, clear of the marks of the firms, what tells its ground from another
// release's, nil when nothing must, and the cut by its colours.
type logo struct {
	picture string
	title   image.Rectangle
	ground  func(*image.RGBA) bool
	cut     func(*image.RGBA) *image.RGBA
}

// Title lists the pictures a game's releases hold its title in. The first one
// an install has is its own: the English release of the first game holds the
// Russian picture too.
type Title []logo

var (
	First = Title{
		{"main/graphics/allods.bmp", image.Rect(70, 5, 560, 385), nil, stoneLogo},
		{"graphics/interface/logo/allods.bmp", image.Rect(30, 85, 610, 315), nil, goldLogo},
	}
	Second = Title{
		{"main/graphics/logo/allods.bmp", image.Rect(5, 5, 635, 191), misty, steelLogo},
		{"main/graphics/logo/allods.bmp", image.Rect(35, 100, 615, 325), nil, blueLogo},
	}
)

const (
	menuPicture  = "main/graphics/mainmenu/menu_.bmp"
	menuPlates   = "main/graphics/mainmenu/menumask.bmp"
	paperPicture = "graphics/interface/docs/sheet.bmp"
)

// PageW and PageH are the size of the menu picture, and so of the page.
const (
	PageW = 640
	PageH = 480
)

// ReadLogo is the title the install src holds, on a clear background.
func ReadLogo(src Source, title Title) (*image.RGBA, error) {
	var missed error
	for _, l := range title {
		pic, err := read(src, l.picture)
		if err != nil {
			missed = err
			continue
		}
		if !l.title.In(pic.Rect) {
			missed = fmt.Errorf("%s: a picture of %v holds no title at %v", l.picture, pic.Rect.Size(), l.title)
			continue
		}
		if l.ground != nil && !l.ground(pic) {
			continue
		}
		part := image.NewRGBA(image.Rectangle{Max: l.title.Size()})
		for y := range part.Rect.Dy() {
			copy(part.Pix[y*part.Stride:][:part.Stride], pic.Pix[pic.PixOffset(l.title.Min.X, l.title.Min.Y+y):])
		}
		return shown(l.picture, l.cut(part), leastLogo)
	}
	return nil, missed
}

// ReadSheet is the parchment of the documents, which both games hold, with its
// red seal, PageW wide and PageH high and clear outside.
func ReadSheet(src Source) (*image.RGBA, error) {
	pic, err := read(src, paperPicture)
	if err != nil {
		return nil, err
	}
	if pic.Rect.Size() != image.Pt(PageW, PageH) {
		return nil, fmt.Errorf("%s: %v is not the size of the page", paperPicture, pic.Rect.Size())
	}
	sheet, err := shown(paperPicture, parchment(pic), leastFrame)
	if err != nil {
		return nil, err
	}
	// Dark ink must be readable on it.
	light, n := 0, 0
	for y := writing.Min.Y; y < writing.Max.Y; y += 4 {
		for x := writing.Min.X; x < writing.Max.X; x += 4 {
			c := sheet.RGBAAt(x, y)
			light, n = light+int(max(c.R, c.G, c.B)), n+1
		}
	}
	if light/n < leastLight {
		return nil, fmt.Errorf("%s: too dark to write on", paperPicture)
	}
	return sheet, nil
}

// writing is where the pages of the starter put their lines, leastLight how
// light the paper is there at least.
var writing = image.Rect(80, 60, 560, 420)

const leastLight = 90

// ReadFrame is the golden frame of the first game's menu, PageW wide and PageH
// high, clear inside and outside.
func ReadFrame(src Source) (*image.RGBA, error) {
	pic, err := read(src, menuPicture)
	if err != nil {
		return nil, err
	}
	if pic.Rect.Size() != image.Pt(PageW, PageH) {
		return nil, fmt.Errorf("%s: %v is not the size of the menu", menuPicture, pic.Rect.Size())
	}
	data, err := src.ReadFile(menuPlates)
	if err != nil {
		return nil, err
	}
	plates, err := bmp.DecodePaletted(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", menuPlates, err)
	}
	return shown(menuPicture, frameOf(pic, plates), leastFrame)
}

func read(src Source, name string) (*image.RGBA, error) {
	data, err := src.ReadFile(name)
	if err != nil {
		return nil, err
	}
	pic, err := bmp.DecodeRGBA(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return pic, nil
}

// The least size a logo and a frame have. A damaged picture gives a scrap.
var (
	leastLogo  = image.Pt(100, 24)
	leastFrame = image.Pt(560, 400)
)

func shown(name string, cut *image.RGBA, least image.Point) (*image.RGBA, error) {
	if cut == nil || cut.Rect.Dx() < least.X || cut.Rect.Dy() < least.Y {
		return nil, fmt.Errorf("%s: nothing stands out of the background", name)
	}
	return cut, nil
}
