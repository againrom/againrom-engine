package game

import (
	"fmt"
	"image"
	"image/draw"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
)

// The items page's keys: a record's field is "<record>.<id>.<field>", the
// record being an added "item" or "weapon" row by its key or a "change" or
// "material" by its place in the file; the "new." fields add a record from
// the install item chosen.
const (
	itemsNewTreasure = "new.treasure"
)

// newTreasurePrice is the price a treasure the page adds starts with.
const newTreasurePrice = 100

// itemNumber is one number of an added row and of a change of a game item:
// its field, whose label is the word editor.items.<field>, the kinds of
// added row that have it, and where the row and the change hold it.
type itemNumber struct {
	field  string
	kinds  []mod.ItemKind
	row    func(r *mod.ItemRow) *int32
	change func(c *mod.ItemChange) **int32
}

func (n itemNumber) word() string { return "editor.items." + n.field }

var itemNumbers = []itemNumber{
	{"defence", []mod.ItemKind{mod.ItemArmour}, func(r *mod.ItemRow) *int32 { return &r.Defence }, func(c *mod.ItemChange) **int32 { return &c.Defence }},
	{"absorption", []mod.ItemKind{mod.ItemArmour}, func(r *mod.ItemRow) *int32 { return &r.Absorption }, func(c *mod.ItemChange) **int32 { return &c.Absorption }},
	{"weight", []mod.ItemKind{mod.ItemArmour}, func(r *mod.ItemRow) *int32 { return &r.Weight }, func(c *mod.ItemChange) **int32 { return &c.Weight }},
	{"price", []mod.ItemKind{mod.ItemArmour, mod.ItemTreasure}, func(r *mod.ItemRow) *int32 { return &r.Price }, func(c *mod.ItemChange) **int32 { return &c.Price }},
}

// installItem is one row of the install's armour, shield or weapon table as
// the items page offers it: its table, its name as the items file spells it,
// its row, the code class it composes and the code of its first allowed pair,
// the name the game shows for that code, in UTF-8, and its material masks;
// empty marks a weapon row the game makes no item of.
type installItem struct {
	table, name, shown string
	row, class         int
	code               int64
	masks              [data.ShopShapes]uint16
	empty              bool
}

// installItems is the one list of the install's item rows the items page
// offers: armour, then shields, then weapons. A name a table holds twice is
// offered once, as the item layer keys its first row; a weapon the game has
// no name for is not offered unless its masks allow no pair, then by its
// row's name as empty, and an armour it has none for is its row's name.
func (x *MapInspector) installItems() []installItem {
	t := x.contextBase().table
	if t == nil {
		return nil
	}
	var out []installItem
	for _, c := range []struct {
		table string
		base  data.Collection
		class func([]int32) int
	}{{"armour", t.Armors, data.ArmorShopClass}, {"shield", t.Shields, data.ShieldShopClass}, {"weapon", t.Weapons, data.WeaponShopClass}} {
		if c.base == nil {
			continue
		}
		seen := map[string]bool{}
		for r := range data.CatalogueRows(c.base, c.class) {
			if seen[r.Name] {
				continue
			}
			seen[r.Name] = true
			code := r.Code(r.FirstPair())
			shown, ok := x.installItemName(code)
			empty := r.Masks == [data.ShopShapes]uint16{}
			if !ok && c.table == "weapon" && !empty {
				continue
			}
			if !ok {
				shown = vfs.DecodeText([]byte(r.Name))
			}
			out = append(out, installItem{table: c.table, name: r.Name, shown: shown, row: r.Row, class: r.Class, code: int64(code), masks: r.Masks, empty: empty && c.table == "weapon"})
		}
	}
	return out
}

// installItemName is the name the game shows for an item code, in UTF-8: the
// install's own name, else the one its composer row builds; false for a code
// the game names by no word. The install stores the name in its code page;
// this is where the mod pages decode it, as the engine decodes stored text.
func (x *MapInspector) installItemName(code data.ItemCode) (string, bool) {
	name := x.fontUTF8(mapload.ItemDisplayName(x.table, mapload.ItemSubject{Code: code, Form: mapload.ItemNameWeapon}))
	if name == "" {
		return "", false
	}
	return name, true
}

// itemSlotName is the items file's name of the slot numbered no; "" for a
// slot a mod item cannot take.
func itemSlotName(no int) string {
	for n, v := range mod.ItemSlots {
		if v == no {
			return n
		}
	}
	return ""
}

// anyItem, armourBase, weaponBase and standInFor are the filters of the
// install items each choice offers: any row, an armour or shield a mod
// item can be worn as, a weapon, and an armour or shield worn in slot.
func anyItem(installItem) bool { return true }

func armourBase(it installItem) bool { return it.table != "weapon" && itemSlotName(it.class) != "" }

func weaponBase(it installItem) bool { return it.table == "weapon" && !it.empty }

func standInFor(slot int) func(installItem) bool {
	return func(it installItem) bool { return it.table != "weapon" && it.class == slot }
}

// installFind is the install item named name; false for none.
func installFind(items []installItem, name string) (installItem, bool) {
	i := slices.IndexFunc(items, func(it installItem) bool { return it.name == name })
	if i < 0 {
		return installItem{}, false
	}
	return items[i], true
}

// itemChoice is a choice field of the install items keep admits, by their
// game names and pictures, then of the rows the mod adds in own; an
// install item's value is its place in items counted from 1, an own row's
// follows them. The record's item named current is the value; prompt
// offers a first choice that picks none.
func (s *mapInspectionEdits) itemChoice(key, label, help, current string, items []installItem, keep func(installItem) bool, own []mod.ItemRow, prompt bool) ui.InspectionField {
	x := s.inspector
	f := ui.InspectionField{Key: key, Label: label, Meaning: help, Icons: map[int64]*image.RGBA{}}
	if prompt {
		f.Choices = append(f.Choices, x.wordChoice(0, "editor.items.pick"))
	}
	for i, it := range items {
		if !keep(it) {
			continue
		}
		v := int64(i + 1)
		_, icon := s.ItemLook(it.code)
		f.Choices = append(f.Choices, x.textChoice(v, it.shown))
		if icon != nil {
			f.Icons[v] = icon
		}
		if it.name == current {
			f.Value = v
		}
	}
	for j, w := range own {
		v := int64(len(items) + 1 + j)
		f.Choices = append(f.Choices, x.textChoice(v, itemPlaceName(w.Name, w.Key)))
		if f.ChoiceRows == nil {
			f.ChoiceRows = map[int64]string{}
		}
		f.ChoiceRows[v] = w.Kind.Table() + "." + w.Key
		if w.Key == current {
			f.Value = v
		}
	}
	return f
}

