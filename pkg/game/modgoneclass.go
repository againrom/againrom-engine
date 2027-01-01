package game

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"

	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// classSite is one place of a mission save that holds a class number.
type classSite struct {
	building bool
	id, row  int
	// object is the document object that is the unit or the building, else -1.
	object int
	set    func(id, row int)
	// revert gives a transformed unit back the class of its record.
	revert func()
}

// goneClass is a unit or a building of the save whose class no mod brings now.
// Its record holds a class of the base game until it is taken off the map.
type goneClass struct {
	mapload.ModClassName
	building   bool
	id, object int
}

func (g goneClass) label() string {
	return cmp.Or(g.Name, g.Key, strconv.Itoa(g.id))
}

func (g goneClass) row(fate ui.ModFate) ui.ModMismatchRow {
	kind := ui.ModMismatchCreature
	switch {
	case g.Mod == "":
		kind = ui.ModMismatchClass
	case g.building:
		kind = ui.ModMismatchBuilding
	}
	return ui.ModMismatchRow{Kind: kind, Fate: fate, Mod: g.Mod, What: g.label()}
}

// countedRows are rows of which equal ones are told once, with their number.
type countedRows struct {
	order []ui.ModMismatchRow
	n     map[ui.ModMismatchRow]int
}

func (c *countedRows) add(row ui.ModMismatchRow) {
	if c.n == nil {
		c.n = map[ui.ModMismatchRow]int{}
	}
	if c.n[row]++; c.n[row] == 1 {
		c.order = append(c.order, row)
	}
}

func (c *countedRows) tell(loss *modTownLoss) {
	for _, row := range c.order {
		if n := c.n[row]; n > 1 {
			row.What = fmt.Sprintf("%s x%d", row.What, n)
		}
		loss.add(row)
	}
}

func classNow(names map[int]mapload.ModClassName, n mapload.ModClassName) (id, row int, ok bool) {
	for id, v := range names {
		if v.Mod == n.Mod && v.Key == n.Key {
			return id, v.Row, true
		}
	}
	return 0, 0, false
}

// moveClasses gives each class number the one its mod and key have now, and a
// base class to what no mod brings any more, which it lists in classes.
func (l *modMarkLoad) moveClasses(ctx mapload.ModContext, doc *sav.DocumentData, a *currentActionData, rows *currentMissionRows) {
	visitMissionClasses(doc, a, rows, func(s classSite) {
		if s.id == 0 {
			return
		}
		var old, now map[int]mapload.ModClassName
		if n := l.names; n != nil {
			old = n.Units
		}
		if now = ctx.UnitNames; s.building {
			if now = ctx.BuildingNames; l.names != nil {
				old = l.names.Buildings
			}
		}
		name, named := old[s.id]
		if named {
			if id, row, held := classNow(now, name); held {
				if s.row == 0 {
					row = 0
				}
				if id != s.id || row != s.row {
					s.set(id, row)
				}
				return
			}
		} else if _, added := now[s.id]; added {
			if l.names == nil {
				l.loss.numbered()
			}
			return
		} else if ctx.Classes == nil || !ctx.Classes.Missing(s.building, s.id, s.row) {
			return
		}
		if s.revert != nil {
			s.revert()
			return
		}
		if !s.building && ctx.Classes != nil {
			s.set(ctx.Classes.StandIn())
		}
		if s.object >= 0 {
			l.classes = append(l.classes, goneClass{ModClassName: name, building: s.building, id: s.id, object: s.object})
		}
	})
	if a == nil {
		return
	}
	for id, v := range a.Values {
		if t := v.RuntimeType; t != nil && t.Value == int32(t.Wire) {
			v.RuntimeType = nil
			a.Values[id] = v
		}
	}
}

// Missing reports a class number that no installed table has.
func (in originalInstall) Missing(building bool, id, row int) bool {
	return in.missingClass(building, id, row)
}

