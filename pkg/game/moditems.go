package game

import (
	"fmt"
	"slices"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/secondshop"
	"againrom/pkg/sim"
)

// maxItemRow is the highest row an item code can name: field D of the code is
// five bits wide, so each item table has room for rows 0 to 31.
const maxItemRow = 31

// maxTreasureRow is the highest carried row a treasure takes. A carried code
// spends its whole low byte on the row (ITEM-CODE-029); the second game's
// bag reads bit 7 of that byte as a book, so both games stop below it.
const maxTreasureRow = 0x7f

type modItemNumbers map[mapload.ModItemCounter]int

func treasureCode(row int) data.ItemCode {
	return data.ItemCode(data.ItemClassCarried<<8 | row)
}

// Carried rows that open the documents panel are reserved (ITEM-DOC-053).
func (next modItemNumbers) take(counter mapload.ModItemCounter) (int, bool) {
	row, last := next[counter], maxItemRow
	if counter == mapload.ModItemCounterCarried {
		last = maxTreasureRow
		for row <= last && data.RaisesDocuments(treasureCode(row)) {
			row++
		}
	}
	if row > last {
		return 0, false
	}
	next[counter] = row + 1
	return row, true
}

// treasureIcon is the inventory picture a treasure's sprite gives its code.
type treasureIcon struct {
	row  mod.ItemRow
	code data.ItemCode
	icon []byte
}

// itemClass is one of the three item tables a code's class field selects.
type itemClass struct {
	name string
	base data.Collection
	// shop is the code class a row of the table composes, as the shop walk
	// composes it.
	shop    data.ShopClass
	rows    map[int]data.OverlayRow
	counter mapload.ModItemCounter
}

func (c *itemClass) lookup(name string) int {
	return data.FindByName(c.base, name)
}

func itemFileError(modID, file string, line int, format string, args ...any) error {
	return fmt.Errorf("mod %q: %w", modID, &modItemFileError{file: file, line: line, msg: fmt.Sprintf(format, args...)})
}

type modItemFileError struct {
	file string
	line int
	msg  string
}

// Error names the file and the line; a declaration a file's name makes has
// no line, and only the file is named.
func (e *modItemFileError) Error() string {
	if e.line == 0 {
		return fmt.Sprintf("%s: %s", e.file, e.msg)
	}
	return fmt.Sprintf("%s:%d: %s", e.file, e.line, e.msg)
}

// counterpartDir is the figure directory of the same sex and the other class.
func counterpartDir(dir data.FigureDir) data.FigureDir {
	switch dir {
	case data.FigureDirManFighter:
		return data.FigureDirManMage
	case data.FigureDirManMage:
		return data.FigureDirManFighter
	case data.FigureDirWomanFighter:
		return data.FigureDirWomanMage
	}
	return data.FigureDirWomanFighter
}

// layerDepth is the layer placement as a ModItem carries it: negative under the
// anchor, positive over it, zero for an ordinary item.
func layerDepth(layer string) int8 {
	switch layer {
	case mod.LayerUnder:
		return mapload.LayerUnder
	case mod.LayerOver:
		return mapload.LayerOver
	}
	return 0
}

// resolveStandIn reads the stand-in of an item: an original item of the same
// slot, named as the item tables name it with an optional shape and material
// before it ("Soft Mail", "Hard Leather Soft Mail"). Without a shape and a
// material the first combination the row's own masks allow is taken, so the
// stand-in is an item the shipped game makes.
func resolveStandIn(r mod.ItemRow, class *itemClass, t *mapload.Table) (data.ItemCode, int, error) {
	return resolveOriginalItem(r, class, t, "stand-in", r.StandIn, r.StandInLine, r.SlotNo)
}

// resolveFigure reads the figure of an item: an original armour item of any
// slot whose worn picture the item is drawn with.
func resolveFigure(r mod.ItemRow, armors *itemClass, t *mapload.Table) (data.ItemCode, error) {
	code, _, err := resolveOriginalItem(r, armors, t, "figure", r.Figure, r.FigureLine, 0)
	return code, err
}

