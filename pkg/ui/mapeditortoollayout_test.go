package ui

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"againrom/pkg/scriptprofile"
	"againrom/pkg/words"
)

// menuKeys are the row keys of menu, "" for a heading.
func menuKeys(e *MapEditor, menu string) []string {
	var out []string
	for _, it := range e.menuItems(menu) {
		out = append(out, it.key)
	}
	return out
}

// Owner items 1, 3, 4, 6: File keeps its file rows before the moved rows.
func TestMapEditorMapMenuNamesItsRowsAndPutsTheBuiltInMapsBelow(t *testing.T) {
	e, _ := newModesEditor(t, "full")
	if got, want := menuKeys(e, "file"), []string{"new", "open", "newmod", "openmod", "recentmaps", "recentmods", "saveas", "savemod", "saveto", "textsinside", "tomod", "makemod", "catalog", "testplay", "undo", "redo", "search", "records", "closemap", "", "close"}; !slices.Equal(got, want) {
		t.Fatalf("the Map menu's rows are %v, want %v", got, want)
	}
	for _, c := range []struct {
		lang string
		want []string
	}{
		{"", []string{"Create new map", "Open...", "New mod...", "Open a mod...", "Last maps", "Last mods", "Save (Ctrl+S)", "Save mod (Ctrl+Alt+S)", "Save as... (Ctrl+Shift+S)", markWord(false, "Texts inside the map"), "Add to a mod...", "Make a mod from this map...", "Maps of the game..."}},
		{"russian", []string{"Создать новую карту", "Открыть...", "Новый мод...", "Открыть мод...", "Последние карты", "Последние моды", "Сохранить (Ctrl+S)", "Сохранить мод (Ctrl+Alt+S)", "Сохранить как... (Ctrl+Shift+S)", markWord(false, "Тексты внутри карты"), "Добавить в мод...", "Создать мод из карты...", "Карты игры..."}},
	} {
		e.SetWords(words.For(c.lang))
		var got []string
		for _, it := range e.menuItems("file")[:len(c.want)] {
			got = append(got, it.label)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q: the Map menu reads %q, want %q", c.lang, got, c.want)
		}
	}
	// The Open row opens the file dialog's route, the Maps of the game row the list.
	chromeClick(e, barPoint(t, e, "file"))
	chromeClick(e, menuPoint(t, e, menuKeyRow(t, e, "file", "catalog")))
	if !e.catalog {
		t.Fatal("Maps of the game... did not show the map list")
	}
}

// The map list shows the new-map sizes, then the single-player maps, then
// the multiplayer maps, each under its own heading.
func TestMapEditorMapListSplitsSingleAndMultiplayerMaps(t *testing.T) {
	e := NewMapEditor(panelFont(), []EditorMap{
		{Key: "new/32x32", Label: "New map 32 x 32"},
		{Key: "loose/Cross.ALM", Label: "Crossroads of Mystery (Cross.ALM)", Multiplayer: true},
		{Key: "scenario/10.alm", Label: "The First Contact (10.alm)"},
		{Key: "scenario/20.alm", Label: "The Way to the Capital (20.alm)"},
	}, nil)
	rows, maps := e.catalogRows()
	var got []string
	for _, r := range rows {
		got = append(got, r.Text)
	}
	want := []string{"Create new map", "  32 x 32", "Single-player maps", "  The First Contact (10.alm)", "  The Way to the Capital (20.alm)",
		"Multiplayer maps", "  Crossroads of Mystery (Cross.ALM)"}
	if !slices.Equal(got, want) {
		t.Fatalf("the map list reads %q, want %q", got, want)
	}
	if !slices.Equal(maps, []int{-1, 0, -1, 2, 3, -1, 1}) {
		t.Fatalf("the rows open maps %v", maps)
	}
	e.SetWords(words.For("russian"))
	rows, _ = e.catalogRows()
	if rows[0].Text != "Создать новую карту" || rows[2].Text != "Карты одиночной игры" || rows[5].Text != "Карты сетевой игры" {
		t.Fatalf("the Russian headings read %q, %q, %q", rows[0].Text, rows[2].Text, rows[5].Text)
	}
}

