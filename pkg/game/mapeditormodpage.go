package game

import (
	"errors"
	"fmt"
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
	if err := x.modWritable(); err != nil {
		return err
	}
	if msg := x.modContextRefusal(); msg != "" {
		return errors.New(msg)
	}
	return nil
}

// modPageEdit is the opening of one edit of a mod window page. The workspace
// is prepared; unless key is one of free, which write nothing, the gate holds
// and an asset key imports its file; then edit gets the trimmed value.
func (s *mapInspectionEdits) modPageEdit(key, value string, edit func(key, value string) (*ui.InspectionDocument, error), free ...string) (*ui.InspectionDocument, error) {
	if err := s.prepareWorkspace(); err != nil {
		return nil, err
	}
	if !slices.Contains(free, key) {
		if err := s.modPageGate(); err != nil {
			return nil, err
		}
		if isModAssetKey(key) {
			d, _, err := s.setModAsset(key, value)
			return d, err
		}
	}
	return edit(key, strings.TrimSpace(value))
}

// modGone is a page's missing-row error in its word; args fill the word.
func (x *MapInspector) modGone(word string, args ...any) error {
	if len(args) == 0 {
		return errors.New(x.word(word))
	}
	return fmt.Errorf(x.word(word), args...)
}

// modRowKey splits a row key "<kind>.<index>.<field>" as the page read of
// the MCP server does (ui.ModRowKey).
func modRowKey(key string) (kind string, i int, field string, ok bool) {
	return ui.ModRowKey(key)
}

// pageRows is the host's part of a page of rows of the mod window, whose
// scope, row help and add fields are its row of ui's page table
// (ui.ModRowPageOf): its kinds of row in the page's order, the page's own
// edit of one key in a draft step (nil: a page not written whole), its held
// files and text lookup, which give its row keys, the page with every row
// shown where it shows one chosen row (nil: the page as it shows), whether
// a value goes untrimmed, as the page's field route gives it, and its save
// gate (modRowsGate): the save word, which names the file and then the
// reason, and the check of its records (nil: none).
type pageRows struct {
	kinds  []pageKind
	draft  func(s *mapInspectionEdits, k kindFiles, key, value string) error
	files  func(d *editorModDocument) []string
	text   func(s *mapInspectionEdits) rowText
	every  func(s *mapInspectionEdits) []ui.InspectionField
	spaces bool
	save   string
	check  func(s *mapInspectionEdits, held mod.Data) error
}

