package game

import (
	"fmt"
	"os"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// A map's texts inside the map. The switch of the File menu and of the save
// window, off by default,
// makes the save write the page tree the text folder would hold into the
// Againrom texts record of an extended map, and no text folder; a folder
// already beside the map is left as it is. The record is not document
// state: the open takes it out of the model and turns the switch on when
// the map carried it, and each writer of the map's bytes puts it back from
// the pages of that moment. mod.Mission.ReadTexts reads it before the
// folders.

// TextsInside reports that the save writes the pages inside the map: the
// switch is on and the map is extended.
func (s *mapInspectionEdits) TextsInside() bool {
	return s.textsInside && s.model != nil && formOf(s.model).textsInside
}

// SetTextsInside turns the switch on or off. On an original map it answers
// the script form question: only an extended map holds the record.
func (s *mapInspectionEdits) SetTextsInside(on bool) (said error) {
	defer s.worded(&said)
	if on && s.model != nil && !formOf(s.model).textsInside {
		return &ui.ScriptFormNeeded{Why: words.For(s.inspector.menuLanguage()).Text("editor.save.textsinside.almx")}
	}
	s.textsInside = on
	return nil
}

// A closed map supplies its record directly. An open map collects its current pages.
func (s *mapInspectionEdits) withTexts(b []byte, record ...map[string][]byte) ([]byte, error) {
	if !s.TextsInside() {
		return b, nil
	}
	var pages map[string][]byte
	if len(record) > 0 && record[0] != nil {
		pages = record[0]
	} else {
		var err error
		pages, err = s.pagesForSave()
		if err != nil {
			return nil, err
		}
	}
	out, err := alm.AppendTextsRecord(b, pages)
	if err == nil && len(out) > mod.MaxFileBytes {
		return nil, fmt.Errorf(words.For(s.inspector.menuLanguage()).Text("editor.save.textsinside.size"), len(out), mod.MaxFileBytes)
	}
	return out, err
}

// mapBytesPurpose is what a map's bytes are written for.
type mapBytesPurpose int

const (
	// mapSave is the save form with the pages in the texts record: the
	// editor save and the workspace package.
	mapSave mapBytesPurpose = iota
	// mapSaveBare is the save form without the record: a test play and a
	// new map hold the pages elsewhere or none.
	mapSaveBare
	// mapDraft is the raw bytes with the record: a mod draft and the carry
	// of an open map into the mod.
	mapDraft
	// mapModFile is the raw bytes without the record: a mod's map file,
	// whose pages are written as folder files beside it.
	mapModFile
)

// mapBytesRow says how one purpose encodes the map and whether the record is
// written.
var mapBytesRow = [...]struct{ save, record bool }{
	mapSave:     {true, true},
	mapSaveBare: {true, false},
	mapDraft:    {false, true},
	mapModFile:  {false, false},
}

// mapBytes is the map's bytes for purpose. Every writer of the map's bytes
// asks it, and only it writes the texts record.
func (s *mapInspectionEdits) mapBytes(purpose mapBytesPurpose, record ...map[string][]byte) ([]byte, error) {
	row := mapBytesRow[purpose]
	b := s.model.Bytes()
	if row.save {
		var err error
		if b, err = s.model.SaveBytes(); err != nil {
			return nil, err
		}
	}
	if !row.record {
		return b, nil
	}
	return s.withTexts(b, record...)
}

func (s *mapInspectionEdits) textMapDraft() []byte {
	if s.openingMap != nil {
		return s.openingMap
	}
	if d := s.project0(); d != nil {
		return d.Files[d.ownMap()]
	}
	return nil
}

// sourceTexts reads the draft map record before the file on disk. When the
// setting is off and the draft has no record, the saved record still
// supplies the pages to move into the text folder.
func (s *mapInspectionEdits) sourceTexts() (pages map[string][]byte, held, fromDraft bool, err error) {
	if b := s.textMapDraft(); b != nil {
		if pages, held, err := alm.TextsOf(b); held || err != nil || !s.savedInside || s.TextsInside() {
			return pages, held, true, err
		}
	}
	path, ok := mapHostPath(ui.ParseMapSource(s.source), s.inspector.archives)
	if !ok {
		return nil, false, false, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, false, false, nil
	}
	pages, held, err = alm.TextsOf(b)
	return pages, held, false, err
}

// textsKept is the refusal of a save that would leave the pages the map's
// own file holds inside in neither the map nor its folder: nothing is
// written, and the answer names the cause.
func (s *mapInspectionEdits) textsKept(cause error) error {
	return fmt.Errorf(words.For(s.inspector.menuLanguage()).Text("editor.save.textsinside.kept"), cause)
}
