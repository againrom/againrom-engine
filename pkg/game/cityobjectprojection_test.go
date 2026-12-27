package game

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"againrom/internal/cityfixture"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

func cityProjectionSource(t *testing.T) ([]byte, func() *FrontEnd) {
	t.Helper()
	_, newFront := spellbookCitySource(t)
	model := cityfixture.City(false)
	token := func(key uint32) []byte {
		v := make([]byte, 37)
		binary.LittleEndian.PutUint32(v[29:], key)
		binary.LittleEndian.PutUint32(v[25:], 150)
		return v
	}
	for i := 1; i <= 2; i++ {
		u := model.Objects[i].Unit
		u.SpellbookFlag, u.SpellbookCount, u.Spells = 1, 27, make([]archiveIndex, 26)
		u.Spells[25] = 6
		u.Container = []archiveIndex{7, archiveIndex(7 + i)}
		u.Reference74 = 7
	}
	model.Objects = append(model.Objects,
		sav.CityObjectData{Class: "Effect", Effect: &sav.CityEffectData{Token: token(0x4000), Fields: []byte{44, 0, 5, 0, 0, 0, 0}}},
		sav.CityObjectData{Class: "Effect", Effect: &sav.CityEffectData{Token: token(0x5000), Fields: []byte{44, 0, 5, 0, 0, 0, 0}}},
		sav.CityObjectData{Class: "Spell", Spell: &sav.CitySpellData{Fields: []byte{26, 7, 2, 93, 0, 0, 0x60, 0, 0}}})
	for i := 0; i < 3; i++ {
		fields, derived := make([]byte, 12), make([]byte, 47)
		binary.LittleEndian.PutUint16(fields, 0x101)
		binary.LittleEndian.PutUint16(fields[2:], 1)
		fields[4] = 2
		binary.LittleEndian.PutUint16(fields[10:], 9)
		derived[0] = 1
		children := []archiveIndex{4, 4}
		if i == 1 {
			children = []archiveIndex{4, 5}
		}
		model.Objects = append(model.Objects, sav.CityObjectData{Class: "Weapon", Item: &sav.CityItemData{
			Token: token(uint32(0x7000 + i*0x1000)), Fields: fields, Derived: derived, Effects: children, WeaponExtra: 6}})
	}
	city, err := sav.CityFromData(model)
	if err != nil {
		t.Fatal(err)
	}
	update := sav.CityUpdate{Money: 123}
	for _, actor := range city.Roster() {
		update.Characters = append(update.Characters, originalCityBaselineUpdate(actor))
	}
	raw, err := city.Marshal(update)
	if err != nil {
		t.Fatal(err)
	}
	return raw, newFront
}

func cityProjectionLoad(t *testing.T, raw []byte, newFront func() *FrontEnd) *FrontEnd {
	t.Helper()
	f := newFront()
	if _, town, err := f.RestoreOriginal(raw); err != nil || !town {
		t.Fatal("city topology LOAD", town, err)
	}
	if f.Town.cityObjects == nil {
		t.Fatal("city topology was not installed")
	}
	return f
}

func cityProjectionSave(t *testing.T, f *FrontEnd) []byte {
	t.Helper()
	s, _, err := f.Snapshot(false)
	if err != nil {
		t.Fatal(err)
	}
	beforeParty, beforeGraph := mapload.CloneParty(f.Carried), f.Town.cityObjects.Clone()
	raw, err := f.ExportCurrentSave(s, "city topology")
	if err != nil {
		t.Fatal("city topology SAVE", err)
	}
	if !reflect.DeepEqual(beforeParty, f.Carried) || !reflect.DeepEqual(beforeGraph, f.Town.cityObjects) {
		t.Fatal("SAVE changed current city values or graph")
	}
	return raw
}

func cityProjectionWire(t *testing.T, raw []byte) (sav.DocumentData, *currentActionData, map[sim.SavedObjectID]archiveIndex) {
	t.Helper()
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	a, err := readCurrentActions(&doc)
	if err != nil || a == nil || a.Inventory == nil {
		t.Fatal("current city topology metadata absent", err)
	}
	indices := map[sim.SavedObjectID]archiveIndex{}
	for _, row := range a.Objects {
		if row.ID == 0 || indices[row.ID] != 0 {
			t.Fatal("city repeated/absent topology ID", row)
		}
		indices[row.ID] = row.Object
	}
	for _, row := range a.Ownership {
		if row.Kind != 1 || row.Item != nil || row.Effect != nil || row.Spell != nil || row.Sack != nil {
			t.Fatal("city kept private object values", row)
		}
	}
	return doc, a, indices
}

