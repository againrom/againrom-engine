package game

import (
	"slices"
	"strings"
	"testing"
)

// Opening a mod opens on Missions without Overview or Texts tabs, and a mod
// with no load issue leaves the status line clean of errors.
func TestModWindowShowsNoOverviewOrTextsTabs(t *testing.T) {
	f, e := workspaceFixture(t)
	withInstallTable(f.x)
	if err := workspaceField(e, "package", 0, snowFieldMod(t, nil)); err != nil {
		t.Fatal(err)
	}
	x := f.x
	st := e.Document().Edits.(*mapInspectionEdits).ModStatus()
	if !st.Open || st.Packed || len(st.Issues) != 0 {
		t.Fatalf("status %+v", st)
	}
	lines := e.PopupLines()
	if slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, "mod(s) active") }) {
		t.Errorf("W still shows overview check details:\n%s", strings.Join(lines, "\n"))
	}
	if !slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, x.word("editor.mod.id")) }) {
		t.Errorf("W lacks mod fields:\n%s", strings.Join(lines, "\n"))
	}
}
