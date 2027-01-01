package sim

import (
	"cmp"
	"encoding/binary"
	"slices"
)

// The operations here work on an unpublished LOAD candidate: they take off it
// what no active mod holds, and put a kept unit back. Only takeUnits also ends
// a step, for the units scripts removed in it.

// LoadedUnit is a unit taken off the candidate, in the form it comes back in,
// with the Group it stood in.
type LoadedUnit struct {
	OutpostMember
	Owner    uint32 `json:",omitempty"`
	Selector uint32 `json:",omitempty"`
}

// TakeLoadedUnits takes units off the map with all that points at them. It is
// no death: no reward, corpse, drop or record of a fall follows. It answers
// the units that lived.
func (w *World) TakeLoadedUnits(ids []EntityID) (out []LoadedUnit) {
	w.takeUnits(ids, func(i int) {
		e := &w.entities[i]
		u := LoadedUnit{OutpostMember: w.memberTemplate(i), Owner: e.Owner, Selector: effectiveGroup(e)}
		if g := w.savedGroupFor(e.ID); g != nil {
			u.Selector = g.Selector
		}
		out = append(out, u)
	})
	return out
}

// takeUnits is TakeLoadedUnits that tells lived each unit that lives, when his
// cast and his effects have ended and he still stands.
func (w *World) takeUnits(ids []EntityID, lived func(i int)) {
	x := unitLeave{way: classGone}
	var gone []EntityID
	for _, id := range ids {
		if x.i, x.id = indexOfEntity(w.entities, id), id; x.i < 0 {
			continue
		}
		w.clearActorCast(x.i)
		for k := len(w.attached) - 1; k >= 0; k-- {
			if w.attached[k].Target == id {
				w.removeAttachedAt(k)
			}
		}
		if lived != nil && w.entities[x.i].Alive() {
			lived(x.i)
		}
		w.takeOffMap(x.i)
		x.apply(w, leaveActor)
		gone = append(gone, id)
	}
	if len(gone) != 0 {
		w.remove(gone, &x)
	}
}

// ReturnLoadedUnit puts u back in its Group, on its cell or the free cell
// nearest to it, under its own number if no other unit, fallen ones too, has
// it. Where others are in that Group now, a unit no map placed gets one to
// itself, and so does each unit an order had grouped: such numbers are given
// anew, and the order of the others stands.
func (w *World) ReturnLoadedUnit(u LoadedUnit) (EntityID, bool) {
	if u.Body == nil {
		return 0, false
	}
	id := u.ID
	if indexOfEntity(w.entities, id) >= 0 ||
		slices.ContainsFunc(w.originalDead, func(d originalDeadRecord) bool { return d.ID == id }) ||
		slices.ContainsFunc(w.currentTerminalActors, func(d CurrentTerminalActor) bool { return d.ID == id }) {
		next, ok := w.NextEntityID()
		if !ok {
			return 0, false
		}
		id = next
	}
	t := u.Clone()
	body := *t.Body
	x, y, off := body.X, body.Y, body.OffMap
	g := w.outpostGroup(u.Owner, u.Selector)
	alone := g != nil && len(g.Members) != 0 && (g.Authored || body.MapUnitID == 0)
	if body.Group, body.CommandGroup = u.Selector, 0; alone {
		body.Group = 0
	}
	id, err := w.createActor(body, t.Carried, t.Worn, x, y, nearestFreeCell(x, y), true,
		actorCreationProfile{reuse: id, keepsID: true, ungrouped: !alone, guards: true, level: w.innLevel(body), hasLevel: true,
			runtimeID: w.mapRuntimeID(uint32(body.MapUnitID))})
	if err != nil {
		return 0, false
	}
	w.dressAdded(id, t.Positions)
	if alone {
		// A Group play makes names its Player by the Slot, whoever stands there.
		g := w.savedGroupFor(id)
		g.Owner.Key, g.Owner.Archive = 0, 0
	} else {
		w.reformOutpostGroup(u.Owner, u.Selector, []EntityID{id})
	}
	i := indexOfEntity(w.entities, id)
	e := &w.entities[i]
	e.setCurrentHealth(min(body.HP, e.MaxHP))
	if off {
		w.takeOffMap(i)
	}
	return id, true
}

