package game

import (
	"cmp"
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
	"againrom/pkg/words"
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

// itemNumber is one number of an armour row the mod adds and of a change of a
// game item: its field and where the row and the change hold it.
type itemNumber struct {
	field  string
	row    func(r *mod.ItemRow) *int32
	change func(c *mod.ItemChange) **int32
}

var itemNumbers = []itemNumber{
	{"defence", func(r *mod.ItemRow) *int32 { return &r.Defence }, func(c *mod.ItemChange) **int32 { return &c.Defence }},
	{"absorption", func(r *mod.ItemRow) *int32 { return &r.Absorption }, func(c *mod.ItemChange) **int32 { return &c.Absorption }},
	{"weight", func(r *mod.ItemRow) *int32 { return &r.Weight }, func(c *mod.ItemChange) **int32 { return &c.Weight }},
	{"price", itemPrice, func(c *mod.ItemChange) **int32 { return &c.Price }},
}

func itemPrice(r *mod.ItemRow) *int32 { return &r.Price }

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
		for r := range data.CatalogueRows(c.base, c.class) {
			if data.FindByName(c.base, r.Name) != r.Row {
				continue
			}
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
	return installItemName(x.table, x.fontUTF8, code)
}

func installItemName(table *mapload.Table, decode func(string) string, code data.ItemCode) (string, bool) {
	name := decode(mapload.ItemDisplayName(table, mapload.ItemSubject{Code: code, Form: mapload.ItemNameWeapon}))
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
	i := slices.IndexFunc(items, func(it installItem) bool { return data.SameName(it.name, name) })
	if i < 0 {
		return installItem{}, false
	}
	return items[i], true
}

// itemChoice is a choice of the install items keep admits, by their game names
// and pictures, then of the rows the mod adds in own; an install item's value
// is its place in the install's items counted from 1, an own row's follows
// them. The item named current is the value.
func (at *fieldAt) itemChoice(current string, keep func(installItem) bool, own []mod.ItemRow) shown {
	items := at.install()
	out := at.choice(0)
	f := &out[0]
	f.Icons = map[int64]*image.RGBA{}
	for i, it := range items {
		if !keep(it) {
			continue
		}
		v := int64(i + 1)
		_, icon := at.s.ItemLook(it.code)
		f.Choices = append(f.Choices, at.x.textChoice(v, it.shown))
		if icon != nil {
			f.Icons[v] = icon
		}
		if data.SameName(it.name, current) {
			f.Value = v
		}
	}
	for j, w := range own {
		v := int64(len(items) + 1 + j)
		f.Choices = append(f.Choices, at.x.textChoice(v, itemPlaceName(w.Name, w.Key)))
		if f.ChoiceRows == nil {
			f.ChoiceRows = map[int64]string{}
		}
		f.ChoiceRows[v] = w.Kind.Table() + "." + w.Key
		if w.Key == current {
			f.Value = v
		}
	}
	return out
}

// itemPick is the row of an item the record names at of, chosen among the
// install items keep admits and, with own, the rows the mod adds.
func itemPick[R any](key, word, help string, of func(r *R) *string, keep func(r *R, it installItem) bool, own bool) fieldRow[R] {
	offered := func(at *recordAt[R]) (func(installItem) bool, []mod.ItemRow) {
		var rows []mod.ItemRow
		if own {
			rows = materialRows(at.d.Items)
		}
		return func(it installItem) bool { return keep(at.r, it) }, rows
	}
	return fieldRow[R]{key: key, word: word, help: help, show: func(at *recordAt[R]) shown {
		fits, rows := offered(at)
		return at.itemChoice(*of(at.r), fits, rows)
	}, set: func(at *recordAt[R]) error {
		fits, rows := offered(at)
		_, name, ok := pickedItem(at.value, at.install(), fits, rows)
		if !ok {
			return at.gone
		}
		*of(at.r) = name
		return nil
	}}
}

// install is the install's items.
func (at *fieldAt) install() []installItem { return once(at, "install", at.x.installItems) }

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
		// A material's text is the forms of its word parted by '|'.
		v, ok := look(key)
		for _, w := range strings.Split(v, "|") {
			ok = ok && w != "" && utf8.RuneCountInString(w) <= 40
		}
		if !ok {
			return "?", true
		}
		return v, true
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
		pic, err := read(s.heldBytes(d, rel))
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

// itemPicture is the picture field of a record (its inventory sprite or a doll
// layer) holding rel and the look beside it: the draft's picture, else for a
// sprite the game item code's own; a doll layer drawn at half its side, and
// none while it is empty.
func (at *fieldAt) itemPicture(rel string, code int64) shown {
	out := at.typed(rel, "png")
	i := strings.LastIndex(at.key, ".") + 1
	key, field := at.key[:i], at.key[i:]
	read, look := itemPicture, "look"
	if field != "sprite" {
		read, look = dollLayerPreview, field+"look"
	}
	if pic := at.s.itemsPictureBy(rel, code, read); pic != nil {
		return append(out, ui.InspectionField{Key: key + look, ReadOnly: true, Picture: pic})
	} else if rel != "" {
		out = append(out, at.x.pageLine(ui.NoteInfo, key+"nopicture", "", at.x.word("editor.items.sprite.missing")))
	}
	return out
}

// An explicit mod key takes precedence over a similarly named install row.
func sameItemRow(items mod.ItemData, a, b string) bool {
	return data.SameName(a, b) && (a == b || !ownItem(items, a) && !ownItem(items, b))
}

// rowOff reports that a change of items switches the row key off.
func rowOff(items mod.ItemData, key string) bool {
	off := false
	for _, c := range items.Changes {
		if sameItemRow(items, c.Item, key) && c.Off != nil {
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

type itemRowAt = recordAt[mod.ItemRow]
type itemChangeAt = recordAt[mod.ItemChange]

// itemsRows is the items page. Every item is chosen by its game name and
// picture, every picture through the file choice; names are typed per language
// and numbers as numbers. itemsArranged lays the records out.
var itemsRows = pageRows{noted: true, files: func(*editorModDocument) []string { return append(itemFiles(), mod.FactorsFile) },
	text: func(s *mapInspectionEdits) rowText { return s.itemNames }, arrange: itemsArranged,
	// A change left with no field (its last one set back to the game's) is
	// dropped, and so is a material or tier left with no factor: the reader refuses it.
	after: func(_ kindFiles, d *mod.Data) error {
		d.Factors.Rows = slices.DeleteFunc(d.Factors.Rows, func(r mod.FactorRow) bool { return r.Added == "" && len(r.Fields) == 0 })
		d.Items.Changes = slices.DeleteFunc(d.Items.Changes, mod.ItemChange.Empty)
		return nil
	},
	records: []pageRecords{
		pageOwn("editor.items.",
			fieldRow[mod.Data]{key: itemsNewTreasure, show: (*pageAt).png, file: newTreasure},
			fieldRow[mod.Data]{key: itemsNewThing, show: (*pageAt).button, set: func(at *pageAt) error { return at.s.newThingEdit(at) }},
			fieldRow[mod.Data]{key: itemsSlotKey, word: "grid.slot", show: showItemSlots, press: itemsView},
			fieldRow[mod.Data]{key: itemsBaseKey, word: "grid.base", show: showItemBases, press: itemsView},
			fieldRow[mod.Data]{key: itemsGridKey, show: showItemGrid, press: itemsView}),
		gridCells,
		addedItems(mod.ItemArmour, "armour", func(r *mod.ItemRow) string { return r.StandIn }, armourRows()...),
		addedItems(mod.ItemWeapon, "weapon", itemBaseName, append([]fieldRow[mod.ItemRow]{
			itemPick("base", "", "", func(r *mod.ItemRow) *string { return &r.Base }, func(_ *mod.ItemRow, it installItem) bool { return weaponBase(it) }, false),
		}, weaponParamRows(mod.WeaponParams, itemBaseName, func(r *mod.ItemRow) *[]mod.WeaponParamValue { return &r.Params }, "param.keep", "editor.items.param.keep.help", nil)...)...),
		addedItems(mod.ItemTreasure, "treasure", func(*mod.ItemRow) string { return "" }, itemNumberRow("price", "treasure.price.help", itemPrice)),
		addedItems(mod.ItemThing, "thing", itemBaseName, thingRows()...),
		itemChanges,
		itemMaterials,
		pageOwn("editor.items.", fieldRow[mod.Data]{key: itemsNewMaterialKey, show: (*pageAt).button, set: newOwnMaterial}),
		itemFactorPick,
		itemFactors,
	}}

func itemBaseName(r *mod.ItemRow) string { return r.Base }

// addedItems are the rows of kind k the mod adds, by their keys, headed by the
// word head: the name, own, the picture over that of the game item from names,
// what the page keeps, the switch and the removal.
func addedItems(k mod.ItemKind, head string, from func(r *mod.ItemRow) string, own ...fieldRow[mod.ItemRow]) *recordKind[mod.ItemRow] {
	return &recordKind[mod.ItemRow]{words: "editor.items.", pageKind: pageKind{name: k.Table(), ids: func(_ *mapInspectionEdits, d mod.Data) []string {
		return rowKeys(d.Items.Of(k), func(r mod.ItemRow) string { return r.Key })
	}},
		find: func(at *fieldAt) *mod.ItemRow {
			if i := at.d.Items.Find(k, at.id); i >= 0 {
				return &at.d.Items.Rows[i]
			}
			return nil
		},
		head: func(at *itemRowAt) string {
			return at.offHead(fmt.Sprintf(at.x.word("editor.items."+head), itemPlaceName(at.r.Name, at.r.Key)), rowOff(at.d.Items, at.r.Key))
		},
		rows: slices.Concat([]fieldRow[mod.ItemRow]{
			{key: "name.", show: showItemName, set: func(at *itemRowAt) error {
				return at.itemNameText(func(lang, value string) error {
					if at.r.NameKey == "" {
						at.r.NameKey = makeTextKey(at.d.Strings, "item."+at.id)
					}
					return keyText{sets: at.d.Strings, key: &at.r.NameKey}.set(lang, value)
				})
			}},
		}, own, []fieldRow[mod.ItemRow]{
			{key: "sprite", show: func(at *itemRowAt) shown {
				return at.itemPicture(at.r.Sprite, installOf(at.install(), from(at.r)).code)
			}, set: func(at *itemRowAt) error {
				// A treasure always shows a picture: an empty sprite keeps it.
				if at.r.Kind != mod.ItemTreasure {
					at.r.Sprite = ""
				}
				return nil
			}, file: func(at *itemRowAt) (pageImport, error) {
				return importItemPicture(at, noSlot, func(at *itemRowAt, rel string) { at.r.Sprite = rel })
			}},
			{key: "kept", when: func(r *mod.ItemRow) bool { return r.Kind == mod.ItemArmour }, show: func(at *itemRowAt) shown {
				var kept []string
				if at.r.Figure != "" {
					kept = append(kept, at.x.word("editor.items.kept.figure"))
				}
				return at.x.keptLines(at.prefix, kept...)
			}},
		}, itemSwitch(func(at *itemRowAt) bool { return rowOff(at.d.Items, at.r.Key) }, func(at *itemRowAt) error {
			switchItemRow(&at.d.Items, at.id)
			return nil
		}), []fieldRow[mod.ItemRow]{{key: "remove", show: (*itemRowAt).action, set: func(at *itemRowAt) error {
			removeItemRow(&at.d.Items, at.id)
			return nil
		}}})}
}

// itemSwitch is the switch of a record that off tells is switched off, and the
// note that it is.
func itemSwitch[R any](off func(at *recordAt[R]) bool, set func(at *recordAt[R]) error) []fieldRow[R] {
	return []fieldRow[R]{
		{key: "state", word: "isoff", show: func(at *recordAt[R]) shown { return at.only(off(at), at.says) }},
		{key: "off", show: func(at *recordAt[R]) shown {
			f := at.action()
			if off(at) {
				f[0].Label = at.x.word("editor.items.on")
			}
			return f
		}, set: set}}
}

// offHead marks the heading of a switched-off record, so the list shows it.
func (at *fieldAt) offHead(head string, off bool) string {
	if off {
		return fmt.Sprintf(at.x.word("editor.items.headoff"), head)
	}
	return head
}

// showItemName is the name of an added row or a material record.
func showItemName(at *itemRowAt) shown {
	return at.langs(func(l string) string {
		if at.r.NameKey == "" {
			return ""
		}
		return at.d.Strings[l][at.r.NameKey]
	})
}

// oneOf is a choice of words, valued from 1, and picked the value of a choice
// of n, from 0.
func (at *fieldAt) oneOf(v int, words ...string) shown {
	f := at.choice(int64(v))
	for i, w := range words {
		f[0].Choices = append(f[0].Choices, at.x.wordChoice(int64(i+1), w))
	}
	return f
}

func (at *fieldAt) picked(n int) (int, error) {
	v, err := at.whole(1, n, at.gone)
	return v - 1, err
}

// itemNumber is the value as a number of an item.
func (at *fieldAt) itemNumber() (int32, error) {
	n, err := strconv.Atoi(at.value)
	if err != nil {
		return 0, wordErr("editor.items.err.number", at.label(), at.value)
	}
	return int32(n), nil
}

func itemNumberMax(key string) int64 {
	for _, k := range mod.PairNumberKeys {
		if k.Key == key {
			return k.Max
		}
	}
	return 0
}

// itemNumberRow is the number of an added row at of.
func itemNumberRow(key, help string, of func(r *mod.ItemRow) *int32) fieldRow[mod.ItemRow] {
	return fieldRow[mod.ItemRow]{key: key, help: help, show: func(at *itemRowAt) shown {
		lo := int64(0)
		if at.r.Kind == mod.ItemTreasure {
			lo = 1
		}
		return withBounds(at.number(int64(*of(at.r))), lo, itemNumberMax(key))
	}, set: func(at *itemRowAt) error {
		n, err := at.itemNumber()
		if err == nil {
			*of(at.r) = n
		}
		return err
	}}
}

// armourRows are the fields only an armour the mod adds has.
func armourRows() []fieldRow[mod.ItemRow] {
	rows := []fieldRow[mod.ItemRow]{
		{key: "position", show: showItemPosition, set: setItemPosition},
		{key: "slot", show: func(at *itemRowAt) shown {
			slots := mod.ItemSlotNames()
			f := at.choice(int64(slices.Index(slots, at.r.Slot) + 1))
			for i, n := range slots {
				f[0].Choices = append(f[0].Choices, at.x.textChoice(int64(i+1), at.x.equipmentSlotLabel(n)))
			}
			return f
		}, set: func(at *itemRowAt) error {
			n, err := at.picked(len(mod.ItemSlotNames()))
			if err != nil {
				return err
			}
			at.r.Slot = mod.ItemSlotNames()[n]
			at.r.SlotNo = mod.ItemSlots[at.r.Slot]
			install, fits := at.install(), standInFor(at.r.SlotNo)
			if j := slices.IndexFunc(install, fits); j >= 0 && !fits(installOf(install, at.r.StandIn)) {
				at.r.StandIn = install[j].name
			}
			return nil
		}},
		itemPick("stand-in", "standin", "", func(r *mod.ItemRow) *string { return &r.StandIn }, func(r *mod.ItemRow, it installItem) bool { return standInFor(r.SlotNo)(it) }, false),
		{key: "for", show: func(at *itemRowAt) shown {
			if len(modItemSuits) == 0 {
				return at.line(ui.NoteNone, at.x.word("editor.tables.none"))
			}
			var words []string
			for _, v := range modItemSuits {
				words = append(words, v.word)
			}
			return at.oneOf(slices.IndexFunc(modItemSuits, func(v itemSuit) bool { return v.suit == at.r.Suit })+1, words...)
		}, set: func(at *itemRowAt) error {
			if len(modItemSuits) == 0 {
				return wordErr("editor.tables.none")
			}
			n, err := at.picked(len(modItemSuits))
			if err == nil {
				at.r.Suit = modItemSuits[n].suit
			}
			return err
		}},
		{key: "shop", show: func(at *itemRowAt) shown {
			v := 1
			if at.r.Stock {
				v = 2
			}
			return at.oneOf(v, "editor.items.no", "editor.items.yes")
		}, set: func(at *itemRowAt) error {
			n, err := at.picked(2)
			if err == nil {
				at.r.Stock = n == 1
			}
			return err
		}},
	}
	for _, n := range itemNumbers {
		rows = append(rows, itemNumberRow(n.field, "", n.row))
	}
	return rows
}

// changedItem is the game item a change names.
func changedItem(at *itemChangeAt) installItem { return installOf(at.install(), at.r.Item) }

// itemChanges are the changes of game items, by their places in the file. A
// change of a row the mod adds is that row's switch, not a record of its own.
var itemChanges = &recordKind[mod.ItemChange]{words: "editor.items.", pageKind: pageKind{name: "change", placed: true, ids: func(_ *mapInspectionEdits, d mod.Data) []string {
	var ids []string
	for i, c := range d.Items.Changes {
		if !ownItem(d.Items, c.Item) {
			ids = append(ids, strconv.Itoa(i))
		}
	}
	return ids
}},
	list: func(at *fieldAt) *[]mod.ItemChange { return &at.d.Items.Changes },
	head: func(at *itemChangeAt) string {
		return at.offHead(fmt.Sprintf(at.x.word("editor.items.change"), cmp.Or(changedItem(at).shown, at.r.Item)), changeOff(at))
	},
	rows: slices.Concat([]fieldRow[mod.ItemChange]{
		itemPick("item", "pair.item", "new.change.help", func(c *mod.ItemChange) *string { return &c.Item }, func(_ *mod.ItemChange, it installItem) bool { return anyItem(it) }, false),
	}, changeNumberRows(), weaponParamRows(mod.ChangeParams(), func(c *mod.ItemChange) string { return c.Item }, func(c *mod.ItemChange) *[]mod.WeaponParamValue { return &c.Params }, "param.unchanged", "editor.items.unchanged",
		func(at *itemChangeAt, key string) bool { return changedItem(at).table == "weapon" || key == "for" }),
		[]fieldRow[mod.ItemChange]{{key: "kept", when: func(c *mod.ItemChange) bool { return c.Off != nil && !*c.Off }, show: func(at *itemChangeAt) shown {
			return at.x.keptLines(at.prefix, at.x.word("editor.items.kept.off"))
		}}},
		itemSwitch(changeOff, func(at *itemChangeAt) error {
			on := true
			if changeOff(at) {
				at.r.Off = nil
			} else {
				at.r.Off = &on
			}
			return nil
		}), []fieldRow[mod.ItemChange]{{key: "remove", show: (*itemChangeAt).action, set: removeRecord[mod.ItemChange]}}),
}

func changeOff(at *itemChangeAt) bool { return at.r.Off != nil && *at.r.Off }

func (x *MapInspector) itemDefault(it installItem, field string) string {
	t := x.contextBase().table
	if t == nil || it.row <= 0 {
		return ""
	}
	code := data.ComposeItemCode(data.ModItemMaterial, it.class, data.ModItemShape, it.row)
	switch field {
	case "price":
		if v := x.newItemChange(it.name).Price; v != nil {
			return strconv.Itoa(int(*v))
		}
	case "weight":
		if p, ok := x.shippedItemRow(it.name); ok {
			return strconv.Itoa(int(data.ScaledWeight(p, data.ModItemShape, data.ModItemMaterial, t.Shapes, t.Materials)))
		}
	case "defence", "absorption":
		var d, a int32
		if it.table == "shield" {
			v, err := data.ShieldFromCode(code, t.Shapes, t.Materials, t.Shields)
			if err != nil {
				return ""
			}
			d, a = v.Defence, v.Absorption
		} else {
			v, err := data.ArmorFromCode(code, t.Shapes, t.Materials, t.Armors)
			if err != nil {
				return ""
			}
			d, a = v.Defence, v.Absorption
		}
		if field == "defence" {
			return strconv.Itoa(int(d))
		}
		return strconv.Itoa(int(a))
	}
	return ""
}

// changeNumberRows are the numbers a change sets, empty for the game's. A
// weapon's defence and absorption are taken and not shown.
func changeNumberRows() []fieldRow[mod.ItemChange] {
	var rows []fieldRow[mod.ItemChange]
	for _, n := range itemNumbers {
		rows = append(rows, fieldRow[mod.ItemChange]{key: n.field, show: func(at *itemChangeAt) shown {
			if changedItem(at).table == "weapon" && (n.field == "defence" || n.field == "absorption") {
				return nil
			}
			value := ""
			if v := *n.change(at.r); v != nil {
				value = strconv.Itoa(int(*v))
			}
			f := withBounds(at.typed(value), 0, itemNumberMax(n.field))
			f[0].Inherited = at.x.itemDefault(changedItem(at), n.field)
			f[0].Meaning += " " + at.x.word("editor.items.unchanged")
			return f
		}, set: func(at *itemChangeAt) error {
			if at.value == "" {
				*n.change(at.r) = nil
				return nil
			}
			v, err := at.itemNumber()
			if err == nil {
				*n.change(at.r) = &v
			}
			return err
		}})
	}
	return rows
}

// itemMaterials are the material records, by their places in the file.
var itemMaterials = &recordKind[mod.ItemRow]{words: "editor.items.", pageKind: placedKind("material", func(d mod.Data) int { return len(d.Items.Of(mod.ItemMaterial)) }),
	find: func(at *fieldAt) *mod.ItemRow {
		n, err := strconv.Atoi(at.id)
		if err != nil || n < 0 {
			return nil
		}
		if at.i = at.d.Items.Nth(mod.ItemMaterial, n); at.i < 0 {
			return nil
		}
		return &at.d.Items.Rows[at.i]
	},
	head: materialHead,
	rows: slices.Concat([]fieldRow[mod.ItemRow]{
		itemPick("item", "pair.item", "", func(r *mod.ItemRow) *string { return &r.Item }, func(_ *mod.ItemRow, it installItem) bool { return anyItem(it) }, true),
		itemTierRow(), itemMaterialRow(),
		{key: "allow", show: func(at *itemRowAt) shown {
			v := 2
			if at.r.Allow {
				v = 1
			}
			return at.oneOf(v, "editor.items.allow.yes", "editor.items.allow.no")
		}, set: func(at *itemRowAt) error {
			v, err := at.picked(2)
			if err != nil {
				return err
			}
			if at.r.Allow = v == 0; !at.r.Allow {
				at.r.Sprite, at.r.Name, at.r.NameKey, at.r.Doll = "", "", "", [4]string{}
				at.r.Numbers, at.r.NoShop = nil, false
			}
			return nil
		}},
		{key: "name.", when: func(r *mod.ItemRow) bool { return r.Allow }, show: showItemName, set: func(at *itemRowAt) error { return at.setMaterialName(at.r) }},
		{key: "sprite", show: func(at *itemRowAt) shown {
			it, ok := installFind(at.install(), at.r.Item)
			switch cell := at.materialCell(*at.r); {
			case cell > 0 && ok:
				shape, material := itemCellOf(cell)
				return at.itemPicture(at.r.Sprite, int64(data.ComposeItemCode(material, it.class, shape, it.row)))
			case !ok && slices.ContainsFunc(materialRows(at.d.Items), func(r mod.ItemRow) bool { return r.Key == at.r.Item }):
				return at.itemPicture(at.r.Sprite, 0)
			}
			return nil
		}, set: func(at *itemRowAt) error { at.r.Sprite = ""; return nil }, file: func(at *itemRowAt) (pageImport, error) {
			// The reader takes a sprite on an allowed pair only.
			return importItemPicture(at, noSlot, func(at *itemRowAt, rel string) { at.r.Allow, at.r.Sprite = true, rel })
		}},
	}, itemDollRows("", func(at *itemRowAt) *mod.ItemRow { return at.r }, func(at *itemRowAt) *mod.ItemRow { return at.r }),
		[]fieldRow[mod.ItemRow]{{key: "remove", show: (*itemRowAt).action, set: func(at *itemRowAt) error {
			at.d.Items.Rows = slices.Delete(at.d.Items.Rows, at.i, at.i+1)
			return nil
		}}}),
}

// materialHead is a material record's heading. Two records of one item differ
// by tier, material and allowed or forbidden; the heading says which.
func materialHead(at *itemRowAt) string {
	m, x := at.r, at.x
	name := m.Item
	if it, ok := installFind(at.install(), m.Item); ok {
		name = it.shown
	} else if own := materialRows(at.d.Items); slices.ContainsFunc(own, func(r mod.ItemRow) bool { return r.Key == m.Item }) {
		name = itemPlaceName(own[slices.IndexFunc(own, func(r mod.ItemRow) bool { return r.Key == m.Item })].Name, m.Item)
	}
	head := fmt.Sprintf(x.word("editor.items.material"), name)
	cell := at.materialCell(*m)
	if cell == 0 {
		return head
	}
	state := x.word("editor.items.state.allow")
	if !m.Allow {
		state = x.word("editor.items.state.forbid")
	}
	t := at.tables()
	shape, material := itemCellOf(cell)
	return fmt.Sprintf(x.word("editor.items.materialstate"), head, x.scaleText("tier", t.Shapes, shape), x.materialText(t, material), state)
}

// materialCell is the grid cell of material record m, 0 for none.
func (at *fieldAt) materialCell(m mod.ItemRow) int {
	if t := at.tables(); t != nil {
		return itemRecordCell(t, m)
	}
	return 0
}

// itemDollRows are the doll layers of the material record look shows (nil:
// none), written into the one record gives.
func itemDollRows[R any](prefix string, look, record func(at *recordAt[R]) *mod.ItemRow) []fieldRow[R] {
	var rows []fieldRow[R]
	for i := range mod.DollFigures {
		rows = append(rows, fieldRow[R]{key: prefix + mod.DollKey(i), word: mod.DollKey(i), help: "doll.help", show: func(at *recordAt[R]) shown {
			r := look(at)
			return at.only(r != nil, func() shown { return at.itemPicture(r.Doll[i], 0) })
		}, set: func(at *recordAt[R]) error {
			record(at).Doll[i] = ""
			return nil
		}, file: func(at *recordAt[R]) (pageImport, error) {
			return importItemPicture(at, dollLayerSlot, func(at *recordAt[R], rel string) {
				r := record(at)
				r.Allow, r.Doll[i] = true, rel
			})
		}})
	}
	return rows
}

// scaleText is entry i of the tier or material scale sc by its word on axis.
func (x *MapInspector) scaleText(axis string, sc data.ScaleTable, i int) string {
	return scaleText(x.nameWord, axis, sc, i)
}

func scaleText(word func(string) string, axis string, sc data.ScaleTable, i int) string {
	name := sc.EntryName(i)
	return itemGroupText(word, axis, name, data.RowKey(name))
}

// materialOrder is the places of the materials of sc in the order the map
// editor lists them: bronze, iron, steel, mithrill, adamantium, meteoric,
// crystal, silver, gold, leather, hard leather, dragon leather, wood, magic
// wood, bone, none. Materials named otherwise, those the mods add among them,
// follow in the order of their places; nil sc gives none.
func materialOrder(sc data.ScaleTable) []int {
	order := []string{
		"Bronze", "Iron", "Steel", "Mithrill", "Adamantium", "Meteoric",
		"Crystal", "Silver", "Gold", "Leather", "Hard Leather",
		"Dragon Leather", "Wood", "Magic Wood", "Bone", "None",
	}
	if sc == nil {
		return nil
	}
	buckets := make([][]int, len(order))
	var rest []int
	for i := range data.Materials(sc) {
		if k := slices.IndexFunc(order, func(name string) bool { return data.SameName(sc.EntryName(i), name) }); k >= 0 {
			buckets[k] = append(buckets[k], i)
		} else {
			rest = append(rest, i)
		}
	}
	var out []int
	for _, bucket := range buckets {
		out = append(out, bucket...)
	}
	return append(out, rest...)
}

// itemTierRow and itemMaterialRow are the tier and the material of a row, each a
// choice of the first entries of its scale by their words.
func itemTierRow() fieldRow[mod.ItemRow] {
	return scaleRow("tier", "pair.tier", func(t *mapload.Table) data.ScaleTable { return t.Shapes }, func(r *mod.ItemRow) *string { return &r.Tier },
		func(sc data.ScaleTable) []int {
			var out []int
			for i := 0; i < sc.Len() && i < data.ShopShapes; i++ {
				out = append(out, i)
			}
			return out
		}, func(x *MapInspector, t *mapload.Table, i int) string { return x.scaleText("tier", t.Shapes, i) })
}

func itemMaterialRow() fieldRow[mod.ItemRow] {
	return scaleRow("material", "pair.material", func(t *mapload.Table) data.ScaleTable { return t.Materials }, func(r *mod.ItemRow) *string { return &r.Material }, materialOrder,
		(*MapInspector).materialText)
}

// scaleRow is the entry of a tier or material scale the row names at of, among
// those of order in its order, shown by text and valued by its place counted
// from 1.
func scaleRow[R any](key, word string, scale func(t *mapload.Table) data.ScaleTable, of func(r *R) *string, order func(sc data.ScaleTable) []int,
	text func(x *MapInspector, t *mapload.Table, i int) string) fieldRow[R] {
	return fieldRow[R]{key: key, word: word, show: func(at *recordAt[R]) shown {
		t := at.tables()
		if t == nil {
			return nil
		}
		f := at.choice(0)
		sc := scale(t)
		if sc == nil {
			return f
		}
		for _, i := range order(sc) {
			f[0].Choices = append(f[0].Choices, at.x.textChoice(int64(i+1), text(at.x, t, i)))
			if f[0].Value == 0 && data.SameName(sc.EntryName(i), *of(at.r)) {
				f[0].Value = int64(i + 1)
			}
		}
		return f
	}, set: func(at *recordAt[R]) error {
		t := at.tables()
		if t == nil || scale(t) == nil {
			return at.gone
		}
		sc := scale(t)
		i, err := at.picked(sc.Len())
		if err == nil && !slices.Contains(order(sc), i) {
			err = at.gone
		}
		if err == nil {
			*of(at.r) = sc.EntryName(i)
		}
		return err
	}}
}

// weaponParamRows are the parameters params a weapon row or a change sets at
// of, each a number typed, empty keeping the row's, or a choice of its words
// after a first, keep, that keeps the row's; keepHelp says what an empty number
// keeps. shows tells the ones shown (nil: all).
func weaponParamRows[R any](params []mod.WeaponParam, base func(*R) string, of func(r *R) *[]mod.WeaponParamValue, keep, keepHelp string, shows func(at *recordAt[R], key string) bool) []fieldRow[R] {
	var rows []fieldRow[R]
	for _, wp := range params {
		rows = append(rows, fieldRow[R]{key: wp.Key, word: "param." + wp.Key, show: func(at *recordAt[R]) shown {
			if shows != nil && !shows(at, wp.Key) {
				return nil
			}
			set := *of(at.r)
			i := slices.IndexFunc(set, func(v mod.WeaponParamValue) bool { return v.Key == wp.Key })
			if wp.Words == nil {
				value := ""
				if i >= 0 {
					value = strconv.Itoa(int(set[i].Value))
				}
				f := withBounds(at.typed(value), wp.Min, wp.Max)
				if p, ok := at.x.shippedItemRow(base(at.r)); ok && wp.Column < len(p) {
					f[0].Inherited = strconv.Itoa(int(p[wp.Column]))
				}
				f[0].Meaning += " " + at.x.word(keepHelp)
				return f
			}
			v, words := 1, []string{"editor.items." + keep}
			for j, w := range wp.Words {
				words = append(words, at.word+"."+w.Word)
				if i >= 0 && set[i].Value == w.Value {
					v = j + 2
				}
			}
			return at.oneOf(v, words...)
		}, set: func(at *recordAt[R]) error {
			value := int32(0)
			keeps := at.value == ""
			if wp.Words != nil {
				v, err := at.picked(len(wp.Words) + 1)
				if err != nil {
					return err
				}
				if keeps = v == 0; !keeps {
					value = wp.Words[v-1].Value
				}
			} else if !keeps {
				n, err := strconv.Atoi(at.value)
				if err != nil {
					return wordErr("editor.items.err.number", wordRef(at.word), at.value)
				}
				value = int32(n)
			}
			held := of(at.r)
			*held = slices.DeleteFunc(slices.Clone(*held), func(v mod.WeaponParamValue) bool { return v.Key == wp.Key })
			if !keeps {
				*held = append(*held, mod.WeaponParamValue{WeaponParam: wp, Value: value})
			}
			return nil
		}})
	}
	return rows
}

// shippedItemRow is the install's row named name in the armour, shield or
// weapon table, with the tables' scales; false when no table holds it.
func (x *MapInspector) shippedItemRow(name string) (params []int32, ok bool) {
	t := x.contextBase().table
	if t == nil {
		return nil, false
	}
	for _, c := range []data.Collection{t.Armors, t.Shields, t.Weapons} {
		if row := data.FindByName(c, name); row != data.NotFound {
			return c.EntryParams(row), true
		}
	}
	return nil, false
}

// installOf is the install item named name; the zero item for none.
func installOf(items []installItem, name string) installItem {
	it, _ := installFind(items, name)
	return it
}

// setMaterialName sets the optional override name of material record m; clearing
// every language clears its key.
func (at *fieldAt) setMaterialName(m *mod.ItemRow) error {
	return at.itemNameText(keyText{sets: at.d.Strings, key: &m.NameKey, base: "item.material." + m.Item,
		emptied: func(string) { m.NameKey = "" }}.set)
}

// itemNameText sets an item name's text in the strings files, stored by store;
// a language they hold no file of answers gone.
func (at *fieldAt) itemNameText(store func(lang, value string) error) error {
	return langText{gone: at.gone, store: store, bad: func(lang, _ string) error {
		if at.d.Strings[lang] == nil {
			return at.gone
		}
		return nil
	}}.set(at.rest, at.value)
}

// newItemMaterial is the one builder of a material record for the item it,
// named name, allowing its pair or not by allow: the pair of grid cell
// (itemCellValue); with cell 0, as "new.material" adds it, the first tier
// and material its masks do not allow, the first of each for a weapon row
// the mod adds or a row that allows them all.
func newItemMaterial(t *mapload.Table, it installItem, name string, cell int, allow bool) mod.ItemRow {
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

// newTreasure is the host picture the value names on its way into the mod, with
// a treasure that shows it: its key is the record key rule's "treasure",
// numbered while held, its name in every language the page's word for a
// treasure, and its price newTreasurePrice.
func newTreasure(at *pageAt) (pageImport, error) {
	return importItemPicture(at, noSlot, func(at *pageAt, rel string) {
		d, sets := &at.d.Items, at.d.Strings
		key := mod.RecordKey("treasure", func(k string) bool { return ownItem(*d, k) })
		nameKey := makeTextKey(sets, "item."+key)
		for _, l := range textLanguages() {
			sets[l][nameKey] = words.For(l).Text("editor.items.treasure.name")
		}
		d.Rows = append(d.Rows, mod.ItemRow{Kind: mod.ItemTreasure, Key: key, NameKey: nameKey, Price: newTreasurePrice, Sprite: rel})
		at.s.chooseItemBase("treasure:"+key, 0)
	})
}

// importItemPicture is the host picture the value names on its way into the mod
// as an item picture of slot, put where put says.
func importItemPicture[R any](at *recordAt[R], slot string, put func(at *recordAt[R], rel string)) (pageImport, error) {
	rel, data, err := at.s.modAssetDraft(mod.ItemSprite.Kind, at.value, modAssetName(at.value), slot)
	return at.brings([]modDraftFile{{rel, data}}, false, func(at *recordAt[R], rels []string) error {
		put(at, rels[0])
		return nil
	}), err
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
