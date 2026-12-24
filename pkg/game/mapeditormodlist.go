package game

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// heldRow is one record of the mod as a list names it: its row's key on its
// page, its heading there and the values a change is told by.
type heldRow struct{ key, label, value string }

// rowLine is a record's place in its file, which a change above it moves.
var rowLine = regexp.MustCompile(`"Line":\d+,?`)

func rowValue(v any) string {
	b, _ := json.Marshal(v)
	return string(rowLine.ReplaceAll(b, nil))
}

// names are the mod's records of the kind on page, none for a kind without a
// heading.
func (k *recordKind[R]) names(page fieldAt) []heldRow {
	if k.head == nil || k.name == "" {
		return nil
	}
	page.every = true
	var out []heldRow
	for _, id := range k.rowKind().ids(page.s, *page.d) {
		at := k.at(page, id)
		if at.r == nil {
			continue
		}
		var value any = at.r
		if k.own != nil {
			own, ok := k.own(at)
			if !ok {
				continue
			}
			value = own
		}
		out = append(out, heldRow{key: k.name + "." + id, label: k.head(at), value: rowValue(value)})
	}
	return out
}

// rowNames are the mod's records on page p in the draft d.
func (s *mapInspectionEdits) rowNames(p *pageRows, d *editorModDocument) []heldRow {
	page, err := s.pageOver(p, d)
	if err != nil {
		return nil
	}
	var out []heldRow
	for _, r := range p.records {
		out = append(out, r.names(page)...)
	}
	return out
}

// pageOver is the page p over the records of the draft d.
func (s *mapInspectionEdits) pageOver(p *pageRows, d *editorModDocument) (fieldAt, error) {
	var held mod.Data
	if rels := p.written(p.writes, d); len(rels) > 0 {
		var err error
		if held, err = p.read(s, d, rels...); err != nil {
			return fieldAt{}, err
		}
	}
	return fieldAt{s: s, x: s.inspector, page: p, project: d, d: &held, kept: map[string]any{}}, nil
}

// contentsKeep is the last answer of the mod's records, for the workspace,
// the saved state and the language it was made of.
type contentsKeep struct {
	workspace *editorWorkspaceState
	saved     *byte
	lang      string
	things    map[string][]ui.ModThing
}

// ModContents is everything the open mod holds, by the name of the page that
// shows it; the maps stand under ui.ModMapsList.
func (s *mapInspectionEdits) ModContents() map[string][]ui.ModThing {
	if s.inspector == nil || s.inspector.mod == nil {
		return nil
	}
	d, err := s.projectOrOpen()
	if err != nil {
		return nil
	}
	parts := s.UnsavedParts()
	var saved *byte
	if len(s.savedWorkspace) > 0 {
		saved = &s.savedWorkspace[0]
	}
	k, lang := &s.contentsKeep, s.inspector.pageLanguage()
	if k.things == nil || k.workspace != s.workspace || k.saved != saved || k.lang != lang {
		*k = contentsKeep{workspace: s.workspace, saved: saved, lang: lang, things: s.modThings(d, parts)}
	}
	out := map[string][]ui.ModThing{ui.ModMapsList: s.mapThings(d, parts)}
	for page, things := range k.things {
		out[page] = things
	}
	return out
}

// mapThings are the mod's maps: an open map is changed by its own unsaved
// work, another by its files' drafts.
func (s *mapInspectionEdits) mapThings(d *editorModDocument, parts []ui.UnsavedPart) []ui.ModThing {
	x := s.inspector
	list, _ := s.mapList(d)
	var out []ui.ModThing
	for n, m := range list {
		t := ui.ModThing{Key: m.Path, Label: strings.TrimPrefix(m.Path, mod.MapsFolder+"/"), Value: int64(n + 1),
			Changed: slices.Contains(parts, ui.UnsavedPart{Name: path.Base(m.Path)})}
		if len(m.Rows) == 0 {
			t.Label += " (" + strings.Join(x.mapRoles(m), ", ") + ")"
		}
		for _, o := range s.openEdits() {
			if o.model != nil && o.ownMap() != "" && mapEntryOf(list, o.ownMap()) == n {
				t.Open, t.Changed = true, o.MapDirty()
			}
		}
		out = append(out, t)
	}
	return out
}

