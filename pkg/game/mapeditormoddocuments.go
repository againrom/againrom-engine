package game

import (
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/locale"
	"againrom/pkg/mod"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/ui"
)

// documentAssets is the folder of the registers' icons and entry pictures.
const documentAssets = "documents"

// documentsRows is the Documents page as rows: written whole with the
// strings files its names and texts stand in, and its save gate.
var documentsRows = pageRows{kinds: []pageKind{placedKind("register", func(d mod.Data) int { return len(d.Documents.Registers) })},
	draft: (*mapInspectionEdits).documentsDraft, page: (*mapInspectionEdits).documentsFields, edit: (*mapInspectionEdits).documentsEdit, files: heldFiles(documentFiles()...), save: "editor.documents.err.save",
	spaces: true, text: func(s *mapInspectionEdits) rowText { return s.documentText }}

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

// documentsFields is W's Documents page: the New button, then each
// register's name, icon, id, the places that give its folder, its entries'
// texts or pictures with the places that add each, and the buttons.
func (s *mapInspectionEdits) documentsFields(held pageView) ([]ui.InspectionField, error) {
	x := s.inspector
	lang := x.pageLanguage()
	text := func(k string) string { return held.Strings[lang][k] }
	users := s.documentUsers(s.workspace)
	usedLine := func(key string, u []string) ui.InspectionField {
		used := x.word("editor.documents.users.none")
		if len(u) > 0 {
			used = fmt.Sprintf(x.word("editor.documents.users"), strings.Join(u, "; "))
		}
		return x.pageLine(ui.NoteInfo, key, "", used)
	}
	out := []ui.InspectionField{{Key: ui.DocumentNewKey, Label: x.word("editor.documents.add"), Meaning: x.word("editor.documents.add.help"), Action: true, Column: 1}}
	action := func(key, label, help string) ui.InspectionField {
		return ui.InspectionField{Key: key, Label: label, Meaning: help, Action: true, Column: 1}
	}
	for i, r := range held.Documents.Registers {
		key := "register." + strconv.Itoa(i) + "."
		start := len(out)
		name := workspaceText(key+"name", x.word("editor.documents.name"), text(r.NameKey))
		icon := workspaceText(key+"icon", x.word("editor.documents.icon"), r.Icon)
		icon.Meaning, icon.Pick = x.word("editor.documents.icon.help"), []string{"png"}
		out = append(out, name, x.pageLine(ui.NoteNone, key+"id", "", fmt.Sprintf(x.word("editor.documents.id"), r.ID)), icon,
			usedLine(key+"users", users[[2]int32{r.ID, 0}]))
		for j, e := range r.Entries {
			ek := key + "entry." + strconv.Itoa(j) + "."
			f := workspaceText(ek+"text", fmt.Sprintf(x.word("editor.documents.entry"), e.ID), text(e.TextKey))
			f.Wrap, f.TextLines = true, 8
			if e.Picture != "" {
				f = workspaceText(ek+"picture", fmt.Sprintf(x.word("editor.documents.entry"), e.ID), e.Picture)
				f.Pick = []string{"png"}
			}
			out = append(out, f, usedLine(ek+"users", users[[2]int32{r.ID, e.ID}]), action(ek+"remove", x.word("editor.documents.removeentry"), x.word("editor.documents.removeentry.help")))
		}
		addPicture := action(key+"addpicture", x.word("editor.documents.addpicture"), x.word("editor.documents.addpicture.help"))
		addPicture.Pick = []string{"png"}
		out = append(out, action(key+"addtext", x.word("editor.documents.addtext"), x.word("editor.documents.addtext.help")),
			addPicture,
			action(key+"remove", x.word("editor.documents.remove"), x.word("editor.documents.remove.help")))
		inGroup(fmt.Sprintf("%s (%d)", text(r.NameKey), r.ID), out[start:])
	}
	return out, nil
}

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

// editDocuments is one draft step of the documents file and the strings
// files in the project w.
func (s *mapInspectionEdits) editDocuments(w *editorWorkspaceState, edit func(*mod.Data) error) error {
	return kindFiles{s: s, w: w}.editRows(s.documentText, documentFiles(), edit)
}

// documentsEdit is one field of the page: a text is written as typed, for
// its spaces and line breaks are its own.
func (s *mapInspectionEdits) documentsEdit(key, value string) (*ui.InspectionDocument, error) {
	if !strings.HasSuffix(key, ".text") {
		value = strings.TrimSpace(value)
	}
	return s.editKind(func(k kindFiles) error { return s.documentsDraft(k, key, value) })
}

