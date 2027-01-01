package game

import (
	"maps"
	"slices"

	"againrom/pkg/data"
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

func (h townHands) waiting(k keptHolder) *mapload.PartyMember {
	if _, own := h.member(k); own {
		return nil
	}
	links, latest := (campaignHeroes{records: h.guest}).links()
	if g := latest[k.Member]; g != nil {
		return g.member
	}
	for _, g := range links {
		if k.Guest != "" && g.member != nil && guestKey(g.mission.Mod, g.mission.Key) == k.Guest {
			return g.member
		}
	}
	return nil
}

func guestKey(id, key string) string { return id + "/" + key }

// member is the holder's place in the party, else the first hero's; own is
// false for the latter.
func (h townHands) member(k keptHolder) (i int, own bool) {
	i = slices.IndexFunc(h.s.Carried, func(p mapload.PartyMember) bool { return holderIs(p, k.Member) })
	return max(i, 0), i >= 0
}

func (h townHands) at(k keptHolder) keptAt {
	if p := h.waiting(k); p != nil {
		return keptAt{who: p.Name}
	}
	if i, _ := h.member(k); i < len(h.s.Carried) {
		return keptAt{who: h.s.Carried[i].Name}
	}
	return keptAt{}
}

func (h townHands) tell(at keptAt, row ui.ModMismatchRow) {
	if row.Kind != ui.ModMismatchMaterial {
		row.Who = at.who
	}
	h.loss.add(row)
}

func (h townHands) itemName(code data.ItemCode) string {
	return asciiLabel([]byte(itemName(code, h.in.Table)), h.in.textSelector())
}

func (h townHands) thing(v keptThing, item sim.ItemStack, slot int) (keptAt, bool) {
	at := h.at(v.keptHolder)
	if p := h.waiting(v.keptHolder); p != nil {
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
	give := func(put func(n *shopController) error) bool { return t.giveMember(i, put) }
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

// giveMember is one change of what member i has, whole or not at all.
func (t *townScreen) giveMember(i int, put func(n *shopController) error) bool {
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

func (h townHands) material(v keptThing, word uint16, next data.ItemCode, slot int) (given, away bool) {
	if p := h.waiting(v.keptHolder); p != nil {
		return remakeMember(p, word, next, v.Count, slot, h.in.Table), false
	}
	i, own := h.member(v.keptHolder)
	if own && h.remake(i, v.Count, word, next, slot) {
		return true, false
	}
	for k := range h.s.Carried {
		if (!own || k != i) && h.remake(k, v.Count, word, next, 0) {
			return true, false
		}
	}
	return false, false
}

// remake makes anew up to count things of member i that stand as word: the one
// in slot, else those of his pack, then those he wears in slot order.
func (h townHands) remake(i int, count uint32, word uint16, next data.ItemCode, slot int) bool {
	t := detachedShop(h.s, h.in)
	t.shopMember, t.detachedHolder = i, true
	form := func(it sim.ItemInstance) (sim.ItemInstance, bool) {
		if it.Code != word || it.Own != 0 {
			return it, false
		}
		it.ObjectID, it.NativeRecord = 0, nil
		it = remadeItem(it, next, h.in.Table)
		if home := h.s.partyItems(h.in.Table); home.profile.kept != nil {
			return home.profile.keptForm(it, h.in.Table)
		}
		return it, true
	}
	worn := func(slot int) bool {
		held, _ := t.shopEquippedItem(i, slot)
		it, ok := form(held)
		return ok && t.giveMember(i, func(n *shopController) error {
			if _, err := n.takeOffOver(n.goods(), slot, false); err != nil {
				return err
			}
			return n.wearOver(n.goods(), slot, -1, func() (ShopItem, error) { return n.goods().bind(shopItemFromInstance(it, 1)) })
		})
	}
	if slot != 0 && worn(slot) {
		return true
	}
	left := count
	for k := 0; k < len(t.shopPackStacks()) && left != 0; k++ {
		st := t.shopPackStacks()[k]
		it, ok := form(st.Instance())
		n := min(left, st.Count)
		if ok && t.giveMember(i, func(s *shopController) error {
			takes := n
			if n == st.Count {
				takes = 1
			}
			for range takes {
				if _, err := s.goods().takePack(k, n == st.Count, true); err != nil {
					return err
				}
			}
			was := s.shopPackIndex()
			s.shopPackOwner().StorePackAt(sim.PackIndexOf(uint32(k)))
			defer func() { s.shopPackOwner().StorePackAt(was) }()
			return s.goods().putPack(shopItemFromInstance(it, int32(n)), true)
		}) {
			left -= n
		}
	}
	for _, slot := range wearSlots(h.s.Carried[i].Positions) {
		if left != 0 && worn(slot) {
			left--
		}
	}
	return left != count
}

func wearSlots(added []sim.Position) (slots []int) {
	for k := range sim.EquipSlots {
		slots = append(slots, k+1)
	}
	for _, p := range added {
		slots = append(slots, p.Slot)
	}
	return slots
}

// remakeMember is townHands.remake for a waiting guest, in each form his record
// states his things in.
func remakeMember(p *mapload.PartyMember, word uint16, next data.ItemCode, count uint32, slot int, t *mapload.Table) (made bool) {
	remake := func(it *sim.ItemInstance) bool {
		if it.Code != word || it.Own != 0 {
			return false
		}
		*it = remadeItem(*it, next, t)
		made = true
		return true
	}
	worn := []*[sim.EquipSlots]sim.ItemInstance{&p.WornItems}
	codes, weapons := []*[sim.EquipSlots]uint16{&p.Worn}, []*data.Weapon{p.Weapon}
	if c := p.Carry; c != nil {
		worn, codes = append(worn, &c.EquippedItems), append(codes, &c.Equipped)
	}
	if h := p.OriginalHuman; h != nil {
		worn, weapons = append(worn, &h.Equipment), append(weapons, h.Weapon)
	}
	wear := func(slot int) bool {
		for i := range p.Positions {
			if p.Positions[i].Slot == slot && remake(&p.Positions[i].Item) {
				return true
			}
		}
		if slot < 1 || slot > sim.EquipSlots {
			return false
		}
		done := false
		for _, items := range worn {
			done = remake(&items[slot-1]) || done
		}
		for _, list := range codes {
			if done && list[slot-1] == word {
				list[slot-1] = next.Word()
			}
		}
		for _, w := range weapons {
			if done && slot == 1 && w != nil && w.Code == data.ItemCode(word) {
				w.Code = next
			}
		}
		return done
	}
	if wear(slot) {
		return true
	}
	// The forms state the same things: most is how many one of them had.
	most := uint32(0)
	units := func(items []sim.ItemInstance, list []uint16) ([]sim.ItemInstance, []uint16) {
		items, list = slices.Clone(items), slices.Clone(list)
		left := count
		for i := range items {
			if left != 0 && remake(&items[i]) {
				left--
				if i < len(list) {
					list[i] = next.Word()
				}
			}
		}
		most = max(most, count-left)
		return items, list
	}
	p.CarriedItems, p.Carried = units(p.CarriedItems, p.Carried)
	if h := p.OriginalHuman; h != nil {
		h.Inventory, _ = units(h.Inventory, nil)
	}
	if c := p.Carry; c != nil {
		c.ItemInstances, c.Items = units(c.ItemInstances, c.Items)
		var stacks []sim.ItemStack
		left := count
		for _, st := range c.OrderedStacks {
			rest := st.Clone()
			if n := min(left, st.Count); n != 0 && remake(&st.ItemInstance) {
				left, rest.Count, st.Count = left-n, rest.Count-n, n
				stacks = append(stacks, st)
				if rest.Count == 0 {
					continue
				}
			}
			stacks = append(stacks, rest)
		}
		c.OrderedStacks = stacks
		most = max(most, count-left)
	}
	for _, slot := range wearSlots(p.Positions) {
		if most < count && wear(slot) {
			most++
		}
	}
	return made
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
// on again, and adds what this LOAD took. The memory, the units and the ground
// of a mission, and what units who are no members held, ended with it.
func (src *originalSource) returnToTown(s *CampaignSession, in *InstallResources, loss *modTownLoss) {
	had := s.Town.kept.ended().giveBack(in.Table, loss.mods, townHands{s, in, src.guest, loss})
	inPartyOrder(loss.kept.keyed(s.Carried).Things, s.Carried)
	s.Town.kept = had.with(&loss.kept)
}

// renewTownBooks gives the books of the party the cost and the reach the spells
// have under other mods than the save's.
func (src *originalSource) renewTownBooks(s *CampaignSession, in *InstallResources) error {
	if !src.mods.changed && !src.mods.unmarked {
		return nil
	}
	n, err := s.beginCityBookMutation()
	if err != nil {
		return err
	}
	for i := range n.Carried {
		renewPartyBook(&n.Carried[i], in.Table)
	}
	return s.adoptCityBookMutation(n, in.Table)
}

// thingsIn are the kept things that mean something in mission n, 0 for the
// town: what a member had, and what lay or was carried in n itself.
func (k *keptPart) thingsIn(n int) []keptThing {
	if k == nil {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(k.Things), func(v keptThing) bool { return v.Member == "" && v.Guest == "" && v.Mission != 0 && v.Mission != n })
}

type missionHands struct {
	l     originalLoad
	party []mapload.PartyMember
}

func (h missionHands) place(k keptHolder) (p sim.LoadedPlace, ok bool) {
	ms := h.l.ms
	p.Owner.Kind = sim.SavedOwnerActorPack
	if k.actor != nil {
		p.Owner.Entity = *k.actor
		return p, true
	}
	if i := slices.IndexFunc(h.party, func(m mapload.PartyMember) bool { return holderIs(m, k.Member) }); i >= 0 && i < len(ms.Start.IDs) {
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
		if holderIs(roster[id], member) {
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

// away reports a holder who waits while others play.
func (h missionHands) away(k keptHolder) bool {
	g := h.l.src.guest
	_, here := h.place(k)
	_, latest := (campaignHeroes{records: g}).links()
	return !here && (k.Guest != "" || k.Member != "" && (g != nil && len(g.stash) != 0 || latest[k.Member] != nil))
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
	if row.Kind == ui.ModMismatchWaits || row.Kind == ui.ModMismatchMaterial {
		loss.add(row)
		return
	}
	loss.holders = append(loss.holders, holderLoss{id: at.actor, ground: at.ground, place: backPlace, row: row})
}

func (h missionHands) itemName(code data.ItemCode) string {
	return asciiLabel([]byte(itemName(code, h.l.in.table)), h.l.in.selector)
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

func (h missionHands) material(v keptThing, word uint16, next data.ItemCode, slot int) (given, away bool) {
	ms := h.l.ms
	remake := func(it sim.ItemInstance) sim.ItemInstance { return remadeItem(it, next, h.l.in.table) }
	// One call makes anew the pack's things, or one worn thing where the pack has none.
	all := func(p sim.LoadedPlace) bool {
		left := v.Count
		for n := left; n != 0; left -= n {
			n = ms.World.RemakeLoadedItems(p, word, left, remake)
		}
		return left != v.Count
	}
	p, here := h.place(v.keptHolder)
	if here {
		p.Owner.Slot = uint32(slot)
		if all(p) {
			return true, false
		}
	} else if v.Member != "" {
		return false, true
	}
	for _, id := range ms.Start.IDs {
		q := sim.LoadedPlace{}
		q.Owner.Kind, q.Owner.Entity = sim.SavedOwnerActorPack, id
		_, stands := ms.World.Entity(id)
		if q.Body = !stands; all(q) {
			return true, false
		}
	}
	return false, false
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
// on again: buildings, creatures, things, spells and the values of settings and
// memory.
func (l originalLoad) returnToMission() {
	town, loss := l.src.campaign.town, &l.src.mods.loss
	if loss.mods.on == nil {
		return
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
	buildings := l.returnBuildings(town.kept)
	kept, units := l.returnUnits(town.kept)
	guests, hands := &keptPart{}, missionHands{l, party}
	if kept != nil {
		kept = &keptPart{Things: kept.thingsIn(l.src.campaign.mission), Spells: slices.Clone(kept.Spells), Values: kept.Values}
		guests.Things = cut(&kept.Things, func(v keptThing) bool { return hands.away(v.keptHolder) })
		guests.Spells = cut(&kept.Spells, func(v keptSpell) bool { return hands.away(v.keptHolder) })
	}
	left := kept.giveBack(l.in.table, loss.mods, hands)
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
	town.kept = left.with(guests).with(&keptPart{Units: units, Buildings: buildings})
	if len(rows) == seated || w.SeatLiveSettings(rows) == nil {
		return
	}
	// Values the World does not take start anew.
	for _, v := range rows[seated:] {
		loss.add(resetSetting(fields[v.Field].Mod, fields[v.Field].Key))
	}
}

// cut takes the rows that is names out of list: the holders are not here.
func cut[T any](list *[]T, is func(T) bool) (out []T) {
	*list = slices.DeleteFunc(*list, func(v T) bool {
		if is(v) {
			out = append(out, v)
			return true
		}
		return false
	})
	return out
}

func (l *missionLoss) renumbered(things []keptThing, n int) []keptThing {
	things = slices.Clone(things)
	for i := range things {
		l.renumber(&things[i].keptHolder, n)
	}
	return things
}

func (l *missionLoss) renumber(h *keptHolder, n int) {
	if h.Mission != n || h.Unit == nil || h.actor != nil {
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
	placed := town.guest.placedKeys()
	plays := func(h keptHolder) bool {
		return slices.Contains(placed, h.Member) || slices.ContainsFunc(mw.mission.party, func(p mapload.PartyMember) bool { return registryKey(p) == h.Member })
	}
	// The record a person who plays had before is no place of his things.
	waits := func(h keptHolder) bool { return h.Guest == "" || !plays(h) }
	part := keptPart{Spells: slices.DeleteFunc(slices.Clone(l.kept.Spells), func(v keptSpell) bool { return !waits(v.keptHolder) }),
		Units: l.kept.Units, Buildings: l.kept.Buildings}
	held := func(h *keptHolder, id sim.EntityID) {
		h.Mission = n
		if h.Ground != nil {
			return
		}
		if p := mw.missionPartyMember(id); p != nil {
			h.Member, h.who = registryKey(*p), p.Name
		} else if r, ok := mw.mission.state.Start.Roster[id]; ok && slices.Contains(placed, registryKey(r)) {
			h.Member, h.who = registryKey(r), r.Name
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
	part.Things = keptUnion(things, slices.DeleteFunc(slices.Clone(l.kept.Things), func(v keptThing) bool { return !waits(v.keptHolder) }))
	part.nest()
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