// Owner items 1, 4, 5, 6: File and Map lead the palettes; the utility menus end the bar.
func TestMapEditorBarListsThePanelsInTheirOrder(t *testing.T) {
	e, _ := newModesEditor(t, "full")
	var got []string
	for _, b := range e.barEntries() {
		got = append(got, b.key)
	}
	want := []string{"file", "panel", "scripts", "players", "groups", "units", "sacks", "cellspells", "structures", "objects", "trees", "tools", "view", "window"}
	if !slices.Equal(got, want) {
		t.Fatalf("the bar reads %v, want %v", got, want)
	}
	e.SetWords(words.For("russian"))
	var labels []string
	for _, b := range e.barEntries() {
		labels = append(labels, b.label)
	}
	if want := []string{"Файл", "Карта", "Сценарий", "Игроки", "Группы", "Отряды", "Мешки", "Ловушки и заклинания", "Постройки", "Объекты", "Деревья", "Инструменты", "Вид", "Окно"}; !slices.Equal(labels, want) {
		t.Fatalf("the Russian panels read %q, want %q", labels, want)
	}
}

// The Objects entry turns the object brush on in its one-kind mode and the
// Trees entry in its Forest mode; a second press turns it off.
func TestMapEditorObjectsAndTreesEntriesOpenTheObjectBrush(t *testing.T) {
	e, _ := passEditor(t)
	chromeClick(e, barPoint(t, e, "objects"))
	if e.brush.mode != brushObjects || e.forestOn() {
		t.Fatalf("Objects: mode %d forest %v", e.brush.mode, e.forestOn())
	}
	chromeClick(e, barPoint(t, e, "trees"))
	if e.brush.mode != brushObjects || !e.forestOn() {
		t.Fatalf("Trees: mode %d forest %v", e.brush.mode, e.forestOn())
	}
	chromeClick(e, barPoint(t, e, "trees"))
	if e.brush.mode != brushOff {
		t.Fatalf("Trees twice: mode %d", e.brush.mode)
	}
}

// The Scenario list's bottom row holds the Drop zones toggle left of New
// trigger; it turns the drop tool on and off and shows its state. No menu
// holds Drop zones or Draw trigger area; the toolbar and L reach the area
// tool, which on this map without a script says so.
func TestMapEditorScenarioListHoldsTheDropZoneToggle(t *testing.T) {
	// A list taller than the picker's default window shows as many rows as
	// the window's list area holds.
	tall, _ := newModesEditor(t, "full")
	tall.Layout(1920, 1080)
	for i := 0; i < 60; i++ {
		tall.doc.Records = append(tall.doc.Records, InspectionRecord{Kind: "Condition", Index: 10 + i, Section: 7, Key: uint64(1000 + i)})
	}
	tall.showRecords(editorScriptsFilter)
	tall.places[popList].at = image.Pt(300, 60)
	edgeDrag(t, tall, bottomEdge, image.Pt(0, 600))
	ts, _ := tall.listSpec()
	area := layoutPopup(ts, tall.font, tall.bodyFont()).ListRows
	if _, n := ts.List.Visible(); n != min(area, ts.List.Len()) || n <= pickerVisible {
		t.Fatalf("the tall Scenario list shows %d of %d rows, its area holds %d", n, ts.List.Len(), area)
	}
	e, _ := newModesEditor(t, "full")
	e.showRecords(editorScriptsFilter)
	e.places[popObject].at = image.Pt(0, e.window.Y) // a selected record's popup stands clear of the list
	s, ok := e.listSpec()
	if !ok || !slices.Equal(s.Buttons, []string{"[ ] Drop zones (D)", "New trigger"}) {
		t.Fatalf("the Scenario list's buttons are %q", s.Buttons)
	}
	l := layoutPopup(s, e.font, e.bodyFont())
	if len(l.Buttons) != 2 || l.Buttons[0].Max.X > l.Buttons[1].Min.X || e.font.Advance(s.Buttons[0]) > l.Buttons[0].Dx() {
		t.Fatalf("the toggle does not stand whole left of New trigger: %v", l.Buttons)
	}
	modesClick(e, center(l.Buttons[0]))
	if e.pick != pickDrop {
		t.Fatalf("the toggle armed pick %v", e.pick)
	}
	if s, _ := e.listSpec(); e.listKind() != "records" || s.Buttons[0] != "[x] Drop zones (D)" {
		t.Fatalf("the list after the toggle: %q %q", e.listKind(), s.Buttons)
	}
	s, _ = e.listSpec()
	modesClick(e, center(layoutPopup(s, e.font, e.bodyFont()).Buttons[0]))
	if e.pick == pickDrop {
		t.Fatal("a second press left the drop tool on")
	}
	e.showRecords(1)
	if s, ok := e.listSpec(); !ok || s.Grid == nil || len(s.Buttons) != 0 || e.pick == pickDrop {
		t.Fatalf("Units shows grid %v, buttons %q and pick %q", s.Grid != nil, s.Buttons, e.pick)
	}
	for _, key := range []string{"drop", "dropzones", "drawarea"} {
		for _, menu := range []string{"file"} {
			if slices.Contains(menuKeys(e, menu), key) {
				t.Errorf("%s lists %s", menu, key)
			}
		}
	}
	_ = e.Key("escape")
	modesClick(e, toolPoint(t, e, "drawarea"))
	if e.message != e.word("editor.area.noscript") {
		t.Fatalf("the toolbar no longer reaches the trigger area tool: %q", e.message)
	}
	e.message = ""
	if err := e.Key("drawarea"); err != nil || e.message != e.word("editor.area.noscript") {
		t.Fatalf("L no longer reaches the trigger area tool: %v %q", err, e.message)
	}
}