func cityObjectIdentityTopology(g *cityObjectTopology) *cityObjectTopology {
	n := g.Clone()
	if n != nil {
		n.ItemRecords = nil
		n.EffectRecords = nil
		n.SpellRecords = nil
	}
	return n
}

func cityObjectNativeIdentities(g *cityObjectTopology) (map[sim.SavedObjectID]uint32, map[sim.SavedObjectID]uint32, map[sim.SavedObjectID]uint32) {
	items, effects, spells := map[sim.SavedObjectID]uint32{}, map[sim.SavedObjectID]uint32{}, map[sim.SavedObjectID]uint32{}
	if g == nil {
		return items, effects, spells
	}
	for id, row := range g.ItemRecords {
		items[id] = row.Token.Identity
	}
	for id, row := range g.EffectRecords {
		effects[id] = row.Token.Identity
	}
	for id, row := range g.SpellRecords {
		spells[id] = row.This
	}
	return items, effects, spells
}

func TestCityObjectProjectionTwoSAVCyclesPreserveAliasesAndNativeAbsence(t *testing.T) {
	raw, newFront := cityProjectionSource(t)
	f := cityProjectionLoad(t, raw, newFront)
	wantGraph, wantParty := f.Town.cityObjects.Clone(), mapload.CloneParty(f.Carried)
	if len(wantGraph.Items) != 3 || len(wantGraph.Effects) != 2 || len(wantGraph.Spells) != 1 {
		t.Fatal("source did not carry distinct nodes and shared children", wantGraph)
	}
	for cycle := 0; cycle < 2; cycle++ {
		raw = cityProjectionSave(t, f)
		doc, a, indices := cityProjectionWire(t, raw)
		if len(indices) != 6 || a.Inventory.NextID != wantGraph.NextID || len(doc.DeadActors) != 0 || doc.World != nil {
			t.Fatal("SAVE changed topology population or roots", cycle, len(indices), a.Inventory.NextID)
		}
		for _, item := range wantGraph.Items {
			record := &doc.Objects[indices[item.ID]-1]
			effects, _ := savedObjectRefs(record, "Effects")
			if len(effects) != len(item.Effects) {
				t.Fatal("Effect edge count changed", item, effects)
			}
			for slot, child := range item.Effects {
				if effects[slot] != indices[child] {
					t.Fatal("shared or repeated Effect copied", cycle, item, effects)
				}
			}
			spell, _ := savedObjectRefs(record, "WeaponSpell")
			if len(spell) != 1 || spell[0] != indices[wantGraph.Spells[0]] {
				t.Fatal("shared weapon/book Spell copied", spell)
			}
		}
		for _, policy := range a.Ownership {
			if policy.ID != 0 {
				t.Fatal("SAVE invented an absent native handle", policy)
			}
		}
		f = cityProjectionLoad(t, raw, newFront)
		if !reflect.DeepEqual(f.Town.cityObjects, wantGraph) {
			t.Fatal("city graph changed through cold LOAD", cycle, f.Town.cityObjects, wantGraph)
		}
		for i, want := range wantParty {
			got := f.Carried[i]
			if !reflect.DeepEqual(mapload.MemberItemEquipment(got, f.Table), mapload.MemberItemEquipment(want, f.Table)) ||
				!reflect.DeepEqual(cityMemberStacks(got, f.Table), cityMemberStacks(want, f.Table)) || got.Book != want.Book {
				t.Fatal("current Item/Effect/Spell values changed", cycle, i, got.Carry, want.Carry, got.Book, want.Book)
			}
		}
	}
}

