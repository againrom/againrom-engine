package terrain

import (
	"image"
	"image/color"
)

// DensePicture is a mod's picture of several pixels a side for one of the
// install's. A density is that number: 2 or 4.
type DensePicture interface {
	Density() int
	// Frame is a fresh copy of frame i at density, a divisor of Density: each
	// pixel the mean of those it stands for, premultiplied. table colours the
	// indices of a picture that has them, nil for its own colours. It is nil
	// when the picture cannot be read or holds no such frame.
	Frame(i, density int, table *[256]color.RGBA) *image.RGBA
}

// DenseFrame is one frame of a dense picture, in the colours of Table, nil for
// the picture's own. Two frames are the same picture where they share a table.
type DenseFrame struct {
	Picture DensePicture
	Index   int
	Table   *[256]color.RGBA
}

// Recoloured is d through table.
func (d *DenseFrame) Recoloured(table *[256]color.RGBA) *DenseFrame {
	if d == nil {
		return nil
	}
	return &DenseFrame{Picture: d.Picture, Index: d.Index, Table: table}
}

// DenseSlot is the dense picture of the strip in tiles[i], nil with none.
func (t *Tileset) DenseSlot(i int) DensePicture {
	if t == nil || i < 0 || i >= len(t.Dense) {
		return nil
	}
	return t.Dense[i]
}
