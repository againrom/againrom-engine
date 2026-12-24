package terrain

import "image"

// sackRise is how far a sack's picture stands above its cell's ground point
// (R2-ENGINE-6023).
const sackRise = 4

// SackPlace returns one sack's placement: StaticAnchor called with the
// canvas equal to the drawn frame's own size and the centre equal to that
// canvas's centre, so the frame's centre pixel lands sackRise above the
// cell's ground point.
//
// lift is this cell's own height (0 in the flat geometry) and originY the
// render's vertical origin, both handed straight to StaticAnchor exactly as
// UnitPlace hands them over: one cell's flat and displaced placements differ
// by exactly -(lift+originY) in Y and by zero in X.
//
// The returned placement carries no Class and no Mirror: a sack neither
// animates nor reflects.
func SackPlace(col, row int, f *StaticFrame, lift, originY int) (StaticPlacement, bool) {
	if f == nil {
		return StaticPlacement{}, false
	}
	destX, destY, anchorX, anchorY := StaticAnchor(
		col, row, f.Width, f.Height, f.Width/2, f.Height/2, f.Width, f.Height, lift+sackRise, originY)
	return StaticPlacement{
		Cell:    image.Point{X: col, Y: row},
		TopLeft: image.Point{X: destX, Y: destY},
		Anchor:  image.Point{X: anchorX, Y: anchorY},
		Frame:   f,
	}, true
}
