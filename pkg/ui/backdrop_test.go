package ui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"image"
	"image/color"
	"testing"

	"againrom/pkg/render/terrain"
)

// backdropView is the drawable area every case below measures against. It is
// not the design space: the map screen fills the window, so the rectangle the
// dim covers is the camera's and has nothing to do with the notice's letterbox.
const backdropViewW, backdropViewH = 1024, 768

// backdropViewer is a map-screen viewer that CAN draw a notice: a synthetic
// grid, a font, and a camera sized like a window.
func backdropViewer(t *testing.T) *Viewer {
	t.Helper()
	v, err := NewViewer("b", grid(60, 60), &terrain.Tileset{})
	if err != nil {
		t.Fatalf("NewViewer: %v", err)
	}
	v.SetFont(panelFont())
	layoutViewport(v, backdropViewW, backdropViewH)
	return v
}

// backdropFontless is the same viewer with no font — the state a front-end whose
// lettering failed to load is in, and AC-8's subject.
func backdropFontless(t *testing.T) *Viewer {
	t.Helper()
	v, err := NewViewer("b", grid(60, 60), &terrain.Tileset{})
	if err != nil {
		t.Fatalf("NewViewer: %v", err)
	}
	layoutViewport(v, backdropViewW, backdropViewH)
	return v
}

// AC-6 — a notice open yields one dim over the WHOLE drawable area, in the
// authored colour. The rectangle is hand-written from the two constants above,
// never read back off the camera.
func TestAnOpenNoticeDimsTheWholeView(t *testing.T) {
	v := backdropViewer(t)
	v.SetNotice("words", NoticeDialogue)

	r, c, ok := v.noticeBackdropOf()
	if !ok {
		t.Fatal("a notice is open and no dim was composed")
	}
	if want := image.Rect(0, 0, backdropViewW+MissionPanelW, backdropViewH); r != want {
		t.Errorf("dim covers %v, want the whole frame %v", r, want)
	}
	if want := AuthoredNoticeBackdrop(); c != want {
		t.Errorf("dim colour = %v, want the authored %v", c, want)
	}
	// The authored value must actually darken: a transparent one would satisfy
	// every rectangle assertion above and dim nothing at all.
	if c.A == 0 {
		t.Error("the authored dim is fully transparent — it would darken nothing")
	}
	if c.A == 0xff {
		t.Error("the authored dim is opaque — it would hide the map rather than dim it")
	}
}

// AC-4 — the dim is a property of a notice being open and not of its kind. Both
// kinds are driven through the same decision and must agree exactly.
func TestBothNoticeKindsDimIdentically(t *testing.T) {
	var got [2]struct {
		r  image.Rectangle
		c  color.RGBA
		ok bool
	}
	for i, kind := range []NoticeKind{NoticeDialogue, NoticeOutcome} {
		v := backdropViewer(t)
		v.SetNotice("words", kind)
		got[i].r, got[i].c, got[i].ok = v.noticeBackdropOf()
		if !got[i].ok {
			t.Fatalf("notice kind %d is open and no dim was composed", kind)
		}
	}
	if got[0] != got[1] {
		t.Errorf("the outcome notice dims %v/%v and the dialogue one %v/%v — the dim is a "+
			"function of the kind", got[1].r, got[1].c, got[0].r, got[0].c)
	}
}

// AC-7 — no notice, no dim; and a fully transparent value composes NOTHING
// rather than composing something invisible, so the frame is the one composed
// before this story rather than one that merely looks like it.
func TestNoDimWithoutANoticeOrWithATransparentValue(t *testing.T) {
	t.Run("no notice open", func(t *testing.T) {
		v := backdropViewer(t)
		if _, _, ok := v.noticeBackdropOf(); ok {
			t.Error("a viewer with no notice open composed a dim")
		}
	})

	t.Run("a notice opened and then closed", func(t *testing.T) {
		v := backdropViewer(t)
		v.SetNotice("words", NoticeDialogue)
		if _, _, ok := v.noticeBackdropOf(); !ok {
			t.Fatal("setup: no dim while the notice was open")
		}
		v.ClearNotice()
		if _, _, ok := v.noticeBackdropOf(); ok {
			t.Error("the dim outlived the notice")
		}
	})

	t.Run("a fully transparent value, with a notice open", func(t *testing.T) {
		v := backdropViewer(t)
		v.SetNoticeBackdrop(color.RGBA{})
		v.SetNotice("words", NoticeDialogue)
		if v.NoticeOpen() != true {
			t.Fatal("setup: the notice is not open")
		}
		if _, _, ok := v.noticeBackdropOf(); ok {
			t.Error("a transparent backdrop still composed a dim")
		}
	})
}

func TestTheDimIsTheValueItWasGiven(t *testing.T) {
	v := backdropViewer(t)
	v.SetNotice("words", NoticeDialogue)
	want := color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0x44}
	v.SetNoticeBackdrop(want)

	r, c, ok := v.noticeBackdropOf()
	if !ok {
		t.Fatal("a supplied opaque-enough backdrop composed no dim")
	}
	if c != want {
		t.Errorf("dim colour = %v, want the supplied %v", c, want)
	}
	if got := image.Rect(0, 0, backdropViewW+MissionPanelW, backdropViewH); r != got {
		t.Errorf("supplying a colour moved the rectangle to %v", r)
	}
}

