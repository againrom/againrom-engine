package starterart

import (
	"image"
	"math"
	"runtime"
	"sync"

	"againrom/pkg/random"
)

// Glow names the colour of the light behind the frame.
type Glow int

const (
	Violet Glow = iota
	Turquoise
)

// glowColors are the dark, the middle and the bright of a glow.
var glowColors = [2][3][3]float64{
	Violet:    {{14, 2, 20}, {158, 22, 176}, {250, 190, 250}},
	Turquoise: {{4, 10, 34}, {16, 132, 140}, {178, 246, 236}},
}

// raySteps is how many directions the rays are kept for, once around.
const raySteps = 1440

// rays is the brightness of the light in each direction, from a fixed seed.
var rays = sync.OnceValue(func() []float64 {
	source := random.NewGo(7)
	next := func() float64 { return float64(source.Raw()) / (random.RandMax + 1) }
	f, most := make([]float64, raySteps), 0.0
	for range 150 {
		at, wide, high := int(next()*raySteps), 2+next()*next()*34, 0.25+next()*0.75
		for i := -int(3 * wide); i < int(3*wide); i++ {
			f[((at+i)%raySteps+raySteps)%raySteps] += high * math.Exp(-float64(i*i)/(wide*wide))
		}
	}
	for _, v := range f {
		most = max(most, v)
	}
	for i := range f {
		f[i] /= most
	}
	return f
})

// DrawGlow is the light on a picture w wide and h high: a bright ring and rays
// around the centre, scale pixels to one of the page.
func DrawGlow(c Glow, w, h int, scale float64) *image.RGBA {
	pic := image.NewRGBA(image.Rect(0, 0, w, h))
	f, colors := rays(), glowColors[c]
	line := func(y int) {
		// A little noise keeps the dark from showing steps.
		noise := uint32(y)*2654435761 + 1
		for x := range w {
			dx, dy := (float64(x)+0.5-float64(w)/2)/scale/1.18, (float64(y)+0.5-float64(h)/2)/scale
			far := math.Hypot(dx, dy)
			turn := (math.Atan2(dy, dx)/(2*math.Pi) + 0.5) * raySteps
			i := int(turn)
			part := turn - float64(i)
			ray := f[i%raySteps]*(1-part) + f[(i+1)%raySteps]*part
			ray += (0.42 - ray) * math.Exp(-far/55)
			light := 0.38*math.Exp(-(far-70)*(far-70)/4900) + 0.2*math.Exp(-far*far/3000) +
				0.92*math.Exp(-max(0, far-60)/125)*min(1, 0.3+far/130)*(0.16+1.2*ray)
			light = min(light, 1)
			noise ^= noise << 13
			noise ^= noise >> 17
			noise ^= noise << 5
			grain := (float64(noise%1024)/1024 - 0.5) * 5
			o := pic.PixOffset(x, y)
			for n := range 3 {
				v := colors[0][n] + (colors[1][n]-colors[0][n])*light/0.62
				if light > 0.62 {
					v = colors[1][n] + (colors[2][n]-colors[1][n])*(light-0.62)/0.38
				}
				pic.Pix[o+n] = uint8(min(max(v+grain, 0), 255))
			}
			pic.Pix[o+3] = 255
		}
	}
	var wait sync.WaitGroup
	for n := range runtime.GOMAXPROCS(0) {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for y := n; y < h; y += runtime.GOMAXPROCS(0) {
				line(y)
			}
		}()
	}
	wait.Wait()
	return pic
}
