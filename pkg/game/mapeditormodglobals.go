package game

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
)

// globalsRows is the Globals page as rows: written whole, and its save
// gate, which refuses a file the game cannot read, naming the file.
var globalsRows = pageRows{kinds: []pageKind{placedKind("global", func(d mod.Data) int { return len(d.Globals.Globals) })},
	draft: (*mapInspectionEdits).globalsDraft, page: (*mapInspectionEdits).globalsFields, files: heldFiles(mod.GlobalsFile), save: "editor.globals.err.save"}

// globalLabel names a global where the page shows it.
func globalLabel(g mod.Global) string { return g.Name }

// modMapScript is one map file of the open mod as the global walk reads
// it; err when the map or its script cannot be read.
type modMapScript struct {
	rel       string
	open      bool
	model     *mapedit.Editor
	script    alm.Script
	dialogues map[string][]byte
	err       error
}

// modMapScripts is every map file of the open mod in the project of w: the
// open map as the editor holds it, every other as its file or draft holds it.
func (s *mapInspectionEdits) modMapScripts(w *editorWorkspaceState) []modMapScript {
	x := s.inspector
	if x.mod == nil || w == nil || w.Project == nil {
		return nil
	}
	d := w.Project
	view := projectView(x.mod.files, d.Files)
	read := func(rel string) []byte {
		if b, drafted := view.Draft(rel); drafted {
			return b
		}
		b, _ := modDataFile(x.mod.dir, rel)
		return b
	}
	var out []modMapScript
	list, _ := s.mapList(d)
	own := namefold.ModTree(s.ownMap())
	for _, e := range list {
		for _, rel := range e.Files {
			one := modMapScript{rel: rel, model: s.model, open: s.model != nil && own != "" && namefold.ModTree(rel) == own}
			if one.open {
				one.dialogues = map[string][]byte{}
				for name, b := range w.dialogueFiles() {
					one.dialogues[name+".toml"] = b
				}
			} else {
				b := read(rel)
				if len(b) == 0 {
					continue
				}
				one.model, one.err = x.openModel(b)
				prefix := namefold.ModTree(mod.MissionPlace{Map: rel}.Dialogs()) + "/"
				var entries []string
				spelled := map[string]string{}
				for _, name := range view.names {
					if e := path0(name); namefold.ModTree(name) == prefix+namefold.ModTree(e) {
						entries = append(entries, e)
						spelled[e] = name
					}
				}
				one.dialogues = mod.DialogueFiles(entries, mod.MaxFileBytes, func(e string) ([]byte, bool) {
					b := read(spelled[e])
					return b, len(b) > 0
				})
			}
			if one.err == nil {
				var m *alm.Map
				if m, one.err = one.model.Map(); one.err == nil {
					one.script, one.err = m.Script()
				}
			}
			out = append(out, one)
		}
	}
	return out
}

// globalUsers is where the open project names each global id: the maps of
// the mod (modMapScripts), the dialogues beside each and the offer rows. A
// place is named once per id. A map or dialogue the game cannot read names
// nothing.
func (s *mapInspectionEdits) globalUsers(w *editorWorkspaceState) map[int32][]string {
	out := map[int32][]string{}
	x := s.inspector
	if x.mod == nil || w == nil || w.Project == nil {
		return out
	}
	d := w.Project
	for _, one := range s.modMapScripts(w) {
		if one.err != nil {
			continue
		}
		rel, script := one.rel, one.script
		at := rel
		if name := s.warnedMission(rel); name != "" {
			at = name + " (" + rel + ")"
		}
		uses, loose := scriptGlobalUses(one.model.Profile(), script, one.dialogues)
		for _, n := range loose {
			key := "editor.globals.use.action"
			if n.Condition {
				key = "editor.globals.use.condition"
			}
			if place := fmt.Sprintf(x.word(key), at, n.Index); !slices.Contains(out[n.ID], place) {
				out[n.ID] = append(out[n.ID], place)
			}
		}
		for _, u := range uses {
			var place string
			if u.Trigger >= 0 {
				place = fmt.Sprintf(x.word("editor.globals.use.trigger"), at, script.Triggers[u.Trigger].Name)
			} else {
				place = fmt.Sprintf(x.word("editor.globals.use.reply"), at, u.File, u.Node, u.Reply)
			}
			if !slices.Contains(out[u.ID], place) {
				out[u.ID] = append(out[u.ID], place)
			}
		}
	}
	for _, r := range d.Towns {
		if r.Off {
			continue
		}
		place := fmt.Sprintf(x.word("editor.globals.use.offer"), mod.TownsFile, r.Table, r.Key())
		for _, c := range r.Row.Globals() {
			if g := c.Global; g.Mod == "" || g.Mod == x.mod.id {
				if !slices.Contains(out[g.ID], place) {
					out[g.ID] = append(out[g.ID], place)
				}
			}
		}
	}
	files, _ := s.talkFiles(w)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		file, err := mod.ParseDialogue(name+".toml", files[name])
		if err != nil {
			continue
		}
		for _, n := range file.Nodes {
			for i, r := range n.Replies {
				place := fmt.Sprintf(x.word("editor.globals.use.reply"), mod.ModDialogs, file.File, n.ID, i+1)
				eachTalkGlobal(r, func(id *int32) {
					if !slices.Contains(out[*id], place) {
						out[*id] = append(out[*id], place)
					}
				})
			}
		}
	}
	return out
}

