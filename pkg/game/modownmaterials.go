package game

import (
	"fmt"
	"slices"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/locale"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/words"
)

// ownMaterial is a material a mod adds (DIV-7503): the row that adds it, its
// number among the mods' materials and the shipped material it starts from.
type ownMaterial struct {
	row          mod.FactorRow
	number, base int
}

func (m ownMaterial) place() int { return data.OwnMaterial(m.number, m.base) }

// addedMaterials numbers the materials of rows in load order, after the first
// held numbers.
func addedMaterials(rows []mod.FactorRow, t *mapload.Table, held int) []ownMaterial {
	var out []ownMaterial
	for i, r := range rows {
		out = append(out, ownMaterial{row: r, number: held + i + 1, base: max(0, scaleIndex(t.Materials, r.Base, data.ShopMaterials))})
	}
	return out
}

// layOwn is the materials t with own among them, each with the factors of its
// base.
func layOwn(t data.ScaleTable, own []ownMaterial) (data.ScaleTable, bool) {
	var entries []data.OwnMaterialEntry
	for _, m := range own {
		entries = append(entries, data.OwnMaterialEntry{Number: m.number, Base: m.base, Key: m.row.Added})
	}
	return data.WithOwnMaterials(t, entries)
}

// ownMaterialItems are the entries of the materials in the mods' item list,
// which a save's mark names an item's own material by.
func ownMaterialItems(own []ownMaterial) []mapload.ModItem {
	var out []mapload.ModItem
	for _, m := range own {
		x := mapload.ModItem{Mod: m.row.Mod, Key: m.row.Added, Own: uint16(m.number), MaterialPlace: m.place()}
		if len(m.row.Words) > 0 {
			x.Word = m.row.Words[0]
		}
		out = append(out, x)
	}
	return out
}

// ownPairs are the mods' own materials rec's row takes by tier: each where raw,
// the row's masks, takes its base, unless a [[material]] row says otherwise.
func (rec itemRecord) ownPairs(raw []byte, t *mapload.Table) (out [data.CodeShapes][]int) {
	for material := range data.Materials(t.Materials) {
		if data.OwnNumber(material) == 0 {
			continue
		}
		base := data.BaseMaterial(material)
		for shape := range out {
			takes := data.MaskOf(raw, shape)&(1<<uint(base)) != 0 ||
				rec.adds(mod.ItemArmour) && shape == data.ModItemShape && base == data.ModItemMaterial
			if said, ok := rec.said[itemPair{shape, material}]; ok {
				takes = said
			}
			if takes {
				out[shape] = append(out[shape], material)
			}
		}
	}
	return out
}

func rowRaw(c data.Collection, row int) []byte {
	if m := maskTable(c); m != nil {
		return m.EntryRaw(row)
	}
	return nil
}

// layOwnMaterials gives the mods' own materials to the shipped rows of c no mod
// wrote.
func layOwnMaterials(c *itemClass, t *mapload.Table) {
	for row := 1; row < c.base.Len(); row++ {
		if _, written := c.rows[row]; written || c.base.EntryName(row) == "" {
			continue
		}
		own := itemRecord{}.ownPairs(rowRaw(c.base, row), t)
		if slices.ContainsFunc(own[:], func(m []int) bool { return len(m) > 0 }) {
			c.rows[row] = data.OverlayRow{Name: c.base.EntryName(row), Params: c.base.EntryParams(row), Own: own}
		}
	}
}

// ownMaterialPairs names every pair of an own material the rows of c take and
// lists its pictures: those its [[material]] row of stated gives, else the base
// pair's, else those of another pair of the row.
func (f *FrontEnd) ownMaterialPairs(c *itemClass, own []ownMaterial, stated map[int]map[itemPair]mod.ItemRow, pictures map[string][]byte,
	shown func(modID, file string, line int, name string) (string, error)) ([]pairPicture, error) {
	t := f.Table
	namer := newMaterialNamer(t.Names, t.Materials, f.textSelector())
	var out []pairPicture
	for row := 1; row < c.base.Len(); row++ {
		class := c.shop(c.base.EntryParams(row))
		for shape := range data.CodeShapes {
			for _, material := range data.OwnMaterialsOf(c.base, row, shape) {
				m := own[int(data.OwnNumber(material))-1]
				code := data.ComposeItemCode(material, class, shape, row)
				base := data.ItemCode(code.Word())
				p := pairPicture{code: code, src: mod.Source{Mod: m.row.Mod, File: m.row.File, Line: m.row.Line},
					what: fmt.Sprintf("%s row %q tier %q material %q", c.name, c.base.EntryName(row), t.Shapes.EntryName(shape), m.row.Added)}
				p.sheets = append(append([]data.ItemCode{base}, c.pairCodes(row)...), data.ComposeItemCode(data.ModItemMaterial, class, data.ModItemShape, row))
				p.from = p.sheets
				name, line := "", m.row.FieldLine("name")
				if pair, ok := stated[row][itemPair{shape, material}]; ok {
					p.src, name = mod.Source{Mod: pair.Mod, File: pair.File, Line: pair.Line}, pair.Name
					var err error
					if pair.Sprite != "" {
						if p.icon, err = modItemSprite(pair.Mod, pair.File, pair.SpriteLine, pair.Dir, pair.Sprite, pictures); err != nil {
							return nil, err
						}
					}
					if p.doll, err = modItemDolls(pair, pictures, p.doll); err != nil {
						return nil, err
					}
					if name != "" {
						line = pair.NameLine
					}
				}
				src := m.row
				if name == "" {
					name = namer.name(itemName(base, t), base, m.row.Words)
				} else {
					src.Mod, src.File = p.src.Mod, p.src.File
				}
				text, err := shown(src.Mod, src.File, line, name)
				if err != nil {
					return nil, err
				}
				t.Names[code] = text
				out = append(out, p)
			}
		}
	}
	return out, nil
}

