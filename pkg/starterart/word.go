package starterart

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"sync"
)

// Colors are the colours of a word from the top down.
type Colors [3]color.RGBA

// The dark edge of a word and its shadow, and how much wider than the letters
// each is drawn.
var (
	wordEdge   = color.RGBA{0x1a, 0x04, 0x24, 255}
	wordShadow = color.RGBA{0x0d, 0x02, 0x16, 0xb0}
)

const (
	edgeWider   = 2.2
	shadowWider = 2.6
	shadowRight = 0.6
	shadowDown  = 1.4
)

// A word held down keeps its shadow close and dark. Flat letters have one only
// under the pointer and held down, faint and no wider than themselves.
var (
	pressedShadow = color.RGBA{0x0d, 0x02, 0x16, 0xe0}
	flatLifted    = color.RGBA{0x2b, 0x1a, 0x0c, 0x58}
	flatPressed   = color.RGBA{0x2b, 0x1a, 0x0c, 0x70}
)

const pressedDown = 0.5

// Word is a line in the starter's own letters: Scale pixels to one of the
// letters' grid, in strokes Pen wide there. Flat letters lie on paper: they have
// no dark edge and no shadow. A Lifted flat word stands above the paper, a
// Pressed one is held down on what it lies on.
type Word struct {
	Text       string
	Scale, Pen float64
	Colors     Colors
	Flat       bool
	Lifted     bool
	Pressed    bool
}

// letterOf is the letter r is drawn with, the question mark for one the table
// lacks.
func letterOf(r rune) (rune, float64) {
	g, ok := glyphs[r]
	if !ok {
		r, g = '?', glyphs['?']
	}
	return r, g.right
}

// Width is how wide the word is, without its edge.
func (w Word) Width() float64 {
	wide := 0.0
	for _, r := range w.Text {
		wide += w.advance(r)
	}
	return max(wide-0.7, 0) * w.Scale
}

func (w Word) advance(r rune) float64 {
	if r == ' ' {
		return space
	}
	_, right := letterOf(r)
	return right + w.Pen + 0.7
}

// Fit is the word made smaller, down to least, until it is no wider than wide,
// and cut with an ellipsis when that is not enough.
func (w Word) Fit(wide, least float64) Word {
	if full := w.Width(); full > wide {
		w.Scale = max(w.Scale*wide/full, min(least, w.Scale))
	}
	for text := []rune(w.Text); len(text) > 0 && w.Width() > wide*1.0001; {
		text = text[:len(text)-1]
		w.Text = strings.TrimRight(string(text), " ") + "..."
	}
	return w
}

// Draw is the word with its edge and shadow, and where in the picture its left
// end stands on the baseline.
func (w Word) Draw() (*image.RGBA, image.Point) {
	k, margin := w.Scale, int(math.Ceil((w.Pen/2+shadowWider/2+shadowDown)*w.Scale))+2
	at := image.Pt(margin, margin+int(math.Ceil(18*k)))
	size := image.Pt(int(math.Ceil(w.Width()))+2*margin, at.Y+int(math.Ceil(5*k))+margin)
	reach := (w.Pen + shadowWider) / 2 * k
	near := w.distance(size, at, reach+1)
	from := func(x, y int) float64 {
		if x < 0 || y < 0 || x >= size.X || y >= size.Y {
			return math.Inf(1)
		}
		return near[y*size.X+x]
	}
	pic := image.NewRGBA(image.Rectangle{Max: size})
	right, below, shade := shadowRight, shadowDown, wordShadow
	if w.Pressed {
		right, below, shade = shadowRight*pressedDown/shadowDown, pressedDown, pressedShadow
	}
	dx, dy := int(math.Round(right*k)), int(math.Round(below*k))
	for y := range size.Y {
		face := w.Colors.at((float64(y-at.Y) + 14.5*k) / (16.5 * k))
		for x := range size.X {
			d := from(x, y)
			o := pic.Pix[pic.PixOffset(x, y):]
			switch {
			case !w.Flat:
				over(o, shade, cover(reach-from(x-dx, y-dy)))
				over(o, wordEdge, cover((w.Pen+edgeWider)/2*k-d))
			case w.Pressed:
				over(o, flatPressed, cover(w.Pen/2*k-from(x-dx, y-dy)))
			case w.Lifted:
				over(o, flatLifted, cover(w.Pen/2*k-from(x-dx, y-dy)))
			}
			over(o, face, cover(w.Pen/2*k-d))
		}
	}
	return pic, at
}

// cover is how much of a pixel lies in a shape whose edge is in away.
func cover(in float64) float64 { return min(max(in+0.5, 0), 1) }

// over lays c, a times covering, over the premultiplied pixel p.
func over(p []uint8, c color.RGBA, a float64) {
	if a *= float64(c.A) / 255; a == 0 {
		return
	}
	for i, v := range [4]uint8{c.R, c.G, c.B, 255} {
		p[i] = uint8(float64(v)*a + float64(p[i])*(1-a) + 0.5)
	}
}

