package ui

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// A variable's number and name are asked in one prompt: where a list offers
// New variable, beside a row that names one, and in the variable's window.

// variablePrompt is what a promptVariableLabel holds. Its typed field 0 is
// the number and 1 the name.
type variablePrompt struct {
	register uint32 // the variable named
	fresh    bool   // a new variable
	fixed    bool   // the number stands and only the name is asked
	into     int    // the open window's field that takes the number, -1 none
}

const (
	variableNumberRow = iota
	variableNameRow
)

// variableNameRunes is the longest name the labels file takes.
const variableNameRunes = 64

// askVariable opens the prompt with the caret in the name.
func (e *MapEditor) askVariable(p variablePrompt, number uint32, name string) {
	typed := &typedFields{clears: true,
		fields: []typedField{{label: "editor.labels.number", number: true, stands: p.fixed}, {label: "editor.labels.name"}},
		text:   []string{strconv.FormatUint(uint64(number), 10), ""}}
	e.openPrompt(editorPrompt{kind: promptVariableLabel, field: variableNameRow, path: name, variable: &p, typed: typed})
}

// variableTexts are the prompt's number and name as typed.
func (e *MapEditor) variableTexts() (number, name string) {
	return e.typedText(variableNumberRow), e.typedText(variableNameRow)
}

// variablePromptRows are the prompt's rows: the number unless it stands, and
// the name. The one with the caret wraps to the window.
func (e *MapEditor) variablePromptRows(s *popupSpec, text int) {
	number, name := e.typedRow(variableNumberRow), e.typedRow(variableNameRow)
	s.LabelWidth = 80
	if body := e.bodyFont(); body != nil {
		s.LabelWidth = max(body.Advance(number.Label), body.Advance(name.Label)) + 12
	}
	typed := e.promptInputRows(text - s.LabelWidth)
	if len(typed) > 0 {
		typed[0].Label = e.typedRow(e.prompt.field).Label
	}
	if e.prompt.field == variableNumberRow {
		s.Rows = append(typed, name)
		return
	}
	if !e.prompt.typed.fields[variableNumberRow].stands {
		s.Rows = append(s.Rows, number)
	}
	s.Rows = append(s.Rows, typed...)
}

// acceptVariable writes the prompt's number and name: into the open window,
// which Apply writes, or as an edit of its own. A refusal keeps the prompt.
func (e *MapEditor) acceptVariable() error {
	p := e.prompt.variable
	text, name := e.variableTexts()
	name = strings.TrimSpace(name)
	n, err := strconv.ParseUint(strings.TrimSpace(text), 10, 32)
	switch {
	case err != nil || n > math.MaxInt32:
		e.message = fmt.Sprintf(e.word("editor.variables.badnumber"), math.MaxInt32)
		return nil
	case p.fresh && (e.variableTaken(uint32(n)) || e.draftNames(uint32(n), p.into)):
		e.message = fmt.Sprintf(e.word("editor.variables.numbertaken"), n)
		return nil
	case utf8.RuneCountInString(name) > variableNameRunes:
		e.message = fmt.Sprintf(e.word("editor.labels.bad"), variableNameRunes)
		return nil
	}
	number := uint32(n)
	if p.into < 0 {
		register := p.register
		if p.fresh {
			register = number
		}
		write := func() error {
			_, _, err := e.commandLabelVariable(register, number, name)
			return err
		}
		if err := write(); err != nil {
			if !e.askScriptForm(err, func() {
				if err := write(); err != nil {
					e.message = err.Error()
				}
			}) {
				e.message = err.Error()
			}
			return nil
		}
		e.leave(leavePrompt)
		e.selectVariable(number)
		return nil
	}
	e.leave(leavePrompt)
	o := &e.obj
	if p.into >= len(o.buf) {
		return nil
	}
	if o.names == nil {
		o.names = map[uint32]string{}
	}
	o.names[number] = name
	o.buf[p.into] = strconv.FormatUint(n, 10)
	for i := range o.fields {
		if e.offersCreate(i, ScriptVariableParameter) {
			value, _ := strconv.ParseInt(strings.TrimSpace(o.buf[i]), 10, 64)
			o.fields[i].Choices = e.parameterChoices(ScriptVariableParameter, value)
		}
	}
	return nil
}

// variableTaken reports a number in use on the map, by a variable or a once
// reply, or typed in the open window.
func (e *MapEditor) variableTaken(number uint32) bool {
	if _, typed := e.obj.names[number]; typed {
		return true
	}
	return e.doc != nil && e.doc.Script != nil && slices.Contains(e.doc.Script.Taken, number)
}

// draftNames reports that a variable field of the open window other than into
// holds number: a new variable is none of theirs. into is -1 for no field.
func (e *MapEditor) draftNames(number uint32, into int) bool {
	if into < 0 {
		return false
	}
	text := strconv.FormatUint(uint64(number), 10)
	for i := range e.obj.fields {
		if i != into && i < len(e.obj.buf) && e.offersCreate(i, ScriptVariableParameter) && strings.TrimSpace(e.obj.buf[i]) == text {
			return true
		}
	}
	return false
}

// freshVariable is the number a new variable for field into has unless
// another is typed.
func (e *MapEditor) freshVariable(into int) uint32 {
	number := uint32(0)
	for _, t := range e.doc.Script.Targets[ScriptVariableParameter] {
		if t.NewChoice != 0 {
			number = t.Value
		}
	}
	for n := number; n > 0; n-- {
		if !e.variableTaken(n) && !e.draftNames(n, into) {
			return n
		}
	}
	for e.variableTaken(number) || e.draftNames(number, into) {
		number++
	}
	return number
}

