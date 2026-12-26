package starterart

import (
	"image"
	"math"
	"slices"
)

// soft is the coverage of the shape m: its edge pixels half shown.
func soft(m mask) plane { return m.plane().blur(0.8) }

// parchment cuts a sheet of parchment out of a blurred room. The room is smooth,
// the sheet and its border are not. A cord that hangs over the edge goes, and so
// does what is left of the room.
func parchment(pic *image.RGBA) *image.RGBA {
	p := planesOf(pic)
	around := p.most.blur(3)
	rough := p.mask(func(i int) bool { return math.Abs(p.most.v[i]-around.v[i]) > 8 }).closed(3)
	edge := p.mask(func(i int) bool { return i < p.w || i >= p.w*(p.h-1) || i%p.w == 0 || i%p.w == p.w-1 })
	room := rough.not().or(edge).parts(4, func(part []int) bool {
		return slices.ContainsFunc(part, func(i int) bool { return edge.on[i] })
	})
	return under(pic, soft(room.not().opened(13).pieces(p.w*p.h/2).shrink(1)))
}

// goldLogo cuts golden letters with a line of blue ones out of golden rays.
// The letters are redder than the rays at any brightness, and a dark line
// parts the two. A smooth ray of the letters' colour has no highlight near.
func goldLogo(pic *image.RGBA) *image.RGBA {
	p := planesOf(pic)
	r, g := p.r.blur(0.8), p.g.blur(0.8)
	light := p.mask(func(i int) bool { return p.r.v[i] > 200 }).pieces(12).grow(8)
	red := p.mask(func(i int) bool {
		return light.on[i] && r.v[i] > 1.5*(g.v[i]+4) && p.r.v[i] > 60 && p.r.v[i]-p.b.v[i] > 40
	}).opened(1)
	near := red.grow(2)
	yellow := p.mask(func(i int) bool {
		return p.r.v[i] > 205 && p.g.v[i] > 130 && (p.r.v[i] > 238 || near.on[i])
	})
	letters := red.or(yellow).pieces(150).closed(2).filled(160)
	letters = letters.opened(2).or(letters.and(yellow.grow(1))).pieces(250)
	around := p.most.blur(14)
	line := p.mask(func(i int) bool {
		return p.b.v[i] > p.r.v[i]+14 && p.b.v[i] > 100 && p.most.v[i] > around.v[i]+12
	}).pieces(20)
	// A stroke of the line is thin and has a bright edge, a ray behind it neither.
	edge := p.mask(func(i int) bool { return p.b.v[i] > 170 }).grow(3)
	line = line.and(line.opened(2).not()).and(edge).pieces(12).closed(1)
	return under(pic, soft(letters.or(line).grow(1)))
}

// stoneLogo cuts golden letters with a green dragon out of green stone. Gold is
// redder than the stone; the dragon has no red at all, which the stone has.
func stoneLogo(pic *image.RGBA) *image.RGBA {
	p := planesOf(pic)
	r, g, b := p.r.blur(0.8), p.g.blur(0.8), p.b.blur(0.8)
	dragon := p.mask(func(i int) bool {
		return r.v[i] < 0.3*g.v[i] && g.v[i] > 26 && b.v[i] > 0.1*g.v[i] ||
			b.v[i] > 0.42*g.v[i] && p.g.v[i] > 1.2*p.r.v[i] && p.g.v[i] > 90
	}).closed(1).opened(1).pieces(200)
	gold := p.mask(func(i int) bool {
		return r.v[i] > 1.18*g.v[i] && b.v[i] < 0.7*r.v[i] && p.most.v[i] > 62 || p.r.v[i] > 190 && p.r.v[i] > p.g.v[i]
	}).pieces(40)
	m := gold.or(dragon).closed(2).filled(130)
	// The ground of an ornament is black or dark brown, the shaded stone seen
	// through a letter green.
	m = m.or(m.not().parts(4, func(part []int) bool {
		sum, green := 0.0, 0.0
		for _, i := range part {
			sum += p.most.v[i]
			green += p.g.v[i] - p.r.v[i]
		}
		n := float64(len(part))
		return n < 600 && (sum < 8*n || sum < 28*n && green < -n)
	}))
	return under(pic, soft(m.parts(8, func(part []int) bool {
		bright := 0
		for _, i := range part {
			if p.r.v[i] > 165 && p.r.v[i] > 1.2*p.g.v[i] {
				bright++
			}
		}
		return len(part) >= 120 && bright >= 25
	}).grow(1)))
}

// misty reports a picture that is green over all.
func misty(pic *image.RGBA) bool {
	red, green := 0, 0
	for i := 0; i < len(pic.Pix); i += 4 {
		red += int(pic.Pix[i])
		green += int(pic.Pix[i+1])
	}
	return green*4 > red*5
}