func TestCityObjectProjectionCurrentWeaponSpellAbsence(t *testing.T) {
	raw, newFront := cityProjectionSource(t)
	f := cityProjectionLoad(t, raw, newFront)
	clearSpell := func(item *sim.ItemInstance) {
		if item.SourceEquipment.Class == sim.SourceWeapon {
			item.SourceEquipment.Spell = sim.SourceItemSpell{}
			item.Effects = []sim.ItemEffect{{Kind: 41, Operand: 1}, {Kind: 41, Operand: 1}}
		}
	}
	for i := range f.Carried {
		member := &f.Carried[i]
		if member.Carry == nil || member.Carry.OrderedStacks == nil {
			t.Fatal("fixture lacks current city holdings")
		}
		for slot := range member.Carry.EquippedItems {
			clearSpell(&member.Carry.EquippedItems[slot])
			clearSpell(&member.WornItems[slot])
		}
		for slot := range member.Carry.ItemInstances {
			clearSpell(&member.Carry.ItemInstances[slot])
		}
		for slot := range member.CarriedItems {
			clearSpell(&member.CarriedItems[slot])
		}
		for slot := range member.Carry.OrderedStacks {
			item := &member.Carry.OrderedStacks[slot]
			if item.SourceEquipment.Class == sim.SourceWeapon {
				item.SourceEquipment.Spell = sim.SourceItemSpell{}
				item.Effects = []sim.ItemEffect{{Kind: 41, Operand: 1}, {Kind: 41, Operand: 1}}
			}
		}
	}
	raw = cityProjectionSave(t, f)
	want := sim.SourceItemSpell{}
	for cycle := 0; cycle < 2; cycle++ {
		doc, _, _ := cityProjectionWire(t, raw)
		weapons := 0
		for i, record := range doc.Objects {
			if record.Class != "Weapon" {
				continue
			}
			weapons++
			item, err := savedItemRecord(&doc, archiveIndex(i+1))
			if err != nil || item.Value.SourceEquipment.Spell != want {
				t.Fatal("ordinary SAVE changed current weapon Spell", cycle, item.Value.SourceEquipment.Spell, want, err)
			}
		}
		if weapons != 3 {
			t.Fatal("fixture lost its three ordinary Weapons", weapons)
		}
		f = cityProjectionLoad(t, raw, newFront)
		for _, member := range f.Carried {
			for _, item := range cityMemberStacks(member, f.Table) {
				if item.SourceEquipment.Class == sim.SourceWeapon && item.SourceEquipment.Spell != want {
					t.Fatal("cold LOAD changed carried weapon Spell", cycle, item.SourceEquipment.Spell, want)
				}
			}
			for _, item := range cityMemberEquipment(member, f.Table) {
				if item.SourceEquipment.Class == sim.SourceWeapon && item.SourceEquipment.Spell != want {
					t.Fatal("cold LOAD changed equipped weapon Spell", cycle, item.SourceEquipment.Spell, want)
				}
			}
		}
		raw = cityProjectionSave(t, f)
	}
}

