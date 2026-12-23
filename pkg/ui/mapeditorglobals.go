package ui

import (
	"fmt"
	"slices"
	"strconv"
)

// firstGlobal is the text of the first global the mod declares for parameter
// k of item it, 0 when it declares none.
func (e *MapEditor) firstGlobal(condition bool, it wizItem, k int) string {
	for _, c := range e.registryChoices(condition, it, k, 0) {
		if c.Value != createChoice(ScriptGlobalParameter) && c.Value != 0 {
			return strconv.FormatInt(c.Value, 10)
		}
	}
	return "0"
}

// globalChoiceField reports that field f offers the choice that adds a global.
func (e *MapEditor) globalChoiceField(f int) bool {
	return e.offersCreate(f, ScriptGlobalParameter)
}

// offersCreate reports that field f offers the create choice of a script
// parameter kind.
func (e *MapEditor) offersCreate(f int, param uint32) bool {
	o := &e.obj
	return f >= 0 && f < len(o.fields) &&
		slices.ContainsFunc(o.fields[f].Choices, func(c InspectionChoice) bool { return c.Value == createChoice(param) })
}

// heldGlobals are the global numbers doc's script names.
func heldGlobals(doc *InspectionDocument) map[uint32]bool {
	had := map[uint32]bool{}
	if doc != nil && doc.Script != nil {
		for _, t := range doc.Script.Targets[ScriptGlobalParameter] {
			had[t.Value] = true
		}
	}
	return had
}

// addedGlobal is the global next names that had did not hold, nil when
// next names none.
func addedGlobal(next *InspectionDocument, had map[uint32]bool) *InspectionScriptTarget {
	if next == nil || next.Script == nil {
		return nil
	}
	targets := next.Script.Targets[ScriptGlobalParameter]
	var made *InspectionScriptTarget
	for i, t := range targets {
		if t.NewChoice != createChoice(ScriptGlobalParameter) && !had[t.Value] {
			made = &targets[i]
		}
	}
	return made
}

// globalNamed is the number of the global of the open map's mod named name.
func (e *MapEditor) globalNamed(name string) (int64, bool) {
	if e.doc == nil || e.doc.Script == nil {
		return 0, false
	}
	for _, t := range e.doc.Script.Targets[ScriptGlobalParameter] {
		if t.NewChoice == 0 && t.Name == name {
			return int64(t.Value), true
		}
	}
	return 0, false
}

// newGlobal adds a global to the mod through the Globals page's own adder
// and puts it in field f; the other global fields list it too. The page
// renames it.
func (e *MapEditor) newGlobal(f int) error {
	had := heldGlobals(e.doc)
	next, err := e.commandAddGlobal()
	if err != nil {
		e.obj.note = err.Error()
		return err
	}
	made := addedGlobal(next, had)
	if made == nil {
		return errNoEditHost
	}
	e.doc.Script.Targets[ScriptGlobalParameter] = next.Script.Targets[ScriptGlobalParameter]
	e.docWritten()
	o := &e.obj
	for i := range o.fields {
		if e.globalChoiceField(i) {
			cur, _ := strconv.ParseInt(o.buf[i], 10, 64)
			o.fields[i].Choices = e.parameterChoices(ScriptGlobalParameter, cur)
		}
	}
	o.buf[f] = strconv.FormatUint(uint64(made.Value), 10)
	o.note = fmt.Sprintf(e.word("editor.globals.added"), made.Name)
	return nil
}