// blueLogo cuts blue letters with golden edges out of grey stone: the stone
// has little colour and no sharp edge.
func blueLogo(pic *image.RGBA) *image.RGBA {
	p := planesOf(pic)
	grey := newPlane(p.w, p.h, func(i int) float64 { return (p.r.v[i] + p.g.v[i] + p.b.v[i]) / 3 }).blur(1)
	at := func(x, y int) float64 { return grey.v[min(max(y, 0), p.h-1)*p.w+min(max(x, 0), p.w-1)] }
	m := p.mask(func(i int) bool {
		least, x, y := min(p.r.v[i], p.g.v[i], p.b.v[i]), i%p.w, i/p.w
		edge := math.Hypot(at(x+1, y)-at(x-1, y), at(x, y+1)-at(x, y-1)) / 2
		return p.most.v[i]-least > 0.28*p.most.v[i] && p.most.v[i] > 70 || edge > 17
	})
	return under(pic, soft(m.closed(2).filled(60).pieces(220)))
}

// steelLogo cuts blue and golden letters with grey ornament out of green mist:
// only the mist is greener than it is blue or red.
func steelLogo(pic *image.RGBA) *image.RGBA {
	p := planesOf(pic)
	r, g, b := p.r.blur(0.7), p.g.blur(0.7), p.b.blur(0.7)
	steel := func(i int) bool { return b.v[i] > g.v[i]-6 && p.most.v[i] > 70 }
	gold := func(i int) bool { return p.r.v[i] > 0.6*p.g.v[i] && p.most.v[i] > 44 }
	m := p.mask(func(i int) bool {
		dark := b.v[i] > g.v[i]-7 && r.v[i] > g.v[i]-14 && p.most.v[i] > 20
		return steel(i) || gold(i) || dark
	}).pieces(18).closed(1).filled(60).parts(8, func(part []int) bool {
		bright := 0
		for _, i := range part {
			if p.most.v[i] > 120 && (steel(i) || p.r.v[i] > p.g.v[i]) {
				bright++
			}
		}
		return len(part) >= 40 && bright >= 12
	})
	return under(pic, soft(m.grow(1)))
}

// frameSide is how wide the arcs at the sides of the frame are, frameLean how
// far its middle lies right of the picture's, twice, and paleBlue the least blue
// of the English release's gold.
const (
	frameSide = 95
	frameLean = 2
	paleBlue  = 43
)

// frameOf cuts the golden frame out of the menu picture. The Russian gold holds
// almost no blue where the dark curtain behind it holds some; the English gold
// is paler and its blue never falls under paleBlue, which the curtain reaches
// only in a smooth light at the edge of the picture. The plates of the buttons,
// which the index picture plates marks, are left out with their rims.
func frameOf(pic *image.RGBA, plates *image.Paletted) *image.RGBA {
	p := planesOf(pic)
	light := p.mask(func(i int) bool {
		if p.b.v[i] < 0.2*p.r.v[i] || p.g.v[i] > 0.66*p.r.v[i] || p.r.v[i] < 60 {
			return false
		}
		for _, o := range []int{i - 1, i + 1, i - p.w, i + p.w} {
			if o >= 0 && o < len(p.r.v) && math.Abs(p.r.v[o]-p.r.v[i]) > 9 {
				return false
			}
		}
		return true
	}).parts(4, func(part []int) bool {
		for _, i := range part {
			if i < p.w {
				return len(part) > 200
			}
		}
		return false
	}).grow(2)
	gold := newPlane(p.w, p.h, func(i int) float64 {
		r, g, b := p.r.v[i], p.g.v[i], p.b.v[i]
		if r < 112 && b > 0.055*r+1 && g < 0.47*r || b > 0.22*r && g < 0.75*r && b < paleBlue {
			return 0
		}
		if b >= paleBlue {
			if light.on[i] && g < 0.66*r {
				return 0
			}
			return 40
		}
		return max(r-3.5*b-6, (g-45)*1.2)
	})
	plate := newMask(p.w, p.h, func(i int) bool {
		x, y := i%p.w, i/p.w
		return x < plates.Rect.Dx() && y < plates.Rect.Dy() && plates.Pix[y*plates.Stride+x] != 0
	}).grow(5)
	gems := p.mask(func(i int) bool { return p.g.v[i] > 1.2*p.r.v[i] && p.g.v[i] > 30 }).closed(6).filled(400).pieces(400)
	shape := p.mask(func(i int) bool { return gold.v[i] > 26 && !plate.on[i] }).closed(1).filled(120).or(gems.and(plate.not())).pieces(200)
	near, inner := shape.grow(1), shape.shrink(1)
	cover := newPlane(p.w, p.h, func(i int) float64 {
		switch {
		case !near.on[i]:
			return 0
		case inner.on[i]:
			return 1
		}
		return min(max((gold.v[i]-14)/26, 0), 1)
	})
	// The thin arcs at the sides run into the dark on one side only: each takes
	// its outline from the other.
	return under(pic, newPlane(p.w, p.h, func(i int) float64 {
		x, y := i%p.w, i/p.w
		if o := p.w + frameLean - x; o < p.w && (x < frameSide || x >= p.w-frameSide) {
			return max(cover.v[i], cover.v[y*p.w+o])
		}
		return cover.v[i]
	}).blur(0.55))
}