// StandIn is the first creature of the base game, one with a picture if any has.
func (in originalInstall) StandIn() (id, row int) {
	if in.table == nil || in.table.Units == nil {
		return 0, 0
	}
	var first [2]int
	for row = 1; row < in.table.Units.Len(); row++ {
		if _, added := in.table.Mods.Creatures[row]; added {
			continue
		}
		key, _, ok := data.UnitKeyPair(in.table.Units.EntryParams(row))
		if !ok || key <= 0 {
			continue
		}
		if in.units == nil || in.units.Classes[int32(key)] != nil {
			return int(key), row
		}
		if first[0] == 0 {
			first = [2]int{int(key), row}
		}
	}
	return first[0], first[1]
}

// numberLast gives the units about to leave the highest new numbers and the
// last places: the next LOAD numbers and orders the others alike.
func (r *originalActorRegistry) numberLast(classes []goneClass, objects map[archiveIndex]int) {
	gone := func(b originalActorBinding) bool {
		object, ok := objects[b.Source.ArchiveIndex]
		return ok && slices.ContainsFunc(classes, func(g goneClass) bool { return !g.building && g.object == object })
	}
	var ids []sim.EntityID
	for _, b := range r.actors {
		if b.New {
			ids = append(ids, b.ID)
		}
	}
	stay, leave := []originalActorBinding(nil), []originalActorBinding(nil)
	for _, b := range r.actors {
		if b.New && gone(b) {
			leave = append(leave, b)
		} else {
			stay = append(stay, b)
		}
	}
	r.actors = append(stay, leave...)
	for i := range r.actors {
		if b := &r.actors[i]; b.New {
			b.ID, ids = ids[0], ids[1:]
		}
		r.byOff[r.actors[i].Source.Off] = i
	}
}

// goneMapUnits are the map numbers of the units about to leave that numbered
// names them by.
func (l originalLoad) goneMapUnits(numbered map[uint16]sim.EntityID) map[sim.EntityID]uint16 {
	out, objects := map[sim.EntityID]uint16{}, l.src.archiveObjects()
	for _, g := range l.src.mods.classes {
		for _, b := range l.registry.actors {
			object, named := objects[b.Source.ArchiveIndex]
			if id, ok := numbered[b.Source.MapUnitID]; !g.building && named && object == g.object && ok && id == b.ID {
				out[id] = b.Source.MapUnitID
			}
		}
	}
	return out
}

// objectActors are the units of a loaded mission by their document objects.
func (src *originalSource) objectActors(ms *Mission) map[int]sim.EntityID {
	out := map[int]sim.EntityID{}
	if a := src.campaign.actions; a != nil {
		for _, b := range ms.savedDocument.actorRows() {
			if !b.Retired {
				out[int(b.ObjectIndex)-1] = b.EntityID
			}
		}
		for _, b := range a.Bindings {
			if !b.Structure && !b.Missing {
				id, ok := src.mods.loss.ids[b.ID]
				if !ok {
					id = b.ID
				}
				out[int(b.Object)-1] = id
			}
		}
	} else if ms.actorRegistry != nil {
		objects := src.archiveObjects()
		for _, b := range ms.actorRegistry.actors {
			if object, ok := objects[b.Source.ArchiveIndex]; ok {
				out[object] = b.ID
			}
		}
	}
	return out
}

// archiveObjects are the document's objects by the numbers the file gives them:
// a file numbers the names of its classes too.
func (src *originalSource) archiveObjects() map[archiveIndex]int {
	origins := src.documentOrigins
	if held := src.heldDocument; held != nil {
		origins = held.origins
	}
	out := make(map[archiveIndex]int, len(origins))
	for _, o := range origins {
		out[o.ArchiveIndex] = int(o.ObjectIndex) - 1
	}
	return out
}

