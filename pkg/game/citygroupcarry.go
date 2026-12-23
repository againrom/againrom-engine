package game

import (
	"cmp"
	"encoding/binary"
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// cityHireGroup is the group a tavern hire adds under the Player (SAV-617).
// Every hire group in the lawful town corpus holds 80 AI bytes that are zero
// but for byte 0x45, which is 1, and the pointer at 0x4c, which LOAD replaces
// (SAV-GRPAI-563) and this writes as 0. The selector +1c has no constructor
// value (SAV-GRPALLOC-577); it is written 0, as the constructed group writes it.
func cityHireGroup() sav.CityGroupData {
	raw := make([]byte, 80)
	raw[0x45] = 1
	return sav.CityGroupData{Raw80: raw, F44: nativeCityPlayerIdentity}
}

// cityConstructedGroup is the group a town holds when nothing else places a
// party member: the group of a town with no recorded groups, and the new group
// of each member who joins.
func cityConstructedGroup() sav.CityGroupData {
	return sav.CityGroupData{Raw80: make([]byte, 80), F44: nativeCityPlayerIdentity}
}

// cityLiveGroup is one of the Player's groups as current town state: the
// group's own field values and the party members in it, in order. A member is
// named by its party ID, which is stable across maps, saves and loads.
type cityLiveGroup struct {
	Payload sav.CityGroupData
	Members []string
}

// reconcileCityGroups returns the live groups over the current party and the
// party index of each member, group by group. A member who left the party
// leaves its group; the group stays listed, empty (writeCityGroups decides
// whether a SAVE writes it). A member in no group joins a new one: a hire
// the group of its mercenary type, one group per hired type (PARTY-040), and
// any other member a group of its own (PARTY-039), each appended in party
// order. A town with no group yet holds every member who is
// not a hire in one constructed group (DIV-1686).
func reconcileCityGroups(groups []cityLiveGroup, party []mapload.PartyMember) ([]cityLiveGroup, [][]int) {
	index := make(map[string]int, len(party))
	for i, p := range party {
		if _, repeated := index[p.ID]; !repeated && p.ID != "" {
			index[p.ID] = i
		}
	}
	placed := make([]bool, len(party))
	var out []cityLiveGroup
	var members [][]int
	for _, g := range groups {
		var held []int
		for _, id := range g.Members {
			if i, ok := index[id]; ok && !placed[i] {
				placed[i] = true
				held = append(held, i)
			}
		}
		out, members = append(out, cityLiveGroup{Payload: g.Payload}), append(members, held)
	}
	constructed := -1
	if len(out) == 0 {
		constructed = 0
		out, members = append(out, cityLiveGroup{Payload: cityConstructedGroup()}), append(members, nil)
	}
	hireGroup := map[uint8]int{}
	for i, p := range party {
		if placed[i] {
			continue
		}
		g := constructed
		switch {
		case p.Hired():
			k, ok := hireGroup[p.TavernType()]
			if !ok {
				k = len(out)
				hireGroup[p.TavernType()] = k
				out, members = append(out, cityLiveGroup{Payload: cityHireGroup()}), append(members, nil)
			}
			g = k
		case g < 0:
			g = len(out)
			out, members = append(out, cityLiveGroup{Payload: cityConstructedGroup()}), append(members, nil)
		}
		members[g] = append(members[g], i)
	}
	var kept []cityLiveGroup
	var order [][]int
	for g := range out {
		if g == constructed && len(members[g]) == 0 {
			continue
		}
		for _, i := range members[g] {
			out[g].Members = append(out[g].Members, party[i].ID)
		}
		kept, order = append(kept, out[g]), append(order, members[g])
	}
	return kept, order
}

// joinCityGroups is the walk a mission start makes over the Player's groups:
// while the first group holds no member and more than one group is listed, the
// first group is removed (AI-479). A group behind a non-empty first group is
// not swept.
func (t *Town) joinCityGroups(party []mapload.PartyMember) {
	if t == nil {
		return
	}
	inParty := make(map[string]bool, len(party))
	for _, p := range party {
		inParty[p.ID] = true
	}
	empty := func(g cityLiveGroup) bool {
		return !slices.ContainsFunc(g.Members, func(id string) bool { return inParty[id] })
	}
	groups := t.cityGroups
	for len(groups) > 1 && empty(groups[0]) {
		groups = groups[1:]
	}
	if len(groups) != len(t.cityGroups) {
		t.cityGroups = slices.Clone(groups)
	}
}

// refundCityGroups removes a refunded hire's group only when no party member
// remains in it. Already-empty groups and groups emptied without a refund stay.
func (t *Town) refundCityGroups(party []mapload.PartyMember, returned []string) {
	if t == nil {
		return
	}
	inParty := make(map[string]bool, len(party))
	for _, p := range party {
		inParty[p.ID] = true
	}
	refunded := make(map[string]bool, len(returned))
	for _, id := range returned {
		refunded[id] = true
	}
	groups := slices.DeleteFunc(slices.Clone(t.cityGroups), func(g cityLiveGroup) bool {
		touched, live := false, false
		for _, id := range g.Members {
			touched = touched || refunded[id]
			live = live || inParty[id]
		}
		return touched && !live
	})
	t.cityGroups, _ = reconcileCityGroups(groups, party)
}

// settleCityGroups records the groups over the current party as the town's
// live membership. It runs wherever the party changes: a hire or return at the
// tavern, a mission's return, a companion's arrival and a load.
func (t *Town) settleCityGroups(party []mapload.PartyMember) {
	if t == nil {
		return
	}
	t.cityGroups, _ = reconcileCityGroups(t.cityGroups, party)
}

// takeMissionGroups replaces the town's groups with those of w that hold a
// party member: the mission's own Groups, their member order, AI bytes, word
// lists and +1c, over the written Player. A World without Groups, or none of
// whose Groups holds a member, leaves the town's.
func (t *Town) takeMissionGroups(w *sim.World, party []mapload.PartyMember, ids []sim.EntityID, roster map[sim.EntityID]mapload.PartyMember) {
	groups, _, _ := w.SavedGroups()
	members, entities := mapload.CarryRosterIDs(party, w, ids, roster)
	byEntity := map[sim.EntityID]string{}
	for i, id := range entities {
		if i < len(members) {
			byEntity[id] = members[i].ID
		}
	}
	var out []cityLiveGroup
	placed := map[string]bool{}
	for _, g := range groups {
		var live []string
		for _, m := range g.Members {
			if id, ok := byEntity[m.Entity]; ok && m.Bound && !placed[id] {
				placed[id] = true
				live = append(live, id)
			}
		}
		if len(live) == 0 {
			continue
		}
		// The list pointer at +4c, which LOAD replaces, is written as 0.
		raw := make([]byte, 80)
		copy(raw, g.AI[:])
		out = append(out, cityLiveGroup{Members: live, Payload: sav.CityGroupData{Words20: g.Words, Raw80: raw,
			Words3c: g.Path, F1c: g.Selector, F44: nativeCityPlayerIdentity}})
	}
	if len(out) != 0 {
		t.cityGroups = out
	}
}

// orderHires moves the hired men of party, in type order, behind everyone else,
// and their groups behind the other groups.
func (t *Town) orderHires(party []mapload.PartyMember) {
	typeOf := make(map[string]int, len(party))
	for _, p := range party {
		if p.Membership().Is(mapload.TavernMember) {
			typeOf[p.ID] = int(p.TavernType())
		}
	}
	rank := func(g cityLiveGroup) int {
		for _, id := range g.Members {
			if typ, ok := typeOf[id]; ok {
				return typ
			}
		}
		return 0
	}
	slices.SortStableFunc(party, func(a, b mapload.PartyMember) int { return cmp.Compare(typeOf[a.ID], typeOf[b.ID]) })
	slices.SortStableFunc(t.cityGroups, func(a, b cityLiveGroup) int { return cmp.Compare(rank(a), rank(b)) })
	t.settleCityGroups(party)
}

// pruneCityGroupsForSave removes from groups a LOAD read each group left with
// no party member, as SAVE removes the empty Groups of a Player whose
// participant word +28 is zero; the town's Player is that Player. Groups a
// campaign built without a LOAD stay listed; writeCityGroups leaves their
// emptied groups out of the file only.
func (t *Town) pruneCityGroupsForSave(party []mapload.PartyMember) {
	if t == nil || !t.cityGroupsLoaded {
		return
	}
	groups, order := reconcileCityGroups(t.cityGroups, party)
	t.cityGroups, _ = sim.KeepGroupsForSave(groups, func(g int) (uint32, int, bool) {
		return 0, len(order[g]), true
	})
}

// writeCityGroups replaces the constructed single town group with the live
// groups. Each group keeps its own field values and holds its members in live
// order. A group left with no member is not written if the written Player's
// participant word +28 is zero (SAV-1251, sim.KeepGroupsForSave), whether or
// not a LOAD read the groups; the live list is not changed. The owner and
// group keys were remapped to the written Player or cleared when the group
// was recorded.
//
// It returns the party index of each written actor in group order, the order
// the document lists them in, or nil when the town has no single Player.
func writeCityGroups(city *sav.CityData, party []mapload.PartyMember, live []cityLiveGroup) []int {
	if city == nil || len(city.Players) != 1 {
		return nil
	}
	written := city.Objects[city.Players[0]-1].Player
	if written == nil || len(written.Groups) != 1 || len(written.Groups[0].Actors) != len(party) {
		return nil
	}
	actors := written.Groups[0].Actors
	participant := uint32(1)
	if len(written.Fixed) == 51 {
		participant = binary.LittleEndian.Uint32(written.Fixed[15:19])
	}
	groups, order := reconcileCityGroups(live, party)
	_, drops := sim.KeepGroupsForSave(groups, func(g int) (uint32, int, bool) {
		return participant, len(order[g]), true
	})
	written.Groups = nil
	for g := range groups {
		if drops != nil && drops[g] {
			continue
		}
		p := groups[g].Payload
		out := sav.CityGroupData{Words20: slices.Clone(p.Words20), Raw80: slices.Clone(p.Raw80),
			Words3c: slices.Clone(p.Words3c), F1c: p.F1c, F40: p.F40, F44: p.F44}
		for _, i := range order[g] {
			out.Actors = append(out.Actors, actors[i])
		}
		written.Groups = append(written.Groups, out)
	}
	return slices.Concat(order...)
}

// loadedPlayerGroup is one group of a loaded town's Player with its field
// values remapped to the written Player and its actor references unresolved.
type loadedPlayerGroup struct {
	payload sav.CityGroupData
	actors  []uint16
}

// loadedPlayerGroups reads a loaded town's Player groups. The owner and group
// keys are remapped to the written Player or cleared, as LOAD clears a key
// that names nothing. It returns nil when the document has no single Player.
func loadedPlayerGroups(source sav.CityData) []loadedPlayerGroup {
	if len(source.Players) != 1 || source.Players[0] == 0 || int(source.Players[0]) > len(source.Objects) {
		return nil
	}
	player := source.Objects[source.Players[0]-1].Player
	if player == nil || len(player.Fixed) != 51 {
		return nil
	}
	return loadedGroups(binary.LittleEndian.Uint32(player.Fixed[47:51]), player.Groups)
}

// loadedGroups is the groups of the loaded Player whose key is key, with the
// owner and group keys remapped and the actor references as the file holds
// them.
func loadedGroups(key uint32, groups []sav.CityGroupData) []loadedPlayerGroup {
	remap := func(v uint32) uint32 {
		if v != 0 && v == key {
			return nativeCityPlayerIdentity
		}
		return 0
	}
	var out []loadedPlayerGroup
	for _, g := range groups {
		out = append(out, loadedPlayerGroup{payload: sav.CityGroupData{Words20: slices.Clone(g.Words20), Raw80: slices.Clone(g.Raw80),
			Words3c: slices.Clone(g.Words3c), F1c: g.F1c, F40: remap(g.F40), F44: remap(g.F44)}, actors: g.Actors})
	}
	return out
}

// cityGroupsOver is the one live group reader: it builds live groups from
// loaded ones, naming each actor's member through byActor, the actor
// reference to party member table each source supplies. A member is placed once, in the first group naming
// it. A group the file lists with no actor is kept; a group whose actors none
// resolves is dropped.
func cityGroupsOver(loaded []loadedPlayerGroup, byActor map[uint16]string) []cityLiveGroup {
	var out []cityLiveGroup
	placed := map[string]bool{}
	for _, g := range loaded {
		live := cityLiveGroup{Payload: g.payload}
		for _, a := range g.actors {
			if id, ok := byActor[a]; ok && !placed[id] {
				placed[id] = true
				live.Members = append(live.Members, id)
			}
		}
		if len(live.Members) != 0 || len(g.actors) == 0 {
			out = append(out, live)
		}
	}
	return out
}