// documentsDraft is the Documents page's edit of key to value in the draft
// step k. An icon or a picture imports its file in the same step.
func (s *mapInspectionEdits) documentsDraft(k kindFiles, key, value string) error {
	x := s.inspector
	gone := wordErr("editor.documents.err.gone", key)
	lang := x.pageLanguage()
	if key == ui.DocumentNewKey {
		return s.editDocuments(k.w, func(d *mod.Data) error {
			id := int32(1)
			for slices.ContainsFunc(d.Documents.Registers, func(r mod.DocumentRegister) bool { return r.ID == id }) {
				id++
			}
			if id > mod.MaxDocumentRegisters {
				return wordErr("editor.documents.err.full", mod.MaxDocumentRegisters)
			}
			name := fmt.Sprintf(x.word("editor.documents.newname"), id)
			key := newModText(d.Strings, "docs.register", map[string]string{locale.Fallback: name, lang: name})
			d.Documents.Registers = append(d.Documents.Registers, mod.DocumentRegister{Mod: x.mod.id, File: mod.DocumentsFile, ID: id, NameKey: key})
			return nil
		})
	}
	kind, i, field, ok := modRowKey(key)
	if !ok || kind != "register" {
		return gone
	}
	entry := -1
	if rest, found := strings.CutPrefix(field, "entry."); found {
		n, f, _ := strings.Cut(rest, ".")
		j, err := strconv.Atoi(n)
		if err != nil {
			return gone
		}
		entry, field = j, f
	}
	if field == "icon" && value != "" || field == "picture" || field == "addpicture" {
		return s.documentPicture(k, i, entry, field, value, gone)
	}
	return s.editDocuments(k.w, func(d *mod.Data) error {
		if i >= len(d.Documents.Registers) {
			return gone
		}
		r := &d.Documents.Registers[i]
		if entry >= len(r.Entries) {
			return gone
		}
		setText := func(k string) error {
			if strings.TrimSpace(value) == "" {
				return wordErr("editor.documents.err.notext")
			}
			if d.Strings[lang] == nil {
				d.Strings[lang] = mod.Strings{}
			}
			d.Strings[lang][k] = value
			return nil
		}
		switch {
		case entry >= 0 && field == "remove":
			r.Entries = slices.Delete(r.Entries, entry, entry+1)
		case entry >= 0 && field == "text" && r.Entries[entry].TextKey != "":
			return setText(r.Entries[entry].TextKey)
		case entry >= 0:
			return gone
		case field == "name":
			return setText(r.NameKey)
		case field == "icon":
			r.Icon = ""
		case field == "addtext":
			id := documentEntryID(*r)
			if id > mod.MaxDocumentEntries {
				return wordErr("editor.documents.err.fullentries", mod.MaxDocumentEntries)
			}
			t := x.word("editor.documents.newtext")
			key := newModText(d.Strings, "docs.entry", map[string]string{locale.Fallback: t, lang: t})
			r.Entries = append(r.Entries, mod.DocumentEntry{ID: id, TextKey: key})
		case field == "remove":
			d.Documents.Registers = slices.Delete(d.Documents.Registers, i, i+1)
		default:
			return gone
		}
		return nil
	})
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

// documentPicture imports the host file value as register i's icon, as
// entry's picture, or as the picture of a new entry (addpicture), in the
// draft step k.
func (s *mapInspectionEdits) documentPicture(k kindFiles, i, entry int, field, value string, gone error) error {
	if value == "" {
		return wordErr("editor.documents.err.nopath")
	}
	held, err := s.heldRows(k.w.Project, s.documentText, documentFiles()...)
	if err != nil {
		return err
	}
	if i >= len(held.Documents.Registers) || entry >= len(held.Documents.Registers[i].Entries) {
		return gone
	}
	r := held.Documents.Registers[i]
	name := fmt.Sprintf("register%d%s", r.ID, path.Ext(modAssetName(value)))
	if field != "icon" {
		id := documentEntryID(r)
		if entry >= 0 {
			id = r.Entries[entry].ID
		}
		name = fmt.Sprintf("register%d-entry%d%s", r.ID, id, path.Ext(modAssetName(value)))
	}
	rel, data, err := s.modAssetDraft(documentAssets, value, name, noSlot)
	if err != nil {
		return err
	}
	return k.importFiles(pageImport{files: []modDraftFile{{rel, data}}, own: true, edit: func(w *editorWorkspaceState, rels []string) error {
		return s.editDocuments(w, func(d *mod.Data) error {
			if i >= len(d.Documents.Registers) {
				return gone
			}
			r := &d.Documents.Registers[i]
			switch {
			case field == "icon":
				r.Icon = rels[0]
			case field == "addpicture":
				id := documentEntryID(*r)
				if id > mod.MaxDocumentEntries {
					return wordErr("editor.documents.err.fullentries", mod.MaxDocumentEntries)
				}
				r.Entries = append(r.Entries, mod.DocumentEntry{ID: id, Picture: rels[0]})
			case entry < len(r.Entries):
				r.Entries[entry].Picture, r.Entries[entry].TextKey = rels[0], ""
			default:
				return gone
			}
			return nil
		})
	}})
}
