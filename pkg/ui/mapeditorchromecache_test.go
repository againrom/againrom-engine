package ui

import (
	"bytes"
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

// worldMapPageHost is a workspace host whose World map page draws a map.
type worldMapPageHost struct {
	*modesWorkspace
	world *InspectionWorldMap
}

func (h *worldMapPageHost) WorkspaceFields(scope string) []InspectionField {
	if scope != ModWorldMapScope {
		return h.modesWorkspace.WorkspaceFields(scope)
	}
	return []InspectionField{
		{Key: "mission", Label: "Mission", Value: 20, Choices: []InspectionChoice{{Value: 20, Label: "20 Crossing"}}},
		{Key: "map", Label: "Map", Text: true, TextValue: "20 10,10", WorldMap: h.world},
	}
}

// The chrome is composed again only when what its parts draw changed:
// composing it twice with no change composes it once, a change composes it
// again with the pixels a fresh composition draws, and a step of the World
// map page's path preview redraws the canvas view alone. The map layer
// behind a window of the chrome is drawn again only when the map changes; the
// Mod mode draws no map.
func TestEditorChromeComposesOnlyWhenItsInputsChange(t *testing.T) {
	e, _ := newModesEditor(t, "workspace")
	picture := image.NewRGBA(image.Rect(0, 0, 640, 480))
	for i := range picture.Pix {
		picture.Pix[i] = 255
	}
	picture.Set(100, 100, color.RGBA{R: 200, G: 100, B: 50, A: 255})
	world := &InspectionWorldMap{Picture: picture}
	e.doc.Edits = &worldMapPageHost{modesWorkspace: e.doc.Edits.(*modesWorkspace), world: world}
	e.Layout(1280, 800)
	if err := e.Key("package"); err != nil {
		t.Fatal(err)
	}
	turnTo(t, e, modPageWorldMap)
	pic, _, calls, _, step := e.chromePicture()
	if len(calls) == 0 {
		t.Fatal("the chrome captured no text")
	}
	composed := e.chromeComposes
	for range 3 {
		again, _, _, _, next := e.chromePicture()
		if e.chromeComposes != composed {
			t.Fatal("the unchanged chrome was composed again")
		}
		if next.gen != step.gen || !bytes.Equal(again.Pix, pic.Pix) {
			t.Fatal("the unchanged chrome is not the settled one")
		}
	}

	canvas := e.chromeCanvasFrames
	stepped := cloneRGBA(picture)
	stepped.Set(101, 120, color.RGBA{R: 200, G: 100, B: 50, A: 255})
	world.Picture = stepped
	e.refreshModFields()
	moved, _, _, _, next := e.chromePicture()
	if e.chromeComposes != composed || e.chromeCanvasFrames != canvas+1 {
		t.Fatalf("a map step composed the chrome %d times and redrew the canvas %d times, want 0 and 1",
			e.chromeComposes-composed, e.chromeCanvasFrames-canvas)
	}
	if next.gen == step.gen {
		t.Fatal("the canvas step settled no text anew")
	}
	if fresh := e.ChromeImage(); !bytes.Equal(moved.Pix, fresh.Pix) {
		t.Fatal("the canvas step draws other pixels than a fresh composition")
	}
	blend := cloneRGBA(stepped)
	blend.SetRGBA(120, 130, color.RGBA{})
	world.Picture = blend
	e.refreshModFields()
	blended, _, _, _, _ := e.chromePicture()
	if fresh := e.ChromeImage(); !bytes.Equal(blended.Pix, fresh.Pix) {
		t.Fatal("a canvas step with a translucent pixel draws other pixels than a fresh composition")
	}

	composed = e.chromeComposes + e.chromePartFrames
	turnTo(t, e, modPageFields)
	changed, _, _, _, _ := e.chromePicture()
	if e.chromeComposes+e.chromePartFrames != composed+1 {
		t.Fatalf("the changed chrome was drawn %d times, want 1", e.chromeComposes+e.chromePartFrames-composed)
	}
	if fresh := e.ChromeImage(); !bytes.Equal(changed.Pix, fresh.Pix) {
		t.Fatal("the changed chrome draws other pixels than a fresh composition")
	}
	turnTo(t, e, modPageWorldMap)

	screen := ebiten.NewImage(1280, 800)
	defer screen.Dispose()
	v := e.doc.Viewer
	if e.drawPoints(screen); v.mapDraws != 0 {
		t.Fatalf("the Mod mode drew the unseen map %d times", v.mapDraws)
	}
	e.doc.Edits.(*worldMapPageHost).status = ModStatus{}
	e.loadObject()
	e.drawPoints(screen)
	e.drawPoints(screen)
	if v.mapKeep.marked.img == nil {
		t.Fatal("the start window over the map kept no map frame")
	}
	draws, reuses := v.mapDraws, v.mapReuses
	for range 3 {
		e.drawPoints(screen)
	}
	if v.mapDraws != draws || v.mapReuses != reuses+3 {
		t.Fatalf("an unchanged map behind the window drew %d times and was reused %d times, want 0 and 3",
			v.mapDraws-draws, v.mapReuses-reuses)
	}
	v.grid.Tiles[0] ^= 1
	e.drawPoints(screen)
	if v.mapDraws != draws+1 {
		t.Fatal("a changed map was not drawn again")
	}
}

// A frame whose chrome is the picture and text the last frame settled is not
// settled again: the second call answers the first call's upload.
func TestMapEditorChromeSettledOnceWhileUnchanged(t *testing.T) {
	e, _ := selectedTextEditor(t, panelFont(), image.Pt(1280, 800))
	_, _, calls, _, first := e.chromePicture()
	if len(calls) == 0 {
		t.Fatal("fixture chrome captured no text")
	}
	for range 3 {
		_, _, _, _, again := e.chromePicture()
		if again.gen != first.gen {
			t.Fatal("an unchanged chrome was settled again")
		}
	}
}

// Every kind of change the chrome shows settles it again, and the settled
// frame is the exact frame a fresh composition gives.
func TestMapEditorChromeSettledAgainOnEachChange(t *testing.T) {
	e, _ := selectedTextEditor(t, panelFont(), image.Pt(1280, 800))
	size := e.window
	changes := []struct {
		name string
		do   func()
	}{
		{"a panel opens", func() {
			if err := e.Key("reportpanel"); err != nil {
				t.Fatal(err)
			}
		}},
		{"a prompt opens", func() {
			if err := e.Key("saveas"); err != nil {
				t.Fatal(err)
			}
		}},
		{"text is typed", func() { e.TextInput("ab") }},
		{"the caret moves", func() {
			if err := e.Key("left"); err != nil {
				t.Fatal(err)
			}
		}},
		{"the pointer hovers a bar button", func() {
			r := e.barEntries()[0].rect
			e.Pointer(Input{CursorX: r.Min.X + 2, CursorY: r.Min.Y + 2}, time.Now())
		}},
		{"the window resizes", func() { e.Layout(1024, 768); size = e.window }},
		{"the prompt closes", func() {
			if err := e.Key("escape"); err != nil {
				t.Fatal(err)
			}
		}},
	}
	_, _, _, _, last := e.chromePicture()
	for _, c := range changes {
		c.do()
		pic, _, _, _, step := e.chromePicture()
		if step.gen == last.gen {
			t.Fatalf("%s: the chrome was not settled again", c.name)
		}
		fresh := e.ChromeImage()
		if string(pic.Pix) != string(fresh.Pix) || pic.Bounds().Size() != size {
			t.Fatalf("%s: the chrome is not what a fresh composition draws", c.name)
		}
		assertEditorPanelUpload(t, e, size.Y)
		_, _, _, _, again := e.chromePicture()
		if again.gen != step.gen {
			t.Fatalf("%s: the changed chrome was settled twice", c.name)
		}
		last = step
	}
}

type countedUnitHost struct {
	*personSettingsProbe
	builds int
}

func (h *countedUnitHost) UnitSettings(index int, values []InspectionFieldValue) (MapEntity, []InspectionField, *InspectionUnitPreview, error) {
	h.builds++
	entity, fields, pic, err := h.personSettingsProbe.UnitSettings(index, values)
	for _, v := range values {
		for i := range fields {
			if v.Text && fields[i].Key == v.Key {
				fields[i].TextValue = v.TextValue
			}
		}
	}
	return entity, fields, pic, err
}

// Typing three characters into the unit window's name builds the preview once,
// after the typing pauses; the typed text is in the field at once.
func TestEditorUnitNameTypingBuildsPreviewAfterPause(t *testing.T) {
	e, host := popupEditor(t)
	_ = e.Open("popups")
	counted := &countedUnitHost{personSettingsProbe: &personSettingsProbe{&settingsPreviewProbe{popupHost: host}}}
	e.doc.Edits = counted
	selectUnitFull(e, 0, false)
	_ = e.Key("field")
	e.objectSpec()
	name := -1
	for i, f := range e.obj.fields {
		if f.Key == "name" {
			name = i
		}
	}
	if name < 0 || !e.obj.fields[name].Text {
		t.Fatal("the unit window has no name field")
	}
	e.obj.focus = name
	base := counted.builds
	typed := "" // the first letter replaces the name the field opened with
	for _, s := range []string{"x", "y", "z"} {
		e.TextInput(s)
		typed += s
		e.objectSpec()
		if e.obj.buf[name] != typed {
			t.Fatalf("typed text %q is not in the field: %q", typed, e.obj.buf[name])
		}
	}
	if counted.builds != base {
		t.Fatalf("the preview was built %d times while typing", counted.builds-base)
	}
	time.Sleep(450 * time.Millisecond)
	e.objectSpec()
	e.objectSpec()
	if counted.builds != base+1 {
		t.Fatalf("the preview was built %d times after the pause, want 1", counted.builds-base)
	}
}
