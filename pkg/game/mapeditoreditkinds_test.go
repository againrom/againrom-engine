package game

import (
	"fmt"
	"image"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/ui"
)

// editorKinds is one edit of each kind an author makes, by the part of
// editorHeld it changes.
var editorKinds = []struct {
	name string
	part string
	edit func(s *mapInspectionEdits) (*ui.InspectionDocument, error)
}{
	{"heights", "map", func(s *mapInspectionEdits) (*ui.InspectionDocument, error) {
		return s.Paint(ui.BrushStroke{Plane: ui.BrushPlaneHeight, Value: 5, Set: true, Radius: 1, Cells: []image.Point{{X: 20, Y: 20}}})
	}},
	{"terrain", "map", func(s *mapInspectionEdits) (*ui.InspectionDocument, error) {
		return s.Paint(ui.BrushStroke{Plane: ui.BrushPlaneTerrain, Value: 1, Radius: 1, Cells: []image.Point{{X: 24, Y: 24}}})
	}},
	{"map name", "map", editedField("metadata", "name", "Другое имя")},
	{"player", "map", (*mapInspectionEdits).AddPlayer},
	{"unit", "map", editedWithTable(func(s *mapInspectionEdits) (*ui.InspectionDocument, error) {
		return s.AddUnitIdentity(image.Pt(12, 12), identityChoiceValue(mapload.Identity{Kind: mapload.UnitPerson, Row: 1}))
	})},
	{"sack", "map", editedWithTable(func(s *mapInspectionEdits) (*ui.InspectionDocument, error) {
		return s.AddSack(image.Pt(14, 14), 0x0101)
	})},
	{"drop zone", "map", func(s *mapInspectionEdits) (*ui.InspectionDocument, error) {
		return s.AddDropZone(image.Pt(16, 16))
	}},
	{"trigger", "map", func(s *mapInspectionEdits) (*ui.InspectionDocument, error) {
		return s.AddScript(ui.KindTrigger)
	}},
	{"message 1", "page event01.txt", editedPage("event01.txt")},
	{"message 2", "page event02.txt", editedPage("event02.txt")},
	{"message 3", "page event03.txt", editedPage("event03.txt")},
	{"message 4", "page event04.txt", editedPage("event04.txt")},
	{"dialogue", "dialogue mill", func(s *mapInspectionEdits) (*ui.InspectionDocument, error) {
		return s.WriteDialogue("mill", ui.DialogueData{Nodes: []ui.DialogueNodeData{{ID: 1, Name: "start", Text: map[string]string{"en": "Hello", "ru": "Привет"}}}})
	}},
	{"mod title", "package title", editedField("package", "title", "Другой мод")},
	{"screen", ui.ModScreensScope + " screen.0.title.ru", editedField(ui.ModScreensScope, "newscreen", "probe")},
	{"screen title", ui.ModScreensScope + " screen.0.title.ru", editedField(ui.ModScreensScope, "screen.0.title.ru", "Экран")},
	{"setting", ui.ModSettingsScope + " setting.0.label.ru", editedField(ui.ModSettingsScope, "newsetting", "probe")},
	{"setting label", ui.ModSettingsScope + " setting.0.label.ru", editedField(ui.ModSettingsScope, "setting.0.label.ru", "Настройка")},
}

// editedWithTable makes edit with a table of people and items, which the
// fixture's install lacks and its mod is not read with.
func editedWithTable(edit func(*mapInspectionEdits) (*ui.InspectionDocument, error)) func(*mapInspectionEdits) (*ui.InspectionDocument, error) {
	return func(s *mapInspectionEdits) (*ui.InspectionDocument, error) {
		table := s.inspector.table
		defer func() { s.inspector.table = table }()
		s.inspector.table = characterFront().Table
		s.inspector.table.Names = data.ItemNames{0x0101: "Ward"}
		return edit(s)
	}
}

func editedField(scope, key, value string) func(*mapInspectionEdits) (*ui.InspectionDocument, error) {
	return func(s *mapInspectionEdits) (*ui.InspectionDocument, error) {
		return s.SetWorkspaceField(scope, key, value)
	}
}

