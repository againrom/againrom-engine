package terrain

import (
	"image"
	"image/color"
)

// ShroudLevels is the shroud table's row count: levels 0 to 16, where row L
// keeps (16-L)/16 of each packed channel (TERR-FOG-084).
const ShroudLevels = 17

// ShroudLevel is the shroud level of native pixel (i, y) of a terrain quad
// whose corners stand at rows yTL, yTR, yBL, yBR and carry the levels lv in
// the order TL, TR, BL, BR (TERR-FOG-037, TERR-FOG-083): spanRamp down
// column i's terrain span. A row outside the span takes the nearest span row.
// A column whose span is empty or folded (a cliff quad whose bottom edge lies
// above its top edge) is still painted by the terrain quad, so it takes the
// level of its top row rather than staying unshrouded; the second result is
// always true and remains so callers need not change.
func ShroudLevel(yTL, yTR, yBL, yBR int, lv [4]uint8, i, y int) (int, bool) {
	top, h := cellQuad{yTL: yTL, yTR: yTR, yBL: yBL, yBR: yBR}.span(i)
	h = max(h, 1)
	j := min(max(y-top, 0), h-1)
	return min(max(spanRamp(lv[0], lv[1], lv[2], lv[3], i, j, CellSize, h, 17, false), 0), ShroudLevels-1), true
}

// StepTexture is the step table as a CellSize by maxStepCount+1 picture for a
// shader: pixel (i, d) holds the forward walk's step count at column i of
// step count d in red and the mirrored walk's in green.
func StepTexture() *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, CellSize, maxStepCount+1))
	for d := 0; d <= maxStepCount; d++ {
		for i := 0; i < CellSize; i++ {
			dst.SetRGBA(i, d, color.RGBA{uint8(forwardSteps(d, i)), uint8(mirroredSteps(d, i)), 0, 255})
		}
	}
	return dst
}
