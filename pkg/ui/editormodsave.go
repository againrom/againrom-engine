package ui

import "fmt"

// InspectionModSave is implemented by edits whose host saves into a mod
// folder. ModTarget is the mod the open map is a map of, empty for a map of
// none. SaveMapInMod writes the map and its texts there; SaveIntoMod writes
// the whole mod.
type InspectionModSave interface {
	ModTarget() string
	SaveMapInMod() (string, error)
	SaveIntoMod() (string, error)
}

// InspectionModSaveWithout is implemented by edits whose host saves the whole
// mod but the open maps of left, which stay unsaved.
type InspectionModSaveWithout interface {
	SaveIntoModWithout(left []InspectionEdits) (string, error)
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

// saveModAlone is Save with no map open: the save of the open mod, or of the
// new mod the mod window's fields describe, and then the step the
// unsaved-changes question held. A save that is refused or leaves changes keeps
// the mod open.
func (e *MapEditor) saveModAlone() error {
	then := e.saveThen
	e.saveThen = nil
	if e.homeMod() != "" {
		if err := e.saveMod(); err != nil {
			return err
		}
	} else if e.modDirty() {
		if err := e.openModWindow(); err != nil {
			return err
		}
		if err := e.modSetField("package", "save", ""); err != nil {
			e.message = err.Error()
			return err
		}
	}
	if e.modConfirm != "" || e.modDirty() {
		return nil
	}
	return e.leaveSaved(then)
}

// saveHelp is the help line of the history and save keys; Save goes into the
// mod when one is named.
func (e *MapEditor) saveHelp() string {
	if m, ok := e.modSave(); ok {
		return fmt.Sprintf(e.plainWord("editor.keys.modsave"), m.ModTarget())
	}
	return e.word("editor.keys.save")
}
