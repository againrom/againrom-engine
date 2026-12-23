package mod

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// RowHead is what a row of a row kind carries beside the values of its keys:
// where it stands, the mod's folder or RES file, whether it switches the
// record off, and the keys it sets.
type RowHead struct {
	Mod, File string
	Line      int
	Dir       string
	Off       bool
	Fields    []PatchField
}

// sets reports that the row sets the key name.
func (h RowHead) sets(name string) bool {
	return slices.ContainsFunc(h.Fields, func(f PatchField) bool { return f.Name == name })
}

// fieldLine is the line of the key name; the row's own line when it sets none.
func (h RowHead) fieldLine(name string) int {
	if i := slices.IndexFunc(h.Fields, func(f PatchField) bool { return f.Name == name }); i >= 0 {
		return h.Fields[i].Line
	}
	return h.Line
}

// Errorf is a refusal of the row's field, naming the mod and its file.
func (h RowHead) Errorf(field, format string, args ...any) error {
	return Source{Mod: h.Mod, File: h.File, Line: h.fieldLine(field)}.Errorf(format, args...)
}

// SetField marks name as a key the row sets, so the writer writes it.
func (h *RowHead) SetField(name string) {
	if !h.sets(name) {
		h.Fields = append(slices.Clone(h.Fields), PatchField{Name: name, Line: h.Line})
	}
}

// rowKind is one kind of mod data whose file holds one sort of table, a row
// that names a record by its first field and sets others. fields stand in the
// order a new row writes them. A kind is one value of it.
type rowKind[K comparable, T any] struct {
	table  string
	id     func(T) K
	head   func(*T) *RowHead
	rows   func(*Data) *[]T
	fields []kindField[T]
	// record judges a merged record at the line of its field.
	record func(r *T) error
}

// kindField is one key of a row kind. write answers "" for a value that writes
// no pair. load, when set, reads the files the value names.
type kindField[T any] struct {
	name  string
	read  func(v rowValue, r *T) error
	write func(r T) (string, error)
	lay   func(r *T, from T)
	load  func(r *T, f rowFiles) error
}

// rowValue is one pair of the row its file states.
type rowValue struct {
	file string
	row  tomlTable
	tomlPair
}

// beside reports that the value's row holds the key name too.
func (v rowValue) beside(name string) bool {
	return slices.ContainsFunc(v.row.pairs, func(p tomlPair) bool { return p.key == name })
}

func (v rowValue) bad(id, format string, args ...any) error {
	return badAt(v.file, v.line, id, format, args...)
}

func (v rowValue) text() (string, error) {
	if v.val.kind != tomlString || v.val.str == "" {
		return "", v.bad("dlg.mustbeanon", "%s must be a non-empty string", v.key)
	}
	return v.val.str, nil
}

func (v rowValue) whole(lo, hi int64) (int64, error) {
	if v.val.kind != tomlInt {
		return 0, v.bad("mustint", "%s must be an integer, not %s", v.key, v.val.kind)
	}
	if v.val.num < lo || v.val.num > hi {
		return 0, v.bad("range", "%s is %d; use %d to %d", v.key, v.val.num, lo, hi)
	}
	return v.val.num, nil
}

// int32s is the integers of a list, each refused outside 32 bits; ok is false
// for a value of any other sort.
func (v rowValue) int32s() (list []int32, ok bool, err error) {
	if v.val.kind != tomlArray || slices.ContainsFunc(v.val.list, func(e tomlValue) bool { return e.kind != tomlInt }) {
		return nil, false, nil
	}
	list = make([]int32, len(v.val.list))
	for i, e := range v.val.list {
		v.val = e
		n, err := v.whole(math.MinInt32, math.MaxInt32)
		if err != nil {
			return nil, true, err
		}
		list[i] = int32(n)
	}
	return list, true, nil
}

func (v rowValue) flag() (bool, error) {
	if v.val.kind != tomlBool {
		return false, v.bad("mustbool", "%s must be true or false, not %s", v.key, v.val.kind)
	}
	return v.val.flag, nil
}

