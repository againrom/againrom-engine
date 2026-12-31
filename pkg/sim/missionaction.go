package sim

import (
	"cmp"
	"fmt"
	"math"
	"reflect"
	"slices"
)

// MissionActions are the orders, the attacks and the casts of a World's
// actors. An actor without a row has none.
type MissionActions struct {
	// Units stand in the order of the World's list of orders, those without an
	// order last.
	Units []MissionAction
	// Casters are the lasting effects of each spell somebody cast at a unit, or
	// that name a caster who is none.
	Casters []AttachedEffectCaster
	// Scripts are the casts of the map's script and of buildings that wait for
	// the next step. No record holds one.
	Scripts []ScriptCast
}

// MissionAction is what one actor does: of Actor the attack, the queued
// orders, the retreat, the escort, the patrol, the marks and the order, whose
// Projected bytes are those the command of his record holds otherwise.
type MissionAction struct {
	Actor ActorContinuation
	// Book is his book cast, Flight the cast that runs on after a new order
	// took its place, Use the building he goes to use.
	Book   *BookContinuation
	Flight *ActorCast
	Use    *StructureID
	// Scrolls are the scroll he uses and the one that waits behind it. Such a
	// scroll has left the pack and lies in no record, so the row is its only
	// place and holds the whole item, without the number of the World saved.
	Scrolls []ScrollCast
	// Ring is the patrol ring where the record's is not the order's, Subject
	// the unit an escort order of a loaded save names.
	Ring    []uint16
	Subject *EntityID
	// NoticeCell and NoticeScans are the last blow's cell and age, of an actor
	// without an order.
	NoticeCell  uint16
	NoticeScans uint8
	// Victims are the kinds he killed last.
	Victims []VictimKindCount
}

// MissionActions states what the actors of w do. recorded is the order the
// record of an actor gives.
func (w *World) MissionActions(recorded func(EntityID) SavedActorOrder) *MissionActions {
	all := w.Actions()
	place := func(v ActorContinuation) uint32 {
		if v.Order == nil {
			return math.MaxUint32
		}
		return *v.Order.Ordinal
	}
	slices.SortStableFunc(all.Actors, func(a, b ActorContinuation) int { return cmp.Compare(place(a), place(b)) })
	books := map[EntityID]*BookContinuation{}
	for i := range all.Books {
		books[all.Books[i].Caster] = &all.Books[i]
	}
	uses := map[EntityID]*StructureID{}
	for i := range all.StructureUses {
		uses[all.StructureUses[i].Entity] = &all.StructureUses[i].Structure
	}
	scrolls := map[EntityID][]ScrollCast{}
	for _, c := range all.Scrolls {
		scrolls[c.Caster] = append(scrolls[c.Caster], c.unbound())
	}
	out := &MissionActions{Scripts: all.Scripts}
	for _, v := range all.Actors {
		m := w.missionAction(v, recorded)
		if m.Book = books[v.Entity]; m.Book != nil {
			m.Flight = m.Book.Flight
		}
		m.Use, m.Scrolls = uses[v.Entity], scrolls[v.Entity]
		if !reflect.DeepEqual(m, MissionAction{Actor: ActorContinuation{Entity: v.Entity, ActorState: v.ActorState}}) {
			out.Units = append(out.Units, m)
		}
	}
	for _, c := range all.EffectCasters {
		if !w.EntityAlive(c.Target) {
			continue // the effects of a body end with him
		}
		// The rows of one spell on one unit are told apart by their places.
		if slices.ContainsFunc(all.EffectCasters, func(o AttachedEffectCaster) bool {
			return (o.HasCaster || o.Caster != 0) && o.Target == c.Target && o.Spell == c.Spell
		}) {
			out.Casters = append(out.Casters, c)
		}
	}
	return out
}

