package game

import (
	"cmp"
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/intmath"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
)

// The items page's grid keys: the chosen base and cell, which write
// nothing, and the edits of the chosen cell and base.
const (
	itemsSlotKey    = "slot"
	itemsBaseKey    = "base"
	itemsGridKey    = "cells"
	itemsCellSprite = "cell.sprite"
	itemsCellPrefix = "cell."
	itemsCellOff    = "cell.off"
	itemsCellNum    = "cell.num."
	itemsCellShop   = "cell.shop"
	itemsBaseChange = "base.change"
	// itemsOther owns the records of an item neither the install nor the
	// mod has.
	itemsOther = "other"
)

// itemCellValue is the grid's choice value of the cell at tier shape and
// material: the cells counted from 1 row by row, a row a material.
func itemCellValue(shape, material int) int { return material*data.ShopShapes + shape + 1 }

// recordPair is the tier and material of material record m in the scales of t;
// false for one they lack.
func recordPair(t *mapload.Table, m mod.ItemRow) (itemPair, bool) {
	p := itemPair{scaleIndex(t.Shapes, m.Tier, data.ShopShapes), materialPlace(t.Materials, m.Material)}
	return p, p.shape >= 0 && p.material >= 0
}

// itemRecordCell is the grid cell of material record m by the scales of t;
// 0 for a tier or material the grid has no place of.
func itemRecordCell(t *mapload.Table, m mod.ItemRow) int {
	p, ok := recordPair(t, m)
	if !ok {
		return 0
	}
	return itemCellValue(p.shape, p.material)
}

// itemTables are the tables under the open mod with the materials d, its
// draft, adds: the items page and its grid count by them.
func (x *MapInspector) itemTables(d mod.Data) *mapload.Table {
	t, rows := x.contextBase().table, d.Factors.AddedMaterials()
	if t == nil || len(rows) == 0 {
		return t
	}
	held := 0
	for i := range data.Materials(t.Materials) {
		held = max(held, int(data.OwnNumber(i)))
	}
	own := addedMaterials(rows, t, held)
	materials, ok := layOwn(t.Materials, own)
	if !ok {
		return t
	}
	n := *t
	n.Materials, n.Mods.Items = materials, slices.Concat(t.Mods.Items, ownMaterialItems(own))
	return &n
}

// tables are itemTables of the page's draft.
func (at *fieldAt) tables() *mapload.Table {
	return once(at, "tables", func() *mapload.Table { return at.x.itemTables(*at.d) })
}

// materialText is material i of t by its word.
func (x *MapInspector) materialText(t *mapload.Table, i int) string {
	return materialText(x.nameWord, t, i)
}

func materialText(word func(string) string, t *mapload.Table, i int) string {
	if n := data.OwnNumber(i); n != 0 {
		if m, ok := mapload.MaterialItem(t, n); ok {
			return cmp.Or(m.Word, m.Key)
		}
	}
	return scaleText(word, "material", t.Materials, i)
}

// itemCellOf is the tier and material of the grid cell v.
func itemCellOf(v int) (shape, material int) {
	return (v - 1) % data.ShopShapes, (v - 1) / data.ShopShapes
}

// itemRecordOwner is the base a change or material record of the item
// named name belongs to.
func itemRecordOwner(items mod.ItemData, install []installItem, name string) string {
	for _, k := range []mod.ItemKind{mod.ItemWeapon, mod.ItemArmour} {
		if items.Find(k, name) >= 0 {
			return k.Table() + ":" + name
		}
	}
	if it, ok := installFind(install, name); ok {
		return "install:" + it.name
	}
	return itemsOther
}

// itemBase is one thing the items page's base choice offers: id names it
// as itemRecordOwner does, label and block are its choice and folder, it
// the install row whose masks and figure sheets it has (for an added weapon
// the row it copies, for an added armour ownArmourItem), key the added row's
// key ("" for an install row) and sprite its picture; grid marks a base its
// grid shows.
type itemBase struct {
	id, label, block, key, sprite string
	it                            installItem
	// held states each own material of an added weapon row held by materials.
	held          itemPairs
	grid          bool
	filled, total int
	icon          *image.RGBA
}

// recordItem is the name a material record of b spells its item with.
func (b itemBase) recordItem() string {
	if b.key != "" {
		return b.key
	}
	return b.it.name
}

// ownArmour reports that b is an armour or shield row the mod adds.
func (b itemBase) ownArmour() bool { return b.key != "" && b.it.table != "weapon" }