// endLoadedCast drops cast c of unit i, who stands where he is.
func (w *World) endLoadedCast(i int, c bookCast) {
	w.clearActorCast(i)
	if c.Phase == bookApproach && !w.castApproachPursues(w.entities[i]) {
		w.standCaster(i, c)
	}
}

func endCastsAtGone(w *World, x *unitLeave) {
	aimed := func(f ActorCast) bool { return !f.AtCell && f.Target == x.id }
	for _, c := range slices.Clone(w.bookCasts) {
		if i := indexOfEntity(w.entities, c.Caster); i >= 0 && (aimed(c.order()) || aimed(c.flight())) {
			w.endLoadedCast(i, c)
		}
	}
	for _, c := range w.ScrollCasts() {
		if i := indexOfEntity(w.entities, c.Caster); i >= 0 && !c.AtCell && c.Target == x.id {
			w.cancelScroll(i)
		}
	}
	for i := range w.entities {
		if e := &w.entities[i]; e.PendingOrder.Kind == PendingActorCast && e.PendingOrder.Target == x.id {
			e.PendingOrder = PendingOrder{}
		}
	}
}

func endOrdersAtGone(w *World, x *unitLeave) {
	for i := range w.entities {
		e := &w.entities[i]
		if e.HeldOrder.Kind == HeldOrderBody && e.HeldOrder.Target == x.id {
			e.HeldOrder = HeldOrder{}
		}
		if e.HasEscortTarget && e.EscortTarget == x.id {
			w.clearEscort(i)
		}
	}
	w.casts = slices.DeleteFunc(slices.Clone(w.casts), func(c scriptCast) bool { return c.AtUnit && c.Target == x.id })
	for i := range w.casts {
		// The number of a unit that has gone may name another.
		if c := &w.casts[i]; c.HasSource && c.Source == x.id {
			c.Source, c.HasSource = 0, false
		}
	}
	w.dropLoadedEffects(func(cellEffect) bool { return false }, func(d spellDelivery) bool {
		return !d.AtCell && d.TargetKind == AttackTargetUnit && d.Target == x.id
	})
}

// dropLoadedEffects ends the areas and the spells in flight that area and shot
// name, without a last blow. The others keep their order.
func (w *World) dropLoadedEffects(area func(cellEffect) bool, shot func(spellDelivery) bool) {
	if !slices.ContainsFunc(w.effects, area) && !slices.ContainsFunc(w.deliveries, shot) {
		return
	}
	order, at := w.CurrentWorldEffectOrder(), map[WorldEffectRef]uint32{}
	var areas, ended []cellEffect
	for i, e := range w.effects {
		if area(e) {
			ended = append(ended, e)
			continue
		}
		at[WorldEffectRef{EffectNativeArea, uint32(i)}] = uint32(len(areas))
		areas = append(areas, e)
	}
	var shots []spellDelivery
	for i, d := range w.deliveries {
		if !shot(d) {
			at[WorldEffectRef{EffectNativeDelivery, uint32(i)}] = uint32(len(shots))
			shots = append(shots, d)
		}
	}
	w.effects, w.deliveries, w.effectOrder = areas, shots, nil
	for _, r := range order {
		if r.Kind == EffectNativeArea || r.Kind == EffectNativeDelivery {
			next, stays := at[r]
			if !stays {
				continue
			}
			r.Index = next
		}
		w.effectOrder = append(w.effectOrder, r)
	}
	w.compactEffectOrder()
	for _, e := range ended {
		w.clearAreaCells(e)
	}
}

// LendLoadedSpells gives the candidate a bare row for each spell of gone, so
// that the readers of a save take what it holds of them. It answers the
// World's own rows for EndLoadedSpells.
func (w *World) LendLoadedSpells(gone uint32) []SpellRule {
	own := w.Spells()
	table := slices.DeleteFunc(w.Spells(), func(r SpellRule) bool { return gone&(1<<r.ID) != 0 })
	for n := uint16(1); n < SpellIDLimit; n++ {
		if gone&(1<<n) != 0 {
			table = append(table, SpellRule{ID: n, School: 1})
		}
	}
	slices.SortStableFunc(table, func(a, b SpellRule) int { return cmp.Compare(a.ID, b.ID) })
	AssignBroughtArms(w.SpellGame(), table)
	w.spells = table
	return own
}

