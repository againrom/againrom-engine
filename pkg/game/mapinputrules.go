package game

import (
	"unicode"
	"unicode/utf8"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mod"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/ui"
)

func mapInputRule(codec alm.TextField) (int, func(rune) int) {
	limit := codec.Width
	if codec.Terminated {
		limit--
	}
	return limit, func(r rune) int {
		b, err := codec.Encode(string(r))
		if err != nil {
			return 0
		}
		return len(b)
	}
}

// metaTexts is the type-0 name and description fields of the open map's format.
func (s *mapInspectionEdits) metaTexts() (name, desc alm.MetaText) {
	if s.model == nil {
		return alm.MetaTexts(alm.FirstFormat)
	}
	return alm.MetaTexts(s.model.Format())
}

func (s *mapInspectionEdits) InputRule(scope string, kind ui.RecordKind, key string) (int, func(rune) int) {
	if scope == "metadata" {
		switch key {
		case "name":
			name, _ := s.metaTexts()
			return mapInputRule(name.Field)
		case "description":
			_, desc := s.metaTexts()
			return mapInputRule(desc.Field)
		}
	}
	if scope == "package" && key == "title" {
		return 1024, nil
	}
	if key == "name" {
		switch {
		case kind == ui.KindPlayer:
			return mapInputRule(alm.PlayerNameText)
		case kind.Scripted():
			return mapInputRule(alm.ScriptLabelText)
		}
	}
	if kind.Scripted() && scriptprofile.NodeTextKey(key) {
		return mapInputRule(alm.ScriptNodeText)
	}
	if scope != "pages" || key != "body" {
		return 0, nil
	}
	x := s.inspector
	selector := 0
	if x.font != nil {
		selector = x.font.Selector
	}
	return mod.MaxFileBytes, func(r rune) int {
		if unicode.IsControl(r) {
			return 0
		}
		if _, dropped := ModTextDropped([]byte(string(r)), selector); dropped {
			return 0
		}
		return utf8.RuneLen(r)
	}
}
