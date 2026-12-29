package game

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

type globalAt = recordAt[mod.Global]

// globalsRows is the Globals page: the New button, then each global.
var globalsRows = pageRows{files: heldFiles(mod.GlobalsFile), save: "editor.globals.err.save", records: []pageRecords{
	pageOwn("editor.globals.", fieldRow[mod.Data]{key: ui.GlobalNewKey, word: "add", show: (*pageAt).action, set: addGlobal}),
	&recordKind[mod.Global]{pageKind: pageKind{name: "global"}, words: "editor.globals.",
		list: func(at *fieldAt) *[]mod.Global { return &at.d.Globals.Globals },
		head: func(at *globalAt) string { return globalLabel(*at.r) },
		rows: []fieldRow[mod.Global]{
			{key: "name", show: func(at *globalAt) shown { return at.typed(at.r.Name) }, set: setGlobalName},
			{key: "id", show: func(at *globalAt) shown { return at.line(ui.NoteNone, fmt.Sprintf(at.label(), at.r.ID)) }},
			{key: "initial", show: func(at *globalAt) shown {
				return withBounds(at.number(int64(at.r.Initial)), math.MinInt32, math.MaxInt32)
			}, set: func(at *globalAt) error {
				n, err := at.whole(math.MinInt32, math.MaxInt32, wordErr("editor.globals.err.initial", math.MinInt32, math.MaxInt32))
				if err == nil {
					at.r.Initial = int32(n)
				}
				return err
			}},
			{key: "note", show: func(at *globalAt) shown { return at.typed(at.r.Notes[at.x.pageLanguage()]) }, set: setGlobalNote},
			{key: "users", show: func(at *globalAt) shown {
				users := once(&at.fieldAt, "users", func() globalUsage { return at.s.references(at.s.workspace).globalUsers() })
				if users.err != nil {
					return at.line(ui.NoteWarning, at.x.inLanguage(users.err).Error())
				}
				used := at.x.word("editor.globals.users.none")
				if u := users.byID[at.r.ID]; len(u) > 0 {
					used = fmt.Sprintf(at.label(), strings.Join(u, "; "))
				}
				return at.line(ui.NoteInfo, used)
			}},
			{key: "remove", show: (*globalAt).action, set: func(at *globalAt) error {
				users := at.s.references(at.k.w).forChange().globalUsers()
				if users.err != nil {
					return users.err
				}
				if u := users.byID[at.r.ID]; len(u) > 0 {
					return wordErr("editor.globals.err.used", at.r.Name, strings.Join(u, "; "))
				}
				return removeRecord(at)
			}},
		}},
}}

// globalLabel names a global where the page shows it.
func globalLabel(g mod.Global) string { return g.Name }

// path0 is the last element of a slash path.
func path0(name string) string {
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		return name[i+1:]
	}
	return name
}

// editGlobals is one draft step of the globals file in the project w.
func (s *mapInspectionEdits) editGlobals(w *editorWorkspaceState, edit func(*mod.GlobalData) error) error {
	return kindFiles{s: s, w: w}.editRows(nil, []string{mod.GlobalsFile}, func(d *mod.Data) error { return edit(&d.Globals) })
}

// addGlobal appends a global of the first number no declaration and no map
// names, called global<number>. A number a map names is never given again
// while the map names it.
func addGlobal(at *pageAt) error {
	d, named := &at.d.Globals, at.s.references(at.k.w).forChange().globalUsers()
	if len(d.Globals) >= mod.MaxGlobals {
		return wordErr("editor.globals.err.full", mod.MaxGlobals)
	}
	if named.err != nil {
		return named.err
	}
	for id := int32(mod.FirstGlobal); id <= mod.LastGlobal; id++ {
		if _, taken := named.byID[id]; taken || slices.ContainsFunc(d.Globals, func(g mod.Global) bool { return g.ID == id }) {
			continue
		}
		name := "global" + strconv.Itoa(int(id))
		if slices.ContainsFunc(d.Globals, func(g mod.Global) bool { return g.Name == name }) {
			continue
		}
		d.Globals = append(d.Globals, mod.Global{RowHead: mod.RowHead{Mod: at.x.mod.id, File: mod.GlobalsFile}, ID: id, Name: name})
		return nil
	}
	return wordErr("editor.globals.err.full", mod.MaxGlobals)
}

func setGlobalName(at *globalAt) error {
	if !mod.ValidRecordKey(at.value) {
		return wordErr("editor.globals.err.name")
	}
	if slices.ContainsFunc(*at.list, func(o mod.Global) bool { return o.ID != at.r.ID && o.Name == at.value }) {
		return wordErr("editor.globals.err.twice", at.value)
	}
	at.r.Name = at.value
	return nil
}

func setGlobalNote(at *globalAt) error {
	at.r.Notes = withGlobalNote(at.r.Notes, at.x.pageLanguage(), at.value)
	return nil
}

func withGlobalNote(held map[string]string, lang, value string) map[string]string {
	notes := maps.Clone(held)
	if value == "" {
		delete(notes, lang)
		if len(notes) == 0 {
			return nil
		}
	} else {
		if notes == nil {
			notes = map[string]string{}
		}
		notes[lang] = value
	}
	return notes
}

// modGlobalData is the one read of the globals the open mod declares in the
// project d (nil: the mod's own files).
func (x *MapInspector) modGlobalData(d *editorModDocument) ([]mod.Global, error) {
	held, err := x.heldRows(d, nil, mod.GlobalsFile)
	return held.Globals.Globals, err
}

// modGlobalList is the globals the open mod declares in the draft of w
// (nil: the mod's own files).
func (x *MapInspector) modGlobalList(w *editorWorkspaceState) []mod.Global {
	if x.mod == nil {
		return nil
	}
	declared, _ := x.declaredGlobals(x.mod.id, w, true)
	return declared.Globals
}

// declaredGlobals is the one read of the script globals the mod id declares,
// for the editor's pages, script choices and map check: of the open mod,
// those of the draft of w, or of its own files when own is set and w is nil,
// read by its held row (none when that read fails); of another mod, or the
// open one otherwise, the loaded table's. ok is false when neither holds it.
func (x *MapInspector) declaredGlobals(id string, w *editorWorkspaceState, own bool) (declared mod.GlobalData, ok bool) {
	if x == nil || id == "" {
		return mod.GlobalData{}, false
	}
	if x.mod != nil && x.mod.id == id && (w != nil || own) {
		var d *editorModDocument
		if w != nil {
			d = w.Project
		}
		if list, err := x.modGlobalData(d); err == nil {
			declared.Globals = list
		}
		return declared, true
	}
	if x.table == nil || !slices.ContainsFunc(x.table.Mods.Set.Mods, func(e mod.SetEntry) bool { return e.ID == id }) {
		return mod.GlobalData{}, false
	}
	return x.table.Mods.Globals, true
}