// materialNamer finds where the install's item names spell a material: the
// words by which the names of one row and tier differ from material to
// material. An English name holds the table's own name of it.
type materialNamer struct {
	table    data.ScaleTable
	selector int
	// words counts, by material, the words that spell it in the names.
	words map[int]map[string]int
	// before is the place of the material among the words of a row's and a
	// tier's names that spell it before the item.
	before map[data.ItemCode]int
}

func newMaterialNamer(names data.ItemNames, table data.ScaleTable, selector int) materialNamer {
	n := materialNamer{table: table, selector: selector, words: map[int]map[string]int{}, before: map[data.ItemCode]int{}}
	rows := map[data.ItemCode]*[data.ShopMaterials][]string{}
	for code, name := range names {
		if text, ok := decodeSaveLabel(name, selector); ok && code.Own() == 0 && code.Family().Equipment() {
			key := namedPair(code)
			if rows[key] == nil {
				rows[key] = &[data.ShopMaterials][]string{}
			}
			rows[key][code.A()] = strings.Fields(text)
		}
	}
	for key, by := range rows {
		for material, name := range by {
			at, size := 0, 0
			for _, other := range by {
				if a, s := differing(name, other); s > size {
					at, size = a, s
				}
			}
			if size == 0 {
				continue
			}
			if n.words[material] == nil {
				n.words[material] = map[string]int{}
			}
			n.words[material][strings.Join(name[at:at+size], " ")]++
			if was, ok := n.before[key]; at+size < len(name) && (!ok || at < was) {
				n.before[key] = at
			}
		}
	}
	return n
}

// namedPair is code without its material.
func namedPair(code data.ItemCode) data.ItemCode { return code & 0xfff }

// differing is the one run of words of name other has none of; size is 0 for
// none, for several and for a name with no word of other.
func differing(name, other []string) (at, size int) {
	if len(other) == 0 {
		return 0, 0
	}
	last := -1
	for i, w := range name {
		if slices.Contains(other, w) {
			continue
		}
		if size > 0 && last != i-1 {
			return 0, 0
		}
		if size == 0 {
			at = i
		}
		size, last = size+1, i
	}
	if size == len(name) {
		return 0, 0
	}
	return at, size
}

// spelled is the run of words of name that spells material; size is 0 for none.
func (n materialNamer) spelled(name []string, material int) (at, size int) {
	find := func(words []string) int {
		for i := 0; len(words) > 0 && i+len(words) <= len(name); i++ {
			if slices.Equal(name[i:i+len(words)], words) {
				return i
			}
		}
		return -1
	}
	if words := strings.Fields(n.table.EntryName(material)); find(words) >= 0 {
		return find(words), len(words)
	}
	best, count := "", 0
	for words, c := range n.words[material] {
		if find(strings.Fields(words)) >= 0 && (c > count || c == count && (len(words) > len(best) || len(words) == len(best) && words < best)) {
			best, count = words, c
		}
	}
	if count == 0 {
		return 0, 0
	}
	words := strings.Fields(best)
	return find(words), len(words)
}

// name is the name of the pair base with the word of forms in the place of its
// material. A material the name spells after the item, as a Russian name does
// two of leather, gives way to the word before it; a name that spells none
// takes the word first.
func (n materialNamer) name(shipped string, base data.ItemCode, forms []string) string {
	text, ok := decodeSaveLabel(shipped, n.selector)
	if !ok {
		text = shipped
	}
	name := strings.Fields(text)
	at, size := n.spelled(name, base.A())
	rest := slices.Concat(name[:at], name[at+size:])
	of := name[at:]
	if at > 0 && at+size == len(name) {
		at = min(n.before[namedPair(base)], len(rest))
		of = rest
	}
	word := forms[0]
	if g := wordForm(of, n.selector); g < len(forms) {
		word = forms[g]
	}
	return strings.Join(slices.Insert(rest, at, word), " ")
}

// wordForm is the place among a material's forms the words ask for: 0
// masculine, 1 feminine, 2 neuter, 3 plural, by the ending of the first
// adjective, else of the first word. Other words ask for the first. The endings
// are rows of the install language's word table, the four places parted by |.
func wordForm(name []string, selector int) int {
	language, _ := locale.BySelector(selector)
	book := words.For(language.Entry)
	place := func(word, endings string) (int, bool) {
		for g, list := range strings.Split(endings, "|") {
			if slices.ContainsFunc(strings.Fields(list), func(e string) bool { return strings.HasSuffix(strings.ToLower(word), e) }) {
				return g, true
			}
		}
		return 0, false
	}
	adjective := book.Text("item.material.adjective_endings")
	for _, w := range name {
		if g, ok := place(w, adjective); ok {
			return g
		}
	}
	if len(name) > 0 {
		if g, ok := place(name[0], book.Text("item.material.noun_endings")); ok {
			return g
		}
	}
	return 0
}