// ownArmourItem is the grid's row of the armour or shield row r a mod adds:
// its table and slot, its own item the one pair it starts with (the
// reference pair, which the item layer makes of the row itself), and the
// picture of its stand-in.
func ownArmourItem(r mod.ItemRow, install []installItem) installItem {
	it := installItem{table: "armour", shown: itemPlaceName(r.Name, r.Key), class: r.SlotNo, code: installOf(install, r.StandIn).code}
	if r.SlotNo == data.ShieldShopClass(nil) {
		it.table = "shield"
	}
	it.masks[data.ModItemShape] = 1 << data.ModItemMaterial
	return it
}

// itemGridSize is the tiers and materials the grid shows: the masks' and
// the scales' fewer, and each material the mods add.
func itemGridSize(t *mapload.Table) (tiers, materials int) {
	if t == nil || t.Shapes == nil || t.Materials == nil {
		return 0, 0
	}
	for range data.Materials(t.Materials) {
		materials++
	}
	return min(data.ShopShapes, t.Shapes.Len()), materials
}

// itemPairs are the pairs an item has.
type itemPairs map[itemPair]bool

// itemGridMasks are the pairs of base b in the grid of t as the game ships
// them and after the mod's material records of it, taken in file order as the
// item layer takes them. A material the mods add stands where its base stands.
func itemGridMasks(b itemBase, items mod.ItemData, t *mapload.Table) (shipped, now itemPairs) {
	shipped, now = itemPairs{}, itemPairs{}
	said := itemPairs{}
	for _, m := range items.Of(mod.ItemMaterial) {
		if p, ok := recordPair(t, m); ok && sameItemRow(items, m.Item, b.recordItem()) {
			said[p] = m.Allow
		}
	}
	tiers, _ := itemGridSize(t)
	for shape := range tiers {
		for material := range data.Materials(t.Materials) {

			p, base := itemPair{shape, material}, data.BaseMaterial(material)
			has := b.it.masks[shape]&(1<<uint(base)) != 0
			if allow, ok := said[itemPair{shape, base}]; ok && base != material {
				has = allow
			}
			if held, ok := b.held[p]; ok {
				has = held
			}
			shipped[p], now[p] = has, has
			if allow, ok := said[p]; ok {
				now[p] = allow
			}
		}
	}
	return shipped, now
}

// itemFilled is the number of the pairs that stand.
func itemFilled(pairs itemPairs) int {
	n := 0
	for _, has := range pairs {
		if has {
			n++
		}
	}
	return n
}

// installKindName is the kind's singular name of install item it: the
// editor's caption for the kind of the install row's material-free name,
// else that name.
func (x *MapInspector) installKindName(it installItem) string {
	return itemKindName(x.nameWord, it.name)
}

func itemKindName(word func(string) string, raw string) string {
	name := vfs.DecodeText([]byte(raw))
	key := data.RowKey(name)
	if id := "editor.item.kind.one." + key; key != "" {
		if caption := word(id); caption != id {
			return caption
		}
	}
	return itemGroupText(word, "kind", name, key)
}

// itemBases are the things of the items page's base choice: each install
// row by slot with the rows the mod adds to that slot, the weapon rows the
// game makes no item of, the mod's treasures, and the records of no base.
func (s *mapInspectionEdits) itemBases(items mod.ItemData, install []installItem, t *mapload.Table) []itemBase {
	x := s.inspector
	var out []itemBase
	count := func(b *itemBase) {
		if t == nil {
			return
		}
		_, now := itemGridMasks(*b, items, t)
		b.filled, b.total = itemFilled(now), len(now)
		b.label = fmt.Sprintf(x.word("editor.items.grid.count"), b.label, b.filled, b.total)
	}
	for _, slot := range mod.EquipmentSlots() {
		block := x.equipmentSlotLabel(slot.Name)
		for _, it := range install {
			if it.class != slot.Number || it.empty {
				continue
			}
			_, icon := s.ItemLook(it.code)
			b := itemBase{id: "install:" + it.name, label: x.installKindName(it), block: block, it: it, grid: true, icon: icon}
			count(&b)
			out = append(out, b)
		}
		for _, r := range items.Rows {
			switch {
			case r.Kind == mod.ItemWeapon && slot.Number == data.WeaponShopClass(nil):
				base := installOf(install, r.Base)
				it := base
				masks, held, err := holdWeaponRow(base.masks, r, t)
				if err == nil {
					it.masks = masks
				}
				b := itemBase{id: "weapon:" + r.Key, key: r.Key, label: fmt.Sprintf(x.word("editor.items.grid.own"), itemPlaceName(r.Name, r.Key)),
					block: block, it: it, held: held, grid: base.name != "", sprite: r.Sprite, icon: s.itemsPicture(r.Sprite, base.code)}
				if b.grid {
					count(&b)
				}
				out = append(out, b)
			case r.Kind == mod.ItemArmour && r.SlotNo == slot.Number:
				b := itemBase{id: "item:" + r.Key, key: r.Key, label: fmt.Sprintf(x.word("editor.items.grid.own"), itemPlaceName(r.Name, r.Key)),
					block: block, it: ownArmourItem(r, install), grid: true, sprite: r.Sprite, icon: s.itemsPicture(r.Sprite, installOf(install, r.StandIn).code)}
				count(&b)
				out = append(out, b)
			}
		}
	}
	for _, it := range install {
		if it.empty {
			b := itemBase{id: "install:" + it.name, label: x.installKindName(it), block: x.word("editor.items.grid.empty"), it: it, grid: true}
			count(&b)
			out = append(out, b)
		}
	}
	for _, r := range items.Of(mod.ItemTreasure) {
		out = append(out, itemBase{id: "treasure:" + r.Key, key: r.Key, label: itemPlaceName(r.Name, r.Key), block: x.word("editor.items.grid.treasures"),
			icon: s.itemsPicture(r.Sprite, 0)})
	}
	for _, r := range items.Of(mod.ItemThing) {
		out = append(out, itemBase{id: "thing:" + r.Key, key: r.Key, label: itemPlaceName(r.Name, r.Key), block: x.word("editor.items.grid.things"),
			icon: s.itemsPicture(r.Sprite, installOf(install, r.Base).code)})
	}
	other := slices.ContainsFunc(items.Changes, func(c mod.ItemChange) bool {
		return !ownItem(items, c.Item) && itemRecordOwner(items, install, c.Item) == itemsOther
	}) || slices.ContainsFunc(items.Of(mod.ItemMaterial), func(m mod.ItemRow) bool { return itemRecordOwner(items, install, m.Item) == itemsOther })
	if other {
		word := x.word("editor.items.grid.other")
		out = append(out, itemBase{id: itemsOther, label: word, block: word})
	}
	return out
}