// Owner item 3: Tools holds Generate on a map with or without a brush host.
// File holds no brush. The Generate heading acts in neither language.
func TestMapEditorMapMenuHoldsTheGenerateGroup(t *testing.T) {
	e, _ := passEditor(t)
	ro, _ := brushEditor(t)
	ro.doc.Edits = nil // a document that cannot be edited takes no brush
	for _, m := range []*MapEditor{e, ro} {
		keys := menuKeys(m, "tools")
		at := slices.Index(keys, "randomterrain")
		if at < 1 || keys[at-1] != "" || keys[at+1] != "randomheights" {
			t.Fatalf("Map rows %v hold no Generate group", keys)
		}
		for _, menu := range []string{"file"} {
			for _, k := range menuKeys(m, menu) {
				if strings.HasPrefix(k, "brush.") {
					t.Errorf("%s lists %s", menu, k)
				}
			}
		}
	}
	if e.menuItems("brushes") != nil || e.menuItems("layers") != nil {
		t.Fatal("a Brushes or Layers menu remains")
	}
	at := slices.Index(menuKeys(e, "tools"), "randomterrain")
	for _, c := range []struct{ lang, generate string }{{"", "Generate"}, {"russian", "Генерация"}} {
		e.SetWords(words.For(c.lang))
		if got := e.menuItems("tools")[at-1].label; got != c.generate {
			t.Errorf("%q: the Generate heading reads %q", c.lang, got)
		}
		if off := (&MapEditor{}).brushWindowOf(); off.titleWord != "" || len(off.rows) != 0 {
			t.Errorf("%q: the brush off has a window %+v", c.lang, off)
		}
	}
	chromeClick(e, barPoint(t, e, "tools"))
	b, _ := e.openMenuEntry()
	rows := e.menuDropdown(b, true).List.Rows()
	if rows[at-1].Choosable || !rows[at].Choosable {
		t.Fatalf("heading rows are choosable: %+v", rows)
	}
	chromeClick(e, menuPoint(t, e, at-1))
	if e.prompt.open() || e.brush.mode != brushOff {
		t.Fatalf("a press on the Generate heading opened prompt %d, brush %d", e.prompt.kind, e.brush.mode)
	}
}