func TestAViewerThatCannotDrawANoticeDimsNothing(t *testing.T) {
	v := backdropFontless(t)
	for i := 0; i < 4; i++ {
		v.SetNotice("words", NoticeDialogue)
		v.SetNotice("more words", NoticeOutcome)
		if _, _, ok := v.noticeBackdropOf(); ok {
			t.Fatalf("push %d: a viewer with no font composed a dim", i)
		}
		if v.NoticeOpen() {
			t.Fatalf("push %d: a viewer with no font reports a notice showing", i)
		}
	}
	// And it gains the dim the moment it CAN draw the box, from the notice that
	// was already pushed — so the two answers move together.
	v.SetFont(panelFont())
	if _, _, ok := v.noticeBackdropOf(); !ok {
		t.Error("a font arriving over an already-pushed notice did not bring the dim with it")
	}
}

// AC-9 — a viewer whose camera has no area composes no dim and does not panic.
// A window of zero size is what a front-end has before its first Layout.
func TestNoDimWithoutADrawableArea(t *testing.T) {
	v, err := NewViewer("b", grid(60, 60), &terrain.Tileset{})
	if err != nil {
		t.Fatalf("NewViewer: %v", err)
	}
	v.SetFont(panelFont())
	v.frameW, v.frameH = 0, 0
	v.SetNotice("words", NoticeDialogue)
	if _, _, ok := v.noticeBackdropOf(); ok {
		t.Error("a viewer with no drawable area composed a dim")
	}
}

// 0077 AC-6 — THE ORDER, witnessed by parsing the window steps of missionLayers
// rather than by reading pixels back (which this package cannot do before the
// game starts).
//
// The claim is that the notice dim stands after everything the front end draws
// over the map and under the right column, and that the whole-frame backdrops
// stand after every mission layer and the tooltip.
func TestTheDimIsComposedAfterEverythingButThePopup(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "viewer.go", nil, 0)
	if err != nil {
		t.Fatalf("parse viewer.go: %v", err)
	}
	methods := map[string]*ast.BlockStmt{}
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv != nil {
			methods[fd.Name.Name] = fd.Body
		}
	}
	plan, err := parser.ParseFile(fset, "missionframe.go", nil, 0)
	if err != nil {
		t.Fatalf("parse missionframe.go: %v", err)
	}
	// A step is its row of the table with the viewer.go methods the row names.
	var steps []ast.Stmt
	ast.Inspect(plan, func(n ast.Node) bool {
		vs, ok := n.(*ast.ValueSpec)
		if !ok || vs.Names[0].Name != "missionLayers" {
			return true
		}
		for _, row := range vs.Values[0].(*ast.CompositeLit).Elts {
			step := &ast.BlockStmt{List: []ast.Stmt{&ast.ExprStmt{X: row}}}
			ast.Inspect(row, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok && methods[sel.Sel.Name] != nil {
					step.List = append(step.List, methods[sel.Sel.Name])
				}
				return true
			})
			steps = append(steps, step)
		}
		return false
	})
	if len(steps) != len(missionLayers) {
		t.Fatalf("found %d of the %d window steps of missionLayers in viewer.go", len(steps), len(missionLayers))
	}
	body := &ast.BlockStmt{List: steps}

	// The index of the step of missionLayers that mentions each name. A
	// name that appears in no step, or in more than one, is itself a
	// finding: this test's whole meaning is that each of these is one site.
	at := func(name string) int {
		found := -1
		for i, stmt := range body.List {
			mentions := false
			ast.Inspect(stmt, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok && id.Name == name {
					mentions = true
				}
				return true
			})
			if mentions {
				if found >= 0 {
					t.Fatalf("%q is mentioned by two steps of missionLayers (%d and %d) — "+
						"this ordering test can no longer say where it stands", name, found, i)
				}
				found = i
			}
		}
		if found < 0 {
			t.Fatalf("no step of missionLayers mentions %q", name)
		}
		return found
	}

	// The popup backdrop has one place, through paintPopupBackdrop: after the
	// tooltip, over every mission layer.
	var sites []int
	for i, stmt := range body.List {
		ast.Inspect(stmt, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == "paintPopupBackdrop" {
				sites = append(sites, i)
			}
			return true
		})
	}
	if len(sites) != 1 {
		t.Fatalf("paintPopupBackdrop is called at statements %v, want one place", sites)
	}
	over := sites[0]
	// The backdrop darkens every mission layer but the hover help, which lies
	// over the boxes with the pointer (R2-ENGINE-4181).
	if i := at("tooltipPresent"); i <= over {
		t.Errorf("the hover help at statement %d stands under the backdrop at %d", i, over)
	}
	for _, under := range []string{"paintMapMarks", "displayedPathSegments", "panelPresent", "readoutPresent", "columnFillerPresent", "missionCardDrawn", "wornPresent", "packBarPresent",
		"commandPanelPresent", "goldModalPresent", "messagePresent"} {
		if i := at(under); i >= over {
			t.Errorf("the whole-frame backdrop at statement %d stands before %q at %d", over, under, i)
		}
	}
}
