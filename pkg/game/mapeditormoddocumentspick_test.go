package game

import (
	"path/filepath"
	"slices"
	"testing"

	"againrom/pkg/pathdialog"
	"againrom/pkg/ui"
)

// The Documents page's add-picture button asks the host for a PNG before it
// imports anything, as the page's other picture buttons do.
func TestDocumentsAddPictureButtonAsksTheHostForAPNG(t *testing.T) {
	_, e := workspaceFixture(t)
	if err := workspaceField(e, "package", 0, filepath.Join(t.TempDir(), "authored-map")); err != nil {
		t.Fatal(err)
	}
	called := installInspectionDialog(e, t.TempDir(), pathdialog.Result{})
	for range 40 { // the window's key turns its page
		if e.FocusModField(ui.DocumentNewKey) {
			break
		}
		if err := e.Key("package"); err != nil {
			t.Fatal(err)
		}
	}
	if !e.FocusModField(ui.DocumentNewKey) {
		t.Fatal("the Documents page has no New button")
	}
	if err := e.Key("enter"); err != nil {
		t.Fatal(err)
	}
	fields := e.Document().Edits.(*mapInspectionEdits).WorkspaceFields(ui.ModDocumentsScope)
	n := slices.IndexFunc(fields, func(f ui.InspectionField) bool { return f.Key == "register.0.addpicture" })
	r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlField, N: n})
	if n < 0 || !ok {
		t.Fatalf("no add-picture button (field %d)", n)
	}
	messageClick(t, e, r, ok)
	request := finishInspectionDialog(t, e, called, pathdialog.OpenFile)
	if len(request.Filters) != 1 || !slices.Equal(request.Filters[0].Extensions, []string{"png"}) {
		t.Fatalf("request %+v", request)
	}
}