// chosenItemBase is the place in bases of the page's chosen base: the
// first while none is chosen or the chosen one is gone.
func (s *mapInspectionEdits) chosenItemBase(bases []itemBase) int {
	return max(0, slices.IndexFunc(bases, func(b itemBase) bool { return b.id == s.itemBase }))
}

// chooseItemBase makes the base id and its cell the page's choice.
func (s *mapInspectionEdits) chooseItemBase(id string, cell int) { s.itemBase, s.itemCell = id, cell }

// bases are the things of the base choice, and itemBase the chosen one; false
// for none.
func (at *fieldAt) bases() []itemBase {
	return once(at, "bases", func() []itemBase { return at.s.itemBases(at.d.Items, at.install(), at.tables()) })
}

func (at *fieldAt) itemBase() (itemBase, bool) {
	bases := at.bases()
	if len(bases) == 0 {
		return itemBase{}, false
	}
	return bases[at.s.chosenItemBase(bases)], true
}

// itemsView makes a press of the base choice or of a grid cell the page's
// choice; it writes nothing.
func itemsView(at *fieldAt) (*ui.InspectionDocument, error) {
	v, err := strconv.Atoi(at.value)
	if err != nil || v < 1 {
		return nil, at.gone
	}
	if at.key == itemsGridKey {
		t := at.tables()
		if _, material := itemCellOf(v); t == nil || !hasMaterial(t.Materials, material) {
			return nil, at.gone
		}
		at.s.itemCell = v
		return nil, nil
	}
	bases := at.bases()
	if v > len(bases) {
		return nil, at.gone
	}
	if at.key == itemsSlotKey {
		slots := itemSlots(bases)
		if v > len(slots) {
			return nil, at.gone
		}
		v = slots[v-1].first + 1
	}
	at.s.chooseItemBase(bases[v-1].id, 0)
	return nil, nil
}

// itemSlot is one place of the items page's first choice: the block of the
// bases it holds, its place in the list of bases, and the sum of their cells.
type itemSlot struct {
	block         string
	first         int
	filled, total int
}

// itemSlots are the places the bases are listed under, one each, in the
// order of the base list; the one place the slot choice is built from.
func itemSlots(bases []itemBase) []itemSlot {
	var out []itemSlot
	for i, b := range bases {
		if n := len(out); n == 0 || out[n-1].block != b.block {
			out = append(out, itemSlot{block: b.block, first: i})
		}
		out[len(out)-1].filled += b.filled
		out[len(out)-1].total += b.total
	}
	return out
}

// heldItems is the items and materials the draft holds.
func (s *mapInspectionEdits) heldItems() (mod.Data, error) {
	project, err := s.projectOrOpen()
	if err != nil {
		return mod.Data{}, err
	}
	return s.heldRows(project, s.itemNames, append(itemFiles(), mod.FactorsFile)...)
}

