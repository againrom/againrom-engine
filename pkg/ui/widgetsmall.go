package ui

import (
	"image"
	"image/color"
	"image/draw"

	"againrom/pkg/modui"
)

// smallGround is the ground of the tile inside its frame, where a picture on
// the tile lies.
var smallGround = image.Rect(3, 3, 29, 29)

// smallHover lightens a small button under the pointer; the page's disabled
// shade darkens one that cannot be pressed.
var smallHover = color.RGBA{36, 36, 28, 0}

// SmallButtonTile is the blank framed tile of a small button: the first cell of
// the command panel's empty body without the lines between the cells.
func SmallButtonTile(art *CommandPanelArt) *image.RGBA {
	if art == nil || art.Disabled == nil {
		return nil
	}
	b := art.Disabled.Bounds()
	cell := commandCellRects(b)[0]
	cell.Max = cell.Min.Add(image.Pt(modui.ButtonSide, modui.ButtonSide))
	if cell.Intersect(b) != cell {
		return nil
	}
	tile := image.NewRGBA(image.Rect(0, 0, modui.ButtonSide, modui.ButtonSide))
	draw.Draw(tile, tile.Rect, art.Disabled, cell.Min, draw.Src)
	return tile
}

// smallKey names a drawn small button: the same picture on the same tile.
type smallKey struct {
	tile, icon *image.RGBA
	item, held bool
}

// smallFace is the look of a small button that shows icon f in each state of a
// button. held draws it pressed in, with or without the pointer on it.
func (a *App) smallFace(f modui.Face, held bool) *plaqueFace {
	d := a.flow.modUI.dynamic
	key := smallKey{a.flow.gameOptions.Tile, f.Icon, f.Item, held}
	if face := d.small[key]; face != nil {
		return face
	}
	rest := smallPicture(key.tile, f)
	down := image.NewRGBA(rest.Rect)
	draw.Draw(down, down.Rect, rest, image.Point{}, draw.Src)
	draw.Draw(down, down.Rect.Inset(2), rest, image.Pt(1, 1), draw.Src)
	draw.Draw(down, down.Rect, image.NewUniform(color.RGBA{A: 0x50}), image.Point{}, draw.Over)
	off := image.NewRGBA(rest.Rect)
	draw.Draw(off, off.Rect, rest, image.Point{}, draw.Src)
	draw.Draw(off, off.Rect, image.NewUniform(gameMenuDisabled), image.Point{}, draw.Over)
	over := lightened(rest, smallHover)
	face := &plaqueFace{Over: true, Focus: spellbookSelected}
	face.Pictures = [plaqueStates]image.Image{plaqueRest: rest, plaqueHover: over, plaqueDown: down, plaqueDisabled: off}
	if held {
		face.Pictures[plaqueRest], face.Pictures[plaqueHover] = down, down
	}
	if d.small == nil || len(d.small) >= 128 {
		d.small = map[smallKey]*plaqueFace{}
	}
	d.small[key] = face
	return face
}

// smallPicture lays the icon of f on the tile. A picture made for a button is
// drawn at its size, and one with no transparent pixel hides the tile.
func smallPicture(tile *image.RGBA, f modui.Face) *image.RGBA {
	pic := image.NewRGBA(image.Rect(0, 0, modui.ButtonSide, modui.ButtonSide))
	if tile != nil {
		draw.Draw(pic, pic.Rect, tile, tile.Rect.Min, draw.Src)
	} else {
		drawPushButton(pic, nil, pushButton{Rect: pic.Rect, Plate: editShade})
	}
	switch {
	case f.Icon == nil:
	case !f.Item:
		draw.Draw(pic, pic.Rect, f.Icon, f.Icon.Rect.Min, draw.Over)
	default:
		if from := paintedBounds(f.Icon); !from.Empty() {
			shrinkOver(pic, smallGround, f.Icon, from)
		}
	}
	return pic
}

func lightened(src *image.RGBA, by color.RGBA) *image.RGBA {
	out := image.NewRGBA(src.Rect)
	for i := 0; i+3 < len(src.Pix); i += 4 {
		for n, add := range [3]uint8{by.R, by.G, by.B} {
			out.Pix[i+n] = uint8(min(int(src.Pix[i+n])+int(add), int(src.Pix[i+3])))
		}
		out.Pix[i+3] = src.Pix[i+3]
	}
	return out
}

