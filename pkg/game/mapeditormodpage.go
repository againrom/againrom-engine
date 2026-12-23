package game

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// modPageGate is the gate of every edit a mod window page writes: the mod is
// writable and no read-only refusal of its records holds.
func (s *mapInspectionEdits) modPageGate() error {
	x := s.inspector
	if err := s.modWritable(); err != nil {
		return err
	}
	if msg := x.modContextRefusal(); msg != "" {
		return errors.New(msg)
	}
	return nil
}

// pageView is what a mod page's fields are built from: the project, the
// records of the page's held files in it, and whether every row is shown
// where the page shows one chosen row.
type pageView struct {
	mod.Data
	project *editorModDocument
	every   bool
}

// read is the records of the held files rels name in the project d, a text
// they cite looked up as p does.
func (p *pageRows) read(s *mapInspectionEdits, d *editorModDocument, rels ...string) (mod.Data, error) {
	var text rowText
	if p.text != nil {
		text = p.text(s)
	}
	return s.heldRows(d, text, rels...)
}

// modPageFields is the page p of the mod window, every as pageView has it:
// none while the page is closed, else its fields, and after them the one
// line of what could not be read.
func (s *mapInspectionEdits) modPageFields(p *pageRows, every bool) []ui.InspectionField {
	if !s.modPageHolds() {
		return nil
	}
	view, err := pageView{every: every}, error(nil)
	if view.project, err = s.projectOrOpen(); err == nil {
		if rels := p.files(view.project); len(rels) > 0 {
			view.Data, err = p.read(s, view.project, rels...)
		}
	}
	var out []ui.InspectionField
	if err == nil {
		out, err = p.page(s, view)
	}
	if err != nil {
		out = append(out, s.inspector.pageLine(ui.NoteWarning, "error", "", err.Error()))
	}
	return out
}

// modPageEdit is one edit of the page p of the mod window. The workspace is
// prepared; unless key is one of p's free keys, which write nothing, the
// gate holds and an asset key imports its file; then the page's edit gets
// the value, trimmed unless p keeps spaces, or its draft step does.
func (s *mapInspectionEdits) modPageEdit(p *pageRows, key, value string) (*ui.InspectionDocument, error) {
	if err := s.prepareWorkspace(); err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(p.free, func(k string) bool { return k == key || strings.HasSuffix(k, ".") && strings.HasPrefix(key, k) }) {
		if err := s.modPageGate(); err != nil {
			return nil, err
		}
		if isModAssetKey(key) {
			d, _, err := s.setModAsset(key, value)
			return d, err
		}
	}
	if !p.spaces {
		value = strings.TrimSpace(value)
	}
	if p.edit != nil {
		return p.edit(s, key, value)
	}
	return s.editKind(func(k kindFiles) error { return p.draft(s, k, key, value) })
}

// modRowKey splits a row key "<kind>.<index>.<field>" as the page read of
// the MCP server does (ui.ModRowKey).
func modRowKey(key string) (kind string, i int, field string, ok bool) {
	return ui.ModRowKey(key)
}

// modRowIDs splits a row key whose id is a name or several dotted numbers,
// "<kind>.<id>.<field>", as modRowKey does (ui.ModRowIDs).
func modRowIDs(key string, parts int) (kind, id, field string, ok bool) {
	return ui.ModRowIDs(key, parts)
}

// pageRows is the host's part of a page of rows of the mod window, whose
// scope, row help and add fields are its row of ui's page table
// (ui.ModRowPageOf): its kinds of row in the page's order, its fields, the
// page's own edit of one key in a draft step, the edit of a field pressed
// on the page (nil: the draft step alone) with the keys that write nothing
// (one ending in a dot stands for every key it heads),
// its held files and text lookup, whether a value goes untrimmed, and its
// save gate (modRowsGate): the save word, which names the file and then the
// reason, and the check of its records (nil: none).
type pageRows struct {
	kinds  []pageKind
	draft  func(s *mapInspectionEdits, k kindFiles, key, value string) error
	page   func(s *mapInspectionEdits, held pageView) ([]ui.InspectionField, error)
	edit   func(s *mapInspectionEdits, key, value string) (*ui.InspectionDocument, error)
	free   []string
	files  func(d *editorModDocument) []string
	text   func(s *mapInspectionEdits) rowText
	spaces bool
	save   string
	check  func(s *mapInspectionEdits, held mod.Data) error
}

