package ui

import (
	"fmt"
	"image"
	"strconv"
	"strings"
)

// Relief is the settings of the random heights as the host takes them: one
// hill or hollow per Cells cells, a radius of SizeFrom..SizeTo cells and a
// change of HeightFrom..HeightTo, Hollows per cent of them down, a flat step
// or a smooth fall-off, over the present heights or an even height, within
// Low..High. The host owns the defaults and the bounds.
type Relief struct {
	Cells                int
	SizeFrom, SizeTo     int
	HeightFrom, HeightTo int
	Hollows              int
	Step, FromEven       bool
	Even, Low, High      int
}

// reliefNumbers are the window's number fields: the key of its words and the
// setting it holds.
var reliefNumbers = [...]struct {
	key string
	at  func(*Relief) *int
}{
	{"cells", func(r *Relief) *int { return &r.Cells }},
	{"sizefrom", func(r *Relief) *int { return &r.SizeFrom }},
	{"sizeto", func(r *Relief) *int { return &r.SizeTo }},
	{"heightfrom", func(r *Relief) *int { return &r.HeightFrom }},
	{"heightto", func(r *Relief) *int { return &r.HeightTo }},
	{"hollows", func(r *Relief) *int { return &r.Hollows }},
	{"even", func(r *Relief) *int { return &r.Even }},
	{"low", func(r *Relief) *int { return &r.Low }},
	{"high", func(r *Relief) *int { return &r.High }},
}

// The window's rows that switch between two values stand before the even
// height, after the hills' numbers.
const (
	reliefShapeRow = -1
	reliefStartRow = -2
)

var reliefRows = [...]int{0, 1, 2, 3, 4, 5, reliefShapeRow, reliefStartRow, 6, 7, 8}

// The window's buttons.
const (
	reliefApplyButton = iota
	reliefDefaultsButton
	reliefCancelButton
)

// reliefPrompt is what the random heights window holds: the switches, the
// numbers as typed (the focused one is the prompt's path), the refusal it
// shows and the document its last Apply made.
type reliefPrompt struct {
	r     Relief
	text  [len(reliefNumbers)]string
	note  string
	after *InspectionDocument
}

func (p *reliefPrompt) set(r Relief) {
	p.r, p.note = r, ""
	for i, n := range reliefNumbers {
		p.text[i] = strconv.Itoa(*n.at(&r))
	}
}

// openRelief opens the random heights window on the settings the brush state
// keeps, the host's defaults until the first Apply.
func (e *MapEditor) openRelief(h InspectionWholeMap) {
	r := h.ReliefDefaults()
	if e.brush.reliefSet {
		r = e.brush.relief
	}
	p := &reliefPrompt{}
	p.set(r)
	e.openPrompt(editorPrompt{kind: promptRelief, relief: p, path: p.text[0]})
}

// reliefFocus moves the typing to number field i.
func (e *MapEditor) reliefFocus(i int) {
	p := e.prompt.relief
	p.text[e.prompt.field] = e.prompt.path
	e.prompt.field, e.prompt.path = i, p.text[i]
	e.input = editorInputState{}
}

func (e *MapEditor) reliefSpec() popupSpec {
	p := e.prompt.relief
	var rows []popupRow
	for _, k := range reliefRows {
		if k < 0 {
			key, on := "shape", p.r.Step
			values := [2]string{"editor.relief.shape.smooth", "editor.relief.shape.step"}
			if k == reliefStartRow {
				key, on = "start", p.r.FromEven
				values = [2]string{"editor.relief.start.present", "editor.relief.start.even"}
			}
			value := values[0]
			if on {
				value = values[1]
			}
			rows = append(rows, popupRow{Kind: popupSwitch, Label: e.word("editor.relief." + key), Value: e.word(value), Help: e.word("editor.relief." + key + ".help")})
			continue
		}
		key := reliefNumbers[k].key
		row := popupRow{Kind: popupEdit, Label: e.word("editor.relief." + key), Value: p.text[k], Help: e.word("editor.relief." + key + ".help")}
		if k == e.prompt.field {
			row.Value, row.Focus = e.prompt.path, true
			if f := e.bodyFont(); f != nil {
				row.Caret = f.Advance(row.Value)
			}
		}
		rows = append(rows, row)
	}
	var notes []string
	if p.note != "" {
		notes = []string{p.note}
	}
	return e.questionSpec(question{title: e.word("editor.prompt.randomheights"), help: e.word("editor.relief.help"),
		rows: rows, notes: notes, state: p.note == "",
		buttons: []string{e.word("editor.relief.apply"), e.word("editor.relief.defaults"), e.word("editor.button.cancel")}})
}

// reliefPress is a press on the window: a number takes the typing, a switch
// switches, and the buttons apply, restore the defaults or leave.
func (e *MapEditor) reliefPress(at image.Point) {
	s, _ := e.promptSpec()
	part, n := layoutPopup(s, e.font, e.bodyFont()).hit(at)
	p := e.prompt.relief
	switch {
	case part == popupClose || part == popupButton && n == reliefCancelButton:
		e.cancelPopup()
	case part == popupButton && n == reliefApplyButton:
		_ = e.reliefApply()
	case part == popupButton && n == reliefDefaultsButton:
		if h, ok := e.wholeMapHost(); ok {
			p.set(h.ReliefDefaults())
			e.prompt.path, e.input = p.text[e.prompt.field], editorInputState{}
		}
	case part == popupRowControl && n >= 0 && n < len(reliefRows):
		switch k := reliefRows[n]; k {
		case reliefShapeRow:
			p.r.Step = !p.r.Step
		case reliefStartRow:
			p.r.FromEven = !p.r.FromEven
		default:
			e.reliefFocus(k)
		}
	}
}

// reliefApply lays a new relief with the window's settings and keeps the
// window open. When nothing else edited the map since this window's last
// Apply, that relief is undone first, so the new one replaces it. A setting
// the host refuses changes nothing and the window says why.
func (e *MapEditor) reliefApply() error {
	p := e.prompt.relief
	p.text[e.prompt.field] = e.prompt.path
	r := p.r
	for i, n := range reliefNumbers {
		v, err := strconv.Atoi(strings.TrimSpace(p.text[i]))
		if err != nil {
			p.note = fmt.Sprintf(e.word("editor.relief.nonumber"), e.word("editor.relief."+n.key))
			return nil
		}
		*n.at(&r) = v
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
	p.r, p.note, p.after = r, "", nil
	if e.doc != before {
		p.after = e.doc
	}
	e.brush.relief, e.brush.reliefSet = r, true
	e.noteSelection(e.word("editor.random.heightsdone"), nil)
	return nil
}
