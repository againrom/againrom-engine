package mod

import (
	"fmt"
	"slices"
	"strconv"

	"againrom/pkg/locale"
)

// DocumentsFile is the file a mod declares its document registers in.
const DocumentsFile = "data/documents.toml"

// The bounds of a mod's document registers: a register takes an id from 1
// to MaxDocumentRegisters, and an entry an id from 1 to MaxDocumentEntries
// within its register.
const (
	MaxDocumentRegisters = 64
	MaxDocumentEntries   = 64
)

// DocumentPicture is a register's icon or an entry's picture: a PNG of the
// mod.
var DocumentPicture = Reference{Kind: "documents", tables: []string{"register", "entry"}, fields: []string{"icon", "picture"}, exts: []string{".png"}}

// DocumentRegister is one register a mod declares: its folder's id, shown
// name and icon, and its entries in file order. Icon is "" for the stock
// documents icon.
type DocumentRegister struct {
	Mod, File, Dir string
	Line           int
	ID             int32
	NameKey, Name  string
	Icon           string
	IconBytes      []byte
	Entries        []DocumentEntry
}

// DocumentEntry is one entry of a register: a text (Text, from the text key
// TextKey) or a picture (PictureBytes, the PNG Picture names).
type DocumentEntry struct {
	Line          int
	ID            int32
	TextKey, Text string
	Picture       string
	PictureBytes  []byte
}

// Entry is the entry id of r, if r declares it.
func (r DocumentRegister) Entry(id int32) (DocumentEntry, bool) {
	for _, e := range r.Entries {
		if e.ID == id {
			return e, true
		}
	}
	return DocumentEntry{}, false
}

// DocumentData is the registers the mods declare, each mod's in its file
// order.
type DocumentData struct {
	Registers []DocumentRegister
}

// Empty reports whether no mod declares a register.
func (d DocumentData) Empty() bool { return len(d.Registers) == 0 }

// Register is register id of mod modID, if it declares it.
func (d DocumentData) Register(modID string, id int32) (DocumentRegister, bool) {
	for _, r := range d.Registers {
		if r.Mod == modID && r.ID == id {
			return r, true
		}
	}
	return DocumentRegister{}, false
}

// Of is the registers mod modID declares, in its file order.
func (d DocumentData) Of(modID string) []DocumentRegister {
	var out []DocumentRegister
	for _, r := range d.Registers {
		if r.Mod == modID {
			out = append(out, r)
		}
	}
	return out
}

// readDocuments reads the mod's document registers and the pictures they
// name, so a missing picture refuses the launch at its line.
func readDocuments(r DataReader, d *Data, rel string, src []byte) error {
	look, err := r.text()
	if err != nil {
		return err
	}
	docs, err := parseDocumentsIn(r.Mod, r.Dir, rel, src, look, r.Lang, r.Draft)
	if err != nil {
		return err
	}
	d.Documents.Registers = append(d.Documents.Registers, docs.Registers...)
	return nil
}

// draftDocuments puts the draft of the documents file, with the drafted
// pictures it names, over the registers r.Mod declares; none when absent.
func draftDocuments(r DataReader, d *Data, view DraftView, text func() (textLookup, error)) error {
	src, _ := view.Draft(DocumentsFile)
	d.Documents.Registers = slices.DeleteFunc(d.Documents.Registers, func(g DocumentRegister) bool { return g.Mod == r.Mod })
	if src == nil {
		return nil
	}
	look, err := text()
	if err != nil {
		return err
	}
	docs, err := parseDocumentsIn(r.Mod, r.Dir, DocumentsFile, src, look, r.Lang, view.Draft)
	if err != nil {
		return err
	}
	d.Documents.Registers = append(d.Documents.Registers, docs.Registers...)
	return nil
}

// writeDocuments is the documents kind's writer: source made to hold the
// registers of d and their entries, each table kept where it stands with its
// lines but for the keys it changes. A row the source does not hold is
// appended, an entry after its register; one d lacks leaves with its table.
func writeDocuments(rel string, source []byte, d Data) ([]byte, error) {
	return writeRowFile(source, d.Documents.Registers, rowFile[[]DocumentRegister]{
		parse: func(b []byte) ([]DocumentRegister, error) {
			docs, err := ParseDocuments("", "", rel, b, nil, "")
			return docs.Registers, err
		},
		rows:     documentSourceRows,
		mismatch: rel + ": the written rows do not read back as the rows given",
	})
}

