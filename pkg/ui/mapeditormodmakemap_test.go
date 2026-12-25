package ui

import (
	"errors"
	"image"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/pathdialog"
)

func modMapActionsEditor(t *testing.T, lang string, size image.Point) (*MapEditor, *modesWorkspace) {
	t.Helper()
	e := modesWordsEditor(t, "workspace", lang, size)
	p := e.doc.Edits.(*modesWorkspace)
	p.actionsOpen = true
	p.actions = []ModMapAction{
		{Label: "spare.alm: " + e.plainWord("editor.mod.map.unused"), Buttons: []ModMapButton{
			{Caption: e.plainWord("editor.mod.makemission"), Key: "makemission", Value: "maps/spare.alm"},
			{Caption: e.plainWord("editor.mod.makereplace"), Key: "makemission", Value: "maps/spare.alm", Tip: "tip", Pick: &InspectionField{Key: "makemission", Label: "Mission", Value: 30, Choices: []InspectionChoice{{Value: 30, Label: "30"}, {Value: 50, Label: "50: Title"}}}}}},
	}
	if err := e.Key("package"); err != nil {
		t.Fatal(err)
	}
	return e, p
}

// listButton is the button under the mod's list with the caption.
func listButton(t *testing.T, e *MapEditor, caption string) image.Point {
	t.Helper()
	s, _ := e.treeSpec()
	n := slices.Index(s.Buttons, caption)
	if n < 0 {
		t.Fatalf("under the list stand %q, not %q", s.Buttons, caption)
	}
	return center(layoutPopup(s, e.font, e.bodyFont()).Buttons[n])
}

func TestAddMapsFromFolderAsksTheSystemFolderWindow(t *testing.T) {
	e, p := modMapActionsEditor(t, "en", image.Pt(1280, 800))
	requests := make(chan pathdialog.Request, 1)
	bindEditorDialog(e, func(r pathdialog.Request) (pathdialog.Result, error) {
		requests <- r
		return pathdialog.Result{Path: "C:/maps"}, nil
	}, t.TempDir())
	modesClick(e, listButton(t, e, e.word("editor.modlist.add")))
	finishEditorDialog(t, e)
	if r := <-requests; r.Kind != pathdialog.ChooseFolder {
		t.Fatalf("the window asked for kind %v", r.Kind)
	}
	if got := p.calls.lines[len(p.calls.lines)-1]; got != `Workspace package addmaps "C:/maps"` {
		t.Fatalf("the answer reached the host as %q", got)
	}
	if e.prompt.open() {
		t.Fatal("a typed field stands where the system window answered")
	}
}

func TestAddMapsFromFolderFallsBackToATypedFolder(t *testing.T) {
	for name, ask := range map[string]func(pathdialog.Request) (pathdialog.Result, error){
		"no window": nil,
		"unavailable": func(pathdialog.Request) (pathdialog.Result, error) {
			return pathdialog.Result{}, pathdialog.ErrUnavailable
		},
		"failed": func(pathdialog.Request) (pathdialog.Result, error) { return pathdialog.Result{}, errors.New("broken") },
	} {
		t.Run(name, func(t *testing.T) {
			e, p := modMapActionsEditor(t, "en", image.Pt(1280, 800))
			bindEditorDialog(e, ask, t.TempDir())
			modesClick(e, listButton(t, e, e.word("editor.modlist.add")))
			finishEditorDialog(t, e)
			if e.prompt.kind != promptMapsFolder {
				t.Fatalf("no typed field asks: prompt %d", e.prompt.kind)
			}
			e.TextInput("D:/folder")
			if err := e.Key("enter"); err != nil {
				t.Fatal(err)
			}
			if got := p.calls.lines[len(p.calls.lines)-1]; got != `Workspace package addmaps "D:/folder"` {
				t.Fatalf("the typed folder reached the host as %q", got)
			}
			if strings.TrimSpace(e.promptTitle()) == "" {
				t.Fatal("the prompt has no title")
			}
		})
	}
}
