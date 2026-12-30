package mod

import (
	"slices"
	"strconv"
	"strings"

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

// DocumentLookKeys are the picture keys of a register's own look: the sheet,
// then the plain, hovered and pressed picture of each control.
var DocumentLookKeys = [...]string{"sheet", "left", "left_hover", "left_press",
	"right", "right_hover", "right_press", "ok", "ok_hover", "ok_press"}

// DocumentLookStates is how many of DocumentLookKeys a control has.
const DocumentLookStates = 3

// DocumentPicture is a register's icon, a picture of its look or an entry's
// picture: a PNG of the mod.
var DocumentPicture = Reference{Kind: "documents", tables: []string{"register", "entry"},
	fields: append([]string{"icon", "picture"}, DocumentLookKeys[:]...), exts: []string{".png"}}

// The string keys of a register's and of an entry's table.
var (
	registerTexts = append([]string{"name", "icon", "source", "text_color"}, DocumentLookKeys[:]...)
	entryTexts    = []string{"text", "picture"}
)

// DocumentRegister is one register a mod declares: its folder's id, shown
// name and icon, and its entries in file order. Icon is "" for the stock
// documents icon. Look holds the pictures of DocumentLookKeys and TextColor
// the colour of the text as "#rrggbb", each empty for the game's own.
type DocumentRegister struct {
	Mod, File, Dir string
	Line           int
	ID             int32
	NameKey, Name  string
	Icon           string
	Source         string
	SourceLine     int
	IconBytes      []byte
	Look           [len(DocumentLookKeys)]DocumentLook
	TextColor      string
	Entries        []DocumentEntry
}

// DocumentLook is one picture of a register's look: the PNG File names at
// Line of the documents file, and its bytes.
type DocumentLook struct {
	File  string
	Line  int
	Bytes []byte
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
		rows: documentSourceRows,
		file: rel,
	})
}

// documentSourceRows is the registers as the row writer sees them, each
// register followed by its entries: a register is named by its id and an
// entry by its register's id and its own.
func documentSourceRows(list []DocumentRegister) ([]sourceRow, error) {
	type table struct {
		DocumentRegister
		entry *DocumentEntry
	}
	var tables []table
	for _, r := range list {
		tables = append(tables, table{r, nil})
		for i := range r.Entries {
			tables = append(tables, table{r, &r.Entries[i]})
		}
	}
	return sourceRowsOf(tables, nil, func(t table, p *rowPairs) sourceRow {
		id := strconv.Itoa(int(t.ID))
		if t.entry == nil {
			p.raw("id", id)
			p.some("name", t.NameKey)
			p.some("icon", t.Icon)
			p.some("source", t.Source)
			for i, key := range DocumentLookKeys {
				p.some(key, t.Look[i].File)
			}
			p.some("text_color", t.TextColor)
			return sourceRow{table: "register", identity: id}
		}
		n := strconv.Itoa(int(t.entry.ID))
		p.raw("register", id)
		p.raw("id", n)
		p.some("text", t.entry.TextKey)
		p.some("picture", t.entry.Picture)
		return sourceRow{table: "entry", identity: id + "." + n}
	})
}

// ParseDocuments reads data/documents.toml of the mod id at dir: [[register]]
// tables (id, name, icon, source, DocumentLookKeys, text_color) and [[entry]]
// tables (register, id, and text or picture). name and text are text keys of
// the mod's strings; icon, picture and the look's keys are PNG files of the
// mod. A refusal names the file and the line.
func ParseDocuments(id, dir, file string, data []byte, text func(string) (string, bool), lang string) (DocumentData, error) {
	return parseDocumentsIn(id, dir, file, data, text, lang, nil)
}

