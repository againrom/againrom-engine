package mod

import "strings"

// Fighter and Mage name the first drawing step the picture precedes.
// The opaque pixels of its doll sheet are the pointer region.
type WearPosition struct {
	Source
	Key, English, Russian string
	Fighter, Mage, Slot   int
}

func CommonPositions() []WearPosition {
	return []WearPosition{
		{Key: "underwear", Fighter: 12, Mage: 12},
		{Key: "trousers", Fighter: 12, Mage: 12},
		{Key: "gambeson", Fighter: 7, Mage: 7},
		{Key: "cloak", Fighter: 6, Mage: 6},
	}
}

func readPosition(id, file string, t tomlTable) (WearPosition, error) {
	r := WearPosition{Source: Source{Mod: id, File: file, Line: t.line}}
	for _, p := range t.pairs {
		switch p.key {
		case "key":
			r.Key = p.val.str
		case "name_en":
			r.English = p.val.str
		case "name_ru":
			r.Russian = p.val.str
		case "fighter", "mage":
			if p.val.kind != tomlInt || p.val.num < 1 || p.val.num > 12 || p.val.num == 3 {
				return r, &ItemFileError{File: file, Line: p.line, Msg: p.key + " must name a drawing step from 1 to 12, not the unused 3"}
			}
			if p.key == "fighter" {
				r.Fighter = int(p.val.num)
			} else {
				r.Mage = int(p.val.num)
			}
		default:
			return r, &ItemFileError{File: file, Line: p.line, Msg: "unknown position field " + p.key}
		}
	}
	if !ValidRecordKey(r.Key) || strings.TrimSpace(r.English) == "" || strings.TrimSpace(r.Russian) == "" || r.Fighter == 0 || r.Mage == 0 {
		return r, &ItemFileError{File: file, Line: t.line, Msg: "position needs key, name_en, name_ru, fighter and mage"}
	}
	return r, nil
}

func (d ItemData) PositionTable() (map[string]WearPosition, []Override, error) {
	var patches []Patch[string, WearPosition]
	for _, r := range d.Positions {
		patches = append(patches, Patch[string, WearPosition]{Source: r.Source, Key: r.Key, Fields: []PatchField{{Name: "position", Line: r.Line}}, Apply: func(p *WearPosition) { *p = r }})
	}
	l, err := Merge("position", CommonPositions(), func(p WearPosition) string { return p.Key }, patches, d.Order, nil)
	if err != nil {
		return nil, nil, err
	}
	out := map[string]WearPosition{}
	for i, p := range l.Records {
		p.Slot = 13 + i
		if p.Slot > 255 {
			return nil, nil, &ItemFileError{File: p.File, Line: p.Line, Msg: "too many wear positions"}
		}
		out[p.Key] = p
	}
	for _, r := range d.Rows {
		if r.Position != "" && out[r.Position].Slot == 0 {
			return nil, nil, &ItemFileError{File: r.File, Line: r.Line, Msg: "unknown wear position " + r.Position}
		}
	}
	return out, l.Overrides, nil
}