// itemCellState is a grid cell's state: shipped and now its bit in the
// shipped masks and after the mod's records.
func (x *MapInspector) itemCellState(shipped, now bool) string {
	switch {
	case shipped && now:
		return x.word("editor.items.cell.game")
	case shipped:
		return x.word("editor.items.cell.off")
	case now:
		return x.word("editor.items.cell.added")
	}
	return x.word("editor.items.cell.empty")
}

// showItemSlots, showItemBases and showItemGrid are the choices of the page as
// it shows: the place of the bases, the base, and its grid of tiers by
// materials.
func showItemSlots(at *pageAt) shown {
	b, ok := at.itemBase()
	if at.every || !ok {
		return nil
	}
	f := at.choice(0)
	for i, sl := range itemSlots(at.bases()) {
		label := sl.block
		if sl.total > 0 {
			label = fmt.Sprintf(at.x.word("editor.items.grid.count"), sl.block, sl.filled, sl.total)
		}
		if sl.block == b.block {
			f[0].Value = int64(i + 1)
		}
		f[0].Choices = append(f[0].Choices, at.x.textChoice(int64(i+1), label))
	}
	return f
}

func showItemBases(at *pageAt) shown {
	b, ok := at.itemBase()
	if at.every || !ok {
		return nil
	}
	f := at.choice(int64(at.s.chosenItemBase(at.bases()) + 1))
	f[0].Icons = map[int64]*image.RGBA{}
	for i, c := range at.bases() {
		if c.block != b.block {
			continue
		}
		v := int64(i + 1)
		f[0].Choices = append(f[0].Choices, at.x.textChoice(v, c.label))
		if c.icon != nil {
			f[0].Icons[v] = c.icon
		}
	}
	return f
}

func showItemGrid(at *pageAt) shown {
	b, ok := at.itemBase()
	t := at.tables()
	if at.every || !ok || !b.grid || t == nil {
		return nil
	}
	shipped, now := itemGridMasks(b, at.d.Items, t)
	return shown{at.s.itemGridField(t, b, shipped, now, at.install())}
}

// itemsArranged lays the items page out. Read whole, two records may carry one
// name (two armours from one game item), and a group is one record, so a
// repeated heading takes its number. Else one group holds the chosen base's own
// record and the changes of it, the chosen cell's card and its material
// records, and a last group the factors of the chosen material
// or tier.
func itemsArranged(page *fieldAt, out shown) shown {
	x, shape := page.x, page.page.shape()
	var top, card, made shown
	var blocks []shown
	var rows []ui.ModRowAt
	heads := map[string]bool{}
	for _, f := range out {
		row, ok := ui.ModRowOf(f.Key, shape)
		switch {
		case !ok && (strings.HasPrefix(f.Key, itemsCellPrefix) || f.Key == itemsBaseChange):
			card = append(card, f)
		case !page.every && (f.Key == itemsFactorsKey || f.Key == itemsNewMaterialKey || row.Kind == itemFactors.name):
			made = append(made, f)
		case !ok:
			top = append(top, f)
		case len(rows) == 0 || rows[len(rows)-1].Row != row.Row:
			rows, blocks = append(rows, row), append(blocks, shown{f})
		default:
			blocks[len(blocks)-1] = append(blocks[len(blocks)-1], f)
		}
	}
	if page.every {
		for _, bl := range blocks {
			head := namefold.Suffix{Join: " (", End: ")", First: 2, Cumulative: true}.Free(bl[0].Group, func(name string) bool {
				return heads[name]
			})
			heads[head] = true
			top = append(top, inGroup(head, bl)...)
		}
		return top
	}
	made = inGroup(x.word("editor.items.factors"), made)
	b, ok := page.itemBase()
	if !ok {
		return append(top, made...)
	}
	head := b.label
	var fields, cells shown
	t := page.tables()
	grid := b.grid && t != nil
	for n, bl := range blocks {
		owner, cell := page.itemOwner(rows[n])
		if owner != b.id || cell != 0 && grid && cell != page.s.itemCell {
			continue
		}
		if owner == rows[n].Kind+":"+rows[n].ID {
			head, fields = bl[0].Group, append(fields, bl...)
			continue
		}
		under := shown{x.pageLine(ui.NoteNone, "head."+strconv.Itoa(n), "", bl[0].Group)}
		for _, f := range bl {
			if strings.HasSuffix(f.Key, ".item") || cell != 0 && (strings.HasSuffix(f.Key, ".tier") || strings.HasSuffix(f.Key, ".material")) {
				continue
			}
			f.Inline = f.Inline || f.Action
			under = append(under, f)
		}
		if cell != 0 && grid {
			cells = append(cells, under...)
		} else {
			fields = append(fields, under...)
		}
	}
	if grid && b.key == "" {
		_, now := itemGridMasks(b, page.d.Items, t)
		tiers, materials := itemGridSize(t)
		head = page.offHead(fmt.Sprintf(x.word("editor.items.grid.head"), b.it.shown, b.block, itemFilled(now), tiers*materials), rowOff(page.d.Items, b.it.name))
	}
	return slices.Concat(top, inGroup(head, slices.Concat(fields, card, cells)), made)
}