// parseDocumentsIn is ParseDocuments taking a picture pending holds from
// there and not from the mod, for a file the editor has not written yet.
func parseDocumentsIn(id, dir, file string, data []byte, text func(string) (string, bool), lang string, pending func(rel string) ([]byte, bool)) (DocumentData, error) {
	tables, err := rowTables(file, data, "[[register]]", "[[entry]]")
	if err != nil {
		return DocumentData{}, err
	}
	bad := func(line int, id, format string, args ...any) error {
		return badAt(file, line, id, format, args...)
	}
	shown := func(line int, key string) (string, error) {
		if text == nil {
			return key, nil
		}
		s, ok := text(key)
		if !ok {
			return "", bad(line, "textabsent", "text key %q is not in %s (nor in %s)", key, StringsFile(lang), StringsFile(locale.Other(lang)))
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
	for _, t := range tables {
		ints := map[string]int64{}
		strs := map[string]string{}
		lines := map[string]int{}
		for _, p := range t.pairs {
			lines[p.key] = p.line
			switch {
			case p.key == "id" || p.key == "register":
				if p.val.kind != tomlInt {
					return DocumentData{}, bad(p.line, "mustint", "%s must be an integer, not %s", p.key, p.val.kind)
				}
				ints[p.key] = p.val.num
			case slices.Contains(registerTexts, p.key) || slices.Contains(entryTexts, p.key):
				if p.val.kind != tomlString || p.val.str == "" {
					return DocumentData{}, bad(p.line, "dlg.mustbeanon", "%s must be a non-empty string", p.key)
				}
				strs[p.key] = p.val.str
			default:
				return DocumentData{}, bad(p.line, "doc.unknownkeykeysid", "unknown key %q (keys: id, name, icon, source, sheet, left, left_hover, left_press, right, right_hover, right_press, ok, ok_hover, ok_press, text_color in [[register]]; register, id, text, picture in [[entry]])", p.key)
			}
		}
		if t.name == "register" {
			for _, k := range append([]string{"register"}, entryTexts...) {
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
			reg.Source, reg.SourceLine = strs["source"], lines["source"]
			if reg.Name, err = shown(lines["name"], key); err != nil {
				return DocumentData{}, err
			}
			if reg.Icon != "" {
				if reg.IconBytes, err = picture(lines["icon"], reg.Icon); err != nil {
					return DocumentData{}, err
				}
			}
			for i, k := range DocumentLookKeys {
				if strs[k] == "" {
					continue
				}
				if i > 0 {
					if plain := DocumentLookKeys[i-(i-1)%DocumentLookStates]; strs[plain] == "" {
						return DocumentData{}, bad(lines[k], "doc.lookplain", "%s needs %s, the control's plain picture", k, plain)
					}
				}
				b, err := picture(lines[k], strs[k])
				if err != nil {
					return DocumentData{}, err
				}
				reg.Look[i] = DocumentLook{File: strs[k], Line: lines[k], Bytes: b}
			}
			if reg.TextColor = strs["text_color"]; reg.TextColor != "" {
				if _, err := ParseTerrainColour(reg.TextColor); err != nil {
					return DocumentData{}, bad(lines["text_color"], "doc.textcolor", "text_color is %q; write a colour as \"#rrggbb\"", reg.TextColor)
				}
			}
			at[reg.ID] = len(out.Registers)
			out.Registers = append(out.Registers, reg)
			continue
		}
		for _, k := range registerTexts {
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
		if reg.Source != "" {
			return DocumentData{}, bad(t.line, "doc.copyentry", "register %d has a source and cannot have entries", reg.ID)
		}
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
	if err := out.CheckSources(nil); err != nil {
		return DocumentData{}, err
	}
	return out, nil
}

// SourceRegister resolves a folder to its owner and register. Zero means game.
func (r DocumentRegister) SourceRegister() (string, int32, bool) {
	switch r.Source {
	case "":
		return r.Mod, r.ID, true
	case "game":
		return "", 0, true
	}
	owner, number, qualified := strings.Cut(r.Source, ":")
	if !qualified {
		owner, number = r.Mod, r.Source
	} else if !ValidID(owner) || owner == r.Mod {
		return "", 0, false
	}
	id, entry, ok := DocumentGift(number)
	return owner, id, ok && entry == 0
}

// CheckSources checks local references at parse time and qualified ones
// once the launch supplies the requires edges.
func (d DocumentData) CheckSources(requires Precedence) error {
	for _, r := range d.Registers {
		if r.Source == "" || r.Source == "game" {
			continue
		}
		owner, id, ok := r.SourceRegister()
		if !ok {
			return badAt(r.File, r.SourceLine, "doc.source", "invalid source %q, expected game, a register number or mod-id:number", r.Source)
		}
		if owner == r.Mod {
			if requires != nil {
				continue
			}
			if id == r.ID {
				return badAt(r.File, r.SourceLine, "doc.self", "register %d names itself as source", id)
			}
		} else if requires == nil {
			continue
		}
		refusal := func(key, message string, args ...any) error {
			if owner == r.Mod {
				return badAt(r.File, r.SourceLine, key, message, args...)
			}
			return refuseSource(Source{Mod: r.Mod, File: r.File, Line: r.SourceLine}, key, message, args...)
		}
		if owner != r.Mod && !requires.After(r.Mod, owner) {
			return refusal("doc.requires", "mod %q does not require source mod %q", r.Mod, owner)
		}
		target, found := d.Register(owner, id)
		if !found {
			return refusal("doc.absent", "source register %q is not declared", r.Source)
		}
		if target.Source != "" {
			return refusal("doc.chain", "source register %q is itself a copy", r.Source)
		}
	}
	return nil
}
