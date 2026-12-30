package game

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/herokind"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
)

// A mission row's adjust changes characters when the mission starts fresh
// (mod.Adjustment). A person on the mission's map takes the change on the
// copy the mission plays: the party that plays (placeParty), and a
// companion placement, met or not (mapload.Table.Adjust). A person of the
// registry who is not on the map takes it on his record when the mission is
// won (adjustRegistry), as a won mission writes its copies back; a mission
// left or restarted leaves every record as it was. A LOAD resumes the copies
// and starts nothing, so it changes no one again.

// adjust is the adjust list of the mission's row: a mod's own mission, a
// replacing row, else a campaign row.
func (id missionIdentity) adjust(k herokind.Kind) []mod.Adjustment {
	for _, m := range []*mod.Mission{id.own, id.replaced, id.campaign} {
		if m != nil {
			out := mod.CloneAdjust(m.ForHero(k).Adjust)
			for i := range out {
				out[i].Mod = m.Mod
			}
			return out
		}
	}
	return nil
}

func givesDocuments(a mod.Adjustment) bool { return len(a.Documents) != 0 }

// Each accepted folder counts before the next grant, even on an unlinked record.
func (row *rowAdjust) give(p *mapload.PartyMember, list []mod.Adjustment, table *mapload.Table) ([]sim.ItemInstance, error) {
	var spill []sim.ItemInstance
	for _, a := range list {
		items, err := adjustMember(p, a, table, row.held...)
		if err != nil {
			return nil, fmt.Errorf("adjust %s: %v", a.Character, err)
		}
		spill = append(spill, items...)
		row.held = append(row.held, items...)
		if givesDocuments(a) {
			row.held = append(row.held, mapload.MemberCarriedItems(*p, table)...)
		}
	}
	return spill, nil
}

// adjustFolders are the folder items of the registers adjustment a gives,
// those whose folder exists already, in p's pack or in elsewhere (the other
// characters, records and ground), left out.
func adjustFolders(p mapload.PartyMember, a mod.Adjustment, table *mapload.Table, elsewhere []sim.ItemInstance) []sim.ItemInstance {
	var out []sim.ItemInstance
	carried := mapload.MemberCarriedItems(p, table)
	for _, g := range a.Documents {
		register, entry, ok := mod.DocumentGift(g)
		if !ok || entry != 0 {
			continue
		}
		folder, ok := mapload.Folder(table, a.Mod, register, 0)
		if !ok || sim.ItemAmong(folder.Code, carried, elsewhere) {
			continue
		}
		out = append(out, mapload.ItemInstanceFromCode(folder.Code, table))
		elsewhere = append(slices.Clone(elsewhere), out[len(out)-1])
	}
	return out
}

// Scan physical holdings separately, including earlier snapshots of a member.
func membersItems(table *mapload.Table, sources ...campaignHeroes) []sim.ItemInstance {
	var out []sim.ItemInstance
	for _, source := range sources {
		for h := range source.walk() {
			m := *h.member()
			out = append(out, mapload.MemberCarriedItems(m, table)...)
			worn := mapload.MemberItemEquipment(m, table)
			for _, item := range sim.Worn(&worn, m.Positions...) {
				out = append(out, item)
			}
		}
	}
	return out
}

// heroKey is the registry key of the main hero of party.
func heroKey(party []mapload.PartyMember) string {
	for h := range (campaignHeroes{party: mapload.OwnParty(party)}).walk() {
		if h.main && h.member().ID != "" {
			return h.member().ID
		}
	}
	return mod.PartyHero
}

func adjustFor(table *mapload.Table, list []mod.Adjustment, key, hero string) (out []mod.Adjustment) {
	for _, a := range list {
		if a.Character == mod.PartyHero {
			if key == hero {
				out = append(out, a)
			}
		} else if c, ok := catalogCharacter(table, a.Character); ok && guestMemberID(c) == key {
			out = append(out, a)
		}
	}
	return out
}

