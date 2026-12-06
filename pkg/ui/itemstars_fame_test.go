package ui

import (
	"image"
	"testing"

	"againrom/pkg/formats/fame"
	"againrom/pkg/random"
)

func firstPointAfter(draws int) image.Point {
	r := random.MSVC{State: random.OriginalStartSeed}
	for i := 0; i < draws; i++ {
		r.Rand()
	}
	x := int(r.Rand()/0x1ff) + 8
	y := int(r.Rand()/0x1ff) + 8
	return image.Pt(x, y)
}

// With the default hall's nine draws taken first, the first grid begins at
// draw 10 of seed 1; seeded mode ignores them.
func TestOriginalItemStarGridsFollowHallFallbackDraws(t *testing.T) {
	defer SetOriginalItemStars(false)
	lead := func(r *random.MSVC) { fame.DefaultRecords(nil, r.Rand) }
	SetOriginalItemStarsAfter(true, lead)
	if got, want := itemStarFields[0].points[0], firstPointAfter(9); got != want {
		t.Fatalf("first point %v, want %v", got, want)
	}
	SetOriginalItemStarsAfter(true, nil)
	if got, want := itemStarFields[0].points[0], firstPointAfter(0); got != want {
		t.Fatalf("first point %v, want %v", got, want)
	}
	SetOriginalItemStars(false)
	want := itemStarGrids(0, nil)
	SetOriginalItemStarsAfter(false, lead)
	if itemStarFields != want {
		t.Fatal("seeded grids changed by the fallback draws")
	}
}
