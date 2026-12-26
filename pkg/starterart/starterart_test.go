package starterart

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"testing"
)

type files map[string][]byte

func (f files) ReadFile(name string) ([]byte, error) {
	if data, ok := f[name]; ok {
		return data, nil
	}
	return nil, fmt.Errorf("%s: no such file", name)
}

// bmp24 is a bitmap of w by h pixels.
func bmp24(w, h int, at func(x, y int) color.RGBA) []byte {
	stride := (3*w + 3) &^ 3
	var b bytes.Buffer
	b.WriteString("BM")
	for _, v := range []any{uint32(54 + stride*h), uint32(0), uint32(54), uint32(40), int32(w), int32(h), uint16(1), uint16(24),
		uint32(0), uint32(stride * h), int32(0), int32(0), uint32(0), uint32(0)} {
		_ = binary.Write(&b, binary.LittleEndian, v)
	}
	for y := h - 1; y >= 0; y-- {
		row := make([]byte, stride)
		for x := range w {
			c := at(x, y)
			row[3*x], row[3*x+1], row[3*x+2] = c.B, c.G, c.R
		}
		b.Write(row)
	}
	return b.Bytes()
}

// TestReadLogoCutsTheTitle cuts a golden bar out of a made picture of green
// stone: the bar stays with its colour, the stone and the mark below the title
// go, and the first picture an install holds wins.
func TestReadLogoCutsTheTitle(t *testing.T) {
	stone, gold, bright := color.RGBA{27, 51, 5, 255}, color.RGBA{180, 120, 20, 255}, color.RGBA{250, 200, 60, 255}
	bar, mark := image.Rect(200, 100, 400, 140), image.Rect(200, 420, 400, 450)
	src := files{"main/graphics/allods.bmp": bmp24(640, 480, func(x, y int) color.RGBA {
		switch p := image.Pt(x, y); {
		case p.In(bar.Inset(10)) || p.In(mark):
			return bright
		case p.In(bar):
			return gold
		}
		return stone
	})}
	logo, err := ReadLogo(src, First)
	if err != nil {
		t.Fatal(err)
	}
	if size := logo.Rect.Size(); size.X < bar.Dx() || size.X > bar.Dx()+12 || size.Y < bar.Dy() || size.Y > bar.Dy()+12 {
		t.Fatalf("the cut is %v, want the bar of %v with a soft edge", size, bar.Size())
	}
	middle := logo.Rect.Min.Add(logo.Rect.Size().Div(2))
	if got := logo.RGBAAt(middle.X, middle.Y); got != bright {
		t.Errorf("the middle of the bar is %v, want %v", got, bright)
	}
	if got := logo.RGBAAt(logo.Rect.Min.X, logo.Rect.Min.Y); got.A > 64 {
		t.Errorf("the corner of the cut is %v, want it clear", got)
	}
	if _, err := ReadLogo(files{}, First); err == nil {
		t.Error("an install without a picture gave a logo")
	}
}
