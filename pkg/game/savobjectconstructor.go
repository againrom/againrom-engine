package game

import (
	"fmt"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// Both initial-world and acquisition graphs use the same exact item operand
// constructor and current record producers. The document owns temporary keys;
// wire remint runs once after the complete graph and external bindings exist.
func (c *generatedDocumentBuilder) spell(value sim.SourceItemSpell) (archiveIndex, error) {
	return c.append(savedCurrentSpellRecord(sim.SavedSpellObject{Value: value, This: c.identity()}))
}
func (c *generatedDocumentBuilder) item(item sim.ItemInstance, count uint32, owner uint32) (archiveIndex, error) {
	value := sim.StackItem(item, count)
	var observed uint32
	if item.NativeRecord != nil {
		observed = item.NativeRecord.Token.Identity
	}
	if prior, ok := c.nativeItems[observed]; observed != 0 && ok {
		if !sim.SameUnit(prior.value, value, sim.UnitStack) {
			return 0, fmt.Errorf("current native Item identity has conflicting values")
		}
		return prior.index, nil
	}
	retained, err := c.retainedNativeItem(observed)
	if err != nil {
		return 0, err
	}
	row, effects, spell, err := c.constructedItem(item, count, owner)
	if err != nil {
		return 0, err
	}
	indices := map[sim.SavedObjectID]archiveIndex{}
	for _, effect := range effects {
		index, err := c.append(savedCurrentEffectRecord(effect))
		if err != nil {
			return 0, err
		}
		indices[effect.ID] = index
	}
	if spell != nil {
		index, err := c.append(savedCurrentSpellRecord(*spell))
		if err != nil {
			return 0, err
		}
		indices[spell.ID] = index
	}
	record, err := savedCurrentItemRecord(row, indices)
	if err != nil {
		return 0, err
	}
	index := retained
	if index != 0 {
		c.doc.Objects[index-1] = record
	} else {
		index, err = c.append(record)
	}
	if err == nil && observed != 0 {
		if c.nativeItems == nil {
			c.nativeItems = make(map[uint32]nativeItemEmission)
		}
		c.nativeItems[observed] = nativeItemEmission{value.Clone(), index}
	}
	return index, err
}

// constructedItem is the item and its own objects under minted keys.
func (c *generatedDocumentBuilder) constructedItem(item sim.ItemInstance, count, owner uint32) (sim.SavedItemObject, []sim.SavedEffectObject, *sim.SavedSpellObject, error) {
	var sequence sim.SavedObjectID
	mint := func() (sim.SavedObjectID, sim.SavedObjectToken, error) {
		sequence++
		token := sim.SavedObjectToken{Identity: c.identity(), Reference: owner, T0E: 0x21}
		token.Position[4], token.Position[5] = 128, 128
		return sequence, token, nil
	}
	row, effects, spell, err := sim.ConstructSavedItem(sim.StackItem(item, count), mint)
	if err != nil {
		return row, nil, nil, err
	}
	if item.SourceEquipment.Class != 0 && item.NativeRecord == nil {
		construction, err := nativeCityItemConstructionFor(mapload.CodeOf(item), c.table)
		if err == nil {
			row.F45, row.F46, row.F48 = construction.Shape, construction.Material, construction.F48
		}
	}
	return row, effects, spell, nil
}