// resolveOriginalItem finds the original item a name stands for in class. A
// slot number other than zero is the slot the item must be worn in.
func resolveOriginalItem(r mod.ItemRow, class *itemClass, t *mapload.Table, what, name string, line, slotNo int) (data.ItemCode, int, error) {
	bad := func(format string, args ...any) error {
		return itemFileError(r.Mod, r.File, line, "%s %q: %s", what, name, fmt.Sprintf(format, args...))
	}
	rest := strings.Join(strings.Fields(name), " ")
	prefix := func(n string) bool {
		return n != "" && len(rest) > len(n) && data.SameName(rest[:len(n)+1], n+" ")
	}
	shape, material := -1, -1
	for i := 0; i < t.Shapes.Len(); i++ {
		if n := t.Shapes.EntryName(i); prefix(n) {
			shape, rest = i, rest[len(n)+1:]
			break
		}
	}
	best := 0
	for i := 0; i < t.Materials.Len() && i < data.ShopMaterials; i++ {
		if n := t.Materials.EntryName(i); len(n) > best && prefix(n) {
			material, best = i, len(n)
		}
	}
	if material >= 0 {
		rest = rest[best+1:]
	}
	row := class.lookup(rest)
	if row == 0 {
		return 0, 0, bad("the %s table has no row named %q", class.name, rest)
	}
	if class.name == "armour" && slotNo != 0 {
		p := class.base.EntryParams(row)
		if len(p) <= 4 || int(p[4]) != slotNo {
			return 0, 0, bad("%q is not an item of the %s slot", rest, r.Slot)
		}
	}
	masks, ok := class.base.(data.MaskTable)
	if !ok {
		return 0, 0, bad("the %s table carries no material masks", class.name)
	}
	mask := data.ItemMasks(masks, row)
	pick := func(s, m int) bool {
		return s >= 0 && s < data.ShopShapes && m >= 0 && mask[s]&(1<<uint(m)) != 0
	}
	switch {
	case shape < 0 && material < 0:
	search:
		for s := 0; s < data.ShopShapes; s++ {
			for m := 0; m < data.ShopMaterials; m++ {
				if pick(s, m) {
					shape, material = s, m
					break search
				}
			}
		}
	case shape < 0:
		for s := 0; s < data.ShopShapes && shape < 0; s++ {
			if pick(s, material) {
				shape = s
			}
		}
	case material < 0:
		for m := 0; m < data.ShopMaterials && material < 0; m++ {
			if pick(shape, m) {
				material = m
			}
		}
	}
	if !pick(shape, material) {
		return 0, 0, bad("the game never makes %q in that shape and material", rest)
	}
	slotField := slotNo
	if slotField == 0 {
		slotField = int(class.base.EntryParams(row)[4])
	}
	return data.ComposeItemCode(material, slotField, shape, row), row, nil
}

// checkItemNumbers resolves the code through the tables the game reads and
// refuses an item whose numbers the table cannot state exactly.
func checkItemNumbers(r mod.ItemRow, code data.ItemCode, t *mapload.Table) error {
	var defence, absorption, weight int32
	shapes, materials := data.InstallScale(t.Shapes), data.InstallScale(t.Materials)
	if r.SlotNo == 2 {
		s, err := data.ShieldFromCode(code, shapes, materials, t.Shields)
		if err != nil {
			return itemFileError(r.Mod, r.File, r.Line, "the item does not resolve: %v", err)
		}
		defence, absorption, weight = s.Defence, s.Absorption, s.Weight
	} else {
		a, err := data.ArmorFromCode(code, shapes, materials, t.Armors)
		if err != nil {
			return itemFileError(r.Mod, r.File, r.Line, "the item does not resolve: %v", err)
		}
		defence, absorption, weight = a.Defence, a.Absorption, a.Weight
	}
	for _, c := range []struct {
		name      string
		got, want int32
	}{{"defence", defence, r.Defence}, {"absorption", absorption, r.Absorption}, {"weight", weight, r.Weight}} {
		if c.got != c.want {
			return itemFileError(r.Mod, r.File, r.Line, "the item table cannot state %s %d for this item; it holds %d", c.name, c.want, c.got)
		}
	}
	return nil
}

