package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/png"

	"againrom/pkg/render/catmullrom"
)

// PictureCrop is a host's answer to a picture of another size than its kind
// takes: the picture, the size the kind needs, and the way to hand back the
// PNG cut from it. Its text is the refusal an editor without the crop window
// shows. Use sets the PNG the repeated action takes in the file's place; nil
// drops it.
type PictureCrop struct {
	Name    string
	Picture *image.RGBA
	Want    image.Point
	Refusal error
	Use     func(png []byte)
}

func (c *PictureCrop) Error() string { return c.Refusal.Error() }
func (c *PictureCrop) Unwrap() error { return c.Refusal }

// Fits reports that the window can cut Want's shape out of the picture: the
// picture holds at least the frame's smallest size.
func (c *PictureCrop) Fits() bool {
	u := cropUnit(c.Want)
	b := c.Picture.Bounds()
	return c.Want.X > 0 && c.Want.Y > 0 && b.Dx() >= u.X && b.Dy() >= u.Y
}

// cropUnit is the smallest frame of want's aspect in whole pixels: a frame is
// a whole multiple of it, so the aspect holds exactly at every size.
func cropUnit(want image.Point) image.Point {
	a, b := want.X, want.Y
	for b != 0 {
		a, b = b, a%b
	}
	if a <= 0 {
		return image.Pt(1, 1)
	}
	return image.Pt(want.X/a, want.Y/a)
}

const (
	cropViewSide   = 480 // the longest side the picture is shown at
	cropMostZoom   = 4   // the most a small picture is magnified
	cropGap        = 16  // between the picture and the preview
	cropHandle     = 9   // how near a corner a press takes it
	cropLeastSide  = 16  // the frame's shortest side, when the picture allows
	cropGrabMove   = 1
	cropGrabCorner = 2
)

// cropStart is the largest frame of the unit's shape the picture holds,
// centred.
func cropStart(pic image.Rectangle, unit image.Point) image.Rectangle {
	k := max(1, min(pic.Dx()/unit.X, pic.Dy()/unit.Y))
	w, h := k*unit.X, k*unit.Y
	x, y := pic.Min.X+(pic.Dx()-w)/2, pic.Min.Y+(pic.Dy()-h)/2
	return image.Rect(x, y, x+w, y+h)
}

// cropMove is frame moved by d and held inside pic.
func cropMove(frame, pic image.Rectangle, d image.Point) image.Rectangle {
	at := frame.Min.Add(d)
	at.X = max(pic.Min.X, min(at.X, pic.Max.X-frame.Dx()))
	at.Y = max(pic.Min.Y, min(at.Y, pic.Max.Y-frame.Dy()))
	return image.Rectangle{Min: at, Max: at.Add(frame.Size())}
}

// cropResize is frame with its corner (1 right, 2 bottom, in bits) taken to
// point to: the opposite corner stays, the frame stays a whole multiple of
// unit and inside pic.
func cropResize(frame, pic image.Rectangle, unit image.Point, corner int, to image.Point) image.Rectangle {
	sx, sy := -1, -1
	anchor := frame.Max
	roomX, roomY := frame.Max.X-pic.Min.X, frame.Max.Y-pic.Min.Y
	if corner&1 != 0 {
		sx, anchor.X, roomX = 1, frame.Min.X, pic.Max.X-frame.Min.X
	}
	if corner&2 != 0 {
		sy, anchor.Y, roomY = 1, frame.Min.Y, pic.Max.Y-frame.Min.Y
	}
	kx := ((to.X-anchor.X)*sx + unit.X/2) / unit.X
	ky := ((to.Y-anchor.Y)*sy + unit.Y/2) / unit.Y
	most := max(1, min(roomX/unit.X, roomY/unit.Y))
	least := min(most, max(1, (cropLeastSide+min(unit.X, unit.Y)-1)/min(unit.X, unit.Y)))
	k := max(least, min(most, max(kx, ky)))
	end := image.Pt(anchor.X+sx*k*unit.X, anchor.Y+sy*k*unit.Y)
	return image.Rectangle{Min: anchor, Max: end}.Canon()
}