// EndLoadedSpells ends every cast, area, flight and effect of the spells of
// gone without a last blow, each caster standing, and takes the lent rows back.
func (w *World) EndLoadedSpells(gone uint32, own []SpellRule) {
	is := func(id uint16) bool { return id < SpellIDLimit && gone&(1<<id) != 0 }
	for _, c := range slices.Clone(w.bookCasts) {
		if i := indexOfEntity(w.entities, c.Caster); i >= 0 && (is(c.Spell) || is(c.flight().Spell)) {
			w.endLoadedCast(i, c)
		}
	}
	for k := len(w.scrollCasts) - 1; k >= 0; k-- {
		if id, _, ok := itemCastSpell(w.scrollCasts[k].Item); ok && is(id) {
			w.dropLoadedScroll(k)
		}
	}
	for i := range w.entities {
		e := &w.entities[i]
		if is(e.HeldCastSpell) || is(e.AdmittedBookSpell) {
			e.clearHeldCast()
			e.clearAttack()
			e.AdmittedBookSpell = 0
		}
	}
	w.casts = slices.DeleteFunc(slices.Clone(w.casts), func(c scriptCast) bool { return is(uint16(c.Spell)) })
	w.buildingCasters = slices.DeleteFunc(slices.Clone(w.buildingCasters), func(c BuildingCaster) bool { return is(uint16(c.Spell)) })
	w.dropLoadedEffects(func(e cellEffect) bool { return is(e.Spell) }, func(d spellDelivery) bool { return is(d.Rule.ID) })
	w.endSavedSpells(is)
	for k := len(w.attached) - 1; k >= 0; k-- {
		if is(w.attached[k].Spell) {
			w.removeAttachedAt(k)
		}
	}
	for i, b := range w.deadBodies {
		if slices.ContainsFunc(b.Effects, func(e BodyEffect) bool { return is(uint16(e.Spell)) }) {
			w.deadBodies[i].Effects = slices.DeleteFunc(slices.Clone(b.Effects), func(e BodyEffect) bool { return is(uint16(e.Spell)) })
		}
	}
	for i, r := range own {
		if now, ok := w.findSpell(uint32(r.ID)); ok && !is(r.ID) {
			own[i] = now
		}
	}
	w.spells = own
}

// endSavedSpells ends the effects a record of the original game holds. A
// transport goes with the effect it carries.
func (w *World) endSavedSpells(is func(uint16) bool) {
	if w.savedWorldEffects == nil {
		return
	}
	for i := range w.savedWorldEffects.Areas {
		if d := w.savedWorldEffects.Areas[i]; d.Root >= 0 && is(d.Spell) {
			w.retireSavedArea(i)
		}
	}
	if g := w.savedSpellGraph; g != nil {
		dead := func(id uint32) bool { return id != 0 && is(g.Nodes[id-1].Spell) }
		for i, n := range g.Nodes {
			if !n.Retired && (is(n.Spell) || dead(n.Primary) || dead(n.Fallback)) {
				w.retireSavedSpellNode(uint32(i + 1))
			}
		}
		w.retireUnreachableSpellNodes()
		w.refreshSavedSpellGraph()
	}
	if w.effectOrder != nil {
		active := w.currentEffectPopulation()
		w.effectOrder = slices.DeleteFunc(slices.Clone(w.effectOrder), func(r WorldEffectRef) bool { return !slices.Contains(active, r) })
		w.compactEffectOrder()
	}
}

func (w *World) dropLoadedScroll(k int) {
	id := w.scrollCasts[k].Caster
	if !w.destroyScroll(k) {
		w.scrollCasts = slices.Delete(slices.Clone(w.scrollCasts), k, k+1)
	}
	if i := indexOfEntity(w.entities, id); i >= 0 && w.walksToCast(w.entities[i]) {
		w.clearOrder(i)
	}
}

