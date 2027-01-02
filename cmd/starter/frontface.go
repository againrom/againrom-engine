package main

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	basepkg "againrom/pkg/base"
	"againrom/pkg/installpath"
	"againrom/pkg/render/catmullrom"
	"againrom/pkg/starterart"
	"againrom/pkg/ui/widgetkit"
	"againrom/pkg/vfs"
)

// artRows say what each game of frontGames gives to the front page: its title,
// and the first one the frame. Either gives the sheet of the other pages.
var artRows = [frontGameCount]struct {
	title starterart.Title
	frame bool
}{
	{starterart.First, true},
	{starterart.Second, false},
}

// gameArt is what the starter shows of one install. A picture that cannot be
// read is nil: a name in letters stands for a logo, nothing for the frame, the
// starter's own parchment for the sheet.
type gameArt struct {
	game        int
	root        string
	logo, frame *image.RGBA
	sheet       *image.RGBA
	pending     bool // the pictures are being read
}

// readArt reads the pictures of the games' folders beside the window, each
// folder once.
func (a *app) readArt() {
	for i := range frontGames {
		b, ok := a.gameBase(i)
		root := ""
		if ok && a.infos[b.Path].Valid() {
			root = b.Path
		}
		if a.front.pics[i].root == root {
			continue
		}
		a.front.pics[i] = gameArt{game: i, root: root}
		a.front.face.drop()
		a.dirty = true
		if root == "" || a.deps.async == nil {
			continue
		}
		a.front.reading++
		a.front.pics[i].pending = true
		a.deps.async(func() { a.results <- result{kind: "art", art: artOf(i, root)} })
	}
}

func artOf(i int, root string) gameArt {
	art, row := gameArt{game: i, root: root}, artRows[i]
	files := installpath.New(root)
	var archives []string
	for _, name := range []string{basepkg.MainArchive, "graphics.res"} {
		if path, err := files.Path(name); err == nil {
			archives = append(archives, path)
		}
	}
	src, err := vfs.OpenFileBacked(archives, nil)
	if err != nil {
		return art
	}
	art.logo, _ = starterart.ReadLogo(src, row.title)
	if row.frame {
		art.frame, _ = starterart.ReadFrame(src)
	}
	art.sheet, _ = starterart.ReadSheet(src)
	return art
}

// takeArt takes in the pictures of a folder, unless the game has another now.
func (a *app) takeArt(art gameArt) {
	a.front.reading--
	if a.front.pics[art.game].root == art.root {
		a.front.pics[art.game] = art
		a.front.face.drop()
		a.dirty = true
	}
}

// frontFace is the size of the pages and what is drawn for it once: the light by
// colour with the frame or the sheet on it, the logos and the words by how they
// look.
type frontFace struct {
	size   image.Point       // the picture's, in pixels
	scale  float64           // pixels to one of the page
	off    image.Point       // where the page's corner lies
	ground [2][2]*image.RGBA // by colour, then the front page and the others
	shown  map[faceKey]drawing
	own    drawing // the starter's own sheet with its shadow
}

type faceKey struct {
	pic  *image.RGBA
	pose pose // of a picture
	word starterart.Word
}

// pose is how an item stands: at rest, lit under the pointer or held down.
type pose int

const (
	poseRest pose = iota
	poseHot
	posePressed
	poseOff // a picture that waits
)

// poseOf is how it stands. A held item that the pointer has left is at rest.
func (a *app) poseOf(it item) pose {
	switch {
	case it.off && it.kind == iLogo:
		return poseOff
	case it.act.kind == aNone || it.off:
	case a.held.holds(control{act: it.act, rect: it.rect}):
		if a.held.over {
			return posePressed
		}
	case it.act == a.front.hot:
		return poseHot
	}
	return poseRest
}

// How far a held item goes down, in points of the page, and how much of its
// light a picture or a word keeps there.
const (
	sinkPoints   = 2
	pressedLight = 0.82
	offLight     = 0.35 // of a picture that waits
)

// drawing is a picture and the point of it that is laid at a place.
type drawing struct {
	pic *image.RGBA
	at  image.Point
}

