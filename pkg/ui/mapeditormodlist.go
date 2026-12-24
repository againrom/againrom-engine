package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// The Mod mode's list: everything the open mod holds, in the left dock, on
// the element the Map mode's tree of objects stands on.

// ModMapsList is the place of the mod's maps among ModContents.
const ModMapsList = "modmaps"

// ModThing is one thing a mod holds: the key of its row on its page, its
// heading there, the number a map is opened by, and whether it is open and
// holds unsaved work.
type ModThing struct {
	Key, Label    string
	Value         int64
	Open, Changed bool
}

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

// modListTree are the list's rows: the maps, then each page of the mod in
// tab order with its things. A changed thing is marked.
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
			rows = append(rows, PickerRow{Text: text, Choosable: true, Indent: 1})
			kinds = append(kinds, treeRow{of: name, record: -1, thing: t})
		}
	}
	branch(ModMapsList, e.word("editor.modlist.maps"))
	for _, page := range e.modPages() {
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
	if name == ModMapsList || pageRule(e.modPage).name != name {
		return false
	}
	if e.pageRules().missions {
		for _, f := range e.obj.fields {
			if f.Key == "source" {
				return strconv.FormatInt(f.Value, 10) == t.Key
			}
		}
		return false
	}
	if i := modGroupOf(e.obj.fields, t.Key); i >= 0 {
		return len(modGroups(e.obj.fields)) == 1 || e.modChosen[e.modPage] == i
	}
	return slices.ContainsFunc(e.obj.fields, func(f InspectionField) bool { return f.Group == "" && f.TextValue == t.Label })
}

// modListChoose is a press on row n of the list: a page's heading folds its
// things and shows the page, a map opens in the Map mode, any other thing is
// shown on its page.
func (e *MapEditor) modListChoose(n int) {
	if n < 0 || n >= len(e.tree.rows) || e.tree.rows[n].thing == nil {
		return
	}
	r := e.tree.rows[n]
	e.tree.model.Select(n)
	if r.of != "" {
		if err := e.showModThing(r.of, *r.thing); err != nil {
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

// showModThing shows thing t of the page called name in the Mod mode, a map
// in the Map mode. What is typed is applied first; a value its field refuses
// keeps the window.
func (e *MapEditor) showModThing(name string, t ModThing) error {
	if err := e.applyWindowDraft(); err != nil {
		return err
	}
	e.closeDialogue()
	if err := e.openModWindow(); err != nil {
		return err
	}
	if name == ModMapsList {
		return e.showModMap(t)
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
		return e.modAction("source", t.Key)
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

// showModMap opens the mod's map t, or shows it when it is open, in the Map
// mode.
func (e *MapEditor) showModMap(t ModThing) error {
	if err := e.modAction("map", strconv.FormatInt(t.Value, 10)); err != nil {
		return err
	}
	if e.prompt.modal() || e.modConfirm != "" {
		return nil // a question stands before the map
	}
	return e.showMapMode()
}
