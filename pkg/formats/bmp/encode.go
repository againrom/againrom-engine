package bmp

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"

	"againrom/pkg/formats/pal"
)

// EncodePaletted keeps the colour table and indices of img.
func EncodePaletted(img *image.Paletted) ([]byte, error) {
	return Encode(img)
}

// Encode writes a paletted image at 8 bits or another image at 24 bits over black.
// Rows run bottom-up, each padded to four bytes.
func Encode(img image.Image) ([]byte, error) {
	r := img.Bounds()
	w, h := r.Dx(), r.Dy()
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("bmp: %dx%d picture", w, h)
	}
	bits := BitsPerPixel
	var table color.Palette
	indexed, ok := img.(*image.Paletted)
	if ok {
		bits, table = IndexedBitsPerPixel, indexed.Palette
		if len(table) < 1 || len(table) > maxPalette {
			return nil, fmt.Errorf("bmp: %d palette entries, want 1 to %d", len(table), maxPalette)
		}
	}
	n := len(table)
	stride := (w*(bits/8) + 3) &^ 3
	off := HeaderLen + n*pal.EntrySize
	out := make([]byte, off+stride*h)
	le := binary.LittleEndian
	out[0], out[1] = 'B', 'M'
	le.PutUint32(out[2:], uint32(len(out)))
	le.PutUint32(out[10:], uint32(off))
	le.PutUint32(out[14:], infoHeaderLen)
	le.PutUint32(out[18:], uint32(w))
	le.PutUint32(out[22:], uint32(h))
	le.PutUint16(out[26:], 1)
	le.PutUint16(out[28:], uint16(bits))
	le.PutUint32(out[34:], uint32(stride*h))
	le.PutUint32(out[46:], uint32(n))
	for i, c := range table {
		v := color.NRGBAModel.Convert(c).(color.NRGBA)
		copy(out[HeaderLen+i*pal.EntrySize:], []byte{v.B, v.G, v.R, 0})
	}
	for y := range h {
		row := out[off+(h-1-y)*stride:]
		for x := range w {
			if !ok {
				red, green, blue, _ := img.At(r.Min.X+x, r.Min.Y+y).RGBA()
				row[3*x], row[3*x+1], row[3*x+2] = byte(blue>>8), byte(green>>8), byte(red>>8)
				continue
			}
			k := indexed.Pix[y*indexed.Stride+x]
			if int(k) >= n {
				return nil, fmt.Errorf("bmp: pixel (%d,%d) index %d outside the %d-entry palette", x, y, k, n)
			}
			row[x] = k
		}
	}
	return out, nil
}
