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

// FieldLine is the line of the key name; the row's own line when it sets none.
func (h RowHead) FieldLine(name string) int {
	if i := slices.IndexFunc(h.Fields, func(f PatchField) bool { return f.Name == name }); i >= 0 {
		return h.Fields[i].Line
	}
	return h.Line
}

// Errorf is a refusal of the row's field, naming the mod and its file.
func (h RowHead) Errorf(field, format string, args ...any) error {
	return Source{Mod: h.Mod, File: h.File, Line: h.FieldLine(field)}.Errorf(format, args...)
}

// bad is the refusal of the row's field while its file is read.
func (h RowHead) bad(field, id, format string, args ...any) error {
	return badAt(h.File, h.FieldLine(field), id, format, args...)
}

// SetField marks name as a key the row sets, so the writer writes it.
func (h *RowHead) SetField(name string) {
	if !h.sets(name) {
		h.Fields = append(slices.Clone(h.Fields), PatchField{Name: name, Line: h.Line})
	}
}

// rowKind is one kind of mod data whose file holds one sort of table, a row
// that names a record by its key fields and sets others. fields stand in the
// order a new row writes them. A kind is one value of it.
type rowKind[K comparable, T any] struct {
	table string
	// noun is what a refusal calls a record; the table when empty.
	noun   string
	id     func(T) K
	head   func(*T) *RowHead
	rows   func(*Data) *[]T
	fields []kindField[T]
	// whole marks rows that state a record whole and patch none: Fields hold
	// their key fields too, and every field is written, but for a 0 or a false,
	// which a row without the key reads too.
	whole bool
	// byLine marks rows the writer finds in the source by their line, so an
	// edit of a key field moves no table.
	byLine bool
	// decimals marks a file whose numbers may have a fraction.
	decimals bool
	// row judges one row of a file, above being the rows before it; file judges
	// them all together. Each is optional.
	row  func(r *T, above []T) error
	file func(rows []T) error
	// record, optional, judges a merged record at the line of its field.
	record func(r *T) error
}

// kindField is one key of a row kind. key marks one that names the record, need
// one that every row states. write answers "" for a value that writes no pair.
// lay is for the kinds that merge. load, when set, reads the files the value
// names.
type kindField[T any] struct {
	name      string
	key, need bool
	read      func(v rowValue, r *T) error
	write     func(r T) (string, error)
	lay       func(r *T, from T)
	load      func(r *T, f rowFiles) error
}

// named is f as a key that names the record.
func named[T any](f kindField[T]) kindField[T] {
	f.key, f.need = true, true
	return f
}

// needed is f as a key every row states.
func needed[T any](f kindField[T]) kindField[T] {
	f.need = true
	return f
}

// judged is f with test of the value it read.
func judged[T any](f kindField[T], test func(v rowValue, r *T) error) kindField[T] {
	read := f.read
	f.read = func(v rowValue, r *T) error {
		if err := read(v, r); err != nil {
			return err
		}
		return test(v, r)
	}
	return f
}

// rowValue is one pair of the row its file states.
type rowValue struct {
	file string
	row  tomlTable
	tomlPair
}

// writtenWhen is f written for the rows test holds and left out of the others.
func writtenWhen[T any](f kindField[T], test func(T) bool) kindField[T] {
	write := f.write
	f.write = func(r T) (string, error) {
		if !test(r) {
			return "", nil
		}
		return write(r)
	}
	return f
}

