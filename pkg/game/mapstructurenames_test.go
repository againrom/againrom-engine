package game

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/render/terrain"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// A placed structure's name in both games' maps and both views: the empty
// field shows the class's name; a typed name writes the structure's line of
// structures.txt and no byte of the map, and the list, the window title and
// the script's choices show it before the class; the unit's length limit
// holds; an emptied field takes the line back.
func TestEditorStructureNameInBothViewsAndGames(t *testing.T) {
	first := func(t *testing.T) *mapInspectionEdits {
		s, _ := viewsMap(t)
		s.inspector.structures = &terrain.StructureSet{}
		rec, err := s.model.NewStructureRecord(12*256+128, 12*256+128, 5, 1)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.model.Place(mapedit.KindStructure, rec); err != nil {
			t.Fatal(err)
		}
		kind, err := s.model.FieldValue(mapedit.KindStructure, 0, "kind")
		if err != nil {
			t.Fatal(err)
		}
		s.inspector.structures.Classes[byte(kind)] = &terrain.StructureClass{ID: int32(byte(kind)), Name: "Mill", TileWidth: 1, TileHeight: 1, FullHeight: 1, Frames: []*terrain.StaticFrame{{Width: 1, Height: 1, Pixels: make([]terrain.StaticPixel, 1)}}}
		return s
	}
	second := func(t *testing.T) *mapInspectionEdits {
		_, _, s := secondProject(t)
		return s
	}
	for _, game := range []struct {
		name, class string
		open        func(*testing.T) *mapInspectionEdits
	}{{"first", "Mill", first}, {"second", "Shop", second}} {
		for _, plain := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/plain=%v", game.name, plain), func(t *testing.T) {
				s := game.open(t)
				raw := s.model.Bytes()
				number, err := placedNumber(s.model, namedStructure, 0)
				if err != nil || number == 0 {
					t.Fatalf("the fixture structure has number %d: %v", number, err)
				}
				e := viewsWindow(t, s, plain, ui.KindStructure)
				c := &editorClicker{t: t}
				fields := e.ObjectFields()
				f := fields[fieldIndex(t, fields, placedNameField)]
				if !f.Text || !f.Inherit || f.TextValue != "" || f.Inherited != game.class {
					t.Fatalf("empty name: text %v inherit %v value %q shows %q", f.Text, f.Inherit, f.TextValue, f.Inherited)
				}
				typeText(t, e, c, placedNameField, "Old Tower")
				line := fmt.Sprintf("%d=Old Tower\r\n", number)
				if got := string(s.workspace.Pages[structureNamesPage]); got != line || !bytes.Equal(s.model.Bytes(), raw) {
					t.Fatalf("page %q (want %q), map changed %v", got, line, !bytes.Equal(s.model.Bytes(), raw))
				}
				d, err := s.project(s.model)
				if err != nil {
					t.Fatal(err)
				}
				r := d.Records[recordOf(d, "Structure", 0)]
				if !strings.Contains(r.Label+r.Name, "Old Tower") || game.name == "first" && r.Label != "Old Tower (Mill)" ||
					game.name == "second" && !strings.HasPrefix(r.Hover, "Old Tower (Shop)") {
					t.Fatalf("the record reads label %q name %q tip %q", r.Label, r.Name, r.Hover)
				}
				if d.Script != nil && game.name == "first" {
					found := false
					for _, target := range d.Script.Targets[mapload.ScriptStructure] {
						found = found || strings.Contains(target.Choice, "Old Tower (Mill)")
					}
					if !found {
						t.Fatal("the script's choices lack the name")
					}
				}
				typeText(t, e, c, placedNameField, strings.Repeat("x", maxPlacedNameRunes+1))
				if string(s.workspace.Pages[structureNamesPage]) != line {
					t.Fatal("a name over the limit was written")
				}
				if _, err := s.SetTextField(ui.KindStructure, 0, placedNameField, ""); err != nil {
					t.Fatal(err)
				}
				if got := s.ownNames(namedStructure); len(got) != 0 {
					t.Fatalf("an emptied name left %v", got)
				}
				if _, err := s.Undo(); err != nil || string(s.workspace.Pages[structureNamesPage]) != line {
					t.Fatalf("Undo of the clear: page %q, %v", s.workspace.Pages[structureNamesPage], err)
				}
				if game.name == "first" {
					// The name follows the structure's new number, as the
					// script's references do.
					if _, err := s.SetField(ui.KindStructure, 0, "identity", 77); err != nil {
						t.Fatal(err)
					}
					if got := s.ownNames(namedStructure); len(got) != 1 || got[77] != "Old Tower" {
						t.Fatalf("the renumbered structure's page reads %v", got)
					}
					return
				}
				// The second game's map keeps the page beside it through a save,
				// and a saved name is cleared by the next save.
				for _, name := range []string{"Old Tower", ""} {
					if _, err := s.SetTextField(ui.KindStructure, 0, placedNameField, name); err != nil {
						t.Fatal(err)
					}
					target, err := s.SaveIntoMod()
					if err != nil {
						t.Fatal(err)
					}
					if got, err := os.ReadFile(target); err != nil || !bytes.Equal(got, raw) {
						t.Fatalf("the save changed the map: %v", err)
					}
					if files, _ := filepath.Glob(filepath.Join(mapTextFolder(target), "*", structureNamesPage)); len(files) != 1 {
						t.Fatalf("the save wrote %v", files)
					}
					d, err := s.inspector.Open(target)
					if err != nil {
						t.Fatal(err)
					}
					if got := d.Edits.(*mapInspectionEdits).ownNames(namedStructure)[number]; got != name {
						t.Fatalf("the reopened map names the structure %q, want %q", got, name)
					}
				}
			})
		}
	}
	for kind, record := range []ui.RecordKind{ui.KindUnit, ui.KindStructure} {
		t.Run(fmt.Sprintf("reuse/%s", record), func(t *testing.T) {
			s := first(t)
			k := placedNameKind(kind)
			row := placedNameRows[k]
			clone := func() int {
				t.Helper()
				index := s.model.Count(row.kind)
				if _, err := s.change(func(m *mapedit.Editor) (bool, error) {
					_, err := m.CloneRecord(row.kind, 0, 15*256+128, 15*256+128)
					return err == nil, err
				}); err != nil {
					t.Fatal(err)
				}
				return index
			}
			index := clone()
			id, err := placedNumber(s.model, k, index)
			if err != nil || id == 0 {
				t.Fatalf("clone number %d: %v", id, err)
			}
			if _, err := s.SetTextField(record, index, placedNameField, "North"); err != nil {
				t.Fatal(err)
			}
			named, pages := s.model.Bytes(), workspaceBytes(s.workspace)
			if _, err := s.Delete(record, index); err != nil || s.ownNames(k)[id] != "North" {
				t.Fatalf("delete lost the name: %v", err)
			}
			deleted := s.model.Bytes()
			index = clone()
			if got, err := placedNumber(s.model, k, index); err != nil || got != id || s.ownNames(k)[id] != "" {
				t.Fatalf("reuse of %d: got %d, names %v, %v", id, got, s.ownNames(k), err)
			}
			for i, want := range [][]byte{deleted, named} {
				if _, err := s.Undo(); err != nil || !bytes.Equal(s.model.Bytes(), want) || !bytes.Equal(workspaceBytes(s.workspace), pages) {
					t.Fatalf("undo %d failed to restore map and pages: %v", i+1, err)
				}
			}
			rec, err := s.model.Record(row.kind, index)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.change(func(m *mapedit.Editor) (bool, error) {
				_, err := m.Place(row.kind, rec)
				return err == nil, err
			}); err != nil || s.ownNames(k)[id] != "North" {
				t.Fatalf("shared number %d lost the name: %v", id, err)
			}
		})
	}
	name := func(t *testing.T, s *mapInspectionEdits, index int, text string) {
		t.Helper()
		if _, err := s.SetTextField(ui.KindStructure, index, placedNameField, text); err != nil {
			t.Fatal(err)
		}
	}
	write := func(t *testing.T, file, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	reopen := func(t *testing.T, x *MapInspector, file string) *mapInspectionEdits {
		t.Helper()
		d, err := x.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		return d.Edits.(*mapInspectionEdits)
	}
	// A mission text only a mod can hold stays unsaved, and the save says so,
	// though the names page is written; a save into a mod writes both.
	t.Run("second/mission text outside a mod", func(t *testing.T) {
		s, _ := secondEventTextHost(t, eventTextFixture)
		if _, err := s.SetWorkspaceField("pages", "page", "event7"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SetWorkspaceField("pages", "body", "The chest is open."); err != nil {
			t.Fatal(err)
		}
		name(t, s, 0, "Old Tower")
		dir := t.TempDir()
		target, err := s.SaveAs(filepath.Join(dir, "m10.alm"))
		if err != nil {
			t.Fatal(err)
		}
		if s.SaveNote() != s.inspector.word("editor.save.eventtext") || !s.Dirty() {
			t.Fatalf("the save notes %q, dirty %v", s.SaveNote(), s.Dirty())
		}
		if got := reopen(t, s.inspector, target).ownNames(namedStructure); len(got) != 1 {
			t.Fatalf("the names page beside the map reads %v", got)
		}
		held := filepath.Join(dir, "held")
		writeTestModManifest(t, held)
		if _, err := s.SaveAs(filepath.Join(held, "maps", "m10.alm")); err != nil || s.SaveNote() != "" || s.Dirty() {
			t.Fatalf("the save into a mod: %v, note %q, dirty %v, not saved %v", err, s.SaveNote(), s.Dirty(), s.UnsavedParts())
		}
		text, err := os.ReadFile(filepath.Join(held, "files", "en", "main", "text", "mission10.txt"))
		if err != nil || !strings.Contains(string(text), "The chest is open.") {
			t.Fatalf("the mod's text reads %q, %v", text, err)
		}
		if files, _ := filepath.Glob(filepath.Join(held, "maps", "m10.text", "*", structureNamesPage)); len(files) != 1 {
			t.Fatalf("the save into a mod wrote %v", files)
		}
	})
	// A file of the texts folder that is no names page stops neither the open
	// of a second-game map nor its save, and the names beside it show.
	for _, foreign := range []string{"notes.md", "Notes.txt"} {
		for _, names := range []string{"", "1=Old Tower\r\n"} {
			t.Run(fmt.Sprintf("second/%s/names=%v", foreign, names != ""), func(t *testing.T) {
				x := secondTestInspector(t)
				file := filepath.Join(t.TempDir(), "m.alm")
				write(t, file, string(secondFixtureMap()))
				write(t, filepath.Join(mapTextFolder(file), foreign), "mine")
				if names != "" {
					write(t, filepath.Join(mapTextFolder(file), structureNamesPage), names)
				}
				s := reopen(t, x, file)
				if got := s.ownNames(namedStructure); (len(got) == 1) != (names != "") {
					t.Fatalf("the map opens with the names %v", got)
				}
				if _, err := s.SaveInPlace(); err != nil {
					t.Fatal(err)
				}
				if s.SaveNote() != "" {
					t.Fatalf("the save notes %q", s.SaveNote())
				}
				if b, err := os.ReadFile(filepath.Join(mapTextFolder(file), foreign)); err != nil || string(b) != "mine" {
					t.Fatalf("the save left the foreign file %q, %v", b, err)
				}
			})
		}
	}
	// A page with a byte-order mark keeps its first name through an edit of
	// another and a save.
	for _, kind := range []placedNameKind{namedUnit, namedStructure} {
		page := placedNameRows[kind].page
		t.Run("byte-order mark/"+page, func(t *testing.T) {
			x := secondTestInspector(t)
			file := filepath.Join(t.TempDir(), "m.alm")
			write(t, file, string(secondFixtureMap()))
			write(t, filepath.Join(mapTextFolder(file), page), "\ufeff7=First\r\n9=Second\r\n")
			s := reopen(t, x, file)
			if got := s.ownNames(kind); len(got) != 2 || got[7] != "First" {
				t.Fatalf("the editor reads %v", got)
			}
			name(t, s, 0, "Mine")
			if _, err := s.SaveInPlace(); err != nil || s.SaveNote() != "" {
				t.Fatalf("the save: %v, note %q", err, s.SaveNote())
			}
			s = reopen(t, x, file)
			if got := s.ownNames(kind); got[7] != "First" || got[9] != "Second" {
				t.Fatalf("the saved page reads %v", got)
			}
			if got := s.ownNames(namedStructure)[1]; got != "Mine" {
				t.Fatalf("the building named reads %q", got)
			}
		})
	}
	// A name undone after a save leaves the file with the next save.
	t.Run("undo after a save", func(t *testing.T) {
		x := secondTestInspector(t)
		file := filepath.Join(t.TempDir(), "m.alm")
		write(t, file, string(secondFixtureMap()))
		s := reopen(t, x, file)
		name(t, s, 0, "Old Tower")
		if _, err := s.SaveInPlace(); err != nil {
			t.Fatal(err)
		}
		if got := reopen(t, x, file).ownNames(namedStructure); len(got) != 1 {
			t.Fatalf("the saved page reads %v", got)
		}
		if _, err := s.Undo(); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SaveInPlace(); err != nil || s.Dirty() {
			t.Fatalf("the save after Undo: %v, dirty %v", err, s.Dirty())
		}
		if got := reopen(t, x, file).ownNames(namedStructure); len(got) != 0 {
			t.Fatalf("the undone name returns: %v", got)
		}
	})
}

// The game shows a placed structure's own name on its card and as an errand's
// landmark, the class's name for one without a line, and the same after its
// ruin and after a SAVE and LOAD. The map check names a bad line of either
// names page.
func TestStructureNameReachesTheGameAndSurvivesSAV(t *testing.T) {
	front := func() *FrontEnd {
		f := variableExtentFront(t, []synth.ALMObject{{X: 5 << 8, Y: 5 << 8, Kind: 1, Field12: 7}, {X: 8 << 8, Y: 8 << 8, Kind: 1, Field12: 9}, {X: 10 << 8, Y: 8 << 8, Kind: 1}})
		g := currentPoolFixtureFront(t, 91)
		g.Table.Buildings, f.Table, f.Humans, f.Campaign = f.Table.Buildings, g.Table, g.Humans, g.Campaign
		f.Structures = &terrain.StructureSet{}
		f.Structures.Classes[1] = &terrain.StructureClass{ID: 1}
		f.Archives.Containers.Overlay(structureNamesSource.at(10).path, func() ([]byte, error) { return []byte("0=Nobody\r\n7=Old Tower\r\n"), nil })
		return f
	}
	check := func(f *FrontEnd, when string) {
		t.Helper()
		var got []string
		for _, s := range f.live.structureDraws() {
			got = append(got, s.Name)
		}
		if fmt.Sprintf("%q", got) != `["Old Tower" "" ""]` {
			t.Fatalf("%s: the structures' own names are %q", when, got)
		}
		words := ui.AuthoredWords()
		words.BuildingNames[1] = "Hut"
		for i, want := range []string{"Old Tower", "Hut", "Hut"} {
			if name := f.live.structureShownName(f.live.world.Structures()[i], f.Table, &words); name != want {
				t.Fatalf("%s: structure %d shows %q, want %q", when, i, name, want)
			}
		}
	}
	f := front()
	if err := f.App("named structures").OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	check(f, "spawn")
	if err := f.live.world.ImportOriginalStructureHealth([]sim.OriginalStructureHealth{{ID: f.live.world.Structures()[0].ID, MaxHealth: 100}}); err != nil {
		t.Fatal(err)
	}
	check(f, "ruin")
	raw := currentRuntimeSave(t, f)
	cold := front()
	open, town, err := cold.RestoreOriginal(raw)
	if err != nil || town {
		t.Fatal(town, err)
	}
	if err := cold.App("restored structures").OpenMission(open); err != nil {
		t.Fatal(err)
	}
	check(cold, "LOAD")

	x, dir, host := modTextRuleFixture(t)
	for _, page := range []string{unitNamesPage, structureNamesPage} {
		if err := os.WriteFile(filepath.Join(dir, "t", page), []byte("7=Old Tower\r\n\r\n7=Twice\r\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		rows := ofRule(findings(t, x, built(t, cleanOptions(), nil, nil), host), "mod-message-text")
		if len(rows) == 0 || rows[len(rows)-1].Error || !strings.Contains(rows[len(rows)-1].Text, "t/"+page+", line 3 ") {
			t.Fatalf("%s: the check reads %+v", page, rows)
		}
		if err := os.WriteFile(filepath.Join(dir, "t", page), []byte("\ufeff7=Old Tower\r\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if rows := ofRule(findings(t, x, built(t, cleanOptions(), nil, nil), host), "mod-message-text"); len(rows) != 0 {
			t.Fatalf("%s with a byte-order mark: the check reads %+v", page, rows)
		}
	}
}