// materialRows are the rows of items a material record may name besides the
// install's: the armour, shield and weapon rows the mod adds, in file order.
func materialRows(items mod.ItemData) []mod.ItemRow {
	return slices.DeleteFunc(slices.Clone(items.Rows), func(r mod.ItemRow) bool { return r.Kind != mod.ItemArmour && r.Kind != mod.ItemWeapon })
}

// pickedItem is the name the items file spells for the choice value of an
// itemChoice over the same items, keep and own; false for a value it does
// not offer.
func pickedItem(value string, items []installItem, keep func(installItem) bool, own []mod.ItemRow) (installItem, string, bool) {
	v, err := strconv.Atoi(value)
	switch {
	case err != nil || v < 1:
		return installItem{}, "", false
	case v <= len(items) && keep(items[v-1]):
		return items[v-1], items[v-1].name, true
	case v > len(items) && v-len(items) <= len(own):
		return installItem{}, own[v-len(items)-1].Key, true
	}
	return installItem{}, "", false
}

// itemNames is the items page's rowText: a name key the project's strings
// lack reads as "?"; the mod's context refuses it in the reader's words.
func (s *mapInspectionEdits) itemNames(d *editorModDocument) (func(key string) (string, bool), error) {
	look, err := d.textLookup(s.inspector.pageLanguage())
	if err != nil {
		return nil, err
	}
	return func(key string) (string, bool) {
		if v, ok := look(key); ok && v != "" && utf8.RuneCountInString(v) <= 40 {
			return v, true
		}
		return "?", true
	}, nil
}

// itemPicture is the picture of an item sprite file b.
func itemPicture(b []byte) (image.Image, error) { return decodeModPicture(b, itemPictureRule) }

// itemsPicture is the picture the items page shows for a record: the
// draft's picture at rel, else the game item's picture by code; nil for
// none.
func (s *mapInspectionEdits) itemsPicture(rel string, code int64) *image.RGBA {
	return s.itemsPictureBy(rel, code, itemPicture)
}

// itemsPictureBy is itemsPicture with the draft's picture read by read.
func (s *mapInspectionEdits) itemsPictureBy(rel string, code int64, read func([]byte) (image.Image, error)) *image.RGBA {
	if rel != "" {
		d, err := s.projectOrOpen()
		if err != nil {
			return nil
		}
		pic, err := read(d.Files[rel])
		if err != nil {
			return nil
		}
		out := image.NewRGBA(image.Rect(0, 0, pic.Bounds().Dx(), pic.Bounds().Dy()))
		draw.Draw(out, out.Bounds(), pic, pic.Bounds().Min, draw.Src)
		return out
	}
	if code > 0 {
		_, icon := s.ItemLook(code)
		return icon
	}
	return nil
}

// itemPictureFields are the picture field of a record's key field (its inventory
// sprite or a doll layer) holding rel and the look beside it: the draft's
// picture, else for a sprite the game item code's own; a doll layer drawn at
// half its side, and none while it is empty.
func (s *mapInspectionEdits) itemPictureFields(key, field, rel string, code int64) []ui.InspectionField {
	x := s.inspector
	f := workspaceText(key+field, x.word("editor.items."+field), rel)
	f.Meaning, f.Pick = x.word("editor.items.sprite.help"), []string{"png"}
	read, lookKey := itemPicture, "look"
	if field != "sprite" {
		f.Meaning = x.word("editor.items.doll.help")
		read, lookKey = dollLayerPreview, field+"look"
	}
	fs := []ui.InspectionField{f}
	if pic := s.itemsPictureBy(rel, code, read); pic != nil {
		fs = append(fs, ui.InspectionField{Key: key + lookKey, ReadOnly: true, Picture: pic})
	} else if rel != "" {
		fs = append(fs, x.pageLine(ui.NoteInfo, key+"nopicture", "", x.word("editor.items.sprite.missing")))
	}
	return fs
}

// rowOff reports that a change of items switches the row key off.
func rowOff(items mod.ItemData, key string) bool {
	off := false
	for _, c := range items.Changes {
		if c.Item == key && c.Off != nil {
			off = *c.Off
		}
	}
	return off
}

// ownItem reports that key names an armour or weapon row the mod adds.
func ownItem(items mod.ItemData, key string) bool {
	return slices.ContainsFunc(items.Rows, func(r mod.ItemRow) bool { return r.Kind.Keyed() && r.Key == key })
}

// itemThings is the number of things the items page lists: each added row,
// each change of a game item and each material record. A change of an added
// row is that row's switch, not a thing of its own.
func itemThings(items mod.ItemData) int {
	n := len(items.Rows)
	for _, c := range items.Changes {
		if !ownItem(items, c.Item) {
			n++
		}
	}
	return n
}

