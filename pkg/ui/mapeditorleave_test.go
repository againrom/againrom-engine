package ui

import (
	"image"
	"testing"
	"time"

	"againrom/pkg/words"

	"github.com/hajimehoshi/ebiten/v2"
)

func leaveEditor(t *testing.T, dirty bool) (*MapEditor, *reportEdits) {
	t.Helper()
	edits := &reportEdits{dirty: dirty}
	e := reportEditor(t, edits)
	e.SetWords(words.For(""))
	return e, edits
}

func leaveButton(t *testing.T, e *MapEditor, n int) {
	t.Helper()
	l := layoutPopup(e.leaveSpec(), e.font, e.bodyFont())
	if n >= len(l.Buttons) {
		t.Fatalf("question has %d buttons, want button %d", len(l.Buttons), n)
	}
	c := l.Buttons[n].Min.Add(l.Buttons[n].Size().Div(2))
	now := time.Now()
	e.Pointer(Input{CursorX: c.X, CursorY: c.Y, PrimaryDown: true}, now)
	e.Pointer(Input{CursorX: c.X, CursorY: c.Y}, now.Add(time.Millisecond))
}

func asked(e *MapEditor) bool { return e.prompt.kind == promptLeave }

func TestCloseKeyAsksWhenDirtyAndClosesWhenClean(t *testing.T) {
	e, _ := leaveEditor(t, true)
	if err := e.Key("close"); err != nil || e.ExitAsked() || !asked(e) {
		t.Fatalf("dirty close: err %v exit %v asked %v", err, e.ExitAsked(), asked(e))
	}
	if e.message != "" {
		t.Fatalf("a status message stayed: %q", e.message)
	}
	e, _ = leaveEditor(t, false)
	if err := e.Key("close"); err != ebiten.Termination || asked(e) {
		t.Fatalf("clean close: err %v asked %v", err, asked(e))
	}
}

func TestEscapeWithNothingOpenKeepsTheEditorRunning(t *testing.T) {
	for _, dirty := range []bool{true, false} {
		e, _ := leaveEditor(t, dirty)
		if err := e.Key("escape"); err != nil || asked(e) || e.ExitAsked() {
			t.Fatalf("dirty %v Esc: err %v asked %v exit %v", dirty, err, asked(e), e.ExitAsked())
		}
		if err := e.Update(); err == ebiten.Termination {
			t.Fatalf("dirty %v: the editor closed after Esc", dirty)
		}
	}
}

func TestCloseWithoutSavingTerminatesAndWritesNothing(t *testing.T) {
	e, edits := leaveEditor(t, true)
	hidden := &reportEdits{}
	hiddenDoc := *e.doc
	hiddenDoc.Source, hiddenDoc.Edits = "hidden.alm", hidden
	e.openMaps = []*openMap{{doc: e.doc}, {doc: &hiddenDoc}}
	_ = e.Key("close")
	leaveButton(t, e, leaveGo)
	if !e.ExitAsked() || e.Update() != ebiten.Termination {
		t.Fatal("Close without saving did not close the editor")
	}
	if edits.drops != 1 {
		t.Fatalf("the end of the editor dropped %d copies of the map shown, want 1", edits.drops)
	}
	if hidden.drops != 1 {
		t.Fatalf("the end of the editor dropped %d copies of a tab not shown, want 1", hidden.drops)
	}
	if edits.saves != 0 || !e.Dirty() {
		t.Fatalf("Close without saving wrote %d times, dirty %v", edits.saves, e.Dirty())
	}
}

func TestCloseAgainWhileAskedClosesWithoutSaving(t *testing.T) {
	e, edits := leaveEditor(t, true)
	_ = e.Key("close")
	if err := e.Key("close"); err != ebiten.Termination || !e.ExitAsked() || edits.saves != 0 {
		t.Fatalf("second close: err %v exit %v saves %d", err, e.ExitAsked(), edits.saves)
	}
}

func TestCancelAndEscapeReturnToTheEditorUnchanged(t *testing.T) {
	for _, how := range []string{"button", "escape", "x"} {
		e, edits := leaveEditor(t, true)
		doc, sel := e.doc, e.selected
		_ = e.Key("close")
		switch how {
		case "button":
			leaveButton(t, e, leaveStay)
		case "escape":
			_ = e.Key("escape")
		case "x":
			l := layoutPopup(e.leaveSpec(), e.font, e.bodyFont())
			c := l.Close.Min.Add(l.Close.Size().Div(2))
			now := time.Now()
			e.Pointer(Input{CursorX: c.X, CursorY: c.Y, PrimaryDown: true}, now)
			e.Pointer(Input{CursorX: c.X, CursorY: c.Y}, now.Add(time.Millisecond))
		}
		if asked(e) || e.prompt.open() || e.ExitAsked() || e.doc != doc || e.selected != sel || !e.Dirty() || edits.saves != 0 || e.message != "" {
			t.Fatalf("%s: asked %v exit %v dirty %v saves %d message %q", how, asked(e), e.ExitAsked(), e.Dirty(), edits.saves, e.message)
		}
	}
}