func TestCityObjectProjectionOrdinaryItemEffectSpellEditsWinForTwoCycles(t *testing.T) {
	raw, newFront := cityProjectionSource(t)
	f := cityProjectionLoad(t, raw, newFront)
	raw = cityProjectionSave(t, f)
	doc, _, indices := cityProjectionWire(t, raw)
	graph := f.Town.cityObjects.Clone()
	sharedItem := graph.Roots[0].Worn[0]
	sharedEffect, sharedSpell := graph.Items[0].Effects[0], graph.Spells[0]
	var separate sim.SavedObjectID
	for _, root := range graph.Roots {
		for _, id := range root.Pack {
			if id != sharedItem {
				separate = id
				break
			}
		}
		if separate != 0 {
			break
		}
	}
	leaf, _, _ := sav.NativeActions(doc.State)
	mustSetValue(&doc.Objects[indices[sharedItem]-1], "T1C", 777)
	mustSetValue(&doc.Objects[indices[sharedItem]-1], "F4A", 11)
	mustSetValue(&doc.Objects[indices[separate]-1], "F40", 0x102)
	mustSetValue(&doc.Objects[indices[separate]-1], "F42", 4)
	mustSetValue(&doc.Objects[indices[sharedEffect]-1], "E3D", 2)
	mustSetValue(&doc.Objects[indices[sharedEffect]-1], "E40", 0x12340009)
	mustSetValue(&doc.Objects[indices[sharedSpell]-1], "S09", 13)
	mustSetValue(&doc.Objects[indices[sharedSpell]-1], "S0A", 3)
	mustSetValue(&doc.Objects[indices[sharedSpell]-1], "S0C", 513)
	var err error
	raw, err = sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	for cycle := 0; cycle < 2; cycle++ {
		f = cityProjectionLoad(t, raw, newFront)
		gotGraph := f.Town.cityObjects
		wantItems, wantEffects, wantSpells := cityObjectNativeIdentities(graph)
		gotItems, gotEffects, gotSpells := cityObjectNativeIdentities(gotGraph)
		if !reflect.DeepEqual(cityObjectIdentityTopology(graph), cityObjectIdentityTopology(gotGraph)) ||
			!reflect.DeepEqual(wantItems, gotItems) || !reflect.DeepEqual(wantEffects, gotEffects) || !reflect.DeepEqual(wantSpells, gotSpells) {
			t.Fatal("ordinary scalar edit changed identity graph", cycle, gotGraph, graph)
		}
		for _, member := range f.Carried {
			if member.Book.Slots[25] != (sim.BookSpell{Range: 13, Defensive: 3, ManaCost: 513}) {
				t.Fatal("shared ordinary Spell lost book view", cycle, member.Book)
			}
			weapon := mapload.MemberItemEquipment(member, f.Table)[0]
			if weapon.Price != 777 || weapon.Weight != 11 || weapon.Effects[0].Mode != 2 || weapon.Effects[0].Operand != 0x12340009 ||
				weapon.SourceEquipment.Spell.Range != 13 || weapon.SourceEquipment.Spell.Defensive != 3 || weapon.SourceEquipment.Spell.ManaCost != 513 || weapon.ObjectID != 0 {
				t.Fatal("ordinary shared Item/Effect/Spell values lost", cycle, weapon)
			}
		}
		raw = cityProjectionSave(t, f)
		written, _, mapped := cityProjectionWire(t, raw)
		for _, tc := range []struct {
			id    sim.SavedObjectID
			field string
			value uint32
		}{{sharedItem, "T1C", 777}, {sharedItem, "F4A", 11}, {separate, "F40", 0x102}, {separate, "F42", 4},
			{sharedEffect, "E3D", 2}, {sharedEffect, "E40", 0x12340009}, {sharedSpell, "S09", 13}, {sharedSpell, "S0A", 3}, {sharedSpell, "S0C", 513}} {
			value, err := savedStructureValue(&written.Objects[mapped[tc.id]-1], tc.field)
			if err != nil || value != tc.value {
				t.Fatal("ordinary mutation did not survive next SAVE", cycle, tc, value, err)
			}
		}
	}
	unchanged, _, _ := sav.NativeActions(doc.State)
	if !bytes.Equal(leaf, unchanged) {
		t.Fatal("test changed native metadata along with ordinary scalars")
	}
}

func TestCityObjectProjectionMalformedBindingsRejectAtomicCityLoad(t *testing.T) {
	raw, newFront := cityProjectionSource(t)
	f := cityProjectionLoad(t, raw, newFront)
	raw = cityProjectionSave(t, f)
	for _, tc := range []struct {
		name string
		edit func(*currentActionData)
	}{
		{"duplicate ID", func(a *currentActionData) { a.Objects[1].ID = a.Objects[0].ID }},
		{"duplicate ordinary record", func(a *currentActionData) { a.Objects[1].Object = a.Objects[0].Object }},
		{"missing ordinary record", func(a *currentActionData) { a.Objects[0].Object = 65535 }},
		{"actor as item node", func(a *currentActionData) { a.Objects[0].Object = a.Bindings[0].Object }},
		{"zero node ID", func(a *currentActionData) { a.Objects[0].ID = 0 }},
		{"occupied allocator", func(a *currentActionData) { a.Inventory.NextID = a.Objects[0].ID }},
		{"container payload", func(a *currentActionData) { a.Inventory.Containers = []currentObjectContainer{{}} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, a, _ := cityProjectionWire(t, raw)
			tc.edit(a)
			leaf, err := json.Marshal(a)
			if err != nil {
				t.Fatal(err)
			}
			if err := sav.SetNativeActions(&doc.State, leaf); err != nil {
				t.Fatal(err)
			}
			bad, err := sav.EncodeDocumentData(doc)
			if err != nil {
				t.Fatal(err)
			}
			beforeParty, beforeTown, beforeGraph := mapload.CloneParty(f.Carried), f.Town, f.Town.cityObjects.Clone()
			if _, _, err := f.RestoreOriginal(bad); err == nil {
				t.Fatal("malformed city topology installed")
			}
			if f.Town != beforeTown || !reflect.DeepEqual(f.Carried, beforeParty) || !reflect.DeepEqual(f.Town.cityObjects, beforeGraph) {
				t.Fatal("failed LOAD changed active city")
			}
		})
	}
}