// pageKind is one kind of row of a page: its name, the ids of the rows the
// page shows of the held records, and whether an id is the row's place in
// its file, which a removal below it moves down one. The shape of its keys
// (ui.ModRowKind) is the parts of its id (one when 0), the kind of row its
// key goes on from (in: each id then starts with that row's id) and the
// kind of row it stands under by its id's first part (of), or the fields
// its keys end in, its id running to them (fields); remove is the field its
// row's removal presses ("" for remove).
type pageKind struct {
	name   string
	ids    func(s *mapInspectionEdits, d mod.Data) []string
	placed bool
	in, of string
	parts  int
	fields []string
	remove string
}

// placedKind is a kind of row whose count rows all show, by place.
func placedKind(name string, count func(d mod.Data) int) pageKind {
	return pageKind{name: name, placed: true, ids: func(_ *mapInspectionEdits, d mod.Data) []string {
		ids := make([]string, count(d))
		for i := range ids {
			ids[i] = strconv.Itoa(i)
		}
		return ids
	}}
}

// heldFiles is a page's held files, whatever the project holds.
func heldFiles(rels ...string) func(*editorModDocument) []string {
	return func(*editorModDocument) []string { return rels }
}

// rowKeys is the key "<kind>.<id>" of every row of p in the draft w, in the
// page's order, each row going on from another after that row.
func (p *pageRows) rowKeys(s *mapInspectionEdits, w *editorWorkspaceState) ([]string, error) {
	d, err := p.read(s, w.Project, p.files(w.Project)...)
	if err != nil {
		return nil, err
	}
	ids := make([][]string, len(p.kinds))
	for i, k := range p.kinds {
		ids[i] = k.ids(s, d)
	}
	var keys []string
	var walk func(in, row, parent string)
	walk = func(in, row, parent string) {
		for i, k := range p.kinds {
			if k.in != in {
				continue
			}
			for _, id := range ids[i] {
				if in != "" {
					var ok bool
					if id, ok = strings.CutPrefix(id, parent+"."); !ok {
						continue
					}
				}
				key := row + k.name + "." + id
				keys = append(keys, key)
				walk(k.name, key+".", strings.TrimPrefix(parent+"."+id, "."))
			}
		}
	}
	walk("", "", "")
	return keys, nil
}

// shape is the shape of the keys of p's rows (ui.ModRowOf).
func (p *pageRows) shape() []ui.ModRowKind {
	var out []ui.ModRowKind
	for _, k := range p.kinds {
		out = append(out, ui.ModRowKind{Name: k.name, In: k.in, Of: k.of, Parts: k.parts, Fields: k.fields})
	}
	return out
}

// row is row key split by p's kinds, and its kind.
func (p *pageRows) row(key string) (ui.ModRowAt, pageKind) {
	at, _ := ui.ModRowOf(key, p.shape())
	i := slices.IndexFunc(p.kinds, func(k pageKind) bool { return k.name == at.Kind })
	if i < 0 || at.Field != "" {
		return ui.ModRowAt{}, pageKind{}
	}
	return at, p.kinds[i]
}

// adds reports whether add is an add field of page: a field of the page,
// or an add field of a kind of row after the key of a row of that kind the
// page shows.
func (p *pageRows) adds(page ui.ModRowPage, add string, shown []string) bool {
	at, _ := ui.ModRowOf(add, p.shape())
	return slices.ContainsFunc(page.Adds, func(a ui.ModRowAdd) bool {
		if a.In == "" {
			return a.Key == add
		}
		return at.Kind == a.In && at.Field == a.Key && slices.Contains(shown, at.Row)
	})
}

// removeKey is the field the removal of row key presses.
func (p *pageRows) removeKey(key string) string {
	if _, k := p.row(key); k.remove != "" {
		return k.remove
	}
	return "remove"
}

