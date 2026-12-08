package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// read_<page> and write_<page> give and take a page of the mod window (W)
// whole, as rows of data. The read is the page's own fields (WorkspaceFields)
// through the one encoder of a page's rows (modPageRows); the write goes the
// host's one page write (ModPageWriter), which makes every row's edit
// through the page's own edit as one draft step and one undo step.

// ModPageRow is one row of a write of a page: Key names a row of the page
// as the read gives it ("<kind>.<n>"), or Add the page's add field that makes
// a new row, with Value its value; Fields are set in order, the keys after
// the row key, and Remove removes the row after them.
type ModPageRow struct {
	Key, Add, Value string
	Fields          []ModField
	Remove          bool
}

// ModPageWriter is the optional host seam of write_<page>: the rows of the
// page of scope written as one edit, answering each row's key after the
// write ("" for a row removed).
type ModPageWriter interface {
	WriteModPage(scope string, rows []ModPageRow) ([]string, *InspectionDocument, error)
}

// ModRowKey splits a field key of a row of W, "<kind>.<n>.<field>"; ok is
// whether n is a row number from 0. The caller checks the kind.
func ModRowKey(key string) (kind string, i int, field string, ok bool) {
	kind, rest, _ := strings.Cut(key, ".")
	index, field, _ := strings.Cut(rest, ".")
	i, err := strconv.Atoi(index)
	return kind, i, field, err == nil && i >= 0
}

// modRowPage is a page read_<page> and write_<page> take: its scope, and
// the help of its rows and of its add field.
type modRowPage struct{ scope, rows, add string }

// modRowPages are the pages of rows of a single kind, in tab order.
var modRowPages = []modRowPage{
	{ModCharactersScope, "character.N: name.LANG (every language), face (a choice; 0 keeps the install's), remove (an action: remove instead)",
		"new: a new character from an install one, or change: a change of an install one; value is its choice by number or label, as the page's new and change fields list it (with verbose), or as mod_fields characters lists it after begin"},
	{ModCompanionsScope, "join.N: chapter, companion, talk (numbers, or choices when the campaign is built), building and state (lines)",
		"newjoin: a join of a free chapter and companion; no value"},
	{ModSettingsScope, "setting.N: label.LANG (every language), type (0 number, 1 yes or no, 2 choice), default, min and max (a number setting), choices (a choice setting: names by commas)",
		"newsetting: a number setting labelled in each language; no value"},
	{ModSpeakersScope, "speaker.N: name, picture (a png of the computer, imported into the mod), file and bound (lines); a speaker that is off shows only state",
		"newspeaker: a speaker named New speaker; value is its png of the computer, imported into the mod"},
	{ModGlobalsScope, "global.N: name, initial, note (in the page's language), id and users (lines)",
		"newglobal: a global of the first free number, called global<number>; no value"},
}

// modPageField is a field of a page as data: the key after its row's key,
// the page's field, and the value the read gives.
type modPageField struct {
	key   string
	f     InspectionField
	value string
}

// modPageRow is one row of a page: its key "<kind>.<n>", its group (the
// name the page shows over the row) and its fields in the page's order.
type modPageRow struct {
	key, group string
	fields     []modPageField
}

// modPageRows is the one encoder of a page's fields as rows: a field whose
// key is "<kind>.<n>.<rest>" stands in row "<kind>.<n>" as rest, any other
// field is the page's own (its add fields and lines). A text in one
// language that holds every language (Langs) stands as one field a language,
// rest ending ".<lang>".
func modPageRows(fields []InspectionField) (page []modPageField, rows []modPageRow) {
	at := map[string]int{}
	for _, f := range fields {
		kind, n, rest, ok := ModRowKey(f.Key)
		if !ok || rest == "" {
			page = append(page, pageFieldsOf(f.Key, f)...)
			continue
		}
		key := kind + "." + strconv.Itoa(n)
		i, seen := at[key]
		if !seen {
			i, at[key] = len(rows), len(rows)
			rows = append(rows, modPageRow{key: key, group: f.Group})
		}
		rows[i].fields = append(rows[i].fields, pageFieldsOf(rest, f)...)
	}
	return page, rows
}

// pageFieldsOf is field f under key, one field a language when f holds a
// text in every language.
func pageFieldsOf(key string, f InspectionField) []modPageField {
	base, own := "", ""
	for l := range f.Langs {
		if b, ok := strings.CutSuffix(key, "."+l); ok {
			base, own = b, l
		}
	}
	if own == "" {
		return []modPageField{{key, f, modFieldValue(f)}}
	}
	var out []modPageField
	for _, l := range slices.Sorted(maps.Keys(f.Langs)) {
		out = append(out, modPageField{base + "." + l, f, f.Langs[l]})
	}
	return out
}