// missionAction is the row of the actor v but for his cast and his building.
func (w *World) missionAction(v ActorContinuation, recorded func(EntityID) SavedActorOrder) MissionAction {
	e := w.entities[indexOfEntity(w.entities, v.Entity)]
	m := MissionAction{Actor: ActorContinuation{Entity: v.Entity, ActorState: v.ActorState,
		AttackTarget: v.AttackTarget, AttackTargetKind: v.AttackTargetKind, HasAttackTarget: v.HasAttackTarget,
		PendingAttackTarget: v.PendingAttackTarget, PendingAttackTargetKind: v.PendingAttackTargetKind, HasPendingAttackTarget: v.HasPendingAttackTarget,
		PendingAttackRow: v.PendingAttackRow, ClearPath: v.ClearPath, PendingOrder: v.PendingOrder, AcquirePursuit: v.AcquirePursuit, PursuitIdle: v.PursuitIdle,
		AttackPhase: v.AttackPhase, AttackCountdown: v.AttackCountdown, CastWait: v.CastWait, Retreat: v.Retreat, FlightRun: v.FlightRun,
		TeleportPrepared: v.TeleportPrepared, BlessPrepared: v.BlessPrepared, Summoner: v.Summoner,
		PatrolHeadX: v.PatrolHeadX, PatrolHeadY: v.PatrolHeadY, PatrolTailX: v.PatrolTailX, PatrolTailY: v.PatrolTailY, PatrolLeg: v.PatrolLeg,
		EscortTarget: v.EscortTarget, HasEscortTarget: v.HasEscortTarget, EscortRange: v.EscortRange,
		EscortOrder: v.EscortOrder, EscortTurnPending: v.EscortTurnPending},
		Victims: e.victimKinds.counts()}
	if v.Order == nil {
		m.NoticeCell, m.NoticeScans = e.attackNotice.Cell, e.attackNotice.Scans
	} else {
		o, base, order := w.savedOrder(e.ID), recorded(e.ID), *v.Order
		order.Ordinal, order.AbsentSpellKey = nil, nil
		order.Projected = ProjectedOrderBytes(base.Raw[:], o.Raw[:], func(at int) bool { return at == 8 || at == 9 || at == 0x15 })
		m.Actor.Order = &order
		if !slices.Equal(o.Patrol, base.recordedRing(o.State, o.Authored)) {
			m.Ring = slices.Clone(o.Patrol)
		}
		if o.EscortBound {
			subject := o.EscortTarget
			m.Subject = &subject
		}
	}
	return m
}

// ProjectedOrderBytes are the runs of order bytes at which wire is not world,
// but for the places restored names.
func ProjectedOrderBytes(wire, world []byte, restored func(at int) bool) (runs []ActionOrderBytes) {
	for at := 0; at < len(world); at++ {
		from := at
		for at < len(world) && wire[at] != world[at] && !restored(at) {
			at++
		}
		if at != from {
			runs = append(runs, ActionOrderBytes{At: uint8(from), Wire: slices.Clone(wire[from:at]), World: slices.Clone(world[from:at])})
		}
	}
	return runs
}

// attachedCasters is rows without those whose effect LOAD did not attach: a
// file of an earlier build names the ended effects of bodies too.
func (w *World) attachedCasters(rows []AttachedEffectCaster) (out []AttachedEffectCaster) {
	seen := map[[2]uint32]int{}
	for _, c := range rows {
		key := [2]uint32{uint32(c.Target), uint32(c.Spell)}
		if attachedIndex(w.attached, c.Target, c.Spell, seen[key]) >= 0 {
			seen[key]++
			out = append(out, c)
		}
	}
	return out
}

// recordedRing is the ring the order o of a record gives an order of the code
// state: only a patrol a LOAD read walks one.
func (o SavedActorOrder) recordedRing(state uint32, authored bool) []uint16 {
	if state != uint32(actorStatePatrol) || authored {
		return nil
	}
	return o.Patrol
}

// Remapped is a with each unit under the name ref gives him. A unit without a
// name, or whose order needs one that has none, is left out: he has no order.
func (a MissionActions) Remapped(ref func(id EntityID, structure bool) (EntityID, error)) *MissionActions {
	out := &MissionActions{}
	gone := map[EntityID]EntityID{}
	for _, m := range a.Units {
		if m, err := m.remapped(ref, gone); err == nil {
			out.Units = append(out.Units, m)
		}
	}
	for _, c := range a.Casters {
		var err error
		if c.Target, err = ref(c.Target, false); err != nil {
			continue
		}
		if c.HasCaster {
			if c.Caster, err = ref(c.Caster, false); err != nil {
				c.Caster, c.HasCaster = 0, false
			}
		}
		out.Casters = append(out.Casters, c)
	}
	for _, c := range a.Scripts {
		if one := (ActionContinuations{Scripts: []ScriptCast{c}}); one.RemapActors(ref) == nil {
			out.Scripts = append(out.Scripts, one.Scripts...)
		}
	}
	return out
}