// recordPlaces finds the gone things of a file without an engine document by
// the holders its records name.
func (l originalLoad) recordPlaces() {
	doc, loss, w := l.src.populationDocument().whole(), &l.src.mods.loss, l.ms.World
	if doc == nil {
		return
	}
	actors := l.src.objectActors(l.ms)
	code := func(ref archiveIndex) uint16 { return loss.things[int(ref)-1].Code }
	for i := range doc.Objects {
		id, ok := actors[i]
		if !ok {
			continue
		}
		pack, _ := savedObjectRefs(&doc.Objects[i], "Inventory")
		stacks, stands := w.CarriedStacks(id)
		worn, _ := w.EquippedItems(id)
		place := sim.LoadedPlace{Body: !stands}
		place.Owner.Entity = id
		inPack := func(ref archiveIndex, k int) {
			if stands && (k >= len(stacks) || stacks[k].Code != code(ref)) {
				k = slices.IndexFunc(stacks, func(s sim.ItemStack) bool { return s.Code == code(ref) })
			}
			if k >= 0 {
				p := place
				p.Owner.Kind, p.Index = sim.SavedOwnerActorPack, uint32(k)
				loss.remember(ref, p)
			}
		}
		k := 0
		for _, ref := range pack {
			if ref != 0 {
				inPack(ref, k)
				k++
			}
		}
		equipment, err := readSavEquipment(&doc.Objects[i], cityTopologyEquipment, savedObjectRefsGetter(&doc.Objects[i]))
		if err != nil {
			continue
		}
		for slot, ref := range sim.Worn(&equipment.Refs) {
			switch {
			case ref == 0:
			case stands && worn[slot].Code != code(ref):
				inPack(ref, len(stacks))
			default:
				p := place
				p.Owner.Kind, p.Owner.Slot = sim.SavedOwnerActorWorn, uint32(slot+1)
				loss.remember(ref, p)
			}
		}
	}
	if doc.World == nil || len(doc.World.Sacks) != len(l.src.ground) {
		return
	}
	for n, root := range doc.World.Sacks {
		if root == 0 {
			continue
		}
		refs, _ := savedObjectRefs(&doc.Objects[root-1], "Inventory")
		at := l.src.ground[n]
		for _, ref := range refs {
			for _, s := range w.Sacks() {
				if s.X != at.X || s.Y != at.Y || ref == 0 {
					continue
				}
				if k := slices.Index(s.Items, code(ref)); k >= 0 {
					p := sim.LoadedPlace{X: s.X, Y: s.Y}
					p.Owner.Kind, p.Index = sim.SavedOwnerSack, uint32(k)
					for p.Count < int(loss.things[int(ref)-1].Count) && k+p.Count < len(s.Items) && s.Items[k+p.Count] == code(ref) {
						p.Count++
					}
					loss.remember(ref, p)
				}
			}
		}
	}
}

// takeLeftThings takes the things an action had in hand, and those of a file
// without an engine document.
func (l originalLoad) takeLeftThings() error {
	loss := &l.src.mods.loss
	for _, v := range loss.reserved {
		caster, held := l.ms.World.DropLoadedObject(v.id)
		if !held {
			loss.unheld(v.modMarkItem)
			continue
		}
		row, thing := ui.ModMismatchRow{Kind: ui.ModMismatchItemPack, Mod: v.Mod, What: v.label()}, (*keptThing)(nil)
		if loss.mods.off(v.Mod) {
			row.Fate = ui.ModFateKept
			t := newKeptThing(keptHolder{}, v.modMarkItem, v.item, 1, 0, "")
			thing = &t
		}
		loss.holders = append(loss.holders, holderLoss{id: caster, place: packPlace, row: row, thing: thing})
	}
	if len(loss.gone)+len(loss.bare) == 0 {
		return nil
	}
	l.recordPlaces()
	loss.remove(l.ms.World, nil, loss.ids)
	return nil
}

func (l *missionLoss) unheld(m modMarkItem) {
	l.add(ui.ModMismatchRow{Kind: ui.ModMismatchUnheld, Mod: m.Mod, What: m.label()})
}

