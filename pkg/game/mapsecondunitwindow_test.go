package game

import (
	"bytes"
	"slices"
	"testing"

	"againrom/pkg/ui"
)

func secondUnitWindow(t *testing.T, plain bool) (*ui.MapEditor, *mapInspectionEdits) {
	t.Helper()
	x := secondTestInspector(t)
	doc, err := x.inspect(secondFixtureMap(), "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	e := ui.NewMapEditor(nil, nil, func(string) (*ui.InspectionDocument, error) { return doc, nil })
	e.SetCardFont(viewsCardFont())
	e.Layout(1920, 1080)
	view := "technical"
	if plain {
		view = "plain"
	}
	e.SetPanelProfile([]byte(`{"right":{"minimized":true,"view":"`+view+`","width":520}}`), nil, nil)
	if err := e.Open("second.alm"); err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(doc.Records, func(r ui.InspectionRecord) bool { return r.Kind == ui.KindUnit && r.Index == 0 })
	if at < 0 {
		t.Fatal("no unit record")
	}
	selectUnitFull(t, e, at, false)
	return e, doc.Edits.(*mapInspectionEdits)
}

func TestSecondUnitOpensTheUnitWindowInBothModes(t *testing.T) {
	// The normal mode shows no bag; the detailed mode adds the bag's row.
	for _, plain := range []bool{false, true} {
		want := []string{"owner", "definition", "hp", "hpmax", "flags", "group", "field08", "field0a", "person", "offer1", "offer2", "offer4", "nodrop", "field10", "field20", "name"}
		if !plain {
			want = append(want, "carryadd")
		}
		e, _ := secondUnitWindow(t, plain)
		if e.PlainView() != plain {
			t.Fatalf("plain %v: the window is in the other mode", plain)
		}
		if _, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlViewSwitch}); !ok {
			t.Errorf("plain %v: the window offers no normal and detailed mode", plain)
		}
		if _, ok := e.UnitCharacterSubject(); !ok {
			t.Errorf("plain %v: the window has no unit card", plain)
		}
		var keys []string
		for i, f := range e.ObjectFields() {
			if f.Key == "spellbook" {
				continue
			}
			if f.Section != "identity" && f.Key != "carryadd" {
				t.Errorf("plain %v: field %q is in section %q", plain, f.Key, f.Section)
			}
			if _, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlField, N: i}); ok {
				keys = append(keys, f.Key)
			}
		}
		if !slices.Equal(keys, want) {
			t.Errorf("plain %v: the window shows %v, want %v", plain, keys, want)
		}
	}
}

func TestSecondUnitWindowEditIsOneUndoStepAndTheFieldWrite(t *testing.T) {
	for _, plain := range []bool{false, true} {
		e, host := secondUnitWindow(t, plain)
		before := slices.Clone(e.Document().SourceBytes)
		_, other := secondUnitWindow(t, plain)
		if _, err := other.SetField(ui.KindUnit, 0, "field10", 3); err != nil {
			t.Fatal(err)
		}
		want := other.model.Bytes()
		c := &editorClicker{t: t}
		offers := fieldIndex(t, e.ObjectFields(), "field10")
		r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlField, N: offers})
		c.click(e, r, ok, "the Inn offers field")
		e.TextInput("3")
		r, ok = e.FindControl(ui.ControlQuery{Role: ui.ControlPopupButton, N: 0})
		c.click(e, r, ok, "Apply")
		if got := e.Document().SourceBytes; !bytes.Equal(got, want) {
			t.Fatalf("plain %v: the window wrote other bytes than the field write (message %q)", plain, e.Message())
		}
		if err := e.Key("undo"); err != nil || !bytes.Equal(e.Document().SourceBytes, before) {
			t.Fatalf("plain %v: one undo does not restore the map: %v", plain, err)
		}
		_ = host
	}
}