func (f *frontFace) drop() { f.ground, f.shown = [2][2]*image.RGBA{}, nil }

// setSize is the size of the picture of a page.
func (f *frontFace) setSize(size image.Point) {
	if size != f.size {
		f.size = size
		f.scale, f.off = widgetkit.FitContent(size.X, size.Y, frontW, frontH, 1)
		f.drop()
		f.own = drawing{}
	}
}

// once is the picture of key, made at its first use.
func (f *frontFace) once(key faceKey, draw func() drawing) drawing {
	const most = 2000 // typed and pointed at for long enough
	if f.shown == nil || len(f.shown) > most {
		f.shown = map[faceKey]drawing{}
	}
	pic, ok := f.shown[key]
	if !ok {
		pic = draw()
		f.shown[key] = pic
	}
	return pic
}

// at is the pixel the point x, y of the page lies on.
func (f *frontFace) at(x, y float64) image.Point {
	return image.Pt(f.off.X+int(math.Round(x*f.scale)), f.off.Y+int(math.Round(y*f.scale)))
}

func (f *frontFace) rect(r image.Rectangle) image.Rectangle {
	return image.Rectangle{Min: f.at(float64(r.Min.X), float64(r.Min.Y)), Max: f.at(float64(r.Max.X), float64(r.Max.Y))}
}

// ready gives a page nobody has sized the size of the window it opens in.
func (f *frontFace) ready() {
	if f.size == (image.Point{}) {
		f.setSize(image.Pt(starterWindow.W, starterWindow.H))
	}
}

// ground is what the items of the shown page are drawn on: the light, with the
// first game's frame on the front page, and darkened under the sheet on the
// others.
func (a *app) ground() *image.RGBA {
	f := &a.front.face
	f.ready()
	glow, paged := a.glow(), 0
	if a.view != viewFront {
		paged = 1
	}
	if f.ground[glow][paged] == nil {
		pic := starterart.DrawGlow(glow, f.size.X, f.size.Y, f.scale)
		if frame := a.front.pics[0].frame; paged == 0 && frame != nil {
			shaded(scaled(frame, f.scale), f.scale).lay(pic, f.at(float64(frame.Rect.Min.X), float64(frame.Rect.Min.Y)))
		}
		if paged == 1 {
			draw.Draw(pic, pic.Rect, image.NewUniform(color.RGBA{A: 136}), image.Point{}, draw.Over)
			a.sheet().lay(pic, f.at(0, 0))
		}
		f.ground[glow][paged] = pic
	}
	pic := image.NewRGBA(f.ground[glow][paged].Rect)
	copy(pic.Pix, f.ground[glow][paged].Pix)
	return pic
}

// sheet is the parchment of the pages: that of either game, else the starter's
// own, in the same place with its seal in the same place.
func (a *app) sheet() drawing {
	f := &a.front.face
	for _, art := range a.front.pics {
		if pic := art.sheet; pic != nil {
			d := shaded(scaled(pic, f.scale), f.scale)
			d.at = d.at.Sub(image.Pt(int(float64(pic.Rect.Min.X)*f.scale), int(float64(pic.Rect.Min.Y)*f.scale)))
			return d
		}
	}
	if f.own.pic == nil {
		f.own = shaded(starterart.OwnSheet(f.scale), f.scale)
	}
	return f.own
}

// glow is the colour of the light: that of the game under the pointer, else the
// second game's where it alone has a folder, else the first game's.
func (a *app) glow() starterart.Glow {
	if a.front.hot.kind == aFrontGame {
		return frontGames[a.front.hot.i].glow
	}
	_, first := a.gameBase(0)
	if _, second := a.gameBase(1); second && !first {
		return frontGames[1].glow
	}
	return frontGames[0].glow
}

// edge draws the four sides of r, wide pixels wide.
func edge(dst *image.RGBA, r image.Rectangle, wide int, c color.RGBA) {
	inner := r.Inset(wide)
	fill(dst, image.Rect(r.Min.X, r.Min.Y, r.Max.X, inner.Min.Y), c)
	fill(dst, image.Rect(r.Min.X, inner.Max.Y, r.Max.X, r.Max.Y), c)
	fill(dst, image.Rect(r.Min.X, inner.Min.Y, inner.Min.X, inner.Max.Y), c)
	fill(dst, image.Rect(inner.Max.X, inner.Min.Y, r.Max.X, inner.Max.Y), c)
}