// rowFiles reads the files the field at line of a row in file names, from the
// mod at dir; a file pending holds is taken from there, for one not written yet.
type rowFiles struct {
	dir, file, field string
	line             int
	pending          func(rel string) ([]byte, bool)
}

func (f rowFiles) read(ref Reference, name string) ([]byte, error) {
	return readPicture(ref, f.dir, f.field, name, f.pending, pictureFailAt(f.file, f.line))
}

// textField is a key that holds a string, not empty.
func textField[T any](name string, at func(*T) *string) kindField[T] {
	return kindField[T]{name: name,
		read: func(v rowValue, r *T) (err error) { *at(r), err = v.text(); return err },
		write: func(r T) (string, error) {
			if *at(&r) == "" {
				return "", nil
			}
			return writeString(*at(&r))
		},
		lay: func(r *T, from T) { *at(r) = *at(&from) }}
}

// keyField is the key that names a row by a word.
func keyField[T any](at func(*T) *string) kindField[T] {
	f := textField("key", at)
	f.read = func(v rowValue, r *T) (err error) {
		if *at(r), err = v.text(); err == nil && !itemKeyPattern.MatchString(*at(r)) {
			err = v.bad("badkey", "key %q must be 1 to 32 of a-z, 0-9 and '_', starting with a letter", *at(r))
		}
		return err
	}
	return f
}

// fileField is a key that names a file of the mod, held whole in bytes.
func fileField[T any](name string, ref Reference, at func(*T) (path *string, bytes *[]byte)) kindField[T] {
	f := textField(name, func(r *T) *string { p, _ := at(r); return p })
	f.lay = func(r *T, from T) {
		p, b := at(r)
		p2, b2 := at(&from)
		*p, *b = *p2, *b2
	}
	f.load = func(r *T, files rowFiles) (err error) {
		if p, b := at(r); *p != "" {
			*b, err = files.read(ref, *p)
		}
		return err
	}
	return f
}

// wholeField is a key that holds an integer from lo to hi.
func wholeField[T any, N ~int | ~int32](name string, lo, hi int64, at func(*T) *N) kindField[T] {
	return kindField[T]{name: name,
		read:  func(v rowValue, r *T) error { n, err := v.whole(lo, hi); *at(r) = N(n); return err },
		write: func(r T) (string, error) { return strconv.Itoa(int(*at(&r))), nil },
		lay:   func(r *T, from T) { *at(r) = *at(&from) }}
}

// flagField is a key that holds true or false.
func flagField[T any](name string, at func(*T) *bool) kindField[T] {
	return kindField[T]{name: name,
		read:  func(v rowValue, r *T) (err error) { *at(r), err = v.flag(); return err },
		write: func(r T) (string, error) { return strconv.FormatBool(*at(&r)), nil },
		lay:   func(r *T, from T) { *at(r) = *at(&from) }}
}

func (k rowKind[K, T]) field(name string) (kindField[T], bool) {
	i := slices.IndexFunc(k.fields, func(f kindField[T]) bool { return f.name == name })
	if i < 0 {
		return kindField[T]{}, false
	}
	return k.fields[i], true
}

// parse reads the kind's file of the mod id. A refusal names the file and the
// line.
func (k rowKind[K, T]) parse(id, file string, data []byte) ([]T, error) {
	tables, err := rowTables(file, data, "[["+k.table+"]]")
	if err != nil {
		return nil, err
	}
	key := k.fields[0].name
	var out []T
	seen := map[K]bool{}
	for _, t := range tables {
		var r T
		h := k.head(&r)
		*h = RowHead{Mod: id, File: file, Line: t.line}
		named := false
		for _, p := range t.pairs {
			f, ok := k.field(p.key)
			if !ok {
				var keys []string
				for _, f := range k.fields {
					keys = append(keys, f.name)
				}
				return nil, badAt(file, p.line, "unknownkeys", "unknown key %q in [[%s]] (keys: %s)", p.key, k.table, strings.Join(keys, ", "))
			}
			if err := f.read(rowValue{file, t, p}, &r); err != nil {
				return nil, err
			}
			if p.key == key {
				named = true
			} else {
				h.Fields = append(h.Fields, PatchField{Name: p.key, Line: p.line})
			}
		}
		if !named {
			return nil, badAt(file, t.line, "nofield", "[[%s]] has no %s", k.table, key)
		}
		if seen[k.id(r)] {
			return nil, badAt(file, t.line, "rowtwice", "%s %v stands twice in this file", k.table, quotedKey(k.id(r)))
		}
		seen[k.id(r)] = true
		out = append(out, r)
	}
	return out, nil
}

