package game

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"againrom/pkg/locale"
	"againrom/pkg/mod"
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
			rows: slices.Concat([]fieldRow[mod.DocumentRegister]{
				{key: "name", show: func(at *registerAt) shown { return at.typed(at.text(at.r.NameKey)) }, set: func(at *registerAt) error { return at.setText(at.r.NameKey) }},
				{key: "id", show: func(at *registerAt) shown { return at.line(ui.NoteNone, fmt.Sprintf(at.label(), at.r.ID)) }},
				{key: "icon", show: func(at *registerAt) shown { return at.typed(at.r.Icon, "png") },
					set: func(at *registerAt) error { at.r.Icon = ""; return nil },
					file: func(at *registerAt) (pageImport, error) {
						return importDocument(at, "", func(at *registerAt, rel string) error { at.r.Icon = rel; return nil })
					}},
			}, lookRows(), []fieldRow[mod.DocumentRegister]{
				{key: "source", show: showDocumentSource, set: setDocumentSource},
				{key: "users", show: func(at *registerAt) shown { return at.documentUse(at.r.ID, 0) }},
				under(0, func(r *mod.DocumentRegister) *[]mod.DocumentEntry { return &r.Entries }, entryRecords),
				{key: "addtext", when: hasOwnEntries, show: (*registerAt).action, set: func(at *registerAt) error {
					t, lang := at.x.word("editor.documents.newtext"), at.x.pageLanguage()
					return addEntry(at, func() mod.DocumentEntry {
						return mod.DocumentEntry{TextKey: newModText(at.d.Strings, "docs.entry", map[string]string{locale.Fallback: t, lang: t})}
					})
				}},
				{key: "addpicture", when: hasOwnEntries, show: func(at *registerAt) shown { return at.picks("png") }, refusal: "editor.documents.err.nopath", file: func(at *registerAt) (pageImport, error) {
					return importDocument(at, fmt.Sprintf("-entry%d", documentEntryID(*at.r)), func(at *registerAt, rel string) error {
						return addEntry(at, func() mod.DocumentEntry { return mod.DocumentEntry{Picture: rel} })
					})
				}},
				{key: "remove", show: (*registerAt).action, set: func(at *registerAt) error {
					if err := checkDocumentUsers(at); err != nil {
						return err
					}
					return removeRecord(at)
				}},
			})},
	}}

// lookRows are the pictures of a register's look and the colour of its text;
// an empty value is the game's own.
func lookRows() []fieldRow[mod.DocumentRegister] {
	var rows []fieldRow[mod.DocumentRegister]
	for k, key := range mod.DocumentLookKeys {
		rows = append(rows, fieldRow[mod.DocumentRegister]{key: key,
			show: func(at *registerAt) shown { return at.typed(at.r.Look[k].File, "png") },
			set:  func(at *registerAt) error { at.r.Look[k] = mod.DocumentLook{}; return nil },
			file: func(at *registerAt) (pageImport, error) {
				return importDocumentAs(at, at.r.ID, "-"+key, key, func(at *registerAt, rel string) error {
					at.r.Look[k] = mod.DocumentLook{File: rel}
					return nil
				})
			}})
	}
	return append(rows, fieldRow[mod.DocumentRegister]{key: "text_color",
		show: func(at *registerAt) shown { return at.typed(at.r.TextColor) },
		set: func(at *registerAt) error {
			if _, err := mod.ParseTerrainColour(at.value); err != nil && at.value != "" {
				return wordErr("editor.mod.why.doc.textcolor", at.value)
			}
			at.r.TextColor = at.value
			return nil
		}})
}

func hasOwnEntries(r *mod.DocumentRegister) bool { return r.Source == "" }

func checkDocumentUsers(at *registerAt) error {
	for _, r := range at.d.Documents.Registers {
		if owner, id, ok := r.SourceRegister(); ok && r.Source != "" && owner == at.r.Mod && id == at.r.ID {
			return wordErr("editor.documents.err.copied", r.ID)
		}
	}
	return nil
}