// DropLoadedObject takes item object id, which no pack, hand or sack holds,
// with the scroll cast that reserves it. It names that caster, 0 for none.
func (w *World) DropLoadedObject(id SavedObjectID) (caster EntityID, held bool) {
	for k, c := range w.scrollCasts {
		if id != 0 && c.Item.ObjectID == id {
			w.dropLoadedScroll(k)
			return c.Caster, true
		}
	}
	if w.savedObjects != nil && id != 0 && w.savedObjects.Dispose(id) == nil {
		w.savedObjects.RefreshChildLiveness()
	}
	return 0, false
}

// LoadedStructure is a building taken off the candidate, in the form it comes
// back in: its record, its cells with their ground, its casters, its goods and
// the rows of the script that named it.
type LoadedStructure struct {
	Structure Structure
	Source    SavedStructure
	Cells     []SavedStructureCell `json:",omitempty"`
	Casters   []BuildingCaster     `json:",omitempty"`
	Shop      *ShopStock           `json:",omitempty"`
	Checks    []int                `json:",omitempty"`
	Instants  []int                `json:",omitempty"`
}

func (w *World) loadedStructure(s Structure, source SavedStructure) LoadedStructure {
	out := LoadedStructure{Structure: s, Source: source}
	for _, c := range w.savedStructureCells {
		if c.HasStructure && c.ID == s.ID {
			out.Cells = append(out.Cells, c)
		}
	}
	for _, c := range w.buildingCasters {
		if c.Cell == StructureCellWord(s) {
			out.Casters = append(out.Casters, c)
		}
	}
	if shop, ok := w.ShopStock(s.ID); ok {
		out.Shop = &shop
	}
	if w.script != nil {
		for i, c := range w.script.checks {
			if c.HasStructure && c.Structure == s.ID {
				out.Checks = append(out.Checks, i)
			}
		}
		for i, c := range w.script.instants {
			if c.HasStructure && c.Structure == s.ID {
				out.Instants = append(out.Instants, i)
			}
		}
	}
	return out
}

// TakeLoadedStructures takes buildings off the map: their cells are free, their
// shops and inns are gone, who was inside stands outside, and orders and shots
// at them end. Nothing is ruined, so no trigger of a fall runs, and the script
// names them no more.
func (w *World) TakeLoadedStructures(ids []StructureID) (out []LoadedStructure) {
	gone := func(id StructureID) bool { return slices.Contains(ids, id) }
	for i := range w.entities {
		id := w.entities[i].ID
		if slices.ContainsFunc(w.inn.InnGuests, func(v BuildingVisit) bool { return v.Entity == id && gone(v.Structure) }) ||
			slices.ContainsFunc(w.shops, func(s ShopStock) bool { return gone(s.Structure) && containsID(s.Guests, id) }) {
			w.leaveBuilding(i)
		}
	}
	for _, source := range cloneSavedStructures(w.savedStructures) {
		if i := indexOfStructure(w.structures, source.ID); i >= 0 && gone(source.ID) {
			out = append(out, w.loadedStructure(w.structures[i], source))
		}
	}
	for i := range w.entities {
		e := &w.entities[i]
		if e.HasPendingAttackTarget && e.PendingAttackTargetKind == AttackTargetStructure && gone(StructureID(e.PendingAttackTarget)) {
			e.clearPendingAttack()
		}
		if e.HasAttackTarget && e.AttackTargetKind == AttackTargetStructure && gone(StructureID(e.AttackTarget)) {
			e.clearActiveAttack()
		}
		if at, ok := w.structureUseIndex(e.ID); ok && gone(w.structureUses[at].Structure) {
			w.cancelStructureUse(e.ID)
			w.clearOrder(i)
		}
	}
	w.shops = slices.DeleteFunc(slices.Clone(w.shops), func(s ShopStock) bool { return gone(s.Structure) })
	w.innMap.Sites = slices.DeleteFunc(slices.Clone(w.innMap.Sites), func(s InnSite) bool { return gone(s.Structure) })
	w.dropLoadedEffects(func(cellEffect) bool { return false }, func(d spellDelivery) bool {
		return !d.AtCell && d.TargetKind == AttackTargetStructure && gone(StructureID(d.Target))
	})
	if s := w.savedWorldEffects; s != nil {
		for i := range s.Projectiles {
			if d := &s.Projectiles[i]; !d.Retired && d.TargetStructure && gone(StructureID(d.Target)) {
				d.TargetStructure, d.TargetDetached = false, true
				d.Target = DetachedProjectileTarget
			}
		}
	}
	w.forgetScriptStructures(gone)
	w.freeStructureCells(gone)
	return out
}

