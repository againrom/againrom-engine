package ui

import (
	"errors"
	"fmt"
	"image"
	"strconv"
	"strings"
	"testing"
	"time"

	"againrom/pkg/words"
	"github.com/hajimehoshi/ebiten/v2"
)

type modesWorkspace struct {
	modesFull
	fields  []InspectionField
	maps    InspectionField // the mod's list of maps
	confirm *WorkspaceConfirmation
	leave   *WorkspaceLeave
	// dirtyOnEdit makes any field edit leave unsaved changes behind.
	dirtyOnEdit bool
	// status is the mod's open/packed/issues/warnings status.
	status ModStatus
	// graph is the campaign graph; empty, W has no graph page.
	graph         CampaignGraphPage
	graphFields   []InspectionField
	handoutFields []InspectionField
	addFields     []InspectionField
	graphRefusal  error
	// inMod makes another map open beside the open one, as in an open mod.
	inMod       bool
	actions     []ModMapAction
	actionsOpen bool
	openInMod   bool
}

func (p *modesWorkspace) InMod() bool                                    { return p.inMod }
func (p *modesWorkspace) OtherMod(string) bool                           { return false }
func (p *modesWorkspace) MissionNumber() int                             { return 25 }
func (p *modesWorkspace) MapDirty() bool                                 { return p.dirty }
func (p *modesWorkspace) MapSource() string                              { return "" }
func (p *modesWorkspace) Shown(InspectionEdits, []InspectionEdits) error { return nil }

func (p *modesWorkspace) ModStatus() ModStatus { return p.status }

func (p *modesWorkspace) CampaignGraph() CampaignGraphPage { return p.graph }

func newModesWorkspace() *modesWorkspace {
	return &modesWorkspace{status: ModStatus{Open: true}, fields: []InspectionField{
		{Key: "folder", Label: "Folder", Text: true, TextValue: "working"},
		{Key: "title", Label: "Name", Text: true, TextValue: "River"},
		{Key: "after", Label: "After win", Value: 20, Column: 1, Choices: []InspectionChoice{{Value: 20, Label: "Campaign 20"}, {Value: 25, Label: "Crossing"}}},
		{Key: "source", Label: "Mission", Value: 1, Choices: []InspectionChoice{{Value: 1, Label: "Crossing (25)"}, {Value: 2, Label: "Watch (26)"}}},
		{Key: "party.0.character", Label: "Member / Leader", Value: 0, Column: 1, Choices: []InspectionChoice{{Value: 0, Label: "Aila"}, {Value: 1, Label: "Sellsword"}}},
		{Key: "party.0.level", Label: "Level", Value: 2, Column: 1, Parent: "party.0."},
		{Key: "add", Label: "Add open map", Action: true},
	}, maps: InspectionField{Key: "map", Label: "Maps of the mod", ReadOnly: true, Value: 1, Choices: []InspectionChoice{
		{Value: 1, Label: "crossing.alm: guest 25 after 20"}, {Value: 2, Label: "watch.alm: guest 26 after 25, replaces 3"},
		{Value: 3, Label: "7.alm: replaces 7 by name"}, {Value: 4, Label: "spare.alm: unused"}, {Value: 5, Label: "gone.alm: missing"}},
		ChoiceLines: [][]string{nil, {"watch.alm: guest 26 after 25,", "replaces 3"}}}}
}

// ModMaps is the package field "map": the mod's list of maps.
func (p *modesWorkspace) ModMaps() InspectionField { return p.maps }

