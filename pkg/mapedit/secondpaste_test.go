package mapedit_test

import (
	"bytes"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
)

// A paste on a second-game map writes the height and object planes only inside
// the 8-cell edge ring, as the brushes of those planes do, and carries each
// object byte as it stands: the game reads every nonzero byte alike.
func TestSecondMapPasteKeepsTheEdgeRingAndCarriesObjects(t *testing.T) {
	const side = 24
	raw := secondPlanesMap()
	e, err := mapedit.New(raw)
	if err != nil {
		t.Fatal(err)
	}
	p := mapedit.Patch{W: side, H: side,
		Tiles: make([]uint16, side*side), Heights: bytes.Repeat([]byte{9}, side*side), Objects: bytes.Repeat([]byte{5}, side*side)}
	for i := range p.Tiles {
		p.Tiles[i] = 0x0102
	}
	if changed, err := e.PastePatch(p, mapedit.Cell{}); err != nil || !changed {
		t.Fatalf("paste: %v %v", changed, err)
	}
	was, err := alm.OpenFormat(raw, alm.SecondFormat)
	if err != nil {
		t.Fatal(err)
	}
	got, err := alm.OpenFormat(e.Bytes(), alm.SecondFormat)
	if err != nil {
		t.Fatalf("the pasted map does not decode: %v", err)
	}
	for i := range was.Altitudes {
		if inBand(i) {
			if got.Altitudes[i] != 9 || got.Overlay[i] != 5 {
				t.Fatalf("cell (%d,%d) inside the ring holds height %d and object %d, want 9 and 5", i%side, i/side, got.Altitudes[i], got.Overlay[i])
			}
			continue
		}
		if got.Altitudes[i] != was.Altitudes[i] || got.Overlay[i] != was.Overlay[i] {
			t.Fatalf("cell (%d,%d) in the edge ring changed: height %d object %d", i%side, i/side, got.Altitudes[i], got.Overlay[i])
		}
	}
	if at := 12*side + 12; got.Tiles[at] != 0x0102 {
		t.Fatalf("the tile plane holds %#x inside the ring, want the pasted word", got.Tiles[at])
	}
}

// A paste that lies wholly in the edge ring writes no height or object byte.
func TestSecondMapPasteInTheEdgeRingWritesNoHeightOrObject(t *testing.T) {
	const side = 24
	e, err := mapedit.New(secondPlanesMap())
	if err != nil {
		t.Fatal(err)
	}
	before, err := alm.OpenFormat(e.Bytes(), alm.SecondFormat)
	if err != nil {
		t.Fatal(err)
	}
	p := mapedit.Patch{W: 4, H: 4, Tiles: make([]uint16, 16), Heights: bytes.Repeat([]byte{9}, 16), Objects: bytes.Repeat([]byte{5}, 16)}
	if _, err := e.PastePatch(p, mapedit.Cell{X: 2, Y: 2}); err != nil {
		t.Fatal(err)
	}
	after, err := alm.OpenFormat(e.Bytes(), alm.SecondFormat)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after.Altitudes, before.Altitudes) || !bytes.Equal(after.Overlay, before.Overlay) {
		t.Fatalf("a paste in the edge ring wrote a height or object byte (side %d)", side)
	}
}
