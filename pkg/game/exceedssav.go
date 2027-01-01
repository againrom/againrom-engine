package game

import (
	"math"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/intmath"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// exceedsSAV reports a save whose state does not fit SAV: something of a
// mod's own, or a number above the field its record has for it (DIV-7020).
// Such a save is SAVX: the document with the fields at their nearest value
// and the whole numbers beside them. A lift that gives back a value its field
// can hold is a repair and no excess. A second-game creature's damage pair is
// asked of the code its record keeps it in, not of the two bytes.
func exceedsSAV(saved []byte) bool {
	engine, wideProfile, err := sav.EngineDocumentWithProfileWidth(saved)
	if err != nil {
		return false
	}
	doc, err := sav.DecodeDocumentData(engine)
	if err != nil {
		return false
	}
	if wideProfile || doc.WideArchive() {
		return true
	}
	if sav.MayCarryNativeMods(engine) && markHoldsOwnItems(doc) || saveHoldsStruckCast(doc) {
		return true
	}
	raw, present, err := sav.NativeActions(doc.State)
	if err != nil || !present {
		return false
	}
	a, err := decodeCurrentActions(raw)
	if err != nil {
		return false
	}
	profile, _ := sav.ProfileOf(saved)
	return a.exceeds(&doc, profile.DamageFifteens()) || a.Session != nil && a.Session.Second.bagHoldsOwnItems(doc)
}

// bagHoldsOwnItems reports a bag that holds an item of a mod's own code, a
// marked cast or a number past its word. The second game keeps the bag beside
// the item objects, where neither markHoldsOwnItems nor saveHoldsStruckCast
// looks.
func (c *currentSecondCampaign) bagHoldsOwnItems(doc sav.DocumentData) bool {
	if c == nil {
		return false
	}
	own := map[uint16]bool{}
	if mark, ok, err := readModMark(doc); err == nil && ok && mark.Coded != nil {
		for _, name := range *mark.Coded {
			own[name.Code] = true
		}
	}
	return c.bagContains(func(i sim.ItemInstance) bool {
		capacity, _ := i.LoadedWord.Capacity()
		return own[i.Code] || i.Own != 0 || i.CastMarked() || outsideWord(int64(i.Weight)) || outsideWord(int64(capacity))
	})
}

func (c *currentSecondCampaign) bagContains(test func(sim.ItemInstance) bool) bool {
	return slices.ContainsFunc(c.Party, func(p currentPartyMember) bool {
		return p.Member != nil && slices.ContainsFunc(p.Member.CarriedItems, test)
	})
}

// creatureDamage is the whole damage pair of Unit record r: its two bytes
// under the rows that lift them. ok is false for another record, and for one
// whose bytes the rows do not lift.
func creatureDamage(r *sav.DocumentRecordData, rows []sim.ActorNumericResidue) (pair [2]int32, ok bool) {
	if r.Class != "Unit" {
		return pair, false
	}
	b, err := savedActorRaw(r, "UA6", 24)
	if err != nil {
		return pair, false
	}
	pair = [2]int32{int32(b[14]), int32(b[15])}
	for _, x := range rows {
		if part, damage := x.DamagePart(); damage {
			if x.Wire != uint32(b[14+part]) {
				return pair, false
			}
			pair[part] = intmath.Clamp32(int64(x.Wire) + x.Lift)
		}
	}
	return pair, true
}

// savedCreatureDamage is the damage pair of each Unit record of doc that a
// living actor or a town's member stands on, by object number. A body in the
// dead list keeps the bytes its file held.
func savedCreatureDamage(doc *sav.DocumentData, a *currentActionData) map[archiveIndex][2]int32 {
	if a == nil {
		return nil
	}
	rows := map[sim.EntityID][]sim.ActorNumericResidue{}
	for id, v := range a.Values {
		if v.CurrentTerminal == nil && v.DeadSourceHealth == nil {
			rows[id] = v.Widths
		}
	}
	if len(a.Values) == 0 {
		for _, p := range a.Party {
			rows[p.Entity] = nil
			if p.City != nil {
				rows[p.Entity] = p.City.Numbers
			}
		}
	}
	out := map[archiveIndex][2]int32{}
	for _, b := range a.Bindings {
		if b.Structure || b.Missing || b.Object == 0 || int(b.Object) > len(doc.Objects) {
			continue
		}
		if held, living := rows[b.ID]; living {
			if pair, ok := creatureDamage(&doc.Objects[b.Object-1], held); ok {
				out[b.Object] = pair
			}
		}
	}
	return out
}

// offCatalog reports a place the original's LOAD drops, one its catalogue
// does not hold (R2-SESSION-033), or a mod's town the party came to.
func (c *currentSecondCampaign) offCatalog() bool {
	return c != nil && (c.ModTown != nil || slices.ContainsFunc(c.Available, func(l currentSecondLocation) bool { return secondCatalogAt(l) < 0 }))
}

func outsideWord(v int64) bool { return v < math.MinInt16 || v > math.MaxInt16 }

// exceeds is exceedsSAV over the numbers of the saved state. fifteens is that
// the game's Unit records keep the damage pair in that code; the residues of
// such a pair then only serve the engine's own document.
func (a *currentActionData) exceeds(doc *sav.DocumentData, fifteens bool) bool {
	marked := func(v sim.ActorContinuation) bool { return v.ClearPath != 0 }
	if a.Mission != nil && a.Mission.Actions != nil && slices.ContainsFunc(a.Mission.Actions.Units, func(m sim.MissionAction) bool { return marked(m.Actor) }) {
		return true
	}
	if slices.ContainsFunc(a.Actions.Actors, marked) || slices.ContainsFunc(a.Held, marked) || len(a.LiveSettings) != 0 || len(a.State) != 0 || len(a.HandSets) != 0 || a.Inventory != nil && len(a.Inventory.PackTails) != 0 ||
		slices.ContainsFunc(a.Actions.Scrolls, func(c sim.ScrollCast) bool { return c.Index > math.MaxUint16 }) ||
		a.Pending != nil && slices.ContainsFunc(a.Pending.Commands, func(p currentPendingCommand) bool {
			return p.Command.PackHigh != 0 || p.Command.Kind == sim.KindModSetting || p.Command.Kind == sim.KindHeroSetting || p.Command.Kind == sim.KindHandSet || p.Command.Kind == sim.KindModPress
		}) {
		return true
	}
	if a.Mission.ownHires() {
		return true
	}
	if a.Policy != nil && (len(a.Policy.WideBalances) != 0 || len(a.Policy.WideSackGold) != 0) ||
		a.Session != nil && (a.Session.WideGold != nil || a.Session.WideBag || a.Session.Second.offCatalog() || a.Session.Guest.keepsHandSets()) {
		return true
	}
	human := map[sim.EntityID]bool{}
	if fifteens {
		for _, pair := range savedCreatureDamage(doc, a) {
			if _, _, held := intmath.InFifteens(pair[0], pair[1]); !held {
				return true
			}
		}
		for _, b := range a.Bindings {
			if !b.Structure && b.Object != 0 && int(b.Object) <= len(doc.Objects) && doc.Objects[b.Object-1].Class != "Unit" {
				human[b.ID] = true
			}
		}
	}
	number := func(id sim.EntityID) func(sim.ActorNumericResidue) bool {
		return func(x sim.ActorNumericResidue) bool {
			_, damage := x.DamagePart()
			return x.Exceeds() && !(damage && fifteens && !human[id])
		}
	}
	for id, v := range a.Values {
		if slices.ContainsFunc(v.Widths, number(id)) {
			return true
		}
	}
	member := func(p currentPartyMember) bool {
		if p.City != nil && slices.ContainsFunc(p.City.Numbers, number(p.Entity)) {
			return true
		}
		if t := p.Template; t != nil && t.Policy != nil && t.Records.Actor != 0 && int(t.Records.Actor) <= len(t.Records.Objects) {
			rows := t.Policy.Numbers
			if pair, unit := creatureDamage(&t.Records.Objects[t.Records.Actor-1], rows); unit && fifteens {
				_, _, held := intmath.InFifteens(pair[0], pair[1])
				rows = slices.DeleteFunc(slices.Clone(rows), func(x sim.ActorNumericResidue) bool { _, damage := x.DamagePart(); return damage && held })
			}
			if len(rows) != 0 {
				return true
			}
		}
		return p.exceeds()
	}
	return a.Session != nil && len(a.Session.SideAges) != 0 ||
		slices.ContainsFunc(a.EffectWidths, func(x currentEffectWidth) bool { return outsideWord(int64(int16(x.Wire)) + x.Lift) }) ||
		slices.ContainsFunc(a.NativeAreas, func(x currentNativeArea) bool { return x.Policy.WholePair }) ||
		slices.ContainsFunc(a.NativeDeliveries, func(x currentNativeDelivery) bool { return x.Policy.WholePair }) ||
		slices.ContainsFunc(a.Ownership, currentOwnedObject.exceeds) ||
		slices.ContainsFunc(a.Party, member) || slices.ContainsFunc(a.Roster, member)
}

func (row currentOwnedObject) exceeds() bool {
	own, _ := row.Word.Capacity()
	return row.Wide || row.WideWeight != 0 || row.WideEquipment != ([sim.ItemNumbers]int32{}) ||
		row.CountLift != nil || outsideWord(int64(own)) ||
		row.Item != nil && (row.Item.Value.Count > math.MaxUint16 || outsideWord(int64(row.Item.Value.Weight)))
}

func (p currentPartyMember) exceeds() bool {
	if len(p.HandSets) != 0 || p.ownHire() {
		return true
	}
	if p.Base != nil && slices.ContainsFunc(p.Base.Lifts, func(x currentPartyBaseLift) bool { return outsideWord(int64(int16(x.Wire)) + x.Lift) }) {
		return true
	}
	policy := p.City
	if t := p.Template; t != nil {
		policy = t.Policy
		if slices.ContainsFunc(t.Items, currentOwnedObject.exceeds) || slices.ContainsFunc(t.SavedLifts, currentTemplateSavedLift.exceeds) {
			return true
		}
	}
	return policy != nil && policy.Load != nil && outsideWord(int64(policy.Load.SpeedWire)+policy.Load.SpeedLift)
}

// ownHire reports a hire a mod brings. The first original takes the number of a
// hired man as a subscript and asks no bound.
func (p currentPartyMember) ownHire() bool {
	return p.Policy != nil && p.Policy.member().Membership().Own() || p.Member != nil && p.Member.Membership().Own()
}

// ownHires reports a person of r who is a hire a mod brings.
func (r *currentMissionRows) ownHires() bool {
	if r == nil {
		return false
	}
	own := func(p currentMissionPerson) bool { return p.Member.ownHire() }
	return slices.ContainsFunc(r.Party, own) || slices.ContainsFunc(r.Roster, own) ||
		slices.ContainsFunc(r.Apart, func(p currentMissionMember) bool { return p.Member.ownHire() })
}

// The first two fields are the cell's bytes, the others words.
func (x currentTemplateSavedLift) exceeds() bool {
	v := int64(x.Wire) + x.Lift
	return x.Field < 2 && (v < 0 || v > math.MaxUint8) || outsideWord(v)
}

// memberNumbers are the numbers of a member's record that exceed their
// fields. A Unit's are the ones of his load, or of the Units row a hired
// creature is written from; a Human's are the ones of the state his record is
// written from.
func memberNumbers(member mapload.PartyMember, unit bool, table *mapload.Table) ([]sim.ActorNumericResidue, error) {
	if load := currentCityLoad(member); load != nil && load.Inventory.Source.Class != 0 {
		s := load.Inventory.Source
		s.SetNumber(sim.NumberCapacity, load.Capacity)
		s.SetNumber(sim.NumberOwnWeight, load.Inventory.OwnWeight)
		s.SetNumber(sim.NumberLoad, load.Load)
		return sim.SourceResidues(s), nil
	}
	if unit {
		if !nativeCitySiegeMember(member) {
			return nil, nil
		}
		hire, err := mapload.SiegeHireActor(member, table, 0)
		if err != nil {
			return nil, err
		}
		return sim.SourceResidues(hire.Basis.ActorLoad.Source), nil
	}
	member = currentCityMember(member, table)
	record := nativeCityUnitData(0, 0, member, member, table, [sav.UnitStatWords]uint16{}, [sav.CharacterSkillSlots]uint16{})
	h, _, err := cityHumanSource{town: true}.state(member, table, record)
	if err != nil {
		return nil, err
	}
	return sim.SourceResidues(mapload.HumanSourceActor(h, 2)), nil
}

// nativeNumbers are the statistic and modifier numbers of a native Human
// that exceed their fields. LOAD sums the modifier again from the worn items,
// so these only state the excess.
func nativeNumbers(w *sim.World, e sim.Entity, table *mapload.Table) []sim.ActorNumericResidue {
	if e.ActorLoad.Source.Class != 0 || !e.Humanoid {
		return nil
	}
	var h data.HumanState
	if e.NativeBasis.BodyKnown {
		h.Body = e.NativeBasis.Body
	}
	if items, ok := w.EquippedItems(e.ID); ok {
		if loadout, ok := mapload.ResolveItemLoadout(items, nil, false, table); ok {
			statCap, _ := mapload.ApplyItemEffects(table, &loadout, items, e.NativeClass.Fighter)
			foldModifierNumbers(&h.Modifier, loadout, statCap, e.Skill[0])
		}
	}
	return sim.SourceResidues(mapload.HumanSourceActor(h, 2))
}

// markWideItems marks the items whose row holds a number their record cannot.
func markWideItems(objects []sav.DocumentRecordData, rows []currentOwnedObject, table *mapload.Table) {
	wide := wideItemCodes(table)
	for i := range rows {
		row := &rows[i]
		if row.Object == 0 || int(row.Object) > len(objects) || !savedItemClass(objects[row.Object-1].Class) {
			continue
		}
		code, err := savedStructureValue(&objects[row.Object-1], "F40")
		if err != nil {
			continue
		}
		row.Wide = wide(data.ItemCode(code))
	}
}

func wideItemCodes(table *mapload.Table) func(data.ItemCode) bool {
	wide := map[data.ItemCode]bool{}
	return func(c data.ItemCode) bool {
		yes, known := wide[c]
		if !known {
			made := mapload.SourceConstructedItem(sim.ItemInstance{Code: c.Word(), Own: c.Own()}, table)
			yes = made.SourceEquipment.Exceeds() || outsideWord(int64(made.Weight)) || outsideWord(int64(mapload.NewItemCapacity(c, table)))
			wide[c] = yes
		}
		return yes
	}
}