func (p *modesWorkspace) WorkspaceFields(scope string) []InspectionField {
	if strings.HasPrefix(scope, "campaign.") && scope != "campaign.0" {
		return p.graphFields
	}
	if scope == GraphAddScope {
		return p.addFields
	}
	if scope == graphPickScope {
		return p.handoutFields
	}
	if scope == "package" {
		return p.fields
	}
	return nil
}
func (p *modesWorkspace) SetWorkspaceField(scope, key, value string) (*InspectionDocument, error) {
	fields := p.fields
	if strings.HasPrefix(scope, "campaign.") {
		if p.graphRefusal != nil {
			return nil, p.graphRefusal
		}
		fields = p.graphFields
	}
	if scope == graphPickScope {
		fields = p.handoutFields
	}
	if scope == GraphAddScope {
		fields = p.addFields
	}
	if key == "folder" && p.leave != nil {
		return nil, p.leave
	}
	if key == "publish" && p.confirm != nil {
		return nil, p.confirm
	}
	if n, err := strconv.ParseInt(value, 10, 64); key == "map" && err == nil {
		p.maps.Value = n
	}
	for i := range fields {
		if fields[i].Key == key {
			if fields[i].Text {
				fields[i].TextValue = value
			} else {
				n, e := strconv.ParseInt(value, 10, 64)
				if e != nil && !fields[i].Action {
					return nil, e
				}
				fields[i].Value = n
			}
		}
	}
	if p.dirtyOnEdit && key != "folder" {
		p.leave = &WorkspaceLeave{Folder: "other-mod"}
	}
	return p.next("Workspace %s %s %q", scope, key, value)
}

func TestModWindowUsesTheSharedSaveDiscardCancelQuestion(t *testing.T) {
	for _, choice := range []int{leaveSave, leaveGo, leaveStay} {
		e, calls := newModesEditor(t, "workspace")
		p := e.doc.Edits.(*modesWorkspace)
		p.leave = &WorkspaceLeave{Folder: "other-mod"}
		_ = e.Key("package")
		if !e.FocusModField("folder") {
			t.Fatal("missing folder field")
		}
		_ = e.Key("clear")
		e.TextInput("other-mod")
		_ = e.Key("enter")
		if !asked(e) || !e.prompt.then.workspace {
			t.Fatal("folder change did not reach the shared question")
		}
		leaveButton(t, e, choice)
		if choice == leaveSave {
			if e.prompt.kind != promptSave {
				t.Fatal("Save did not use Save As", e.prompt.kind)
			}
			_ = e.Key("clear")
			e.TextInput("copy.alm")
			if err := e.Key("enter"); err != nil {
				t.Fatal(err)
			}
		}
		opened := false
		for _, line := range calls.lines {
			opened = opened || line == "Workspace package folder-open \"other-mod\""
		}
		if opened != (choice != leaveStay) || e.ExitAsked() {
			t.Fatal("question chose the wrong continuation", choice, calls.lines)
		}
	}
}

func TestModWindowPublishConfirmationKeepsItsTargetAndShowsTheExplicitAction(t *testing.T) {
	e, calls := newModesEditor(t, "workspace")
	p := e.doc.Edits.(*modesWorkspace)
	p.confirm = &WorkspaceConfirmation{Action: "publish-replace", Message: "Replace this target?", Confirm: "Replace"}
	_ = e.Key("package")
	if !e.FocusModField("publish") {
		t.Fatal("missing Publish footer")
	}
	_ = e.Key("enter")
	s, _, _ := e.modSpec()
	if e.modConfirm != "publish-replace" || len(s.Buttons) != 2 || s.Buttons[0] != "Replace" {
		t.Fatal("missing explicit confirmation", s.Buttons)
	}
	before := len(calls.lines)
	for _, key := range []string{"cardup", "saveas", "testplay", "undo"} {
		_ = e.Key(key)
	}
	for range 5 {
		_ = e.Key("tab")
		if e.obj.focus < len(e.obj.fields) {
			t.Fatal("confirmation focus entered fields")
		}
	}
	if len(calls.lines) != before {
		t.Fatal("confirmation changed the target", calls.lines)
	}
	_ = e.Key("escape")
	if e.modConfirm != "" || len(calls.lines) != before {
		t.Fatal("Cancel performed an action")
	}
}

