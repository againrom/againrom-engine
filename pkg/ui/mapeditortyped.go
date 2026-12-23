package ui

// A prompt with typed fields of its own hands them over as data, and Tab, the
// caret and the typing rule are read from it. e.prompt.field names the field
// with the caret, whose text is e.prompt.path, so paste and selection are the
// prompt's one edit field.

// typedField is one such field: the key of its label's words and its rule.
type typedField struct {
	label  string
	number bool // takes a number only
	stands bool // shows no row and takes no caret
}

// typedFields are a prompt's fields and the text of each while the caret
// stands in another.
type typedFields struct {
	fields []typedField
	text   []string
	// clears drops the message line when the caret moves: the window says
	// its refusal there.
	clears bool
}

// kindFields are the fields every prompt of kind k types, nil for a kind that
// brings its own or types none of this sort.
func kindFields(k promptKind) *typedFields {
	if k == promptNewMode {
		return &typedFields{fields: []typedField{{label: "editor.newmap.height", number: true}}, text: []string{""}}
	}
	return nil
}

// typedText is field i's text as typed.
func (e *MapEditor) typedText(i int) string {
	if i == e.prompt.field {
		return e.prompt.path
	}
	return e.prompt.typed.text[i]
}

// focusTyped moves the caret to typed field i.
func (e *MapEditor) focusTyped(i int) {
	t := e.prompt.typed
	t.text[e.prompt.field] = e.prompt.path
	if t.clears && i != e.prompt.field {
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
			if i := (e.prompt.field + step) % len(t.fields); !t.fields[i].stands {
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

// typedRow is the edit row of typed field i.
func (e *MapEditor) typedRow(i int) popupRow {
	row := popupRow{Kind: popupEdit, Label: e.word(e.prompt.typed.fields[i].label), Value: e.typedText(i)}
	if i == e.prompt.field {
		row.Focus = true
		if f := e.bodyFont(); f != nil {
			row.Caret = f.Advance(row.Value)
		}
	}
	return row
}
