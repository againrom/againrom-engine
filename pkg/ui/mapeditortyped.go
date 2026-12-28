package ui

// A prompt with typed fields of its own hands them over as data, and Tab, the
// caret and the typing rule are read from it. e.prompt.field names the field
// with the caret, whose text is e.prompt.path, so paste and selection are the
// prompt's one edit field.

// typedField is one such field: the keys of its label's words and of its
// help's, and its rule. A field with values is a switch, which holds one of
// them by its place and takes no caret.
type typedField struct {
	label, help string
	number      bool // takes a number only
	stands      bool // shows no row and takes no caret
	values      []string
	value       int
}

func (f typedField) types() bool { return !f.stands && len(f.values) == 0 }

// typedFields are a prompt's fields and the text of each while the caret
// stands in another.
type typedFields struct {
	fields []typedField
	text   []string
	// clears drops the message line when the caret moves: the window says
	// its refusal there.
	clears bool
}

// value is the value the switch of label holds, 0 for no such field.
func (t *typedFields) value(label string) int {
	for _, f := range t.fields {
		if f.label == label {
			return f.value
		}
	}
	return 0
}

// tabs reports more than one field for the caret.
func (t *typedFields) tabs() bool {
	n := 0
	for _, f := range t.fields {
		if f.types() {
			n++
		}
	}
	return n > 1
}

// typedText is field i's text as typed.
func (e *MapEditor) typedText(i int) string {
	if i == e.prompt.field {
		return e.prompt.path
	}
	return e.prompt.typed.text[i]
}

// pressTyped is a press on row n of the window's rows: a switch takes its
// next value and any other field the caret. The field is the one whose label
// heads the row; a wrapped text's further lines have none.
func (e *MapEditor) pressTyped(rows []popupRow, n int) {
	for n > 0 && rows[n].Label == "" {
		n--
	}
	for i := range e.prompt.typed.fields {
		switch f := &e.prompt.typed.fields[i]; {
		case f.stands || e.word(f.label) != rows[n].Label:
		case len(f.values) > 0:
			f.value = (f.value + 1) % len(f.values)
			if e.prompt.previewText != "" {
				e.message = ""
			}
		default:
			e.focusTyped(i)
		}
	}
}

// focusTyped moves the caret to typed field i.
func (e *MapEditor) focusTyped(i int) {
	if i == e.prompt.field {
		return
	}
	t := e.prompt.typed
	t.text[e.prompt.field] = e.prompt.path
	if t.clears {
		e.message = ""
	}
	e.prompt.field, e.prompt.path = i, t.text[i]
	e.input = editorInputState{}
}

// tabPrompt moves the caret to the prompt's next field: the next of its own
// typed fields, or the next of the record's fields, showing its value.
func (e *MapEditor) tabPrompt() {
	if t := e.prompt.typed; t != nil {
		for step := 1; step < len(t.fields); step++ {
			if i := (e.prompt.field + step) % len(t.fields); t.fields[i].types() {
				e.focusTyped(i)
				return
			}
		}
		return
	}
	fields := e.promptFields()
	if len(fields) == 0 {
		return
	}
	if e.prompt.open() {
		e.prompt.field = (e.prompt.field + 1) % len(fields)
		e.prompt.path = fieldInput(fields[e.prompt.field])
		e.prompt.list, e.prompt.gridTop = nil, 0
	}
	e.message = ""
}

// fieldRows are the rows of the prompt's typed fields in their order.
func (e *MapEditor) fieldRows() []popupRow {
	var rows []popupRow
	for i, f := range e.prompt.typed.fields {
		if !f.stands {
			rows = append(rows, e.typedRow(i))
		}
	}
	return rows
}

// typedRow is the edit row of typed field i, or its switch row.
func (e *MapEditor) typedRow(i int) popupRow {
	f := e.prompt.typed.fields[i]
	row := popupRow{Kind: popupEdit, Label: e.word(f.label)}
	if f.help != "" {
		row.Help = e.word(f.help)
	}
	if len(f.values) > 0 {
		row.Kind, row.Value = popupSwitch, f.values[f.value]
		return row
	}
	row.Value = e.typedText(i)
	if i == e.prompt.field {
		row.Focus = true
		if f := e.bodyFont(); f != nil {
			row.Caret = f.Advance(row.Value)
		}
	}
	return row
}
