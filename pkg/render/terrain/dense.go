package terrain

import "image"

// DensePicture is a mod's picture of several pixels a side for one of the
// install's. A density is that number: 2 or 4.
type DensePicture interface {
	Density() int
	// Frame is a fresh copy of frame i at density, a divisor of Density: each
	// pixel the mean of the opaque ones it stands for. It is nil when the
	// picture cannot be read or holds no such frame.
	Frame(i, density int) *image.RGBA
}

// DenseSlot is the dense picture of the strip in tiles[i], nil with none.
func (t *Tileset) DenseSlot(i int) DensePicture {
	if t == nil || i < 0 || i >= len(t.Dense) {
		return nil
	}
	return t.Dense[i]
}

// MaxDensity is the highest density a slot's picture has, 1 with no dense one.
func (t *Tileset) MaxDensity() int {
	d := 1
	if t == nil {
		return d
	}
	for _, p := range t.Dense {
		if p != nil {
			d = max(d, p.Density())
		}
	}
	return d
}