// itemsFields is the items page: the choices that add a record, then each
// record's fields, each row the mod adds, each change of a game item and
// each material record under its heading where every is set, else the
// grid of the chosen base (itemsGrid). Every item is chosen by its game
// name and picture, every picture through the file choice; names are typed
// per language and numbers as numbers.
func (s *mapInspectionEdits) itemsFields(read pageView) ([]ui.InspectionField, error) {
	x := s.inspector
	items, sets := read.Items, read.Strings
	install := x.installItems()
	var out []ui.InspectionField
	addTreasure := workspaceText(itemsNewTreasure, x.word("editor.items.new.treasure"), "")
	addTreasure.Pick, addTreasure.Meaning = []string{"png"}, x.word("editor.items.new.treasure.help")
	out = append(out, addTreasure, ui.InspectionField{Key: itemsNewThing, Label: x.word("editor.items.new.thing"), Meaning: x.word("editor.items.new.thing.help"), Action: true})
	var blocks []itemBlock
	// block is one record's fields under its heading, owned by the base
	// whose view shows it, and by its cell for a material record; own marks
	// the fields of the added row the base is.
	block := func(owner string, cell int, own bool, head string, fields ...ui.InspectionField) {
		blocks = append(blocks, itemBlock{owner: owner, cell: cell, own: own, head: head, fields: fields})
	}
	heads := map[string]bool{}
	group := func(head string, fields ...ui.InspectionField) {
		// Two records may carry one name (two armours from one game item); a
		// group is one record, so a repeated heading takes its number.
		for n := 2; heads[head]; n++ {
			head = fmt.Sprintf("%s (%d)", head, n)
		}
		heads[head] = true
		for _, f := range fields {
			f.Group = head
			out = append(out, f)
		}
	}
	choice := func(key, label, help string, value int64, words ...string) ui.InspectionField {
		f := ui.InspectionField{Key: key, Label: x.word(label), Meaning: x.word(help), Value: value}
		for i, w := range words {
			f.Choices = append(f.Choices, x.wordChoice(int64(i+1), w))
		}
		return f
	}
	num := func(key, label, help string, v int32) ui.InspectionField {
		f := workspaceText(key, x.word(label), strconv.Itoa(int(v)))
		f.Meaning = x.word(help)
		return f
	}
	names := func(k, nameKey string) []ui.InspectionField {
		return langTextPair(x.editorTextLanguage(), k+"name", x.word("editor.items.name"), x.word("editor.items.name.help"), func(l string) string {
			if nameKey == "" {
				return ""
			}
			return sets[l][nameKey]
		}, 0)
	}
	switchRow := func(key string, off bool) []ui.InspectionField {
		label := x.word("editor.items.off")
		var fs []ui.InspectionField
		if off {
			label = x.word("editor.items.on")
			fs = append(fs, x.pageLine(ui.NoteInfo, key+"state", "", x.word("editor.items.isoff")))
		}
		return append(fs, ui.InspectionField{Key: key + "off", Label: label, Action: true, Column: 1})
	}
	// offTag marks the heading of a switched-off record, so the list shows it.
	offTag := func(head string, off bool) string {
		if off {
			return fmt.Sprintf(x.word("editor.items.headoff"), head)
		}
		return head
	}
	remove := func(key string) ui.InspectionField {
		return ui.InspectionField{Key: key + "remove", Label: x.word("editor.items.remove"), Action: true, Column: 1}
	}
	codeOf := func(name string) int64 {
		if it, ok := installFind(install, name); ok {
			return it.code
		}
		return 0
	}
	// added is the block of the added row r: its name, its own fields, its
	// picture over that of the game item code, what the page keeps for it,
	// its switch and its removal.
	added := func(r mod.ItemRow, head string, code int64, kept []string, own ...ui.InspectionField) {
		id := r.Kind.Table()
		k, off := id+"."+r.Key+".", rowOff(items, r.Key)
		fields := append(names(k, r.NameKey), own...)
		fields = append(fields, s.itemPictureFields(k, "sprite", r.Sprite, code)...)
		fields = append(fields, x.keptLines(k, kept...)...)
		fields = append(fields, switchRow(k, off)...)
		block(id+":"+r.Key, 0, true, offTag(fmt.Sprintf(x.word(head), itemPlaceName(r.Name, r.Key)), off), append(fields, remove(k))...)
	}
	slots := mod.ItemSlotNames()
	suits := modItemSuits
	var suitWords []string
	for _, v := range suits {
		suitWords = append(suitWords, v.word)
	}
	for _, r := range items.Of(mod.ItemArmour) {
		k := "item." + r.Key + "."
		slot := ui.InspectionField{Key: k + "slot", Label: x.word("editor.items.slot"), Meaning: x.word("editor.items.slot.help"), Value: int64(slices.Index(slots, r.Slot) + 1)}
		for i, n := range slots {
			slot.Choices = append(slot.Choices, x.textChoice(int64(i+1), x.equipmentSlotLabel(n)))
		}
		suit := int64(slices.IndexFunc(suits, func(v itemSuit) bool { return v.suit == r.Suit }) + 1)
		forField := x.pageLine(ui.NoteNone, k+"for", "", x.word("editor.tables.none"))
		if len(suits) > 0 {
			forField = choice(k+"for", "editor.items.for", "editor.items.for.help", suit, suitWords...)
		}
		shop := int64(1)
		if r.Stock {
			shop = 2
		}
		fields := []ui.InspectionField{slot,
			s.itemChoice(k+"stand-in", x.word("editor.items.standin"), x.word("editor.items.standin.help"), r.StandIn, install, standInFor(r.SlotNo), nil, false),
			forField,
			choice(k+"shop", "editor.items.shop", "editor.items.shop.help", shop, "editor.items.no", "editor.items.yes")}
		for _, n := range itemNumbers {
			fields = append(fields, num(k+n.field, n.word(), n.word()+".help", *n.row(&r)))
		}
		var kept []string
		if r.Layer != "" {
			kept = append(kept, x.word("editor.items.kept.layer"))
		}
		if r.Figure != "" {
			kept = append(kept, x.word("editor.items.kept.figure"))
		}
		added(r, "editor.items.armour", codeOf(r.StandIn), kept, fields...)
	}
	for _, w := range items.Of(mod.ItemWeapon) {
		k := "weapon." + w.Key + "."
		fields := []ui.InspectionField{s.itemChoice(k+"base", x.word("editor.items.base"), x.word("editor.items.base.help"), w.Base, install, weaponBase, nil, false)}
		for _, wp := range mod.WeaponParams {
			fields = append(fields, x.weaponParamField(k, wp, w.Params, "editor.items.param.keep", "editor.items.param.keep.help"))
		}
		added(w, "editor.items.weapon", codeOf(w.Base), nil, fields...)
	}
	for _, r := range items.Of(mod.ItemTreasure) {
		added(r, "editor.items.treasure", 0, nil, num("treasure."+r.Key+".price", "editor.items.price", "editor.items.treasure.price.help", r.Price))
	}
	for _, r := range items.Of(mod.ItemThing) {
		added(r, "editor.items.thing", codeOf(r.Base), nil, s.thingFields(r, install, materialRows(items))...)
	}
	for i, c := range items.Changes {
		if ownItem(items, c.Item) {
			continue
		}
		k := "change." + strconv.Itoa(i) + "."
		fields := []ui.InspectionField{s.itemChoice(k+"item", x.word("editor.items.pair.item"), x.word("editor.items.new.change.help"), c.Item, install, anyItem, nil, false)}
		it, _ := installFind(install, c.Item)
		for _, n := range itemNumbers {
			if it.table == "weapon" && (n.field == "defence" || n.field == "absorption") {
				continue
			}
			value := ""
			if v := *n.change(&c); v != nil {
				value = strconv.Itoa(int(*v))
			}
			f := workspaceText(k+n.field, x.word(n.word()), value)
			f.Meaning = x.word(n.word()+".help") + " " + x.word("editor.items.unchanged")
			fields = append(fields, f)
		}
		for _, wp := range mod.ChangeParams() {
			if it.table == "weapon" || wp.Key == "for" {
				fields = append(fields, x.weaponParamField(k, wp, c.Params, "editor.items.param.unchanged", "editor.items.unchanged"))
			}
		}
		if c.Off != nil && !*c.Off {
			fields = append(fields, x.keptLines(k, x.word("editor.items.kept.off"))...)
		}
		fields = append(fields, switchRow(k, c.Off != nil && *c.Off)...)
		name := c.Item
		if it.name != "" {
			name = it.shown
		}
		block(itemRecordOwner(items, install, c.Item), 0, false, offTag(fmt.Sprintf(x.word("editor.items.change"), name), c.Off != nil && *c.Off), append(fields, remove(k))...)
	}
	t := x.contextBase().table
	for i, m := range items.Of(mod.ItemMaterial) {
		k := "material." + strconv.Itoa(i) + "."
		allow := int64(2)
		if m.Allow {
			allow = 1
		}
		fields := []ui.InspectionField{s.itemChoice(k+"item", x.word("editor.items.pair.item"), x.word("editor.items.pair.item.help"), m.Item, install, anyItem, materialRows(items), false)}
		shape, material := -1, -1
		if t != nil {
			var f ui.InspectionField
			f, shape = s.scaleChoice(k+"tier", x.word("editor.items.pair.tier"), x.word("editor.items.pair.tier.help"), "tier", t.Shapes, data.ShopShapes, m.Tier)
			fields = append(fields, f)
			f, material = s.scaleChoice(k+"material", x.word("editor.items.pair.material"), x.word("editor.items.pair.material.help"), "material", t.Materials, data.ShopMaterials, m.Material)
			fields = append(fields, f)
		}
		fields = append(fields, choice(k+"allow", "editor.items.allow", "editor.items.allow.help", allow, "editor.items.allow.yes", "editor.items.allow.no"))
		if m.Allow {
			fields = append(fields, names(k, m.NameKey)...)
		}
		name := m.Item
		if it, ok := installFind(install, m.Item); ok {
			name = it.shown
			if shape >= 0 && material >= 0 {
				fields = append(fields, s.itemPictureFields(k, "sprite", m.Sprite, int64(data.ComposeItemCode(material, it.class, shape, it.row)))...)
			}
		} else if w := slices.IndexFunc(materialRows(items), func(r mod.ItemRow) bool { return r.Key == m.Item }); w >= 0 {
			name = itemPlaceName(materialRows(items)[w].Name, m.Item)
			fields = append(fields, s.itemPictureFields(k, "sprite", m.Sprite, 0)...)
		}
		for i := range mod.DollFigures {
			fields = append(fields, s.itemPictureFields(k, mod.DollKey(i), m.Doll[i], 0)...)
		}
		head := fmt.Sprintf(x.word("editor.items.material"), name)
		if t != nil && shape >= 0 && material >= 0 {
			// Two records of one item differ by tier, material and allowed or
			// forbidden; the heading says which.
			state := x.word("editor.items.state.allow")
			if !m.Allow {
				state = x.word("editor.items.state.forbid")
			}
			head = fmt.Sprintf(x.word("editor.items.materialstate"), head, x.scaleText("tier", t.Shapes, shape), x.scaleText("material", t.Materials, material), state)
		}
		cell := 0
		if shape >= 0 && material >= 0 {
			cell = itemCellValue(shape, material)
		}
		block(itemRecordOwner(items, install, m.Item), cell, false, head, append(fields, remove(k))...)
	}
	if read.every {
		for _, b := range blocks {
			group(b.head, b.fields...)
		}
		return out, nil
	}
	return s.itemsGrid(out, blocks, items, install), nil
}

