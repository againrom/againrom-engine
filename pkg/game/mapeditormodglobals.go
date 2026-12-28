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
				users := once(&at.fieldAt, "users", func() globalUsage { return at.s.globalUsers(at.s.workspace) })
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
				users := at.s.globalUsers(at.k.w)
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

// modMapScript is one map file of the open mod as the global walk reads
// it; err when the map or its script cannot be read.
type modMapScript struct {
	rel         string
	open        bool
	model       *mapedit.Editor
	script      alm.Script
	dialogues   map[string][]byte
	err         error
	dialogueErr error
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
	read := func(rel string) ([]byte, error) {
		if b, drafted := view.Draft(rel); drafted {
			return b, nil
		}
		b, _, err := mod.ReadInside(x.mod.dir, rel)
		return b, err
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
				b, err := read(rel)
				one.err = err
				if one.err == nil {
					one.model, one.err = x.openModel(b)
				}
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
					b, err := read(spelled[e])
					if err != nil && one.dialogueErr == nil {
						one.dialogueErr = fmt.Errorf("%s: %w", spelled[e], err)
					}
					return b, err == nil && len(b) > 0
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

type globalUsage struct {
	byID    map[int32][]string
	scripts []modMapScript
	err     error
}

// globalUsers lists each place once per id and keeps the same maps for a move.
func (s *mapInspectionEdits) globalUsers(w *editorWorkspaceState) globalUsage {
	out := map[int32][]string{}
	scan := globalUsage{byID: out, scripts: s.modMapScripts(w)}
	x := s.inspector
	if x.mod == nil || w == nil || w.Project == nil {
		return scan
	}
	d := w.Project
	for _, one := range scan.scripts {
		err := one.err
		if err == nil {
			err = one.dialogueErr
		}
		if err != nil {
			scan.err = wordErr("editor.globals.err.unread", one.rel, err.Error())
			return scan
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
	files, err := s.talkFiles(w)
	if err != nil {
		scan.err = err
		return scan
	}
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
	return scan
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
		if out[name], err = mod.WriteDialogue(d, b); err != nil {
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

// editGlobals is one draft step of the globals file in the project w.
func (s *mapInspectionEdits) editGlobals(w *editorWorkspaceState, edit func(*mod.GlobalData) error) error {
	return kindFiles{s: s, w: w}.editRows(nil, []string{mod.GlobalsFile}, func(d *mod.Data) error { return edit(&d.Globals) })
}

// addGlobal appends a global of the first number no declaration and no map
// names, called global<number>. A number a map names is never given again
// while the map names it.
func addGlobal(at *pageAt) error {
	d, named := &at.d.Globals, at.s.globalUsers(at.k.w)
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
