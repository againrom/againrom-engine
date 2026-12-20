package mod

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
)

// writeItems is the items kind's writer: source made to hold d.Items, each
// record kept where it stands with its lines but for the fields it changes.
// A record the source does not hold, its Line zero, is appended.
func writeItems(_ string, source []byte, d Data) ([]byte, error) {
	lenient := func(string) (string, bool) { return "-", true }
	return writeRowFile(source, d.Items, rowFile[ItemData]{
		parse:    func(b []byte) (ItemData, error) { return ParseItems("", ItemsFile, b, lenient, "") },
		rows:     itemSourceRows,
		mismatch: ItemsFile + ": the written records do not read back as the records given",
	})
}

// itemSourceRows is d's records as the row writer sees them, in their file
// order and a new record after them: an added row by its key, a change by
// the row it names and a material by its pair, a repeat numbered.
func itemSourceRows(d ItemData) ([]sourceRow, error) {
	type record struct {
		line, rank int
		row        sourceRow
	}
	const changeRank = int(ItemTreasure) + 1
	var out []record
	var firstErr error
	str := func(key, value string) string {
		if firstErr != nil {
			return ""
		}
		q, err := writeString(value)
		if err != nil {
			firstErr = refuseIn("editor.mod.wrap.field", fmt.Errorf("%s: %w", key, err), err, key)
			return ""
		}
		return q
	}
	num := func(v int32) string { return strconv.Itoa(int(v)) }
	opt := func(pairs []missionPair, key, value string) []missionPair {
		if value != "" {
			pairs = append(pairs, missionPair{key, str(key, value)})
		}
		return pairs
	}
	for _, r := range d.Rows {
		var pairs []missionPair
		identity, rank := r.Kind.Table()+" "+r.Key, int(r.Kind)
		switch r.Kind {
		case ItemArmour:
			pairs = []missionPair{{"key", str("key", r.Key)}, {"name", str("name", r.NameKey)}, {"slot", str("slot", r.Slot)},
				{"defence", num(r.Defence)}, {"absorption", num(r.Absorption)}, {"weight", num(r.Weight)}, {"price", num(r.Price)},
				{"stand-in", str("stand-in", r.StandIn)}}
			switch r.Suit {
			case SuitFighter:
				pairs = append(pairs, missionPair{"for", str("for", "fighter")})
			case SuitMage:
				pairs = append(pairs, missionPair{"for", str("for", "mage")})
			}
			if r.Stock {
				pairs = append(pairs, missionPair{"shop", "true"})
			}
			pairs = opt(pairs, "sprite", r.Sprite)
			pairs = opt(pairs, "layer", r.Layer)
			if r.Layer != "" && r.Anchor != r.Slot {
				pairs = opt(pairs, "anchor", r.Anchor)
			}
			pairs = opt(pairs, "figure", r.Figure)
			pairs = dollPairs(pairs, r, opt)
		case ItemWeapon:
			pairs = []missionPair{{"key", str("key", r.Key)}, {"name", str("name", r.NameKey)}, {"base", str("base", r.Base)}}
			pairs = opt(pairs, "sprite", r.Sprite)
			for _, wp := range WeaponParams {
				if i := slices.IndexFunc(r.Params, func(v WeaponParamValue) bool { return v.Key == wp.Key }); i >= 0 {
					pairs = append(pairs, missionPair{wp.Key, r.Params[i].Text()})
				}
			}
		case ItemTreasure:
			pairs = []missionPair{{"key", str("key", r.Key)}, {"name", str("name", r.NameKey)}, {"price", num(r.Price)}}
			pairs = opt(pairs, "sprite", r.Sprite)
		case ItemMaterial:
			pairs = []missionPair{{"item", str("item", r.Item)}, {"tier", str("tier", r.Tier)}, {"material", str("material", r.Material)}, {"allow", strconv.FormatBool(r.Allow)}}
			pairs = opt(pairs, "sprite", r.Sprite)
			pairs = opt(pairs, "name", r.NameKey)
			pairs = dollPairs(pairs, r, opt)
			if r.NoShop {
				pairs = append(pairs, missionPair{"shop", "false"})
			}
			for _, k := range PairNumberKeys {
				if v, ok := r.Number(k.Key); ok {
					pairs = append(pairs, missionPair{k.Key, num(v)})
				}
			}
			identity, rank = "material "+r.Item+"\x00"+r.Tier+"\x00"+r.Material, changeRank+1
		}
		if firstErr != nil {
			return nil, firstErr
		}
		out = append(out, record{r.Line, rank, sourceRow{table: r.Kind.Table(), identity: identity, pairs: pairs}})
	}
	for _, c := range d.Changes {
		pairs := []missionPair{{"item", str("item", c.Item)}}
		if firstErr != nil {
			return nil, firstErr
		}
		for _, f := range []struct {
			key string
			v   *int32
		}{{"defence", c.Defence}, {"absorption", c.Absorption}, {"weight", c.Weight}, {"price", c.Price}} {
			if f.v != nil {
				pairs = append(pairs, missionPair{f.key, num(*f.v)})
			}
		}
		for _, wp := range ChangeParams() {
			if i := slices.IndexFunc(c.Params, func(v WeaponParamValue) bool { return v.Key == wp.Key }); i >= 0 {
				pairs = append(pairs, missionPair{wp.Key, c.Params[i].Text()})
			}
		}
		if c.Off != nil {
			pairs = append(pairs, missionPair{"off", strconv.FormatBool(*c.Off)})
		}
		out = append(out, record{c.Line, changeRank, sourceRow{table: "change", identity: "change " + c.Item, pairs: pairs}})
	}
	slices.SortStableFunc(out, func(a, b record) int {
		if (a.line == 0) != (b.line == 0) {
			if a.line == 0 {
				return 1
			}
			return -1
		}
		if a.line == 0 {
			return cmp.Compare(a.rank, b.rank)
		}
		return cmp.Compare(a.line, b.line)
	})
	rows, lines := make([]sourceRow, len(out)), make([]int, len(out))
	for i, r := range out {
		rows[i], lines[i] = r.row, r.line
	}
	numberRows(rows, lines)
	return rows, nil
}

// dollPairs appends the layer pictures an item or pair row gives.
func dollPairs(pairs []missionPair, r ItemRow, opt func([]missionPair, string, string) []missionPair) []missionPair {
	for i, rel := range r.Doll {
		pairs = opt(pairs, DollKey(i), rel)
	}
	return pairs
}