// The colours of a field on the sheet and of a line across it.
var (
	fieldOpen     = color.RGBA{243, 228, 180, 255}
	fieldHot      = color.RGBA{158, 145, 109, 170}
	fieldRest     = color.RGBA{79, 72, 55, 85}
	fieldDown     = color.RGBA{112, 100, 72, 200}
	fieldDownOpen = color.RGBA{214, 196, 145, 255}
	ruleColor     = color.RGBA{54, 43, 27, 128}
)

// draw draws an item in its pose. A held one is moved down; nothing is laid out
// anew for it.
func (a *app) draw(dst *image.RGBA, it item) {
	f := &a.front.face
	stands := a.poseOf(it)
	hot, sink := stands == poseHot || stands == posePressed, 0
	if stands == posePressed {
		sink = max(1, int(math.Round(sinkPoints*f.scale)))
	}
	down := image.Pt(0, sink)
	line := max(1, int(f.scale))
	switch it.kind {
	case iField:
		r, ink := f.rect(it.rect).Add(down), lookColors[lookDim][0][0]
		ground := fieldRest
		switch {
		case it.open:
			ground, ink = fieldOpen, lookColors[lookRed][0][0]
			if stands == posePressed {
				ground = fieldDownOpen
			}
		case hot:
			ground, ink = fieldHot, lookColors[lookRed][0][0]
			if stands == posePressed {
				ground = fieldDown
			}
		case it.quiet:
			return
		}
		draw.Draw(dst, r, image.NewUniform(ground), image.Point{}, draw.Over)
		wide := line
		if it.open && hot {
			wide = 2 * line
		}
		edge(dst, r, wide, ink)
		if it.open {
			top := f.at(float64(it.caret), float64(it.rect.Min.Y+3)).Add(down)
			fill(dst, image.Rect(top.X, top.Y, top.X+max(1, int(1.2*f.scale)), r.Max.Y-3*line), lookColors[lookInk][0][0])
		}
	case iBar:
		r, thumb := f.rect(it.rect), f.rect(it.thumb)
		draw.Draw(dst, r, image.NewUniform(fieldRest), image.Point{}, draw.Over)
		edge(dst, r, line, lookColors[lookDim][0][0])
		ink := lookColors[lookInk][0][0]
		if hot {
			ink = lookColors[lookRed][0][0]
		}
		fill(dst, thumb.Inset(line), ink)
	case iRule:
		r := f.rect(it.rect)
		r.Max.Y = r.Min.Y + line
		draw.Draw(dst, r, image.NewUniform(ruleColor), image.Point{}, draw.Over)
	case iZone:
		if stands == posePressed {
			pushIn(dst, f.rect(it.rect), sink) // the seal
		}
	case iPlate:
		r := f.rect(it.rect)
		draw.Draw(dst, r, image.NewUniform(color.RGBA{15, 8, 23, 240}), image.Point{}, draw.Over)
		edge(dst, r, max(1, int(f.scale)), color.RGBA{200, 150, 60, 255})
	case iWord:
		if it.act.kind == aShowMod && it.on {
			draw.Draw(dst, f.rect(it.rect), image.NewUniform(fieldRest), image.Point{}, draw.Over)
		}
		w := it.word.letters(it.text, hot)
		half, y := w.Width()/2, float64(it.word.y)
		w.Lifted = w.Flat && stands == poseHot
		if stands == posePressed {
			w.Colors, w.Pressed = dimmed(w.Colors, pressedLight), true
		}
		if u := it.line; u.thick > 0 {
			if w.Lifted {
				u.thick++ // a link under the pointer
			}
			under := image.Rectangle{Min: f.at(it.word.x-half, y+u.down), Max: f.at(it.word.x+half, y+u.down+u.thick)}
			under.Max.Y = max(under.Max.Y, under.Min.Y+1)
			fill(dst, under.Add(down), w.Colors[1])
		}
		w.Scale *= f.scale
		f.once(faceKey{word: w}, func() drawing {
			pic, at := w.Draw()
			return drawing{pic, at}
		}).lay(dst, f.at(it.word.x-half, y).Add(down))
	case iLogo:
		if it.pic == nil {
			return // it is being read
		}
		grow := 1.0
		if stands == poseHot {
			grow = 1.04
		}
		middle, wide := float64(it.rect.Min.X+it.rect.Max.X)/2, float64(it.rect.Dx())*grow
		f.once(faceKey{pic: it.pic, pose: stands}, func() drawing {
			pic := scaled(it.pic, wide*f.scale/float64(it.pic.Rect.Dx()))
			switch stands {
			case poseHot:
				lighten(pic, 1.2)
			case poseOff:
				lighten(pic, offLight)
			case posePressed:
				lighten(pic, pressedLight)
				return pressedShade(pic, f.scale)
			}
			return shaded(pic, f.scale)
		}).lay(dst, f.at(middle-wide/2, float64(it.rect.Min.Y)-float64(it.rect.Dy())*(grow-1)/2).Add(down))
	}
}