func TestCityObjectProjectionChecksAllSharedCurrentViewsBeforeRecords(t *testing.T) {
	raw, newFront := cityProjectionSource(t)
	f := cityProjectionLoad(t, raw, newFront)
	// A shared identity whose places disagree stays with the first place; the
	// later place takes a minted identity (DIV-6693).
	current, err := newCityObjectProjection(f.Town.cityObjects, mapload.CloneParty(f.Carried), f.Table)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"Item", "Effect", "Spell"} {
		t.Run(kind, func(t *testing.T) {
			party := mapload.CloneParty(f.Carried)
			switch kind {
			case "Item":
				party[0].Carry.EquippedItems[0].Price++
			case "Effect":
				// This node is distinct from the worn Item but shares its child.
				c := party[0].Carry
				c.OrderedStacks[1].Effects[0].Operand++
				for n := range c.OrderedStacks[1].Count {
					c.ItemInstances[c.OrderedStacks[0].Count+n].Effects[0].Operand++
				}
			case "Spell":
				party[0].Book.Slots[25].ManaCost++
			}
			before := f.Town.cityObjects.Clone()
			p, err := newCityObjectProjection(f.Town.cityObjects, party, f.Table)
			if err != nil || p.graph.NextID <= current.graph.NextID {
				t.Fatal("a disagreeing shared place took no minted identity", err)
			}
			if !reflect.DeepEqual(f.Town.cityObjects, before) {
				t.Fatal("projection changed the source graph")
			}
		})
	}
	// A newly added equal-valued item has its own explicit location and ID.
	party := mapload.CloneParty(f.Carried)
	added := party[0].Carry.OrderedStacks[1].Clone()
	added.ObjectID = 0
	stacks := append(slices.Clone(party[0].Carry.OrderedStacks), added)
	if err := mapload.UpdatePartyLoadOrdered(party[0], &party[0], f.Table, false, false, stacks); err != nil {
		t.Fatal(err)
	}
	p, err := newCityObjectProjection(f.Town.cityObjects, party, f.Table)
	if err != nil {
		t.Fatal(err)
	}
	for _, root := range p.graph.Roots {
		if string(root.PartyID) == party[0].ID && (len(root.Pack) != 3 || slices.Contains(root.Pack[:2], root.Pack[2])) {
			t.Fatal("new equal item borrowed an old identity", root)
		}
	}
}

func TestCityObjectProjectionOrdinaryReferenceEditsRetainNodeIdentities(t *testing.T) {
	raw, newFront := cityProjectionSource(t)
	f := cityProjectionLoad(t, raw, newFront)
	raw = cityProjectionSave(t, f)
	doc, a, indices := cityProjectionWire(t, raw)
	want := f.Town.cityObjects.Clone()
	root := &want.Roots[0]
	var actor archiveIndex
	for _, member := range a.Party {
		if string(member.ID) != string(root.PartyID) {
			continue
		}
		for _, binding := range a.Bindings {
			if !binding.Structure && binding.ID == member.Entity {
				actor = binding.Object
			}
		}
	}
	if actor == 0 || len(root.Pack) != 2 || root.Pack[0] == root.Pack[1] {
		t.Fatal("no distinct ordered item roots")
	}
	slices.Reverse(root.Pack)
	mustSetRefs(&doc.Objects[actor-1], "Inventory", []archiveIndex{indices[root.Pack[0]], indices[root.Pack[1]]})
	shared := root.Worn[0]
	for i := range want.Items {
		if want.Items[i].ID == shared {
			want.Items[i].Effects = slices.Clone(want.Effects)
			record := want.ItemRecords[shared]
			record.Effects = slices.Clone(want.Items[i].Effects)
			want.ItemRecords[shared] = record
			var refs []archiveIndex
			for _, id := range want.Items[i].Effects {
				refs = append(refs, indices[id])
			}
			mustSetRefs(&doc.Objects[indices[shared]-1], "Effects", refs)
		}
	}
	doc, _, err := sav.ReindexDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	raw, err = sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	for cycle := 0; cycle < 2; cycle++ {
		f = cityProjectionLoad(t, raw, newFront)
		if !reflect.DeepEqual(want, f.Town.cityObjects) {
			t.Fatal("ordinary reference edit lost IDs or was replayed from metadata", cycle, f.Town.cityObjects, want)
		}
		raw = cityProjectionSave(t, f)
	}
}

