// Command png2spr256 packs PNG frames into one .256 sprite sheet.
//
//	png2spr256 -o out.256 [-palette pal.png|pal.pal] frame0.png [frame1.png ...]
//
// Each PNG argument is one frame; frame sizes may differ. -o is required and
// is the only file written, and an output path naming an input is refused.
// Paletted frames sharing one palette keep it and their indices; otherwise a
// palette is built from the frames' distinct opaque colours, with more than
// 256 refused. -palette forces a palette from a PNG or JASC-PAL text file.
// Alpha 0 is transparent; partial alpha is refused. One line on stdout names
// the frame count, size and palette source; refusals use stderr, non-zero.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"againrom/pkg/formats/spr256"
	"againrom/pkg/namefold"
)

const maxColors = 256

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("png2spr256", flag.ContinueOnError)
	flags.SetOutput(stderr)
	outPath := flags.String("o", "", "output .256 path (required)")
	palettePath := flags.String("palette", "", "forced palette .png or JASC-PAL .pal")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	inputs := flags.Args()
	if *outPath == "" || len(inputs) == 0 {
		fmt.Fprintln(stderr, "usage: png2spr256 -o out.256 [-palette pal.png|pal.pal] frame0.png [frame1.png ...]")
		return 2
	}
	for _, in := range inputs {
		if samePath(*outPath, in) {
			fmt.Fprintf(stderr, "png2spr256: -o %s is an input frame; refusing to overwrite it\n", *outPath)
			return 1
		}
	}
	if *palettePath != "" && samePath(*outPath, *palettePath) {
		fmt.Fprintf(stderr, "png2spr256: -o %s is the palette input; refusing to overwrite it\n", *outPath)
		return 1
	}

	sheet, source, err := build(inputs, *palettePath)
	if err != nil {
		fmt.Fprintln(stderr, "png2spr256:", err)
		return 1
	}
	encoded, err := spr256.Encode(sheet)
	if err != nil {
		fmt.Fprintln(stderr, "png2spr256:", err)
		return 1
	}
	if err := os.WriteFile(*outPath, encoded, 0o644); err != nil {
		fmt.Fprintln(stderr, "png2spr256:", err)
		return 1
	}
	fmt.Fprintf(stdout, "%d frames, %d bytes, palette: %s\n", len(sheet.Frames), len(encoded), source)
	return 0
}

// build decodes every frame and chooses one palette: a forced file, the shared
// palette of paletted frames, or one built from the frames' opaque colours.
func build(paths []string, palettePath string) (*spr256.Sprite, string, error) {
	imgs := make([]image.Image, len(paths))
	paletted := make([]*image.Paletted, len(paths))
	allPaletted := true
	for i, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, "", fmt.Errorf("frame %d (%s): %w", i, p, err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, "", fmt.Errorf("frame %d (%s): %w", i, p, err)
		}
		imgs[i] = img
		if pi, ok := img.(*image.Paletted); ok {
			paletted[i] = pi
		} else {
			allPaletted = false
		}
	}

	if palettePath != "" {
		colors, err := loadPalette(palettePath)
		if err != nil {
			return nil, "", err
		}
		s, err := forcePalette(imgs, colors, palettePath)
		if err != nil {
			return nil, "", err
		}
		return s, palettePath, nil
	}
	if allPaletted && samePalettes(paletted) {
		s, err := sharedPalette(paletted)
		if err != nil {
			return nil, "", err
		}
		return s, "shared PNG palette", nil
	}
	s, err := builtPalette(imgs)
	if err != nil {
		return nil, "", err
	}
	return s, "built from frames", nil
}

func samePath(a, b string) bool {
	if aa, err := filepath.Abs(a); err == nil {
		if bb, err := filepath.Abs(b); err == nil {
			if aa == bb || (runtime.GOOS == "windows" && namefold.HostEqual(aa, bb)) {
				return true
			}
		}
	}
	ia, errA := os.Stat(a)
	ib, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(ia, ib)
}

// nrgba converts a colour to straight alpha, where A 0 is transparent and
// A 255 is opaque.
func nrgba(c color.Color) color.NRGBA {
	return color.NRGBAModel.Convert(c).(color.NRGBA)
}

func rgbKey(c color.NRGBA) uint32 { return colorKey(c.R, c.G, c.B) }

func colorKey(r, g, b uint8) uint32 {
	return uint32(r)<<16 | uint32(g)<<8 | uint32(b)
}

