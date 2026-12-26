package starterart

import (
	"image"
	"image/color"
	"math"
	"runtime"
	"slices"
	"sync"

	"againrom/pkg/random"
)

// SealX and SealY are the middle of the seal on both sheets, SealR its reach.
const (
	SealX = 586
	SealY = 432
	SealR = 40
)

// paperEdge is the outline of the starter's own parchment.
var paperEdge = [][2]float64{{24, 20}, {180, 16}, {330, 21}, {470, 15}, {582, 20}, {590, 60}, {606, 130}, {610, 260}, {624, 420}, {612, 458},
	{470, 464}, {330, 459}, {200, 466}, {70, 460}, {14, 464}, {9, 400}, {24, 300}, {20, 170}, {28, 90}}

// The colours of the parchment from its light middle to its edge, and the brown
// that gathers there: how wide a band and how strong.
var (
	paperColors = [3]color.RGBA{{226, 198, 124, 255}, {196, 162, 90, 255}, {147, 116, 60, 255}}
	paperBands  = []struct {
		wide  float64
		color color.RGBA
	}{{46, color.RGBA{90, 60, 20, 16}}, {30, color.RGBA{90, 60, 20, 24}}, {16, color.RGBA{74, 44, 12, 38}}, {7, color.RGBA{58, 32, 8, 64}}, {2.4, color.RGBA{42, 22, 6, 128}}}
)

// OwnSheet is the starter's own parchment with its red seal, scale pixels to one
// of the page. It is drawn from numbers and stands where no game gives one.
func OwnSheet(scale float64) *image.RGBA {
	source := random.NewGo(11)
	next := func() float64 { return float64(source.Raw()) / (random.RandMax + 1) }
	w, h := int(math.Ceil(PageW*scale)), int(math.Ceil(PageH*scale))
	pic, size := image.NewRGBA(image.Rect(0, 0, w, h)), image.Pt(w, h)

	const pieces, uneven = 6, 2
	var edge []segment
	var points [][2]float64
	for i, from := range paperEdge {
		to := paperEdge[(i+1)%len(paperEdge)]
		for t := range pieces {
			at := float64(t) / pieces
			points = append(points, [2]float64{(from[0] + (to[0]-from[0])*at + (next()-0.5)*uneven) * scale,
				(from[1] + (to[1]-from[1])*at + (next()-0.5)*uneven) * scale})
		}
	}
	for i, p := range points {
		q := points[(i+1)%len(points)]
		edge = append(edge, segment{p[0], p[1], q[0], q[1]})
	}
	reach := paperBands[0].wide/2*scale + 1
	near := distances(edge, size, reach)
	rows(h, func(y int) {
		crosses, in := crossings(points, float64(y)+0.5), false
		for x := range w {
			for len(crosses) > 0 && float64(x)+0.5 >= crosses[0] {
				crosses, in = crosses[1:], !in
			}
			if in || near[y*w+x] < 1 {
				d := near[y*w+x]
				if !in {
					d = -d
				}
				o := pic.Pix[pic.PixOffset(x, y):]
				c := Colors(paperColors).at(paperTone((float64(x)+0.5)/scale, (float64(y)+0.5)/scale))
				a := cover(d)
				o[0], o[1], o[2], o[3] = uint8(float64(c.R)*a), uint8(float64(c.G)*a), uint8(float64(c.B)*a), uint8(255*a)
			}
		}
	})
	// on lays c over the paper alone, a times covering.
	on := func(i int, c color.RGBA, a float64) {
		if o := pic.Pix[4*i:]; o[3] > 0 {
			over(o, c, a*float64(o[3])/255)
		}
	}
	for range 7000 {
		x, y, wide, high := next()*PageW, next()*PageH, 2+next()*12, 1+next()*1.6
		c := color.RGBA{107, 76, 28, 18}
		if next() >= 0.5 {
			c = color.RGBA{255, 240, 184, 18}
		}
		r := image.Rect(int(x*scale), int(y*scale), int((x+wide)*scale), int(math.Ceil((y+high)*scale))).Intersect(pic.Rect)
		for v := r.Min.Y; v < r.Max.Y; v++ {
			for u := r.Min.X; u < r.Max.X; u++ {
				on(v*w+u, c, 1)
			}
		}
	}
	var cracks []segment
	for range 7 {
		x, y := 50+next()*530, 30+next()*240
		for range 9 {
			u, v := x+(next()-0.5)*14, y+8+next()*12
			cracks = append(cracks, segment{x * scale, y * scale, u * scale, v * scale})
			x, y = u, v
		}
	}
	for i, d := range distances(cracks, size, 2*scale) {
		on(i, color.RGBA{74, 52, 20, 80}, cover(0.45*scale-d))
	}
	rows(h, func(y int) {
		for i := y * w; i < (y+1)*w; i++ {
			for _, band := range paperBands {
				if a := cover(band.wide/2*scale - near[i]); a > 0 {
					on(i, band.color, a)
				}
			}
		}
	})
	drawSeal(pic, scale)
	return pic
}

