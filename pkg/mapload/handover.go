package mapload

import (
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/sim"
)

// MapHandovers are the companion identities of the placements map m's script
// hands to the player: an action node of instant 19 (a unit) or 22 (a group)
// whose first player is the player's own slot, over a companion placement
// (RegistryNPC; HERO-JOIN-120, HERO-JOIN-126). These are the companions the
// map hands to the party, in placement order, each once. A map whose script
// does not decode hands over nobody. A unit value resolves as the script
// compiler of operations ops resolves it against refs.
func MapHandovers(m *alm.Map, t *Table, refs ScriptRefs, ops scriptprofile.Ops) []int {
	var out []int
	for _, i := range handedPlacements(m, t, refs, ops) {
		if id, _ := RegistryNPC(m.Units[i], t); !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// handedPlacements are the indices in m.Units of the companion placements
// map m's script hands to the player, in placement order: the one reader of
// a map handover, for the companion list. Each node's references are bound
// by the compiler's binder (bindScriptParams) under the game's profile, so a
// unit value names the placement the compiled node names; a group value is
// carried and names the Group NamedMapGroup names.
func handedPlacements(m *alm.Map, t *Table, refs ScriptRefs, ops scriptprofile.Ops) []int {
	if m == nil {
		return nil
	}
	s, err := m.Script()
	if err != nil {
		return nil
	}
	p := scriptprofile.For(ops, s.Extended)
	units, groups := map[int]bool{}, map[uint32]bool{}
	for _, n := range s.Actions {
		op := int32(n.Opcode)
		if op != sim.ScriptInstantGiveUnit && op != sim.ScriptInstantGiveGroup {
			continue
		}
		_, b := bindScriptParams(n, refs, &ScriptReport{}, false, p)
		switch {
		case !b.hasPlayer || b.player != sim.SelfSlot || b.unbuilt(refs):
		case op == sim.ScriptInstantGiveUnit && b.hasUnit:
			units[int(b.unit)] = true
		case op == sim.ScriptInstantGiveGroup && b.hasGroup:
			groups[b.group] = true
		}
	}
	holder := map[uint32]uint32{}
	for g := range groups {
		if owner, ok := NamedMapGroup(m.Units, g); ok {
			holder[g] = owner
		}
	}
	var out []int
	for i, u := range m.Units {
		if owner, ok := holder[u.GroupID]; !units[i] && (!ok || u.Owner != owner) {
			continue
		}
		if _, ok := RegistryNPC(u, t); ok {
			out = append(out, i)
		}
	}
	return out
}

// NamedMapGroup is the owner whose units make the Group a group number names
// on a map: the mission start builds one Group per owner and number, walked
// in slot order (constructedGroups), so the greatest carrying owner wins.
func NamedMapGroup(units []alm.Unit, number uint32) (owner uint32, ok bool) {
	owner, ok = NamedMapGroups(units)[number]
	return owner, ok
}

// NamedMapGroups is NamedMapGroup of every group number units carry.
func NamedMapGroups(units []alm.Unit) map[uint32]uint32 {
	owners := map[uint32][]uint32{}
	for _, u := range units {
		owners[u.GroupID] = append(owners[u.GroupID], u.Owner)
	}
	out := make(map[uint32]uint32, len(owners))
	for number, of := range owners {
		out[number] = of[sim.NamedGroup(len(of), func(i int) (int, bool) { return int(of[i]), true })]
	}
	return out
}

// RegistryNPC is the companion identity placement u places, by the game's
// unit rule: the npc arm with a Hero record (the first game), or a person
// row whose server id a join row of the edition names (the second game's
// identities 22 and 23, R2-ASSET-190). Only the server-id arm names
// a person by id; a shared id names the edition's first row. The speaker
// roster asks it too.
func RegistryNPC(u alm.Unit, t *Table) (int, bool) {
	switch r := Resolve(u, t); {
	case r.Arm == ArmNPC:
		return int(u.ClassSubID), t.npc().Hero(int32(u.ClassSubID))
	case r.Arm == ArmServerID && r.Found():
		if sid, ok := data.HumanServerID(t.humans().EntryParams(r.Index)); ok {
			row, found := TableEdition(t).ServerIdentity(sid)
			return row.Identity, found
		}
	}
	return 0, false
}

// WithdrawPartyPlacements removes from map m every placement of a companion
// party holds, so one person is one body; the member takes its unit number
// (PlacedUnit, zero for none), from authored where the start left the
// placement itself out. It answers how many it removed.
func WithdrawPartyPlacements(m *alm.Map, t *Table, party []PartyMember, authored []alm.Unit) int {
	for i := range party {
		party[i].PlacedUnit = 0
	}
	if len(party) == 0 {
		return 0
	}
	own := func(u alm.Unit) bool {
		npc, ok := RegistryNPC(u, t)
		k := slices.IndexFunc(party, func(p PartyMember) bool { return ok && p.CompanionID() == npc })
		if k >= 0 && party[k].PlacedUnit == 0 {
			party[k].PlacedUnit = u.UnitID
		}
		return k >= 0
	}
	n := WithdrawUnits(m, own)
	for _, u := range authored {
		own(u)
	}
	return n
}

// metPlacements fills waiting companions from their records. Other adjustments
// start with the map actor and his stock. The roster follows either into the party.
func metPlacements(m *alm.Map, t *Table, hero PartyMember, regen data.UnitDef, base *sim.World, ents []sim.Entity,
	roster map[sim.EntityID]PartyMember) ([]sim.Stock, map[sim.EntityID]bool, []sim.Sack, error) {
	if m == nil || t == nil || len(t.Waiting) == 0 && t.Adjust == nil {
		return nil, nil, nil, nil
	}
	var stock []sim.Stock
	var ground []sim.Sack
	minted := map[sim.EntityID]bool{}
	for i, u := range m.Units {
		id := sim.EntityID(i)
		tmpl, ok := roster[id]
		npc, placed := RegistryNPC(u, t)
		if !ok || !placed || i >= len(ents) {
			continue
		}
		p := clonePartyMember(tmpl)
		k := slices.IndexFunc(t.Waiting, func(p PartyMember) bool { return p.Membership().Matches(CompanionMember, npc) })
		var worn [sim.EquipSlots]sim.ItemInstance
		var pack []sim.ItemInstance
		var positions []sim.Position
		if k >= 0 {
			p = clonePartyMember(t.Waiting[k])
		} else if t.Adjust == nil {
			continue
		} else {
			worn, _ = base.EquippedItems(id)
			pack, _ = base.CarriedItems(id)
			positions = base.Positions(id)
			if !ItemRecipeEqual(p.WornItems[0], worn[0]) {
				p.Weapon = CurrentItemWeapon(worn[0], t)
			}
			writePartyStock(&p, worn, pack)
			p.Positions = sim.ClonePositions(positions)
		}
		var spill []sim.ItemInstance
		adjusted := false
		if t.Adjust != nil {
			spill, adjusted = t.Adjust(npc, &p)
		}
		if k < 0 && !adjusted {
			continue
		}
		p.ID, p.StartingHero, p.Saved, p.PlacedUnit = tmpl.ID, false, nil, 0
		e := &ents[i]
		if len(spill) != 0 {
			ground = append(ground, sim.Sack{X: e.X, Y: e.Y, ItemInstances: spill})
		}
		var equipped [sim.EquipSlots]sim.ItemInstance
		var carried []sim.ItemInstance
		if k >= 0 {
			if adjusted && t.Waiting[k].Hero != p.Hero {
				p.dropKeptPools()
			}
			def, items, bag, err := memberActor(p, hero, t, regen)
			if err != nil {
				return nil, nil, nil, err
			}
			e.AdjustPlacement(def, true)
			startKept(e, p)
			if p.Carry != nil && p.Carry.LiveLoad != nil {
				load := p.Carry.LiveLoad
				load.HealthHundredths, load.ManaHundredths = e.HealthHundredths, e.ManaHundredths
				// RestoreActorLoad publishes the source words again when stock is installed.
				if s := &load.Inventory.Source; s.Class != 0 {
					s.SetNumber(sim.NumberHealth, e.HP)
					s.SetNumber(sim.NumberMana, e.Mana)
					s.SetNumber(sim.NumberDefence, e.Defence)
				}
			}
			equipped, carried = items, bag
		} else {
			equipped, carried = MemberItemEquipment(p, t), MemberCarriedItems(p, t)
			same := func(a, b sim.ItemInstance) bool { return sim.SameUnit(a, b, sim.UnitStack) }
			wear := !slices.EqualFunc(worn[:], equipped[:], same) || !sim.SamePositions(positions, p.Positions)
			if wear || p.Hero != tmpl.Hero || p.Carry != nil {
				for slot := range u.Tail.Skill {
					if p.Hero.Skill[slot+1] != tmpl.Hero.Skill[slot+1] {
						u.Tail.Skill[slot] = 0
					}
				}
				initial := InitialEquipment{Placed: true, Placement: u}
				if u.Tail.Defence != 0 || u.Tail.Absorption != 0 {
					row := wornArmour(MemberItemEquipment(tmpl, t), t, tmpl.Positions...)
					now := wornArmour(equipped, t, p.Positions...)
					initial.DefenceDelta, initial.AbsorptionDelta = now.Defence-row.Defence, now.Absorption-row.Absorption
				}
				h := PotionHero(p.Hero, e.PotionStats)
				b, err := blockFor(u, t, DifficultyNormal, wornSet{places: equipped, added: p.Positions, hero: &h, carry: p.Carry})
				if err != nil {
					return nil, nil, nil, err
				}
				e.AdjustPlacement(initial.definition(e, b, h, t), false)
				if wear {
					equipped = b.worn
					writePartyStock(&p, equipped, carried)
				}
			}
			if !wear && slices.EqualFunc(pack, carried, same) {
				roster[id] = p
				continue
			}
		}
		if s, ok := memberStock(id, p, equipped, carried); ok {
			stock = append(stock, s)
		}
		roster[id] = p
		minted[id] = true
	}
	return stock, minted, ground, nil
}
