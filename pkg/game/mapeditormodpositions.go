package game

import (
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/locale"
	"againrom/pkg/mod"
	"againrom/pkg/words"
)

type positionAt = recordAt[mod.WearPosition]

// namedPosition is p with the two names the editor's words give it.
func namedPosition(p mod.WearPosition, id string) mod.WearPosition {
	text := func(code string) string {
		l, _ := locale.ByCode(code)
		return words.For(l.Entry).Text(id)
	}
	p.English, p.Russian = text(locale.Fallback), text(locale.Other(locale.Fallback))
	return p
}

func commonPositions() []mod.WearPosition {
	ps := mod.CommonPositions()
	for i, p := range ps {
		ps[i] = namedPosition(p, "editor.positions.common."+p.Key)
	}
	return ps
}

func positionOptions(d mod.ItemData) []mod.WearPosition {
	out := commonPositions()
	for _, p := range d.Positions {
		if i := positionIndex(out, p.Key); i >= 0 {
			out[i] = p
		} else {
			out = append(out, p)
		}
	}
	return out
}

func positionIndex(ps []mod.WearPosition, key string) int {
	return slices.IndexFunc(ps, func(p mod.WearPosition) bool { return p.Key == key })
}

func positionName(x *MapInspector, p mod.WearPosition) string {
	if x.pageLanguage() == locale.Fallback {
		return p.English
	}
	return p.Russian
}

func showItemPosition(at *itemRowAt) shown {
	f := at.choice(1, at.x.wordChoice(1, "editor.items.position.normal"))
	for i, p := range positionOptions(at.d.Items) {
		v := int64(i + 2)
		f[0].Choices = append(f[0].Choices, at.x.textChoice(v, positionName(at.x, p)))
		if p.Key == at.r.Position {
			f[0].Value = v
		}
	}
	return f
}

func setItemPosition(at *itemRowAt) error {
	ps := positionOptions(at.d.Items)
	i, err := at.picked(len(ps) + 1)
	if err != nil {
		return err
	}
	at.r.Position = ""
	if i > 0 {
		at.r.Position = ps[i-1].Key
	}
	return nil
}

func findPosition(at *fieldAt) *mod.WearPosition {
	ps := at.d.Items.Positions
	if i := positionIndex(ps, at.id); i >= 0 {
		return &ps[i]
	}
	ps = commonPositions()
	if i := positionIndex(ps, at.id); i >= 0 {
		return &ps[i]
	}
	return nil
}

func holdPosition(at *positionAt) error {
	d := &at.d.Items
	if positionIndex(d.Positions, at.id) < 0 {
		d.Positions = append(d.Positions, *at.r)
	}
	return nil
}

func positionStep(key string, dir data.FigureDir, step func(*mod.WearPosition) *int) fieldRow[mod.WearPosition] {
	return fieldRow[mod.WearPosition]{key: key, show: func(at *positionAt) shown {
		f := at.choice(int64(*step(at.r)))
		slots := mod.EquipmentSlots()
		for _, n := range data.FigureDrawOrder(dir, data.BodyList{}, data.Equipment{}) {
			if _, ok := mod.DrawSlots[slots[n-1].Name]; ok {
				f[0].Choices = append(f[0].Choices, at.x.textChoice(int64(n), at.x.equipmentSlotLabel(slots[n-1].Name)))
			}
		}
		return f
	}, set: func(at *positionAt) error {
		n, err := at.whole(1, len(mod.EquipmentSlots()), at.gone)
		if err != nil {
			return err
		}
		*step(at.r) = n
		return holdPosition(at)
	}}
}

func newPosition(at *pageAt) error {
	d := &at.d.Items
	ps := positionOptions(*d)
	key := mod.RecordKey("position", func(k string) bool { return positionIndex(ps, k) >= 0 })
	d.Positions = append(d.Positions, namedPosition(mod.WearPosition{Key: key, Fighter: 7, Mage: 7}, "editor.positions.new"))
	return nil
}

