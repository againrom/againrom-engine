package ui

import "fmt"

// InspectionModSave is implemented by edits whose host saves into a mod
// folder. While ModTarget names a mod, Save (Ctrl+S) writes the map to the
// path the mod's mission entry for it names instead of asking for a new path.
type InspectionModSave interface {
	ModTarget() string
	SaveIntoMod() (string, error)
}

// modSave is the mod save of the open document, when its host names a mod.
func (e *MapEditor) modSave() (InspectionModSave, bool) {
	if !e.editable() {
		return nil, false
	}
	m, ok := Seam[InspectionModSave](e.doc.Edits)
	if !ok || m.ModTarget() == "" {
		return nil, false
	}
	return m, true
}

// saveIntoMod is Save into the host's mod, through the one save of the window.
func (e *MapEditor) saveIntoMod(m InspectionModSave) error {
	return e.saveWith(func() (string, error) {
		e.leave(leaveDrag | leavePick | leavePrompt)
		return m.SaveIntoMod()
	})
}

// saveHelp is the help line of the history and save keys; Save goes into the
// mod when one is named.
func (e *MapEditor) saveHelp() string {
	if m, ok := e.modSave(); ok {
		return fmt.Sprintf(e.plainWord("editor.keys.modsave"), m.ModTarget())
	}
	return e.word("editor.keys.save")
}
