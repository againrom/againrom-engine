package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// The Mod mode's list: everything the open mod holds, in the left dock, on
// the element the Map mode's tree of objects stands on.

// ModThing is one thing a mod holds: the key of its row on its page, its
// heading there, and whether it holds unsaved work. A map says too whether it
// is open and whether its settings are the ones its page shows.
type ModThing struct {
	Key, Label           string
	Open, Changed, Shown bool
}

// The keys of a map's settings, fields of the package scope: the map's file,
// the button that opens it, the missions that play it when there are several,
// and when the game plays it.
const (
	ModMapFileKey     = "mapfile"
	ModMapOpenKey     = "openmap"
	ModMapMissionsKey = "mapmission"
	ModMapPlayKey     = "playwhen"
)

// ModMapNotPlayed is the value of ModMapPlayKey of a map no mission plays.
const ModMapNotPlayed = 0

// InspectionModContents is a host that lists what its open mod holds, by the
// name of the page that shows it, and makes a thing the one its page shows.
type InspectionModContents interface {
	ModContents() map[string][]ModThing
	ShowModThing(page, key string)
}

// turnTree puts the mode's own list into the left dock: each mode keeps its
// search, its folds and its scroll.
func (e *MapEditor) turnTree() {
	if mod := e.modMode(); mod != e.treeOfMod {
		e.tree, e.treeApart, e.treeOfMod = e.treeApart, e.tree, mod
	}
}

// modListTree are the list's rows: the mod itself, its maps, then each other
// page of the mod in tab order with its things. A changed thing is marked.
func (e *MapEditor) modListTree() ([]PickerRow, []treeRow, int) {
	host, ok := Seam[InspectionModContents](e.modEdits())
	if !ok {
		return nil, nil, -1
	}
	held := host.ModContents()
	query := e.treeKey(strings.TrimSpace(e.tree.search))
	var rows []PickerRow
	var kinds []treeRow
	sel := -1
	branch := func(name, label string) {
		things, listed := held[name]
		if !listed {
			return
		}
		var shown []ModThing
		for _, t := range things {
			if query == "" || strings.Contains(e.treeKey(t.Label), query) {
				shown = append(shown, t)
			}
		}
		if query != "" && len(shown) == 0 {
			return
		}
		open, fold := query != "" || !e.tree.closed[name], FoldOpen
		if !open {
			fold = FoldClosed
		}
		rows = append(rows, PickerRow{Text: fmt.Sprintf("%s (%d)", label, len(shown)), Choosable: true, Heading: true, Fold: fold})
		kinds = append(kinds, treeRow{branch: name, record: -1, thing: &ModThing{}})
		for i := range shown {
			if !open {
				break
			}
			t := &shown[i]
			if e.modThingShown(name, *t) {
				sel = len(rows)
			}
			text := t.Label
			if t.Open {
				text = fmt.Sprintf(e.word("editor.modlist.open"), text)
			}
			if t.Changed {
				text += " *"
			}
			tail := 0
			if strings.HasPrefix(text, t.Label) {
				tail = len(text) - len(t.Label)
			}
			rows = append(rows, PickerRow{Text: text, Tail: tail, Choosable: true, Indent: 1})
			kinds = append(kinds, treeRow{of: name, record: -1, thing: t})
		}
	}
	for _, page := range e.modPages() {
		if pageRule(page).about {
			if label := e.word(modPageWords[page].tabWord); query == "" || strings.Contains(e.treeKey(label), query) {
				if page == e.modPage {
					sel = len(rows)
				}
				rows = append(rows, PickerRow{Text: label, Choosable: true, Heading: true})
				kinds = append(kinds, treeRow{branch: modPageWords[page].name, record: -1, thing: &ModThing{}})
			}
			continue
		}
		branch(modPageWords[page].name, e.word(modPageWords[page].tabWord))
	}
	return rows, kinds, sel
}

// modGroupOf is the place among the page's shown records of the one with key,
// -1 for none: a record is known by the keys of its fields, never by its
// heading, which another may share. A page that shows one record keys its
// fields by the last part alone.
func modGroupOf(fields []InspectionField, key string) int {
	_, id, _ := strings.Cut(key, ".")
	for _, head := range []string{key, id} {
		if head == "" {
			continue
		}
		for _, f := range fields {
			if f.Group != "" && strings.HasPrefix(f.Key, head+".") {
				return slices.Index(modGroups(fields), f.Group)
			}
		}
	}
	return -1
}

// modThingShown reports that the page shown shows thing t of page name.
func (e *MapEditor) modThingShown(name string, t ModThing) bool {
	if pageRule(e.modPage).name != name {
		return false
	}
	if e.pageRules().missions {
		return t.Shown
	}
	if i := modGroupOf(e.obj.fields, t.Key); i >= 0 {
		return len(modGroups(e.obj.fields)) == 1 || e.modChosen[e.modPage] == i
	}
	return slices.ContainsFunc(e.obj.fields, func(f InspectionField) bool { return f.Group == "" && f.TextValue == t.Label })
}

