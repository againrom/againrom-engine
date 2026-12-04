package terrain_test

import (
	"testing"

	"againrom/pkg/render/terrain"
)

// The unit light is the identity row at every corner, so the interpolated level
// must come out as that row at every pixel of every span a sloped cell draws,
// or the unshaded composite would move.
func TestUnitLightLevelIsIdentityAtEverySpanPixel(t *testing.T) {
	const identity = terrain.LevelCount - 32
	for s := 1; s <= 600; s++ {
		for j := 0; j < s; j++ {
			for _, i := range []int{0, 1, 17, 31} {
				if got := terrain.InterpSpan(identity, identity, identity, identity, i, j, terrain.CellSize, s); got != identity {
					t.Fatalf("span %d row %d column %d: level %d, want %d", s, j, i, got, identity)
				}
			}
		}
	}
}