func TestModWindowTabAnswersAWaitingConfirmationAsCancel(t *testing.T) {
	for _, byKey := range []bool{false, true} {
		e, calls := newModesEditor(t, "workspace")
		p := e.doc.Edits.(*modesWorkspace)
		p.graph = modesGraph()
		p.confirm = &WorkspaceConfirmation{Action: "publish-replace", Message: "Replace this target?", Confirm: "Replace"}
		_ = e.Key("package")
		if e.modPage != modPageFields {
			t.Fatal("the window opens on page", e.modPage)
		}
		if !e.FocusModField("publish") {
			t.Fatal("missing Publish footer")
		}
		_ = e.Key("enter")
		if e.modConfirm == "" {
			t.Fatal("no confirmation waits")
		}
		before := len(calls.lines)
		if byKey {
			_ = e.Key("package")
		} else {
			s, _, _ := e.modSpec()
			r := layoutPopup(s, e.font, e.bodyFont()).Tabs[1]
			e.windowPress(popObject, r.Min.Add(r.Size().Div(2)), false)
		}
		if e.modPage != modPageGraph || e.modConfirm != "" || len(calls.lines) != before {
			t.Fatalf("byKey %v: page %d confirm %q calls %v", byKey, e.modPage, e.modConfirm, calls.lines[before:])
		}
	}
}

func TestModWindowMouseMissionSwitchAcceptsTheFocusedField(t *testing.T) {
	e, _ := newModesEditor(t, "workspace")
	_ = e.Key("package")
	e.FocusModField("title")
	_ = e.Key("clear")
	e.TextInput("Accepted by click")
	s, _, _ := e.modSpec()
	l := layoutPopup(s, e.font, e.bodyFont())
	clicked := false
	for _, row := range l.Rows {
		if actions := e.obj.rowActs[row.Index]; len(actions) > 0 && actions[0] == "2" && len(row.Buttons) > 0 {
			modesClick(e, center(row.Buttons[0]))
			clicked = true
			break
		}
	}
	p := e.doc.Edits.(*modesWorkspace)
	if !clicked || p.fields[1].TextValue != "Accepted by click" || p.fields[3].Value != 2 {
		t.Fatal("mission switch discarded the focused field", p.fields)
	}
}

func TestModWindowClickOnAnotherFieldAppliesTheTypedField(t *testing.T) {
	e, _ := newModesEditor(t, "workspace")
	_ = e.Key("package")
	e.FocusModField("title")
	_ = e.Key("clear")
	e.TextInput("Kept by click")
	s, _, _ := e.modSpec()
	l := layoutPopup(s, e.font, e.bodyFont())
	for _, row := range l.Rows {
		if i, ok := e.obj.rowField[row.Index]; ok && e.obj.fields[i].Key == "folder" {
			modesClick(e, center(row.Control))
			break
		}
	}
	p := e.doc.Edits.(*modesWorkspace)
	if p.fields[1].TextValue != "Kept by click" {
		t.Fatal("a click on another field dropped the typed text", p.fields[1].TextValue)
	}
}

func TestModWindowMissionRowsHaveNoDropdownInBothLanguages(t *testing.T) {
	for _, lang := range []string{"en", "ru"} {
		for _, size := range []image.Point{{1024, 768}, {640, 480}} {
			t.Run(fmt.Sprintf("%s/%dx%d", lang, size.X, size.Y), func(t *testing.T) {
				e := modesWordsEditor(t, "workspace", lang, size)
				host := e.doc.Edits.(*modesWorkspace)
				host.graph = modesGraph()
				if err := e.Key("package"); err != nil {
					t.Fatal(err)
				}
				for tab, page := range e.modPages() {
					e.turnModPage(tab)
					s, _, _ := e.modSpec()
					l := layoutPopup(s, e.font, e.bodyFont())
					rows := 0
					for _, rr := range l.Rows {
						if len(e.obj.rowActs[rr.Index]) == 0 {
							continue
						}
						rows++
						row := s.Rows[rr.Index]
						if !rr.Control.Empty() || row.Label == "" || len(rr.Buttons) != 1 || len(row.Buttons) != 1 || row.Buttons[0] != e.word("editor.mod.open") {
							t.Errorf("page %d mission %q: control %v, buttons %v / %q", page, row.Label, rr.Control, rr.Buttons, row.Buttons)
						}
					}
					want := 0
					if page == modPageFields {
						want = len(host.fields[3].Choices)
					}
					if rows != want {
						t.Errorf("page %d: laid out %d mission rows, want %d", page, rows, want)
					}
				}
			})
		}
	}
}