// scaleText is entry i of the tier or material scale sc by its word on axis.
func (x *MapInspector) scaleText(axis string, sc data.ScaleTable, i int) string {
	name := sc.EntryName(i)
	return x.itemGroupText(axis, name, data.RowKey(name))
}

// materialOrder is the indices 0..n-1 of the first n entries of sc in the
// order the map editor lists materials: bronze, iron, steel, mithrill,
// adamantium, meteoric, crystal, silver, gold, leather, hard leather,
// dragon leather, wood, magic wood, bone, none. Entries named otherwise
// follow in index order; nil sc gives none, and n stops at sc.Len().
func materialOrder(sc data.ScaleTable, n int) []int {
	order := []string{
		"Bronze", "Iron", "Steel", "Mithrill", "Adamantium", "Meteoric",
		"Crystal", "Silver", "Gold", "Leather", "Hard Leather",
		"Dragon Leather", "Wood", "Magic Wood", "Bone", "None",
	}
	if sc == nil {
		return nil
	}
	n = min(max(n, 0), sc.Len())
	rank := make(map[string]int, len(order))
	for i, name := range order {
		rank[name] = i
	}
	buckets := make([][]int, len(order))
	var rest []int
	for i := range n {
		if k, ok := rank[sc.EntryName(i)]; ok {
			buckets[k] = append(buckets[k], i)
		} else {
			rest = append(rest, i)
		}
	}
	out := make([]int, 0, n)
	for _, bucket := range buckets {
		out = append(out, bucket...)
	}
	return append(out, rest...)
}

// scaleChoice is a choice of the first n entries of the tier or material
// scale sc, each by its word on axis, valued by its place counted from 1;
// the entry named current is the value, whose index it returns too.
func (s *mapInspectionEdits) scaleChoice(key, label, help, axis string, sc data.ScaleTable, n int, current string) (ui.InspectionField, int) {
	x := s.inspector
	f := ui.InspectionField{Key: key, Label: label, Meaning: help}
	at := -1
	var indices []int
	if sc != nil {
		if axis == "material" {
			indices = materialOrder(sc, n)
		} else {
			for i := 0; i < sc.Len() && i < n; i++ {
				indices = append(indices, i)
			}
		}
	}
	for _, i := range indices {
		name := sc.EntryName(i)
		f.Choices = append(f.Choices, x.textChoice(int64(i+1), x.itemGroupText(axis, name, data.RowKey(name))))
		if name == current {
			f.Value, at = int64(i+1), i
		}
	}
	return f, at
}