// modPageRead is the page of scope as rows, from W's own fields.
func (e *MapEditor) modPageRead(scope string) (page []modPageField, rows []modPageRow, err error) {
	v, err := e.modScope(scope)
	if err != nil {
		return nil, nil, err
	}
	page, rows = modPageRows(v.fields)
	return page, rows, nil
}

// modPageReaders are the read_<page> rows of the readers.
func modPageReaders() []editorReader {
	var out []editorReader
	for _, p := range modRowPages {
		out = append(out, editorReader{name: "read_" + p.scope,
			help: "The " + p.scope + " page of the mod window (W) whole, as its page shows it: fields are the page's own (its add fields and lines), rows are its rows in order, each with its key, which write_" + p.scope + " takes, its group (the name over the row) and its fields, each with the key after the row's key, label, kind (text, number, choice, line, action), value, choice, enabled, help, pick and choices; a text in one language is given in every language. Rows: " + p.rows + ". A field of more than 32 choices lists them only with verbose",
			args: []commandArg{opt("verbose", boolArg("List every field's choices; default false, a field of more than 32 choices is named under choices_omitted"))},
			read: func(e *MapEditor, raw json.RawMessage) (any, error) { return e.readModPage(p.scope, raw) }})
	}
	return out
}

// modPageCommands are the write_<page> rows of the command table.
func modPageCommands() []editorCommand {
	var out []editorCommand
	for _, p := range modRowPages {
		row := map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
			"key":    textArg("A row's key, as read_" + p.scope + " lists it; none for a new row"),
			"add":    textArg("For a new row, the page's add field: " + p.add),
			"value":  textArg("The add field's value"),
			"fields": modFieldsArg("The row's fields in the order they are set: each key after the row's key, and value; a choice by its number or label"),
			"remove": boolArg("Remove the row after its fields, as its remove button does")}}
		out = append(out, windowCommand("write_"+p.scope, "Write rows of the "+p.scope+" page of the mod window (W) as one edit and one undo step: rows named by key change their fields and are removed, rows with add are new; every edit goes the page's own route, new rows first, then the rows from the last up. A row or field the page refuses, or does not show, is refused in its words and the call changes nothing. The result's rows are each row's key after the write, empty for a removed row; read_"+p.scope+" reads the page back. Rows: "+p.rows,
			[]commandArg{req("rows", map[string]any{"type": "array", "minItems": 1, "description": "The rows to write", "items": row})},
			func(e *MapEditor, raw json.RawMessage) (modPageWrite, error) { return e.decodeWritePage(p.scope, raw) },
			(*MapEditor).commandWritePage))
	}
	return out
}

func (e *MapEditor) readModPage(scope string, raw json.RawMessage) (any, error) {
	a, err := decodeArgs[struct{ Verbose bool }](raw, editorCommandArgs("read_"+scope))
	if err != nil {
		return nil, err
	}
	page, rows, err := e.modPageRead(scope)
	if err != nil {
		return nil, err
	}
	omitted := map[string]int{}
	state := func(prefix string, list []modPageField) []windowFieldState {
		out := []windowFieldState{}
		for _, f := range list {
			s := e.fieldState(f.f, f.key, f.value, true)
			s.Group = ""
			if !a.Verbose && len(s.Choices) > recordChoicesShown {
				omitted[prefix+f.key], s.Choices = len(s.Choices), nil
			}
			out = append(out, s)
		}
		return out
	}
	data := []map[string]any{}
	for _, r := range rows {
		data = append(data, map[string]any{"key": r.key, "group": e.mcpDisplay(r.group), "fields": state(r.key+".", r.fields)})
	}
	out := map[string]any{"page": scope, "fields": state("", page), "rows": data}
	if len(omitted) > 0 {
		out["choices_omitted"] = omitted
	}
	if _, ok := e.modPending(); ok {
		out["asks"] = e.modAsks("")
	}
	return out, nil
}

// modPageWrite is a write of the page of scope.
type modPageWrite struct {
	scope string
	rows  []ModPageRow
}