func documentSources(at *registerAt) ([]string, []ui.InspectionChoice) {
	x := at.x
	keys := []string{"", "game"}
	choices := []ui.InspectionChoice{x.wordChoice(0, "editor.documents.own"), x.wordChoice(1, "editor.documents.game")}
	add := func(r mod.DocumentRegister, prefix string) {
		name := r.Name
		if prefix == "" {
			if local := at.text(r.NameKey); local != "" {
				name = local
			}
		}
		choices = append(choices, x.textChoice(int64(len(keys)), fmt.Sprintf("%s%s (%d)", prefix, name, r.ID)))
		keys = append(keys, fmt.Sprintf("%s%d", prefix, r.ID))
	}
	for _, r := range at.d.Documents.Registers {
		if r.ID != at.r.ID && r.Source == "" {
			add(r, "")
		}
	}
	if x.mod != nil && x.mod.loaded != nil {
		loaded := x.mod.loaded
		required := mod.RequiresOf(loaded.Ordered)
		for _, r := range loaded.Documents.Registers {
			if r.Source == "" && required.After(x.mod.id, r.Mod) {
				add(r, r.Mod+":")
			}
		}
	}
	return keys, choices
}

func showDocumentSource(at *registerAt) shown {
	keys, choices := documentSources(at)
	n := slices.Index(keys, at.r.Source)
	if n < 0 {
		choices = append(choices, at.x.textChoice(-1, at.r.Source))
	}
	return at.choice(int64(n), choices...)
}

func setDocumentSource(at *registerAt) error {
	keys, _ := documentSources(at)
	n, err := at.whole(0, len(keys)-1, at.gone)
	if err != nil {
		return err
	}
	if n != 0 {
		if len(at.r.Entries) != 0 {
			return wordErr("editor.documents.err.entries")
		}
		if err := checkDocumentUsers(at); err != nil {
			return err
		}
	}
	at.r.Source = keys[n]
	return nil
}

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
		return importDocumentAs(at, register.ID, fmt.Sprintf("-entry%d", at.r.ID), noSlot, func(at *entryAt, rel string) error {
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
	users := once(at, "users", func() documentUsage { return at.s.references(at.s.workspace).documentUsers() })
	var lines []string
	if u := users.byID[[2]int32{register, entry}]; len(u) > 0 {
		lines = append(lines, fmt.Sprintf(at.label(), strings.Join(u, "; ")))
	}
	if len(users.unread) > 0 {
		for _, err := range users.unread {
			lines = append(lines, at.x.inLanguage(err).Error())
		}
		return at.line(ui.NoteWarning, strings.Join(lines, "; "))
	}
	if len(lines) > 0 {
		return at.line(ui.NoteInfo, lines[0])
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
	return importDocumentAs(at, at.r.ID, tail, noSlot, put)
}

// importDocumentAs is importDocument for any record of the page; slot is the
// sort of picture the file is held to.
func importDocumentAs[R any](at *recordAt[R], register int32, tail, slot string, put func(at *recordAt[R], rel string) error) (pageImport, error) {
	rel, data, err := at.s.modAssetDraft(documentAssets, at.value, fmt.Sprintf("register%d%s%s", register, tail, path.Ext(modAssetName(at.value))), slot)
	return at.brings([]modDraftFile{{rel, data}}, true, func(at *recordAt[R], rels []string) error { return put(at, rels[0]) }), err
}

// documentText looks a document text key up in the project's strings files.
func (s *mapInspectionEdits) documentText(d *editorModDocument) (func(key string) (string, bool), error) {
	return d.textLookup(s.inspector.pageLanguage())
}

// modRegisterList are the registers the open mod declares, as the project w
// holds them; none without an open mod or a readable documents file.
func (x *MapInspector) modRegisterList(w *editorWorkspaceState) (mod.DocumentData, bool) {
	if x.mod == nil {
		return mod.DocumentData{}, false
	}
	var d *editorModDocument
	if w != nil {
		d = w.Project
	}
	held, err := x.heldRows(d, (&mapInspectionEdits{inspector: x}).documentText, mod.DocumentsFile)
	if err != nil {
		return mod.DocumentData{}, false
	}
	return held.Documents, true
}

// documentFiles are the files a Documents page step writes.
func documentFiles() []string { return append([]string{mod.DocumentsFile}, textFiles()...) }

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