// endGoneSpells ends what a spell no mod brings now still does, without a last
// blow, and takes the scrolls being read.
func (l originalLoad) endGoneSpells(own []sim.SpellRule) {
	loss, w := &l.src.mods.loss, l.ms.World
	if loss.ending == 0 {
		return
	}
	fate := loss.spellFate()
	for _, c := range w.ScrollCasts() {
		if n := loss.spells.itemSpell(c.Item); n != 0 {
			v := holderLoss{id: c.Caster, place: spellPlace, row: loss.spells.row(int(n), fate)}
			if fate == ui.ModFateKept {
				v.thing = loss.spells.book(loss.mods, sim.StackItem(c.Item, 1), n)
			}
			loss.holders = append(loss.holders, v)
		}
	}
	w.EndLoadedSpells(loss.ending, own)
	for n := 1; n < sim.SpellIDLimit; n++ {
		if loss.ending&(1<<n) != 0 {
			spell, _ := rules.GameSpellOf(loss.spells.game, n)
			loss.add(ui.ModMismatchRow{Kind: ui.ModMismatchCast, What: spell.Name})
		}
	}
}

// takeGoneClasses takes the units and buildings no mod brings now off the map.
func (l originalLoad) takeGoneClasses() error {
	src, ms, w := l.src, l.ms, l.ms.World
	loss := &src.mods.loss
	if len(src.mods.classes) == 0 {
		return nil
	}
	units, buildings := map[sim.EntityID]goneClass{}, map[sim.StructureID]goneClass{}
	var ids []sim.EntityID
	var sources []sim.SavedStructure
	var taken []sim.StructureID
	var told countedRows
	actors := src.objectActors(ms)
	rows, _, _ := w.SavedStructures()
	for _, g := range src.mods.classes {
		if g.building {
			for _, v := range rows {
				if object, err := currentTypedIdentityIndex(src.populationDocument().Document, savedStructureClass(v.Class), v.SourceKey); err == nil && int(object) == g.object+1 {
					buildings[v.ID] = g
					sources, taken = append(sources, v), append(taken, v.ID)
					fate := ui.ModFateLost
					if loss.mods.off(g.Mod) {
						fate = ui.ModFateKept
					}
					told.add(g.row(fate))
				}
			}
			continue
		}
		id, ok := actors[g.object]
		if _, stands := w.Entity(id); ok && stands {
			units[id], ids = g, append(ids, id)
		}
	}
	leaves := func(id sim.EntityID) bool { _, ok := units[id]; return ok }
	if n := len(ms.Start.IDs); n != 0 && !slices.ContainsFunc(ms.Start.IDs, func(id sim.EntityID) bool { return !leaves(id) }) {
		return fmt.Errorf(missionWords(l.in.selector).Text("load.mods.no_party"), units[ms.Start.IDs[0]].label())
	}
	if loss.goal || l.goalNames(leaves, func(id sim.StructureID) bool { _, ok := buildings[id]; return ok }) {
		loss.add(ui.ModMismatchRow{Kind: ui.ModMismatchGoal})
	}
	loss.left = map[sim.EntityID]string{}
	lived := map[sim.EntityID]bool{}
	for _, u := range w.TakeLoadedUnits(ids) {
		lived[u.ID] = true
		g := units[u.ID]
		loss.left[u.ID] = g.label()
		if err := l.leaveParty(&u); err != nil {
			return err
		}
		if loss.mods.off(g.Mod) {
			loss.kept.Units = append(loss.kept.Units, l.keptUnitOf(g, u))
		}
	}
	for _, id := range ids {
		fate := ui.ModFateLost
		if lived[id] && loss.mods.off(units[id].Mod) {
			fate = ui.ModFateKept
		}
		told.add(units[id].row(fate))
	}
	told.tell(&loss.modTownLoss)
	ms.unbindTaken(ids, taken)
	if len(sources) == 0 {
		return nil
	}
	for _, u := range w.TakeLoadedStructures(taken) {
		if g := buildings[u.Structure.ID]; loss.mods.off(g.Mod) {
			loss.kept.Buildings = append(loss.kept.Buildings, keptBuildingOf(g, u, src.campaign.mission, loss.mods.items))
		}
	}
	return retireSavedStructures(ms.savedDocument, sources)
}