func adjustCaps(table *mapload.Table) (stat, skill int32) {
	return mod.AdjustMost, mapload.TableRules(table).SkillCap()
}

func adjustTo(v mod.AdjustValue, cur, most int32) int32 {
	next := int32(v.N)
	if v.AtLeast {
		return max(cur, min(next, most))
	}
	if v.Add {
		next += cur
		if v.N < 0 {
			most = min(most, mod.AdjustMost)
		}
	}
	return max(1, min(next, most))
}

func trainedMemberSkill(p *mapload.PartyMember, slot int) int32 {
	if trained, ok := mapload.SourceSkills(*p); ok {
		return trained[slot]
	}
	return p.Hero.Skill[slot]
}

// adjustMember changes member p as a says: his statistics, his skills
// through the one skill write (setMemberSkill), and his gear through the one
// wear of a person's cells, the items no cell takes going to the pack. A
// member who keeps an original save's state (mapload.HasSourceActor) takes
// each through that state's own producers: the derive of his source Human,
// the town's wear of an item and the pack write. An item he has no room for
// stays out of him and is answered, for the caller to put on the ground.
func adjustMember(p *mapload.PartyMember, a mod.Adjustment, table *mapload.Table, elsewhere ...sim.ItemInstance) ([]sim.ItemInstance, error) {
	statMost, skillMost := adjustCaps(table)
	source := mapload.HasSourceActor(*p)
	cur := [4]int32{p.Hero.Body, p.Hero.Reaction, p.Hero.Mind, p.Hero.Spirit}
	var set [4]int32
	for i, v := range a.Stats {
		if v.On && (!v.AtLeast || cur[i] < int32(v.N)) {
			set[i] = adjustTo(v, cur[i], statMost)
		}
	}
	switch {
	case set == [4]int32{}:
	case source:
		next, err := mapload.EarnSourceParty(*p, set, [data.SkillSlots]int32{}, mapload.TableRules(table))
		if err != nil {
			return nil, err
		}
		*p = next
	default:
		for i, s := range []*int32{&p.Hero.Body, &p.Hero.Reaction, &p.Hero.Mind, &p.Hero.Spirit} {
			if set[i] != 0 {
				*s = set[i]
			}
		}
		p.RetireOriginalHuman()
		if err := mapload.UpdatePartyLoad(mapload.CloneParty([]mapload.PartyMember{*p})[0], p, table, true, true); err != nil {
			return nil, err
		}
	}
	for i, v := range a.Skills {
		if !v.On {
			continue
		}
		slot := i + 1
		from := p.Hero.Skill[slot]
		raising := v.AtLeast || v.Add && v.N > 0
		if raising {
			from = trainedMemberSkill(p, slot)
		}
		delta := adjustTo(v, from, skillMost) - from
		if raising && delta <= 0 {
			continue
		}
		setMemberSkill(p, slot, p.Hero.Skill[slot]+delta, table)
	}
	for i, v := range a.Experience {
		slot := i + 1
		if !v.On {
			continue
		}
		_, apply, err := memberExperience(*p, table, int64(v.N), int32(slot), tableFiles(table).scriptCompiler)
		if err != nil {
			return nil, err
		}
		if apply != nil {
			apply(p)
			source = mapload.HasSourceActor(*p)
		}
	}
	cells, worn, pack := rowGear(a.RowGear, table)
	// He has no row to build from: the cells the gear names are worn over
	// what he wears, an empty one giving nothing, before its worn items.
	named := map[int]string{}
	for cell, name := range cells {
		if name != "" {
			named[cell] = name
		}
	}
	give := func(cells map[int]string, pack []string) error {
		before := mapload.CloneParty([]mapload.PartyMember{*p})[0]
		var err error
		if source {
			err = wearSourceCells(p, cells, pack, table)
		} else {
			err = mapload.WearPartyCells(p, cells, pack, table, materializeStartingWeapon)
		}
		if err != nil {
			*p = before
		}
		return err
	}
	var out []string
	for _, step := range []struct {
		cells map[int]string
		pack  []string
	}{{named, nil}, {worn, pack}} {
		// Resolve both hands together before sequential equips or single-item retries.
		weapon, shield := step.cells[data.HumanCellWeapon], step.cells[data.HumanCellShield]
		if weapon != "" && shield != "" {
			w, weaponOK := mapload.CheatItem(weapon, table)
			s, shieldOK := mapload.CheatItem(shield, table)
			_, added := mapload.PositionFor(table, s.Code)
			if weaponOK && shieldOK && !added && mapload.WeaponBlocksShield(mapload.CodeOf(w), table) {
				delete(step.cells, data.HumanCellShield)
				step.pack = append([]string{shield}, step.pack...)
			}
		}
		if len(step.cells) == 0 && len(step.pack) == 0 || give(step.cells, step.pack) == nil {
			continue
		}
		// His load refused them together: each item goes on him by itself,
		// and the ones he has no room for come out.
		for _, cell := range slices.Sorted(maps.Keys(step.cells)) {
			if give(map[int]string{cell: step.cells[cell]}, nil) != nil {
				out = append(out, step.cells[cell])
			}
		}
		for _, name := range step.pack {
			if give(nil, []string{name}) != nil {
				out = append(out, name)
			}
		}
	}
	var spill []sim.ItemInstance
	for _, name := range out {
		item, ok := mapload.CheatItem(name, table)
		if !ok {
			return nil, fmt.Errorf("%q is no item of the item tables", name)
		}
		spill = append(spill, item)
	}
	// The register folders go into his pack, each one he has no room for out.
	for _, folder := range adjustFolders(*p, a, table, elsewhere) {
		if next, ok := memberWithMore(*p, []sim.ItemInstance{folder}, table); ok {
			*p = next
			continue
		}
		spill = append(spill, folder)
	}
	return spill, nil
}

