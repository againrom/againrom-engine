package game

import (
	"encoding/binary"
	"fmt"
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

type generatedDocumentBuilder struct {
	nativeItems          map[uint32]nativeItemEmission
	nativeItemIndices    map[uint32]archiveIndex
	doc                  sav.DocumentData
	state                *SnapshotSAVDocument
	nextKey              uint32
	table                *mapload.Table
	reservedKeys         []uint32
	currentKeys          map[uint32]bool
	documentKeysReserved bool
	heldKeys             map[uint32]bool
	// loaded is the document the mission was loaded from; it supplies the
	// fields the World does not hold, such as a dead record's retained Effects.
	loaded *sav.DocumentData
	// retainedKeys are the identities of the kept bodies' objects and the
	// loaded dead books' Spells this builder claimed; each is written as held.
	retainedKeys map[uint32]bool
	// retainedSpells maps a loaded dead book's Spell object to the object
	// this build wrote for it.
	retainedSpells map[archiveIndex]archiveIndex
	// joined is the identity that joins each actor to its loaded record.
	joined map[sim.EntityID]uint32
}

func constructedGeneratedItem(item sim.ItemInstance, t *mapload.Table) sim.ItemInstance {
	item = mapload.SourceConstructedItem(item, t)
	// The native code-weight policy gives non-equipment documents/tokens zero
	// weight. At construction that current value becomes explicit SAV state.
	if item.Code != 0 && !item.WeightPresent {
		item.WeightPresent = true
	}
	return item
}

func (c *generatedDocumentBuilder) identity() uint32 {
	if !c.documentKeysReserved {
		c.reserveCurrentDocumentKeys()
	}
	for {
		var key uint32
		if len(c.reservedKeys) != 0 {
			key = c.reservedKeys[0]
			c.reservedKeys = c.reservedKeys[1:]
		} else {
			c.nextKey += 16
			key = c.nextKey
		}
		if key == 0 || c.currentKeys[key] {
			continue
		}
		c.currentKeys[key] = true
		return key
	}
}

func (c *generatedDocumentBuilder) reserveCurrentDocumentKeys() {
	if c.currentKeys == nil {
		c.currentKeys = map[uint32]bool{}
	}
	for _, record := range c.doc.Objects {
		for _, value := range record.Values {
			if value.Name == "Identity" || value.Name == "This" {
				c.currentKeys[value.Value] = true
			}
		}
	}
	if c.doc.World != nil {
		c.currentKeys[c.doc.World.TerrainIdentity] = true
	}
	c.documentKeysReserved = true
}

func (c *generatedDocumentBuilder) reserveCurrentForm(raw []byte) {
	c.reserveCurrentDocumentKeys()
	for at := 0; at+4 <= len(raw); at++ {
		value := binary.LittleEndian.Uint32(raw[at:])
		c.currentKeys[value] = true
	}
}

func (c *generatedDocumentBuilder) reserveCurrentToken(token sim.SavedObjectToken) {
	c.currentKeys[token.Identity], c.currentKeys[token.Reference] = true, true
	c.currentKeys[binary.LittleEndian.Uint32(token.Position[8:])] = true
}

func (c *generatedDocumentBuilder) reserveCurrentNativeItem(record *sim.NativeItemRecord) {
	if record != nil {
		c.reserveCurrentToken(record.Token)
	}
}

func (c *generatedDocumentBuilder) reserveCurrentParty(party []mapload.PartyMember) {
	c.reserveCurrentDocumentKeys()
	for _, member := range party {
		for _, item := range cityMemberStacks(member, c.table) {
			c.reserveCurrentNativeItem(item.NativeRecord)
		}
		for _, item := range cityMemberEquipment(member, c.table) {
			c.reserveCurrentNativeItem(item.NativeRecord)
		}
	}
}

func (c *generatedDocumentBuilder) reserveCurrentWorld(w *sim.World) error {
	if w == nil {
		return fmt.Errorf("current key reservation lacks a World")
	}
	c.reserveCurrentDocumentKeys()
	if effects := w.SavedWorldEffectDrivers(); effects != nil {
		for _, token := range effects.Tokens {
			c.reserveCurrentToken(token)
		}
	}
	for _, stock := range w.Stock() {
		for _, item := range stock.OrderedStacks {
			c.reserveCurrentNativeItem(item.NativeRecord)
		}
		for _, item := range sim.Worn(&stock.EquippedItems) {
			c.reserveCurrentNativeItem(item.NativeRecord)
		}
	}
	for _, sack := range w.Sacks() {
		for _, item := range sack.ItemInstances {
			c.reserveCurrentNativeItem(item.NativeRecord)
		}
	}
	if registry := w.SavedObjects(); registry != nil {
		for _, item := range registry.Items {
			c.reserveCurrentToken(item.Token)
			c.reserveCurrentNativeItem(item.Value.NativeRecord)
		}
		for _, effect := range registry.Effects {
			c.reserveCurrentToken(effect.Token)
		}
		for _, spell := range registry.Spells {
			c.currentKeys[spell.This] = true
		}
		for _, sack := range registry.Sacks {
			c.reserveCurrentToken(sack.Token)
		}
	}
	for _, body := range w.DeadBodies() {
		eachBodyItem(body, func(_ uint32, item sim.ItemInstance) { c.reserveCurrentNativeItem(item.NativeRecord) })
		for _, owned := range body.Children {
			for _, token := range owned.Effects {
				c.reserveCurrentToken(token)
			}
			c.currentKeys[owned.Spell] = true
		}
		for _, effect := range body.Effects {
			c.reserveCurrentToken(effect.Token)
		}
	}
	for _, actor := range w.OriginalDeadActors() {
		weapon := actor.Source.HeldWeapon
		if weapon.Present {
			c.currentKeys[weapon.Identity], c.currentKeys[weapon.Reference], c.currentKeys[weapon.TerrainKey] = true, true, true
		}
	}
	return nil
}
func (c *generatedDocumentBuilder) append(r sav.DocumentRecordData) (archiveIndex, error) {
	if len(c.doc.Objects) >= sav.MaxArchiveIndex {
		return 0, fmt.Errorf("generated world exceeds object reference range")
	}
	c.doc.Objects = append(c.doc.Objects, r)
	return archiveIndex(len(c.doc.Objects)), nil
}

func (c *generatedDocumentBuilder) retainedNativeItem(identity uint32) (archiveIndex, error) {
	if identity == 0 {
		return 0, nil
	}
	if c.nativeItemIndices == nil {
		c.nativeItemIndices = map[uint32]archiveIndex{}
		for i, record := range c.doc.Objects {
			if !savedItemClass(record.Class) {
				continue
			}
			key, err := savedStructureValue(&record, "Identity")
			if err != nil || key == 0 {
				continue
			}
			if _, exists := c.nativeItemIndices[key]; exists {
				c.nativeItemIndices[key] = 0
			} else {
				c.nativeItemIndices[key] = archiveIndex(i + 1)
			}
		}
	}
	index, present := c.nativeItemIndices[identity]
	if present && index == 0 {
		return 0, fmt.Errorf("current native Item has ambiguous retained identity")
	}
	return index, nil
}

func mustSetValue(r *sav.DocumentRecordData, n string, v uint32) {
	if err := savedStructureSetValue(r, n, v); err != nil {
		panic(err)
	}
}
func mustSetRaw(r *sav.DocumentRecordData, n string, b []byte) {
	if err := savedStructureSetRaw(r, n, b); err != nil {
		panic(err)
	}
}
func mustSetRefs(r *sav.DocumentRecordData, n string, refs []archiveIndex) {
	for i := range r.RefSlots {
		if r.RefSlots[i].Name == n {
			r.RefSlots[i].Objects = slices.Clone(refs)
			return
		}
	}
	panic("missing constructor refs " + n)
}
func mustSetCount(r *sav.DocumentRecordData, n string, v uint32) {
	for i := range r.Counts {
		if r.Counts[i].Name == n {
			r.Counts[i].Count = v
			return
		}
	}
	panic("missing constructor count " + n)
}
func mustCountValue(r *sav.DocumentRecordData, n string) uint32 {
	for _, v := range r.Counts {
		if v.Name == n {
			return v.Count
		}
	}
	panic("missing constructor count " + n)
}
func mustSetText(r *sav.DocumentRecordData, n, v string) {
	for i := range r.Texts {
		if r.Texts[i].Name == n {
			r.Texts[i].Value = v
			return
		}
	}
	panic("missing constructor text " + n)
}
func mustNewRecord(class string, flags ...string) sav.DocumentRecordData {
	r, err := sav.NewDocumentRecord(class, flags...)
	if err != nil {
		panic(err)
	}
	return r
}
func constructedPositionBlock(x, y int32, terrainKey uint32) []byte {
	b := make([]byte, 12)
	cell := uint16(x) | uint16(y)<<8
	binary.LittleEndian.PutUint16(b, cell)
	binary.LittleEndian.PutUint16(b[2:], cell)
	b[4], b[5] = 128, 128
	binary.LittleEndian.PutUint32(b[8:], terrainKey)
	return b
}
func mustSetToken(r *sav.DocumentRecordData, raw []byte) {
	mustSetRaw(r, "Block12", raw[:12])
	for _, v := range []sav.DocumentValueData{{Name: "RuntimeID", Value: binary.LittleEndian.Uint32(raw[12:])}, {Name: "T0C", Value: uint32(raw[16])}, {Name: "T0E", Value: uint32(binary.LittleEndian.Uint16(raw[17:]))}, {Name: "T08", Value: binary.LittleEndian.Uint32(raw[19:])}, {Name: "T18", Value: uint32(binary.LittleEndian.Uint16(raw[23:]))}, {Name: "T1C", Value: binary.LittleEndian.Uint32(raw[25:])}, {Name: "Identity", Value: binary.LittleEndian.Uint32(raw[29:])}, {Name: "Reference", Value: binary.LittleEndian.Uint32(raw[33:])}} {
		mustSetValue(r, v.Name, v.Value)
	}
}
func mustNewDiaryRecord(count int, owner uint32) sav.DocumentRecordData {
	r := mustNewRecord("Diary")
	words := make([]byte, 2*count)
	for i := range count {
		binary.LittleEndian.PutUint16(words[2*i:], 1024)
	}
	mustSetRaw(&r, "Journal", make([]byte, 4*count))
	mustSetRaw(&r, "JournalWords", words)
	mustSetCount(&r, "Journal", uint32(count))
	mustSetCount(&r, "JournalWords", uint32(count))
	mustSetValue(&r, "D2C", owner)
	return r
}

func (f *FrontEnd) generatedCampaignChapter(s Snapshot) (int, error) {
	t, err := restoreTown(f.Campaign.Value(), s)
	if err != nil {
		return 0, err
	}
	return t.currentMain(), nil
}