// unbindTaken takes the units and buildings off the map out of what the rest of
// the LOAD, the first frame and the next SAVE read of the file: the records of
// the units are retired, as the SAVE does with a unit that left in play. What
// waits or was on the screen loses their rows alone.
func (ms *Mission) unbindTaken(units []sim.EntityID, buildings []sim.StructureID) {
	rows := ms.savedDocument.actorRows()
	for i := range rows {
		rows[i].Retired = rows[i].Retired || slices.Contains(units, rows[i].EntityID)
	}
	stays := func(id sim.EntityID) (sim.EntityID, bool) { return id, !slices.Contains(units, id) }
	ms.waiting, ms.screen = ms.waiting.by(stays), ms.screen.by(stays)
	if app := ms.fileApplication; app != nil {
		for _, id := range units {
			delete(app.ids, uint32(id))
		}
		for _, id := range buildings {
			delete(app.structures, uint32(id))
		}
	}
}

// forgetActors drops the clocks, marks and waiting orders the save holds of
// units that this LOAD took off the map.
func (a *currentActionData) forgetActors(gone map[sim.EntityID]bool) {
	if len(gone) == 0 {
		return
	}
	a.Runs = slices.DeleteFunc(a.Runs, func(r SnapshotCastRun) bool { return gone[r.Entity] })
	a.TargetMarks = slices.DeleteFunc(a.TargetMarks, func(r SnapshotTargetMark) bool { return gone[r.Entity] })
	a.Animation = slices.DeleteFunc(a.Animation, func(r currentAnimationClock) bool { return gone[r.Entity] })
	a.DeathAges = slices.DeleteFunc(a.DeathAges, func(r currentDeathAge) bool { return gone[r.Entity] })
	a.DepartedCharacters = slices.DeleteFunc(a.DepartedCharacters, func(id uint32) bool { return gone[sim.EntityID(id)] })
	if q := a.Pending; q != nil {
		lose := func(b *currentActionBinding) {
			if b != nil && !b.Structure && gone[b.ID] {
				b.Object, b.Missing = 0, true
			}
		}
		for _, c := range q.Commands {
			lose(c.Issuer)
			lose(c.Target)
		}
		for i := range q.Commanded {
			lose(&q.Commanded[i])
		}
	}
}

// goalNames reports a check of the mission's script that names a unit, a Group
// all of whose units leave, or a building that leaves, or that asks for a thing
// one of them has. What a party member has goes to the first hero and stays.
func (l originalLoad) goalNames(unit func(sim.EntityID) bool, building func(sim.StructureID) bool) bool {
	groups := map[uint32]bool{}
	for _, e := range l.ms.World.Entities() {
		group := e.CommandGroup
		if group == 0 {
			group = e.Group
		}
		left, seen := groups[group]
		groups[group] = unit(e.ID) && (left || !seen)
	}
	w := l.ms.World
	asked := func(st sim.ItemStack) bool { return w.ScriptChecksItem(st.Instance()) }
	for _, e := range w.Entities() {
		if !unit(e.ID) || slices.Contains(l.ms.Start.IDs, e.ID) {
			continue
		}
		pack, _ := w.CarriedStacks(e.ID)
		worn, _ := w.EquippedItems(e.ID)
		if slices.ContainsFunc(pack, asked) || slices.ContainsFunc(worn[:], w.ScriptChecksItem) ||
			slices.ContainsFunc(w.Positions(e.ID), func(p sim.Position) bool { return w.ScriptChecksItem(p.Item) }) {
			return true
		}
	}
	for _, s := range w.Structures() {
		if !building(s.ID) {
			continue
		}
		shop, _ := w.ShopStock(s.ID)
		for _, shelf := range shop.Shelves {
			if slices.ContainsFunc(shelf, asked) {
				return true
			}
		}
	}
	for _, c := range w.Script().Checks() {
		if c.HasUnit && unit(c.Unit) || c.HasUnit2 && unit(c.Unit2) || c.HasGroup && groups[c.Group] || c.HasStructure && building(c.Structure) {
			return true
		}
	}
	return false
}

