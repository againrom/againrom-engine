package ui

import (
	"fmt"
	"strconv"
	"strings"
)

// Relief is the settings of the random heights as the host takes them: one
// hill or hollow per Cells cells, a radius of SizeFrom..SizeTo cells and a
// change of HeightFrom..HeightTo, Hollows per cent of them down, a flat step
// or a smooth fall-off, over the present heights or an even height, within
// Low..High, or the noise alone: Noise a new map's, Jitter that of the
// original editor's command over a whole map. The host owns the defaults and
// the bounds.
type Relief struct {
	Cells                int
	SizeFrom, SizeTo     int
	HeightFrom, HeightTo int
	Hollows              int
	Step, FromEven       bool
	Even, Low, High      int
	Noise                bool
	Jitter               bool
}

// reliefFields are the window's rows, every setting of Relief: the key of
// its words and the number it holds, or the switch and its two values' keys.
var reliefFields = [...]struct {
	key    string
	at     func(*Relief) *int
	on     func(*Relief) *bool
	values [2]string
}{
	{key: "cells", at: func(r *Relief) *int { return &r.Cells }},
	{key: "sizefrom", at: func(r *Relief) *int { return &r.SizeFrom }},
	{key: "sizeto", at: func(r *Relief) *int { return &r.SizeTo }},
	{key: "heightfrom", at: func(r *Relief) *int { return &r.HeightFrom }},
	{key: "heightto", at: func(r *Relief) *int { return &r.HeightTo }},
	{key: "hollows", at: func(r *Relief) *int { return &r.Hollows }},
	{key: "shape", on: func(r *Relief) *bool { return &r.Step }, values: [2]string{"smooth", "step"}},
	{key: "start", on: func(r *Relief) *bool { return &r.FromEven }, values: [2]string{"present", "even"}},
	{key: "even", at: func(r *Relief) *int { return &r.Even }},
	{key: "low", at: func(r *Relief) *int { return &r.Low }},
	{key: "high", at: func(r *Relief) *int { return &r.High }},
	{key: "kind", on: func(r *Relief) *bool { return &r.Jitter }, values: [2]string{"hills", "noise"}},
}

// reliefDefaultsButton is the place of the button between Apply and Cancel.
const reliefDefaultsButton = 1

// reliefPrompt is what the random heights window holds: its typed fields,
// the refusal it shows and the document its last Apply made.
type reliefPrompt struct {
	*typedFields
	note  string
	after *InspectionDocument
}

func (p *reliefPrompt) set(r Relief) {
	p.note = ""
	for i, f := range reliefFields {
		if f.on == nil {
			p.text[i] = strconv.Itoa(*f.at(&r))
			continue
		}
		p.fields[i].value = 0
		if *f.on(&r) {
			p.fields[i].value = 1
		}
	}
}

// openRelief opens the random heights window on the settings the brush state
// keeps, the host's defaults until the first Apply.
func (e *MapEditor) openRelief(h InspectionWholeMap) {
	r := h.ReliefDefaults()
	if e.brush.reliefSet {
		r = e.brush.relief
	}
	typed := &typedFields{text: make([]string, len(reliefFields))}
	for _, f := range reliefFields {
		label := "editor.relief." + f.key
		field := typedField{label: label, help: label + ".help", number: f.at != nil}
		if f.on != nil {
			field.values = []string{e.word(label + "." + f.values[0]), e.word(label + "." + f.values[1])}
		}
		typed.fields = append(typed.fields, field)
	}
	p := &reliefPrompt{typedFields: typed}
	p.set(r)
	e.openPrompt(editorPrompt{kind: promptRelief, relief: p, typed: typed, path: p.text[0]})
}

func (e *MapEditor) reliefSpec() popupSpec {
	p := e.prompt.relief
	var notes []string
	if p.note != "" {
		notes = []string{p.note}
	}
	return e.questionSpec(question{title: e.word("editor.prompt.randomheights"), help: e.word("editor.relief.help"),
		rows: e.fieldRows(), notes: notes, state: p.note == "",
		buttons: []string{e.word("editor.relief.apply"), e.word("editor.relief.defaults"), e.word("editor.button.cancel")}})
}

// reliefDefaults puts the host's defaults back.
func (e *MapEditor) reliefDefaults() {
	if h, ok := e.wholeMapHost(); ok {
		p := e.prompt.relief
		p.set(h.ReliefDefaults())
		e.prompt.path, e.input = p.text[e.prompt.field], editorInputState{}
	}
}

// reliefApply lays a new relief with the window's settings and keeps the
// window open. When nothing else edited the map since this window's last
// Apply, that relief is undone first, so the new one replaces it. A setting
// the host refuses changes nothing and the window says why.
func (e *MapEditor) reliefApply() error {
	p := e.prompt.relief
	var r Relief
	for i, f := range reliefFields {
		if f.on != nil {
			*f.on(&r) = p.fields[i].value != 0
			continue
		}
		v, err := strconv.Atoi(strings.TrimSpace(e.typedText(i)))
		if err != nil {
			p.note = fmt.Sprintf(e.word("editor.relief.nonumber"), e.word(p.fields[i].label))
			return nil
		}
		*f.at(&r) = v
	}
	h, ok := e.wholeMapHost()
	if !ok {
		return nil
	}
	if err := h.CheckRelief(r); err != nil {
		p.note = err.Error()
		return nil
	}
	if p.after != nil && e.doc == p.after {
		if _, err := e.commandHistory(false); err != nil {
			p.note = err.Error()
			return err
		}
	}
	before := e.doc
	if _, err := e.commandRandomize(wholeMap{Heights: true, Relief: r}); err != nil {
		p.note = err.Error()
		return err
	}
	p.note, p.after = "", nil
	if e.doc != before {
		p.after = e.doc
	}
	e.brush.relief, e.brush.reliefSet = r, true
	e.noteSelection(e.word("editor.random.heightsdone"), nil)
	return nil
}