// wholePixel is the colour of c in 8 bits a channel and whether it is opaque.
// It refuses partial alpha and an opaque colour of 16 bits a channel that no
// colour of 8 bits equals.
func wholePixel(c color.Color) (color.NRGBA, bool, error) {
	n := nrgba(c)
	r, g, b, a := c.RGBA()
	switch {
	case a == 0:
		return n, false, nil
	case a != 0xffff && a%0x101 == 0:
		return n, false, fmt.Errorf("alpha %d is neither transparent (0) nor opaque (255)", n.A)
	case a != 0xffff:
		return n, false, fmt.Errorf("16-bit alpha %d is neither transparent (0) nor opaque (65535)", a)
	case r%0x101 != 0 || g%0x101 != 0 || b%0x101 != 0:
		return n, false, fmt.Errorf("16-bit colour (%d,%d,%d) has no equal of 8 bits a channel; save the picture with 8 bits a channel", r, g, b)
	}
	return n, true, nil
}

// opaquePixel reads one frame pixel, naming a refused one by frame and x,y.
func opaquePixel(img image.Image, frame, x, y int) (color.NRGBA, bool, error) {
	b := img.Bounds()
	c, opaque, err := wholePixel(img.At(b.Min.X+x, b.Min.Y+y))
	if err != nil {
		return c, false, fmt.Errorf("frame %d pixel (%d,%d): %w", frame, x, y, err)
	}
	return c, opaque, nil
}

func frameSize(img image.Image) (int, int) {
	b := img.Bounds()
	return b.Dx(), b.Dy()
}

func palettesEqual(a, b color.Palette) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if nrgba(a[i]) != nrgba(b[i]) {
			return false
		}
	}
	return true
}

func samePalettes(ps []*image.Paletted) bool {
	if len(ps) == 0 || len(ps[0].Palette) > maxColors {
		return false
	}
	for _, p := range ps[1:] {
		if !palettesEqual(ps[0].Palette, p.Palette) {
			return false
		}
	}
	return true
}

// sharedPalette keeps the shared palette and each pixel's own index.
func sharedPalette(ps []*image.Paletted) (*spr256.Sprite, error) {
	palette := make([]spr256.Color, len(ps[0].Palette))
	for i, c := range ps[0].Palette {
		n := nrgba(c)
		palette[i] = spr256.Color{R: n.R, G: n.G, B: n.B}
	}
	frames := make([]spr256.Frame, len(ps))
	for fi, img := range ps {
		w, h := frameSize(img)
		pixels := make([]spr256.Pixel, w*h)
		b := img.Bounds()
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				idx := img.Pix[img.PixOffset(b.Min.X+x, b.Min.Y+y)]
				c := nrgba(img.Palette[idx])
				if c.A == 0 {
					continue
				}
				if c.A != 0xff {
					return nil, fmt.Errorf("frame %d pixel (%d,%d): alpha %d is neither transparent (0) nor opaque (255)", fi, x, y, c.A)
				}
				pixels[y*w+x] = spr256.Pixel{Index: idx, Opaque: true}
			}
		}
		frames[fi] = spr256.Frame{Width: w, Height: h, Pixels: pixels}
	}
	return &spr256.Sprite{HasPalette: true, Palette: palette, Frames: frames}, nil
}

// builtPalette collects the frames' distinct opaque colours in first-seen order.
func builtPalette(imgs []image.Image) (*spr256.Sprite, error) {
	frames := make([][]color.NRGBA, len(imgs))
	for fi, img := range imgs {
		w, h := frameSize(img)
		px := make([]color.NRGBA, w*h)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				c, opaque, err := opaquePixel(img, fi, x, y)
				if err != nil {
					return nil, err
				}
				if opaque {
					px[y*w+x] = c
				}
			}
		}
		frames[fi] = px
	}
	pal, overflow := spr256.BuildPalette(frames, 0, spr256.FirstSeen)
	if overflow != nil {
		fi, x, y := 0, 0, 0
		found := false
		for i, img := range imgs {
			w, h := frameSize(img)
			for yy := 0; yy < h && !found; yy++ {
				for xx := 0; xx < w; xx++ {
					p := frames[i][yy*w+xx]
					if p.A != 0 && p.R == overflow.R && p.G == overflow.G && p.B == overflow.B {
						fi, x, y, found = i, xx, yy, true
						break
					}
				}
			}
			if found {
				break
			}
		}
		return nil, fmt.Errorf("frames carry more than %d distinct colours (no quantising); frame %d pixel (%d,%d) is #%02x%02x%02x",
			maxColors, fi, x, y, overflow.R, overflow.G, overflow.B)
	}
	out := make([]spr256.Frame, len(imgs))
	for fi, img := range imgs {
		w, h := frameSize(img)
		pixels := make([]spr256.Pixel, w*h)
		for k, p := range frames[fi] {
			if p.A != 0 {
				pixels[k] = spr256.OpaquePixel(pal.Index(p))
			}
		}
		out[fi] = spr256.Frame{Width: w, Height: h, Pixels: pixels}
	}
	return &spr256.Sprite{HasPalette: true, Palette: pal.Entries, Frames: out}, nil
}