// modStockPolicy is one game's profile of the mods' stocked items: the
// categories its shop carries, the shelf a first-game shop puts them on, and
// the stocking's draw policy. A stocking with restocks zero offers every
// carried item; a later one offers each with the chance a row of a pool of
// pool rows has of appearing in one generation (DIV-1862), decided by a hash
// of seed and the item code, so it takes no draw.
type modStockPolicy struct {
	// carries are the categories placed; nil places a stocked item of any.
	carries  []secondshop.Kind
	shelf    ShopShelf
	seed     int64
	restocks uint64
	pool     int
}

// secondModStock is the second game's profile: its shop carries the mods'
// stocked armour and shields at every fill, each filed by its record's
// placement. A mod's weapon row is rolled with the shipped rows instead.
var secondModStock = modStockPolicy{carries: []secondshop.Kind{secondshop.Armor, secondshop.Shield}}

// firstModStock is the first game's profile at one stocking: every stocked
// item on the armour shelf, offered by the chance of the shipped plain armour
// pool of pool rows.
func firstModStock(seed int64, restocks uint64, pool int) modStockPolicy {
	return modStockPolicy{shelf: ShelfArmour, seed: seed, restocks: restocks, pool: pool}
}

// modStocked is one mod item a shop places: its own code and unit price, and
// the second game's shop item of one unit, whose Table is its category (zero
// when the code names no item in the bag's form).
type modStocked struct {
	Code  uint16
	Price int32
	Item  secondshop.Item
}

// shelfItem is one unit of it on a first-game shelf, of the armour kind.
func (m modStocked) shelfItem() ShopItem {
	return shopItemFromInstance(sim.ItemInstance{Code: m.Code, Kind: 1, Price: m.Price}, 1)
}

// modStock is the one reader of the mods' stocked items for both games'
// shops: each merged mod item that asks for a shop place, read once and
// classified once, kept when p carries its category and offers it at this
// stocking, in the order the mods added them.
func modStock(t *mapload.Table, p modStockPolicy) []modStocked {
	if t == nil {
		return nil
	}
	var out []modStocked
	for _, m := range t.Mods.Items {
		if !m.Stock {
			continue
		}
		it, ok := secondshop.Stocked(m.Code, m.Price)
		if !ok {
			it = secondshop.Item{}
		}
		if p.carries != nil && !slices.Contains(p.carries, it.Table) || !modStockOffered(p.seed, p.restocks, m.Code, p.pool) {
			continue
		}
		out = append(out, modStocked{Code: m.Code, Price: m.Price, Item: it})
	}
	return out
}

// modStockChance is the chance that one given row of a pool of poolSize rows is
// among the draws of one generation: 1 - (1 - 1/poolSize)^draws, by repeated
// multiplication so every platform rounds alike.
func modStockChance(poolSize, draws int) float64 {
	if poolSize <= 1 || draws <= 0 {
		return 1
	}
	miss := 1.0
	for i := 0; i < draws; i++ {
		miss = float64(miss * (1 - 1/float64(poolSize)))
	}
	return 1 - miss
}

func modStockOffered(seed int64, restocks uint64, code uint16, poolSize int) bool {
	if restocks == 0 {
		return true
	}
	h := uint64(seed)
	for _, b := range []byte{byte(code), byte(code >> 8), 0x6d} {
		h ^= uint64(b)
		h *= 1099511628211
	}
	h ^= h >> 29
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 32
	return float64(h>>11)/float64(1<<53) < modStockChance(poolSize, shopShelfDraws[ShelfArmour])
}