// paintedBounds is the least rectangle that holds every painted pixel.
func paintedBounds(pic *image.RGBA) image.Rectangle {
	var out image.Rectangle
	for y := pic.Rect.Min.Y; y < pic.Rect.Max.Y; y++ {
		for x := pic.Rect.Min.X; x < pic.Rect.Max.X; x++ {
			if pic.RGBAAt(x, y).A != 0 {
				out = out.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return out
}

// shrinkOver draws part from of src in the middle of box, whole and at most at
// its own size. Each pixel is the average of those it covers.
func shrinkOver(dst *image.RGBA, box image.Rectangle, src *image.RGBA, from image.Rectangle) {
	w, h := from.Dx(), from.Dy()
	if w > box.Dx() || h > box.Dy() {
		if w*box.Dy() >= h*box.Dx() {
			w, h = box.Dx(), max(1, h*box.Dx()/w)
		} else {
			w, h = max(1, w*box.Dy()/h), box.Dy()
		}
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	// A pixel of src is w by h parts, one of out the sides of from.
	for y := range h {
		for x := range w {
			var sum [4]int
			for sy := y * from.Dy() / h; sy*h < (y+1)*from.Dy(); sy++ {
				rows := min((y+1)*from.Dy(), (sy+1)*h) - max(y*from.Dy(), sy*h)
				for sx := x * from.Dx() / w; sx*w < (x+1)*from.Dx(); sx++ {
					part := rows * (min((x+1)*from.Dx(), (sx+1)*w) - max(x*from.Dx(), sx*w))
					c := src.RGBAAt(from.Min.X+sx, from.Min.Y+sy)
					for n, v := range [4]uint8{c.R, c.G, c.B, c.A} {
						sum[n] += part * int(v)
					}
				}
			}
			all := from.Dx() * from.Dy()
			out.SetRGBA(x, y, color.RGBA{uint8((sum[0] + all/2) / all), uint8((sum[1] + all/2) / all), uint8((sum[2] + all/2) / all), uint8((sum[3] + all/2) / all)})
		}
	}
	at := box.Min.Add(box.Size().Sub(out.Rect.Size()).Div(2))
	draw.Draw(dst, out.Rect.Add(at), out, image.Point{}, draw.Over)
}

// smallButton is a button with an icon at one moment: how it is drawn at at,
// its hint, and what a press does, nil when it cannot be pressed.
type smallButton struct {
	push        pushButton
	label, hint string
	act         func()
}

// smallButton is small button r of a page or of the map. option answers the
// live setting it is bound to, waits says that its press waits for its step,
// and press runs its handler.
func (a *App) smallButton(r modui.Row, at image.Point, option func(modui.Row) LiveOption, waits bool, press func()) smallButton {
	f := a.flow
	state, act := r.Value, press
	if r.Setting != "" {
		o := option(modui.Row{Kind: "button", ID: r.Setting, Value: r.Value})
		state, waits, act = o.Value, o.Pending, nil
		if state < 0 || state >= len(r.Faces) {
			state = 0
		}
		if o.Set != nil {
			next := (state + 1) % len(r.Faces)
			act = func() { o.Set(next) }
		}
	}
	if r.Off != "" {
		act = nil
	}
	face := r.Faces[state]
	b := smallButton{act: act, label: f.menuText(face.Label)}
	b.push = pushButton{Rect: image.Rectangle{Min: at, Max: at.Add(image.Pt(modui.ButtonSide, modui.ButtonSide))},
		Face: a.smallFace(face, waits), Disabled: act == nil}
	name, hint := face.Label, face.Hint
	if waits {
		name = "... " + name
	}
	if hint == "" {
		hint = r.Hint
	}
	b.hint = offHint(captionHint(f.menuText(name), f.menuText(hint)), f.menuText(r.Off))
	return b
}

// offHint puts why a button cannot be pressed under its hint.
func offHint(hint, off string) string {
	if off == "" {
		return hint
	}
	return captionHint(hint, off)
}