func TestSaveAsFromTheQuestionClosesOnlyAfterTheSave(t *testing.T) {
	e, edits := leaveEditor(t, true)
	_ = e.Key("close")
	leaveButton(t, e, leaveSave)
	if e.prompt.kind != promptSave || e.ExitAsked() || edits.saves != 0 {
		t.Fatalf("Save As button: prompt %v exit %v saves %d", e.prompt.kind, e.ExitAsked(), edits.saves)
	}
	e.TextInput("out.alm")
	if err := e.Key("enter"); err != ebiten.Termination || !e.ExitAsked() || edits.saves != 1 || e.Dirty() {
		t.Fatalf("after the save: err %v exit %v saves %d dirty %v", err, e.ExitAsked(), edits.saves, e.Dirty())
	}
}

func TestRefusedSaveFromTheQuestionKeepsTheEditor(t *testing.T) {
	e, edits := leaveEditor(t, true)
	edits.refuse, edits.rows = true, reportRows
	_ = e.Key("close")
	leaveButton(t, e, leaveSave)
	e.TextInput("out.alm")
	if err := e.Key("enter"); err == nil || err == ebiten.Termination || e.ExitAsked() || !e.Dirty() {
		t.Fatalf("refused save: err %v exit %v dirty %v", err, e.ExitAsked(), e.Dirty())
	}
	// The refused step is forgotten: a later plain save does not close.
	edits.refuse, edits.rows = false, nil
	_ = e.Key("saveas")
	e.TextInput("again.alm")
	if err := e.Key("enter"); err != nil || e.ExitAsked() {
		t.Fatalf("later save: err %v exit %v", err, e.ExitAsked())
	}
}

func TestCancelledSaveDialogForgetsTheClose(t *testing.T) {
	e, edits := leaveEditor(t, true)
	_ = e.Key("close")
	leaveButton(t, e, leaveSave)
	_ = e.Key("escape")
	if e.saveThen != nil || e.prompt.open() || e.ExitAsked() {
		t.Fatal("Esc in the Save As prompt kept the close")
	}
	e.TextInput("")
	_ = e.Key("saveas")
	e.TextInput("later.alm")
	if err := e.Key("enter"); err != nil || e.ExitAsked() || edits.saves != 1 {
		t.Fatalf("later save closed: err %v exit %v saves %d", err, e.ExitAsked(), edits.saves)
	}
}

func TestOpenWithUnsavedChangesAsksTheSameQuestion(t *testing.T) {
	e, edits := leaveEditor(t, true)
	if err := e.Open("scenario/11.alm"); err != nil || !asked(e) || e.doc.Source != "scenario/10.alm" {
		t.Fatalf("dirty Open: err %v asked %v source %q", err, asked(e), e.doc.Source)
	}
	if got := e.leaveSpec().Buttons[leaveGo]; got != words.For("").Text("editor.leave.open") {
		t.Fatalf("second button %q", got)
	}
	leaveButton(t, e, leaveStay)
	if asked(e) || e.doc.Source != "scenario/10.alm" || !e.Dirty() {
		t.Fatal("Cancel changed the editor")
	}
	_ = e.Open("scenario/11.alm")
	leaveButton(t, e, leaveGo)
	if asked(e) || e.doc.Source != "scenario/11.alm" || e.ExitAsked() || edits.saves != 0 {
		t.Fatalf("Open without saving: source %q exit %v saves %d", e.doc.Source, e.ExitAsked(), edits.saves)
	}
}

func TestOpenSaveAsSavesThenOpens(t *testing.T) {
	e, edits := leaveEditor(t, true)
	_ = e.Open("scenario/11.alm")
	leaveButton(t, e, leaveSave)
	e.TextInput("out.alm")
	if err := e.Key("enter"); err != nil || edits.saves != 1 || e.doc.Source != "scenario/11.alm" || e.ExitAsked() {
		t.Fatalf("err %v saves %d source %q exit %v", err, edits.saves, e.doc.Source, e.ExitAsked())
	}
}

func TestOpenWithoutChangesOpensAtOnce(t *testing.T) {
	e, _ := leaveEditor(t, false)
	if err := e.Open("scenario/11.alm"); err != nil || asked(e) || e.doc.Source != "scenario/11.alm" {
		t.Fatalf("clean Open: err %v asked %v source %q", err, asked(e), e.doc.Source)
	}
}

