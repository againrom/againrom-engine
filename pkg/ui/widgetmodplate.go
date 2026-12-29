package ui

import (
	"image"
	"image/color"

	"againrom/pkg/render/text"
)

type ModPlateArt struct {
	Menu  *image.RGBA
	Style *RoomButtonStyle
}

type modPlate struct {
	menu  *image.RGBA
	font  *text.Font
	ink   plaqueInk
	rim   image.Rectangle
	faces map[int]*image.RGBA
}

func (a *App) plateArt(art ModPlateArt) *modPlate {
	menu := art.Menu
	if menu == nil {
		return nil
	}
	d := a.flow.modUI.dynamic
	font := art.Style.font(a.flow.menuFont)
	ink := art.Style.plaqueInk(plaqueCommandInk)
	if p := d.plate; p != nil && p.menu == menu && p.font == font && p.ink == ink {
		return p
	}
	box := shopButtonRects[1].Sub(shopButtonRegion.Min).Add(menu.Rect.Min)
	if box.Intersect(menu.Rect) != box {
		return nil
	}
	p := &modPlate{menu: menu, font: font, ink: ink, rim: plateRim(menu, box), faces: map[int]*image.RGBA{}}
	d.plate = p
	return p
}

func (a *App) modPlate(style string) *modPlate {
	if style != "plate" {
		return nil
	}
	f := a.flow
	if f.screen == ScreenMenu || f.screen == ScreenMod && f.modUI.back == ScreenMenu {
		return nil
	}
	if host, ok := f.town.(modRoomHost); ok {
		return a.plateArt(host.ModPlate())
	}
	return nil
}

func plateLight(c color.RGBA) int {
	return int(c.R) + int(c.G) + int(c.B) + 3*(255-int(c.A))
}

// The darkest line near each edge, measured clear of the cut corners.
func plateRim(menu *image.RGBA, box image.Rectangle) image.Rectangle {
	edge := func(at, along, inward image.Point, span, inset int) image.Point {
		best, score := at, span*766
		for _, delta := range []int{0, -1, 1, -2, 2} {
			start := at.Add(inward.Mul(inset + delta))
			sum := 0
			for i := span / 4; i < 3*span/4; i++ {
				p := start.Add(along.Mul(i))
				sum += plateLight(menu.RGBAAt(p.X, p.Y))
			}
			if sum < score {
				best, score = start, sum
			}
		}
		return best
	}
	x, y := image.Pt(1, 0), image.Pt(0, 1)
	last := box.Max.Sub(image.Pt(1, 1))
	return image.Rect(edge(box.Min, y, x, box.Dy(), 7).X, edge(box.Min, x, y, box.Dx(), 4).Y,
		edge(last, y.Mul(-1), x.Mul(-1), box.Dy(), 7).X+1, edge(last, x.Mul(-1), y.Mul(-1), box.Dx(), 4).Y+1)
}

func (p *modPlate) picture(width int) *image.RGBA {
	if pic := p.faces[width]; pic != nil {
		return pic
	}
	r := p.rim
	pic := image.NewRGBA(image.Rect(0, 0, width, r.Dy()))
	at := p.menu.Rect.Min.Sub(r.Min)
	left, right := pic.Rect, pic.Rect
	left.Max.X = width / 2
	right.Min.X = left.Max.X
	drawPicture(pic, p.menu, at, left, pictureSrc)
	drawPicture(pic, p.menu, at.Add(image.Pt(width-r.Dx(), 0)), right, pictureSrc)
	for _, dy := range []int{1, -1} {
		y0 := (1 - dy) / 2 * (r.Dy() - 1)
		for _, dx := range []int{1, -1} {
			x0 := (1 - dx) / 2 * (width - 1)
			for i := 0; i < min(10, width/2); i++ {
				y := y0 + dy*i
				stop, low := 0, 766
				for j := 0; j < min(12, width/2); j++ {
					c := plateLight(pic.RGBAAt(x0+dx*j, y))
					if c < low {
						stop, low = j, c
					}
				}
				if stop == 0 {
					break
				}
				for j := 0; j < stop; j++ {
					pic.SetRGBA(x0+dx*j, y, color.RGBA{})
				}
			}
		}
	}
	p.faces[width] = pic
	return pic
}

func (p *modPlate) size(a *App, caption string) image.Point {
	w := a.modMeasure(caption)
	if p.font != nil {
		w, _ = p.font.Measure(a.flow.menuText(caption))
	}
	return image.Pt(min(p.rim.Dx(), max(80, w+16)), p.rim.Dy())
}

func (a *App) modPush(style, label, line string, rect image.Rectangle) (pushButton, string) {
	f := a.flow
	p := a.modPlate(style)
	if p != nil {
		size := image.Pt(min(rect.Dx(), p.rim.Dx()), p.rim.Dy())
		rect.Min = rect.Min.Add(rect.Size().Sub(size).Div(2))
		rect.Max = rect.Min.Add(size)
	}
	hint := ""
	fit := func(s string) string {
		full := f.menuText(s)
		width := max(1, rect.Dx()-16)
		var shown string
		if p != nil && p.font != nil {
			shown = menuFit(p.font).Fit(full, width)
		} else {
			shown = f.menuText(a.fitModText(s, width))
		}
		if shown != full {
			hint = captionHint(full, hint)
		}
		return shown
	}
	b := pushButton{Rect: rect, Literal: true, Label: fit(label)}
	lines := []string{b.Label}
	if line != "" {
		second := fit(line)
		lines = append(lines, second)
		b.Label += "\n" + second
	}
	switch {
	case p != nil:
		b.Face = &plaqueFace{Over: true, Middle: true, Ink: p.ink, Sink: plaqueSink, Font: p.font,
			Captions: panelCaptions(rect, lines, false, image.Point{}, image.Point{})}
		b.Face.Pictures[plaqueRest] = p.picture(rect.Dx())
	case style != "" && style != "frame":
		b.Plate = editShade
	}
	return b, hint
}
