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
// and the first one the frame.
var artRows = [frontGameCount]struct {
	title starterart.Title
	frame bool
}{
	{starterart.First, true},
	{starterart.Second, false},
}

// gameArt is what the front page shows of one install. A picture that cannot
// be read is nil: a name in letters stands for a logo, nothing for the frame.
type gameArt struct {
	game        int
	root        string
	logo, frame *image.RGBA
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

// frontFace is the front page's size and what is drawn for it once: the light
// with the frame by colour, the logos and the words by how they look.
type frontFace struct {
	size   image.Point // the picture's, in pixels
	scale  float64     // pixels to one of the page
	off    image.Point // where the page's corner lies
	ground [2]*image.RGBA
	shown  map[faceKey]drawing
}

type faceKey struct {
	pic  *image.RGBA
	hot  bool // of a picture
	word starterart.Word
}

// drawing is a picture and the point of it that is laid at a place.
type drawing struct {
	pic *image.RGBA
	at  image.Point
}

func (f *frontFace) drop() { f.ground, f.shown = [2]*image.RGBA{}, nil }

// setSize is the size of the front page's picture.
func (f *frontFace) setSize(size image.Point) {
	if size != f.size {
		f.size = size
		f.scale, f.off = widgetkit.FitContent(size.X, size.Y, frontW, frontH, 1)
		f.drop()
	}
}

// once is the picture of key, made at its first use.
func (f *frontFace) once(key faceKey, draw func() drawing) drawing {
	if f.shown == nil {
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

// frontGround is the light of the front page with the first game's frame on it,
// or bare where that cannot be read.
func (a *app) frontGround() *image.RGBA {
	f := &a.front.face
	f.ready()
	glow := a.glow()
	if f.ground[glow] == nil {
		pic := starterart.DrawGlow(glow, f.size.X, f.size.Y, f.scale)
		if frame := a.front.pics[0].frame; frame != nil {
			shaded(scaled(frame, f.scale), f.scale).lay(pic, f.at(float64(frame.Rect.Min.X), float64(frame.Rect.Min.Y)))
		}
		f.ground[glow] = pic
	}
	pic := image.NewRGBA(f.ground[glow].Rect)
	copy(pic.Pix, f.ground[glow].Pix)
	return pic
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

// drawFront draws an item only the front page has.
func (a *app) drawFront(dst *image.RGBA, it item) {
	f := &a.front.face
	hot := it.act.kind != aNone && it.act == a.front.hot
	switch it.kind {
	case iPlate:
		r := f.rect(it.rect)
		draw.Draw(dst, r, image.NewUniform(color.RGBA{15, 8, 23, 240}), image.Point{}, draw.Over)
		edge(dst, r, max(1, int(f.scale)), color.RGBA{200, 150, 60, 255})
	case iWord:
		w := it.word.letters(it.text, hot)
		half, y := w.Width()/2, float64(it.word.y)
		if it.focused {
			fill(dst, image.Rectangle{Min: f.at(float64(it.word.x)-half, y+4), Max: f.at(float64(it.word.x)+half, y+5.6)}, w.Colors[1])
		}
		w.Scale *= f.scale
		f.once(faceKey{word: w}, func() drawing {
			pic, at := w.Draw()
			return drawing{pic, at}
		}).lay(dst, f.at(float64(it.word.x)-half, y))
	case iLogo:
		if it.pic == nil {
			return // it is being read
		}
		grow := 1.0
		if hot {
			grow = 1.04
		}
		middle, wide := float64(it.rect.Min.X+it.rect.Max.X)/2, float64(it.rect.Dx())*grow
		f.once(faceKey{pic: it.pic, hot: hot}, func() drawing {
			pic := scaled(it.pic, wide*f.scale/float64(it.pic.Rect.Dx()))
			if hot {
				lighten(pic, 1.2)
			}
			return shaded(pic, f.scale)
		}).lay(dst, f.at(middle-wide/2, float64(it.rect.Min.Y)-float64(it.rect.Dy())*(grow-1)/2))
	}
}

// look names the colours of a word.
type look int

const (
	lookGold look = iota
	lookTeal
	lookGrey
	lookPale
	lookBad
)

// lookColors are the colours of a look at rest and under the pointer.
var lookColors = [...][2]starterart.Colors{
	lookGold: {{{255, 243, 189, 255}, {244, 187, 63, 255}, {176, 99, 12, 255}}, {{255, 253, 232, 255}, {255, 232, 140, 255}, {255, 181, 46, 255}}},
	lookTeal: {{{234, 255, 251, 255}, {127, 214, 210, 255}, {35, 117, 124, 255}}, {{255, 255, 255, 255}, {185, 251, 245, 255}, {63, 169, 174, 255}}},
	lookGrey: {{{207, 204, 214, 255}, {146, 142, 156, 255}, {87, 83, 96, 255}}, {{255, 255, 255, 255}, {226, 222, 236, 255}, {154, 149, 168, 255}}},
	lookPale: {{{255, 255, 255, 255}, {246, 236, 248, 255}, {233, 217, 238, 255}}, {{255, 253, 232, 255}, {255, 232, 140, 255}, {255, 181, 46, 255}}},
	lookBad:  {{{255, 208, 192, 255}, {255, 154, 128, 255}, {224, 106, 80, 255}}, {{255, 208, 192, 255}, {255, 154, 128, 255}, {224, 106, 80, 255}}},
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
	r, down := max(1, int(2.5*scale)), int(3*scale)
	out := shadowOf(pic, r, down)
	at := image.Pt(2*r, 2*r)
	drawing{pic: pic}.lay(out, at)
	return drawing{out, at}
}

// shadowOf is the dark shape of pic blurred over r pixels twice and moved down,
// with a margin of 2*r around it.
func shadowOf(pic *image.RGBA, r, down int) *image.RGBA {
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
		out.Pix[4*i+3] = uint8(v * 4 / 5)
	}
	return out
}