// wearSourceCells is WearPartyCells for a member who keeps an original save's
// state: each cell's item worn as the town wears one on him
// (mapload.SourceTownEquipment), the piece it replaces going to his pack, and
// the pack items added through the pack write (memberWithMore).
func wearSourceCells(p *mapload.PartyMember, cells map[int]string, pack []string, table *mapload.Table) error {
	for _, cell := range slices.Sorted(maps.Keys(cells)) {
		item, ok := mapload.CheatItem(cells[cell], table)
		slot, worn := sourceWearSlot(item, table)
		if !ok || !worn {
			return fmt.Errorf("%q cannot be worn", cells[cell])
		}
		next, _, ok := mapload.SourceTownEquipment(*p, table, -1, slot, item, false)
		if !ok {
			return fmt.Errorf("%q cannot be worn", cells[cell])
		}
		if slot == 1 {
			materializeStartingWeapon(&next)
		}
		*p = next
	}
	if len(pack) == 0 {
		return nil
	}
	var items []sim.ItemInstance
	for _, name := range pack {
		item, ok := mapload.CheatItem(name, table)
		if !ok {
			return fmt.Errorf("pack item %q is no item of the item tables", name)
		}
		items = append(items, item)
	}
	next, ok := memberWithMore(*p, items, table)
	if !ok {
		return fmt.Errorf("his load refuses the pack items %v", pack)
	}
	*p = next
	return nil
}

// checkGear refuses gear a mod writes that names no item of the tables: the
// one check of a template's gear and an adjustment's.
func checkGear(table *mapload.Table, cells, worn map[int]string, pack []string) error {
	if err := mapload.CheckAuthoredCells(table, cells); err != nil {
		return err
	}
	if err := mapload.CheckAuthoredCells(table, worn); err != nil {
		return fmt.Errorf("wear %v", err)
	}
	for _, name := range pack {
		if _, ok := mapload.CheatItem(name, table); !ok {
			err := mapload.CheckCharacterCells(table, map[int]string{data.HumanCellWeapon: name})
			if errors.Is(err, mapload.ErrHeldPair) {
				return err
			}
			return fmt.Errorf("%q is no item of the item tables", name)
		}
	}
	return nil
}