func TestTownWideStackKeepsOnePackSlot(t *testing.T) {
	raw, newFront := cityProjectionSource(t)
	f := cityProjectionLoad(t, raw, newFront)
	member := &f.Carried[0]
	stacks := slices.Clone(member.Carry.OrderedStacks)
	stacks[1].Count, stacks[1].ObjectID = 65537, 0
	if err := mapload.UpdatePartyLoadOrdered(*member, member, f.Table, false, false, stacks); err != nil {
		t.Fatal(err)
	}
	s, _, err := f.Snapshot(false)
	if err != nil {
		t.Fatal(err)
	}
	raw, err = f.ExportCurrentSave(s, "wide town pack")
	if err != nil || saveExtOf(raw) != ".savx" {
		t.Fatal("wide stack did not produce SAVX", err)
	}
	cold := cityProjectionLoad(t, raw, newFront)
	got := cold.Carried[0].Carry.OrderedStacks
	if len(got) != len(stacks) || got[1].Count != stacks[1].Count || got[1].ObjectID != 0 || got[1].Code != stacks[1].Code {
		t.Fatal("wide stack split, changed count or gained an identity")
	}
}

func TestCityObjectProjectionCurrentNativeIDsSurviveTwoCycles(t *testing.T) {
	raw, newFront := cityProjectionSource(t)
	f := cityProjectionLoad(t, raw, newFront)
	roots := map[string]cityPartyObjectRoots{}
	for _, root := range f.Town.cityObjects.Roots {
		roots[string(root.PartyID)] = root
	}
	for i := range f.Carried {
		member := &f.Carried[i]
		root := roots[member.ID]
		for slot, id := range root.Worn {
			member.Carry.EquippedItems[slot].ObjectID = id
			member.WornItems[slot].ObjectID = id
		}
		var items []sim.ItemInstance
		for index, id := range root.Pack {
			member.Carry.OrderedStacks[index].ObjectID = id
			v := member.Carry.OrderedStacks[index]
			for range v.Count {
				items = append(items, v.Instance())
			}
		}
		member.Carry.ItemInstances, member.CarriedItems = cloneOriginalItems(items), cloneOriginalItems(items)
	}
	wantGraph, wantParty := f.Town.cityObjects.Clone(), mapload.CloneParty(f.Carried)
	for cycle := 0; cycle < 2; cycle++ {
		raw = cityProjectionSave(t, f)
		_, a, indices := cityProjectionWire(t, raw)
		for _, row := range a.Ownership {
			if row.ID == 0 || indices[row.ID] != row.Object {
				t.Fatal("current native ID lost its ordinary object", row, indices)
			}
		}
		f = cityProjectionLoad(t, raw, newFront)
		if !reflect.DeepEqual(wantGraph, f.Town.cityObjects) {
			t.Fatal("native handles altered the topology namespace", cycle)
		}
		for i, member := range f.Carried {
			if !reflect.DeepEqual(member.Carry.EquippedItems, wantParty[i].Carry.EquippedItems) ||
				!reflect.DeepEqual(member.Carry.OrderedStacks, wantParty[i].Carry.OrderedStacks) {
				t.Fatal("current Item identity/value changed", cycle, i)
			}
		}
	}
}