// weaponParamField is the field "<k><key>" of parameter wp a weapon row or a
// change sets in set: a number typed, empty keeping the row's, or a choice
// of its words after a first, keep, that keeps the row's; keepHelp says
// what an empty number keeps.
func (x *MapInspector) weaponParamField(k string, wp mod.WeaponParam, set []mod.WeaponParamValue, keep, keepHelp string) ui.InspectionField {
	i := slices.IndexFunc(set, func(v mod.WeaponParamValue) bool { return v.Key == wp.Key })
	label, help := x.word("editor.items.param."+wp.Key), x.word("editor.items.param."+wp.Key+".help")
	if wp.Words == nil {
		value := ""
		if i >= 0 {
			value = strconv.Itoa(int(set[i].Value))
		}
		f := workspaceText(k+wp.Key, label, value)
		f.Meaning = help + " " + x.word(keepHelp)
		return f
	}
	f := ui.InspectionField{Key: k + wp.Key, Label: label, Meaning: help, Value: 1, Choices: []ui.InspectionChoice{x.wordChoice(1, keep)}}
	for j, w := range wp.Words {
		f.Choices = append(f.Choices, x.wordChoice(int64(j+2), "editor.items.param."+wp.Key+"."+w.Word))
		if i >= 0 && set[i].Value == w.Value {
			f.Value = int64(j + 2)
		}
	}
	return f
}