func addPositionItem(at *positionAt) error {
	it, _, ok := pickedItem(at.value, at.install(), armourBase, nil)
	if !ok {
		return at.gone
	}
	d, sets := &at.d.Items, at.d.Strings
	key := mod.RecordKey("armour", func(k string) bool { return ownItem(*d, k) })
	nk := makeTextKey(sets, "item."+key)
	for _, l := range textLanguages() {
		sets[l][nk] = string([]rune(it.shown)[:min(40, len([]rune(it.shown)))])
	}
	d.Rows = append(d.Rows, mod.ItemRow{Kind: mod.ItemArmour, Key: key, NameKey: nk, Slot: itemSlotName(it.class), SlotNo: it.class, StandIn: it.name, Suit: mod.SuitAny, Position: at.id})
	at.s.chooseItemBase("item:"+key, 0)
	return nil
}

func renamePosition(at *positionAt) error {
	d := &at.d.Items
	key := at.value
	if key == at.id {
		return nil
	}
	if !mod.ValidRecordKey(key) || positionIndex(commonPositions(), at.id) >= 0 || positionIndex(positionOptions(*d), key) >= 0 {
		return wordErr("editor.positions.invalid")
	}
	at.r.Key = key
	for i := range d.Rows {
		if d.Rows[i].Position == at.id {
			d.Rows[i].Position = key
		}
	}
	return nil
}

func removePosition(at *positionAt) error {
	d := &at.d.Items
	if positionIndex(commonPositions(), at.id) < 0 && slices.ContainsFunc(d.Rows, func(r mod.ItemRow) bool { return r.Position == at.id }) {
		return wordErr("editor.positions.used")
	}
	d.Positions = slices.DeleteFunc(d.Positions, func(p mod.WearPosition) bool { return p.Key == at.id })
	return nil
}

var positionRows = pageRows{noted: true, files: func(*editorModDocument) []string { return itemFiles() },
	text: func(s *mapInspectionEdits) rowText { return s.itemNames },
	records: []pageRecords{
		pageOwn("editor.positions.", fieldRow[mod.Data]{key: "new.position", show: (*pageAt).button, set: newPosition}),
		&recordKind[mod.WearPosition]{words: "editor.positions.", pageKind: pageKind{name: "position", ids: func(_ *mapInspectionEdits, d mod.Data) []string {
			return rowKeys(positionOptions(d.Items), func(p mod.WearPosition) string { return p.Key })
		}},
			find: findPosition, head: func(at *positionAt) string { return positionName(at.x, *at.r) + " (" + at.id + ")" },
			rows: []fieldRow[mod.WearPosition]{
				{key: "key", when: func(p *mod.WearPosition) bool { return positionIndex(commonPositions(), p.Key) < 0 }, show: func(at *positionAt) shown { return at.typed(at.r.Key) }, set: renamePosition},
				{key: "name.en", show: func(at *positionAt) shown { return at.typed(at.r.English) }, set: func(at *positionAt) error { at.r.English = at.value; return holdPosition(at) }},
				{key: "name.ru", show: func(at *positionAt) shown { return at.typed(at.r.Russian) }, set: func(at *positionAt) error { at.r.Russian = at.value; return holdPosition(at) }},
				positionStep("fighter", data.FigureDirManFighter, func(p *mod.WearPosition) *int { return &p.Fighter }),
				positionStep("mage", data.FigureDirManMage, func(p *mod.WearPosition) *int { return &p.Mage }),
				{key: "add.item", show: func(at *positionAt) shown { return at.itemChoice("", armourBase, nil) }, set: addPositionItem},
				{key: "remove", show: func(at *positionAt) shown {
					if positionIndex(at.d.Items.Positions, at.id) < 0 {
						return nil
					}
					return at.action()
				}, set: removePosition},
			}},
	}}
