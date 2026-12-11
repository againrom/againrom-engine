package ui

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"
)

// pairedTextsHost supplies inline EN/RU paired text fields on Missions.
type pairedTextsHost struct{ *modesWorkspace }

func (h pairedTextsHost) WorkspaceFields(scope string) []InspectionField {
	if scope == "package" {
		return []InspectionField{
			{Key: "missiontitle.en", Label: "Name", Tag: "EN", Pair: "missiontitle.ru", Text: true, TextValue: "Crossing", Column: 1},
			{Key: "missiontitle.ru", Label: "Name", Tag: "RU", Text: true, TextValue: "Pereprava", Column: 1},
			{Key: "missionbriefing.en", Label: "Briefing", Tag: "EN", Pair: "missionbriefing.ru", Text: true, TextValue: "Hold the bridge", Column: 1},
			{Key: "missionbriefing.ru", Label: "Briefing", Tag: "RU", Text: true, TextValue: "Uderzhat most", Column: 1},
		}
	}
	return h.modesWorkspace.WorkspaceFields(scope)
}

// Paired EN/RU fields fit side by side on one row at every window size, with
// no Overview or Texts tab in the tab bar.
func TestModInlinePairedTextsHaveFocusedLayoutProperties(t *testing.T) {
	for _, size := range modPageSizes {
		e := modesWordsEditor(t, "workspace", "en", size)
		host := e.doc.Edits.(*modesWorkspace)
		host.graph = modesGraph()
		e.doc.Edits = pairedTextsHost{host}
		_ = e.Key("package")
		tabs, _ := e.modTabs()
		for _, tab := range tabs {
			if tab == "Overview" || tab == "Texts" {
				t.Fatalf("%v: removed tab %q still shown in %v", size, tab, tabs)
			}
		}
		modPageProperties(t, e, image.Rect(0, 0, size.X, size.Y), fmt.Sprint(size))
	}
}

// Clicking either side of an EN/RU paired row focuses and commits that
// language's field; Tab moves from EN to RU.
func TestModInlinePairedTextsEditBothLanguages(t *testing.T) {
	e, calls := newModesEditor(t, "workspace")
	host := e.doc.Edits.(*modesWorkspace)
	host.fields = []InspectionField{
		{Key: "missiontitle.en", Label: "Name", Tag: "EN", Pair: "missiontitle.ru", Text: true, TextValue: "Crossing", Column: 1},
		{Key: "missiontitle.ru", Label: "Name", Tag: "RU", Text: true, TextValue: "Pereprava", Column: 1},
		{Key: "missionbriefing.en", Label: "Briefing", Tag: "EN", Pair: "missionbriefing.ru", Text: true, TextValue: "Hold the bridge", Column: 1},
		{Key: "missionbriefing.ru", Label: "Briefing", Tag: "RU", Text: true, TextValue: "Uderzhat most", Column: 1},
	}
	_ = e.Key("package")
	s, l := modLayout(t, e)
	var pairRow popupRowRect
	found := false
	for _, r := range l.Rows {
		if !r.Control.Empty() && !r.Control2.Empty() {
			pairRow, found = r, true
			break
		}
	}
	if !found {
		t.Fatalf("no side-by-side paired row laid out: %+v", s.Rows)
	}
	if pairRow.Control.Max.X > pairRow.Control2.Min.X {
		t.Fatalf("EN %v overlaps RU %v", pairRow.Control, pairRow.Control2)
	}
	modesClick(e, boxMidpoint(pairRow.Control))
	_ = e.Key("clear")
	e.TextInput("Bridge")
	_ = e.Key("enter")
	_ = e.Key("tab")
	_ = e.Key("clear")
	e.TextInput("Most")
	_ = e.Key("enter")
	got := strings.Join(calls.lines, "\n")
	if !strings.Contains(got, `Workspace package missiontitle.en "Bridge"`) || !strings.Contains(got, `Workspace package missiontitle.ru "Most"`) {
		t.Fatalf("paired edits did not reach both languages:\n%s", got)
	}
	// A page edit that changes the texts shows in the open window's fields.
	host.fields = slices.Clone(host.fields)
	host.fields[2].TextValue = "Hold the ford"
	if _, err := e.commandSetMapField(mapField{Scope: "pages", Key: "body", Value: "Hold the ford"}); err != nil {
		t.Fatal(err)
	}
	if i := slices.IndexFunc(e.obj.fields, func(f InspectionField) bool { return f.Key == "missionbriefing.en" }); i < 0 || e.obj.fields[i].TextValue != "Hold the ford" {
		t.Fatalf("the mod window kept its old texts: %+v", e.obj.fields)
	}
}