func editedPage(name string) func(*mapInspectionEdits) (*ui.InspectionDocument, error) {
	return func(s *mapInspectionEdits) (*ui.InspectionDocument, error) {
		if d, err := s.SetWorkspaceField("pages", "page", name); err != nil {
			return d, err
		}
		return s.SetWorkspaceField("pages", "body", "Текст "+name)
	}
}

// editorHeld is what s holds of the map, its texts and the mod's pages.
func editorHeld(t *testing.T, s *mapInspectionEdits) map[string]string {
	t.Helper()
	b, err := s.mapBytes(mapSave)
	if err != nil {
		t.Fatal(err)
	}
	held := map[string]string{"map": string(b)}
	for name, b := range s.workspace.ownPages() {
		held["page "+name] = string(b)
	}
	for name, b := range s.workspace.Dialogues {
		held["dialogue "+name] = string(b)
	}
	for _, scope := range []string{ui.ModScreensScope, ui.ModSettingsScope} {
		for _, f := range s.WorkspaceFields(scope) {
			held[scope+" "+f.Key] = fmt.Sprint(f.TextValue, f.Value)
		}
	}
	held["package title"] = s.workspace.Package.Title
	return held
}

// Each kind of edit is unsaved work until the save of its home, and a fresh
// editor over the same file then holds what this one held: for a map of the
// mod with the mod's pages, for a map of no mod, which has none, and with the
// texts inside it.
func TestMapEditorSavesEveryKindOfEdit(t *testing.T) {
	for _, row := range []struct {
		name          string
		loose, inside bool
	}{{"map of the mod", false, false}, {"own file", true, false}, {"own file, texts inside", true, true}} {
		t.Run(row.name, func(t *testing.T) {
			f, e, spare, dir := makeMapEditor(t, "ru")
			_ = e.Key("escape")
			if row.loose {
				path := filepath.Join(t.TempDir(), "99999.almx")
				writeTestPlayInput(t, path, spare.model.Bytes())
				if err := e.Open(path); err != nil {
					t.Fatal(err)
				}
			}
			s := e.Document().Edits.(*mapInspectionEdits)
			if err := s.prepareWorkspace(); err != nil {
				t.Fatal(err)
			}
			if row.inside {
				if _, err := s.ExtendScript(); err != nil {
					t.Fatal(err)
				}
				if err := s.SetTextsInside(true); err != nil {
					t.Fatal(err)
				}
			}
			for _, k := range editorKinds {
				if row.loose && !strings.HasPrefix(k.part, "map") && !strings.HasPrefix(k.part, "page ") && !strings.HasPrefix(k.part, "dialogue ") {
					continue
				}
				was := editorHeld(t, s)[k.part]
				if _, err := k.edit(s); err != nil {
					t.Fatalf("%s: %v", k.name, err)
				}
				if editorHeld(t, s)[k.part] == was || !s.Dirty() {
					t.Fatalf("%s: the edit changed no %s or is not unsaved work", k.name, k.part)
				}
			}
			want := editorHeld(t, s)
			key := "savemod"
			if row.loose {
				key = "saveas"
			}
			if err := pastNotice(e, key); err != nil || e.Dirty() {
				t.Fatalf("Save: %v, unsaved %v", err, e.Dirty())
			}
			x := *f.x
			x.mod, x.openMaps = nil, nil
			if !row.loose {
				if err := x.SetMod(dir); err != nil {
					t.Fatal(err)
				}
			}
			d, err := x.Open(s.source)
			if err != nil {
				t.Fatal(err)
			}
			fresh := d.Edits.(*mapInspectionEdits)
			if err := fresh.prepareWorkspace(); err != nil {
				t.Fatal(err)
			}
			got := editorHeld(t, fresh)
			for _, part := range slices.Sorted(maps.Keys(want)) {
				if got[part] != want[part] {
					t.Errorf("%s differs in a fresh editor: %d bytes, want %d", part, len(got[part]), len(want[part]))
				}
			}
		})
	}
}