// quotedKey is a record's key as a refusal quotes it.
func quotedKey(key any) string {
	if s, ok := key.(string); ok {
		return fmt.Sprintf("%q", s)
	}
	return fmt.Sprint(key)
}

// load is parse with every file the rows name read, from the mod at dir or
// from pending. A missing one is refused at its line.
func (k rowKind[K, T]) load(id, dir, file string, data []byte, pending func(rel string) ([]byte, bool)) ([]T, error) {
	rows, err := k.parse(id, file, data)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		h := k.head(&rows[i])
		h.Dir = dir
		for _, f := range k.fields {
			if f.load == nil {
				continue
			}
			if err := f.load(&rows[i], rowFiles{dir: dir, file: file, field: f.name, line: h.fieldLine(f.name), pending: pending}); err != nil {
				return nil, err
			}
		}
	}
	return rows, nil
}

// ordinals is the place of each key among the distinct keys, in the order the
// mods and their rows state them, off rows included, so switching a row off
// leaves every other class its id and a map that places one keeps its meaning.
func (k rowKind[K, T]) ordinals(rows []T) map[K]int {
	ids := map[K]int{}
	for _, r := range rows {
		if _, ok := ids[k.id(r)]; !ok {
			ids[k.id(r)] = len(ids)
		}
	}
	return ids
}

// merge is the records of the set after the layer step over an empty layer 0,
// in the order of their ordinals, and the fields a later mod set over an
// earlier one.
func (k rowKind[K, T]) merge(rows []T, order Precedence) ([]T, []Override, error) {
	patches := make([]Patch[K, T], len(rows))
	for i, r := range rows {
		h := k.head(&r)
		patches[i] = Patch[K, T]{Source: Source{Mod: h.Mod, File: h.File, Line: h.Line}, Key: k.id(r), Fields: h.Fields, Off: h.Off,
			Apply: func(to *T) {
				t := k.head(to)
				t.Mod, t.File, t.Line, t.Dir = h.Mod, h.File, h.Line, h.Dir
				k.fields[0].lay(to, r)
				for _, p := range h.Fields {
					if f, ok := k.field(p.Name); ok {
						f.lay(to, r)
					}
				}
			}}
	}
	l, err := Merge(k.table, nil, k.id, patches, order, nil)
	if err != nil {
		return nil, nil, err
	}
	for i := range l.Records {
		if err := k.record(&l.Records[i]); err != nil {
			return nil, nil, err
		}
	}
	ids := k.ordinals(rows)
	slices.SortFunc(l.Records, func(a, b T) int { return ids[k.id(a)] - ids[k.id(b)] })
	return l.Records, l.Overrides, nil
}

// sourceRows is the rows as the row writer sees them: each named by its key
// and writing the keys it sets.
func (k rowKind[K, T]) sourceRows(list []T) ([]sourceRow, error) {
	return sourceRowsOf(list, nil, func(r T, p *rowPairs) sourceRow {
		for i, f := range k.fields {
			if i > 0 && !k.head(&r).sets(f.name) {
				continue
			}
			if v, err := f.write(r); v != "" || err != nil {
				p.value(f.name, v, err)
			}
		}
		return sourceRow{table: k.table, identity: fmt.Sprint(k.id(r))}
	})
}