// cropOutput is the frame of src scaled to exactly want.
func cropOutput(src *image.RGBA, frame image.Rectangle, want image.Point) *image.RGBA {
	part := image.NewRGBA(image.Rect(0, 0, frame.Dx(), frame.Dy()))
	draw.Draw(part, part.Bounds(), src, frame.Min, draw.Src)
	out := image.NewRGBA(image.Rect(0, 0, want.X, want.Y))
	catmullrom.Resample(out, part, float64(want.X)/float64(frame.Dx()), 0, 0)
	return out
}

// cropPNG is the frame of src scaled to exactly want, written as a PNG.
func cropPNG(src *image.RGBA, frame image.Rectangle, want image.Point) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, cropOutput(src, frame, want)); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// cropPrompt is what the crop window holds: the request, the action it
// repeats once saved, the picture shown whole, the frame in the picture's own
// pixels and the press that holds it.
type cropPrompt struct {
	req        *PictureCrop
	key, value string
	unit       image.Point
	scale      float64
	view       *image.RGBA
	frame      image.Rectangle
	grab       int
	corner     int
	off        image.Point
	sheet      *image.RGBA
	drawn      image.Rectangle
}

// askCrop opens the crop window for crop, the answer to action key's value.
func (e *MapEditor) askCrop(crop *PictureCrop, key, value string) {
	b := crop.Picture.Bounds()
	scale := min(float64(cropViewSide)/float64(b.Dx()), float64(cropViewSide)/float64(b.Dy()), cropMostZoom)
	view := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(b.Dx())*scale+0.5)), max(1, int(float64(b.Dy())*scale+0.5))))
	catmullrom.Resample(view, crop.Picture, scale, 0, 0)
	unit := cropUnit(crop.Want)
	p := &cropPrompt{req: crop, key: key, value: value, unit: unit, scale: scale, view: view, frame: cropStart(b, unit)}
	e.openPrompt(editorPrompt{kind: promptPictureCrop, crop: p})
}

// shown is the sheet the window draws: the picture, dimmed outside the frame,
// the frame with its corner handles, and beside it the crop at the size it
// is saved at. It is drawn again only when the frame moves.
func (p *cropPrompt) shown() *image.RGBA {
	if p.sheet != nil && p.drawn == p.frame {
		return p.sheet
	}
	vb := p.view.Bounds()
	size := image.Pt(vb.Dx()+cropGap+p.req.Want.X, max(vb.Dy(), p.req.Want.Y))
	sheet := image.NewRGBA(image.Rectangle{Max: size})
	draw.Draw(sheet, vb, p.view, image.Point{}, draw.Src)
	fr := p.viewFrame()
	dim := &image.Uniform{C: cropShadeInk}
	for _, r := range []image.Rectangle{
		image.Rect(0, 0, vb.Dx(), fr.Min.Y), image.Rect(0, fr.Max.Y, vb.Dx(), vb.Dy()),
		image.Rect(0, fr.Min.Y, fr.Min.X, fr.Max.Y), image.Rect(fr.Max.X, fr.Min.Y, vb.Dx(), fr.Max.Y),
	} {
		draw.Draw(sheet, r.Intersect(vb), dim, image.Point{}, draw.Over)
	}
	drawFrame(sheet, frameSpec{Kind: frameOutline, Rect: fr, Border: editorLight, Width: 2})
	gold := &image.Uniform{C: editorGold}
	for _, c := range []image.Point{fr.Min, {fr.Max.X, fr.Min.Y}, {fr.Min.X, fr.Max.Y}, fr.Max} {
		draw.Draw(sheet, image.Rect(c.X-4, c.Y-4, c.X+4, c.Y+4).Intersect(vb), gold, image.Point{}, draw.Src)
	}
	out := cropOutput(p.req.Picture, p.frame, p.req.Want)
	at := image.Pt(vb.Dx()+cropGap, 0)
	draw.Draw(sheet, out.Bounds().Add(at), out, image.Point{}, draw.Src)
	p.sheet, p.drawn = sheet, p.frame
	return sheet
}

// viewFrame is the frame in the shown picture's pixels.
func (p *cropPrompt) viewFrame() image.Rectangle {
	f, s := p.frame, p.scale
	return image.Rect(int(float64(f.Min.X)*s+0.5), int(float64(f.Min.Y)*s+0.5), int(float64(f.Max.X)*s+0.5), int(float64(f.Max.Y)*s+0.5))
}