// itemOwner is the base whose view shows the record row ("install:<row name>",
// "<kind>:<key>" or itemsOther), and its grid cell for a material record, 0 for
// none.
func (at *fieldAt) itemOwner(row ui.ModRowAt) (owner string, cell int) {
	n, err := strconv.Atoi(row.ID)
	switch {
	case row.Kind == itemChanges.name && err == nil:
		return itemRecordOwner(at.d.Items, at.install(), at.d.Items.Changes[n].Item), 0
	case row.Kind == itemMaterials.name && err == nil:
		m := at.d.Items.Rows[at.d.Items.Nth(mod.ItemMaterial, n)]
		return itemRecordOwner(at.d.Items, at.install(), m.Item), at.materialCell(m)
	}
	return row.Kind + ":" + row.ID, 0
}

// itemCellCode is the code of install base b at tier shape and material; 0
// for an added weapon, whose row the item layer chooses at load.
func (x *MapInspector) itemCellCode(b itemBase, shape, material int) data.ItemCode {
	if b.key != "" {
		return 0
	}
	return data.ComposeItemCode(material, b.it.class, shape, b.it.row)
}

// itemGridField is base b's grid: a column a tier, a row a material, each
// cell its item's picture and its state in its tip, an empty cell marked.
func (s *mapInspectionEdits) itemGridField(t *mapload.Table, b itemBase, shipped, now itemPairs, install []installItem) ui.InspectionField {
	x := s.inspector
	tiers, _ := itemGridSize(t)
	f := ui.InspectionField{Key: itemsGridKey, Label: x.word("editor.items.grid.cells"), Grid: true, GridInColumn: true, Value: int64(s.itemCell),
		Icons: map[int64]*image.RGBA{}, Marks: map[int64]string{}}
	for i := range tiers {
		f.ColHeads = append(f.ColHeads, x.scaleText("tier", t.Shapes, i))
	}
	records := s.cellSprites(t, b)
	for _, m := range materialOrder(t.Materials) {
		if _, ok := shipped[itemPair{0, m}]; !ok {
			continue
		}
		used := slices.ContainsFunc(install, func(it installItem) bool {
			return slices.ContainsFunc(it.masks[:], func(w uint16) bool { return w&(1<<uint(data.BaseMaterial(m))) != 0 })
		})
		f.RowHeads = append(f.RowHeads, x.materialText(t, m))
		for sh := range tiers {
			v := int64(itemCellValue(sh, m))
			was, is := shipped[itemPair{sh, m}], now[itemPair{sh, m}]
			code := x.itemCellCode(b, sh, m)
			name := x.itemCellName(t, b, code, sh, m)
			tip := name + ": " + x.itemCellState(was, is)
			switch {
			case is:
				f.Icons[v] = s.itemCellPicture(b, records, v, code)
				if !was {
					f.Ticked = append(f.Ticked, v)
				}
			case was:
				f.Marks[v] = x.word("editor.items.mark.off")
			default:
				f.Marks[v] = "+"
			}
			if !used {
				tip += "; " + x.word("editor.items.cell.unused")
			}
			f.Choices = append(f.Choices, x.textChoice(v, tip))
		}
	}
	return f
}

// itemCellPicture is the picture base b's cell v of code shows: its own
// sprite in sprites, else an added row's sprite, else the install's
// picture of code or, for an added weapon, of the pair it copies, for an
// added armour of its stand-in, as the item layer serves them.
func (s *mapInspectionEdits) itemCellPicture(b itemBase, sprites map[int64]string, v int64, code data.ItemCode) *image.RGBA {
	rel := sprites[v]
	if rel == "" {
		rel = b.sprite
	}
	switch {
	case b.ownArmour():
		code = data.ItemCode(b.it.code)
	case b.key != "":
		shape, material := itemCellOf(int(v))
		code = data.ComposeItemCode(material, b.it.class, shape, b.it.row)
	}
	return s.itemsPicture(rel, int64(code))
}

// cellSprites is the sprite of the last allowing material record of base
// b's each cell, by cell value: the picture the item layer serves it.
func (s *mapInspectionEdits) cellSprites(t *mapload.Table, b itemBase) map[int64]string {
	out := map[int64]string{}
	d, err := s.heldItems()
	if err != nil || t == nil {
		return out
	}
	for _, m := range d.Items.Of(mod.ItemMaterial) {
		if cell := itemRecordCell(t, m); sameItemRow(d.Items, m.Item, b.recordItem()) && m.Allow && cell > 0 && m.Sprite != "" {
			out[int64(cell)] = m.Sprite
		}
	}
	return out
}