// modThings are the mod's missions, dialogues and records by page, each
// changed when the last save holds none of its value.
func (s *mapInspectionEdits) modThings(d *editorModDocument, parts []ui.UnsavedPart) map[string][]ui.ModThing {
	was := &editorModDocument{}
	if len(parts) > 0 && len(s.savedWorkspace) > 0 {
		var saved editorWorkspaceState
		decodeWorkspace(s.savedWorkspace, &saved)
		if saved.Project != nil {
			was = saved.Project
		}
	}
	unsaved := func(page string) bool {
		return slices.ContainsFunc(parts, func(p ui.UnsavedPart) bool { return p.Page == page })
	}
	out := map[string][]ui.ModThing{}
	add := func(page string, now, then []heldRow) {
		held := map[string]bool{}
		for _, r := range then {
			held[r.value] = true
		}
		things := []ui.ModThing{}
		for _, r := range now {
			things = append(things, ui.ModThing{Key: r.key, Label: r.label, Changed: unsaved(page) && !held[r.value]})
		}
		out[page] = things
	}
	missions := func(d *editorModDocument) []heldRow {
		var out []heldRow
		for n, m := range d.Missions {
			label := strings.TrimSpace(m.Title)
			if label == "" {
				label = m.RowID()
			}
			out = append(out, heldRow{key: strconv.Itoa(n + 1), label: fmt.Sprintf("%d. %s", m.Number, label), value: rowValue(m)})
		}
		return out
	}
	add(ui.ModMissionsPage, missions(d), missions(was))
	dialogues := ui.ModPageName(ui.ModDialoguesScope)
	for _, name := range s.DialogueNames() {
		changed := false
		for file, b := range d.Files {
			if unsaved(dialogues) && strings.HasSuffix(file, "/"+name+".toml") && !bytes.Equal(b, was.Files[file]) {
				changed = true
			}
		}
		out[dialogues] = append(out[dialogues], ui.ModThing{Key: name, Label: name, Changed: changed})
	}
	for _, scope := range workspaceScopes {
		if scope.rows == nil {
			continue
		}
		page := ui.ModPageName(scope.scope)
		var then []heldRow
		if unsaved(page) {
			then = s.rowNames(scope.rows, was)
		}
		add(page, s.rowNames(scope.rows, d), then)
	}
	return out
}

// ShowModThing makes the thing key the one its page shows, on a page that
// shows one of its records.
func (s *mapInspectionEdits) ShowModThing(page, key string) {
	_, id, _ := strings.Cut(key, ".")
	switch page {
	case ui.ModPageName(ui.ModItemsScope):
		d, err := s.projectOrOpen()
		if err != nil {
			return
		}
		if at, err := s.pageOver(&itemsRows, d); err == nil {
			if row, kind := itemsRows.row(key); kind.name != "" {
				s.chooseItemBase(at.itemOwner(row))
			}
		}
	case ui.ModPageName(ui.ModSpellsScope):
		if s.spellGlobals = id == spellsGlobalRow; !s.spellGlobals {
			s.spell = id
		}
	case ui.ModPageName(ui.ModTerrainScope):
		if n, err := strconv.Atoi(id); err == nil {
			s.ground = n
		}
	}
}

// ownTown tells a town the mod changes, or serves an offer in, by what the
// mod says of it.
func ownTown(at *townAt) (any, bool) {
	var held []any
	if at.r.i >= 0 {
		held = append(held, at.project.TownRecords[at.r.i])
	}
	for _, o := range at.project.Towns {
		if o.Table.Key(o.Row).Town == at.r.id {
			held = append(held, o)
		}
	}
	return held, len(held) > 0
}

// notListed leaves a kind's records out of the list of the mod's things: the
// record they stand under is there.
func notListed[R any](*recordAt[R]) (any, bool) { return nil, false }

// ownSpell tells a spell the mod has a row of.
func ownSpell(at *spellAt) (any, bool) { return at.r, spellRowIndex(at.d.Spells, at.id) >= 0 }

// ownSpellRules tells the rules of all spells the mod changes.
func ownSpellRules(at *recordAt[mod.SpellGlobal]) (any, bool) {
	return at.r, rowValue(at.r) != rowValue(&mod.SpellGlobal{})
}