// source is the point of the picture a point of the shown picture lies on.
func (p *cropPrompt) source(v image.Point) image.Point {
	return image.Pt(int(float64(v.X)/p.scale+0.5), int(float64(v.Y)/p.scale+0.5))
}

// press takes hold of the frame at v, a point of the shown picture: a corner
// sizes it, anywhere inside moves it.
func (p *cropPrompt) press(v image.Point) {
	p.grab = 0
	fr := p.viewFrame()
	best := cropHandle*cropHandle + 1
	for k := range 4 {
		c := image.Pt(fr.Min.X, fr.Min.Y)
		if k&1 != 0 {
			c.X = fr.Max.X
		}
		if k&2 != 0 {
			c.Y = fr.Max.Y
		}
		if d := v.Sub(c); d.X*d.X+d.Y*d.Y < best {
			best, p.grab, p.corner = d.X*d.X+d.Y*d.Y, cropGrabCorner, k
		}
	}
	cell := image.Rectangle{Min: v, Max: v.Add(image.Pt(1, 1))}
	if p.grab == 0 && !cell.Intersect(fr).Empty() {
		p.grab, p.off = cropGrabMove, p.source(v).Sub(p.frame.Min)
	}
}

// drag follows the held frame to v.
func (p *cropPrompt) drag(v image.Point) {
	pic := p.req.Picture.Bounds()
	switch at := p.source(v); p.grab {
	case cropGrabMove:
		p.frame = cropMove(p.frame, pic, at.Sub(p.off).Sub(p.frame.Min))
	case cropGrabCorner:
		p.frame = cropResize(p.frame, pic, p.unit, p.corner, at)
	}
}

// pictureCropSpec is the crop window: the canvas holds the picture, its frame
// and the preview; Save and Cancel are its buttons.
func (e *MapEditor) pictureCropSpec() popupSpec {
	p := e.prompt.crop
	sheet := p.shown()
	b := p.req.Picture.Bounds()
	c := &popupCanvas{Picture: sheet, Sheet: sheet.Bounds().Size(), Height: sheet.Bounds().Dy()}
	q := question{title: fmt.Sprintf(e.word("editor.crop.title"), e.editorHostText(p.req.Name)), help: e.word("editor.crop.help"),
		canvas: c, state: true,
		notes:   []string{fmt.Sprintf(e.word("editor.crop.note"), b.Dx(), b.Dy(), p.req.Want.X, p.req.Want.Y)},
		buttons: []string{e.word("editor.crop.save"), e.word("editor.button.cancel")}}
	return e.questionSpec(q)
}

// cropPress is a press on the crop window: Save writes the crop, Cancel and
// the cross change nothing, the canvas takes hold of the frame.
func (e *MapEditor) cropPress(at image.Point) {
	p := e.prompt.crop
	s, _ := e.promptSpec()
	l := layoutPopup(s, e.font, e.bodyFont())
	part, n := l.hit(at)
	switch {
	case part == popupClose || part == popupButton && n == 1:
		e.cancelPopup()
	case part == popupButton && n == 0:
		_ = e.cropSave()
	case part == popupCanvasGround && p != nil:
		p.press(at.Sub(l.Canvas.Min.Sub(l.CanvasAt)))
	}
}

// cropDrag moves or sizes the held frame while the button is down.
func (e *MapEditor) cropDrag(at image.Point, down bool) {
	p := e.prompt.crop
	if e.prompt.kind != promptPictureCrop || p == nil {
		return
	}
	if !down {
		p.grab = 0
		return
	}
	if p.grab == 0 {
		return
	}
	s, _ := e.promptSpec()
	l := layoutPopup(s, e.font, e.bodyFont())
	p.drag(at.Sub(l.Canvas.Min.Sub(l.CanvasAt)))
}

// cropSave hands the crop, scaled to the size the kind takes and written as a
// PNG, to the host and repeats the action that asked for it, which now takes
// the crop in the file's place.
func (e *MapEditor) cropSave() error {
	p := e.prompt.crop
	if p == nil {
		e.dropPrompt()
		return nil
	}
	saved, err := cropPNG(p.req.Picture, p.frame, p.req.Want)
	if err != nil {
		return err
	}
	e.dropPrompt()
	p.req.Use(saved)
	err = e.modAction(p.key, p.value)
	if e.modConfirm == "" {
		p.req.Use(nil)
	}
	return err
}