// itemCellName is the name of base b's item at tier shape and material:
// the game's name of code, else its tier, material and base.
func (x *MapInspector) itemCellName(t *mapload.Table, b itemBase, code data.ItemCode, shape, material int) string {
	if code != 0 && b.key == "" {
		if name, ok := x.installItemName(code); ok {
			return name
		}
	}
	return fmt.Sprintf(x.word("editor.items.cell.name"), x.scaleText("tier", t.Shapes, shape), x.materialText(t, material), b.it.shown)
}

// gridCell is the chosen base of the grid and its chosen cell (itemCellValue, 0
// for none): the cell's tier, material, code and name, its bit in the shipped
// masks and after the mod's records, whether the mod holds a record of it, and
// the one that allows it.
type gridCell struct {
	b                     itemBase
	cell, shape, material int
	code                  data.ItemCode
	name                  string
	was, is, held         bool
	rec                   mod.ItemRow
}

type gridCellAt = recordAt[gridCell]

func chosenGridCell(at *fieldAt) *gridCell {
	t := at.tables()
	if at.every || t == nil {
		return nil
	}
	b, ok := at.itemBase()
	if !ok || !b.grid {
		return nil
	}
	c := &gridCell{b: b}
	shape, material := itemCellOf(max(at.s.itemCell, 1))
	shipped, now := itemGridMasks(b, at.d.Items, t)
	if _, ok := shipped[itemPair{shape, material}]; at.s.itemCell < 1 || !ok {
		return c
	}
	c.cell, c.shape, c.material, c.was, c.is = at.s.itemCell, shape, material, shipped[itemPair{shape, material}], now[itemPair{shape, material}]
	c.code = at.x.itemCellCode(b, shape, material)
	c.name = at.x.itemCellName(t, b, c.code, shape, material)
	for _, m := range at.d.Items.Of(mod.ItemMaterial) {
		if sameItemRow(at.d.Items, m.Item, b.recordItem()) && itemRecordCell(t, m) == c.cell {
			if c.held = true; m.Allow {
				c.rec = m
			}
		}
	}
	return c
}

// picked reports that a cell is chosen; own that it states its own numbers and
// doll layers, as the reference pair of an armour the mod adds does not; games
// that it is a game cell with no record; empty that it holds no item.
func (c *gridCell) picked() bool { return c.cell != 0 }

func (c *gridCell) own() bool {
	return c.is && !(c.b.ownArmour() && c.shape == data.ModItemShape && c.material == data.ModItemMaterial)
}

func (c *gridCell) games() bool { return c.was && c.is && !c.held }

func (c *gridCell) empty() bool { return c.picked() && !c.was && !c.is }

// gridCellRecord is the material record that allows the chosen cell, made when the
// mod has none.
func gridCellRecord(at *gridCellAt) *mod.ItemRow {
	return &at.d.Items.Rows[cellMaterialRecord(at.tables(), &at.d.Items, at.r.b, at.r.cell)]
}