// decodeWritePage checks rows against the page as the read gives it: a row
// key the page shows, once; a field of the row that takes a value, a
// choice by its number or label; a new row's add field. A new row's fields
// go to the page as given, which refuses them in its words.
func (e *MapEditor) decodeWritePage(scope string, raw json.RawMessage) (modPageWrite, error) {
	a, err := decodeArgs[struct{ Rows []ModPageRow }](raw, editorCommandArgs("write_"+scope))
	if err != nil {
		return modPageWrite{}, err
	}
	page, rows, err := e.modPageRead(scope)
	if err != nil {
		return modPageWrite{}, err
	}
	seen := map[string]bool{}
	for i := range a.Rows {
		r := &a.Rows[i]
		switch {
		case (r.Key == "") == (r.Add == ""):
			return modPageWrite{}, fmt.Errorf("row %d names key (a row of the page) or add (a new row), not both nor neither", i+1)
		case r.Add != "" && r.Remove:
			return modPageWrite{}, fmt.Errorf("new row %d (%s) is not removed in the call that adds it", i+1, r.Add)
		case r.Key != "" && r.Value != "":
			return modPageWrite{}, fmt.Errorf("row %q takes no value; value is a new row's add field's", r.Key)
		case seen[r.Key]:
			return modPageWrite{}, fmt.Errorf("row %q is named twice", r.Key)
		}
		seen[r.Key] = r.Key != ""
		if r.Add != "" {
			if k := slices.IndexFunc(page, func(f modPageField) bool { return f.key == r.Add }); k >= 0 && fieldKind(page[k].f) == "choice" {
				if r.Value, err = e.modChoiceValue(page[k].f, r.Value); err != nil {
					return modPageWrite{}, err
				}
			}
		}
		var row *modPageRow
		if r.Key != "" {
			k := slices.IndexFunc(rows, func(o modPageRow) bool { return o.key == r.Key })
			if k < 0 {
				return modPageWrite{}, fmt.Errorf("the %s page has no row %q; read_%s lists them", scope, r.Key, scope)
			}
			row = &rows[k]
		}
		for j := range r.Fields {
			f := &r.Fields[j]
			if f.Key == "remove" {
				return modPageWrite{}, fmt.Errorf("remove is the row's button: remove true removes the row")
			}
			if row == nil {
				continue
			}
			k := slices.IndexFunc(row.fields, func(o modPageField) bool { return o.key == f.Key })
			if k < 0 {
				return modPageWrite{}, fmt.Errorf("row %q of the %s page has no field %q; read_%s lists them", r.Key, scope, f.Key, scope)
			}
			pf := row.fields[k].f
			switch {
			case pf.ReadOnly:
				return modPageWrite{}, fmt.Errorf("field %q of row %q is a line the page shows; it takes no value", f.Key, r.Key)
			case len(pf.Pick) > 0 && strings.TrimSpace(f.Value) == "":
				return modPageWrite{}, fmt.Errorf("%q takes a file of the computer (*.%s): value is its path", f.Key, strings.Join(pf.Pick, ", *."))
			case fieldKind(pf) == "choice":
				if f.Value, err = e.modChoiceValue(pf, f.Value); err != nil {
					return modPageWrite{}, err
				}
			}
		}
	}
	return modPageWrite{scope, a.Rows}, nil
}

// commandWritePage writes the rows through the host's page write as one
// edit of W and shows W again; W opens when it is not shown. A question the
// page would ask (a file the mod holds already) is refused: the page's
// field route asks and answers it.
func (e *MapEditor) commandWritePage(a modPageWrite) (editorChange, error) {
	if err := e.openModWindow(); err != nil {
		return editorChange{}, err
	}
	host, ok := Seam[ModPageWriter](e.modEdits())
	if !ok {
		return editorChange{}, errNoEditHost
	}
	before := e.doc
	keys, next, err := host.WriteModPage(a.scope, a.rows)
	var ask *WorkspaceConfirmation
	if errors.As(err, &ask) {
		return editorChange{}, fmt.Errorf("%s: write_%s asks no question and changed nothing; set_mod_field %s asks it and takes its answer", e.mcpDisplay(ask.Message), a.scope, a.scope)
	}
	if err != nil {
		return editorChange{}, err
	}
	e.modConfirm, e.modStatus = "", ""
	if next != nil && e.doc != nil {
		_ = e.adoptEdit(next, nil)
	}
	e.dropObject()
	e.loadObject()
	e.objectSpec()
	return editorChange{doc: changedDoc(before, e.doc), detail: map[string]any{"page": a.scope, "rows": keys}}, nil
}
