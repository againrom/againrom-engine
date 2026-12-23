package game

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/locale"
	"againrom/pkg/mod"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/ui"
)

// documentAssets is the folder of the registers' icons and entry pictures.
const documentAssets = "documents"

type registerAt = recordAt[mod.DocumentRegister]
type entryAt = recordAt[mod.DocumentEntry]

// documentsRows is the Documents page: the New button, then each register
// with its entries, written with the strings files its names and texts stand
// in.
var documentsRows = pageRows{files: heldFiles(documentFiles()...), save: "editor.documents.err.save",
	text: func(s *mapInspectionEdits) rowText { return s.documentText }, records: []pageRecords{
		pageOwn("editor.documents.", fieldRow[mod.Data]{key: ui.DocumentNewKey, word: "add", show: (*pageAt).action, set: addRegister}),
		&recordKind[mod.DocumentRegister]{pageKind: pageKind{name: "register"}, words: "editor.documents.",
			list: func(at *fieldAt) *[]mod.DocumentRegister { return &at.d.Documents.Registers },
			head: func(at *registerAt) string { return fmt.Sprintf("%s (%d)", at.text(at.r.NameKey), at.r.ID) },
			rows: []fieldRow[mod.DocumentRegister]{
				{key: "name", show: func(at *registerAt) shown { return at.typed(at.text(at.r.NameKey)) }, set: func(at *registerAt) error { return at.setText(at.r.NameKey) }},
				{key: "id", show: func(at *registerAt) shown { return at.line(ui.NoteNone, fmt.Sprintf(at.label(), at.r.ID)) }},
				{key: "icon", show: func(at *registerAt) shown { return at.typed(at.r.Icon, "png") },
					set: func(at *registerAt) error { at.r.Icon = ""; return nil },
					file: func(at *registerAt) (pageImport, error) {
						return importDocument(at, "", func(at *registerAt, rel string) error { at.r.Icon = rel; return nil })
					}},
				{key: "users", show: func(at *registerAt) shown { return at.documentUse(at.r.ID, 0) }},
				under(0, func(r *mod.DocumentRegister) *[]mod.DocumentEntry { return &r.Entries }, entryRecords),
				{key: "addtext", show: (*registerAt).action, set: func(at *registerAt) error {
					t, lang := at.x.word("editor.documents.newtext"), at.x.pageLanguage()
					return addEntry(at, func() mod.DocumentEntry {
						return mod.DocumentEntry{TextKey: newModText(at.d.Strings, "docs.entry", map[string]string{locale.Fallback: t, lang: t})}
					})
				}},
				{key: "addpicture", show: func(at *registerAt) shown { return at.picks("png") }, refusal: "editor.documents.err.nopath", file: func(at *registerAt) (pageImport, error) {
					return importDocument(at, fmt.Sprintf("-entry%d", documentEntryID(*at.r)), func(at *registerAt, rel string) error {
						return addEntry(at, func() mod.DocumentEntry { return mod.DocumentEntry{Picture: rel} })
					})
				}},
				{key: "remove", show: (*registerAt).action, set: removeRecord[mod.DocumentRegister]},
			}},
	}}

// entryRecords are a register's entries: the text or the picture of each,
// the places that add it and its removal.
var entryRecords = &recordKind[mod.DocumentEntry]{pageKind: pageKind{name: "entry"}, words: "editor.documents.", rows: []fieldRow[mod.DocumentEntry]{
	// A text is written as typed, for its spaces and line breaks are its own.
	{key: "text", word: "entry", spaces: true, show: func(at *entryAt) shown {
		return at.only(at.r.Picture == "", func() shown {
			f := at.typed(at.text(at.r.TextKey))
			f[0].Label, f[0].Wrap, f[0].TextLines = fmt.Sprintf(at.label(), at.r.ID), true, 8
			return f
		})
	}, set: func(at *entryAt) error {
		if at.r.TextKey == "" {
			return at.gone
		}
		return at.setText(at.r.TextKey)
	}},
	{key: "picture", word: "entry", show: func(at *entryAt) shown {
		return at.only(at.r.Picture != "", func() shown {
			f := at.typed(at.r.Picture, "png")
			f[0].Label = fmt.Sprintf(at.label(), at.r.ID)
			return f
		})
	}, file: func(at *entryAt) (pageImport, error) {
		if at.value == "" {
			return pageImport{}, wordErr("editor.documents.err.nopath")
		}
		register := at.owner.(*mod.DocumentRegister)
		return importDocumentAs(at, register.ID, fmt.Sprintf("-entry%d", at.r.ID), func(at *entryAt, rel string) error {
			at.r.Picture, at.r.TextKey = rel, ""
			return nil
		})
	}},
	{key: "users", show: func(at *entryAt) shown { return at.documentUse(at.owner.(*mod.DocumentRegister).ID, at.r.ID) }},
	{key: "remove", word: "removeentry", show: (*entryAt).action, set: removeRecord[mod.DocumentEntry]},
}}

// text is the text of key in the page's language, setText what writes it.
func (at *fieldAt) text(key string) string { return at.d.Strings[at.x.pageLanguage()][key] }

func (at *fieldAt) setText(key string) error {
	if strings.TrimSpace(at.value) == "" {
		return wordErr("editor.documents.err.notext")
	}
	lang := at.x.pageLanguage()
	if at.d.Strings[lang] == nil {
		at.d.Strings[lang] = mod.Strings{}
	}
	at.d.Strings[lang][key] = at.value
	return nil
}

