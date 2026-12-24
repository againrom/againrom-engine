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

	// The original's own command: the first drawn cell is column 8, row 8, the
	// second the row below; the ring keeps its heights (ALM-409).
	j := terrainMap(t)
	before, err := alm.Open(j.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	draws := []int{0, 32767}
	next := func(n int) int {
		v := 6 * 2730 // no change
		if len(draws) > 0 {
			v, draws = draws[0], draws[1:]
		}
		return v
	}
	if _, err := j.RandomizeHeights(next, mapedit.Relief{Jitter: true}); err != nil {
		t.Fatal(err)
	}
	after, err := alm.Open(j.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	for i, v := range after.Altitudes {
		want := int(before.Altitudes[i])
		switch i {
		case 8*w + 8:
			want -= 6
		case 9*w + 8:
			want += 6
		}
		if int(v) != want {
			t.Fatalf("height %d at %d,%d, want %d", v, i%w, i/w, want)
		}
	}
}