// ReturnLoadedStructure puts u back on its cells, its record under key, and
// answers its number. It changes nothing where a building, a unit or a Sack has
// one of the cells now or the record fits this World no more.
func (w *World) ReturnLoadedStructure(u LoadedStructure, key uint32) (StructureID, bool) {
	st, source := u.Structure, cloneSavedStructures([]SavedStructure{u.Source})[0]
	at, taken := slices.BinarySearchFunc(w.structures, st.ID, func(s Structure, id StructureID) int { return cmp.Compare(s.ID, id) })
	if taken && !source.HasAuthored && w.structures[len(w.structures)-1].ID < ^StructureID(0) {
		at, taken = len(w.structures), false
		st.ID = w.structures[at-1].ID + 1
	}
	if taken || !w.hasSavedStructures || key == 0 || len(u.Cells) == 0 && st.Attach != 0 ||
		slices.ContainsFunc(u.Cells, func(c SavedStructureCell) bool { return !w.structureCellFree(st, c.Cell) }) {
		return 0, false
	}
	source.ID, source.SourceKey = st.ID, key
	if source.ArchiveIndex = 0; !source.Class.Generated() {
		w.currentArchiveFields(func(index *archiveIndex) { source.ArchiveIndex = max(source.ArchiveIndex, *index) })
		source.ArchiveIndex++
	}
	if marks := w.runtimeIDMarks(); source.RuntimeID != 0 && marks.Marked(source.RuntimeID) {
		source.RuntimeID = marks.LowestClear()
	}
	for _, s := range w.savedStructures {
		copy(source.Position[8:], s.Position[8:])
	}
	structures := slices.Insert(slices.Clone(w.structures), at, st)
	sources := slices.Insert(cloneSavedStructures(w.savedStructures), at, source)
	cells := slices.DeleteFunc(slices.Clone(w.savedStructureCells), func(c SavedStructureCell) bool {
		return slices.ContainsFunc(u.Cells, func(o SavedStructureCell) bool { return o.Cell == c.Cell })
	})
	for _, c := range u.Cells {
		if old := slices.IndexFunc(w.savedStructureCells, func(o SavedStructureCell) bool { return o.Cell == c.Cell }); old >= 0 {
			c = w.savedStructureCells[old]
		}
		c.ID, c.HasStructure = st.ID, true
		cells = append(cells, c)
	}
	slices.SortFunc(cells, func(a, b SavedStructureCell) int { return cmp.Compare(a.Cell, b.Cell) })
	if validateSavedStructures(structures, sources, cells) != nil {
		return 0, false
	}
	w.structures, w.savedStructures, w.savedStructureCells = structures, sources, cells
	w.rebuildStructureSlots()
	if w.savedCellPlanes != nil {
		for _, sc := range u.Cells {
			w.createSavedCell(sc.Cell)
			c := w.motionCell(sc.Cell)
			binary.LittleEndian.PutUint32(c.Payload[12:], key)
			w.syncSavedStructureCell(*c)
			w.recomputeSavedCell(sc.Cell)
		}
		w.refreshSavedPlaneBlocks()
	} else {
		w.closeStructureCells(st, cells)
	}
	if word := StructureCellWord(st); len(u.Casters) != 0 {
		w.buildingCasters = slices.DeleteFunc(slices.Clone(w.buildingCasters), func(c BuildingCaster) bool { return c.Cell == word })
		w.buildingCasters = append(w.buildingCasters, u.Casters...)
	}
	if u.Shop != nil {
		w.editShop(st.ID, func(s *ShopStock) { s.Town, s.Shelves, s.Refill = u.Shop.Town, u.Shop.Shelves, u.Shop.Refill })
	}
	w.nameScriptStructure(st.ID, u.Checks, u.Instants)
	return st.ID, true
}

