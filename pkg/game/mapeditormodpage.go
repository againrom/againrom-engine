package game

import (
	"errors"
	"fmt"
	"slices"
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

// pageRows is a page of rows of one kind written whole (WriteModPage): the
// kind of its row keys, its add fields, the page's own edit of one key in a
// draft step, its held file and text lookup, which give its row count, and
// whether a value goes untrimmed, as the page's field route gives it.
type pageRows struct {
	kind   string
	adds   []string
	draft  func(s *mapInspectionEdits, k kindFiles, key, value string) error
	rel    string
	text   func(s *mapInspectionEdits) rowText
	count  func(d mod.Data) int
	spaces bool
}

// rowCount is the number of rows of p in the draft w.
func (p *pageRows) rowCount(s *mapInspectionEdits, w *editorWorkspaceState) (int, error) {
	var text rowText
	if p.text != nil {
		text = p.text(s)
	}
	d, err := s.heldRows(w.Project, text, p.rel)
	if err != nil {
		return 0, err
	}
	return p.count(d), nil
}

// WriteModPage writes rows of the page of scope as one draft step through
// the page's own edit: each new row by its add field, then each row from the
// last up, its fields in order and then its removal, so a removal never
// moves a row still to be written. It answers each row's key after the
// write, "" for a row removed. Any refusal leaves the mod as it was.
func (s *mapInspectionEdits) WriteModPage(scope string, rows []ui.ModPageRow) (_ []string, _ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	r, ok := pageScope(scope)
	if !ok || r.rows == nil || !s.row().offersScope(scope) {
		return nil, nil, fmt.Errorf(s.inspector.word("editor.pagerows.err.nopage"), scope)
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
		n, err := p.rowCount(t, k.w)
		if err != nil {
			return err
		}
		at := make([]int, len(rows))
		for i, row := range rows {
			if row.Add != "" {
				continue
			}
			kind, j, field, ok := modRowKey(row.Key + ".")
			if !ok || kind != p.kind || field != "" || j >= n {
				return fmt.Errorf(x.word("editor.pagerows.err.norow"), scope, row.Key)
			}
			at[i] = j
		}
		next := n
		for i, row := range rows {
			if row.Add == "" {
				continue
			}
			if !slices.Contains(p.adds, row.Add) {
				return fmt.Errorf(x.word("editor.pagerows.err.noadd"), row.Add, scope, strings.Join(p.adds, ", "))
			}
			if err := p.draft(t, k, row.Add, value(row.Value)); err != nil {
				return err
			}
			if m, err := p.rowCount(t, k.w); err != nil || m != next+1 {
				return errors.Join(fmt.Errorf(x.word("editor.pagerows.err.noneadded"), row.Add, row.Value), err)
			}
			at[i], next = next, next+1
		}
		order := make([]int, len(rows))
		for i := range order {
			order[i] = i
		}
		slices.SortStableFunc(order, func(a, b int) int { return at[b] - at[a] })
		removed := map[int]bool{}
		for _, i := range order {
			row := rows[i]
			edits := slices.Clone(row.Fields)
			if row.Remove {
				edits = append(edits, ui.ModField{Key: "remove"})
			}
			for e, f := range edits {
				before, err := p.rowCount(t, k.w)
				if err != nil {
					return err
				}
				if err := p.draft(t, k, fmt.Sprintf("%s.%d.%s", p.kind, at[i], f.Key), value(f.Value)); err != nil {
					return err
				}
				if after, err := p.rowCount(t, k.w); err != nil || after < before {
					if err == nil && e < len(edits)-1 {
						err = fmt.Errorf(x.word("editor.pagerows.err.dropped"), f.Key, f.Value, row.Key)
					}
					if err != nil {
						return err
					}
					removed[at[i]] = true
				}
			}
		}
		for i := range rows {
			if removed[at[i]] {
				continue
			}
			below := 0
			for j := range removed {
				if j < at[i] {
					below++
				}
			}
			keys[i] = fmt.Sprintf("%s.%d", p.kind, at[i]-below)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return keys, d, nil
}

// modRowsPage is the save gate of the held rows of a mod window page.
type modRowsPage struct {
	save  string                              // the page's save word: names the file, then the reason
	rel   string                              // the held file
	text  func(s *mapInspectionEdits) rowText // nil: no text lookup
	check func(s *mapInspectionEdits, held mod.Data) error
}

// modRowsGate refuses a save while the page's held file is one the game
// cannot read, or check refuses its records.
func (s *mapInspectionEdits) modRowsGate(p modRowsPage) error {
	d := s.workspace.Project
	if d == nil {
		return nil
	}
	if _, ok := d.Files[p.rel]; !ok {
		return nil
	}
	var text rowText
	if p.text != nil {
		text = p.text(s)
	}
	held, err := s.heldRows(d, text, p.rel)
	if err != nil {
		return fmt.Errorf(s.inspector.word(p.save), p.rel, err)
	}
	if p.check == nil {
		return nil
	}
	return p.check(s, held)
}
