package starterart

import (
	"image"
	"math"
)

// mask marks pixels of a w wide and h high picture.
type mask struct {
	w, h int
	on   []bool
}

func newMask(w, h int, at func(i int) bool) mask {
	m := mask{w, h, make([]bool, w*h)}
	for i := range m.on {
		m.on[i] = at(i)
	}
	return m
}

func (m mask) not() mask { return newMask(m.w, m.h, func(i int) bool { return !m.on[i] }) }
func (m mask) and(o mask) mask {
	return newMask(m.w, m.h, func(i int) bool { return m.on[i] && o.on[i] })
}
func (m mask) or(o mask) mask {
	return newMask(m.w, m.h, func(i int) bool { return m.on[i] || o.on[i] })
}
func (m mask) shrink(r int) mask { return m.not().grow(r).not() }
func (m mask) closed(r int) mask { return m.grow(r).shrink(r) }
func (m mask) opened(r int) mask { return m.shrink(r).grow(r) }
func (m mask) filled(most int) mask {
	return m.or(m.not().parts(4, func(p []int) bool { return len(p) <= most }))
}
func (m mask) pieces(least int) mask {
	return m.parts(8, func(p []int) bool { return len(p) >= least })
}

// grow marks every pixel with a marked one at most r columns and rows away.
func (m mask) grow(r int) mask {
	pass := func(in []bool, n, lines, step, line int) []bool {
		out := make([]bool, len(in))
		for l := range lines {
			until := -1
			for i := -r; i < n; i++ {
				if i+r < n && in[l*line+(i+r)*step] {
					until = i + 2*r
				}
				if i >= 0 && i <= until {
					out[l*line+i*step] = true
				}
			}
		}
		return out
	}
	return mask{m.w, m.h, pass(pass(m.on, m.w, m.h, 1, m.w), m.h, m.w, m.w, 1)}
}

// parts is m without the connected parts keep refuses. Pixels touch over 4
// sides, or over 8 with the corners.
func (m mask) parts(sides int, keep func(pixels []int) bool) mask {
	out := newMask(m.w, m.h, func(int) bool { return false })
	seen := make([]bool, len(m.on))
	var part []int
	for i, on := range m.on {
		if !on || seen[i] {
			continue
		}
		part, seen[i] = append(part[:0], i), true
		for n := 0; n < len(part); n++ {
			x, y := part[n]%m.w, part[n]/m.w
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					u, v := x+dx, y+dy
					if u < 0 || v < 0 || u >= m.w || v >= m.h || sides == 4 && dx != 0 && dy != 0 {
						continue
					}
					if j := v*m.w + u; m.on[j] && !seen[j] {
						seen[j] = true
						part = append(part, j)
					}
				}
			}
		}
		if keep(part) {
			for _, j := range part {
				out.on[j] = true
			}
		}
	}
	return out
}

// plane is one number for each pixel.
type plane struct {
	w, h int
	v    []float64
}

func newPlane(w, h int, at func(i int) float64) plane {
	p := plane{w, h, make([]float64, w*h)}
	for i := range p.v {
		p.v[i] = at(i)
	}
	return p
}

// plane is 1 where m is marked.
func (m mask) plane() plane {
	return newPlane(m.w, m.h, func(i int) float64 {
		if m.on[i] {
			return 1
		}
		return 0
	})
}

// blur is p under a Gaussian of deviation s; the edge pixels go on outwards.
func (p plane) blur(s float64) plane {
	r := int(3*s + 1)
	k, sum := make([]float64, 2*r+1), 0.0
	for i := range k {
		k[i] = math.Exp(-float64((i-r)*(i-r)) / (2 * s * s))
		sum += k[i]
	}
	pass := func(in []float64, n, lines, step, line int) []float64 {
		out := make([]float64, len(in))
		for l := range lines {
			for i := range n {
				t := 0.0
				for j, w := range k {
					t += w * in[l*line+min(max(i+j-r, 0), n-1)*step]
				}
				out[l*line+i*step] = t / sum
			}
		}
		return out
	}
	return plane{p.w, p.h, pass(pass(p.v, p.w, p.h, 1, p.w), p.h, p.w, p.w, 1)}
}

// planes are the colours of a picture, and the largest of the three.
type planes struct {
	w, h          int
	r, g, b, most plane
}

func planesOf(pic *image.RGBA) planes {
	w, h := pic.Rect.Dx(), pic.Rect.Dy()
	ch := func(n int) plane {
		return newPlane(w, h, func(i int) float64 { return float64(pic.Pix[i/w*pic.Stride+i%w*4+n]) })
	}
	p := planes{w: w, h: h, r: ch(0), g: ch(1), b: ch(2)}
	p.most = newPlane(w, h, func(i int) float64 { return max(p.r.v[i], p.g.v[i], p.b.v[i]) })
	return p
}

func (p planes) mask(at func(i int) bool) mask { return newMask(p.w, p.h, at) }

// under is pic seen through the coverage a, 0 to 1, cut to the pixels it
// shows; nil when it shows none. It is premultiplied, as image.RGBA is.
func under(pic *image.RGBA, a plane) *image.RGBA {
	var box image.Rectangle
	out := image.NewRGBA(image.Rect(0, 0, a.w, a.h))
	for i, v := range a.v {
		if v = min(v, 1); v < 1.0/255 {
			continue
		}
		x, y := i%a.w, i/a.w
		box = box.Union(image.Rect(x, y, x+1, y+1))
		from, to := pic.Pix[y*pic.Stride+x*4:], out.Pix[y*out.Stride+x*4:]
		for c := range 3 {
			to[c] = uint8(float64(from[c]) * v)
		}
		to[3] = uint8(255 * v)
	}
	if box.Empty() {
		return nil
	}
	return out.SubImage(box).(*image.RGBA)
}