// goneSummoner stands for the first caster no record holds, and the numbers
// below it for the next ones: the creatures of each stay summoned ones and
// count against a limit of their own.
const goneSummoner = EntityID(math.MaxUint32 - 1)

func (m MissionAction) remapped(ref func(id EntityID, structure bool) (EntityID, error), gone map[EntityID]EntityID) (MissionAction, error) {
	summoner := m.Actor.Summoner
	m.Actor.Summoner = nil
	one := ActionContinuations{Actors: []ActorContinuation{m.Actor}, Scrolls: slices.Clone(m.Scrolls)}
	if m.Book != nil {
		book := *m.Book
		book.Flight = m.Flight
		one.Books = []BookContinuation{book}
	}
	if m.Use != nil {
		one.StructureUses = []StructureUse{{Entity: m.Actor.Entity, Structure: *m.Use}}
	}
	if err := one.RemapActors(ref); err != nil {
		return m, err
	}
	m.Actor, m.Scrolls = one.Actors[0], one.Scrolls
	if m.Book != nil {
		m.Book = &one.Books[0]
		m.Flight, m.Book.Flight = m.Book.Flight, nil
	}
	if m.Use != nil {
		m.Use = &one.StructureUses[0].Structure
	}
	named := func(id EntityID) *EntityID {
		to, err := ref(id, false)
		if err != nil {
			return nil
		}
		return &to
	}
	if m.Subject != nil {
		m.Subject = named(*m.Subject)
	}
	if summoner != nil {
		if m.Actor.Summoner = named(*summoner); m.Actor.Summoner == nil {
			name, held := gone[*summoner]
			if !held {
				name = goneSummoner - EntityID(len(gone))
				gone[*summoner] = name
			}
			m.Actor.Summoner = &name
		}
	}
	if m.Actor.Order == nil {
		return m, nil
	}
	order := *m.Actor.Order
	m.Actor.Order = &order
	if order.Strike != nil && order.Strike.Attacker != 0 {
		strike := *order.Strike
		strike.Attacker = 0
		if to := named(order.Strike.Attacker); to != nil {
			strike.Attacker = *to
		}
		if order.Strike = &strike; strike == (SavedStrike{}) {
			order.Strike = nil
		}
	}
	if order.FallenSlot == fallenVictim || order.FallenSlot == fallenSubject {
		if to := named(order.FallenTarget); to != nil {
			order.FallenTarget = *to
		} else {
			order.FallenSlot, order.FallenTarget = 0, 0
		}
	}
	return m, nil
}

// restoreMissionActions gives every actor the order, the attack and the cast
// of his row together, and one without a row none of them, whatever his record
// gave him. recorded is as in MissionActions.
func (w *World) restoreMissionActions(a *MissionActions, recorded func(EntityID) SavedActorOrder) error {
	if recorded == nil {
		return fmt.Errorf("sim: mission orders need the records")
	}
	w.savedGroups = cloneSavedGroups(w.savedGroups)
	w.savedGroups.Orders = nil
	rows := make(map[EntityID]*MissionAction, len(a.Units))
	for i := range a.Units {
		rows[a.Units[i].Actor.Entity] = &a.Units[i]
	}
	if len(rows) != len(a.Units) {
		return fmt.Errorf("sim: two mission orders of one actor")
	}
	for i := range w.entities {
		e := &w.entities[i]
		m := rows[e.ID]
		if m == nil {
			m = &MissionAction{Actor: ActorContinuation{ActorState: e.ActorState}}
		}
		if err := w.restoreAction(e, m.Actor); err != nil {
			return missionRowFault{e.ID, err}
		}
		e.attackNotice = attackNotice{Cell: m.NoticeCell, Scans: m.NoticeScans}
		var err error
		if e.victimKinds, err = victimKindListOf(m.Victims); err != nil {
			return missionRowFault{e.ID, err}
		}
	}
	var books []BookContinuation
	var uses []StructureUse
	for _, m := range a.Units {
		id := m.Actor.Entity
		if indexOfEntity(w.entities, id) < 0 {
			return fmt.Errorf("sim: ordered actor %d is absent", id)
		}
		if err := w.restoreMissionOrder(m, recorded(id)); err != nil {
			return missionRowFault{id, err}
		}
		if m.Book != nil {
			book := *m.Book
			book.Flight = m.Flight
			books = append(books, book)
		}
		if m.Use != nil {
			uses = append(uses, StructureUse{Entity: id, Structure: *m.Use})
		}
		if err := w.restoreMissionScrolls(id, m.Scrolls); err != nil {
			return missionRowFault{id, err}
		}
	}
	if err := savedGroupsFault(w.savedGroups, w.entities, w.originalDead); err != nil {
		return err
	}
	if err := w.restoreBooks(books); err != nil {
		return faultOfOne(w, books, (*World).restoreBooks, func(b BookContinuation) EntityID { return b.Caster }, err)
	}
	if err := w.restoreStructureUses(uses); err != nil {
		return faultOfOne(w, uses, (*World).restoreStructureUses, func(u StructureUse) EntityID { return u.Entity }, err)
	}
	if err := w.restoreEffectCasters(w.attachedCasters(a.Casters)); err != nil {
		return err
	}
	for i := range w.entities {
		e := &w.entities[i]
		if e.HeldOrder.Kind == HeldOrderResidue && !w.residueIdle(e) {
			e.HeldOrder = HeldOrder{}
		}
		if err := cmp.Or(w.actionFault(*e), attackFault(*e)); err != nil {
			return missionRowFault{e.ID, err}
		}
	}
	return nil
}