func TestModWindowUsesSharedRowsAndFocusedFieldsBlockCanvasInBothLanguages(t *testing.T) {
	for _, lang := range []string{"en", "ru"} {
		e, calls := newModesEditor(t, "workspace")
		e.places[popObject].placed = false // W opens centred
		e.SetWords(words.For(lang))
		e.Layout(640, 480)
		if err := e.Key("package"); err != nil {
			t.Fatal(err)
		}
		s, _, ok := e.objectSpec()
		l := layoutPopup(s, e.font, e.bodyFont())
		if !ok || s.Columns != 2 || !l.Rect.In(image.Rect(0, e.barHeight(), 640, 480)) || len(l.Buttons) != len(modButtons) {
			t.Fatalf("%s mod window layout: %v", lang, l.Rect)
		}
		if !e.FocusModField("folder") {
			t.Fatal("missing folder field")
		}
		before := len(calls.lines)
		for _, key := range []string{"unit", "clone", "delete", "drop", "field", "new"} {
			_ = e.Key(key)
		}
		modesClick(e, image.Pt(400, 400))
		if len(calls.lines) != before {
			t.Fatal("mod window leaked a canvas command", calls.lines)
		}
		if !e.FocusModField("after") {
			t.Fatal("missing shared choice field")
		}
		_ = e.Key("enter")
		e.TextInput("cross")
		_ = e.Key("enter")
		if e.obj.fields[e.obj.focus].Value != 25 {
			t.Fatal("named choice did not commit", calls.lines)
		}
		if !e.FocusModField("title") {
			t.Fatal("missing title")
		}
		_ = e.Key("clear")
		e.TextInput("Changed")
		_ = e.Key("enter")
		if !e.ModWindowOpen() {
			t.Fatal("accepting a value closed W")
		}
		_ = e.Key("escape")
		if e.ModWindowOpen() {
			t.Fatal("Escape did not close W")
		}
	}
}

func TestPopupColumnScrollingKeepsTheOtherColumnFixed(t *testing.T) {
	s := popupSpec{Columns: 2, Width: 620, MaxRows: 5, Top: 7, ColumnTops: []int{0, 7}}
	for col := 0; col < 2; col++ {
		for n := 0; n < 14; n++ {
			s.Rows = append(s.Rows, popupRow{Kind: popupText, Column: col, Label: fmt.Sprint(col, n)})
		}
	}
	l := layoutPopup(s, nil, nil)
	if len(l.Rows) != 10 {
		t.Fatal("independent columns", len(l.Rows))
	}
	if l.Rows[0].Index != 0 || l.Rows[5].Index != 21 {
		t.Fatal("column scroll moved identity", l.Rows)
	}
}

func TestModWindowNativeKeysReachSaveHistoryAndReverseFocus(t *testing.T) {
	e, calls := newModesEditor(t, "workspace")
	_ = e.Key("package")
	e.FocusModField("title")
	e.TextInput("x")
	before := len(calls.lines)
	updateEditorKeys(t, e, ebiten.KeyControl, ebiten.KeyZ)
	if len(calls.lines) != before {
		t.Fatal("text undo reached project history")
	}
	_ = e.Key("clear")
	e.TextInput("Accepted")
	_ = e.Key("enter")
	updateEditorKeys(t, e, ebiten.KeyControl, ebiten.KeyS)
	if len(calls.lines) == 0 || calls.lines[len(calls.lines)-1] != "Workspace package save \"\"" {
		t.Fatal("Ctrl+S did not save the mod", calls.lines)
	}
	e.FocusModField("title")
	updateEditorKeys(t, e, ebiten.KeyShift, ebiten.KeyTab)
	if e.obj.fields[e.obj.focus].Key != "folder" {
		t.Fatal("Shift+Tab did not move backward")
	}
}

