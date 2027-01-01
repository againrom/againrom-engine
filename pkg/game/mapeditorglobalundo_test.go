package game

import (
	"slices"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/mod"
	"againrom/pkg/town"
)

func TestUndoOfASavedGlobalRenumberGivesTheClosedMapBack(t *testing.T) {
	e, _, own := globalsMillEditor(t, "")
	if err := modMapsOpen(t, e, 1); err != nil {
		t.Fatal(err)
	}
	_, must := editorMCP(t, e)
	saveMod(t, e)
	first := tree(t, own)["maps/yard.almx"]
	must("renumber", map[string]any{"kind": "global", "from": 2, "to": 7})
	saveMod(t, e)
	moved := tree(t, own)["maps/yard.almx"]
	must("undo", map[string]any{})
	saveMod(t, e)
	if got := tree(t, own)["maps/yard.almx"]; got != first || moved == first {
		t.Fatal("the closed map kept the new number after Undo and save")
	}
}

func TestUndoOfASavedGlobalRenumberWithAnOfferNamingIt(t *testing.T) {
	first := string(synth.ALM(synth.ALMOptions{Width: 24, Height: 24, Name: "first", Type7Payload: make([]byte, 12)}))
	towns := "[[shop]]\ntown = 1\nchapter = 30\nmission = 32\nwhen = [{ global = 3, cmp = 4, value = 2 }]\n"
	e, _, dir := handoutEditFixture(t, "english", towns, append(slices.Clone(fameFiles),
		[2]string{"maps/first.alm", first},
		[2]string{mod.ModDialogs + "/fame.toml", "[[node]]\nid = 1\nen = \"Need 3\"\n"})...)
	tool, must := editorMCP(t, e)
	saveMod(t, e)
	before := tree(t, dir)["data/towns.toml"]
	must("renumber", map[string]any{"kind": "global", "from": 3, "to": 9})
	saveMod(t, e)
	if said := tool("undo", map[string]any{}); said.IsError {
		t.Fatalf("Undo after the save is refused: %+v", said)
	}
	saveMod(t, e)
	if got := tree(t, dir)["data/towns.toml"]; got != before {
		t.Fatalf("the offer kept the new number: %q", got)
	}
}

func TestUndoOfASavedTownsChangeGivesTheFileBack(t *testing.T) {
	const towns = "# the shop\n[[shop]]\ntown = 1\nchapter = 30\nmission = 32\n\n[[town]]\nid = 1\nbrief = \"1\" # here\n\n# the talk\n[[tavern]]\ntown = 1\nchapter = 30\nnpc = 5\nmission = 31\n"
	for _, c := range []struct {
		name string
		do   func(d *editorModDocument)
	}{
		{"a town says another word", func(d *editorModDocument) { d.TownRecords[0].Entry.Brief = "2" }},
		{"a line more in the first row", func(d *editorModDocument) {
			d.Towns[0].Row.When = []town.OfferCondition{{Won: 20, Form: town.FormWon}}
			d.Towns[0].Fields = append(d.Towns[0].Fields, mod.PatchField{Name: "won"})
		}},
		{"a town's row goes", func(d *editorModDocument) { d.TownRecords = nil }},
		{"an offer goes", func(d *editorModDocument) { d.Towns = d.Towns[1:] }},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, s, dir := handoutEditFixture(t, "english", towns)
			saveMod(t, e)
			file := func() string { return tree(t, dir)[mod.TownsFile] }
			before := file()
			if _, err := s.changeWorkspace(func(w *editorWorkspaceState) error { c.do(w.Project); return nil }); err != nil {
				t.Fatal(err)
			}
			saveMod(t, e)
			after := file()
			if err := e.Key("undo"); err != nil {
				t.Fatal(err)
			}
			saveMod(t, e)
			if got := file(); got != before || after == before {
				t.Fatalf("saved %q, after Undo %q, want %q", after, got, before)
			}
			if err := e.Key("redo"); err != nil {
				t.Fatal(err)
			}
			saveMod(t, e)
			if got := file(); got != after {
				t.Fatalf("after Redo %q, want %q", got, after)
			}
		})
	}
}