// at is the colour t of the way down.
func (c Colors) at(t float64) color.RGBA {
	t = min(max(t, 0), 1) * 2
	n := min(int(t), 1)
	return mix(c[n], c[n+1], t-float64(n))
}

func mix(a, b color.RGBA, t float64) color.RGBA {
	one := func(a, b uint8) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*t + 0.5) }
	return color.RGBA{one(a.R, b.R), one(a.G, b.G), one(a.B, b.B), one(a.A, b.A)}
}

// distance is how far each pixel of a picture lies from the strokes of the
// word, whose left end stands at the pixel at; beyond reach it is infinite.
func (w Word) distance(size, at image.Point, reach float64) []float64 {
	var lines []segment
	left := w.Pen/2 - 0.6
	for _, r := range w.Text {
		if r != ' ' {
			letter, _ := letterOf(r)
			for _, s := range strokesOf(letter) {
				x := func(v float64) float64 { return float64(at.X) + (left+v)*w.Scale }
				y := func(v float64) float64 { return float64(at.Y) + v*w.Scale }
				lines = append(lines, segment{x(s.x0), y(s.y0), x(s.x1), y(s.y1)})
			}
		}
		left += w.advance(r)
	}
	return distances(lines, size, reach)
}

// segment is a straight piece of a stroke.
type segment struct{ x0, y0, x1, y1 float64 }

// from is how far the point x, y lies from the segment.
func (s segment) from(x, y float64) float64 {
	dx, dy := s.x1-s.x0, s.y1-s.y0
	t := 0.0
	if l := dx*dx + dy*dy; l > 0 {
		t = min(max(((x-s.x0)*dx+(y-s.y0)*dy)/l, 0), 1)
	}
	return math.Hypot(x-s.x0-t*dx, y-s.y0-t*dy)
}

// near calls at with each pixel of a picture less than reach from the segment.
func (s segment) near(size image.Point, reach float64, at func(i int, d float64)) {
	box := image.Rect(int(math.Floor(min(s.x0, s.x1)-reach)), int(math.Floor(min(s.y0, s.y1)-reach)),
		int(math.Ceil(max(s.x0, s.x1)+reach))+1, int(math.Ceil(max(s.y0, s.y1)+reach))+1).Intersect(image.Rectangle{Max: size})
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			if d := s.from(float64(x)+0.5, float64(y)+0.5); d < reach {
				at(y*size.X+x, d)
			}
		}
	}
}

// curveSteps is how many straight pieces a curve is drawn with.
const curveSteps = 20

var (
	strokesLock sync.Mutex
	strokesDone = map[rune][]segment{}
)

// strokesOf are the strokes of a letter of the table.
func strokesOf(r rune) []segment {
	strokesLock.Lock()
	defer strokesLock.Unlock()
	s, ok := strokesDone[r]
	if !ok {
		s = strokes(glyphs[r].path)
		strokesDone[r] = s
	}
	return s
}

// strokes reads a path of the table.
func strokes(path string) []segment {
	var out []segment
	var x, y, startX, startY float64
	to := func(u, v float64) {
		out = append(out, segment{x, y, u, v})
		x, y = u, v
	}
	for path != "" {
		command := path[0]
		end := strings.IndexAny(path[1:], "MLHVCZh") + 1
		if end == 0 {
			end = len(path)
		}
		n := numbers(path[1:end])
		path = path[end:]
		switch command {
		case 'M':
			x, y = n[0], n[1]
			startX, startY = x, y
		case 'L':
			to(n[0], n[1])
		case 'H':
			to(n[0], y)
		case 'h':
			to(x+n[0], y)
		case 'V':
			to(x, n[0])
		case 'Z':
			to(startX, startY)
		case 'C':
			p := [4][2]float64{{x, y}, {n[0], n[1]}, {n[2], n[3]}, {n[4], n[5]}}
			for i := range curveSteps {
				u, v := bezier(p, float64(i+1)/curveSteps)
				to(u, v)
			}
		}
	}
	return out
}

// numbers splits the numbers of a path command: a sign or a second point
// begins the next one, as a blank does.
func numbers(s string) []float64 {
	var out []float64
	for s != "" {
		end, point := 0, false
		for end < len(s) && (s[end] != ' ' && (end == 0 || s[end] != '-') && (s[end] != '.' || !point)) {
			point = point || s[end] == '.'
			end++
		}
		if v, err := strconv.ParseFloat(s[:end], 64); err == nil {
			out = append(out, v)
		}
		s = strings.TrimPrefix(s[end:], " ")
	}
	return out
}

// bezier is the point t of the way along the curve p.
func bezier(p [4][2]float64, t float64) (x, y float64) {
	u := 1 - t
	f := func(j int) float64 {
		return u*u*u*p[0][j] + 3*u*u*t*p[1][j] + 3*u*t*t*p[2][j] + t*t*t*p[3][j]
	}
	return f(0), f(1)
}
