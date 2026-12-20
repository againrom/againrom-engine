package game

import (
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

// itemSpriteRow is the last held material row that allows its material and
// names a picture for item code: the row the page pairs with the code, the
// one its grid cell shows; false for none.
func (s *mapInspectionEdits) itemSpriteRow(code int64) (mod.ItemRow, bool) {
	x := s.inspector
	if x == nil || x.mod == nil {
		return mod.ItemRow{}, false
	}
	items, err := s.heldItems()
	if err != nil {
		return mod.ItemRow{}, false
	}
	t := x.contextBase().table
	if t == nil || t.Shapes == nil || t.Materials == nil {
		return mod.ItemRow{}, false
	}
	install := x.installItems()
	var out mod.ItemRow
	found := false
	for _, m := range items.Of(mod.ItemMaterial) {
		if !m.Allow || m.Sprite == "" {
			continue
		}
		shape, material := scaleIndex(t.Shapes, m.Tier, data.ShopShapes), scaleIndex(t.Materials, m.Material, data.ShopMaterials)
		if shape < 0 || material < 0 {
			continue
		}
		if it, ok := installFind(install, m.Item); ok {
			if int64(data.ComposeItemCode(material, it.class, shape, it.row)) == code {
				out, found = m, true
			}
			continue
		}
		for _, r := range items.Of(mod.ItemWeapon) {
			if r.Key != m.Item {
				continue
			}
			base := installOf(install, r.Base)
			if base.name != "" && int64(data.ComposeItemCode(material, base.class, shape, base.row)) == code {
				out, found = m, true
			}
		}
	}
	return out, found
}
