package game

import (
	"cmp"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// shown is what a page shows for one field row: its fields in order.
type shown = []ui.InspectionField

// fieldRow is one field of a record on a page of the mod window, and the one
// place that states it: a new field of a record is a new row. key is its key
// after its record's; one ending in a dot takes every key it heads (a dot
// alone every key), one ending in # it and a number, the rest being
// fieldAt.rest. word is its label and help its help, a whole word id or the
// end of one after the kind's words (the key, and the label's help). when
// tells the records that have the field (nil: all), off that a record switched
// off has it too, spaces that a value keeps the spaces around it.
type fieldRow[R any] struct {
	key, word, help string
	when            func(r *R) bool
	off, spaces     bool
	// show is what the page shows, nil for a field that takes a value alone.
	show func(at *recordAt[R]) shown
	// set is what a value does to the record in a draft step.
	set func(at *recordAt[R]) error
	// file is the import of the host file a value names; with set, which then
	// takes the empty value, unless imports says which values are files.
	// refusal is the word of an empty value refused before the records are
	// read.
	file    func(at *recordAt[R]) (pageImport, error)
	imports func(rest, value string) bool
	refusal string
	// press changes what the page shows, over the records the draft holds, or
	// makes a step of its own.
	press func(at *fieldAt) (*ui.InspectionDocument, error)
}

// takes is what field has after the row's key; false for another row's.
func (f *fieldRow[R]) takes(field string) (rest string, ok bool) {
	if stem, ok := strings.CutSuffix(f.key, "#"); ok {
		rest, ok = strings.CutPrefix(field, stem)
		_, err := strconv.Atoi(rest)
		return rest, ok && err == nil
	}
	switch {
	case f.key == ".":
		return field, field != ""
	case strings.HasSuffix(f.key, "."):
		return strings.CutPrefix(field, f.key)
	}
	return "", field == f.key
}

// recordKind is one kind of record of a page and its field rows, in the page's
// order; one of no name is the page's own fields. words begins its word ids,
// writes are the files its steps write (nil: the page's). Its records are
// list, each named by its place, the last part of its id or what place says,
// or find, the record an id names. one is the id of the one record the page
// shows, and what its keys begin with there; shows the ids it shows, known
// from what the page keeps (nil: ids). gone is the refusal of a key the page
// lacks (nil: the word err.gone with the key), none the word of a record it
// lacks and lacks that of a field ("": gone).
type recordKind[R any] struct {
	pageKind
	words  string
	writes []string
	list   func(at *fieldAt) *[]R
	place  func(at *fieldAt) int
	find   func(at *fieldAt) *R
	one    func(at *fieldAt) (id, prefix string)
	shows  func(at *fieldAt) []string
	head   func(at *recordAt[R]) string
	// own tells a record the mod holds from one only the page shows, by the
	// value a change of it is told by (nil: every record is the mod's).
	own         func(at *recordAt[R]) (any, bool)
	isOff       func(r *R) bool
	gone        func(key string) error
	none, lacks string
	rows        []fieldRow[R]
}

// pageRecords is a recordKind of any record.
type pageRecords interface {
	rowKind() pageKind
	show(page fieldAt) shown
	step(page fieldAt, key string) (recordStep, bool)
	goneOf(key string) error
	names(page fieldAt) []heldRow
}

// recordStep is the edit a key of a page names: set in a draft step over the
// page's records in the files writes, the import of a host file, or press.
type recordStep struct {
	writes []string
	press  func(s *mapInspectionEdits) (*ui.InspectionDocument, error)
	set    func(k kindFiles, d *mod.Data) error
	file   func(s *mapInspectionEdits, project *editorModDocument) (pageImport, error)
}

// fieldAt is a field of a record while the page shows or sets it: the page's
// records d, the draft step k (none while the page shows), the record's id and
// place i, the field's whole key, what follows its row's key, the word id of
// its label, the value set and the refusal of a key the page lacks. every is
// whether each row shows where the page shows one, owner the record that holds
// the record, kept what the page made once for all its fields.
type fieldAt struct {
	s                 *mapInspectionEdits
	x                 *MapInspector
	page              *pageRows
	project           *editorModDocument
	d                 *mod.Data
	k                 kindFiles
	every             bool
	id                string
	i                 int
	prefix, key, rest string
	word, hint, value string
	gone              error
	owner             any
	writes            []string
	kept              map[string]any
}

// once is what make gives, made once for a page shown and afresh for a step.
func once[T any](at *fieldAt, name string, make func() T) T {
	if at.kept == nil {
		return make()
	}
	if v, ok := at.kept[name]; ok {
		return v.(T)
	}
	v := make()
	at.kept[name] = v
	return v
}

// recordAt is fieldAt with its record, nil for none, and the list that holds
// it; again is the record of its id in a later step.
type recordAt[R any] struct {
	fieldAt
	kind  *recordKind[R]
	r     *R
	list  *[]R
	again func(page fieldAt) *recordAt[R]
}

func (k *recordKind[R]) rowKind() pageKind {
	if k.ids == nil && k.list != nil {
		return placedKind(k.name, func(d mod.Data) int { return len(*k.list(&fieldAt{d: &d})) })
	}
	return k.pageKind
}

// at is the record id of the kind on page.
func (k *recordKind[R]) at(page fieldAt, id string) *recordAt[R] {
	at := &recordAt[R]{fieldAt: page, kind: k, again: func(later fieldAt) *recordAt[R] { return k.at(later, id) }}
	at.id, at.prefix = id, ""
	if k.name != "" {
		at.prefix = k.name + "." + id + "."
	}
	if k.find != nil {
		at.r = k.find(&at.fieldAt)
		return at
	}
	n, err := strconv.Atoi(id[strings.LastIndex(id, ".")+1:])
	if k.place != nil {
		n = k.place(&at.fieldAt)
	}
	if at.list, at.i = k.list(&at.fieldAt), n; at.list != nil && err == nil && n >= 0 && n < len(*at.list) {
		at.r = &(*at.list)[n]
	}
	return at
}

// has reports that the record has the field of row f.
func (at *recordAt[R]) has(f *fieldRow[R]) bool {
	return at.r != nil && (f.off || at.kind.isOff == nil || !at.kind.isOff(at.r)) && (f.when == nil || f.when(at.r))
}

// open makes at the field of row f whose key goes on with rest.
func (at *recordAt[R]) open(f *fieldRow[R], rest string) {
	id := func(word string) string {
		if strings.HasPrefix(word, "editor.") {
			return word
		}
		return at.kind.words + word
	}
	stem := strings.TrimSuffix(strings.TrimSuffix(f.key, "#"), ".")
	if len(stem) != 0 && strings.HasSuffix(f.key, ".") {
		stem += "."
	}
	at.key, at.rest = at.prefix+stem+rest, rest
	at.word, at.hint = id(cmp.Or(f.word, strings.TrimSuffix(stem, "."))), ""
	if f.help != "" {
		at.hint = id(f.help)
	}
	if !f.spaces {
		at.value = strings.TrimSpace(at.value)
	}
}

// shows is the record's fields as its rows show them.
func (at *recordAt[R]) shows() shown {
	var out shown
	for i := range at.kind.rows {
		if f := &at.kind.rows[i]; f.show != nil && at.has(f) {
			at.open(f, "")
			fields := f.show(at)
			if at.every {
				for i := range fields {
					if f.press != nil || fields[i].Action && fields[i].Dialogue.Name != "" {
						fields[i].WindowOnly = true
					}
				}
			}
			out = append(out, fields...)
		}
	}
	if at.kind.head != nil && at.r != nil {
		inGroup(at.kind.head(at), out)
	}
	return out
}

// row is the record's row of field that ok takes, opened; the one of the
// longest key, nil for none.
func (at *recordAt[R]) row(field string, ok func(f *fieldRow[R]) bool) *fieldRow[R] {
	var out *fieldRow[R]
	last := ""
	for i := range at.kind.rows {
		f := &at.kind.rows[i]
		if rest, takes := f.takes(field); takes && ok(f) && at.has(f) && (out == nil || len(f.key) > len(out.key)) {
			out, last = f, rest
		}
	}
	switch {
	case out != nil:
		at.open(out, last)
	case at.r != nil && at.kind.lacks != "":
		at.gone = wordErr(at.kind.lacks, field)
	case at.r == nil && at.kind.none != "":
		at.gone = wordErr(at.kind.none)
	}
	return out
}

// sets sets the field of the record.
func (at *recordAt[R]) sets(field string) error {
	if f := at.row(field, func(f *fieldRow[R]) bool { return f.set != nil }); f != nil {
		return f.set(at)
	}
	return at.gone
}

// imported is the import of the host file the field names.
func (at *recordAt[R]) imported(field string) (pageImport, error) {
	if f := at.row(field, func(f *fieldRow[R]) bool { return f.file != nil }); f != nil {
		return f.file(at)
	}
	return pageImport{}, at.gone
}

// takes reports whether a row takes field, and whether value is a file it
// imports, refused at once with err.
func (k *recordKind[R]) takes(field, value string) (known, file bool, err error) {
	for i := range k.rows {
		f := &k.rows[i]
		rest, ok := f.takes(field)
		known = known || ok
		switch {
		case !ok || f.file == nil:
		case f.imports != nil:
			file = file || f.imports(rest, value)
		default:
			file = file || strings.TrimSpace(value) != "" || f.set == nil
			if f.refusal != "" && strings.TrimSpace(value) == "" {
				err = wordErr(f.refusal)
			}
		}
	}
	return known, file, err
}

func (k *recordKind[R]) show(page fieldAt) shown {
	if k.one != nil && !page.every {
		id, prefix := k.one(&page)
		at := k.at(page, id)
		at.prefix = prefix
		return at.shows()
	}
	ids := []string{""}
	switch {
	case k.shows != nil:
		ids = k.shows(&page)
	case k.name != "":
		ids = k.rowKind().ids(page.s, *page.d)
	}
	var out shown
	for _, id := range ids {
		out = append(out, k.at(page, id).shows()...)
	}
	return out
}

func (k *recordKind[R]) goneOf(key string) error {
	if k.gone != nil {
		return k.gone(key)
	}
	return wordErr(k.words+"err.gone", key)
}

func (k *recordKind[R]) step(page fieldAt, key string) (recordStep, bool) {
	id, field := "", key
	if k.name != "" {
		at, ok := ui.ModRowOf(key, []ui.ModRowKind{{Name: k.name, Parts: k.parts, Fields: k.fields}})
		if n, err := strconv.Atoi(at.ID); k.ids == nil && (err != nil || n < 0) || !ok {
			return recordStep{}, false
		}
		id, field = at.ID, at.Field
	}
	known, file, refused := k.takes(field, page.value)
	page.gone, page.writes = k.goneOf(key), k.writes
	if k.writes == nil {
		page.writes = page.page.writes
	}
	for i := range k.rows {
		if f := &k.rows[i]; f.press != nil {
			if rest, ok := f.takes(field); ok {
				return recordStep{press: func(s *mapInspectionEdits) (*ui.InspectionDocument, error) {
					project, err := s.projectOrOpen()
					if err != nil {
						return nil, err
					}
					held, err := page.page.read(s, project, page.page.written(page.writes, project)...)
					if err != nil {
						return nil, err
					}
					page.s, page.x, page.project, page.d = s, s.inspector, project, &held
					page.key, page.id, page.rest, page.value = key, id, rest, strings.TrimSpace(page.value)
					return f.press(&page)
				}}, true
			}
		}
	}
	switch {
	case k.name == "" && !known:
		return recordStep{}, false
	case !file:
		return recordStep{writes: page.writes, set: func(step kindFiles, d *mod.Data) error { return k.at(page.in(step, d), id).sets(field) }}, true
	}
	return recordStep{file: func(s *mapInspectionEdits, project *editorModDocument) (pageImport, error) {
		if refused != nil {
			return pageImport{}, refused
		}
		page.s, page.x, page.project = s, s.inspector, project
		held, err := page.page.read(s, project, page.page.written(page.writes, project)...)
		if err != nil {
			return pageImport{}, err
		}
		page.d = &held
		return k.at(page, id).imported(field)
	}}, true
}

// in is the field in draft step k over the records d.
func (at fieldAt) in(k kindFiles, d *mod.Data) fieldAt {
	at.s, at.x, at.k, at.project, at.d = k.s, k.s.inspector, k, k.w.Project, d
	return at
}

// brings is files on their way into the mod for the record, own whether a
// held file there is the record's; put gives the record, as the step then
// holds it, the files' paths.
func (at *recordAt[R]) brings(files []modDraftFile, own bool, put func(at *recordAt[R], rels []string) error) pageImport {
	return pageImport{files: files, own: own, edit: func(w *editorWorkspaceState, rels []string) error {
		k := kindFiles{s: at.s, w: w, cleanup: &assetCleanup{}}
		return at.page.edits(k, at.writes, func(d *mod.Data) error {
			now := at.again(at.in(k, d))
			if now.r == nil {
				return at.gone
			}
			return put(now, rels)
		})
	}}
}

// under is the row of the records of kind a record holds, as of lists them
// (nil: the record holds none), each keyed "<kind>.<place>." after the
// record's key, its place counted from from.
func under[R, E any](from int, of func(r *R) *[]E, kind *recordKind[E]) fieldRow[R] {
	var child func(at *recordAt[R], id string) *recordAt[E]
	child = func(at *recordAt[R], id string) *recordAt[E] {
		out := &recordAt[E]{fieldAt: at.fieldAt, kind: kind, again: func(later fieldAt) *recordAt[E] { return child(at.again(later), id) }}
		n, err := strconv.Atoi(id)
		out.id, out.i, out.prefix, out.owner = id, n-from, at.prefix+kind.name+"."+id+".", at.r
		if kind.gone != nil {
			out.gone = kind.gone(at.key)
		}
		if at.r == nil || err != nil || out.i < 0 {
			return out
		}
		if out.list = of(at.r); out.list != nil && out.i < len(*out.list) {
			out.r = &(*out.list)[out.i]
		}
		return out
	}
	of1 := func(at *recordAt[R]) (*recordAt[E], string) {
		id, field, _ := strings.Cut(at.rest, ".")
		return child(at, id), field
	}
	return fieldRow[R]{key: kind.name + ".", spaces: true,
		show: func(at *recordAt[R]) shown {
			var out shown
			if list := of(at.r); list != nil {
				for i := range *list {
					out = append(out, child(at, strconv.Itoa(i+from)).shows()...)
				}
			}
			return out
		},
		set: func(at *recordAt[R]) error {
			now, field := of1(at)
			return now.sets(field)
		},
		file: func(at *recordAt[R]) (pageImport, error) {
			now, field := of1(at)
			return now.imported(field)
		},
		imports: func(rest, value string) bool {
			_, field, _ := strings.Cut(rest, ".")
			_, file, _ := kind.takes(field, value)
			return file
		}}
}

// pageOwn is the kind of a page's own fields, whose record is all it holds.
func pageOwn(words string, rows ...fieldRow[mod.Data]) *recordKind[mod.Data] {
	return &recordKind[mod.Data]{words: words, rows: rows, find: pageData}
}

func pageData(at *fieldAt) *mod.Data { return at.d }

// pageAt is a page's own field.
type pageAt = recordAt[mod.Data]

// written is writes, or the page's files for none.
func (p *pageRows) written(writes []string, d *editorModDocument) []string {
	if writes != nil {
		return writes
	}
	return p.files(d)
}

// edits is one draft step of the files writes, nil for the page's.
func (p *pageRows) edits(k kindFiles, writes []string, edit func(d *mod.Data) error) error {
	var text rowText
	if p.text != nil {
		text = p.text(k.s)
	}
	return k.editRows(text, p.written(writes, k.w.Project), func(d *mod.Data) error {
		if err := edit(d); err != nil || p.after == nil {
			return err
		}
		return p.after(k, d)
	})
}

// lift is rows of the record E that of names in a record R, as rows of R.
func lift[R, E any](of func(r *R) *E, rows []fieldRow[E]) []fieldRow[R] {
	in := func(at *recordAt[R]) *recordAt[E] { return &recordAt[E]{fieldAt: at.fieldAt, r: of(at.r)} }
	out := make([]fieldRow[R], len(rows))
	for i, f := range rows {
		out[i] = fieldRow[R]{key: f.key, word: f.word, help: f.help, off: f.off, spaces: f.spaces}
		if f.when != nil {
			out[i].when = func(r *R) bool { return f.when(of(r)) }
		}
		if f.show != nil {
			out[i].show = func(at *recordAt[R]) shown { return f.show(in(at)) }
		}
		if f.set != nil {
			out[i].set = func(at *recordAt[R]) error { return f.set(in(at)) }
		}
	}
	return out
}

// step is the edit key names among the page's records.
func (p *pageRows) step(key, value string) (recordStep, bool) {
	for _, r := range p.records {
		if st, ok := r.step(fieldAt{page: p, value: value}, key); ok {
			return st, true
		}
	}
	return recordStep{}, false
}

// set is the page's edit of key to value in the draft step k; a field of a
// file imports it in the same step.
func (p *pageRows) set(k kindFiles, key, value string) error {
	st, ok := p.step(key, value)
	switch {
	case !ok || st.press != nil:
		return p.records[0].goneOf(key)
	case st.file == nil:
		k.cleanup = &assetCleanup{}
		return p.edits(k, st.writes, func(d *mod.Data) error { return st.set(k, d) })
	}
	im, err := st.file(k.s, k.w.Project)
	if err != nil {
		return err
	}
	return k.importFiles(im)
}

// importPage is the import build makes, as its own undo step, which says
// where the files went; the answer to a held-file question repeats it.
func (s *mapInspectionEdits) importPage(build func() (pageImport, error), replace bool) (*ui.InspectionDocument, error) {
	im, err := build()
	if err != nil {
		return nil, err
	}
	_, d, err := s.importModFiles(nil, im, replace, func() (*ui.InspectionDocument, error) { return s.importPage(build, true) })
	return d, err
}

// removeRecord takes the record out of its kind's list.
func removeRecord[R any](at *recordAt[R]) error {
	*at.list = slices.Delete(*at.list, at.i, at.i+1)
	return nil
}

// label is the field's word.
func (at *fieldAt) label() string { return at.x.word(at.word) }

// help is the help of the field, "" for a word without one.
func (at *fieldAt) help() string {
	if at.hint != "" {
		return at.x.word(at.hint)
	}
	for _, tail := range []string{".help", ".hint"} {
		if h := at.x.word(at.word + tail); h != at.word+tail {
			return h
		}
	}
	return ""
}

// typed is a field to type, holding v; with pick, one that chooses a host
// file of those extensions.
func (at *fieldAt) typed(v string, pick ...string) shown {
	f := workspaceText(at.key, at.label(), v)
	f.Meaning, f.Pick = at.help(), pick
	return shown{f}
}

// inherits is a field to type, empty while the game's value stands.
func (at *fieldAt) inherits(v, game string) shown {
	f := at.typed(v)
	f[0].Inherit, f[0].Inherited = true, game
	return f
}

// number is a field to type a number in.
func (at *fieldAt) number(v int64) shown {
	return withBounds(at.typed(strconv.FormatInt(v, 10)), math.MinInt, math.MaxInt)
}

func withBounds(fields shown, lo, hi int64) shown {
	fields[0].Bounds = &[2]int64{lo, hi}
	return fields
}

// png is a field that takes a PNG picture of the host and holds no value.
func (at *fieldAt) png() shown { return at.typed("", "png") }

// choice is a field of choices, v the one held.
func (at *fieldAt) choice(v int64, choices ...ui.InspectionChoice) shown {
	return shown{{Key: at.key, Label: at.label(), Meaning: at.help(), Value: v, Choices: choices}}
}

// action is a button; with pick, one that chooses a host file of those
// extensions.
func (at *fieldAt) action() shown { return at.picks() }

func (at *fieldAt) picks(pick ...string) shown {
	return shown{{Key: at.key, Label: at.label(), Meaning: at.help(), Action: true, Column: 1, Pick: pick}}
}

// button is an action in the page's first column, inline one that stands in
// the row of the field before it.
func (at *fieldAt) button() shown {
	f := at.action()
	f[0].Column = 0
	return f
}

func (at *fieldAt) inline() shown {
	f := at.button()
	f[0].Inline = true
	return f
}

// look is a picture alone, none for nil.
func (at *fieldAt) look(pic *image.RGBA) shown {
	if pic == nil {
		return nil
	}
	return shown{{Key: at.key, ReadOnly: true, Picture: pic}}
}

// langs is a text of each language, typed in the editor's own.
func (at *fieldAt) langs(values func(lang string) string) shown {
	return langTextPair(at.x.editorTextLanguage(), strings.TrimSuffix(at.key, "."), at.label(), at.help(), values, 0)
}

// line is a line or a note of text.
func (at *fieldAt) line(note ui.NoteKind, text string) shown {
	return shown{at.x.pageLine(note, at.key, "", text)}
}

// data is a line showing text whose value is v, data an import copies.
func (at *fieldAt) data(v, text string) shown { return shown{at.x.dataLine(at.key, v, text)} }

// only is what make shows, nothing unless ok.
func (at *fieldAt) only(ok bool, make func() shown) shown {
	if !ok {
		return nil
	}
	return make()
}

// says is the field's own word as a note.
func (at *fieldAt) says() shown { return at.line(ui.NoteInfo, at.label()) }

// whole is the value as a whole number of lo to hi, refused for another.
func (at *fieldAt) whole(lo, hi int, refused error) (int, error) {
	n, err := strconv.Atoi(at.value)
	if err != nil || n < lo || n > hi {
		return 0, refused
	}
	return n, nil
}