// structureCellFree reports that a building of st's footprint may take the
// cell key: nothing is built there, and where it blocks nobody stands or steps
// there and no Sack lies there.
func (w *World) structureCellFree(st Structure, key uint16) bool {
	x, y := keyCell(key)
	if _, inside := w.cellIndex(x, y); !inside {
		return false
	}
	if _, built := w.structureSlots[key]; built {
		return false
	}
	if st.Blocking&footprintBit(st, key) == 0 {
		return true
	}
	for i := range w.entities {
		e := &w.entities[i]
		if counted(e) && e.Domain != DomainAir && (entityCoversCell(e, x, y) || w.claimOf(i).covers(e.ID, x, y)) {
			return false
		}
	}
	return !slices.ContainsFunc(w.sacks, func(s Sack) bool { return s.X == x && s.Y == y })
}

// closeStructureCells writes st's footprint into the block grid of a World
// without cell planes.
func (w *World) closeStructureCells(st Structure, cells []SavedStructureCell) {
	w.grid = slices.Clone(w.grid)
	for _, c := range cells {
		if at, ok := w.cellIndex(keyCell(c.Cell)); ok && c.HasStructure && c.ID == st.ID {
			w.grid[at] = footprintGrid(st, c.Cell, c.BaselineStatic) | w.grid[at]&blockMagicWall
		}
	}
}

// nameScriptStructure gives the rows of the script that lost building id its
// number back.
func (w *World) nameScriptStructure(id StructureID, checks, instants []int) {
	if w.script == nil {
		return
	}
	s := *w.script
	s.checks, s.instants = slices.Clone(s.checks), slices.Clone(s.instants)
	for _, i := range checks {
		if i >= 0 && i < len(s.checks) && !s.checks[i].HasStructure {
			s.checks[i].Structure, s.checks[i].HasStructure = id, true
		}
	}
	for _, i := range instants {
		if i >= 0 && i < len(s.instants) && !s.instants[i].HasStructure {
			s.instants[i].Structure, s.instants[i].HasStructure = id, true
		}
	}
	w.script = &s
}

func (w *World) forgetScriptStructures(gone func(StructureID) bool) {
	if w.script == nil {
		return
	}
	s := *w.script
	s.checks, s.instants = slices.Clone(s.checks), slices.Clone(s.instants)
	for i := range s.checks {
		if c := &s.checks[i]; c.HasStructure && gone(c.Structure) {
			c.Structure, c.HasStructure = 0, false
		}
	}
	for i := range s.instants {
		if c := &s.instants[i]; c.HasStructure && gone(c.Structure) {
			c.Structure, c.HasStructure = 0, false
		}
	}
	w.script = &s
}

func (w *World) freeStructureCells(gone func(StructureID) bool) {
	var cells []SavedStructureCell
	w.savedStructureCells = slices.Clone(w.savedStructureCells)
	for i := range w.savedStructureCells {
		if c := &w.savedStructureCells[i]; c.HasStructure && gone(c.ID) {
			c.ID, c.HasStructure = 0, false
			cells = append(cells, *c)
		}
	}
	for _, s := range w.structures {
		if gone(s.ID) {
			word := StructureCellWord(s)
			w.buildingCasters = slices.DeleteFunc(slices.Clone(w.buildingCasters), func(c BuildingCaster) bool { return c.Cell == word })
		}
	}
	w.structures = slices.DeleteFunc(slices.Clone(w.structures), func(s Structure) bool { return gone(s.ID) })
	w.savedStructures = slices.DeleteFunc(cloneSavedStructures(w.savedStructures), func(s SavedStructure) bool { return gone(s.ID) })
	w.rebuildStructureSlots()
	w.grid = slices.Clone(w.grid)
	for _, sc := range cells {
		if c := w.motionCell(sc.Cell); c != nil {
			binary.LittleEndian.PutUint32(c.Payload[12:], 0)
		}
		if w.savedCellPlanes != nil {
			w.recomputeSavedCell(sc.Cell)
		} else if at, ok := w.cellIndex(keyCell(sc.Cell)); ok {
			w.grid[at] = sc.BaselineStatic&3 | (sc.BaselineStatic&4)<<1 | w.grid[at]&blockMagicWall
		}
	}
	w.refreshSavedPlaneBlocks()
}