// forcePalette resolves every opaque frame pixel by colour against colors.
func forcePalette(imgs []image.Image, colors []spr256.Color, source string) (*spr256.Sprite, error) {
	index := make(map[uint32]int, len(colors))
	for i, c := range colors {
		key := colorKey(c.R, c.G, c.B)
		if _, ok := index[key]; !ok {
			index[key] = i
		}
	}
	frames := make([]spr256.Frame, len(imgs))
	for fi, img := range imgs {
		w, h := frameSize(img)
		pixels := make([]spr256.Pixel, w*h)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				c, opaque, err := opaquePixel(img, fi, x, y)
				if err != nil {
					return nil, err
				}
				if !opaque {
					continue
				}
				idx, ok := index[rgbKey(c)]
				if !ok {
					return nil, fmt.Errorf("frame %d pixel (%d,%d): colour #%02x%02x%02x is not in the forced palette %s",
						fi, x, y, c.R, c.G, c.B, source)
				}
				pixels[y*w+x] = spr256.OpaquePixel(uint8(idx))
			}
		}
		frames[fi] = spr256.Frame{Width: w, Height: h, Pixels: pixels}
	}
	return &spr256.Sprite{HasPalette: true, Palette: colors, Frames: frames}, nil
}

// loadPalette reads a forced palette from a PNG or a JASC-PAL text file.
func loadPalette(path string) ([]spr256.Color, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("palette %s: %w", path, err)
	}
	switch namefold.Host(filepath.Ext(path)) {
	case ".png":
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("palette %s: %w", path, err)
		}
		colors, err := paletteFromPNG(img)
		if err != nil {
			return nil, fmt.Errorf("palette %s: %w", path, err)
		}
		return colors, nil
	case ".pal":
		colors, err := parseJASCPal(data)
		if err != nil {
			return nil, fmt.Errorf("palette %s: %w", path, err)
		}
		return colors, nil
	default:
		return nil, fmt.Errorf("palette %s: unsupported palette file (want .png or .pal)", path)
	}
}

func paletteFromPNG(img image.Image) ([]spr256.Color, error) {
	if p, ok := img.(*image.Paletted); ok {
		if len(p.Palette) > maxColors {
			return nil, fmt.Errorf("palette has %d colours, want at most %d", len(p.Palette), maxColors)
		}
		out := make([]spr256.Color, len(p.Palette))
		for i, c := range p.Palette {
			n := nrgba(c)
			out[i] = spr256.Color{R: n.R, G: n.G, B: n.B}
		}
		return out, nil
	}
	var out []spr256.Color
	seen := map[uint32]bool{}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c, opaque, err := wholePixel(img.At(x, y))
			if err != nil {
				return nil, fmt.Errorf("pixel (%d,%d): %w", x-b.Min.X, y-b.Min.Y, err)
			}
			if !opaque {
				continue
			}
			key := rgbKey(c)
			if seen[key] {
				continue
			}
			if len(out) >= maxColors {
				return nil, fmt.Errorf("palette image carries more than %d distinct colours", maxColors)
			}
			seen[key] = true
			out = append(out, spr256.Color{R: c.R, G: c.G, B: c.B})
		}
	}
	return out, nil
}

// parseJASCPal reads JASC-PAL text: two header lines, a count, then count
// "R G B" triples, every channel in 0..255 and at most 256 entries.
func parseJASCPal(data []byte) ([]spr256.Color, error) {
	tokens := strings.Fields(string(data))
	if len(tokens) < 3 {
		return nil, fmt.Errorf("JASC-PAL: %d field(s), want a header and a count", len(tokens))
	}
	if tokens[0] != "JASC-PAL" {
		return nil, fmt.Errorf("JASC-PAL: first field is %q, want %q", tokens[0], "JASC-PAL")
	}
	if tokens[1] != "0100" {
		return nil, fmt.Errorf("JASC-PAL: version is %q, want %q", tokens[1], "0100")
	}
	count, err := strconv.Atoi(tokens[2])
	if err != nil {
		return nil, fmt.Errorf("JASC-PAL: colour count %q is not a number", tokens[2])
	}
	if count < 0 || count > maxColors {
		return nil, fmt.Errorf("JASC-PAL: colour count %d, want 0 to %d", count, maxColors)
	}
	if want := 3 + 3*count; len(tokens) != want {
		return nil, fmt.Errorf("JASC-PAL: %d field(s) for %d colours, want %d", len(tokens), count, want)
	}
	out := make([]spr256.Color, count)
	for i := range out {
		var rgb [3]uint8
		for ch := range 3 {
			token := tokens[3+3*i+ch]
			v, err := strconv.Atoi(token)
			if err != nil || v < 0 || v > 255 {
				return nil, fmt.Errorf("JASC-PAL: colour %d channel %d is %q, want 0 to 255", i, ch, token)
			}
			rgb[ch] = uint8(v)
		}
		out[i] = spr256.Color{R: rgb[0], G: rgb[1], B: rgb[2]}
	}
	return out, nil
}