// Esc and a right click on the map each clear the brush; in Forest mode the
// right button keeps the brush, since it thins there.
func TestMapEditorEscAndRightClickClearTheBrush(t *testing.T) {
	e, _ := passEditor(t)
	e.Fit()
	at := e.CellPoint(image.Pt(25, 25))
	right := func(down bool) { e.Pointer(Input{CursorX: at.X, CursorY: at.Y, SecondaryDown: down}, time.Unix(1, 0)) }
	for _, mode := range []brushMode{brushTerrain, brushHeight, brushObjects, brushPassability} {
		e.chooseBrush(mode)
		_ = e.Key("escape")
		if e.brush.mode != brushOff {
			t.Fatalf("Esc left brush %d on", mode)
		}
		e.chooseBrush(mode)
		right(true)
		right(false)
		if e.brush.mode != brushOff {
			t.Fatalf("a right click left brush %d on", mode)
		}
	}
	e.objectBrush(true)
	right(true)
	right(false)
	if !e.forestOn() {
		t.Fatal("a right click in Forest mode cleared the brush")
	}
}

// The hero band's labels in the editor: with roles, hero N reads "Hero N:
// role" in the language of the words; without, "hero N". The wizard's
// unit choices are the host's, and a number the host does not list takes the
// trigger's name for it.
func TestMapEditorHeroLabelsNameTheRole(t *testing.T) {
	e, _ := newModesEditor(t, "full")
	e.doc.Script = &InspectionScriptModel{Targets: map[uint32][]InspectionScriptTarget{}}
	for _, c := range []struct {
		lang, role, with, without, far string
	}{
		{"", "Traitor mage", "Hero 2: Traitor mage", "hero 3", "hero 40"},
		{"russian", "Маг-предатель", "Герой 2: Маг-предатель", "герой 3", "герой 40"},
	} {
		e.SetWords(words.For(c.lang))
		e.SetHeroRoles(map[int64]string{2: c.role})
		if got := e.targetText(scriptUnit, 10002); got != c.with {
			t.Errorf("%q: the trigger names hero 2 %q, want %q", c.lang, got, c.with)
		}
		if got := e.targetText(scriptUnit, 10003); got != c.without {
			t.Errorf("%q: the trigger names hero 3 %q, want %q", c.lang, got, c.without)
		}
		e.doc.Script.Targets[scriptUnit] = []InspectionScriptTarget{{Value: 10002, Record: -1, Name: c.with}, {Value: 10003, Record: -1, Name: c.without}}
		choices := e.wizardChoices(pUnit, 10040)
		if !slices.Contains(choices, InspectionChoice{Value: 10002, Label: c.with}) || !slices.Contains(choices, InspectionChoice{Value: 10003, Label: c.without}) ||
			choices[len(choices)-1] != (InspectionChoice{Value: 10040, Label: c.far}) {
			t.Errorf("%q: the wizard's unit choices are %v", c.lang, choices)
		}
	}
	e.SetHeroRoles(nil)
	e.SetWords(words.For(""))
	if got := e.targetText(scriptUnit, 10002); got != "hero 2" {
		t.Errorf("without roles hero 2 reads %q", got)
	}
}

// The wizard offers "Unit near unit": check 6 over two units, compared with
// a radius by "is at most", with its hint, in EN and RU.
func TestMapEditorWizardOffersUnitNearUnit(t *testing.T) {
	i := slices.IndexFunc(wizardTables[scriptprofile.OpsFirst][1], func(it wizItem) bool { return it.labelWord == "editor.wizard.c.unitnearunit" })
	if i < 0 {
		t.Fatal("no Unit near unit condition")
	}
	it := wizardTables[scriptprofile.OpsFirst][1][i]
	types, _, _ := it.itemSlots(false)
	if it.opcode != 6 || it.cmp != 5 || it.rightParam != 2 || types != [10]uint32{scriptUnit, scriptUnit} || it.hintWord == "" {
		t.Fatalf("the condition reads %+v, slots %v", it, types)
	}
	e, _ := newModesEditor(t, "full")
	if got := e.word(it.labelWord); got != "Unit near unit" {
		t.Errorf("the condition reads %q", got)
	}
	e.SetWords(words.For("russian"))
	if got := e.word(it.labelWord); got != "Отряд рядом с отрядом" {
		t.Errorf("the Russian condition reads %q", got)
	}
}
