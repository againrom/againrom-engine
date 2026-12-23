package game

import (
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/intmath"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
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
	itemsCellName   = "cell.name"
	itemsCellNum    = "cell.num."
	itemsCellShop   = "cell.shop"
	itemsBaseChange = "base.change"
	// itemsOther owns the records of an item neither the install nor the
	// mod has.
	itemsOther = "other"
)

// itemBlock is one record's fields on the items page under its heading:
// owner is the base whose view shows it ("install:<row name>",
// "<kind>:<key>" or itemsOther), cell its grid cell (itemCellValue) for a
// material record, 0 for none; own marks the fields of the added row the
// base is.
type itemBlock struct {
	owner, head string
	cell        int
	own         bool
	fields      []ui.InspectionField
}

// itemCellValue is the grid's choice value of the cell at tier shape and
// material: the cells counted from 1 row by row, a row a material.
func itemCellValue(shape, material int) int { return material*data.ShopShapes + shape + 1 }

// itemRecordCell is the grid cell of material record m by the scales of t;
// 0 for a tier or material the grid has no place of.
func itemRecordCell(t *mapload.Table, m mod.ItemRow) int {
	shape, material := scaleIndex(t.Shapes, m.Tier, data.ShopShapes), scaleIndex(t.Materials, m.Material, data.ShopMaterials)
	if shape < 0 || material < 0 {
		return 0
	}
	return itemCellValue(shape, material)
}

// itemCellOf is the tier and material of the grid cell v.
func itemCellOf(v int) (shape, material int) {
	return (v - 1) % data.ShopShapes, (v - 1) / data.ShopShapes
}

// itemRecordOwner is the base a change or material record of the item
// named name belongs to.
func itemRecordOwner(items mod.ItemData, install []installItem, name string) string {
	if _, ok := installFind(install, name); ok {
		return "install:" + name
	}
	for _, k := range []mod.ItemKind{mod.ItemWeapon, mod.ItemArmour} {
		if items.Find(k, name) >= 0 {
			return k.Table() + ":" + name
		}
	}
	return itemsOther
}

