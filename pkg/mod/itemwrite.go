package mod

import (
	"slices"
	"strconv"
)

// writeItems is the items kind's writer: source made to hold d.Items, each
// record kept where it stands with its lines but for the fields it changes.
// A record the source does not hold, its Line zero, is appended.
func writeItems(_ string, source []byte, d Data) ([]byte, error) {
	lenient := func(string) (string, bool) { return "-", true }
	return writeRowFile(source, d.Items, rowFile[ItemData]{
		parse: func(b []byte) (ItemData, error) { return ParseItems("", ItemsFile, b, lenient, "") },
		rows:  itemSourceRows,
		file:  ItemsFile,
	})
}

// itemSourceRows is d's records as the row writer sees them, in their file
// order and a new record after them: an added row by its key, a change by
// the row it names and a material by its pair, a repeat numbered.
func itemSourceRows(d ItemData) ([]sourceRow, error) {
	const changeRank = int(ItemThing) + 1
	var out []placedRow
	for _, p := range d.Positions {
		w := placedRow{line: p.Line, rank: changeRank + 1, row: sourceRow{table: "position", identity: "position " + p.Key}}
		w.text("key", p.Key)
		w.text("name_en", p.English)
		w.text("name_ru", p.Russian)
		w.number("fighter", p.Fighter)
		w.number("mage", p.Mage)
		out = append(out, w)
	}
	for _, r := range d.Rows {
		w := placedRow{line: r.Line, rank: int(r.Kind), row: sourceRow{table: r.Kind.Table(), identity: r.Kind.Table() + " " + r.Key}}
		switch r.Kind {
		case ItemArmour:
			w.text("key", r.Key)
			w.text("name", r.NameKey)
			w.text("slot", r.Slot)
			w.number("defence", int(r.Defence))
			w.number("absorption", int(r.Absorption))
			w.number("weight", int(r.Weight))
			w.number("price", int(r.Price))
			w.text("stand-in", r.StandIn)
			switch r.Suit {
			case SuitFighter:
				w.text("for", "fighter")
			case SuitMage:
				w.text("for", "mage")
			}
			if r.Stock {
				w.raw("shop", "true")
			}
			w.some("sprite", r.Sprite)
			w.some("position", r.Position)
			w.some("figure", r.Figure)
			w.dolls(r)
		case ItemWeapon:
			w.text("key", r.Key)
			w.text("name", r.NameKey)
			w.text("base", r.Base)
			if len(r.Tiers) != 0 {
				w.texts("tiers", r.Tiers)
			}
			if len(r.Materials) != 0 {
				w.texts("materials", r.Materials)
			}
			w.some("sprite", r.Sprite)
			if r.NoShop {
				w.raw("shop", "false")
			}
			w.weapon(WeaponParams, r.Params)
		case ItemTreasure:
			w.text("key", r.Key)
			w.text("name", r.NameKey)
			w.number("price", int(r.Price))
			w.some("sprite", r.Sprite)
		case ItemThing:
			w.text("key", r.Key)
			w.text("name", r.NameKey)
			w.text("base", r.Base)
			w.text("tier", r.Tier)
			w.text("material", r.Material)
			w.some("bonus", r.Bonus)
			w.some("spell", r.Spell)
			for _, n := range []struct {
				key string
				v   int32
			}{{"power", r.Power}, {"chance", r.Chance}, {"price", r.Price}, {"number", r.Place}} {
				if n.v != 0 {
					w.number(n.key, int(n.v))
				}
			}
			w.some("sprite", r.Sprite)
			w.dolls(r)
		case ItemMaterial:
			w.text("item", r.Item)
			w.text("tier", r.Tier)
			w.text("material", r.Material)
			w.raw("allow", strconv.FormatBool(r.Allow))
			w.some("sprite", r.Sprite)
			w.some("name", r.NameKey)
			w.dolls(r)
			if r.NoShop {
				w.raw("shop", "false")
			}
			for _, k := range PairNumberKeys {
				if v, ok := r.Number(k.Key); ok {
					w.number(k.Key, int(v))
				}
			}
			w.row.identity, w.rank = "material "+r.Item+"\x00"+r.Tier+"\x00"+r.Material, changeRank+1
		}
		out = append(out, w)
	}
	for _, c := range d.Changes {
		w := placedRow{line: c.Line, rank: changeRank, row: sourceRow{table: "change", identity: "change " + c.Item}}
		w.text("item", c.Item)
		for _, f := range []struct {
			key string
			v   *int32
		}{{"defence", c.Defence}, {"absorption", c.Absorption}, {"weight", c.Weight}, {"price", c.Price}} {
			if f.v != nil {
				w.number(f.key, int(*f.v))
			}
		}
		w.weapon(ChangeParams(), c.Params)
		if c.Off != nil {
			w.raw("off", strconv.FormatBool(*c.Off))
		}
		out = append(out, w)
	}
	return placedRows(out)
}

// dolls adds the layer pictures an item or pair row gives.
func (p *rowPairs) dolls(r ItemRow) {
	for i, rel := range r.Doll {
		p.some(DollKey(i), rel)
	}
}

// weapon adds the weapon parameters of known a row gives.
func (p *rowPairs) weapon(known []WeaponParam, given []WeaponParamValue) {
	for _, wp := range known {
		if i := slices.IndexFunc(given, func(v WeaponParamValue) bool { return v.Key == wp.Key }); i >= 0 {
			p.raw(wp.Key, given[i].Text())
		}
	}
}