func TestLeaveQuestionNamesTheMapInBothLanguages(t *testing.T) {
	for _, lang := range []string{"english", "russian"} {
		e, _ := leaveEditor(t, true)
		b := words.For(lang)
		e.SetWords(b)
		_ = e.Key("close")
		s := e.leaveSpec()
		if s.Title != b.Text("editor.leave.title.close") || len(s.Notes) == 0 || s.Buttons[leaveGo] != b.Text("editor.leave.close") || s.Buttons[leaveStay] != b.Text("editor.button.cancel") {
			t.Fatalf("%s: %+v", lang, s)
		}
		l := layoutPopup(s, e.font, e.bodyFont())
		for i, r := range l.Buttons {
			if !r.In(l.Rect) || r.Dx() < e.bodyFont().Advance(s.Buttons[i]) {
				t.Fatalf("%s: button %d %v clipped in %v", lang, i, r, l.Rect)
			}
		}
		if en, ru := words.For("english").Text("editor.leave.text"), words.For("russian").Text("editor.leave.text"); en == ru {
			t.Fatal("the question text has no Russian")
		}
	}
}

// Close map closes the map shown at any count: with unsaved changes it asks
// first, the last map without a mod leaves an empty editor with nothing of
// it left behind, and the last map of a mod leaves the Mod mode.
func TestCloseMapKeyClosesTheShownMapAndTheLastMap(t *testing.T) {
	none := NewMapEditor(panelFont(), nil, nil)
	none.Layout(1280, 800)
	if _, off, ok := none.ToolbarState(closeMapKey); !ok || !off {
		t.Fatal("Close map is not grey with no map")
	}
	if err := none.Key(closeMapKey); err != nil || none.Document() != nil || none.ExitAsked() {
		t.Fatalf("Close map with no map: %v %v %v", err, none.Document(), none.ExitAsked())
	}

	e, _ := newModesEditor(t, "full")
	if _, off, ok := e.ToolbarState(closeMapKey); !ok || off {
		t.Fatal("Close map is grey with a map open")
	}
	_ = e.Key("terrain")
	e.openReport([]InspectionFinding{{Text: "note"}}, "Check", nil)
	e.message = "status"
	if err := e.Key(closeMapKey); err != nil {
		t.Fatal(err)
	}
	if e.Document() != nil || e.OpenMapCount() != 0 || e.listKind() != "" {
		t.Fatalf("last map closed: doc %v count %d start %v", e.Document() != nil, e.OpenMapCount(), e.RecentListOpen())
	}
	if e.brush.mode != brushOff || e.Message() != "" {
		t.Fatalf("last map left brush %v message %q", e.brush.mode, e.Message())
	}
	if _, open := e.ReportOpen(); open {
		t.Fatal("last map left its report open")
	}
	if on, off, ok := e.ToolbarState("undo"); !ok || on || !off {
		t.Fatalf("last map left undo on=%v off=%v ok=%v", on, off, ok)
	}
	if h := e.homeNow(); h.open || h.name != e.word("editor.home.nothing") {
		t.Fatalf("the home row keeps %+v", h)
	}
	if err := e.Key("escape"); err != nil || e.listKind() != "" || e.Document() != nil {
		t.Fatalf("Esc after the last map closed: %v start %v doc %v", err, e.RecentListOpen(), e.Document() != nil)
	}
	if err := e.Open("map1"); err != nil || e.Document() == nil || e.RecentListOpen() || e.OpenMapCount() != 1 {
		t.Fatalf("a map opened after the close: %v %v %v %d", err, e.Document() != nil, e.RecentListOpen(), e.OpenMapCount())
	}

	dirty, _ := newModesEditor(t, "plain")
	dirty.doc.Edits.(*modesBase).dirty = true
	if err := dirty.Key(closeMapKey); err != nil || dirty.prompt.kind != promptLeave || !dirty.prompt.then.closeMap || dirty.Document() == nil {
		t.Fatalf("dirty Close map: %v prompt %d then %+v doc %v", err, dirty.prompt.kind, dirty.prompt.then, dirty.Document() != nil)
	}
	leaveButton(t, dirty, leaveStay)
	if dirty.prompt.open() || dirty.Document() == nil || !dirty.Dirty() {
		t.Fatalf("Cancel changed the map: prompt %v doc %v dirty %v", dirty.prompt.open(), dirty.Document() != nil, dirty.Dirty())
	}
	if err := dirty.Key(closeMapKey); err != nil || dirty.prompt.kind != promptLeave {
		t.Fatalf("second dirty Close map: %v prompt %d", err, dirty.prompt.kind)
	}
	leaveButton(t, dirty, leaveGo)
	if dirty.Document() != nil || dirty.listKind() != "" {
		t.Fatalf("discard left doc %v start %v", dirty.Document() != nil, dirty.RecentListOpen())
	}

	mod, _ := newModesEditor(t, "workspace")
	host := mod.doc.Edits.(*modesWorkspace)
	mod.SetModHost(func() ModWindowHost { return host })
	if err := mod.Key(closeMapKey); err != nil {
		t.Fatal(err)
	}
	if mod.Document() != nil || !mod.ModWindowOpen() || !mod.modMode() {
		t.Fatalf("last map of a mod: doc %v window %v mod mode %v", mod.Document() != nil, mod.ModWindowOpen(), mod.modMode())
	}
}

var _ = image.Point{}