// modListChoose is a press on row n of the list: a page's heading folds its
// things and shows the page, a thing is shown on its page; the second press
// of a double click on a map opens it in the Map mode.
func (e *MapEditor) modListChoose(n int, double bool) {
	if n < 0 || n >= len(e.tree.rows) || e.tree.rows[n].thing == nil {
		return
	}
	r := e.tree.rows[n]
	e.tree.model.Select(n)
	if r.of != "" {
		err := e.showModThing(r.of, *r.thing)
		if err == nil && double && e.shownMapOpens() {
			err = e.openShownMap()
		}
		if err != nil {
			e.obj.note = err.Error()
			e.modRefusal = e.obj.note
		}
		return
	}
	if strings.TrimSpace(e.tree.search) == "" {
		if e.tree.closed == nil {
			e.tree.closed = map[string]bool{}
		}
		e.tree.closed[r.branch] = !e.tree.closed[r.branch]
	}
	if page, ok := e.modPageOf(r.branch); ok && page != e.modPage && e.applyWindowDraft() == nil {
		e.closeDialogue()
		e.showModPage(page)
	}
}

// showModThing shows thing t of the page called name in the Mod mode. What is
// typed is applied first; a value its field refuses keeps the window.
func (e *MapEditor) showModThing(name string, t ModThing) error {
	if err := e.applyWindowDraft(); err != nil {
		return err
	}
	e.closeDialogue()
	if err := e.openModWindow(); err != nil {
		return err
	}
	page, ok := e.modPageOf(name)
	if !ok {
		return nil
	}
	if host, ok := Seam[InspectionModContents](e.modEdits()); ok {
		host.ShowModThing(name, t.Key)
	}
	if page != e.modPage {
		e.showModPage(page)
	} else {
		e.dropObject()
		e.loadObject()
	}
	switch rules := pageRule(page); {
	case rules.dialogues:
		return e.OpenDialogue(t.Key)
	case rules.missions:
		e.objectTop, e.modFieldsTop, e.modRefusal = 0, 0, ""
	}
	if i := modGroupOf(e.obj.fields, t.Key); i >= 0 {
		if e.modChosen == nil {
			e.modChosen = map[int]int{}
		}
		e.modChosen[page], e.modReveal = i, true
	}
	e.obj.focus = -1
	return nil
}

// shownMapOpens reports the page of a map whose file the mod or the game holds.
func (e *MapEditor) shownMapOpens() bool {
	e.loadObject()
	return e.pageRules().missions && slices.ContainsFunc(e.obj.fields, func(f InspectionField) bool { return f.Key == ModMapOpenKey })
}

// openShownMap opens the map whose settings the page shows, or shows it when
// it is open, in the Map mode.
func (e *MapEditor) openShownMap() error {
	if err := e.modSetField("package", ModMapOpenKey, ""); err != nil {
		return err
	}
	if e.prompt.modal() || e.modConfirm != "" {
		return nil // a question stands before the map
	}
	return e.showMapMode()
}

// modPageView is the part of the package's fields the page shown holds: the
// whole mod's on its page, the chosen map's on the maps' page, which keeps to
// the map's head while no mission plays it. Other pages show what they hold.
func (e *MapEditor) modPageView(fields []InspectionField) []InspectionField {
	page := e.pageRules()
	if !page.about && !page.missions || !e.currentModStatus().Open {
		return fields
	}
	column := 0
	if page.missions {
		column = 1
	}
	head := slices.IndexFunc(fields, func(f InspectionField) bool { return f.Key == ModMapFileKey })
	unplayed := slices.ContainsFunc(fields, func(f InspectionField) bool { return f.Key == ModMapPlayKey && f.Value == ModMapNotPlayed })
	var out []InspectionField
	for _, f := range fields {
		if f.Column == column && (!page.missions || head < 0 || !unplayed || f.Group == fields[head].Group) {
			out = append(out, f)
		}
	}
	return out
}

// modMapWide is the least page width that holds a map's settings in two
// columns, and modMapColumn the column of each of their groups there.
const modMapWide = 900

var modMapColumn = []int{0, 0, 1, 0, 1, 1}

// modMapColumns puts the groups of the chosen map's settings into as many
// columns as a page of width holds.
func (e *MapEditor) modMapColumns(width int) {
	if !e.pageRules().missions || !e.currentModStatus().Open {
		return
	}
	groups := modGroups(e.obj.fields)
	for i := range e.obj.fields {
		f := &e.obj.fields[i]
		f.Column = 0
		if g := slices.Index(groups, f.Group); width >= modMapWide && g >= 0 && g < len(modMapColumn) {
			f.Column = modMapColumn[g]
		}
	}
}

// modMapMissionRows are the missions that play the chosen map, a row each
// with the one whose settings show marked.
func (e *MapEditor) modMapMissionRows(s *popupSpec, links *[]int, f InspectionField) {
	s.Rows, *links = append(s.Rows, popupRow{Kind: popupText, Label: f.Label}), append(*links, 0)
	for _, c := range f.Choices {
		e.obj.missionRow[len(s.Rows)] = strconv.FormatInt(c.Value, 10)
		s.Rows, *links = append(s.Rows, popupRow{Kind: popupText, Label: c.Label, Tip: c.Label, Focus: c.Value == f.Value, List: true}), append(*links, 0)
	}
}

// modListButtons are the buttons under the list that bring maps into the mod.
func (e *MapEditor) modListButtons(s *popupSpec) {
	s.button(e.word("editor.modlist.new"), false, func() { _ = e.keyNew("") })
	s.button(e.word("editor.modlist.add"), false, func() { e.askPathQuestion(e.mapsFolderQuestion()) })
	s.button(e.word("editor.modlist.copy"), false, func() { e.askPathQuestion(e.copyMapsQuestion()) })
}

// copyMapsQuestion asks for the mod whose maps come into the open one.
func (e *MapEditor) copyMapsQuestion() pathQuestion {
	q := e.modOpenQuestion("copymaps")
	q.Title = e.plainWord("editor.modlist.copy.title")
	return q
}