// checkAdjust refuses an adjustment of row m that names a character the
// catalog does not hold or an item the item tables do not.
func checkAdjust(table *mapload.Table, m mod.Mission) error {
	for _, a := range m.Adjust {
		if _, ok := catalogCharacter(table, a.Character); !ok && a.Character != mod.PartyHero {
			return fmt.Errorf("adjust: "+missingCharacter, a.Character)
		}
		cells, worn, pack := rowGear(a.RowGear, table)
		if err := checkGear(table, cells, worn, pack); err != nil {
			return fmt.Errorf("adjust: %s: %v", a.Character, err)
		}
		var docs mod.DocumentData
		if table != nil {
			docs = table.Mods.Documents
		}
		for _, g := range a.Documents {
			register, entry, _ := mod.DocumentGift(g)
			r, ok := docs.Register(m.Mod, register)
			if _, held := r.Entry(entry); !ok || entry != 0 && !held {
				return fmt.Errorf("adjust: %s: documents %q names no register or entry of mod %q", a.Character, g, m.Mod)
			}
		}
	}
	return nil
}

// adjustRegistry gives the registry's records the change mission n's row
// makes, at its win, to each person the win does not carry from the map:
// every waiting record whose key is not of party, the party that won; and
// of a guest link's waiting party, each member who did not play it, as a
// waiting record his party takes when it comes back (rejoinWaiting).
func (f *FrontEnd) adjustRegistry(in winInput) error {
	id := f.missionIdentity(in.n)
	list := id.adjust(f.startingHero())
	if len(list) == 0 || f.Town == nil {
		return nil
	}
	return f.adjustRecords(id, list, in)
}

// Adjust waiting keys once.
func (f *FrontEnd) adjustRecords(id missionIdentity, list []mod.Adjustment, in winInput) error {
	g := id.record
	ref := f.Carried
	var waiting []mapload.PartyMember
	stash := id.guest && g.stash != nil
	if stash {
		var err error
		ref, waiting, err = f.waitingRegistry(g.stash, g.previous, g.fallen)
		if err != nil {
			return waitingFailure{err}
		}
	}
	row := rowAdjust{list: list, hero: heroKey(ref)}
	if slices.ContainsFunc(list, givesDocuments) {
		other := campaignHeroes{party: waiting}
		if !stash {
			other = campaignHeroes{records: g}
		}
		row.held = membersItems(f.Table, campaignHeroes{party: in.party}, campaignHeroes{party: ref}, other)
		if in.w != nil {
			for _, actor := range rosterCompanions(in.roster) {
				items, _ := in.w.CarriedItems(actor)
				row.held = append(row.held, items...)
			}
		}
	}
	heroes := campaignHeroes{party: in.party, records: g}
	var town campaignHeroes
	if stash {
		heroes.fallen = g.fallen
		town.waiting = slices.Concat(ref, waiting)
	}
	var records []mapload.PartyMember
	for h := range heroes.walk(town) {
		if h.where == withPlayer || slices.Contains(g.placedKeys(), h.key) || slices.Contains(heroes.fallen, h.key) {
			continue
		}
		a := adjustFor(f.Table, row.list, h.key, row.hero)
		if len(a) == 0 {
			continue
		}
		var p *mapload.PartyMember
		if h.link != nil {
			p = h.link.member
		} else {
			p = h.member()
		}
		if _, err := row.give(p, a, f.Table); err != nil {
			return err
		}
		if h.link == nil {
			records = append(records, *p)
		}
	}
	if len(records) != 0 {
		g.previous = g.withWaiting(g.mission, g.start, records...)
	}
	return nil
}
