package ui

import (
	"image"
	"slices"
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
// blends, a shadow over the ground being black ink among the pictures. The
// unit the pointer lights is planned alone.
func TestKeptMapArtFollowsTheCamera(t *testing.T) {
	x := newTintFixture(t)
	v := x.e.doc.Viewer
	v.SetEntities(append(v.entities, MapEntity{ID: 50, Cell: image.Pt(0, 0), Art: v.entities[0].Art, Frame: x.unit}))
	screen := ebiten.NewImage(1024, 768)
	defer screen.Dispose()
	x.e.drawPoints(screen)
	first := v.artPlans
	k := &v.mapKeep
	over, own, lights := 0, 0, 0
	for step, at := range [][3]float64{{0, 0, 1}, {-40, -70, 1}, {-33.4, -61.7, 1.25}, {-200, -200, 0.75}, {-90.5, -80.25, 0.6}} {
		v.cam.X, v.cam.Y, v.cam.Zoom = at[0], at[1], at[2]
		draws := v.mapDraws
		v.hasCursor = false
		for i := 0; step > 1 && i < 1024*768/16 && v.litUnit() == 0; i++ {
			v.hasCursor, v.cursorX, v.cursorY = true, i%256*4, i/256*4
		}
		x.e.drawPoints(screen)
		if step > 0 && v.mapDraws != draws+1 || v.artPlans > first+1 {
			t.Fatalf("camera %v: map drawn %d times, art planned %d times", at, v.mapDraws-draws, v.artPlans-first)
		}
		direct, i := x.draw(), 0
		var b tileBatch
		for n := range k.art.quads {
			b.gather(screen)
			q := &k.art.quads[n]
			if lit, ok := k.art.litQuads[n]; ok && lit != *q {
				q = &lit
				lights++
			}
			if q.gather(&b, v.cam, image.Rectangle{}); len(b.verts) == 0 {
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
	if over == 0 || own == 0 || lights == 0 {
		t.Fatalf("%d shadows over the ground, %d past it and %d lit bodies", over, own, lights)
	}
}

// A camera drag moves the kept pictures and draws the uncovered strips alone:
// a strip gathers, in order, every quad of the whole map's draw that meets
// it, and a move by a part of a pixel draws the map whole.
func TestKeptMapMovesWithTheCamera(t *testing.T) {
	x := newTintFixture(t)
	v, k := x.e.doc.Viewer, &x.e.doc.Viewer.mapKeep
	screen := ebiten.NewImage(1024, 768)
	defer screen.Dispose()
	x.e.drawPoints(screen)
	x.e.drawPoints(screen)
	quads := func(band image.Rectangle) (out [][4]ebiten.Vertex) {
		k.band = band
		k.tiles.gather(screen)
		if !v.gatherCells() {
			t.Fatal("the cells are not planned")
		}
		for i := range k.art.quads {
			k.art.quads[i].gather(&k.tiles, v.cam, band)
		}
		k.band = image.Rectangle{}
		for q := range slices.Chunk(k.tiles.verts, 4) {
			out = append(out, [4]ebiten.Vertex(q))
		}
		k.tiles.gather(screen)
		return out
	}
	for _, by := range []image.Point{{7, 0}, {0, 12}, {-9, -4}, {30, -17}} {
		old := k.terrain.img
		v.cam.X, v.cam.Y = v.cam.X+float64(by.X), v.cam.Y+float64(by.Y)
		x.e.drawPoints(screen)
		if k.terrain.img == old || k.spare == nil || k.shown != v.keptView() {
			t.Fatalf("move %v drew the map whole", by)
		}
	}
	w, h := v.cam.ViewW, v.cam.ViewH
	for _, r := range []image.Rectangle{image.Rect(0, 0, w, 12), image.Rect(0, h-9, w, h), image.Rect(0, 12, 7, h), image.Rect(w-30, 0, w, h)} {
		var want [][4]ebiten.Vertex
		for _, q := range quads(image.Rectangle{}) {
			s := screenRect{X: float64(q[0].DstX), Y: float64(q[0].DstY)}
			x1, y1 := s.X, s.Y
			for _, c := range q {
				s.X, s.Y = min(s.X, float64(c.DstX)), min(s.Y, float64(c.DstY))
				x1, y1 = max(x1, float64(c.DstX)), max(y1, float64(c.DstY))
			}
			if x1 > float64(r.Min.X) && y1 > float64(r.Min.Y) && s.X < float64(r.Max.X) && s.Y < float64(r.Max.Y) {
				want = append(want, q)
			}
		}
		got := quads(r)
		for _, q := range want {
			i := slices.Index(got, q)
			if i < 0 {
				t.Fatalf("strip %v leaves out a quad at %v,%v or draws it out of order", r, q[0].DstX, q[0].DstY)
			}
			got = got[i+1:]
		}
	}
	old, draws := k.terrain.img, v.terrainDraws
	for i := 0; i < w*h/16 && v.litUnit() == 0; i++ {
		v.hasCursor, v.cursorX, v.cursorY = true, i%(w/4)*4, i/(w/4)*4
	}
	x.e.drawPoints(screen)
	if k.lit == 0 || k.shown != v.keptView() || k.terrain.img != old || v.terrainDraws != draws {
		t.Fatal("a unit lit by the pointer drew the map whole")
	}
	v.cam.X += 0.5
	x.e.drawPoints(screen)
	if k.terrain.key != k.terrainKey || k.shown.x != v.cam.X {
		t.Fatal("a move by half a pixel kept the picture before it")
	}
}
