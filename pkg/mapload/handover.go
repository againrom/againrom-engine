package mapload

import (
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/sim"
)

// MapHandovers are the npc.reg records of the Hero placements map m's script
// hands to the player: an action node of instant 19 (a unit) or 22 (a group)
// whose first player is the player's own slot, over a placement that takes
// the npc arm with a Hero record (HERO-JOIN-120, HERO-JOIN-126). These are
// the companions the map hands to the party, in placement order, each once.
// A map whose script does not decode hands over nobody.
func MapHandovers(m *alm.Map, t *Table) []int {
	var out []int
	for _, i := range handedPlacements(m, t) {
		if id := int(m.Units[i].ClassSubID); !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// handedPlacements are the indices in m.Units of the Hero placements map m's
// script hands to the player, in placement order: the one reader of a map
// handover, for the companion list and for the waiting record's join.
func handedPlacements(m *alm.Map, t *Table) []int {
	if m == nil {
		return nil
	}
	s, err := m.Script()
	if err != nil {
		return nil
	}
	units, groups := map[uint32]bool{}, map[uint32]bool{}
	for _, n := range s.Actions {
		op := int32(n.Opcode)
		if op != sim.ScriptInstantGiveUnit && op != sim.ScriptInstantGiveGroup {
			continue
		}
		players, self := 0, false
		var unit, group uint32
		hasUnit, hasGroup := false, false
		for i := 0; i < alm.ScriptParams; i++ {
			switch v := n.Value[i]; n.Type[i] {
			case typePlayer:
				if players == 0 {
					self = v == sim.SelfSlot
				}
				players++
			case typeUnit:
				if !hasUnit {
					unit, hasUnit = v, true
				}
			case typeGroup:
				if !hasGroup {
					group, hasGroup = v, true
				}
			}
		}
		switch {
		case !self:
		case op == sim.ScriptInstantGiveUnit && hasUnit:
			units[unit] = true
		case op == sim.ScriptInstantGiveGroup && hasGroup:
			groups[group] = true
		}
	}
	var out []int
	for i, u := range m.Units {
		if !units[uint32(u.UnitID)] && !groups[u.GroupID] {
			continue
		}
		if r := Resolve(u, t); r.Arm != ArmNPC || !t.npc().Hero(int32(u.ClassSubID)) {
			continue
		}
		out = append(out, i)
	}
	return out
}

// waitingJoiners mints in ents every placement map m hands to the player
// whose npc record waits in t.Waiting from that record, through memberActor:
// the companion stands at the placement, under its owner and group, as he
// ended his mod mission, and the roster carries the record, so the handover
// joins him as that record. It answers the stock the minted joiners hold,
// which replaces their placements' own, and the ids it minted.
func waitingJoiners(m *alm.Map, t *Table, hero PartyMember, regen data.UnitDef, ents []sim.Entity,
	roster map[sim.EntityID]PartyMember) ([]sim.Stock, map[sim.EntityID]bool, error) {
	if t == nil || len(t.Waiting) == 0 {
		return nil, nil, nil
	}
	var stock []sim.Stock
	minted := map[sim.EntityID]bool{}
	for _, i := range handedPlacements(m, t) {
		id := sim.EntityID(i)
		tmpl, ok := roster[id]
		npc := tmpl.CompanionID()
		k := slices.IndexFunc(t.Waiting, func(p PartyMember) bool { return p.Membership().Matches(CompanionMember, npc) })
		if !ok || npc == 0 || k < 0 || i >= len(ents) || minted[id] {
			continue
		}
		p := clonePartyMember(t.Waiting[k])
		p.ID, p.StartingHero, p.Saved = tmpl.ID, false, nil
		def, equipped, carried, err := memberActor(p, hero, t, regen)
		if err != nil {
			return nil, nil, err
		}
		e := ents[i]
		ents[i] = sim.NewActor(def, sim.ActorPlacement{ID: id, X: e.X, Y: e.Y, Facing: e.Facing,
			Owner: e.Owner, Group: e.Group, MapUnitID: e.MapUnitID, ClientClassFixed: e.ClientClassFixed,
			SuppressRewards: e.SuppressRewards, Purse: e.Purse})
		keptDeadline(&ents[i], p)
		if s, ok := memberStock(id, p, equipped, carried); ok {
			stock = append(stock, s)
		}
		roster[id] = p
		minted[id] = true
	}
	return stock, minted, nil
}
