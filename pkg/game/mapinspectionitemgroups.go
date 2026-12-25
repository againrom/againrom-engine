package game

import (
	"bytes"
	"fmt"
	"image"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

type itemChoiceKind struct {
	word       string
	class, row int
}

func (x *MapInspector) itemChoiceGroups(choices []ui.InspectionChoice) []ui.InspectionChoiceGroup {
	var groups []ui.InspectionChoiceGroup
	seen := map[itemChoiceKind]int{}
	for _, choice := range choices {
		if choice.Value <= 0 || choice.Value > 65535 {
			continue
		}
		code := data.ItemCode(choice.Value)
		d := mapload.DecodeItem(x.table, code)
		key := itemChoiceKind{word: d.KindKey}
		if key.word == "" {
			key.class, key.row = code.B(), code.D()
		}
		i, ok := seen[key]
		if !ok {
			kind := d.Kind
			if kind == "" {
				kind = fmt.Sprintf(x.word("editor.item.unknownkind"), key.class, key.row)
			}
			i = len(groups)
			seen[key] = i
			groups = append(groups, ui.InspectionChoiceGroup{Block: x.itemGroupWord("kind", kind, key.word)})
		}
		groups[i].Values = append(groups[i].Values, choice.Value)
	}
	return groups
}

// itemGroupWord is the caption of a kind, material or tier row: the word
// its row key names, else the row's own name.
func (x *MapInspector) itemGroupWord(axis, name, key string) string {
	return x.itemGroupText(axis, name, key)
}

// itemGroupText is itemGroupWord before encoding.
func (x *MapInspector) itemGroupText(axis, name, key string) string {
	if key != "" {
		id := "editor.item." + axis + "." + key
		if caption := x.word(id); caption != id {
			return caption
		}
	}
	return name
}

func (s *mapInspectionEdits) itemPictures(choices []ui.InspectionChoice) map[int64]*image.RGBA {
	for _, choice := range choices {
		_, _ = s.ItemLook(choice.Value)
	}
	return s.inspector.recordPictures["item"]
}

// itemSpriteIndex is itemSpriteRow's rows by item code, and what they were
// read from.
type itemSpriteIndex struct {
	mod         *editorMod
	table, base *mapload.Table
	source      []byte
	rows        map[int64]mod.ItemRow
}

// itemSpriteRow is the last held material row that allows its material and
// names a picture for item code: the row the page pairs with the code, the
// one its grid cell shows; false for none.
func (s *mapInspectionEdits) itemSpriteRow(code int64) (mod.ItemRow, bool) {
	x := s.inspector
	if x == nil || x.mod == nil {
		return mod.ItemRow{}, false
	}
	base := x.contextBase().table
	if base == nil || base.Shapes == nil || base.Materials == nil {
		return mod.ItemRow{}, false
	}
	var source []byte
	if d := s.project0(); d != nil {
		source = d.Files[mod.ItemsFile]
	} else {
		var err error
		if source, err = modDataFile(x.mod.dir, mod.ItemsFile); err != nil {
			return mod.ItemRow{}, false
		}
	}
	if k := x.itemSprites; k == nil || k.mod != x.mod || k.table != x.table || k.base != base || !bytes.Equal(k.source, source) {
		x.itemSprites = &itemSpriteIndex{mod: x.mod, table: x.table, base: base, source: bytes.Clone(source), rows: s.itemSpriteRows(base)}
	}
	row, ok := x.itemSprites.rows[code]
	return row, ok
}

// itemSpriteRows are itemSpriteRow's rows over the tables t beneath the mod,
// by the codes the game gives the items they name; none when the held items
// do not read.
func (s *mapInspectionEdits) itemSpriteRows(t *mapload.Table) map[int64]mod.ItemRow {
	x := s.inspector
	items, err := s.heldItems()
	if err != nil {
		return nil
	}
	install, out := x.installItems(), map[int64]mod.ItemRow{}
	for _, m := range items.Of(mod.ItemMaterial) {
		if !m.Allow || m.Sprite == "" {
			continue
		}
		shape, material := scaleIndex(t.Shapes, m.Tier, data.ShopShapes), scaleIndex(t.Materials, m.Material, data.ShopMaterials)
		if shape < 0 || material < 0 {
			continue
		}
		if it, ok := installFind(install, m.Item); ok {
			out[int64(data.ComposeItemCode(material, it.class, shape, it.row))] = m
			continue
		}
		for _, it := range x.table.Mods.Items {
			if c := data.ItemCode(it.Code); it.Mod == x.mod.id && it.Key == m.Item && c.A() == material && c.C() == shape {
				out[int64(c)] = m
			}
		}
	}
	return out
}