// W opens on Missions with status-line issues and clickable warnings, has no
// Overview or Texts tab, and shows the start screen without tabs when no mod
// is open.
func TestModWindowOpensOnMissionsWithStatusLineAndStartScreen(t *testing.T) {
	e, _ := newModesEditor(t, "workspace")
	host := e.doc.Edits.(*modesWorkspace)
	host.graph = modesGraph()
	host.status = ModStatus{
		Open:     true,
		Issues:   []string{"The game refuses its missions: bad map"},
		Warnings: []ModStatusLine{{Text: "Check missions", Page: ModMissionsPage}},
	}
	_ = e.Key("package")
	s, _, ok := e.modSpec()
	if !ok || e.modPage != modPageFields || len(s.Tabs) != 2 || s.ActiveTab != 0 {
		t.Fatalf("page %d tabs %v active %d", e.modPage, s.Tabs, s.ActiveTab)
	}
	lines := strings.Join(e.PopupLines(), "\n")
	for _, want := range []string{"The game refuses its missions: bad map", "Check missions", "River"} {
		if !strings.Contains(lines, want) {
			t.Fatalf("mod window lacks %q:\n%s", want, lines)
		}
	}
	e.turnModPage(1)
	if e.modPage != modPageGraph {
		t.Fatalf("tab 1 left page %d", e.modPage)
	}
	s, _, _ = e.modSpec()
	l := layoutPopup(s, e.font, e.bodyFont())
	clicked := false
	for i, rect := range l.Notes {
		if i < len(s.Notes) && strings.Contains(s.Notes[i], "Check missions") {
			modesClick(e, center(rect))
			clicked = true
			break
		}
	}
	if !clicked || e.modPage != modPageFields {
		t.Fatalf("warning note click: clicked %v page %d", clicked, e.modPage)
	}
	_ = e.Key("package")
	if e.modPage != modPageGraph || !e.ModWindowOpen() {
		t.Fatalf("the window's key left page %d, open %v", e.modPage, e.ModWindowOpen())
	}
	// Wrapped warnings scroll by records, each shown whole.
	var texts []string
	we := modesWordsEditor(t, "workspace", "en", image.Pt(1280, 1080))
	whost := we.doc.Edits.(*modesWorkspace)
	whost.status = ModStatus{Open: true}
	for i := range 5 {
		texts = append(texts, fmt.Sprintf("Warning %d %s", i+1, strings.TrimSpace(strings.Repeat("wide words that fill the notes line again and again ", 6))))
		whost.status.Warnings = append(whost.status.Warnings, ModStatusLine{Text: texts[i], Page: ModMissionsPage})
	}
	_ = we.Key("package")
	for top := range 3 {
		we.modNotesTop = top
		s, _, _ := we.modSpec()
		var recs []string
		wrapped := false
		for i := range len(s.Notes) - 1 {
			if s.NoteMeta[i].Cont {
				recs[len(recs)-1] += " " + s.Notes[i]
				wrapped = true
			} else {
				recs = append(recs, s.Notes[i])
			}
		}
		if len(recs) == 0 || strings.Join(strings.Fields(recs[0]), " ") != texts[top] || !wrapped {
			t.Fatalf("top %d: the notes show %q, want record %d first and wrapped", top, recs, top+1)
		}
		for i, r := range recs {
			if strings.Join(strings.Fields(r), " ") != texts[top+i] {
				t.Fatalf("top %d: record %d reads %q, want all of %q", top, i, r, texts[top+i])
			}
		}
	}
	// With no mod open, W shows the start screen with no tabs and Open other.
	host.status = ModStatus{Open: false}
	if s, _, _ := e.modSpec(); len(s.Tabs) != 0 || len(s.Buttons) != len(modStartButtons) {
		t.Fatalf("start screen: tabs %v buttons %v", s.Tabs, s.Buttons)
	}
}

// noMapHost is a mod host that changes nothing with no map open.
type noMapHost struct{ *modesWorkspace }

func (noMapHost) SetWorkspaceField(scope, key, value string) (*InspectionDocument, error) {
	return nil, errors.New("open a map first")
}

