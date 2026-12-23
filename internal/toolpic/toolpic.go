// Package toolpic is what the developer tools share about pictures: writing a
// PNG, reading an installed BMP, and matching one picture inside another.
package toolpic

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"runtime"
	"sync"

	"againrom/pkg/formats/bmp"
	"againrom/pkg/intmath"
)

// WritePNG creates path, encodes img into it and reports the first failure,
// the close included.
func WritePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// Source is what a picture is read from.
type Source interface {
	ReadFile(string) ([]byte, error)
}

// ReadBMP reads and decodes the picture at addr, naming it in a failure.
func ReadBMP(src Source, addr string) (*bmp.Image, error) {
	raw, err := src.ReadFile(addr)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", addr, err)
	}
	im, err := bmp.Decode(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", addr, err)
	}
	return im, nil
}

// Pic is a decoded picture at full opacity and its count of pure black pixels.
type Pic struct {
	Img   *image.RGBA
	Black int
}

// W is the picture's width.
func (p Pic) W() int { return p.Img.Bounds().Dx() }

// H is the picture's height.
func (p Pic) H() int { return p.Img.Bounds().Dy() }

// Read is ReadBMP as a Pic.
func Read(src Source, addr string) (Pic, error) {
	im, err := ReadBMP(src, addr)
	if err != nil {
		return Pic{}, err
	}
	out := Pic{Img: im.RGBA()}
	for _, c := range im.Pix {
		if c == (bmp.Color{}) {
			out.Black++
		}
	}
	return out, nil
}

// MatchTolerance is the largest summed channel difference of a matched pixel.
const MatchTolerance = 12

// Separation is how far from the best placement the next best one is sought.
const Separation = 4

// Diff is the absolute difference of two channels.
func Diff(a, b uint8) int { return intmath.Abs(int(a) - int(b)) }

// Score counts patch's non-black pixels placed at (ox, oy) of dst, and those
// of them that match.
func Score(dst, patch *image.RGBA, ox, oy int) (matched, total int) {
	pw, ph := patch.Bounds().Dx(), patch.Bounds().Dy()
	for y := 0; y < ph; y++ {
		po := y * patch.Stride
		do := (oy+y)*dst.Stride + ox*4
		for x := 0; x < pw; x++ {
			pr, pg, pb := patch.Pix[po], patch.Pix[po+1], patch.Pix[po+2]
			po += 4
			if pr == 0 && pg == 0 && pb == 0 {
				do += 4
				continue
			}
			total++
			d := Diff(pr, dst.Pix[do]) + Diff(pg, dst.Pix[do+1]) + Diff(pb, dst.Pix[do+2])
			do += 4
			if d <= MatchTolerance {
				matched++
			}
		}
	}
	return matched, total
}

// Correlation is one patch's best placement in one destination and the best
// fraction anywhere at least Separation pixels away from it.
type Correlation struct {
	At       image.Point
	Fraction float64
	Next     float64
	NextAt   image.Point
	Total    int
}

// Correlate searches every offset at which patch fits inside dst.
func Correlate(dst, patch *image.RGBA) Correlation {
	maxX := dst.Bounds().Dx() - patch.Bounds().Dx()
	maxY := dst.Bounds().Dy() - patch.Bounds().Dy()
	if maxX < 0 || maxY < 0 {
		return Correlation{}
	}
	frac := make([][]float64, maxY+1)
	_, total := Score(dst, patch, 0, 0)
	var wg sync.WaitGroup
	sem := make(chan struct{}, runtime.NumCPU())
	for y := 0; y <= maxY; y++ {
		wg.Add(1)
		sem <- struct{}{}
		go func(y int) {
			defer wg.Done()
			defer func() { <-sem }()
			r := make([]float64, maxX+1)
			for x := 0; x <= maxX; x++ {
				m, t := Score(dst, patch, x, y)
				if t > 0 {
					r[x] = float64(m) / float64(t)
				}
			}
			frac[y] = r
		}(y)
	}
	wg.Wait()
	out := Correlation{Fraction: -1, Next: -1, Total: total}
	for y, r := range frac {
		for x, f := range r {
			if f > out.Fraction {
				out.Fraction, out.At = f, image.Pt(x, y)
			}
		}
	}
	for y, r := range frac {
		for x, f := range r {
			if intmath.Abs(x-out.At.X) <= Separation && intmath.Abs(y-out.At.Y) <= Separation {
				continue
			}
			if f > out.Next {
				out.Next, out.NextAt = f, image.Pt(x, y)
			}
		}
	}
	return out
}

// MaskBoxes answers each colour code's bounding box in mask coordinates and
// its pixel count.
func MaskBoxes(mask *image.Paletted) (map[uint8]image.Rectangle, map[uint8]int) {
	boxes := map[uint8]image.Rectangle{}
	counts := map[uint8]int{}
	b := mask.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := mask.ColorIndexAt(x, y)
			counts[c]++
			p := image.Rect(x, y, x+1, y+1)
			if r, ok := boxes[c]; ok {
				boxes[c] = r.Union(p)
			} else {
				boxes[c] = p
			}
		}
	}
	return boxes, counts
}