func rows(h int, draw func(y int)) {
	var wait sync.WaitGroup
	n := runtime.GOMAXPROCS(0)
	for k := range n {
		wait.Go(func() {
			for y := k; y < h; y += n {
				draw(y)
			}
		})
	}
	wait.Wait()
}

// paperTone is how far the point x, y lies from the light of the parchment, 0 to
// 1: on the largest circle through it of a row that widens towards the edge.
func paperTone(x, y float64) float64 {
	const x0, y0, r0, dx, dy, dr = 420, 190, 30, -90, 50, 300
	x, y = x-x0, y-y0
	a, b, c := float64(dx*dx+dy*dy-dr*dr), x*dx+y*dy+r0*dr, x*x+y*y-r0*r0
	return paperStop((b - math.Sqrt(max(b*b-a*c, 0))) / a)
}

// paperStop puts the middle colour a little past the half.
func paperStop(t float64) float64 {
	const middle = 0.55
	if t < middle {
		return max(t, 0) / middle / 2
	}
	return min(0.5+(t-middle)/(1-middle)/2, 1)
}

// crossings are where the outline crosses the row y, from the left.
func crossings(points [][2]float64, y float64) (at []float64) {
	for i, p := range points {
		q := points[(i+1)%len(points)]
		if (p[1] > y) != (q[1] > y) {
			at = append(at, p[0]+(y-p[1])*(q[0]-p[0])/(q[1]-p[1]))
		}
	}
	slices.Sort(at)
	return at
}

// distances is how far each pixel of a picture lies from the lines, infinite
// beyond reach.
func distances(lines []segment, size image.Point, reach float64) []float64 {
	near := make([]float64, size.X*size.Y)
	for i := range near {
		near[i] = math.Inf(1)
	}
	for _, s := range lines {
		s.near(size, reach, func(i int, d float64) { near[i] = min(near[i], d) })
	}
	return near
}

// drawSeal draws the red seal with its Ok.
func drawSeal(pic *image.RGBA, scale float64) {
	wax := Colors{{217, 120, 90, 255}, {168, 67, 44, 255}, {124, 44, 28, 255}}
	r := image.Rect(int((SealX-SealR-10)*scale), int((SealY-SealR-10)*scale), int((SealX+SealR+10)*scale), int((SealY+SealR+10)*scale)).Intersect(pic.Rect)
	edge := func(x, y float64) float64 {
		turn := math.Atan2(y, x)
		return 37 + math.Sin(turn*5+1)*2.4 + math.Sin(turn*3)*2 - math.Hypot(x, y)
	}
	for v := r.Min.Y; v < r.Max.Y; v++ {
		for u := r.Min.X; u < r.Max.X; u++ {
			x, y := (float64(u)+0.5)/scale-SealX, (float64(v)+0.5)/scale-SealY
			o, far := pic.Pix[pic.PixOffset(u, v):], math.Hypot(x, y)
			over(o, color.RGBA{0, 0, 0, 170}, min(max((edge(x, y-3)+4)/8, 0), 1))
			over(o, wax[2], cover(edge(x, y)*scale))
			over(o, wax.at(math.Hypot(x+8, y+9)/44), cover((34-far)*scale))
			over(o, color.RGBA{231, 154, 124, 112}, cover((0.8-math.Abs(math.Hypot(x, y-1.4)-27))*scale))
			over(o, color.RGBA{92, 26, 14, 255}, cover((0.8-math.Abs(far-27))*scale))
		}
	}
	for _, l := range []struct {
		pen, down float64
		color     color.RGBA
	}{{3.8, 9, color.RGBA{74, 20, 10, 255}}, {2.6, 8, color.RGBA{243, 201, 160, 255}}} {
		word := Word{Text: "Ok", Scale: 1.2 * scale, Pen: l.pen, Colors: Colors{l.color, l.color, l.color}, Flat: true}
		letters, at := word.Draw()
		x, y := int(math.Round(SealX*scale-word.Width()/2))-at.X, int(math.Round((SealY+l.down)*scale))-at.Y
		for v := range letters.Rect.Dy() {
			for u := range letters.Rect.Dx() {
				if c := letters.RGBAAt(u, v); c.A > 0 && image.Pt(x+u, y+v).In(pic.Rect) {
					over(pic.Pix[pic.PixOffset(x+u, y+v):], l.color, float64(c.A)/255)
				}
			}
		}
	}
}