// leaveParty takes u out of the party; what he had goes to the first hero.
func (l originalLoad) leaveParty(u *sim.LoadedUnit) error {
	ms := l.ms
	delete(ms.Start.Roster, u.ID)
	i := slices.Index(ms.Start.IDs, u.ID)
	if i < 0 {
		return nil
	}
	ms.Start.IDs = slices.Delete(slices.Clone(ms.Start.IDs), i, i+1)
	if i < len(ms.Party) {
		if c := l.candidate; c != nil && i < len(c.carried) {
			c.carried = slices.Delete(slices.Clone(c.carried), i, i+1)
		}
		ms.Party = slices.Delete(slices.Clone(ms.Party), i, i+1)
	}
	var p sim.LoadedPlace
	p.Owner.Kind, p.Owner.Entity = sim.SavedOwnerActorPack, ms.Start.IDs[0]
	give := func(it sim.ItemStack) bool {
		if !leavable(it) {
			return false
		}
		_, ok := ms.World.ReturnLoadedItem(p, it)
		return ok
	}
	for slot, it := range u.Worn {
		if give(sim.StackItem(it, 1)) {
			u.Worn[slot] = sim.ItemInstance{}
		}
	}
	u.Positions = slices.DeleteFunc(u.Positions, func(v sim.Position) bool { return give(sim.StackItem(v.Item, 1)) })
	u.Carried = slices.DeleteFunc(u.Carried, give)
	return nil
}

// retireSavedStructures takes the records of gone buildings out of the document
// the next SAVE writes into.
func retireSavedStructures(state *SnapshotSAVDocument, gone []sim.SavedStructure) error {
	if doc := state.whole(); doc == nil || doc.World == nil {
		return nil
	}
	if err := dropStructureBindings(state.Document); err != nil {
		return err
	}
	world, keys := state.Document.World, map[uint32]bool{}
	var roots []archiveIndex
	for _, v := range gone {
		object, err := currentTypedIdentityIndex(state.Document, savedStructureClass(v.Class), v.SourceKey)
		if err != nil {
			return err
		}
		if object != 0 {
			roots, keys[v.SourceKey] = append(roots, object), true
		}
	}
	world.Buildings = slices.DeleteFunc(world.Buildings, func(o archiveIndex) bool { return slices.Contains(roots, o) })
	for i := range world.Cells {
		if keys[world.Cells[i].Building] {
			world.Cells[i].Building = 0
		}
	}
	retired, err := retiredActorClosure(state.Document, roots, nil)
	if err != nil {
		return err
	}
	doc, permutation, err := sav.RetireDocumentData(*state.Document, retired)
	if err != nil {
		return err
	}
	state.Document = &doc
	return remapSavedSackDocument(state, permutation)
}

// keptUnit is a creature of a mod that is off: its place, health, Group and
// things. The rest its class gives it when the mod is on again.
type keptUnit struct {
	keptHolder
	Mod      string `json:"mod"`
	Key      string `json:"key"`
	Name     string `json:"name,omitempty"`
	Owner    uint32 `json:"owner,omitempty"`
	Group    uint32 `json:"group,omitempty"`
	At       [2]int32
	HP, Mana int32
	MapUnit  uint16                           `json:"map_unit,omitempty"`
	Facing   uint8                            `json:"facing,omitempty"`
	OffMap   bool                             `json:"off_map,omitempty"`
	Worn     [sim.EquipSlots]sim.ItemInstance `json:"worn,omitzero"`
	Carried  []sim.ItemStack                  `json:"carried,omitempty"`
	Things   []keptThing                      `json:"things,omitempty"`
	Spells   []keptSpell                      `json:"spells,omitempty"`
}

