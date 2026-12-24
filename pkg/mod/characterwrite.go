package mod

import "strconv"

func writeCharacters(rel string, source []byte, d Data) ([]byte, error) {
	look := func(string) (string, bool) { return "-", true }
	return writeRowFile(source, d.Characters, rowFile[CharacterData]{
		file:  rel,
		parse: func(b []byte) (CharacterData, error) { return ParseCharacters("", rel, b, look, "") },
		rows:  characterSourceRows,
	})
}

func characterSourceRows(d CharacterData) ([]sourceRow, error) {
	return sourceRowsOf(d.Rows, func(c CharacterRow) int { return c.Line }, func(c CharacterRow, p *rowPairs) sourceRow {
		p.some("target", c.Target)
		p.some("key", c.Key)
		p.some("row", c.Row)
		p.some("name", c.NameKey)
		p.some("kind", c.Kind)
		if c.Face != 0 {
			p.number("face", int(c.Face))
		}
		if len(c.Strip) != 0 {
			p.texts("strip", c.Strip)
		}
		for i, key := range AdjustStats {
			if c.Stats[i] != 0 {
				p.number(key, int(c.Stats[i]))
			}
		}
		if c.Weapon != nil {
			p.text("weapon", *c.Weapon)
		}
		if c.Shield != nil {
			p.text("shield", *c.Shield)
		}
		if c.Armour != nil {
			p.texts("armour", c.Armour)
		}
		if len(c.Pack) != 0 {
			p.texts("pack", c.Pack)
		}
		if c.Gold != 0 {
			p.number("gold", int(c.Gold))
		}
		if c.Off || c.OffLine != 0 {
			p.raw(OffField, strconv.FormatBool(c.Off))
		}
		return sourceRow{table: "character", identity: c.Target + "\x00" + c.Key}
	})
}
