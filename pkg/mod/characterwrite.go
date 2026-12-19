package mod

import (
	"fmt"
	"strconv"
)

func writeCharacters(_ string, source []byte, d Data) ([]byte, error) {
	look := func(string) (string, bool) { return "-", true }
	return writeRowFile(source, d.Characters, rowFile[CharacterData]{
		parse:    func(b []byte) (CharacterData, error) { return ParseCharacters("", CharactersFile, b, look, "") },
		rows:     characterSourceRows,
		mismatch: CharactersFile + ": written characters do not read back as given",
	})
}

func characterSourceRows(d CharacterData) ([]sourceRow, error) {
	rows := make([]sourceRow, 0, len(d.Rows))
	lines := make([]int, 0, len(d.Rows))
	for _, c := range d.Rows {
		r := sourceRow{table: "character"}
		add := func(key, value string) error {
			if value == "" {
				return nil
			}
			q, err := writeString(value)
			if err != nil {
				return refuseIn("editor.mod.wrap.field", fmt.Errorf("%s: %w", key, err), err, key)
			}
			r.pairs = append(r.pairs, missionPair{key, q})
			return nil
		}
		for _, f := range []missionPair{{"target", c.Target}, {"key", c.Key}, {"row", c.Row}, {"name", c.NameKey}, {"kind", c.Kind}} {
			if err := add(f.key, f.value); err != nil {
				return nil, err
			}
		}
		if c.Face != 0 {
			r.pairs = append(r.pairs, missionPair{"face", strconv.Itoa(int(c.Face))})
		}
		if len(c.Strip) != 0 {
			q, err := writeStringList(c.Strip)
			if err != nil {
				return nil, refuseIn("editor.mod.wrap.field", fmt.Errorf("strip: %w", err), err, "strip")
			}
			r.pairs = append(r.pairs, missionPair{"strip", q})
		}
		for i, key := range AdjustStats {
			if c.Stats[i] != 0 {
				r.pairs = append(r.pairs, missionPair{key, strconv.Itoa(int(c.Stats[i]))})
			}
		}
		for _, f := range []struct {
			key   string
			value *string
		}{{"weapon", c.Weapon}, {"shield", c.Shield}} {
			if f.value != nil {
				if err := add(f.key, *f.value); err != nil {
					return nil, err
				}
				if *f.value == "" {
					r.pairs = append(r.pairs, missionPair{f.key, `""`})
				}
			}
		}
		for _, l := range []struct {
			key   string
			items []string
		}{{"armour", c.Armour}, {"pack", c.Pack}} {
			if l.items == nil || l.key == "pack" && len(l.items) == 0 {
				continue
			}
			q, err := writeStringList(l.items)
			if err != nil {
				return nil, refuseIn("editor.mod.wrap.field", fmt.Errorf("%s: %w", l.key, err), err, l.key)
			}
			r.pairs = append(r.pairs, missionPair{l.key, q})
		}
		if c.Gold != 0 {
			r.pairs = append(r.pairs, missionPair{"gold", strconv.Itoa(int(c.Gold))})
		}
		if c.Off {
			r.pairs = append(r.pairs, missionPair{OffField, "true"})
		}
		r.identity = c.Target + "\x00" + c.Key
		rows = append(rows, r)
		lines = append(lines, c.Line)
	}
	numberRows(rows, lines)
	return rows, nil
}