// keptUnitOf keeps u, a thing of a mod by its key.
func (l originalLoad) keptUnitOf(g goneClass, u sim.LoadedUnit) keptUnit {
	e, items := u.Body, l.src.mods.loss.mods.items
	k := keptUnit{keptHolder: keptHolder{Mission: l.src.campaign.mission, Unit: &u.ID}, Mod: g.Mod, Key: g.Key, Name: g.Name,
		Owner: u.Owner, Group: u.Selector, At: [2]int32{e.X, e.Y}, HP: e.HP, Mana: e.Mana, MapUnit: e.MapUnitID, Facing: e.Facing, OffMap: e.OffMap}
	keep := func(it sim.ItemInstance, count uint32, slot int, place string) bool {
		mark, ok := itemMarkOf(items, it)
		if ok {
			k.Things = append(k.Things, newKeptThing(k.keptHolder, mark, it, count, slot, place))
		}
		return ok
	}
	for slot, it := range u.Worn {
		if !it.Empty() && !keep(it, 1, slot+1, "") {
			k.Worn[slot] = it
		}
	}
	for _, p := range u.Positions {
		if !keep(p.Item, 1, 0, p.Key) {
			k.Carried = append(k.Carried, sim.StackItem(p.Item, 1))
		}
	}
	for _, st := range u.Carried {
		if !keep(st.ItemInstance, st.Count, 0, "") {
			k.Carried = append(k.Carried, st)
		}
	}
	return k
}

// nest puts what this LOAD kept of a kept unit under the unit.
func (part *keptPart) nest() {
	for i := range part.Units {
		u := &part.Units[i]
		his := func(h keptHolder) bool {
			return h.Member == "" && h.Ground == nil && h.Mission == u.Mission && h.Unit != nil && *h.Unit == *u.Unit
		}
		for _, v := range part.Things {
			if his(v.keptHolder) {
				u.Things = append(u.Things, v)
			}
		}
		for _, v := range part.Spells {
			if his(v.keptHolder) {
				u.Spells = append(u.Spells, v)
			}
		}
		part.Things = slices.DeleteFunc(part.Things, func(v keptThing) bool { return his(v.keptHolder) })
		part.Spells = slices.DeleteFunc(part.Spells, func(v keptSpell) bool { return his(v.keptHolder) })
	}
}

// returning are the kept units of this mission whose mod is on again, by their
// place in the kept part.
func (l originalLoad) returning() map[int]keptUnit {
	out := map[int]keptUnit{}
	if c := l.src.campaign; c != nil && c.town != nil && !c.town.kept.empty() {
		for i, v := range c.town.kept.Units {
			if v.Mission == l.src.campaign.mission && l.src.mods.loss.mods.on[v.Mod] {
				out[i] = v
			}
		}
	}
	return out
}

// bindReturning gives the units about to return the numbers a script the LOAD
// binds anew shall name them by.
func (l originalLoad) bindReturning(units map[uint16]sim.EntityID) {
	loss := &l.src.mods.loss
	back := l.returning()
	for _, i := range slices.Sorted(maps.Keys(back)) {
		if v := back[i]; v.MapUnit != 0 {
			if id, free := l.ms.World.NextEntityID(); free {
				l.ms.World.ReserveEntityIDs([]sim.EntityID{id})
				if loss.numbers == nil {
					loss.numbers = map[int]sim.EntityID{}
				}
				loss.numbers[i], units[v.MapUnit] = id, id
			}
		}
	}
}