// follow moves the keys of the rows a write names over one edit of row
// keys[at], the page's rows being before and after it: a row the edit took
// off the page goes to "", with the rows under it, and on a kind of rows by
// place the rows above it move down one; a row the edit gave a new id (the
// one new row of its family) takes that key. It reports the removal; ok is
// false, and no key moves, when the edit changed the rows of a family a key
// names any other way.
func (p *pageRows) follow(before, after, keys []string, at int) (removed, ok bool) {
	r := keys[at]
	row, kind := p.row(r)
	family := func(list []string, family string) []string {
		out := slices.DeleteFunc(slices.Clone(list), func(k string) bool { a, _ := p.row(k); return a.Family != family })
		slices.Sort(out)
		return out
	}
	was, now := family(before, row.Family), family(after, row.Family)
	renamed := ""
	if kind.placed {
		removed = len(now) == len(was)-1
	} else {
		removed = !slices.Contains(after, r)
		if added := slices.DeleteFunc(slices.Clone(now), func(k string) bool { return slices.Contains(was, k) }); len(added) == 1 {
			removed, renamed = false, added[0]
		}
	}
	gone, _ := strconv.Atoi(row.ID)
	move := func(key string) string {
		rest, under := strings.CutPrefix(key, r+".")
		switch {
		case key != r && !under:
		case removed:
			return ""
		case renamed != "" && key == r:
			return renamed
		case renamed != "":
			return renamed + "." + rest
		}
		tail, ok := strings.CutPrefix(key, row.Family)
		if !removed || !kind.placed || !ok {
			return key
		}
		n, more, deeper := strings.Cut(tail, ".")
		place, err := strconv.Atoi(n)
		if err != nil || place <= gone {
			return key
		}
		if key = row.Family + strconv.Itoa(place-1); deeper {
			key += "." + more
		}
		return key
	}
	var expected []string
	for _, key := range before {
		if m := move(key); m != "" {
			expected = append(expected, m)
		}
	}
	if renamed != "" && slices.Contains(after, r) {
		expected = append(expected, r)
	}
	for _, key := range keys {
		if key == "" {
			continue
		}
		a, _ := p.row(key)
		if m := move(key); m != "" {
			a, _ = p.row(m)
		}
		if !slices.Equal(family(expected, a.Family), family(after, a.Family)) {
			return removed, false
		}
	}
	for j := range keys {
		keys[j] = move(keys[j])
	}
	return removed, true
}

// ModPageFields is the page of scope as the MCP page read gives it: the
// page's fields, with every row shown where the page shows one chosen row,
// and its kinds of row; no field where the window does not offer scope,
// never the page as it shows in place of every row.
func (s *mapInspectionEdits) ModPageFields(scope string) ([]ui.InspectionField, []ui.ModRowKind) {
	r, ok := pageScope(scope)
	if !ok || r.rows == nil {
		return s.WorkspaceFields(scope), nil
	}
	if !s.row().offersScope(scope) {
		return nil, r.rows.shape()
	}
	return s.modPageFields(r.rows, true), r.rows.shape()
}

