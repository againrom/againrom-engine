package mapedit_test

import (
	"bytes"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
)

// The settings reach the plane: DefaultRelief and the zero value draw one
// relief from one source, and hills only over an even height stay between
// that height and the upper limit inside the edge ring.
func TestRandomHeightsTakeTheSettings(t *testing.T) {
	a, b := terrainMap(t), terrainMap(t)
	if _, err := a.RandomizeHeights(source(3), mapedit.Relief{}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.RandomizeHeights(source(3), mapedit.DefaultRelief()); err != nil || !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Fatalf("the defaults differ from the zero value (%v)", err)
	}
	r := mapedit.DefaultRelief()
	r.Hollows, r.FromEven, r.Even, r.High = 0, true, 40, 50
	if _, err := a.RandomizeHeights(source(3), r); err != nil {
		t.Fatal(err)
	}
	m, err := alm.Open(a.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	w, h := a.GridSize()
	band, raised := a.Band(mapedit.PlaneHeight), 0
	for y := band; y < h-band; y++ {
		for x := band; x < w-band; x++ {
			v := int(m.Altitudes[y*w+x])
			if v < 40 || v > 50 {
				t.Fatalf("height %d at %d,%d is outside 40..50", v, x, y)
			}
			if v > 40 {
				raised++
			}
		}
	}
	if raised == 0 {
		t.Fatal("no hill was raised")
	}
	r.SizeFrom, r.SizeTo = 9, 8
	if _, err := a.RandomizeHeights(source(3), r); err == nil {
		t.Fatal("a size from above its to was taken")
	}
}