// returnUnits puts back the kept units whose mod is on again and answers the
// kept part with their things and spells under them, and the units that wait.
// Those of another mission are over.
func (l originalLoad) returnUnits(kept *keptPart) (*keptPart, []keptUnit) {
	if kept.empty() || len(kept.Units) == 0 {
		return kept, nil
	}
	loss := &l.src.mods.loss
	out := &keptPart{Things: slices.Clone(kept.Things), Spells: slices.Clone(kept.Spells), Values: kept.Values}
	var left []keptUnit
	back, stood := l.returning(), l.ms.World.Entities()
	var told countedRows
	defer func() { told.tell(&loss.modTownLoss) }()
	for i, v := range kept.Units {
		if v.Mission != l.src.campaign.mission {
			continue
		}
		if _, on := back[i]; !on {
			left = append(left, v)
			continue
		}
		g := goneClass{ModClassName: mapload.ModClassName{Mod: v.Mod, Key: v.Key, Name: v.Name}}
		class, row, held := classNow(tableModContext(l.in.table).UnitNames, g.ModClassName)
		if !held {
			told.add(g.row(ui.ModFateExpired))
			continue
		}
		if v.MapUnit != 0 && slices.ContainsFunc(stood, func(e sim.Entity) bool {
			return e.MapUnitID == v.MapUnit && e.Owner == v.Owner && (int(e.TypeID) == class || int(e.Class) == class)
		}) {
			told.add(g.row(ui.ModFateReturned)) // another way brought him: he is there once
			continue
		}
		var number *sim.EntityID
		if id, bound := loss.numbers[i]; bound {
			number = &id
		} else if v.MapUnit != 0 {
			number = l.outpostNumber(v.MapUnit)
		}
		stands, ok := l.returnUnit(v, row, number)
		if !ok {
			told.add(ui.ModMismatchRow{Kind: ui.ModMismatchWaits, What: g.label()})
			left = append(left, v)
			continue
		}
		told.add(g.row(ui.ModFateReturned))
		for _, t := range v.Things {
			t.Unit, t.actor = &stands, &stands
			out.Things = append(out.Things, t)
		}
		for _, s := range v.Spells {
			s.Unit, s.actor = &stands, &stands
			out.Spells = append(out.Spells, s)
		}
	}
	return out, left
}

// outpostNumber is the number an Outpost of the map calls unit by.
func (l originalLoad) outpostNumber(unit uint16) *sim.EntityID {
	for _, o := range l.ms.World.Outposts() {
		for _, m := range o.Members {
			if m.Body != nil && m.Body.MapUnitID == unit {
				return &m.ID
			}
		}
	}
	return nil
}

func (l originalLoad) returnUnit(v keptUnit, row int, number *sim.EntityID) (sim.EntityID, bool) {
	c, err := mapload.CreatureOfRow(row, l.in.table, l.src.campaign.difficulty)
	if err != nil {
		return 0, false
	}
	e := c.Actor
	e.X, e.Y, e.HP, e.Mana = v.At[0], v.At[1], v.HP, min(v.Mana, e.MaxMana)
	e.Owner, e.MapUnitID, e.Facing, e.OffMap = v.Owner, v.MapUnit, v.Facing, v.OffMap
	if number == nil {
		if number = v.Unit; number == nil {
			return 0, false
		}
	}
	if _, left := l.src.mods.loss.left[*number]; left {
		// The file's row of a unit this LOAD took off the map keeps his number.
		next, free := l.ms.World.NextEntityID()
		if !free {
			return 0, false
		}
		number = &next
	}
	id, ok := l.ms.World.ReturnLoadedUnit(sim.LoadedUnit{OutpostMember: sim.OutpostMember{ID: *number, Body: &e, Worn: v.Worn, Carried: v.Carried},
		Owner: v.Owner, Selector: v.Group})
	if stands, _ := l.ms.World.Entity(id); ok && stands.SourceBinding.Class != 0 {
		if m := l.ms.ActorManifest; m != nil {
			// The unit he was, under the same number, has left.
			was := func(a SnapshotActor) bool { return a.ID == id }
			m.Actors, m.Departed = slices.DeleteFunc(m.Actors, was), slices.DeleteFunc(m.Departed, was)
		}
		l.ms.enterCreatedActor(id, l.in.table.Units.EntryName(row))
	}
	return id, ok
}