// itemBase is one thing the items page's base choice offers: id names it
// as itemBlock.owner does, label and block are its choice and folder, it
// the install row whose masks and figure sheets it has (for an added weapon
// the row it copies, for an added armour ownArmourItem), key the added row's
// key ("" for an install row) and sprite its picture; grid marks a base its
// grid shows.
type itemBase struct {
	id, label, block, key, sprite string
	it                            installItem
	grid                          bool
	filled, total                 int
	icon                          *image.RGBA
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
// the scales' fewer.
func itemGridSize(t *mapload.Table) (tiers, materials int) {
	if t == nil || t.Shapes == nil || t.Materials == nil {
		return 0, 0
	}
	return min(data.ShopShapes, t.Shapes.Len()), min(data.ShopMaterials, t.Materials.Len())
}

// itemGridMasks are base b's masks as the game ships them and after the
// mod's material records of it, taken in file order as the item layer
// takes them.
func itemGridMasks(b itemBase, items mod.ItemData, t *mapload.Table) (shipped, now [data.ShopShapes]uint16) {
	shipped, now = b.it.masks, b.it.masks
	for _, m := range items.Of(mod.ItemMaterial) {
		shape, material := scaleIndex(t.Shapes, m.Tier, data.ShopShapes), scaleIndex(t.Materials, m.Material, data.ShopMaterials)
		if m.Item != b.recordItem() || shape < 0 || material < 0 {
			continue
		}
		if m.Allow {
			now[shape] |= 1 << uint(material)
		} else {
			now[shape] &^= 1 << uint(material)
		}
	}
	return shipped, now
}

// itemFilled is the number of cells masks allow among the grid's.
func itemFilled(masks [data.ShopShapes]uint16, tiers, materials int) int {
	n := 0
	for s := range tiers {
		for m := range materials {
			if masks[s]&(1<<uint(m)) != 0 {
				n++
			}
		}
	}
	return n
}

// installKindName is the kind's singular name of install item it: the
// editor's caption for the kind of the install row's material-free name,
// else that name.
func (x *MapInspector) installKindName(it installItem) string {
	name := vfs.DecodeText([]byte(it.name))
	key := data.RowKey(name)
	if id := "editor.item.kind.one." + key; key != "" {
		if caption := x.word(id); caption != id {
			return caption
		}
	}
	return x.itemGroupText("kind", name, key)
}

// itemBases are the things of the items page's base choice: each install
// row by slot with the rows the mod adds to that slot, the weapon rows the
// game makes no item of, the mod's treasures, and the records of no base.
func (s *mapInspectionEdits) itemBases(items mod.ItemData, install []installItem) []itemBase {
	x := s.inspector
	t := x.contextBase().table
	tiers, materials := itemGridSize(t)
	var out []itemBase
	count := func(b *itemBase) {
		if t == nil {
			return
		}
		_, now := itemGridMasks(*b, items, t)
		b.filled, b.total = itemFilled(now, tiers, materials), tiers*materials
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
				b := itemBase{id: "weapon:" + r.Key, key: r.Key, label: fmt.Sprintf(x.word("editor.items.grid.own"), itemPlaceName(r.Name, r.Key)),
					block: block, it: base, grid: base.name != "", sprite: r.Sprite, icon: s.itemsPicture(r.Sprite, base.code)}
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

// itemsView makes a press of the base choice or of a grid cell the page's
// choice; it writes nothing.
func (s *mapInspectionEdits) itemsView(key, value string) error {
	gone := wordErr("editor.items.err.gone", key)
	v, err := strconv.Atoi(value)
	if err != nil || v < 1 {
		return gone
	}
	if key == itemsGridKey {
		if v > data.ShopShapes*data.ShopMaterials {
			return gone
		}
		s.itemCell = v
		return nil
	}
	items, err := s.heldItems()
	if err != nil {
		return err
	}
	bases := s.itemBases(items, s.inspector.installItems())
	if v > len(bases) {
		return gone
	}
	if key == itemsSlotKey {
		slots := itemSlots(bases)
		if v > len(slots) {
			return gone
		}
		v = slots[v-1].first + 1
	}
	s.chooseItemBase(bases[v-1].id, 0)
	return nil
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

// heldItems is the items file the draft holds.
func (s *mapInspectionEdits) heldItems() (mod.ItemData, error) {
	project, err := s.projectOrOpen()
	if err != nil {
		return mod.ItemData{}, err
	}
	read, err := s.heldRows(project, s.itemNames, itemFiles()...)
	return read.Items, err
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

// itemsGrid is the items page as it shows: the adders, the base choice,
// the chosen base's grid of tiers by materials, and one group of the base's
// own records, then the chosen cell's card with its material records.
func (s *mapInspectionEdits) itemsGrid(adders []ui.InspectionField, blocks []itemBlock, items mod.ItemData, install []installItem) []ui.InspectionField {
	x := s.inspector
	out := slices.Clone(adders)
	bases := s.itemBases(items, install)
	if len(bases) == 0 {
		return out
	}
	at := s.chosenItemBase(bases)
	b := bases[at]
	slotChoice := ui.InspectionField{Key: itemsSlotKey, Label: x.word("editor.items.grid.slot"), Meaning: x.word("editor.items.grid.slot.help")}
	for i, sl := range itemSlots(bases) {
		label := sl.block
		if sl.total > 0 {
			label = fmt.Sprintf(x.word("editor.items.grid.count"), sl.block, sl.filled, sl.total)
		}
		if sl.block == b.block {
			slotChoice.Value = int64(i + 1)
		}
		slotChoice.Choices = append(slotChoice.Choices, x.textChoice(int64(i+1), label))
	}
	choice := ui.InspectionField{Key: itemsBaseKey, Label: x.word("editor.items.grid.base"), Meaning: x.word("editor.items.grid.base.help"),
		Value: int64(at + 1), Icons: map[int64]*image.RGBA{}}
	for i, c := range bases {
		if c.block != b.block {
			continue
		}
		v := int64(i + 1)
		choice.Choices = append(choice.Choices, x.textChoice(v, c.label))
		if c.icon != nil {
			choice.Icons[v] = c.icon
		}
	}
	out = append(out, slotChoice, choice)
	head := b.label
	var fields []ui.InspectionField
	sub := func(n int, bl itemBlock) {
		fields = append(fields, x.pageLine(ui.NoteNone, "head."+strconv.Itoa(n), "", bl.head))
		for _, f := range bl.fields {
			if strings.HasSuffix(f.Key, ".item") || bl.cell != 0 && (strings.HasSuffix(f.Key, ".tier") || strings.HasSuffix(f.Key, ".material")) {
				continue
			}
			f.Inline = f.Inline || f.Action
			fields = append(fields, f)
		}
	}
	changed := false
	for n, bl := range blocks {
		switch {
		case bl.owner != b.id || bl.cell != 0 && b.grid:
		case bl.own:
			head = bl.head
			fields = append(fields, bl.fields...)
		default:
			changed = changed || strings.HasPrefix(bl.fields[0].Key, "change.")
			sub(n, bl)
		}
	}
	t := x.contextBase().table
	if b.grid && t != nil {
		shipped, now := itemGridMasks(b, items, t)
		tiers, materials := itemGridSize(t)
		if b.key == "" {
			head = fmt.Sprintf(x.word("editor.items.grid.head"), b.it.shown, b.block, itemFilled(now, tiers, materials), tiers*materials)
			if rowOff(items, b.it.name) {
				head = fmt.Sprintf(x.word("editor.items.headoff"), head)
			}
			if !changed {
				fields = append(fields, ui.InspectionField{Key: itemsBaseChange, Label: x.word("editor.items.base.change"),
					Meaning: x.word("editor.items.base.change.help"), Action: true, Inline: true})
			}
		}
		out = append(out, s.itemGridField(b, shipped, now, install))
		fields = append(fields, s.itemCard(b, shipped, now)...)
		for n, bl := range blocks {
			if bl.owner == b.id && bl.cell != 0 && bl.cell == s.itemCell {
				sub(n, bl)
			}
		}
	}
	for _, f := range fields {
		f.Group = head
		out = append(out, f)
	}
	return out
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
func (s *mapInspectionEdits) itemGridField(b itemBase, shipped, now [data.ShopShapes]uint16, install []installItem) ui.InspectionField {
	x := s.inspector
	t := x.contextBase().table
	tiers, materials := itemGridSize(t)
	f := ui.InspectionField{Key: itemsGridKey, Label: x.word("editor.items.grid.cells"), Grid: true, GridInColumn: true, Value: int64(s.itemCell),
		Icons: map[int64]*image.RGBA{}, Marks: map[int64]string{}}
	for i := range tiers {
		f.ColHeads = append(f.ColHeads, x.scaleText("tier", t.Shapes, i))
	}
	records := s.cellSprites(b)
	var mats data.ScaleTable
	if t != nil {
		mats = t.Materials
	}
	for _, m := range materialOrder(mats, materials) {
		used := slices.ContainsFunc(install, func(it installItem) bool {
			return slices.ContainsFunc(it.masks[:], func(w uint16) bool { return w&(1<<uint(m)) != 0 })
		})
		f.RowHeads = append(f.RowHeads, x.scaleText("material", t.Materials, m))
		for sh := range tiers {
			v := int64(itemCellValue(sh, m))
			bit := uint16(1) << uint(m)
			was, is := shipped[sh]&bit != 0, now[sh]&bit != 0
			code := x.itemCellCode(b, sh, m)
			name := x.itemCellName(b, code, sh, m)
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
func (s *mapInspectionEdits) cellSprites(b itemBase) map[int64]string {
	out := map[int64]string{}
	items, err := s.heldItems()
	t := s.inspector.contextBase().table
	if err != nil || t == nil {
		return out
	}
	for _, m := range items.Of(mod.ItemMaterial) {
		shape, material := scaleIndex(t.Shapes, m.Tier, data.ShopShapes), scaleIndex(t.Materials, m.Material, data.ShopMaterials)
		if m.Item == b.recordItem() && m.Allow && shape >= 0 && material >= 0 && m.Sprite != "" {
			out[int64(itemCellValue(shape, material))] = m.Sprite
		}
	}
	return out
}

// itemCellName is the name of base b's item at tier shape and material:
// the game's name of code, else its tier, material and base.
func (x *MapInspector) itemCellName(b itemBase, code data.ItemCode, shape, material int) string {
	if code != 0 && b.key == "" {
		if name, ok := x.installItemName(code); ok {
			return name
		}
	}
	t := x.contextBase().table
	return fmt.Sprintf(x.word("editor.items.cell.name"), x.scaleText("tier", t.Shapes, shape), x.scaleText("material", t.Materials, material), b.it.shown)
}

// itemCard is the card of the grid's chosen cell of base b: its name, its
// state, its picture and the numbers the game computes for it, then what
// the cell can do: a game cell switched off or given its own picture or
// name, an empty one made from a picture. Its material records follow it.
func (s *mapInspectionEdits) itemCard(b itemBase, shipped, now [data.ShopShapes]uint16) []ui.InspectionField {
	x := s.inspector
	t := x.contextBase().table
	tiers, materials := itemGridSize(t)
	if s.itemCell < 1 {
		return []ui.InspectionField{x.pageLine(ui.NoteNone, "cell.pick", "", x.word("editor.items.cell.pick"))}
	}
	shape, material := itemCellOf(s.itemCell)
	if shape >= tiers || material >= materials {
		return nil
	}
	bit := uint16(1) << uint(material)
	was, is := shipped[shape]&bit != 0, now[shape]&bit != 0
	code := x.itemCellCode(b, shape, material)
	name := x.itemCellName(b, code, shape, material)
	out := []ui.InspectionField{x.pageLine(ui.NoteNone, "cell.head", "", name), x.pageLine(ui.NoteNone, "cell.state", "", x.itemCellState(was, is))}
	if is {
		if pic := s.itemCellPicture(b, s.cellSprites(b), int64(s.itemCell), code); pic != nil {
			out = append(out, ui.InspectionField{Key: "cell.look", ReadOnly: true, Picture: pic})
		}
		out = append(out, x.itemCellNumbers(b, code, shape, material)...)
		if !(b.ownArmour() && shape == data.ModItemShape && material == data.ModItemMaterial) {
			out = append(out, s.itemCellOwnNumbers(b)...)
		}
	}
	held := slices.ContainsFunc(s.cellRecords(b), func(m mod.ItemRow) bool {
		return itemRecordCell(t, m) == s.itemCell
	})
	pick := func(label, help string) ui.InspectionField {
		f := workspaceText(itemsCellSprite, label, "")
		f.Meaning, f.Pick = help, []string{"png"}
		return f
	}
	switch {
	case was && is && !held && b.ownArmour():
		out = append(out, x.pageLine(ui.NoteNone, "cell.own", "", x.word("editor.items.cell.ownrow")))
	case was && is && !held:
		out = append(out, langTextPair(x.editorTextLanguage(), itemsCellName, x.word("editor.items.name"), x.word("editor.items.cell.name.help"), func(string) string { return "" }, 0)...)
		out = append(out, pick(x.word("editor.items.cell.own"), x.word("editor.items.sprite.help")),
			ui.InspectionField{Key: itemsCellOff, Label: x.word("editor.items.cell.switchoff"), Meaning: x.word("editor.items.cell.switchoff.help"), Action: true, Inline: true})
	case !was && !is:
		out = append(out, x.pageLine(ui.NoteNone, "cell.create", "", fmt.Sprintf(x.word("editor.items.cell.create"), name)),
			pick(x.word("editor.items.cell.sprite"), x.word("editor.items.cell.sprite.help")))
	}
	return out
}

// cellRecords are the material records of base b the draft holds.
func (s *mapInspectionEdits) cellRecords(b itemBase) []mod.ItemRow {
	items, err := s.heldItems()
	if err != nil {
		return nil
	}
	return slices.DeleteFunc(items.Of(mod.ItemMaterial), func(m mod.ItemRow) bool { return m.Item != b.recordItem() })
}

// itemCellNumbers are the numbers the game computes for code, base b's
// item at tier shape and material in the editor's context: price, weight,
// the weapon's damage, to-hit and defence or the armour's defence and
// absorption, and the magic it holds. They are the base's numbers scaled by
// tier and material (ITEM-SCALE-017); the card shows them, nothing sets them.
func (x *MapInspector) itemCellNumbers(b itemBase, code data.ItemCode, shape, material int) []ui.InspectionField {
	t := x.table
	if t == nil || code == 0 || t.Shapes == nil || t.Materials == nil {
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

// itemCellOwnNumbers are the fields of the numbers the chosen cell states for
// itself, and whether the shops may roll it, read from its material record:
// an empty number stays as the game computes it, the figure the lines above
// show; the field's own meaning names the key.
func (s *mapInspectionEdits) itemCellOwnNumbers(b itemBase) []ui.InspectionField {
	x := s.inspector
	t := x.contextBase().table
	var rec mod.ItemRow
	for _, m := range s.cellRecords(b) {
		if m.Allow && itemRecordCell(t, m) == s.itemCell {
			rec = m
		}
	}
	var out []ui.InspectionField
	for _, k := range mod.PairNumberKeys {
		if !pairKeyApplies(b, k) {
			continue
		}
		text := ""
		if v, ok := rec.Number(k.Key); ok {
			text = strconv.Itoa(int(v))
		}
		f := workspaceText(itemsCellNum+k.Key, x.word("editor.items.pair."+k.Key), text)
		f.Meaning = fmt.Sprintf(x.word("editor.items.pair.number.help"), k.Max)
		out = append(out, f)
	}
	shop := ui.InspectionField{Key: itemsCellShop, Label: x.word("editor.items.pair.shop"), Meaning: x.word("editor.items.pair.shop.help"), Value: 2}
	if rec.NoShop {
		shop.Value = 1
	}
	shop.Choices = []ui.InspectionChoice{x.wordChoice(1, "editor.items.no"), x.wordChoice(2, "editor.items.yes")}
	out = append(out, shop)
	for i := range mod.DollFigures {
		out = append(out, s.itemPictureFields(itemsCellPrefix, mod.DollKey(i), rec.Doll[i], 0)...)
	}
	return out
}

// pairNumberEdit is the edit of the chosen cell's number key to value: empty
// leaves the number to the game, else it is an integer within the key's bound.
func (x *MapInspector) pairNumberEdit(r *mod.ItemRow, key, value string) error {
	i := slices.IndexFunc(mod.PairNumberKeys, func(k mod.PairNumberKey) bool { return k.Key == key })
	if i < 0 {
		return wordErr("editor.items.err.gone", key)
	}
	r.Numbers = slices.DeleteFunc(r.Numbers, func(n mod.PairNumber) bool { return n.Key == key })
	if strings.TrimSpace(value) == "" {
		return nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || n < 0 || int64(n) > mod.PairNumberKeys[i].Max {
		return wordErr("editor.items.err.number", wordRef("editor.items.pair."+key), value)
	}
	r.Numbers = append(r.Numbers, mod.PairNumber{Key: key, Value: int32(n)})
	return nil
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

// chosenCell is the page's chosen base, by the draft's records, and its
// chosen grid cell (itemCellValue); false while no grid cell is chosen.
func (s *mapInspectionEdits) chosenCell() (b itemBase, cell int, ok bool) {
	items, err := s.heldItems()
	t := s.inspector.contextBase().table
	if err != nil || t == nil || s.itemCell < 1 {
		return itemBase{}, 0, false
	}
	bases := s.itemBases(items, s.inspector.installItems())
	if len(bases) == 0 {
		return itemBase{}, 0, false
	}
	b = bases[s.chosenItemBase(bases)]
	shape, m := itemCellOf(s.itemCell)
	tiers, materials := itemGridSize(t)
	if !b.grid || shape >= tiers || m >= materials {
		return itemBase{}, 0, false
	}
	return b, s.itemCell, true
}

// cellMaterialRecord is the place in d.Rows of the last material record
// allowing cell of base b, which newItemMaterial adds when there is none.
func (x *MapInspector) cellMaterialRecord(d *mod.ItemData, b itemBase, cell int) int {
	t := x.contextBase().table
	for i := len(d.Rows) - 1; i >= 0; i-- {
		r := d.Rows[i]
		if r.Kind == mod.ItemMaterial && r.Item == b.recordItem() && r.Allow && itemRecordCell(t, r) == cell {
			return i
		}
	}
	d.Rows = append(d.Rows, x.newItemMaterial(b.it, b.recordItem(), cell, true))
	return len(d.Rows) - 1
}

// cellEdit is the items edit of a key of the chosen cell or base: a name of
// a game cell, which allows it with that name, switching a game cell off,
// and the chosen base's properties; false for another key.
func (s *mapInspectionEdits) cellEdit(key, value string) (func(*mod.ItemData, map[string]mod.Strings) error, bool) {
	x := s.inspector
	gone := wordErr("editor.items.err.gone", key)
	lang, named := strings.CutPrefix(key, itemsCellName+".")
	switch {
	case key == itemsBaseChange:
		items, err := s.heldItems()
		if err != nil {
			return func(*mod.ItemData, map[string]mod.Strings) error { return err }, true
		}
		bases := s.itemBases(items, x.installItems())
		if len(bases) == 0 || bases[s.chosenItemBase(bases)].key != "" || !bases[s.chosenItemBase(bases)].grid {
			return func(*mod.ItemData, map[string]mod.Strings) error { return gone }, true
		}
		name := bases[s.chosenItemBase(bases)].it.name
		return func(d *mod.ItemData, _ map[string]mod.Strings) error {
			d.Changes = append(d.Changes, x.newItemChange(name))
			return nil
		}, true
	case key != itemsCellOff && key != itemsCellShop && !named && !strings.HasPrefix(key, itemsCellNum) && dollSlot(strings.TrimPrefix(key, itemsCellPrefix)) < 0:
		return nil, false
	}
	b, cell, ok := s.chosenCell()
	if !ok {
		return func(*mod.ItemData, map[string]mod.Strings) error { return gone }, true
	}
	if key == itemsCellOff {
		return func(d *mod.ItemData, _ map[string]mod.Strings) error {
			d.Rows = append(d.Rows, x.newItemMaterial(b.it, b.recordItem(), cell, false))
			return nil
		}, true
	}
	if key == itemsCellShop {
		return func(d *mod.ItemData, _ map[string]mod.Strings) error {
			d.Rows[x.cellMaterialRecord(d, b, cell)].NoShop = value == "1"
			return nil
		}, true
	}
	if f := dollSlot(strings.TrimPrefix(key, itemsCellPrefix)); f >= 0 {
		return func(d *mod.ItemData, _ map[string]mod.Strings) error {
			d.Rows[x.cellMaterialRecord(d, b, cell)].Doll[f] = ""
			return nil
		}, true
	}
	if number, ok := strings.CutPrefix(key, itemsCellNum); ok {
		return func(d *mod.ItemData, _ map[string]mod.Strings) error {
			return x.pairNumberEdit(&d.Rows[x.cellMaterialRecord(d, b, cell)], number, value)
		}, true
	}
	return func(d *mod.ItemData, sets map[string]mod.Strings) error {
		return setItemMaterialName(&d.Rows[x.cellMaterialRecord(d, b, cell)], sets, lang, value, gone)
	}, true
}

// cellSprite imports the host picture source as the picture of the chosen
// cell in one draft step: an empty cell becomes an item the mod adds, a
// game cell takes its own picture. The doll draws a new pair with its row's
// figure sheets, as the item layer serves them.
func (s *mapInspectionEdits) cellSprite(field, source string, replace bool) (*ui.InspectionDocument, error) {
	x := s.inspector
	b, cell, ok := s.chosenCell()
	if !ok {
		return nil, wordErr("editor.items.err.gone", itemsCellSprite)
	}
	_, d, err := s.importItemSprite(source, field, replace, func() (*ui.InspectionDocument, error) {
		return s.cellSprite(field, source, true)
	}, func(d *mod.ItemData, _ map[string]mod.Strings, rel string) error {
		r := &d.Rows[x.cellMaterialRecord(d, b, cell)]
		if f := dollSlot(field); f >= 0 {
			r.Doll[f] = rel
		} else {
			r.Sprite = rel
		}
		return nil
	})
	return d, err
}
