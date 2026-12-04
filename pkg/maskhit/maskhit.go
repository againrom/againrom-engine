// Package maskhit is the one hit test over a paletted mask: the raw palette
// index under a point selects the data row that names that index. It imports
// only the standard library and holds no fact of any screen.
package maskhit

import "image"

// Lookup answers the first row whose key is index, and whether there is one.
func Lookup[R any](rows []R, index int, key func(R) int) (R, bool) {
	for _, r := range rows {
		if key(r) == index {
			return r, true
		}
	}
	var none R
	return none, false
}

// At answers the first row keyed by the raw index of mask under p. The index is
// read straight from the pixel, never through the palette. A nil mask, a point
// outside the mask and an index no row names answer false.
func At[R any](mask *image.Paletted, p image.Point, rows []R, key func(R) int) (R, bool) {
	if mask == nil || !p.In(mask.Bounds()) {
		var none R
		return none, false
	}
	return Lookup(rows, int(mask.ColorIndexAt(p.X, p.Y)), key)
}