// eachTalkGlobal visits the number of each global a town talk's reply reads
// or changes.
func eachTalkGlobal(r mod.DialogueReply, visit func(id *int32)) {
	for i := range r.When {
		if g := &r.When[i].Offer.Global; g.Set() {
			visit(&g.ID)
		}
	}
	for i := range r.Set {
		visit(&r.Set[i].ID)
	}
}

// movedTalkGlobal are the mod's own dialogue files that name global from in
// the draft w, rewritten to name to.
func (s *mapInspectionEdits) movedTalkGlobal(w *editorWorkspaceState, from, to int) (map[string][]byte, error) {
	return s.changedTalks(w, func(_ string, r mod.DialogueReply) (moved bool, err error) {
		eachTalkGlobal(r, func(id *int32) {
			if int(*id) == from {
				*id, moved = int32(to), true
			}
		})
		return moved, nil
	})
}

// changedTalks are the mod's own dialogue files in the draft w that change
// alters, written again. change gets each reply with its file's name, alters
// what the reply's lists hold and answers whether it did.
func (s *mapInspectionEdits) changedTalks(w *editorWorkspaceState, change func(file string, r mod.DialogueReply) (bool, error)) (map[string][]byte, error) {
	files, err := s.talkFiles(w)
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	for name, b := range files {
		d, err := mod.ParseDialogue(name+".toml", b)
		if err != nil {
			continue
		}
		moved := false
		for _, n := range d.Nodes {
			for _, r := range n.Replies {
				changed, err := change(d.File, r)
				if err != nil {
					return nil, err
				}
				moved = moved || changed
			}
		}
		if !moved {
			continue
		}
		if out[name], err = mod.WriteDialogue(d); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// path0 is the last element of a slash path.
func path0(name string) string {
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		return name[i+1:]
	}
	return name
}

// globalsFields is W's Globals page: the New button, then each global's
// name, number, starting value, note, users and removal.
func (s *mapInspectionEdits) globalsFields(held pageView) ([]ui.InspectionField, error) {
	x := s.inspector
	add := ui.InspectionField{Key: ui.GlobalNewKey, Label: x.word("editor.globals.add"), Meaning: x.word("editor.globals.add.help"), Action: true, Column: 1}
	out := []ui.InspectionField{add}
	users := s.globalUsers(s.workspace)
	lang := x.pageLanguage()
	for i, g := range held.Globals.Globals {
		key := "global." + strconv.Itoa(i) + "."
		start := len(out)
		name := workspaceText(key+"name", x.word("editor.globals.name"), g.Name)
		name.Meaning = x.word("editor.globals.name.help")
		initial := workspaceText(key+"initial", x.word("editor.globals.initial"), strconv.Itoa(int(g.Initial)))
		initial.Meaning = x.word("editor.globals.initial.help")
		note := workspaceText(key+"note", x.word("editor.globals.note"), g.Notes[lang])
		note.Meaning = x.word("editor.globals.note.help")
		used := x.word("editor.globals.users.none")
		if u := users[g.ID]; len(u) > 0 {
			used = fmt.Sprintf(x.word("editor.globals.users"), strings.Join(u, "; "))
		}
		out = append(out, name, x.pageLine(ui.NoteNone, key+"id", "", fmt.Sprintf(x.word("editor.globals.id"), g.ID)), initial, note, x.pageLine(ui.NoteInfo, key+"users", "", used),
			ui.InspectionField{Key: key + "remove", Label: x.word("editor.globals.remove"), Meaning: x.word("editor.globals.remove.help"), Action: true, Column: 1})
		inGroup(globalLabel(g), out[start:])
	}
	return out, nil
}

// editGlobals is one draft step of the globals file in the project w.
func (s *mapInspectionEdits) editGlobals(w *editorWorkspaceState, edit func(*mod.GlobalData) error) error {
	return kindFiles{s: s, w: w}.editRows(nil, []string{mod.GlobalsFile}, func(d *mod.Data) error { return edit(&d.Globals) })
}

// globalsDraft is the Globals page's edit of key to value in the draft
// step k.
func (s *mapInspectionEdits) globalsDraft(k kindFiles, key, value string) error {
	gone := wordErr("editor.globals.err.gone", key)
	if key == ui.GlobalNewKey {
		named := s.globalUsers(k.w)
		return s.editGlobals(k.w, func(d *mod.GlobalData) error { return s.addGlobal(d, named) })
	}
	kind, i, field, ok := modRowKey(key)
	if !ok || kind != "global" {
		return gone
	}
	var users map[int32][]string
	if field == "remove" {
		users = s.globalUsers(k.w)
	}
	return s.editGlobals(k.w, func(d *mod.GlobalData) error {
		if i >= len(d.Globals) {
			return gone
		}
		return s.editGlobal(d, i, field, value, users, gone)
	})
}

// addGlobal appends a global of the first number no declaration and no map
// names, called global<number>. A number a map names is never given again
// while the map names it.
func (s *mapInspectionEdits) addGlobal(d *mod.GlobalData, named map[int32][]string) error {
	x := s.inspector
	if len(d.Globals) >= mod.MaxGlobals {
		return wordErr("editor.globals.err.full", mod.MaxGlobals)
	}
	for id := int32(mod.FirstGlobal); id <= mod.LastGlobal; id++ {
		if _, taken := named[id]; taken || slices.ContainsFunc(d.Globals, func(g mod.Global) bool { return g.ID == id }) {
			continue
		}
		name := "global" + strconv.Itoa(int(id))
		if slices.ContainsFunc(d.Globals, func(g mod.Global) bool { return g.Name == name }) {
			continue
		}
		d.Globals = append(d.Globals, mod.Global{RowHead: mod.RowHead{Mod: x.mod.id, File: mod.GlobalsFile}, ID: id, Name: name})
		return nil
	}
	return wordErr("editor.globals.err.full", mod.MaxGlobals)
}

// editGlobal makes the edit of field of global i. A global a map or a reply
// uses is not removed: the refusal names where it is used.
func (s *mapInspectionEdits) editGlobal(d *mod.GlobalData, i int, field, value string, users map[int32][]string, gone error) error {
	x := s.inspector
	g := &d.Globals[i]
	switch field {
	case "remove":
		if u := users[g.ID]; len(u) > 0 {
			return wordErr("editor.globals.err.used", g.Name, strings.Join(u, "; "))
		}
		d.Globals = slices.Delete(d.Globals, i, i+1)
	case "name":
		if !mod.ValidRecordKey(value) {
			return wordErr("editor.globals.err.name")
		}
		if slices.ContainsFunc(d.Globals, func(o mod.Global) bool { return o.ID != g.ID && o.Name == value }) {
			return wordErr("editor.globals.err.twice", value)
		}
		g.Name = value
	case "initial":
		n, err := strconv.ParseInt(value, 10, 32)
		if err != nil || n < math.MinInt32 || n > math.MaxInt32 {
			return wordErr("editor.globals.err.initial", math.MinInt32, math.MaxInt32)
		}
		g.Initial = int32(n)
	case "note":
		notes := map[string]string{}
		for k, v := range g.Notes {
			notes[k] = v
		}
		if lang := x.pageLanguage(); value == "" {
			delete(notes, lang)
		} else {
			notes[lang] = value
		}
		if len(notes) == 0 {
			notes = nil
		}
		g.Notes = notes
	default:
		return gone
	}
	return nil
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
