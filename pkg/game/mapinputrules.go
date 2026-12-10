package game

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/textinput"
	"againrom/pkg/mapedit"
	"againrom/pkg/mod"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/ui"
)

// fontTextCodec is the install's input codec as a record text byte table.
type fontTextCodec struct{ selector int }

func (c fontTextCodec) Encode(s string) ([]byte, error) {
	b, err := textinput.EncodeText(s, c.selector, textinput.Refuse)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", alm.ErrFieldUnencodable, err)
	}
	return []byte(b), nil
}

func (c fontTextCodec) Decode(b []byte) string {
	var out strings.Builder
	for _, v := range b {
		r, ok := textinput.DecodeByte(v, c.selector)
		if !ok {
			r = utf8.RuneError
		}
		out.WriteRune(r)
	}
	return out.String()
}

func (x *MapInspector) openModel(b []byte) (*mapedit.Editor, error) {
	model, err := mapedit.New(b)
	if err != nil {
		return nil, err
	}
	model.SetTextCodec(rowFor(model).text.codec(x.textSelector()))
	return model, nil
}

func (x *MapInspector) listedMapName(raw string) string {
	table := editRows[alm.FormatNamed(x.installGame().Edition().MapFormat)].text
	return alm.MapNameText.In(table.codec(x.textSelector())).Decode([]byte(raw))
}

func (fontTextCodec) codec(selector int) alm.TextCodec { return fontTextCodec{selector} }

// fieldTable keeps each record text in its field's own table under every
// text selector: no codec, so Windows-1251.
type fieldTable struct{}

func (fieldTable) codec(int) alm.TextCodec { return nil }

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
	text := func(f alm.TextField) alm.TextField { return f }
	if s.model != nil {
		text = s.model.TextField
	}
	if key == "name" {
		switch {
		case kind == ui.KindPlayer:
			return mapInputRule(text(alm.PlayerNameText))
		case kind.Scripted():
			return mapInputRule(text(alm.ScriptLabelText))
		}
	}
	if kind.Scripted() && scriptprofile.NodeTextKey(key) {
		return mapInputRule(text(alm.ScriptNodeText))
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