// TestCityObjectProjectionWritesTheWornWeaponAsHeld: a town SAVE writes a
// worn castSpell Weapon's Spell as held, a missing Spell as null, though the
// installed Spells row would build one, and the cold LOAD restores it as
// written (ITEM-212). The Spell the fixture's Weapon holds is the control:
// it is written unchanged.
func TestCityObjectProjectionWritesTheWornWeaponAsHeld(t *testing.T) {
	spells, _ := staffTooltipTable(t, 1, "Fire Arrow", 10, 5, 3, 5, 0)
	for _, null := range []bool{true, false} {
		raw, newFront := cityProjectionSource(t)
		f := cityProjectionLoad(t, raw, newFront)
		f.Table.Spells = spells.Spells
		want := f.Carried[0].Carry.EquippedItems[0].SourceEquipment.Spell
		if null {
			want = sim.SourceItemSpell{}
		} else if !want.Present {
			t.Fatal("control: the fixture's worn Weapon holds no Spell")
		}
		worn := 0
		recast := func(item *sim.ItemInstance) {
			if item.SourceEquipment.Class == sim.SourceWeapon {
				item.SourceEquipment.Spell = want
				item.Effects = []sim.ItemEffect{{Kind: 41, Operand: 1 | 10<<16}}
			}
		}
		for i := range f.Carried {
			member := &f.Carried[i]
			for slot := range member.Carry.EquippedItems {
				recast(&member.Carry.EquippedItems[slot])
				recast(&member.WornItems[slot])
			}
			if member.Carry.EquippedItems[0].SourceEquipment.Class == sim.SourceWeapon {
				worn++
			}
			for slot := range member.Carry.ItemInstances {
				recast(&member.Carry.ItemInstances[slot])
			}
			for slot := range member.CarriedItems {
				recast(&member.CarriedItems[slot])
			}
			for slot := range member.Carry.OrderedStacks {
				stack := &member.Carry.OrderedStacks[slot]
				if stack.SourceEquipment.Class == sim.SourceWeapon {
					stack.SourceEquipment.Spell = want
					stack.Effects = []sim.ItemEffect{{Kind: 41, Operand: 1 | 10<<16}}
				}
			}
		}
		if worn == 0 {
			t.Fatal("fixture wears no Weapon")
		}
		raw = cityProjectionSave(t, f)
		doc, _, _ := cityProjectionWire(t, raw)
		written := 0
		for i, record := range doc.Objects {
			if record.Class != "Weapon" {
				continue
			}
			item, err := savedItemRecord(&doc, archiveIndex(i+1))
			if err != nil {
				t.Fatal(err)
			}
			if len(item.Value.Effects) == 1 && item.Value.Effects[0].Operand == 1|10<<16 {
				written++
				if item.Value.SourceEquipment.Spell != want {
					t.Fatalf("town SAVE wrote the worn Weapon's Spell %+v, want %+v", item.Value.SourceEquipment.Spell, want)
				}
			}
		}
		if written == 0 {
			t.Fatal("the SAVE wrote no worn castSpell Weapon")
		}
		g := cityProjectionLoad(t, raw, newFront)
		for _, member := range g.Carried {
			for _, item := range cityMemberEquipment(member, g.Table) {
				if item.SourceEquipment.Class == sim.SourceWeapon && len(item.Effects) == 1 && item.SourceEquipment.Spell != want {
					t.Fatalf("cold LOAD restored the worn Weapon's Spell %+v, want %+v", item.SourceEquipment.Spell, want)
				}
			}
		}
	}
}

// A projection that retires every Effect of its graph leaves the graph with
// no Effect list and no Effect record set, as the LOAD of its town SAV builds
// it: a SAVE then LOAD of the town gives the graph it had. Fails with an
// empty list or record set left in the graph.
func TestCityObjectProjectionRetiringEveryEffectLeavesNone(t *testing.T) {
	p := &cityObjectProjection{
		graph: &cityObjectTopology{Version: cityObjectTopologyVersion, NextID: 4, Effects: []sim.SavedObjectID{3},
			EffectRecords: map[sim.SavedObjectID]sim.SavedEffectObject{3: {ID: 3}}},
		items: map[sim.SavedObjectID]sim.ItemStack{}, effects: map[sim.SavedObjectID]sim.ItemEffect{},
		spells: map[sim.SavedObjectID]sim.SourceItemSpell{},
	}
	p.retireUnreached()
	if p.graph.Effects != nil || p.graph.EffectRecords != nil {
		t.Fatalf("retired graph Effects %#v records %#v, want none", p.graph.Effects, p.graph.EffectRecords)
	}
}