// With no map open W opens the mod window over the map list through the
// mod host; its tabs and buttons answer, and what edits a map's own data
// keeps its message.
func TestModWindowOpensWithNoMapOpen(t *testing.T) {
	e, _ := newModesEditor(t, "workspace")
	host := e.doc.Edits.(*modesWorkspace)
	host.graph = modesGraph()
	e.doc, e.catalog = nil, true
	e.SetModHost(func() ModWindowHost { return noMapHost{host} })
	if err := e.Key("pages"); err != nil || e.ModWindowOpen() || e.message == "" {
		t.Fatalf("pages with no map: %v window %v message %q", err, e.ModWindowOpen(), e.message)
	}
	if err := e.Key("package"); err != nil || !e.ModWindowOpen() {
		t.Fatalf("W with no map: %v window %v", err, e.ModWindowOpen())
	}
	if field, _, _ := e.FieldFocus(); field != -1 || e.obj.focus != -1 {
		t.Fatalf("W with no map: field %d, control %d", field, e.obj.focus)
	}
	s, _, ok := e.modSpec()
	if !ok || e.modPage != modPageFields || len(s.Tabs) != 2 {
		t.Fatalf("page %d tabs %v", e.modPage, s.Tabs)
	}
	l := layoutPopup(s, e.font, e.bodyFont())
	_ = e.ChromeImage()
	for _, p := range []image.Point{center(l.Tabs[1]), {X: 2, Y: 2}, {X: 900, Y: 500}} {
		e.Pointer(Input{CursorX: p.X, CursorY: p.Y}, time.Unix(1, 0))
		_ = e.ChromeImage()
	}
	modesClick(e, center(l.Tabs[1]))
	if e.modPage != modPageGraph || !e.ModWindowOpen() {
		t.Fatalf("the graph tab left page %d", e.modPage)
	}
	for _, key := range []string{"tab", "backtab", "package", "package"} {
		if err := e.Key(key); err != nil {
			t.Fatalf("%s: %v", key, err)
		}
	}
	// On the start screen, Open other with no path window asks for the typed path.
	host.status = ModStatus{Open: false}
	s, _, _ = e.modSpec()
	l = layoutPopup(s, e.font, e.bodyFont())
	modesClick(e, center(l.Buttons[0]))
	if !e.ModWindowOpen() || e.doc != nil {
		t.Fatalf("Open other left window %v map %v", e.ModWindowOpen(), e.doc != nil)
	}
	if e.prompt.kind != promptMapsFolder || e.prompt.scope != "folder" || e.message == "" {
		t.Fatalf("Open other with no path window: prompt %d for %q, message %q", e.prompt.kind, e.prompt.scope, e.message)
	}
	e.dropPrompt()
	e.message = ""
	s, _, _ = e.modSpec()
	l = layoutPopup(s, e.font, e.bodyFont())
	modesClick(e, center(l.Buttons[len(l.Buttons)-1]))
	if e.ModWindowOpen() || !e.catalog {
		t.Fatalf("Close left window %v catalog %v (confirm %q, prompt %d, message %q)", e.ModWindowOpen(), e.catalog, e.modConfirm, e.prompt.kind, e.message)
	}
}

func (p *modesWorkspace) ModMapActions() ([]ModMapAction, bool) { return p.actions, p.actionsOpen }

func (p *modesWorkspace) OpenMapInMod() bool { return p.openInMod }

func TestModWindowStretchButtonResizesTheWindow(t *testing.T) {
	for _, sized := range []bool{false, true} {
		e, _ := newModesEditor(t, "workspace")
		e.window = image.Pt(1920, 1080)
		_ = e.Key("package")
		rect := func() image.Rectangle {
			s, _, _ := e.objectSpec()
			return layoutPopup(s, e.font, e.bodyFont()).Rect
		}
		if sized {
			e.drag, e.dragEdge = popObject, edgeRight|edgeBottom
			e.resizePopup(image.Pt(-200, -100))
			e.drag, e.dragEdge = popNone, 0
		}
		press := func() {
			s, _, _ := e.objectSpec()
			r := layoutPopup(s, e.font, e.bodyFont()).Stretch
			e.chromePress(popObject, r.Min.Add(r.Size().Div(2)), false)
		}
		before := rect()
		press()
		full := rect()
		press()
		t.Logf("sized %v: before %v stretched %v again %v modFull %v", sized, before, full, rect(), e.modFull)
		if full == before || full.Dx() < 1900 || rect() == full || rect().Dx() >= full.Dx() {
			t.Errorf("sized %v: stretch %v -> %v -> %v", sized, before, full, rect())
		}
	}
}