// setWeaponParam makes value, as weaponParamField takes it, the value of the
// parameter key in params: a number or a word's choice, or none, which keeps
// the row's. False for a key no parameter has.
func (x *MapInspector) setWeaponParam(params *[]mod.WeaponParamValue, key, value string, gone error) (bool, error) {
	at := slices.IndexFunc(mod.WeaponParams, func(p mod.WeaponParam) bool { return p.Key == key })
	if at < 0 {
		return false, nil
	}
	wp := mod.WeaponParams[at]
	*params = slices.DeleteFunc(slices.Clone(*params), func(v mod.WeaponParamValue) bool { return v.Key == key })
	if wp.Words != nil {
		v, err := strconv.Atoi(value)
		if err != nil || v < 1 || v > len(wp.Words)+1 {
			return true, gone
		}
		if v > 1 {
			*params = append(*params, mod.WeaponParamValue{WeaponParam: wp, Value: wp.Words[v-2].Value})
		}
		return true, nil
	}
	if value == "" {
		return true, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil {
		return true, wordErr("editor.items.err.number", wordRef("editor.items.param."+key), value)
	}
	*params = append(*params, mod.WeaponParamValue{WeaponParam: wp, Value: int32(n)})
	return true, nil
}

// shippedItemRow is the install's row named name in the armour, shield or
// weapon table, with the tables' scales; false when no table holds it.
func (x *MapInspector) shippedItemRow(name string) (params []int32, ok bool) {
	t := x.contextBase().table
	if t == nil {
		return nil, false
	}
	for _, c := range []data.Collection{t.Armors, t.Shields, t.Weapons} {
		if c == nil {
			continue
		}
		for row := 1; row < c.Len(); row++ {
			if c.EntryName(row) == name {
				return c.EntryParams(row), true
			}
		}
	}
	return nil, false
}

func (s *mapInspectionEdits) itemsEdit(key, value string) (*ui.InspectionDocument, error) {
	if value == "0" && slices.Contains(itemsPrompts, key) {
		return nil, nil
	}
	switch key {
	case itemsSlotKey, itemsBaseKey, itemsGridKey:
		return nil, s.itemsView(key, value)
	case itemsCellSprite:
		if value != "" {
			return s.cellSprite("sprite", value, false)
		}
	}
	if f, ok := strings.CutPrefix(key, itemsCellPrefix); ok && dollSlot(f) >= 0 && value != "" {
		return s.cellSprite(f, value, false)
	}
	if key == itemsNewTreasure && value != "" {
		return s.newTreasure(value, false)
	}
	if record, id, field, ok := modRowIDs(key, 1); ok && (field == "sprite" || record == "material" && dollSlot(field) >= 0) && value != "" {
		switch record {
		case "item", "weapon", "treasure", "thing":
			_, d, err := s.ImportItemSprite(id, value, false)
			return d, err
		case "material":
			return s.materialSprite(id, field, value, false)
		}
	}
	return s.editKind(func(k kindFiles) error { return s.itemsDraft(k, key, value) })
}

// itemsPrompts are the items page's choices that add a record; their
// first choice, 0, adds none.
var itemsPrompts []string

// itemsRows is the items page written whole: the added armour and weapon
// rows by their keys, the changes of game items and the material records
// by their places in the file.
var itemsRows = pageRows{kinds: []pageKind{
	keyedItemKind(mod.ItemArmour),
	keyedItemKind(mod.ItemWeapon),
	{name: "change", placed: true, ids: func(_ *mapInspectionEdits, d mod.Data) []string {
		var ids []string
		for i, c := range d.Items.Changes {
			if !ownItem(d.Items, c.Item) {
				ids = append(ids, strconv.Itoa(i))
			}
		}
		return ids
	}},
	placedKind("material", func(d mod.Data) int { return len(d.Items.Of(mod.ItemMaterial)) }),
	keyedItemKind(mod.ItemTreasure),
	keyedItemKind(mod.ItemThing),
}, draft: (*mapInspectionEdits).itemsDraft, page: (*mapInspectionEdits).itemsFields, edit: (*mapInspectionEdits).itemsEdit, free: []string{itemsSlotKey, itemsBaseKey, itemsGridKey}, files: func(*editorModDocument) []string { return itemFiles() },
	text: func(s *mapInspectionEdits) rowText { return s.itemNames }}

// keyedItemKind is the page kind of the added rows of kind k, by their keys.
func keyedItemKind(k mod.ItemKind) pageKind {
	return pageKind{name: k.Table(), ids: func(_ *mapInspectionEdits, d mod.Data) []string {
		var ids []string
		for _, r := range d.Items.Of(k) {
			ids = append(ids, r.Key)
		}
		return ids
	}}
}

// itemsDraft is the items page's edit of key to value in the draft step k;
// a sprite imports its picture in the same step.
func (s *mapInspectionEdits) itemsDraft(k kindFiles, key, value string) error {
	x := s.inspector
	gone := wordErr("editor.items.err.gone", key)
	install := x.installItems()
	if value == "0" && slices.Contains(itemsPrompts, key) {
		return nil
	}
	switch key {
	case itemsNewTreasure:
		im, err := s.itemSpriteImport(value, "sprite", s.newTreasureEdit())
		if err != nil {
			return err
		}
		return k.importFiles(im)
	case itemsNewThing:
		return s.writeItemsDraft(k.w, s.newThingEdit(install))
	}
	if edit, ok := s.cellEdit(key, value); ok {
		return s.writeItemsDraft(k.w, edit)
	}
	record, id, field, ok := modRowIDs(key, 1)
	if !ok || field == "" {
		return gone
	}
	if value != "" && (field == "sprite" && (record == "item" || record == "weapon" || record == "treasure" || record == "thing" || record == "material") || record == "material" && dollSlot(field) >= 0) {
		edit := itemRowSprite(id, wordErr("editor.items.err.gone", id))
		if record == "material" {
			edit = materialSpriteEdit(id, field, wordErr("editor.items.err.gone", "material."+id+"."+field))
		}
		im, err := s.itemSpriteImport(value, field, edit)
		if err != nil {
			return err
		}
		return k.importFiles(im)
	}
	number := func(dst *int32, label string) error {
		n, err := strconv.Atoi(value)
		if err != nil {
			return wordErr("editor.items.err.number", label, value)
		}
		*dst = int32(n)
		return nil
	}
	optional := func(dst **int32, label string) error {
		if value == "" {
			*dst = nil
			return nil
		}
		var n int32
		if err := number(&n, label); err != nil {
			return err
		}
		*dst = &n
		return nil
	}
	pick := func(n int) (int, error) {
		v, err := strconv.Atoi(value)
		if err != nil || v < 1 || v > n {
			return 0, gone
		}
		return v - 1, nil
	}
	at := slices.IndexFunc(itemNumbers, func(n itemNumber) bool { return n.field == field })
	return s.writeItemsDraft(k.w, func(d *mod.ItemData, sets map[string]mod.Strings) error {
		if lang, ok := strings.CutPrefix(field, "name."); ok {
			if record == "item" || record == "weapon" || record == "treasure" || record == "thing" {
				return setItemRowName(d, sets, record, id, lang, value, gone)
			}
			if record == "material" {
				n, err := strconv.Atoi(id)
				if err != nil || n < 0 {
					return gone
				}
				i := d.Nth(mod.ItemMaterial, n)
				if i < 0 || !d.Rows[i].Allow {
					return gone
				}
				return setItemMaterialName(&d.Rows[i], sets, lang, value, gone)
			}
		}
		if n := slices.IndexFunc(addedKinds, func(k mod.ItemKind) bool { return k.Table() == record }); n >= 0 {
			i := d.Find(addedKinds[n], id)
			if i < 0 {
				return gone
			}
			r := &d.Rows[i]
			switch {
			case field == "sprite":
				// A treasure always shows a picture: an empty sprite keeps it.
				if r.Kind != mod.ItemTreasure {
					r.Sprite = ""
				}
			case field == "off":
				switchItemRow(d, id)
			case field == "remove":
				removeItemRow(d, id)
			case r.Kind == mod.ItemThing && field == "base":
				_, name, ok := pickedItem(value, install, thingBaseRow, materialRows(*d))
				if !ok {
					return gone
				}
				r.Base = name
			case at >= 0 && slices.Contains(itemNumbers[at].kinds, r.Kind):
				return number(itemNumbers[at].row(r), x.word(itemNumbers[at].word()))
			case addedItemFields[r.Kind] != nil:
				return addedItemFields[r.Kind](x, r, field, value, install, pick, gone)
			default:
				return gone
			}
			return nil
		}
		switch record {
		case "change", "material":
			n, err := strconv.Atoi(id)
			if err != nil || n < 0 || record == "change" && n >= len(d.Changes) || record == "material" && d.Nth(mod.ItemMaterial, n) < 0 {
				return gone
			}
			if record == "material" {
				return x.setItemMaterial(d, n, field, value, install, pick, gone)
			}
			c := &d.Changes[n]
			if at >= 0 {
				return optional(itemNumbers[at].change(c), x.word(itemNumbers[at].word()))
			}
			switch field {
			case "item":
				_, name, ok := pickedItem(value, install, anyItem, nil)
				if !ok {
					return gone
				}
				c.Item = name
			case "off":
				if c.Off != nil && *c.Off {
					c.Off = nil
					return nil
				}
				on := true
				c.Off = &on
			case "remove":
				d.Changes = slices.Delete(d.Changes, n, n+1)
			default:
				if ok, err := x.setWeaponParam(&c.Params, field, value, gone); ok {
					return err
				}
				return gone
			}
		default:
			return gone
		}
		return nil
	})
}

// addedItemFields sets the fields only an added row of that kind has; pick
// reads the value as one of n choices.
var addedItemFields = map[mod.ItemKind]func(x *MapInspector, r *mod.ItemRow, field, value string, install []installItem, pick func(n int) (int, error), gone error) error{
	mod.ItemArmour: (*MapInspector).setArmourField,
	mod.ItemWeapon: (*MapInspector).setWeaponField,
	mod.ItemThing:  (*MapInspector).setThingField,
}

func (x *MapInspector) setArmourField(r *mod.ItemRow, field, value string, install []installItem, pick func(int) (int, error), gone error) error {
	switch field {
	case "slot":
		n, err := pick(len(mod.ItemSlotNames()))
		if err != nil {
			return err
		}
		r.Slot = mod.ItemSlotNames()[n]
		r.SlotNo = mod.ItemSlots[r.Slot]
		if j := slices.IndexFunc(install, standInFor(r.SlotNo)); j >= 0 && !standInFor(r.SlotNo)(installOf(install, r.StandIn)) {
			r.StandIn = install[j].name
		}
	case "stand-in":
		_, name, ok := pickedItem(value, install, standInFor(r.SlotNo), nil)
		if !ok {
			return gone
		}
		r.StandIn = name
	case "for":
		if len(modItemSuits) == 0 {
			return wordErr("editor.tables.none")
		}
		n, err := pick(len(modItemSuits))
		if err != nil {
			return err
		}
		r.Suit = modItemSuits[n].suit
	case "shop":
		n, err := pick(2)
		if err != nil {
			return err
		}
		r.Stock = n == 1
	default:
		return gone
	}
	return nil
}

func (x *MapInspector) setWeaponField(r *mod.ItemRow, field, value string, install []installItem, _ func(int) (int, error), gone error) error {
	if field != "base" {
		if ok, err := x.setWeaponParam(&r.Params, field, value, gone); ok {
			return err
		}
		return gone
	}
	_, name, ok := pickedItem(value, install, weaponBase, nil)
	if !ok {
		return gone
	}
	r.Base = name
	return nil
}

// installOf is the install item named name; the zero item for none.
func installOf(items []installItem, name string) installItem {
	it, _ := installFind(items, name)
	return it
}

// setItemRowName sets the name of the added row id of record in lang: its
// text under the row's name key, which the one key maker makes when the row
// has none; an empty name leaves the language without the text.
func setItemRowName(d *mod.ItemData, sets map[string]mod.Strings, record, id, lang, value string, gone error) error {
	var nameKey *string
	if k := slices.IndexFunc(addedKinds, func(k mod.ItemKind) bool { return k.Table() == record }); k >= 0 {
		if i := d.Find(addedKinds[k], id); i >= 0 {
			nameKey = &d.Rows[i].NameKey
		}
	}
	if nameKey == nil {
		return gone
	}
	return itemNameText(sets, gone, func(lang, value string) error {
		if *nameKey == "" {
			*nameKey = makeTextKey(sets, "item."+id)
		}
		return keyText{sets: sets, key: nameKey}.set(lang, value)
	}).set(lang, value)
}

// setItemMaterialName sets the optional override name of material record m in
// lang; clearing every language clears NameKey.
func setItemMaterialName(m *mod.ItemRow, sets map[string]mod.Strings, lang, value string, gone error) error {
	return itemNameText(sets, gone, keyText{sets: sets, key: &m.NameKey, base: "item.material." + m.Item,
		emptied: func(string) { m.NameKey = "" }}.set).set(lang, value)
}

// itemNameText is an item name's text in the strings files sets, stored by
// store; a language sets holds no file of answers gone.
func itemNameText(sets map[string]mod.Strings, gone error, store func(lang, value string) error) langText {
	return langText{gone: gone, store: store, bad: func(lang, _ string) error {
		if sets[lang] == nil {
			return gone
		}
		return nil
	}}
}

// newItemMaterial is the one builder of a material record for the item it,
// named name, allowing its pair or not by allow: the pair of grid cell
// (itemCellValue); with cell 0, as "new.material" adds it, the first tier
// and material its masks do not allow, the first of each for a weapon row
// the mod adds or a row that allows them all.
func (x *MapInspector) newItemMaterial(it installItem, name string, cell int, allow bool) mod.ItemRow {
	t := x.contextBase().table
	shape, material := 0, 0
	if cell > 0 {
		shape, material = itemCellOf(cell)
	} else if t != nil {
		m := it.masks
	find:
		for s := 0; s < len(m) && s < t.Shapes.Len(); s++ {
			for b := 0; b < data.ShopMaterials && b < t.Materials.Len(); b++ {
				if m[s]&(1<<uint(b)) == 0 {
					shape, material = s, b
					break find
				}
			}
		}
	}
	m := mod.ItemRow{Kind: mod.ItemMaterial, Item: name, Allow: allow}
	if t != nil {
		m.Tier, m.Material = t.Shapes.EntryName(shape), t.Materials.EntryName(material)
	}
	return m
}

// setItemMaterial makes one edit of the material record n.
func (x *MapInspector) setItemMaterial(d *mod.ItemData, n int, field, value string, install []installItem, pick func(int) (int, error), gone error) error {
	i := d.Nth(mod.ItemMaterial, n)
	m := &d.Rows[i]
	t := x.contextBase().table
	switch field {
	case "item":
		_, name, ok := pickedItem(value, install, anyItem, materialRows(*d))
		if !ok {
			return gone
		}
		m.Item = name
	case "tier", "material":
		if t == nil {
			return gone
		}
		sc, limit, dst := data.ScaleTable(t.Shapes), data.ShopShapes, &m.Tier
		if field == "material" {
			sc, limit, dst = t.Materials, data.ShopMaterials, &m.Material
		}
		v, err := pick(min(limit, sc.Len()))
		if err != nil {
			return err
		}
		*dst = sc.EntryName(v)
	case "allow":
		v, err := pick(2)
		if err != nil {
			return err
		}
		m.Allow = v == 0
		if !m.Allow {
			m.Sprite, m.Name, m.NameKey, m.Doll = "", "", "", [4]string{}
			m.Numbers, m.NoShop = nil, false
		}
	case "sprite":
		m.Sprite = ""
	case "remove":
		d.Rows = slices.Delete(d.Rows, i, i+1)
	default:
		if f := dollSlot(field); f >= 0 {
			m.Doll[f] = ""
			return nil
		}
		return gone
	}
	return nil
}

// switchItemRow switches the added row key off with a change, or back on by
// taking the change that switched it off out.
func switchItemRow(d *mod.ItemData, key string) {
	if rowOff(*d, key) {
		d.Changes = slices.DeleteFunc(d.Changes, func(c mod.ItemChange) bool { return c.Item == key })
		return
	}
	off := true
	d.Changes = append(d.Changes, mod.ItemChange{Item: key, Off: &off})
}

// removeItemRow takes the added row key out of the mod with the changes and
// material masks that name it.
func removeItemRow(d *mod.ItemData, key string) {
	d.Rows = slices.DeleteFunc(d.Rows, func(r mod.ItemRow) bool {
		return r.Kind.Keyed() && r.Key == key || r.Kind == mod.ItemMaterial && r.Item == key
	})
	d.Changes = slices.DeleteFunc(d.Changes, func(c mod.ItemChange) bool { return c.Item == key })
}

// itemFiles are the items file and the strings files of its names.
func itemFiles() []string { return append([]string{mod.ItemsFile}, textFiles()...) }

// writeItemsDraft makes edit's change of the items file and of the text of
// each language in the project w through editRows.
func (s *mapInspectionEdits) writeItemsDraft(w *editorWorkspaceState, edit func(*mod.ItemData, map[string]mod.Strings) error) error {
	if err := w.openProject(s.inspector.mod); err != nil {
		return err
	}
	return kindFiles{s: s, w: w}.editRows(s.itemNames, itemFiles(), func(d *mod.Data) error {
		err := edit(&d.Items, d.Strings)
		// A [[change]] left with no field (its last one set back to the
		// game's) is dropped: the reader refuses it.
		d.Items.Changes = slices.DeleteFunc(d.Items.Changes, mod.ItemChange.Empty)
		return err
	})
}

// ImportItemSprite copies the host file source into the open mod under
// assets/items, held to the rule the item layer reads a sprite by, and makes
// it the sprite of the added row key, in one draft step through the one
// file import.
func (s *mapInspectionEdits) ImportItemSprite(key, source string, replace bool) (_ string, _ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	return s.importItemSprite(source, "sprite", replace, func() (*ui.InspectionDocument, error) {
		_, d, err := s.ImportItemSprite(key, source, true)
		return d, err
	}, itemRowSprite(key, wordErr("editor.items.err.gone", key)))
}

// itemSpriteEdit is an items edit that takes the path a picture import gave.
type itemSpriteEdit func(d *mod.ItemData, sets map[string]mod.Strings, rel string) error

// newTreasure imports the host picture source into the open mod and adds a
// treasure that shows it, in one draft step through the one file import.
func (s *mapInspectionEdits) newTreasure(source string, replace bool) (*ui.InspectionDocument, error) {
	_, d, err := s.importItemSprite(source, "sprite", replace, func() (*ui.InspectionDocument, error) {
		return s.newTreasure(source, true)
	}, s.newTreasureEdit())
	return d, err
}

// newTreasureEdit adds a treasure showing the picture rel: its key is the
// record key rule's "treasure", numbered while held, its name in every
// language the page's word for a treasure, and its price newTreasurePrice.
func (s *mapInspectionEdits) newTreasureEdit() itemSpriteEdit {
	return func(d *mod.ItemData, sets map[string]mod.Strings, rel string) error {
		key := mod.RecordKey("treasure", func(k string) bool { return ownItem(*d, k) })
		nameKey := makeTextKey(sets, "item."+key)
		for _, l := range textLanguages() {
			sets[l][nameKey] = s.inspector.word("editor.items.treasure.name")
		}
		d.Rows = append(d.Rows, mod.ItemRow{Kind: mod.ItemTreasure, Key: key, NameKey: nameKey, Price: newTreasurePrice, Sprite: rel})
		s.chooseItemBase("treasure:"+key, 0)
		return nil
	}
}

// itemRowSprite makes rel the sprite of the added row key.
func itemRowSprite(key string, gone error) itemSpriteEdit {
	return func(d *mod.ItemData, _ map[string]mod.Strings, rel string) error {
		for _, k := range addedKinds {
			if i := d.Find(k, key); i >= 0 {
				d.Rows[i].Sprite = rel
				return nil
			}
		}
		return gone
	}
}

// importItemSprite imports the host picture source and makes edit's change
// of the items with its path in the same draft step; again repeats the
// import once a held file may be replaced.
func (s *mapInspectionEdits) importItemSprite(source, field string, replace bool, again func() (*ui.InspectionDocument, error), edit itemSpriteEdit) (string, *ui.InspectionDocument, error) {
	if err := s.prepareWorkspace(); err != nil {
		return "", nil, err
	}
	im, err := s.itemSpriteImport(source, field, edit)
	if err != nil {
		return "", nil, err
	}
	rels, d, err := s.importModFiles(nil, im, replace, again)
	if err != nil {
		return "", nil, err
	}
	return rels[0], d, nil
}

// itemSpriteImport is the host picture source on its way into the mod as
// an item sprite, with edit's change of the items given its path.
func (s *mapInspectionEdits) itemSpriteImport(source, field string, edit itemSpriteEdit) (pageImport, error) {
	slot := noSlot
	if dollSlot(field) >= 0 {
		slot = dollLayerSlot
	}
	rel, data, err := s.modAssetDraft(mod.ItemSprite.Kind, source, modAssetName(source), slot)
	if err != nil {
		return pageImport{}, err
	}
	return pageImport{files: []modDraftFile{{rel, data}}, edit: func(w *editorWorkspaceState, rels []string) error {
		return s.writeItemsDraft(w, func(d *mod.ItemData, sets map[string]mod.Strings) error { return edit(d, sets, rels[0]) })
	}}, nil
}

// materialSprite imports the host picture source as the sprite of the
// material record at place n of the items file and allows its pair: the
// reader takes a sprite on an allowed pair only, and forbidding the pair
// takes its sprite and name off.
func (s *mapInspectionEdits) materialSprite(n, field, source string, replace bool) (*ui.InspectionDocument, error) {
	_, d, err := s.importItemSprite(source, field, replace, func() (*ui.InspectionDocument, error) {
		return s.materialSprite(n, field, source, true)
	}, materialSpriteEdit(n, field, wordErr("editor.items.err.gone", "material."+n+"."+field)))
	return d, err
}

// materialSpriteEdit makes rel the sprite of the material record at place
// n and allows its pair.
func materialSpriteEdit(n, field string, gone error) itemSpriteEdit {
	return func(d *mod.ItemData, _ map[string]mod.Strings, rel string) error {
		i, err := strconv.Atoi(n)
		if err == nil && i >= 0 {
			i = d.Nth(mod.ItemMaterial, i)
		}
		if err != nil || i < 0 {
			return gone
		}
		d.Rows[i].Allow = true
		if f := dollSlot(field); f >= 0 {
			d.Rows[i].Doll[f] = rel
		} else {
			d.Rows[i].Sprite = rel
		}
		return nil
	}
}

// dollSlot is the DollFigures place the material field names a figure layer
// picture of, or -1.
func dollSlot(field string) int {
	for i := range mod.DollFigures {
		if field == mod.DollKey(i) {
			return i
		}
	}
	return -1
}

// dollLayerPreview is the doll layer picture b at half its side, the small
// look the items page shows.
func dollLayerPreview(b []byte) (image.Image, error) {
	pic, err := modPictureRGBA(b, dollPictureRule())
	if err != nil {
		return nil, err
	}
	out := image.NewRGBA(image.Rect(0, 0, pic.Bounds().Dx()/2, pic.Bounds().Dy()/2))
	for y := 0; y < out.Bounds().Dy(); y++ {
		for x := 0; x < out.Bounds().Dx(); x++ {
			out.Set(x, y, pic.At(pic.Bounds().Min.X+2*x, pic.Bounds().Min.Y+2*y))
		}
	}
	return out, nil
}