// gridCells is the card of the grid's chosen cell: what it is, the numbers the
// game computes for it, the ones it states for itself, then what the cell can
// do; before it the button that changes the base.
var gridCells = &recordKind[gridCell]{words: "editor.items.", find: chosenGridCell, rows: slices.Concat([]fieldRow[gridCell]{
	{key: itemsBaseChange, when: func(c *gridCell) bool { return c.b.key == "" }, show: func(at *gridCellAt) shown {
		changed := slices.ContainsFunc(at.d.Items.Changes, func(c mod.ItemChange) bool {
			return !ownItem(at.d.Items, c.Item) && itemRecordOwner(at.d.Items, at.install(), c.Item) == at.r.b.id
		})
		return at.only(!changed, at.inline)
	}, set: func(at *gridCellAt) error {
		at.d.Items.Changes = append(at.d.Items.Changes, at.x.newItemChange(at.r.b.it.name))
		return nil
	}},
	{key: "cell.pick", show: func(at *gridCellAt) shown {
		return at.only(at.s.itemCell < 1, func() shown { return at.line(ui.NoteNone, at.label()) })
	}},
	{key: "cell.head", when: (*gridCell).picked, show: func(at *gridCellAt) shown { return at.line(ui.NoteNone, at.r.name) }},
	{key: "cell.state", when: (*gridCell).picked, show: func(at *gridCellAt) shown {
		return at.line(ui.NoteNone, at.x.itemCellState(at.r.was, at.r.is))
	}},
	{key: "cell.look", when: func(c *gridCell) bool { return c.is }, show: func(at *gridCellAt) shown {
		return at.look(at.s.itemCellPicture(at.r.b, at.s.cellSprites(at.tables(), at.r.b), int64(at.r.cell), at.r.code))
	}},
	{key: "cell.number.", when: func(c *gridCell) bool { return c.is }, show: func(at *gridCellAt) shown {
		return at.x.itemCellNumbers(at.r.b, at.r.code, at.r.shape, at.r.material)
	}},
}, cellNumberRows(), []fieldRow[gridCell]{
	{key: itemsCellShop, word: "pair.shop", when: (*gridCell).picked, show: func(at *gridCellAt) shown {
		v := 2
		if at.r.rec.NoShop {
			v = 1
		}
		return at.only(at.r.own(), func() shown { return at.oneOf(v, "editor.items.no", "editor.items.yes") })
	}, set: func(at *gridCellAt) error { gridCellRecord(at).NoShop = at.value == "1"; return nil }},
}, cellDollRows(), []fieldRow[gridCell]{
	{key: "cell.own", word: "cell.ownrow", when: func(c *gridCell) bool { return c.games() && !c.own() }, show: func(at *gridCellAt) shown {
		return at.line(ui.NoteNone, at.label())
	}},
	{key: "cell.name.", word: "name", help: "cell.name.help", when: (*gridCell).picked, show: func(at *gridCellAt) shown {
		return at.only(at.r.games() && at.r.own(), func() shown { return at.langs(func(string) string { return "" }) })
	}, set: func(at *gridCellAt) error { return at.setMaterialName(gridCellRecord(at)) }},
	{key: "cell.create", when: (*gridCell).empty, show: func(at *gridCellAt) shown { return at.line(ui.NoteNone, fmt.Sprintf(at.label(), at.r.name)) }},
	{key: itemsCellSprite, when: (*gridCell).picked, show: func(at *gridCellAt) shown {
		if at.r.games() && at.r.own() {
			at.word, at.hint = "editor.items.cell.own", "editor.items.sprite.help"
			return at.png()
		}
		return at.only(at.r.empty(), at.png)
	}, set: func(at *gridCellAt) error { return at.gone }, file: func(at *gridCellAt) (pageImport, error) {
		// An empty cell becomes an item the mod adds, a game cell takes its own
		// picture. The doll draws a new pair with its row's figure sheets, as
		// the item layer serves them.
		return importItemPicture(at, noSlot, func(at *gridCellAt, rel string) { gridCellRecord(at).Sprite = rel })
	}},
	{key: itemsCellOff, word: "cell.switchoff", when: (*gridCell).picked, show: func(at *gridCellAt) shown {
		return at.only(at.r.games() && at.r.own(), at.inline)
	}, set: func(at *gridCellAt) error {
		at.d.Items.Rows = append(at.d.Items.Rows, newItemMaterial(at.tables(), at.r.b.it, at.r.b.recordItem(), at.r.cell, false))
		return nil
	}},
})}

// cellNumberRows are the numbers the chosen cell states for itself, read from
// its material record: an empty number stays as the game computes it, the
// figure the lines above show; the field's own meaning names the key.
func cellNumberRows() []fieldRow[gridCell] {
	var rows []fieldRow[gridCell]
	for _, k := range mod.PairNumberKeys {
		rows = append(rows, fieldRow[gridCell]{key: itemsCellNum + k.Key, word: "pair." + k.Key, when: (*gridCell).picked, show: func(at *gridCellAt) shown {
			if !at.r.own() || !pairKeyApplies(at.r.b, k) {
				return nil
			}
			text := ""
			if v, ok := at.r.rec.Number(k.Key); ok {
				text = strconv.Itoa(int(v))
			}
			f := withBounds(at.typed(text), 0, k.Max)
			f[0].Meaning = fmt.Sprintf(at.x.word("editor.items.pair.number.help"), k.Max)
			return f
		}, set: func(at *gridCellAt) error {
			n, err := strconv.Atoi(at.value)
			if at.value != "" && (err != nil || n < 0 || int64(n) > k.Max) {
				return wordErr("editor.items.err.number", wordRef(at.word), at.value)
			}
			r := gridCellRecord(at)
			r.Numbers = slices.DeleteFunc(r.Numbers, func(n mod.PairNumber) bool { return n.Key == k.Key })
			if at.value != "" {
				r.Numbers = append(r.Numbers, mod.PairNumber{Key: k.Key, Value: int32(n)})
			}
			return nil
		}})
	}
	return rows
}

// cellDollRows are the doll layers of the chosen cell.
func cellDollRows() []fieldRow[gridCell] {
	rows := itemDollRows(itemsCellPrefix, func(at *gridCellAt) *mod.ItemRow {
		if !at.r.own() {
			return nil
		}
		return &at.r.rec
	}, gridCellRecord)
	for i := range rows {
		rows[i].when = (*gridCell).picked
	}
	return rows
}