// documentSourceRows is the registers as the row writer sees them, each
// register followed by its entries: a register is named by its id and an
// entry by its register's id and its own.
func documentSourceRows(list []DocumentRegister) ([]sourceRow, error) {
	var rows []sourceRow
	quoted := func(pairs []missionPair, key, v string) ([]missionPair, error) {
		if v == "" {
			return pairs, nil
		}
		q, err := writeString(v)
		return append(pairs, missionPair{key, q}), err
	}
	for _, r := range list {
		id := strconv.Itoa(int(r.ID))
		pairs, err := quoted([]missionPair{{"id", id}}, "name", r.NameKey)
		if err == nil {
			pairs, err = quoted(pairs, "icon", r.Icon)
		}
		if err != nil {
			return nil, refuseIn("editor.mod.wrap.register", fmt.Errorf("register %d: %w", r.ID, err), err, r.ID)
		}
		rows = append(rows, sourceRow{table: "register", identity: id, pairs: pairs})
		for _, e := range r.Entries {
			n := strconv.Itoa(int(e.ID))
			pairs, err := quoted([]missionPair{{"register", id}, {"id", n}}, "text", e.TextKey)
			if err == nil {
				pairs, err = quoted(pairs, "picture", e.Picture)
			}
			if err != nil {
				return nil, refuseIn("editor.mod.wrap.registerentry", fmt.Errorf("register %d entry %d: %w", r.ID, e.ID, err), err, r.ID, e.ID)
			}
			rows = append(rows, sourceRow{table: "entry", identity: id + "." + n, pairs: pairs})
		}
	}
	return rows, nil
}

// ParseDocuments reads data/documents.toml of the mod id at dir: [[register]]
// tables (id, name, icon) and [[entry]] tables (register, id, and text or
// picture). name and text are text keys of the mod's strings; icon and
// picture are PNG files of the mod. A refusal names the file and the line.
func ParseDocuments(id, dir, file string, data []byte, text func(string) (string, bool), lang string) (DocumentData, error) {
	return parseDocumentsIn(id, dir, file, data, text, lang, nil)
}

