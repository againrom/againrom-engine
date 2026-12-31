package game

import (
	"fmt"
	"maps"
	"slices"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// townHands gives kept things in a restored town, through the shop room's own
// operations, as takeModLoss takes them.
type townHands struct {
	s     *CampaignSession
	in    *InstallResources
	guest *guestMission
	loss  *modTownLoss
}

func (h townHands) waiting(key string) *mapload.PartyMember {
	links, _ := (campaignHeroes{records: h.guest}).links()
	for _, g := range links {
		if key != "" && g.member != nil && guestKey(g.mission.Mod, g.mission.Key) == key {
			return g.member
		}
	}
	return nil
}

func guestKey(id, key string) string { return id + "/" + key }

// member is the holder's place in the party, else the first hero's; own is
// false for the latter.
func (h townHands) member(k keptHolder) (i int, own bool) {
	i = slices.IndexFunc(h.s.Carried, func(p mapload.PartyMember) bool { return k.Member != "" && p.ID == k.Member })
	return max(i, 0), i >= 0
}

func (h townHands) at(k keptHolder) keptAt {
	if p := h.waiting(k.Guest); p != nil {
		return keptAt{who: p.Name}
	}
	if i, _ := h.member(k); i < len(h.s.Carried) {
		return keptAt{who: h.s.Carried[i].Name}
	}
	return keptAt{}
}

func (h townHands) tell(at keptAt, row ui.ModMismatchRow) {
	row.Who = at.who
	h.loss.add(row)
}

func (h townHands) thing(v keptThing, item sim.ItemStack, slot int) (keptAt, bool) {
	at := h.at(v.keptHolder)
	if p := h.waiting(v.Guest); p != nil {
		for range item.Count {
			packLostPosition(p, item.Instance())
		}
		return at, true
	}
	i, own := h.member(v.keptHolder)
	if i >= len(h.s.Carried) {
		return at, false
	}
	it, ok := item.Instance(), true
	if home := h.s.partyItems(h.in.Table); home.profile.kept != nil {
		if it, ok = home.profile.keptForm(it, h.in.Table); !ok {
			return at, false
		}
	}
	t := detachedShop(h.s, h.in)
	t.shopMember, t.detachedHolder = i, true
	give := func(put func(n *shopController) error) bool {
		return t.goods().act(func(n *shopController) (ui.TownAction, error) {
			n.sess.Carried[i].MaterializeHuman()
			if err := put(n); err != nil {
				return ui.TownAction{}, err
			}
			if err := n.checkPackSize(); err != nil {
				return ui.TownAction{}, err
			}
			return ui.TownAction{Info: true}, nil
		}).Info
	}
	unit := shopItemFromInstance(it, int32(item.Count))
	free := own && slot != 0 && item.Count == 1 && !t.shopWears(slot)
	if worn := t.shopWornItemSlots(i); free && slot <= sim.EquipSlots {
		free = worn != nil && mapload.EquipmentDisplacement(slot, mapload.CodeOf(it), *worn, h.in.Table) == 0
	}
	if free && give(func(n *shopController) error {
		return n.wearOver(n.goods(), slot, -1, func() (ShopItem, error) { return n.goods().bind(unit) })
	}) {
		at.worn = true
		return at, true
	}
	// It enters the pack last, so several come back in the order they had.
	return at, give(func(n *shopController) error {
		if was := n.shopPackIndex(); was != 0 {
			n.shopPackOwner().StorePackAt(0)
			defer func() { n.shopPackOwner().StorePackAt(was) }()
		}
		return n.goods().putPack(unit, true)
	})
}

func (h townHands) spell(v keptSpell) (keptAt, bool) {
	i, own := h.member(v.keptHolder)
	if !own {
		return keptAt{}, false
	}
	n, err := h.s.beginCityBookMutation()
	if err != nil {
		return keptAt{}, false
	}
	teachKept(&n.Carried[i], v, h.in.Table)
	if h.s.adoptCityBookMutation(n, h.in.Table) != nil {
		return keptAt{}, false
	}
	return h.at(v.keptHolder), true
}

func teachKept(p *mapload.PartyMember, v keptSpell, t *mapload.Table) {
	if v.Known {
		learnPartySpell(p, v.Spell, t)
	}
	if v.Auto && !p.AutoSpells.Has(v.Spell) {
		p.AutoSpells = sim.AutoSpellsOf(append(p.AutoSpells.IDs(), v.Spell)...)
	}
}

// returnToTown gives the restored town s what its save kept of mods that are
// on again, and adds what this LOAD took. One-mission memory and the spells of
// units who are no members ended with their mission.
func (src *originalSource) returnToTown(s *CampaignSession, in *InstallResources, loss *modTownLoss) {
	had := s.Town.kept
	if had != nil {
		spells := slices.DeleteFunc(slices.Clone(had.Spells), func(v keptSpell) bool { return v.Member == "" })
		had = (&keptPart{Things: had.Things, Spells: spells}).giveBack(in.Table, loss.mods, townHands{s, in, src.guest, loss})
	}
	inPartyOrder(loss.kept.Things, s.Carried)
	s.Town.kept = had.with(&loss.kept)
}

type missionHands struct {
	l     originalLoad
	party []mapload.PartyMember
}

func (h missionHands) place(k keptHolder) (p sim.LoadedPlace, ok bool) {
	ms := h.l.ms
	p.Owner.Kind = sim.SavedOwnerActorPack
	if i := slices.IndexFunc(h.party, func(m mapload.PartyMember) bool { return k.Member != "" && m.ID == k.Member }); i >= 0 && i < len(ms.Start.IDs) {
		p.Owner.Entity, ok = ms.Start.IDs[i], true
	} else if id, held := h.joined(k.Member); held {
		p.Owner.Entity, ok = id, true
	} else if k.Mission == h.l.src.campaign.mission && k.Ground != nil {
		p.Owner.Kind, p.X, p.Y = sim.SavedOwnerSack, k.Ground[0], k.Ground[1]
		return p, true
	} else if k.Mission == h.l.src.campaign.mission && k.Unit != nil {
		p.Owner.Entity, ok = h.l.src.mods.loss.ids[*k.Unit]
	}
	_, stands := ms.World.Entity(p.Owner.Entity)
	p.Body = ok && !stands
	return p, ok
}

// joined is the unit of a person who joined the party in this mission.
func (h missionHands) joined(member string) (sim.EntityID, bool) {
	roster := h.l.ms.Start.Roster
	for _, id := range slices.Sorted(maps.Keys(roster)) {
		if member != "" && roster[id].ID == member {
			return id, true
		}
	}
	return 0, false
}

func handedTo(p sim.LoadedPlace, worn bool) keptAt {
	if p.Owner.Kind == sim.SavedOwnerSack {
		return keptAt{ground: &[2]int32{p.X, p.Y}}
	}
	return keptAt{actor: p.Owner.Entity, worn: worn}
}

func (h missionHands) first() (sim.LoadedPlace, bool) {
	var p sim.LoadedPlace
	if len(h.l.ms.Start.IDs) == 0 {
		return p, false
	}
	p.Owner.Kind, p.Owner.Entity = sim.SavedOwnerActorPack, h.l.ms.Start.IDs[0]
	return p, true
}

func (h missionHands) at(k keptHolder) keptAt {
	p, ok := h.place(k)
	if !ok {
		p, _ = h.first()
	}
	return handedTo(p, false)
}

func (h missionHands) tell(at keptAt, row ui.ModMismatchRow) {
	loss := &h.l.src.mods.loss
	loss.holders = append(loss.holders, holderLoss{id: at.actor, ground: at.ground, place: backPlace, row: row})
}

func (h missionHands) thing(v keptThing, item sim.ItemStack, slot int) (keptAt, bool) {
	w := h.l.ms.World
	if p, ok := h.place(v.keptHolder); ok {
		if item.Count == 1 && !p.Body && p.Owner.Kind != sim.SavedOwnerSack {
			p.Owner.Slot = uint32(slot)
		}
		if worn, ok := w.ReturnLoadedItem(p, item); ok {
			return handedTo(p, worn), true
		}
	}
	p, ok := h.first()
	if ok {
		_, ok = w.ReturnLoadedItem(p, item)
	}
	return handedTo(p, false), ok
}

func (h missionHands) spell(v keptSpell) (keptAt, bool) {
	p, ok := h.place(v.keptHolder)
	if !ok || p.Owner.Kind == sim.SavedOwnerSack {
		return keptAt{}, false
	}
	ms, id := h.l.ms, p.Owner.Entity
	taught := ms.World.ReturnLoadedSpell(id, v.Spell, v.Known, v.Auto)
	// Who waits off the map has his spells in his own record alone.
	if i := slices.Index(ms.Start.IDs, id); i >= 0 && i < len(ms.Party) {
		teachKept(&ms.Party[i], v, h.l.in.table)
		taught = true
	} else if m, held := ms.Start.Roster[id]; held {
		teachKept(&m, v, h.l.in.table)
		ms.Start.Roster[id], taught = m, true
	}
	return handedTo(p, false), taught
}

// returnToMission gives a loaded mission what its save kept of mods that are
// on again: things, spells and the values of settings and memory.
func (l originalLoad) returnToMission() error {
	town, loss := l.src.campaign.town, &l.src.mods.loss
	if loss.mods.on == nil {
		return nil
	}
	party := slices.Clone(l.ms.Party)
	mapload.NameParty(party)
	w := l.ms.World
	// The live rules are bound when the mission opens: a returned thing goes to
	// the added place its mod gives it.
	w.SetPositionRule(func(_ sim.EntityID, item sim.ItemInstance) (string, int) {
		m, _ := mapload.PositionFor(l.in.table, item.Code)
		return m.Position.Key, m.Position.Slot
	})
	defer w.SetPositionRule(nil)
	left := town.kept.giveBack(l.in.table, loss.mods, missionHands{l, party})
	r := w.Rules()
	fields, rows := r.LiveFields(), w.LiveSettings()
	seated := len(rows)
	seat := func(v sim.LiveSetting) {
		if !slices.ContainsFunc(rows, func(o sim.LiveSetting) bool { return o.Actor == v.Actor && o.Field == v.Field }) {
			rows = append(rows, v)
		}
	}
	for _, v := range town.liveValues(r, party, l.ms.Start.IDs, false) {
		if loss.mods.back(fields[v.Field].Mod) {
			seat(v)
		}
	}
	if left != nil {
		var values []keptValue
		for _, v := range left.Values {
			hero, mission := v.Unit != nil, v.Mission == l.src.campaign.mission
			loss.renumber(&v.keptHolder, v.Mission)
			if !mission || hero && v.Unit == nil {
				continue // it ended with its mission or its unit
			}
			if loss.mods.off(v.Mod) {
				values = append(values, v)
				continue
			}
			field, n, ok := recordField(r, v.Mod, v.SettingRecord, true, hero, true)
			if field < 0 {
				loss.add(resetSetting(v.Mod, v.Key))
			}
			row, stands := sim.LiveSetting{Field: field, Value: n}, true
			if hero {
				row.Actor = *v.Unit
				_, stands = w.Entity(row.Actor)
			}
			if ok && stands {
				loss.state(v.Mod)
				seat(row)
			}
		}
		left = (&keptPart{Things: loss.renumbered(left.Things, l.src.campaign.mission), Spells: slices.Clone(left.Spells)}).with(&keptPart{Values: values})
		if left != nil {
			for i := range left.Spells {
				loss.renumber(&left.Spells[i].keptHolder, l.src.campaign.mission)
			}
		}
	}
	town.kept = left
	if len(rows) == seated {
		return nil
	}
	if err := w.SeatLiveSettings(rows); err != nil {
		return fmt.Errorf("kept mod values: %w", err)
	}
	return nil
}

func (l *missionLoss) renumbered(things []keptThing, n int) []keptThing {
	things = slices.Clone(things)
	for i := range things {
		l.renumber(&things[i].keptHolder, n)
	}
	return things
}

func (l *missionLoss) renumber(h *keptHolder, n int) {
	if h.Mission != n || h.Unit == nil {
		return
	}
	if id, ok := l.ids[*h.Unit]; ok {
		h.Unit = &id
	} else {
		h.Unit = nil
	}
}

// keep puts on the town what this LOAD took from mods that are off, each thing
// under the holder mw names now.
func (l *missionLoss) keep(mw *mapWorld, town *Town, n int) {
	var things []keptThing
	part := keptPart{Spells: l.kept.Spells}
	held := func(h *keptHolder, id sim.EntityID) {
		h.Mission = n
		if h.Ground != nil {
			return
		}
		if p := mw.missionPartyMember(id); p != nil {
			h.Member, h.who = p.ID, p.Name
		} else if h.Member == "" {
			h.Unit = &id
		}
	}
	for _, v := range l.holders {
		if v.thing != nil {
			t := *v.thing
			held(&t.keptHolder, v.id)
			things = append(things, t)
		}
		if v.spell != nil {
			s := *v.spell
			held(&s.keptHolder, v.id)
			part.Spells = append(part.Spells, s)
		}
	}
	part.Things = keptUnion(things, l.kept.Things)
	inPartyOrder(part.Things, mw.mission.party)
	entry := map[string][]partySetting{}
	for _, v := range l.live {
		row := partySetting{state: v.state, SettingRecord: v.SettingRecord}
		l.state(v.Mod)
		if v.Mission {
			value := keptValue{keptHolder: keptHolder{Mission: n}, Mod: v.Mod, SettingRecord: v.SettingRecord}
			if v.Actor != nil {
				id, ok := l.ids[*v.Actor]
				if !ok {
					continue
				}
				value.Unit = &id
			}
			part.Values = append(part.Values, value)
			continue
		}
		if v.Actor != nil {
			if id, ok := l.ids[*v.Actor]; ok {
				if p := mw.missionPartyMember(id); p != nil {
					row.Member = liveMember(*p, v.state)
				}
			}
			if row.Member == "" {
				l.add(resetSetting(v.Mod, v.Key))
				continue
			}
		}
		entry[v.Mod] = append(entry[v.Mod], row)
	}
	town.kept = town.kept.with(&part)
	if l.fields {
		town.liveEntry = heldEntry(town.liveEntry, entry, l.mods, mw.mission.party)
	}
}

// heldEntry is the campaign's settings and memory of the mods that went off as
// their mission left them: party's own rows are entry's, and an absent hero's
// stay.
func heldEntry(s modStore[partySetting], entry map[string][]partySetting, mods modPresence, party []mapload.PartyMember) modStore[partySetting] {
	out := modStore[partySetting]{}
	for id, rows := range s {
		out[id] = rows
	}
	for _, id := range mods.absent() {
		rows := slices.DeleteFunc(slices.Clone(out[id]), func(v partySetting) bool {
			return v.Member == "" || slices.ContainsFunc(party, func(p mapload.PartyMember) bool { return liveMember(p, v.state) == v.Member })
		})
		if rows = append(rows, entry[id]...); len(rows) == 0 {
			delete(out, id)
			continue
		}
		slices.SortFunc(rows, compareEntry)
		out[id] = rows
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