// read and write are the kind's reader and writer in dataKinds.
func (k rowKind[K, T]) read(r DataReader, d *Data, rel string, src []byte) error {
	list, err := k.load(r.Mod, r.Dir, rel, src, r.Draft)
	if err != nil {
		return err
	}
	*k.rows(d) = append(*k.rows(d), list...)
	return nil
}

func (k rowKind[K, T]) write(rel string, source []byte, d Data) ([]byte, error) {
	return writeRowFile(source, *k.rows(&d), rowFile[[]T]{
		file:  rel,
		parse: func(b []byte) ([]T, error) { return k.parse("", rel, b) },
		rows:  k.sourceRows,
	})
}

// drop takes the kind's rows out of d.
func (k rowKind[K, T]) drop(d *Data, _ string) { *k.rows(d) = nil }

// summary is the check's line on the kind's rows.
func (k rowKind[K, T]) summary(d Data) string {
	if n := len(*k.rows(&d)); n > 0 {
		return fmt.Sprintf("%ss=%d", k.table, n)
	}
	return ""
}

// rowPairs builds the pairs of one row in order and keeps the first value
// that cannot be written.
type rowPairs struct {
	pairs []missionPair
	key   string
	err   error
}

// value adds a pair whose value is written already, or err.
func (p *rowPairs) value(key, value string, err error) {
	if err != nil && p.err == nil {
		p.key, p.err = key, err
	}
	p.pairs = append(p.pairs, missionPair{key, value})
}

func (p *rowPairs) raw(key, value string) { p.value(key, value, nil) }

func (p *rowPairs) number(key string, n int) { p.value(key, strconv.Itoa(n), nil) }

func (p *rowPairs) text(key, s string) {
	q, err := writeString(s)
	p.value(key, q, err)
}

// some is text for a string that is not empty.
func (p *rowPairs) some(key, s string) {
	if s != "" {
		p.text(key, s)
	}
}

func (p *rowPairs) texts(key string, list []string) {
	q, err := writeStringList(list)
	p.value(key, q, err)
}

// sourceRowsOf is one source row per record of list: row names its table and
// adds its pairs. line, when given, is the record's line in the source, which
// names a kept row, so a rename moves no table.
func sourceRowsOf[T any](list []T, line func(T) int, row func(r T, p *rowPairs) sourceRow) ([]sourceRow, error) {
	rows, lines := make([]sourceRow, len(list)), make([]int, len(list))
	for i, r := range list {
		var p rowPairs
		rows[i] = row(r, &p)
		if p.err != nil {
			name := tomlTable{name: rows[i].table, array: !rows[i].plain}.header()
			// Two keys name an entry of a register, a doll or a join.
			for n, sep := 0, " "; n < 2 && p.pairs[n].key != p.key; n, sep = n+1, ", " {
				name += sep + p.pairs[n].key + " = " + p.pairs[n].value
			}
			return nil, refuseIn("editor.mod.wrap.row", fmt.Errorf("%s, %s: %w", name, p.key, p.err), p.err, name, p.key)
		}
		rows[i].pairs = p.pairs
		if line != nil {
			lines[i] = line(r)
		}
	}
	if line != nil {
		numberRows(rows, lines)
	}
	return rows, nil
}

// placedRow is one row of a file that holds rows of several tables in one
// order: a new one, its line zero, stands after the file's own by its rank.
type placedRow struct {
	line, rank int
	row        sourceRow
	rowPairs
}

// placedRows is sourceRowsOf over rows of several tables, in file order.
func placedRows(list []placedRow) ([]sourceRow, error) {
	slices.SortStableFunc(list, func(a, b placedRow) int {
		switch {
		case a.line == 0 && b.line == 0:
			return cmp.Compare(a.rank, b.rank)
		case a.line == 0:
			return 1
		case b.line == 0:
			return -1
		}
		return cmp.Compare(a.line, b.line)
	})
	return sourceRowsOf(list, func(r placedRow) int { return r.line }, func(r placedRow, p *rowPairs) sourceRow {
		*p = r.rowPairs
		return r.row
	})
}
