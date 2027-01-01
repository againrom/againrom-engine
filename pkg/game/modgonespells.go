package game

import (
	"encoding/json"
	"fmt"
	"iter"
	"maps"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/rules"
	"againrom/pkg/savedclass"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// goneSpells are the numbers a mod can bring a spell of the other game under
// that no row of t is brought under now.
func goneSpells(t *mapload.Table) (mask uint32) {
	game := mapload.SpellGameOf(t)
	for n := 1; n < sim.SpellIDLimit; n++ {
		if rules.SpellBrought(game, n) {
			mask |= 1 << n
		}
	}
	return mask &^ sim.BroughtSpells(game, mapload.SpellRules(t))
}

type townSpells struct {
	game rules.SpellGame
	gone uint32
}

func (s townSpells) forget(p *mapload.PartyMember) (lost uint32) {
	if lost = p.KnownSpells & s.gone; lost != 0 {
		p.Book, p.KnownSpells = p.Book.Forget(p.KnownSpells, lost)
	}
	for _, id := range p.AutoSpells.IDs() {
		if s.gone&(1<<id) != 0 {
			lost |= 1 << id
			p.AutoSpells = p.AutoSpells.Without(id)
		}
	}
	return lost
}

func (s townSpells) keep(loss *modTownLoss, p *mapload.PartyMember) {
	h := keptHolder{Member: p.ID, Mods: loss.mods.absent()}
	for n := uint16(1); n < sim.SpellIDLimit && len(h.Mods) != 0; n++ {
		if known, auto := p.KnownSpells&(1<<n) != 0, p.AutoSpells.Has(n); s.gone&(1<<n) != 0 && (known || auto) {
			loss.kept.Spells = append(loss.kept.Spells, keptSpell{keptHolder: h, Spell: n, Known: known, Auto: auto})
		}
	}
}

func (s townSpells) row(n int, fate ui.ModFate) ui.ModMismatchRow {
	spell, _ := rules.GameSpellOf(s.game, n)
	return ui.ModMismatchRow{Kind: ui.ModMismatchSpell, Fate: fate, What: spell.Name}
}

func (s townSpells) book(mods modPresence, st sim.ItemStack, id uint16) *keptThing {
	thing := newKeptThing(keptHolder{Mods: mods.absent()},
		modMarkItem{Code: st.Code, Row: uint8(data.ItemCode(st.Code).D()), Own: st.Own}, st.ItemInstance, st.Count, 0, "")
	thing.Spell = id
	return &thing
}

// spellFate is kept while a mod the save names is off: it may be the one that
// brings the spell.
func (loss *modTownLoss) spellFate() ui.ModFate {
	if len(loss.mods.absent()) != 0 {
		return ui.ModFateKept
	}
	return ui.ModFateLost
}

func (s townSpells) list(loss *modTownLoss, who string, lost uint32, fate ui.ModFate) {
	for n := 1; n < sim.SpellIDLimit; n++ {
		if lost&(1<<n) != 0 {
			row := s.row(n, fate)
			row.Who = who
			loss.add(row)
		}
	}
}

func (s townSpells) itemSpell(item sim.ItemInstance) uint16 {
	id, ok := item.BookSpell(s.game)
	if !ok {
		id, _, ok = sim.ScrollSpell(item)
	}
	if !ok || id >= sim.SpellIDLimit || s.gone&(1<<id) == 0 {
		return 0
	}
	return id
}

func (s *CampaignSession) forgetGoneSpells(src *originalSource, t *mapload.Table, objects *cityObjectTopology, loss *modTownLoss, restored, baseline []mapload.PartyMember) error {
	if !src.mods.changed {
		return nil
	}
	spells := townSpells{game: mapload.SpellGameOf(t), gone: goneSpells(t)}
	for i, q := range src.quickSpells {
		if q.Spell < sim.SpellIDLimit && spells.gone&(1<<q.Spell) != 0 {
			src.quickSpells[i] = ui.Shortcut{}
		}
	}
	s.quickSpells = src.quickSpells
	fate := loss.spellFate()
	told := map[string]uint32{}
	for h := range (campaignHeroes{party: restored}).walk() {
		p := h.member()
		spells.keep(loss, p)
		lost := spells.forget(p)
		for k, stack := range cityMemberStacks(*p, t) {
			id := spells.itemSpell(stack.ItemInstance)
			if id == 0 || objects == nil {
				continue
			}
			root, err := cityMutationParty(objects, p.ID)
			if err != nil {
				return err
			}
			object := stack.ObjectID
			if k < len(root.Pack) && root.Pack[k] != 0 {
				object = root.Pack[k]
			}
			lost |= 1 << id
			loss.items = append(loss.items, modLostItem{member: p.ID, id: object})
			if fate == ui.ModFateKept {
				thing := spells.book(loss.mods, stack, id)
				thing.Member, thing.at = p.ID, k
				loss.kept.Things = append(loss.kept.Things, *thing)
			}
		}
		spells.list(loss, p.Name, lost, fate)
		told[p.Name] |= lost
	}
	others := [][]mapload.PartyMember{baseline}
	if c := secondOf(s); c != nil {
		others = append(others, c.party)
	}
	for _, party := range others {
		for i := range party {
			spells.list(loss, party[i].Name, spells.forget(&party[i])&^told[party[i].Name], ui.ModFateLost)
		}
	}
	return loss.takeWaitingLoss(src, t, spells, nil)
}

// A won link reports its final member. Its starting party is history. Of a
// member of standing, the party in the mission, the World tells
// (takeGoneSpells).
func (loss *modTownLoss) takeWaitingLoss(src *originalSource, t *mapload.Table, spells townSpells, standing []mapload.PartyMember) error {
	links, _ := (campaignHeroes{records: src.guest}).links()
	for _, g := range links {
		for _, layer := range src.mods.waitingLayers[[2]string{g.mission.Mod, g.mission.Key}] {
			loss.add(layer)
		}
		records := []*mapload.PartyMember{&g.start}
		if g.member != nil {
			records = append(records, g.member)
		}
		for i := range g.rest {
			records = append(records, &g.rest[i])
		}
		for _, p := range records {
			rows := loss
			if g.member != nil && p != g.member {
				rows = &modTownLoss{}
			}
			lost := spells.forget(p)
			next, err := memberWithoutUnits(*p, t, func(item sim.ItemInstance) bool {
				id := spells.itemSpell(item)
				if id == 0 {
					return false
				}
				lost |= 1 << id
				return true
			})
			if err != nil {
				return fmt.Errorf("waiting mission %d, member %q: %w", g.mission.Number, p.Name, err)
			}
			*p = next
			if err := rows.capMember(p, t); err != nil {
				return fmt.Errorf("waiting mission %d: %w", g.mission.Number, err)
			}
			stands := slices.ContainsFunc(standing, func(o mapload.PartyMember) bool {
				return p.ID != "" && o.ID == p.ID || p.StartingHero && o.StartingHero
			})
			// Of a save that states it had no mod, nothing brought the spell.
			if !stands && (len(loss.mods.saw) != 0 || loss.mods.unread) {
				spells.list(rows, p.Name, lost, ui.ModFateLost)
			}
		}
	}
	return nil
}

// takeSavedSpells readies a mission save for a World without the spells: it
// notes those in flight or under way, which the World ends (endGoneSpells),
// drops the orders for the others and lists their books and scrolls with the
// things to take.
func (src *originalSource) takeSavedSpells(doc *sav.DocumentData, spells townSpells) error {
	loss, file := &src.mods.loss, src.missionDocument.Document
	a, err := readCurrentActions(file)
	if err != nil {
		return err
	}
	loss.ending = spells.gone & castingSpells(doc, a, src.mission, src.virtualCasters)
	loss.spells, loss.books = spells, map[int]uint16{}
	for i := range doc.Objects {
		// The engine document alone says where each thing lies.
		if a == nil || doc.Objects[i].Class != "Item" || slices.ContainsFunc(src.mods.gone, func(m modMarkItem) bool { return m.Object == i }) {
			continue
		}
		v, err := savedItemRecord(doc, archiveIndex(i+1))
		if err != nil {
			continue
		}
		if id := spells.itemSpell(v.Value.Instance()); id != 0 {
			loss.books[i], loss.things[i] = id, v.Value
			src.mods.gone = append(src.mods.gone, modMarkItem{Object: i, Code: v.Value.Code})
		}
	}
	gone := func(id uint32) bool { return id < sim.SpellIDLimit && spells.gone&(1<<id) != 0 }
	for i, q := range src.quickSpells {
		if gone(uint32(q.Spell)) {
			src.quickSpells[i] = ui.Shortcut{}
		}
	}
	if s := src.campaign.session; s != nil && s.View != nil && gone(s.View.PressedSpell) {
		s.View.PressedSpell = 0
	}
	for v := range savedOrders(a, src.mission) {
		if v.PendingOrder.IsCastRow() && gone(uint32(v.PendingOrder.Spell)) {
			v.PendingOrder = sim.PendingOrder{}
		}
		if c := v.Current; c != nil && gone(uint32(c.AdmittedBookSpell)) && loss.ending&(1<<c.AdmittedBookSpell) == 0 {
			c.AdmittedBookSpell = 0
		}
	}
	if rows := src.mission; rows != nil {
		for i := range rows.Marks {
			if gone(uint32(rows.Marks[i].Admitted)) {
				rows.Marks[i].Admitted = 0
			}
		}
	}
	// The cast motion plays on, without the sound of its spell.
	mute := func(runs []SnapshotCastRun) {
		for i := range runs {
			if gone(uint32(runs[i].Spell)) {
				run := runs[i]
				runs[i] = SnapshotCastRun{Entity: run.Entity, Left: run.Left, Span: run.Span, Swing: run.Swing, Phase: run.Phase}
			}
		}
	}
	casts := func(c sim.Command) bool {
		switch c.Kind {
		case sim.KindCast:
			return gone(uint32(c.Y))
		case sim.KindCastAt:
			return gone(uint32(c.Spell))
		case sim.KindAutocast:
			return gone(uint32(c.X))
		}
		return false
	}
	if rows := src.mission; rows != nil {
		if rows.Screen != nil {
			mute(rows.Screen.Runs)
		}
		if rows.Waiting != nil {
			rows.Waiting.Orders = slices.DeleteFunc(rows.Waiting.Orders, casts)
		}
	}
	if a == nil {
		return nil
	}
	mute(a.Runs)
	if s := a.Session; s != nil && s.View != nil && gone(s.View.PressedSpell) {
		s.View.PressedSpell = 0
	}
	if a.Pending != nil {
		a.Pending.Commands = slices.DeleteFunc(a.Pending.Commands, func(v currentPendingCommand) bool { return casts(v.Command) })
	}
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return sav.SetNativeActions(&file.State, b)
}

// savedOrders are the orders of units a mission save holds, in its engine
// document and in its rows beside the records.
func savedOrders(a *currentActionData, rows *currentMissionRows) iter.Seq[*sim.ActorContinuation] {
	return func(yield func(*sim.ActorContinuation) bool) {
		var lists [][]sim.ActorContinuation
		if a != nil {
			lists = append(lists, a.Actions.Actors, a.Held)
		}
		for _, list := range lists {
			for i := range list {
				if !yield(&list[i]) {
					return
				}
			}
		}
		if rows == nil || rows.Actions == nil {
			return
		}
		for i := range rows.Actions.Units {
			if !yield(&rows.Actions.Units[i].Actor) {
				return
			}
		}
	}
}

// castingSpells are the spells a mission save holds in flight, at work on a
// unit or a cell, or under way in a unit's hands, and those of its casting
// buildings, which listed are in the records.
func castingSpells(doc *sav.DocumentData, a *currentActionData, rows *currentMissionRows, listed []sav.VirtualCaster) (mask uint32) {
	add := func(id uint32) { mask |= uint32(1) << id }
	for i := range doc.Objects {
		field := "T0C"
		switch doc.Objects[i].Class {
		case savedclass.SpellEffectName, savedclass.PointEffectName, savedclass.AreaEffectName, savedclass.SpellTransportName:
		case savedclass.EffectName:
			field = "E0C"
		default:
			continue
		}
		id, _ := savedStructureValue(&doc.Objects[i], field)
		add(id)
	}
	for v := range savedOrders(a, rows) {
		if c := v.Current; c != nil && (v.AttackPhase == sim.AttackCharging || v.AttackPhase == sim.AttackCasting) {
			add(uint32(c.AdmittedBookSpell))
			add(uint32(c.HeldCastSpell))
		}
	}
	for _, v := range listed {
		add(uint32(v.Spell))
	}
	still := func(scripts []sim.ScriptCast, scrolls []sim.ScrollCast, effects []sim.AttachedEffectCaster, buildings []sim.BuildingCaster) {
		for _, v := range scripts {
			add(uint32(v.Spell))
		}
		for _, v := range scrolls {
			id, _, _ := sim.ScrollSpell(v.Item)
			add(uint32(id))
		}
		for _, v := range effects {
			add(uint32(v.Spell))
		}
		for _, v := range buildings {
			add(uint32(v.Spell))
		}
	}
	if rows != nil {
		still(nil, nil, nil, rows.Casters)
	}
	if rows != nil && rows.Actions != nil {
		for _, v := range rows.Actions.Units {
			if v.Book != nil {
				add(uint32(v.Book.Spell))
			}
			if v.Flight != nil {
				add(uint32(v.Flight.Spell))
			}
			still(nil, v.Scrolls, nil, nil)
		}
		still(rows.Actions.Scripts, nil, rows.Actions.Casters, nil)
	}
	if a == nil {
		return mask
	}
	for _, v := range a.Actions.Books {
		add(uint32(v.Spell))
	}
	still(a.Actions.Scripts, a.Actions.Scrolls, a.Actions.EffectCasters, a.BuildingCasters)
	return mask
}

// takeGoneSpells takes the known and automatic spells of mods that are off from
// every unit of a loaded mission, and the books of the members who wait off the
// map. Whoever is no member keeps his place by his unit.
func (l originalLoad) takeGoneSpells() error {
	ms, loss, t := l.ms, &l.src.mods.loss, l.in.table
	spells := townSpells{game: mapload.SpellGameOf(t), gone: goneSpells(t)}
	if !l.src.mods.changed || spells.gone == 0 {
		return nil
	}
	fate, told := loss.spellFate(), map[sim.EntityID]uint32{}
	tell := func(id sim.EntityID, member string, known uint32, auto sim.AutoSpells) {
		for n := uint16(1); n < sim.SpellIDLimit; n++ {
			k, a := known&(1<<n) != 0, auto.Has(n)
			if spells.gone&^told[id]&(1<<n) == 0 || !k && !a {
				continue
			}
			told[id] |= 1 << n
			v := holderLoss{id: id, place: spellPlace, row: spells.row(int(n), fate)}
			if fate == ui.ModFateKept {
				v.spell = &keptSpell{keptHolder: keptHolder{Member: member, Mods: loss.mods.absent()}, Spell: n, Known: k, Auto: a}
			}
			loss.holders = append(loss.holders, v)
		}
	}
	for _, v := range ms.World.TakeLoadedSpells(spells.gone) {
		tell(v.Entity, "", v.Known, v.Auto)
	}
	seen := map[sim.EntityID]bool{}
	for _, b := range ms.World.DeadBodies() {
		seen[b.ID] = true
	}
	take := func(id sim.EntityID, p *mapload.PartyMember) error {
		known, auto := p.KnownSpells, p.AutoSpells
		spells.forget(p)
		tell(id, p.ID, known, auto)
		if _, stands := ms.World.Entity(id); stands {
			return nil
		}
		for k, st := range cityMemberStacks(*p, t) {
			n := spells.itemSpell(st.ItemInstance)
			if n == 0 || seen[id] {
				continue
			}
			v := holderLoss{id: id, place: packPlace + k, row: spells.row(int(n), fate)}
			if fate == ui.ModFateKept {
				v.thing = spells.book(loss.mods, st, n)
				v.thing.Member = p.ID
			}
			loss.holders = append(loss.holders, v)
		}
		seen[id] = true
		next, err := memberWithoutUnits(*p, t, func(item sim.ItemInstance) bool { return spells.itemSpell(item) != 0 })
		if err != nil {
			return fmt.Errorf("member %q: %w", p.Name, err)
		}
		*p = next
		return nil
	}
	for i, id := range ms.Start.IDs {
		if i < len(ms.Party) {
			if err := take(id, &ms.Party[i]); err != nil {
				return err
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(ms.Start.Roster)) {
		p := ms.Start.Roster[id]
		if err := take(id, &p); err != nil {
			return err
		}
		ms.Start.Roster[id] = p
	}
	return nil
}