// WriteModPage writes rows of the page of scope as one draft step through
// the page's own edit: each new row by its add field, then each row from the
// last up, its fields in order and then its removal. It answers each row's
// key after the write, "" for a row removed. An edit that moves other rows
// of a kind the write names is refused; a refusal leaves the mod as it was.
// A picture over a held file asks and writes nothing unless replace. A
// row's picks give choices at their edit (pickedChoice).
func (s *mapInspectionEdits) WriteModPage(scope string, rows []ui.ModPageRow, replace bool) (_ []string, _ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	r, ok := pageScope(scope)
	page, listed := ui.ModRowPageOf(scope)
	if !ok || !listed || r.rows == nil || !s.row().offersScope(scope) {
		return nil, nil, wordErr("editor.pagerows.err.nopage", scope)
	}
	var adds []string
	for _, a := range page.Adds {
		adds = append(adds, a.Name())
	}
	if err := s.prepareWorkspace(); err != nil {
		return nil, nil, err
	}
	if err := s.modPageGate(); err != nil {
		return nil, nil, err
	}
	p := r.rows
	keys := make([]string, len(rows))
	d, err := s.editKindReplacing(func(k kindFiles) error {
		t := s.editsOver(k.w)
		k.s = t
		value := func(v string) string {
			if p.spaces {
				return v
			}
			return strings.TrimSpace(v)
		}
		shown, err := p.rowKeys(t, k.w)
		if err != nil {
			return err
		}
		for i, row := range rows {
			if row.Add != "" {
				continue
			}
			if !slices.Contains(shown, row.Key) {
				return wordErr("editor.pagerows.err.norow", scope, row.Key)
			}
			keys[i] = row.Key
		}
		for i, row := range rows {
			if row.Add == "" {
				continue
			}
			if !p.adds(page, row.Add, shown) {
				return wordErr("editor.pagerows.err.noadd", row.Add, scope, strings.Join(adds, ", "))
			}
			v, err := t.pickedChoice(scope, row, "", row.Add, row.Value, keys)
			if err != nil {
				return err
			}
			if err := p.draft(t, k, row.Add, value(v)); err != nil {
				return err
			}
			after, err := p.rowKeys(t, k.w)
			added := slices.DeleteFunc(slices.Clone(after), func(key string) bool { return slices.Contains(shown, key) })
			top := slices.DeleteFunc(slices.Clone(added), func(key string) bool {
				return slices.ContainsFunc(added, func(o string) bool { return strings.HasPrefix(key, o+".") })
			})
			if err != nil || len(top) != 1 || len(after) != len(shown)+len(added) {
				return errors.Join(wordErr("editor.pagerows.err.noneadded", row.Add, row.Value), err)
			}
			keys[i], shown = top[0], after
		}
		at := make([]int, len(rows))
		order := make([]int, len(rows))
		for i := range order {
			order[i], at[i] = i, slices.Index(shown, keys[i])
		}
		slices.SortStableFunc(order, func(a, b int) int { return at[b] - at[a] })
		for _, i := range order {
			row := rows[i]
			edits := slices.Clone(row.Fields)
			if row.Remove {
				edits = append(edits, ui.ModField{Key: p.removeKey(keys[i])})
			}
			for e, f := range edits {
				key := keys[i]
				v, err := t.pickedChoice(scope, row, f.Key, key+"."+f.Key, f.Value, keys)
				if err != nil {
					return err
				}
				if err := p.draft(t, k, key+"."+f.Key, value(v)); err != nil {
					return err
				}
				after, err := p.rowKeys(t, k.w)
				if err != nil {
					return err
				}
				removed, ok := p.follow(shown, after, keys, i)
				shown = after
				switch {
				case !ok:
					return wordErr("editor.pagerows.err.moved", f.Key, f.Value, key)
				case removed && e < len(edits)-1:
					return wordErr("editor.pagerows.err.dropped", f.Key, f.Value, row.Key)
				}
			}
		}
		return nil
	}, replace)
	if err != nil {
		return nil, nil, err
	}
	return keys, d, nil
}

// pickedChoice is the value of field (key on the page of scope) of a row of
// a write: the given value, or the choice row's pick names (ui.ModPick) on
// the page as the draft these edits hold has it, the write's rows by keys.
func (s *mapInspectionEdits) pickedChoice(scope string, row ui.ModPageRow, field, key, value string, keys []string) (string, error) {
	i := slices.IndexFunc(row.Picks, func(p ui.ModPick) bool { return p.Field == field })
	if i < 0 {
		return value, nil
	}
	p := row.Picks[i]
	if p.Of > 0 && p.Of <= len(keys) {
		p.Row = keys[p.Of-1]
	}
	fields, _ := s.ModPageFields(scope)
	if f := slices.IndexFunc(fields, func(f ui.InspectionField) bool { return f.Key == key }); f >= 0 {
		for _, c := range fields[f].Choices {
			if fields[f].ChoiceRows[c.Value] == p.Row && (p.Row != "" || c.Label == p.Label) {
				return strconv.FormatInt(c.Value, 10), nil
			}
		}
	}
	return "", wordErr("editor.pagerows.err.nochoice", key, cmp.Or(p.Row, p.Label))
}

// modRowsGate refuses a save while a held file of page p the project holds
// is one the game cannot read, or p's check refuses its records; a page of
// no save word has no gate.
func (s *mapInspectionEdits) modRowsGate(p pageRows) error {
	d := s.workspace.Project
	if d == nil || p.save == "" {
		return nil
	}
	var rels []string
	for _, rel := range p.files(d) {
		if _, ok := d.Files[rel]; ok {
			rels = append(rels, rel)
		}
	}
	if len(rels) == 0 {
		return nil
	}
	held, err := p.read(s, d, rels...)
	if err != nil {
		return wordErr(p.save, strings.Join(rels, ", "), err)
	}
	if p.check == nil {
		return nil
	}
	return p.check(s, held)
}