// documentUse is the line of the places that give a register's folder (entry
// 0) or add an entry.
func (at *fieldAt) documentUse(register, entry int32) shown {
	users := once(at, "users", func() map[[2]int32][]string { return at.s.documentUsers(at.s.workspace) })
	if u := users[[2]int32{register, entry}]; len(u) > 0 {
		return at.line(ui.NoteInfo, fmt.Sprintf(at.label(), strings.Join(u, "; ")))
	}
	return at.line(ui.NoteInfo, at.x.word("editor.documents.users.none"))
}

// addRegister adds a register of the first free id, named in the page's
// language.
func addRegister(at *pageAt) error {
	id := int32(1)
	for slices.ContainsFunc(at.d.Documents.Registers, func(r mod.DocumentRegister) bool { return r.ID == id }) {
		id++
	}
	if id > mod.MaxDocumentRegisters {
		return wordErr("editor.documents.err.full", mod.MaxDocumentRegisters)
	}
	name := fmt.Sprintf(at.x.word("editor.documents.newname"), id)
	key := newModText(at.d.Strings, "docs.register", map[string]string{locale.Fallback: name, at.x.pageLanguage(): name})
	at.d.Documents.Registers = append(at.d.Documents.Registers, mod.DocumentRegister{Mod: at.x.mod.id, File: mod.DocumentsFile, ID: id, NameKey: key})
	return nil
}

// addEntry adds the entry make gives to the register, under its first free
// id.
func addEntry(at *registerAt, make func() mod.DocumentEntry) error {
	id := documentEntryID(*at.r)
	if id > mod.MaxDocumentEntries {
		return wordErr("editor.documents.err.fullentries", mod.MaxDocumentEntries)
	}
	e := make()
	e.ID = id
	at.r.Entries = append(at.r.Entries, e)
	return nil
}

// importDocument is the host file value as a picture of the register, put
// where put says; its file is named for the register and tail.
func importDocument(at *registerAt, tail string, put func(at *registerAt, rel string) error) (pageImport, error) {
	return importDocumentAs(at, at.r.ID, tail, put)
}

func importDocumentAs[R any](at *recordAt[R], register int32, tail string, put func(at *recordAt[R], rel string) error) (pageImport, error) {
	rel, data, err := at.s.modAssetDraft(documentAssets, at.value, fmt.Sprintf("register%d%s%s", register, tail, path.Ext(modAssetName(at.value))), noSlot)
	return at.brings([]modDraftFile{{rel, data}}, true, func(at *recordAt[R], rels []string) error { return put(at, rels[0]) }), err
}

// documentText looks a document text key up in the project's strings files.
func (s *mapInspectionEdits) documentText(d *editorModDocument) (func(key string) (string, bool), error) {
	return d.textLookup(s.inspector.pageLanguage())
}

// modRegisterList are the registers the open mod declares, as the project w
// holds them; none without an open mod or a readable documents file.
func (x *MapInspector) modRegisterList(w *editorWorkspaceState) []mod.DocumentRegister {
	if x.mod == nil {
		return nil
	}
	var d *editorModDocument
	if w != nil {
		d = w.Project
	}
	held, err := x.heldRows(d, (&mapInspectionEdits{inspector: x}).documentText, mod.DocumentsFile)
	if err != nil {
		return nil
	}
	return held.Documents.Registers
}

// documentFiles are the files a Documents page step writes.
func documentFiles() []string { return append([]string{mod.DocumentsFile}, textFiles()...) }

// documentUsers is where the open project gives each register's folder
// (entry 0) and adds each entry: the triggers of the mod's maps and the
// mission rows whose adjust gives them at the start. A place is named once.
func (s *mapInspectionEdits) documentUsers(w *editorWorkspaceState) map[[2]int32][]string {
	out := map[[2]int32][]string{}
	x := s.inspector
	if x.mod == nil || w == nil || w.Project == nil {
		return out
	}
	add := func(at [2]int32, place string) {
		if !slices.Contains(out[at], place) {
			out[at] = append(out[at], place)
		}
	}
	for _, one := range s.modMapScripts(w) {
		if one.err != nil {
			continue
		}
		at := one.rel
		if name := s.warnedMission(one.rel); name != "" {
			at = name + " (" + one.rel + ")"
		}
		for _, t := range one.script.Triggers {
			for _, id := range t.Acts {
				i := slices.IndexFunc(one.script.Actions, func(n alm.ScriptNode) bool { return n.ID == id })
				if i < 0 {
					continue
				}
				n := one.script.Actions[i]
				place := fmt.Sprintf(x.word("editor.globals.use.trigger"), at, t.Name)
				switch n.Opcode {
				case scriptprofile.GiveFolderOp:
					add([2]int32{int32(n.Value[1]), 0}, place)
				case scriptprofile.AddEntryOp:
					add([2]int32{int32(n.Value[0]), int32(n.Value[1])}, place)
				}
			}
		}
	}
	for _, m := range w.Project.data().Missions.Missions {
		for _, a := range m.Adjust {
			for _, g := range a.Documents {
				if register, entry, ok := mod.DocumentGift(g); ok {
					add([2]int32{register, entry}, fmt.Sprintf(x.word("editor.documents.use.start"), m.Key, a.Character))
				}
			}
		}
	}
	return out
}

// documentEntryID is the first entry id register r does not hold.
func documentEntryID(r mod.DocumentRegister) int32 {
	id := int32(1)
	for {
		if _, held := r.Entry(id); !held {
			return id
		}
		id++
	}
}