// has reports that the table holds the key name.
func (t tomlTable) has(name string) bool {
	return slices.ContainsFunc(t.pairs, func(p tomlPair) bool { return p.key == name })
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

// nameField is a key that holds a name of the shape ValidRecordKey states.
func nameField[T any](name string, at func(*T) *string) kindField[T] {
	return judged(textField(name, at), func(v rowValue, r *T) error {
		if !ValidRecordKey(*at(r)) {
			return v.bad("badname", "%s %q must be 1 to 32 of a-z, 0-9 and '_', starting with a letter", v.key, *at(r))
		}
		return nil
	})
}

// keyField is the key that names a row by a word.
func keyField[T any](at func(*T) *string) kindField[T] { return named(nameField("key", at)) }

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

// boundField is wholeField with its own refusal of a number out of range, which
// says what the number is.
func boundField[T any, N ~int | ~int32](name string, lo, hi int64, at func(*T) *N, id, outside string) kindField[T] {
	f := wholeField(name, lo, hi, at)
	read := f.read
	f.read = func(v rowValue, r *T) error {
		if v.val.kind == tomlInt && (v.val.num < lo || v.val.num > hi) {
			return v.bad(id, outside, v.val.num, lo, hi)
		}
		return read(v, r)
	}
	return f
}

// decimalField is a key that holds a number from 0 to hi, with a fraction or
// without one; only a kind marked decimals reads a fraction.
func decimalField[T any](name string, hi float64, at func(*T) *float64) kindField[T] {
	return kindField[T]{name: name,
		read: func(v rowValue, r *T) error {
			n := v.val.dec
			switch v.val.kind {
			case tomlInt:
				n = float64(v.val.num)
			case tomlDecimal:
			default:
				return v.bad("mustnumber", "%s must be a number, not %s", v.key, v.val.kind)
			}
			*at(r) = n
			return checkDecimal(n, hi, func(id, format string, args ...any) error {
				return v.bad(id, format, append([]any{v.key}, args...)...)
			})
		},
		write: func(r T) (string, error) { return DecimalText(*at(&r)), nil },
		lay:   func(r *T, from T) { *at(r) = *at(&from) }}
}

// checkDecimal refuses a number outside 0 to hi through bad.
func checkDecimal(n, hi float64, bad func(id, format string, args ...any) error) error {
	if n >= 0 && n <= hi {
		return nil
	}
	return bad("range", "%s is %s; use %s to %s", DecimalText(n), "0", DecimalText(hi))
}

// DecimalText is n as a data file spells it: its shortest digits, no exponent.
func DecimalText(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }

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
	tables, err := rowTablesWith(file, data, tomlOptions{arrays: true, decimals: k.decimals}, "[["+k.table+"]]")
	if err != nil {
		return nil, err
	}
	var out []T
	seen := map[K]int{}
	for _, t := range tables {
		var r T
		h := k.head(&r)
		*h = RowHead{Mod: id, File: file, Line: t.line}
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
			if !f.key || k.whole {
				h.Fields = append(h.Fields, PatchField{Name: p.key, Line: p.line})
			}
		}
		for _, f := range k.fields {
			if f.need && !t.has(f.name) {
				return nil, badAt(file, t.line, "nofield", "[[%s]] has no %s", k.table, f.name)
			}
		}
		if k.row != nil {
			if err := k.row(&r, out); err != nil {
				return nil, err
			}
		}
		if first, dup := seen[k.id(r)]; dup {
			return nil, badAt(file, t.line, "rowtwice", "%s %v stands twice in this file, first at line %d", k.called(), quotedKey(k.id(r)), first)
		}
		seen[k.id(r)] = t.line
		out = append(out, r)
	}
	if k.file != nil {
		err = k.file(out)
	}
	return out, err
}

// called is what a refusal calls a record of the kind.
func (k rowKind[K, T]) called() string { return cmp.Or(k.noun, k.table) }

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
			if err := f.load(&rows[i], rowFiles{dir: dir, file: file, field: f.name, line: h.FieldLine(f.name), pending: pending}); err != nil {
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

// merge is the records of the set after the layer step over base, layer 0, in
// the order of their ordinals, and the fields a later mod set over an earlier
// one. A record of base no row names is left out.
func (k rowKind[K, T]) merge(rows []T, order Precedence, base ...T) ([]T, []Override, error) {
	patches := make([]Patch[K, T], len(rows))
	for i, r := range rows {
		h := k.head(&r)
		patches[i] = Patch[K, T]{Source: Source{Mod: h.Mod, File: h.File, Line: h.Line}, Key: k.id(r), Fields: h.Fields, Off: h.Off,
			Apply: func(to *T) {
				t := k.head(to)
				t.Mod, t.File, t.Line, t.Dir = h.Mod, h.File, h.Line, h.Dir
				for _, f := range k.fields {
					if f.key || h.sets(f.name) {
						f.lay(to, r)
					}
				}
			}}
	}
	l, err := Merge(k.called(), base, k.id, patches, order, nil)
	if err != nil {
		return nil, nil, err
	}
	ids := k.ordinals(rows)
	l.Records = slices.DeleteFunc(l.Records, func(r T) bool { _, named := ids[k.id(r)]; return !named })
	for i := range l.Records {
		if k.record == nil {
			break
		}
		if err := k.record(&l.Records[i]); err != nil {
			return nil, nil, err
		}
	}
	slices.SortFunc(l.Records, func(a, b T) int { return ids[k.id(a)] - ids[k.id(b)] })
	return l.Records, l.Overrides, nil
}

// sourceRows is the rows as the row writer sees them: each named by its key, or
// by its line, and writing the keys it sets, or every key of a whole row.
func (k rowKind[K, T]) sourceRows(list []T) ([]sourceRow, error) {
	row := sourceRow{table: k.table}
	var line func(T) int
	if k.byLine {
		line = func(r T) int { return k.head(&r).Line }
	}
	return sourceRowsOf(list, line, func(r T, p *rowPairs) sourceRow {
		for _, f := range k.fields {
			if !f.key && !k.whole && !k.head(&r).sets(f.name) {
				continue
			}
			v, err := f.write(r)
			if err != nil || v != "" && !(k.whole && (v == "0" || v == "false")) {
				p.value(f.name, v, err)
			}
		}
		if !k.byLine {
			row.identity = fmt.Sprint(k.id(r))
		}
		return row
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

// drop takes the kind's rows of mod out of d.
func (k rowKind[K, T]) drop(d *Data, mod string) {
	*k.rows(d) = slices.DeleteFunc(*k.rows(d), func(r T) bool { return k.head(&r).Mod == mod })
}

// summary is the check's line on the kind's rows.
func (k rowKind[K, T]) summary(d Data) string {
	if n := len(*k.rows(&d)); n > 0 {
		return fmt.Sprintf("%ss=%d", k.called(), n)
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