// pushIn moves the round face that fills r down by sink pixels and takes from
// its light; the rim it leaves above lies in shadow.
func pushIn(dst *image.RGBA, r image.Rectangle, sink int) {
	face := image.NewRGBA(r)
	draw.Draw(face, r, dst, r.Min, draw.Src)
	middle, radius := r.Min.Add(r.Max).Div(2), r.Dx()/2
	in := func(x, y int) bool { return (x-middle.X)*(x-middle.X)+(y-middle.Y)*(y-middle.Y) <= radius*radius }
	for y := r.Min.Y; y < r.Max.Y+sink; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			var c color.RGBA
			by := pressedLight
			switch {
			case in(x, y-sink):
				c = face.RGBAAt(x, y-sink)
			case in(x, y):
				c, by = face.RGBAAt(x, y), by/2
			default:
				continue
			}
			c.R, c.G, c.B = uint8(float64(c.R)*by), uint8(float64(c.G)*by), uint8(float64(c.B)*by)
			dst.SetRGBA(x, y, c)
		}
	}
}

// dimmed are the colours at by of their light.
func dimmed(c starterart.Colors, by float64) starterart.Colors {
	for i := range c {
		c[i].R, c[i].G, c[i].B = uint8(float64(c[i].R)*by), uint8(float64(c[i].G)*by), uint8(float64(c[i].B)*by)
	}
	return c
}

// look names the colours of a word.
type look int

const (
	lookGold look = iota
	lookTeal
	lookGrey
	lookPale
	lookBad
	// The inks of the sheet: letters without an edge.
	lookInk
	lookDim
	lookRed
	lookAlarm
	lookSeal
)

// ink is one colour from the top of the letters to their foot.
func ink(r, g, b uint8) starterart.Colors {
	c := color.RGBA{r, g, b, 255}
	return starterart.Colors{c, c, c}
}

// lookColors are the colours of a look at rest and under the pointer.
var lookColors = [...][2]starterart.Colors{
	lookGold:  {{{255, 243, 189, 255}, {244, 187, 63, 255}, {176, 99, 12, 255}}, {{255, 253, 232, 255}, {255, 232, 140, 255}, {255, 181, 46, 255}}},
	lookTeal:  {{{234, 255, 251, 255}, {127, 214, 210, 255}, {35, 117, 124, 255}}, {{255, 255, 255, 255}, {185, 251, 245, 255}, {63, 169, 174, 255}}},
	lookGrey:  {{{207, 204, 214, 255}, {146, 142, 156, 255}, {87, 83, 96, 255}}, {{255, 255, 255, 255}, {226, 222, 236, 255}, {154, 149, 168, 255}}},
	lookPale:  {{{255, 255, 255, 255}, {246, 236, 248, 255}, {233, 217, 238, 255}}, {{255, 253, 232, 255}, {255, 232, 140, 255}, {255, 181, 46, 255}}},
	lookInk:   {ink(43, 26, 12), ink(206, 66, 22)},
	lookDim:   {ink(74, 52, 20), ink(206, 66, 22)},
	lookRed:   {ink(122, 31, 16), ink(206, 66, 22)},
	lookAlarm: {ink(168, 30, 10), ink(206, 66, 22)},
	lookSeal:  {ink(255, 214, 120), ink(255, 214, 120)},
	lookBad:   {{{255, 208, 192, 255}, {255, 154, 128, 255}, {224, 106, 80, 255}}, {{255, 208, 192, 255}, {255, 154, 128, 255}, {224, 106, 80, 255}}},
}

