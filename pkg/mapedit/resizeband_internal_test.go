package mapedit

import (
	"testing"

	"againrom/pkg/formats/alm"
)

// Every old cell keeps its height and object byte wherever a grow or a shrink
// puts it, the second game's band included; the planes are written raw.
func TestResizeKeepsEveryOldCellInTheBand(t *testing.T) {
	for _, f := range []alm.Format{alm.FirstFormat, alm.SecondFormat} {
		base, err := NewMap(alm.NewMapSpec{Width: 32, Height: 32, Tile: 0x11, Altitude: 64, Format: f})
		if err != nil {
			t.Fatal(err)
		}
		fr := base.locate()
		heights, objects := make([]byte, 32*32), make([]byte, 32*32)
		for i := range heights {
			heights[i] = byte(i%97 + 1)
			if i%5 == 0 {
				objects[i] = 1
			}
		}
		hp := fr.required(alm.TypeAltitude)
		ed := edit{replace(hp.payloadOff, base.data[hp.payloadOff:hp.payloadOff+len(heights)], heights)}
		if op, ok := fr.at(alm.TypeOverlay); ok {
			ed = append(ed, replace(op.payloadOff, base.data[op.payloadOff:op.payloadOff+len(objects)], objects))
		}
		base.apply(ed)
		old, err := base.Map()
		if err != nil {
			t.Fatal(err)
		}
		sizes := [][3]int{}
		for anchor := range 9 {
			sizes = append(sizes, [3]int{40, 48, anchor})
		}
		sizes = append(sizes, [3]int{24, 20, 4}, [3]int{20, 24, 0})
		for _, s := range sizes {
			e := base.Clone()
			rep, err := e.Resize(Resize{Width: s[0], Height: s[1], Anchor: Anchor{X: s[2] % 3, Y: s[2] / 3}, Crop: true})
			if err != nil {
				t.Fatal(f, s, err)
			}
			m, err := e.Map()
			if err != nil {
				t.Fatal(err)
			}
			for y := range s[1] {
				for x := range s[0] {
					ox, oy := x-rep.Offset.X, y-rep.Offset.Y
					if ox < 0 || oy < 0 || ox >= 32 || oy >= 32 {
						continue
					}
					i, j := y*s[0]+x, oy*32+ox
					if m.Altitudes[i] != old.Altitudes[j] || m.Overlay[i] != old.Overlay[j] {
						t.Fatalf("format %d, %d x %d anchor %d: cell %d,%d holds %d/%d, the old cell %d,%d %d/%d",
							f, s[0], s[1], s[2], x, y, m.Altitudes[i], m.Overlay[i], ox, oy, old.Altitudes[j], old.Overlay[j])
					}
				}
			}
		}
	}
}