// pageKind is one kind of row of a page: its name, the ids of the rows the
// page shows of the held records, and whether an id is the row's place in
// its file, which a removal below it moves down one.
type pageKind struct {
	name   string
	ids    func(s *mapInspectionEdits, d mod.Data) []string
	placed bool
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
// page's order.
func (p *pageRows) rowKeys(s *mapInspectionEdits, w *editorWorkspaceState) ([]string, error) {
	var text rowText
	if p.text != nil {
		text = p.text(s)
	}
	d, err := s.heldRows(w.Project, text, p.files(w.Project)...)
	if err != nil {
		return nil, err
	}
	var keys []string
	for _, k := range p.kinds {
		for _, id := range k.ids(s, d) {
			keys = append(keys, k.name+"."+id)
		}
	}
	return keys, nil
}

// placed reports whether row key names its row by its place.
func (p *pageRows) placed(key string) bool {
	kind, _, _ := strings.Cut(key, ".")
	return slices.ContainsFunc(p.kinds, func(k pageKind) bool { return k.name == kind && k.placed })
}

// follow moves the keys of the rows a write names over one edit of row
// keys[at], the page's rows being before and after it: a row the edit took
// off the page goes to "", and on a kind of rows by place the rows above it
// move down one. It reports the removal; ok is false, and no key moves,
// when the edit changed the rows of a kind a key names any other way.
func (p *pageRows) follow(before, after, keys []string, at int) (removed, ok bool) {
	r := keys[at]
	kind, id, _ := strings.Cut(r, ".")
	of := func(list []string, kind string) []string {
		return slices.DeleteFunc(slices.Clone(list), func(k string) bool { return !strings.HasPrefix(k, kind+".") })
	}
	if p.placed(r) {
		removed = len(of(after, kind)) == len(of(before, kind))-1
	} else {
		removed = !slices.Contains(after, r)
	}
	gone, _ := strconv.Atoi(id)
	move := func(key string) string {
		k, n, _ := strings.Cut(key, ".")
		place, err := strconv.Atoi(n)
		switch {
		case !removed:
		case key == r:
			return ""
		case k == kind && p.placed(r) && err == nil && place > gone:
			return k + "." + strconv.Itoa(place-1)
		}
		return key
	}
	var expected []string
	for _, key := range before {
		if m := move(key); m != "" {
			expected = append(expected, m)
		}
	}
	for _, key := range keys {
		if k, _, _ := strings.Cut(key, "."); key != "" && !slices.Equal(of(expected, k), of(after, k)) {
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
// and its kinds of row.
func (s *mapInspectionEdits) ModPageFields(scope string) ([]ui.InspectionField, []string) {
	r, ok := pageScope(scope)
	if !ok || r.rows == nil || r.rows.draft == nil {
		return s.WorkspaceFields(scope), nil
	}
	var kinds []string
	for _, k := range r.rows.kinds {
		kinds = append(kinds, k.name)
	}
	if r.rows.every != nil && s.row().offersScope(scope) {
		return r.rows.every(s), kinds
	}
	return s.WorkspaceFields(scope), kinds
}

// WriteModPage writes rows of the page of scope as one draft step through
// the page's own edit: each new row by its add field, then each row from the
// last of the page up, its fields in order and then its removal, so a
// removal never moves a row still to be written. It answers each row's key
// after the write, "" for a row removed. An edit that moves the rows of a
// kind the write names otherwise is refused; any refusal leaves the mod as
// it was.
func (s *mapInspectionEdits) WriteModPage(scope string, rows []ui.ModPageRow) (_ []string, _ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	r, ok := pageScope(scope)
	page, listed := ui.ModRowPageOf(scope)
	if !ok || !listed || r.rows == nil || r.rows.draft == nil || !s.row().offersScope(scope) {
		return nil, nil, fmt.Errorf(s.inspector.word("editor.pagerows.err.nopage"), scope)
	}
	var adds []string
	for _, a := range page.Adds {
		adds = append(adds, a.Key)
	}
	if err := s.prepareWorkspace(); err != nil {
		return nil, nil, err
	}
	if err := s.modPageGate(); err != nil {
		return nil, nil, err
	}
	p, x := r.rows, s.inspector
	keys := make([]string, len(rows))
	d, err := s.editKind(func(k kindFiles) error {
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
				return fmt.Errorf(x.word("editor.pagerows.err.norow"), scope, row.Key)
			}
			keys[i] = row.Key
		}
		for i, row := range rows {
			if row.Add == "" {
				continue
			}
			if !slices.Contains(adds, row.Add) {
				return fmt.Errorf(x.word("editor.pagerows.err.noadd"), row.Add, scope, strings.Join(adds, ", "))
			}
			if err := p.draft(t, k, row.Add, value(row.Value)); err != nil {
				return err
			}
			after, err := p.rowKeys(t, k.w)
			added := slices.DeleteFunc(slices.Clone(after), func(key string) bool { return slices.Contains(shown, key) })
			if err != nil || len(added) != 1 || len(after) != len(shown)+1 {
				return errors.Join(fmt.Errorf(x.word("editor.pagerows.err.noneadded"), row.Add, row.Value), err)
			}
			keys[i], shown = added[0], after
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
				edits = append(edits, ui.ModField{Key: "remove"})
			}
			for e, f := range edits {
				key := keys[i]
				if err := p.draft(t, k, key+"."+f.Key, value(f.Value)); err != nil {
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
					return fmt.Errorf(x.word("editor.pagerows.err.moved"), f.Key, f.Value, key)
				case removed && e < len(edits)-1:
					return fmt.Errorf(x.word("editor.pagerows.err.dropped"), f.Key, f.Value, row.Key)
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return keys, d, nil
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
	var text rowText
	if p.text != nil {
		text = p.text(s)
	}
	held, err := s.heldRows(d, text, rels...)
	if err != nil {
		return fmt.Errorf(s.inspector.word(p.save), strings.Join(rels, ", "), err)
	}
	if p.check == nil {
		return nil
	}
	return p.check(s, held)
}
