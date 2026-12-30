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

// DenseFrame is one frame of a dense picture.
type DenseFrame struct {
	Picture DensePicture
	Index   int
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

// MaxDensity is the highest density a class's sheets have, 1 with no dense
// one. A sheet is dense whole, so its first frame answers for it.
func (s *StructureSet) MaxDensity() int {
	d := 1
	if s == nil {
		return d
	}
	for _, c := range s.Classes {
		if c == nil || len(c.Frames) == 0 || c.Frames[0] == nil {
			continue
		}
		for _, f := range []*StaticFrame{c.Frames[0], c.Frames[0].Boundary} {
			if f != nil && f.Dense != nil {
				d = max(d, f.Dense.Picture.Density())
			}
		}
	}
	return d
}