// parseDocumentsIn is ParseDocuments taking a picture pending holds from
// there and not from the mod, for a file the editor has not written yet.
func parseDocumentsIn(id, dir, file string, data []byte, text func(string) (string, bool), lang string, pending func(rel string) ([]byte, bool)) (DocumentData, error) {
	tables, err := parseTOMLWith(data, tomlOptions{arrays: true})
	if err != nil {
		return DocumentData{}, fileError(file, err)
	}
	bad := func(line int, id, format string, args ...any) error {
		return badAt(file, line, id, format, args...)
	}
	if len(tables[0].pairs) != 0 {
		p := tables[0].pairs[0]
		return DocumentData{}, bad(p.line, "doc.isoutsidearegister", "%s is outside a [[register]] or [[entry]] table", p.key)
	}
	shown := func(line int, key string) (string, error) {
		if text == nil {
			return key, nil
		}
		s, ok := text(key)
		if !ok {
			return "", bad(line, "textabsent", "text key %q is not in %s (nor in %s)", key, StringsFile(lang), StringsFile(locale.Fallback))
		}
		return s, nil
	}
	picture := func(line int, value string) ([]byte, error) {
		if _, err := DocumentPicture.Path(value); err != nil {
			return nil, atRow(file, line, err)
		}
		held := pending
		if dir == "" {
			held = func(rel string) ([]byte, bool) {
				if pending != nil {
					if b, ok := pending(rel); ok {
						return b, true
					}
				}
				return nil, true
			}
		}
		return readPicture(DocumentPicture, dir, "picture", value, held, pictureFailAt(file, line))
	}
	var out DocumentData
	at := map[int32]int{}
	for _, t := range tables[1:] {
		if !t.array || t.name != "register" && t.name != "entry" {
			return DocumentData{}, bad(t.line, "doc.unknowntablethisfile", "unknown table %q (this file holds [[register]] and [[entry]])", t.name)
		}
		ints := map[string]int64{}
		strs := map[string]string{}
		lines := map[string]int{}
		for _, p := range t.pairs {
			lines[p.key] = p.line
			switch p.key {
			case "id", "register":
				if p.val.kind != tomlInt {
					return DocumentData{}, bad(p.line, "mustint", "%s must be an integer, not %s", p.key, p.val.kind)
				}
				ints[p.key] = p.val.num
			case "name", "icon", "text", "picture":
				if p.val.kind != tomlString || p.val.str == "" {
					return DocumentData{}, bad(p.line, "dlg.mustbeanon", "%s must be a non-empty string", p.key)
				}
				strs[p.key] = p.val.str
			default:
				return DocumentData{}, bad(p.line, "doc.unknownkeykeysid", "unknown key %q (keys: id, name, icon in [[register]]; register, id, text, picture in [[entry]])", p.key)
			}
		}
		if t.name == "register" {
			for _, k := range []string{"register", "text", "picture"} {
				if _, ok := lines[k]; ok {
					return DocumentData{}, bad(lines[k], "doc.isakeyof", "%s is a key of [[entry]], not of [[register]]", k)
				}
			}
			n, ok := ints["id"]
			if !ok || n < 1 || n > MaxDocumentRegisters {
				return DocumentData{}, bad(t.line, "doc.registertakesanid", "[[register]] takes an id from 1 to %d", MaxDocumentRegisters)
			}
			if _, twice := at[int32(n)]; twice {
				return DocumentData{}, bad(t.line, "doc.registerstandstwicein", "register %d stands twice in this file", n)
			}
			key, ok := strs["name"]
			if !ok {
				return DocumentData{}, bad(t.line, "doc.registerhasnoname", "[[register]] has no name")
			}
			reg := DocumentRegister{Mod: id, File: file, Dir: dir, Line: t.line, ID: int32(n), NameKey: key, Icon: strs["icon"]}
			if reg.Name, err = shown(lines["name"], key); err != nil {
				return DocumentData{}, err
			}
			if reg.Icon != "" {
				if reg.IconBytes, err = picture(lines["icon"], reg.Icon); err != nil {
					return DocumentData{}, err
				}
			}
			at[reg.ID] = len(out.Registers)
			out.Registers = append(out.Registers, reg)
			continue
		}
		for _, k := range []string{"name", "icon"} {
			if _, ok := lines[k]; ok {
				return DocumentData{}, bad(lines[k], "doc.isakeyof2", "%s is a key of [[register]], not of [[entry]]", k)
			}
		}
		owner, ok := ints["register"]
		i, declared := at[int32(owner)]
		if !ok || !declared {
			return DocumentData{}, bad(t.line, "doc.entrynamesnoregister", "[[entry]] names no register declared above it")
		}
		reg := &out.Registers[i]
		n, ok := ints["id"]
		if !ok || n < 1 || n > MaxDocumentEntries {
			return DocumentData{}, bad(t.line, "doc.entrytakesanid", "[[entry]] takes an id from 1 to %d", MaxDocumentEntries)
		}
		if _, twice := reg.Entry(int32(n)); twice {
			return DocumentData{}, bad(t.line, "doc.entryofregisterstands", "entry %d of register %d stands twice in this file", n, owner)
		}
		textKey, hasText := strs["text"]
		pic, hasPicture := strs["picture"]
		if hasText == hasPicture {
			return DocumentData{}, bad(t.line, "doc.entryholdsoneof", "[[entry]] holds one of text and picture")
		}
		e := DocumentEntry{Line: t.line, ID: int32(n), TextKey: textKey, Picture: pic}
		if hasText {
			if e.Text, err = shown(lines["text"], textKey); err != nil {
				return DocumentData{}, err
			}
		} else if e.PictureBytes, err = picture(lines["picture"], pic); err != nil {
			return DocumentData{}, err
		}
		reg.Entries = append(reg.Entries, e)
	}
	return out, nil
}