// itemCellNumbers are the numbers the game computes for code, base b's
// item at tier shape and material in the editor's context: price, weight,
// the weapon's damage, to-hit and defence or the armour's defence and
// absorption, and the magic it holds. They are the base's numbers scaled by
// tier and material (ITEM-SCALE-017); the card shows them, nothing sets them.
func (x *MapInspector) itemCellNumbers(b itemBase, code data.ItemCode, shape, material int) []ui.InspectionField {
	t := x.table
	if t == nil || code == 0 || t.Shapes == nil || t.Materials == nil || !hasMaterial(t.Materials, material) {
		return nil
	}
	line := func(n int, text string, args ...any) ui.InspectionField {
		return x.pageLine(ui.NoteNone, "cell.number."+strconv.Itoa(n), "", fmt.Sprintf(text, args...))
	}
	out := []ui.InspectionField{line(0, "%s", x.word("editor.items.cell.numbers"))}
	var params []int32
	var c0 data.Collection
	for _, c := range []data.Collection{t.Weapons, t.Shields, t.Armors} {
		if c != nil && code.D() < c.Len() && c == itemTableOf(t, b.it.table) {
			params, c0 = c.EntryParams(code.D()), c
		}
	}
	if len(params) > 2 {
		out = append(out, line(1, x.word("editor.items.cell.price"), data.PairPrice(c0, code.D(), shape, material, t.Shapes, t.Materials)))
	}
	if w, ok, err := data.ItemCodeWeight(code, t.Shapes, t.Materials, t.Armors, t.Shields, t.Weapons); ok && err == nil {
		out = append(out, line(2, x.word("editor.items.cell.weight"), w))
	}
	if b.it.table == "weapon" {
		if w, err := data.WeaponFromCode(code, t.Shapes, t.Materials, t.Weapons); err == nil {
			out = append(out, line(3, x.word("editor.items.cell.damage"), w.DamageBase, intmath.Add32(w.DamageBase, w.DamageSpread)), line(4, x.word("editor.items.cell.tohit"), w.ToHit),
				line(5, x.word("editor.items.cell.defence"), w.Defence))
		}
	} else if a, err := data.ArmorFromCode(code, t.Shapes, t.Materials, t.Armors); err == nil && b.it.table == "armour" {
		out = append(out, line(3, x.word("editor.items.cell.defence"), a.Defence), line(4, x.word("editor.items.cell.absorption"), a.Absorption))
	} else if sh, err := data.ShieldFromCode(code, t.Shapes, t.Materials, t.Shields); err == nil && b.it.table == "shield" {
		out = append(out, line(3, x.word("editor.items.cell.defence"), sh.Defence), line(4, x.word("editor.items.cell.absorption"), sh.Absorption))
	}
	return append(out, line(6, x.word("editor.items.cell.magic"), data.CodeMagCap(code, t.Shapes, t.Materials, t.Weapons, t.Shields, t.Armors)))
}

// pairKeyApplies reports that base b's table takes the pair number key.
func pairKeyApplies(b itemBase, k mod.PairNumberKey) bool {
	weapon := b.it.table == "weapon"
	return !(k.Weapon && !weapon || k.Armour && weapon)
}

// itemTableOf is t's armour, shield or weapon table by the name installItem
// gives it.
func itemTableOf(t *mapload.Table, table string) data.Collection {
	switch table {
	case "weapon":
		return t.Weapons
	case "shield":
		return t.Shields
	}
	return t.Armors
}

// newItemChange is the change "new.change" and a base's properties add for
// the game item named name: its price as the item's common iron one costs.
func (x *MapInspector) newItemChange(name string) mod.ItemChange {
	c := mod.ItemChange{Item: name}
	if p, ok := x.shippedItemRow(name); ok && len(p) > 2 {
		t := x.contextBase().table
		price := data.ItemPrice(p[2], t.Shapes, t.Materials, data.ModItemShape, data.ModItemMaterial)
		c.Price = &price
	}
	return c
}

// cellMaterialRecord is the place in d.Rows of the last material record
// allowing cell of base b, which newItemMaterial adds when there is none.
func cellMaterialRecord(t *mapload.Table, d *mod.ItemData, b itemBase, cell int) int {
	for i := len(d.Rows) - 1; i >= 0; i-- {
		r := d.Rows[i]
		if r.Kind == mod.ItemMaterial && sameItemRow(*d, r.Item, b.recordItem()) && r.Allow && itemRecordCell(t, r) == cell {
			return i
		}
	}
	d.Rows = append(d.Rows, newItemMaterial(t, b.it, b.recordItem(), cell, true))
	return len(d.Rows) - 1
}