// restoreMissionScrolls gives actor id the scrolls of his row. LOAD by the
// records gives no thing of a mission a number (DIV-7969), so a scroll in use
// has none either; one that goes back to the pack enters it as any other thing.
func (w *World) restoreMissionScrolls(id EntityID, casts []ScrollCast) error {
	if len(casts) == 0 {
		return nil
	}
	one := *w
	one.scrollCasts = nil
	for _, c := range casts {
		if c.Caster != id {
			return fmt.Errorf("sim: the scroll of another actor")
		}
		one.scrollCasts = append(one.scrollCasts, c.unbound())
	}
	slices.SortStableFunc(one.scrollCasts, scrollOrder)
	if err := one.scrollsFault(); err != nil {
		return err
	}
	w.scrollCasts = slices.DeleteFunc(slices.Clone(w.scrollCasts), func(c ScrollCast) bool { return c.Caster == id })
	for _, c := range one.scrollCasts {
		w.insertScroll(c)
	}
	return nil
}

// endScrollOrders ends the order of each actor who waits for a scroll that is
// not there, as the end of a scroll cast does. An earlier build wrote such files.
func (w *World) endScrollOrders() {
	for i := range w.entities {
		if s := w.orderStateAt(i); w.entities[i].PendingOrder.Kind == PendingScroll && (!s.scrollPending() || s.scrollBegun()) {
			w.savedMotion = cloneActorMotions(w.savedMotion)
			w.clearOrder(i)
			w.entities[i].PendingOrder = PendingOrder{}
		}
	}
}

// faultOfOne finds the row that restore refuses alone; all is the fault of the
// rows together, for where none does.
func faultOfOne[R any](w *World, rows []R, restore func(*World, []R) error, of func(R) EntityID, all error) error {
	for _, r := range rows {
		one := *w
		if err := restore(&one, []R{r}); err != nil {
			return missionRowFault{of(r), err}
		}
	}
	return all
}

// restoreMissionOrder puts the order of m, over the bytes o of his record,
// at the end of the list.
func (w *World) restoreMissionOrder(m MissionAction, o SavedActorOrder) error {
	v := m.Actor.Order
	if v == nil {
		return nil
	}
	o.Entity = m.Actor.Entity
	if err := o.restoreContinuation(v, w.entities); err != nil {
		return err
	}
	if o.Patrol = slices.Clone(o.recordedRing(o.State, o.Authored)); len(m.Ring) != 0 {
		o.Patrol = slices.Clone(m.Ring)
	}
	if m.Subject != nil {
		// A key no unit of this LOAD has binds nobody, and the Group repairs
		// the order.
		if o.EscortTarget = *m.Subject; savedEscortBindingValid(o, w.entities, w.originalDead) {
			o.EscortBound = true
		} else {
			o.EscortTarget = 0
		}
	}
	o.stoodDown = v.StoodDown || !v.NotStoodDown && w.savedGroups.atStandDown(&o)
	w.savedGroups.Orders = append(w.savedGroups.Orders, o)
	return nil
}
