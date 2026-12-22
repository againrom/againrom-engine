package ui

import (
	"image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// The editor's map and its marks are drawn again when the map, the camera or
// a view of them changes, and the kept picture of both is drawn whole on an
// idle frame and while the pointer moves.
func TestEditorMapDrawnAgainOnlyWhenItChanges(t *testing.T) {
	e, _ := newModesEditor(t, "plain")
	e.doc.Records[0].Player = 1
	unit := []MapEntity{{ID: uint32(e.doc.Records[0].Index), Cell: e.doc.Records[0].Cell}}
	e.doc.Viewer.SetEntities(unit)
	// The tiles animate by the clock, a redraw of its own on a slow machine.
	e.doc.Viewer.SetAnimated(false)
	var in ProbeInput
	ProbeSetInput(e, func() ProbeInput { return in })
	screen := ebiten.NewImage(1024, 768)
	defer screen.Dispose()
	frame := func() {
		if err := e.Update(); err != nil {
			t.Fatal(err)
		}
		e.drawPoints(screen)
	}
	area := e.mapArea()
	centre := image.Pt((area.Min.X+area.Max.X)/2, (area.Min.Y+area.Max.Y)/2)
	in.Canvas = Input{CursorX: centre.X, CursorY: centre.Y}
	frame()
	frame()
	v := e.doc.Viewer
	// whole counts the frames that drew the kept map and marks as they were.
	expect := func(what string, draws, terrain, whole int, step func()) {
		t.Helper()
		d, g, w := v.mapDraws, v.terrainDraws, v.mapReuses
		step()
		if v.mapDraws-d != draws || v.terrainDraws-g != terrain || v.mapReuses-w != whole {
			t.Fatalf("%s drew the map %d times, its terrain %d times and the kept picture whole %d times, want %d, %d and %d",
				what, v.mapDraws-d, v.terrainDraws-g, v.mapReuses-w, draws, terrain, whole)
		}
	}
	expect("idle frames", 0, 0, 3, func() {
		for range 3 {
			frame()
		}
	})
	expect("a moving pointer", 0, 0, 3, func() {
		for i := range 3 {
			in.Canvas = Input{CursorX: centre.X + 7*i, CursorY: centre.Y - 5*i}
			frame()
		}
	})
	expect("a camera move", 1, 1, 0, func() {
		v.cam.X += 3 * 32
		frame()
	})
	expect("an edit", 1, 0, 0, func() {
		next, err := e.open("edited")
		if err != nil {
			t.Fatal(err)
		}
		next.Records[0].Player = 1
		next.Viewer.SetEntities(append(unit, MapEntity{ID: 99, Cell: image.Pt(12, 12)}))
		if err := e.adoptEdit(next, nil); err != nil {
			t.Fatal(err)
		}
		frame()
	})
	expect("the player colours", 1, 0, 0, func() {
		if err := e.Key("playertint"); err != nil {
			t.Fatal(err)
		}
		frame()
	})
	expect("the grid", 0, 0, 0, func() {
		e.menuAct("grid")
		frame()
	})
	expect("idle frames after", 0, 0, 2, func() {
		frame()
		frame()
	})
}

// A camera move plans the map's art at most once more, for the whole map, and
// the planned quads are drawArt's own draws: their pictures, corners and
// blends, a shadow over the ground being black ink among the pictures.
func TestKeptMapArtFollowsTheCamera(t *testing.T) {
	x := newTintFixture(t)
	v := x.e.doc.Viewer
	v.SetEntities(append(v.entities, MapEntity{ID: 50, Cell: image.Pt(0, 0), Art: v.entities[0].Art, Frame: x.unit}))
	screen := ebiten.NewImage(1024, 768)
	defer screen.Dispose()
	x.e.drawPoints(screen)
	first := v.artPlans
	k := &v.mapKeep
	over, own := 0, 0
	for step, at := range [][3]float64{{0, 0, 1}, {-40, -70, 1}, {-33.4, -61.7, 1.25}, {-200, -200, 0.75}, {-90.5, -80.25, 0.6}} {
		v.cam.X, v.cam.Y, v.cam.Zoom = at[0], at[1], at[2]
		draws := v.mapDraws
		x.e.drawPoints(screen)
		if step > 0 && v.mapDraws != draws+1 || v.artPlans > first+1 {
			t.Fatalf("camera %v: map drawn %d times, art planned %d times", at, v.mapDraws-draws, v.artPlans-first)
		}
		direct, i := x.draw(), 0
		var b tileBatch
		for n := range k.art.quads {
			b.gather(screen)
			q := &k.art.quads[n]
			if q.gather(&b, v.cam); len(b.verts) == 0 {
				continue
			}
			if i >= len(direct.imgs) {
				t.Fatalf("camera %v: more quads than the %d draws", at, len(direct.imgs))
			}
			size := direct.imgs[i].Bounds().Size()
			for c, w := range b.verts {
				g, x, y := direct.geo[i], float64(c%2*size.X), float64(c/2*size.Y)
				px, py := g[0]*x+g[1]*y+g[2], g[3]*x+g[4]*y+g[5]
				if w.DstX != pixelThird(float32(px)) || w.DstY != pixelThird(float32(py)) {
					t.Fatalf("camera %v draw %d corner %d at %v,%v, want %v,%v", at, i, c, w.DstX, w.DstY, px, py)
				}
			}
			slot := k.tiles.slots[direct.imgs[i]]
			switch merged := direct.blend[i] == shadowBlend && q.blend != shadowBlend; {
			case q.src.Min != slot || q.ink[3] != direct.alpha[i]:
				t.Fatalf("camera %v draw %d: picture at %v ink %v, want %v and alpha %v", at, i, q.src, q.ink, slot, direct.alpha[i])
			case merged && q.ink == [4]float32{3: q.ink[3]}:
				over++
			case merged || q.blend != direct.blend[i]:
				t.Fatalf("camera %v draw %d blends %v with ink %v", at, i, q.blend, q.ink)
			case q.blend == shadowBlend:
				own++
			}
			i++
		}
		if i != len(direct.imgs) {
			t.Fatalf("camera %v: %d quads for %d draws", at, i, len(direct.imgs))
		}
	}
	if over == 0 || own == 0 {
		t.Fatalf("%d shadows over the ground and %d past it", over, own)
	}
}