// variableDefault is the variable a new row names: the map's first, else the
// next new one.
func (e *MapEditor) variableDefault() int64 {
	for _, t := range e.doc.Script.Targets[ScriptVariableParameter] {
		if t.NewChoice == 0 {
			return int64(t.Value)
		}
	}
	return int64(e.freshVariable(-1))
}

// newVariable asks the number and the name of the new variable field f takes.
func (e *MapEditor) newVariable(f int) error {
	e.askVariable(variablePrompt{fresh: true, into: f}, e.freshVariable(f), "")
	return nil
}

func (e *MapEditor) variableChoiceField(f int) bool {
	return e.offersCreate(f, ScriptVariableParameter)
}

// nameVariable asks the name of the variable field f names.
func (e *MapEditor) nameVariable(f int) {
	n, err := strconv.ParseUint(strings.TrimSpace(e.obj.buf[f]), 10, 32)
	if err != nil {
		_ = e.newVariable(f)
		return
	}
	name, typed := e.obj.names[uint32(n)]
	if !typed {
		name = e.doc.Script.Labels[uint32(n)]
	}
	e.askVariable(variablePrompt{register: uint32(n), fixed: true, into: f}, uint32(n), name)
}

// variableChoices are the variables a field offers: the map's, those typed in
// the open window, and New variable last.
func (e *MapEditor) variableChoices(value int64) []InspectionChoice {
	title := func(n uint32, name string) string {
		if name == "" {
			return fmt.Sprintf(e.word("editor.scripts.variable"), n)
		}
		return fmt.Sprintf("%d: %s", n, name)
	}
	var out, last []InspectionChoice
	listed := map[uint32]bool{}
	for _, t := range e.doc.Script.Targets[ScriptVariableParameter] {
		text := t.ChoiceText()
		if name, typed := e.obj.names[t.Value]; typed && t.NewChoice == 0 {
			text = title(t.Value, name)
		}
		if t.NewChoice != 0 {
			last = append(last, InspectionChoice{Value: t.ChoiceValue(), Label: text})
			continue
		}
		listed[t.Value] = true
		out = append(out, InspectionChoice{Value: int64(t.Value), Label: text})
	}
	for _, n := range slices.Sorted(maps.Keys(e.obj.names)) {
		if !listed[n] {
			listed[n] = true
			out = append(out, InspectionChoice{Value: int64(n), Label: title(n, e.obj.names[n])})
		}
	}
	if n := uint32(value); int64(n) == value && !listed[n] {
		out = append(out, InspectionChoice{Value: value, Label: title(n, "")})
	}
	return append(out, last...)
}

// renames are the names typed in the open window for variables the map has.
func (e *MapEditor) renames() map[uint32]string {
	out := map[uint32]string{}
	for _, v := range e.scriptVariables() {
		if name, typed := e.obj.names[v.register]; typed && name != v.label {
			out[v.register] = name
		}
	}
	return out
}

// withNames runs edit with names, those typed in the window it writes, given
// to the host: the variables edit leaves on the map take them in its step.
func (e *MapEditor) withNames(names map[uint32]string, edit func() error) error {
	if host, ok := e.variableLabels(); ok && len(names) > 0 {
		host.NameVariables(names)
		defer host.NameVariables(nil)
	}
	return edit()
}

// writeRenames writes names, each a variable the map has, as edits.
func (e *MapEditor) writeRenames(names map[uint32]string) error {
	for _, n := range slices.Sorted(maps.Keys(names)) {
		if _, _, err := e.commandLabelVariable(n, n, names[n]); err != nil {
			return err
		}
	}
	return nil
}

// variableArgs are the name_variable tool's arguments, nil for one not given.
type variableArgs struct {
	Number int64
	To     *int64
	Name   *string
}

func (e *MapEditor) decodeNameVariable(raw json.RawMessage) (variableArgs, error) {
	a, err := decodeArgs[variableArgs](raw, editorCommandArgs("name_variable"))
	if err != nil {
		return a, err
	}
	if a.To == nil {
		a.To = &a.Number
	}
	for _, n := range []int64{a.Number, *a.To} {
		if n < 0 || n > math.MaxInt32 {
			return a, fmt.Errorf(e.plainWord("editor.variables.badnumber"), math.MaxInt32)
		}
	}
	return a, nil
}

func (e *MapEditor) commandNameVariable(a variableArgs) (editorChange, error) {
	if e.doc == nil || e.doc.Script == nil {
		return editorChange{}, errNoEditHost
	}
	name := e.doc.Script.Labels[uint32(a.Number)]
	if a.Name != nil {
		name = *a.Name
	}
	ch, _, err := e.commandLabelVariable(uint32(a.Number), uint32(*a.To), name)
	return ch, err
}

func (e *MapEditor) decodeMoveVariables(raw json.RawMessage) (struct{}, error) {
	return decodeArgs[struct{}](raw, nil)
}

// moveVariables is the report's button: the variables it names move to free
// cells as one edit, and the map is checked again.
func (e *MapEditor) moveVariables() {
	if _, err := e.commandMoveVariables(); err != nil {
		if !e.askScriptForm(err, e.moveVariables) {
			e.message = err.Error()
		}
		return
	}
	if c, ok := e.checker(); ok {
		rows := c.Report()
		e.openReport(rows, e.checkReportTitle(rows), nil)
		e.report.outcome = e.word("editor.report.checked")
	}
}

// cellText is the detail of variable v whose cell is not its number.
func (e *MapEditor) cellText(v scriptVariableView) string {
	if v.cell == v.register {
		return ""
	}
	return fmt.Sprintf(" ("+e.word("editor.variables.cell")+")", v.cell)
}