// scaled is pic s times its size. A smaller picture is drawn larger first and
// averaged, so no dot is lost.
func scaled(pic *image.RGBA, s float64) *image.RGBA {
	k := 1
	for s*float64(k) < 1 {
		k *= 2
	}
	w, h := int(math.Ceil(float64(pic.Rect.Dx())*s)), int(math.Ceil(float64(pic.Rect.Dy())*s))
	large := image.NewRGBA(image.Rect(0, 0, w*k, h*k))
	catmullrom.Resample(large, pic, s*float64(k), 0, 0)
	if k == 1 {
		return large
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			var sum [4]int
			for v := range k {
				o := large.PixOffset(x*k, y*k+v)
				for i, p := range large.Pix[o : o+4*k] {
					sum[i%4] += int(p)
				}
			}
			o := out.PixOffset(x, y)
			for c := range sum {
				out.Pix[o+c] = uint8(sum[c] / (k * k))
			}
		}
	}
	return out
}

// lighten makes pic by times as bright, within its own coverage.
func lighten(pic *image.RGBA, by float64) {
	for i := 0; i < len(pic.Pix); i += 4 {
		for c := range 3 {
			pic.Pix[i+c] = uint8(min(float64(pic.Pix[i+c])*by, float64(pic.Pix[i+3])))
		}
	}
}

// lay draws the picture over dst with its point at p.
func (d drawing) lay(dst *image.RGBA, p image.Point) {
	corner := p.Sub(d.at)
	draw.Draw(dst, image.Rectangle{Min: corner, Max: corner.Add(d.pic.Rect.Size())}, d.pic, d.pic.Rect.Min, draw.Over)
}

// shaded is pic over a soft shadow of itself, held by its corner.
func shaded(pic *image.RGBA, scale float64) drawing {
	return shadedBy(pic, max(1, int(2.5*scale)), int(3*scale), 4.0/5)
}

// pressedShade is pic held down: its shadow closer and darker.
func pressedShade(pic *image.RGBA, scale float64) drawing {
	return shadedBy(pic, max(1, int(1.5*scale)), int(scale), 19.0/20)
}

func shadedBy(pic *image.RGBA, r, down int, dark float64) drawing {
	out := shadowOf(pic, r, down, dark)
	at := image.Pt(2*r, 2*r)
	drawing{pic: pic}.lay(out, at)
	return drawing{out, at}
}

// shadowOf is the dark shape of pic blurred over r pixels twice and moved down,
// with a margin of 2*r around it; dark is how much of the shape it keeps.
func shadowOf(pic *image.RGBA, r, down int, dark float64) *image.RGBA {
	w, h := pic.Rect.Dx()+4*r, pic.Rect.Dy()+4*r+down
	in := make([]int, w*h)
	for y := range pic.Rect.Dy() {
		for x := range pic.Rect.Dx() {
			in[(y+2*r+down)*w+x+2*r] = int(pic.Pix[pic.PixOffset(pic.Rect.Min.X+x, pic.Rect.Min.Y+y)+3])
		}
	}
	pass := func(in []int, n, lines, step, line int) []int {
		out := make([]int, len(in))
		for l := range lines {
			sum := 0
			for i := -r; i < n; i++ {
				if i+r < n {
					sum += in[l*line+(i+r)*step]
				}
				if i-r-1 >= 0 {
					sum -= in[l*line+(i-r-1)*step]
				}
				if i >= 0 {
					out[l*line+i*step] = sum / (2*r + 1)
				}
			}
		}
		return out
	}
	for range 2 {
		in = pass(pass(in, w, h, 1, w), h, w, w, 1)
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for i, v := range in {
		out.Pix[4*i+3] = uint8(float64(v) * dark)
	}
	return out
}
