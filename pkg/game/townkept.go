package game

import (
	"encoding/binary"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// The end-of-mission cull stores the state word +0x50 = 0 and +0x136 = 1 on
// every actor it keeps (SAV-1353); the rest of a kept actor's town state is
// what the mission left. Its Player +0x3d = 0 (SAV-1358) needs no carrier:
// the town Player's constructor holds the same 0.
const (
	cullActorState = 0
	cullActorDone  = 1
)

// An actor built in the town (hire, tavern, AddHero) holds the Unit
// constructor's values at a town STORE: +0x50 = 0x0b, +0x136 = 1 and the
// action-run end +0x138 = 0 (SAV-1353).
const (
	townBuiltState    = siegeHireStateWord
	townBuiltDone     = siegeHireU136
	townBuiltDeadline = 0
)

// townBuiltActor is the carrier of an actor the town built.
func townBuiltActor() *mapload.KeptActor {
	return &mapload.KeptActor{State: townBuiltState, Done: townBuiltDone, Deadline: townBuiltDeadline, Built: true}
}

// holdKillValue makes m hold value, the kill value he had before a lesson
// changed his experience: no lesson computes it (HERO-453, R2-ENGINE-4957). A
// member the town built has his constructor's until then.
func holdKillValue(m *mapload.PartyMember, value int32) {
	k := m.Kept.Clone()
	if k == nil {
		k = townBuiltActor()
	}
	k.KillValue, k.KillValueHeld = value, true
	m.Kept = k
}

// withoutKillValue is k without the value a lesson made it hold, which a
// replay of the lessons does not hold; nil for an actor the town built.
func withoutKillValue(k *mapload.KeptActor) *mapload.KeptActor {
	if k == nil {
		return nil
	}
	out := *k
	out.KillValue, out.KillValueHeld = 0, false
	if reflect.DeepEqual(&out, townBuiltActor()) {
		return nil
	}
	return &out
}

// currentActionRunEnd is the actor's +0x138 now: its current run end, else the
// end an original LOAD read for an actor that has not started a run since.
func currentActionRunEnd(e sim.Entity) uint32 {
	if !e.ActionClock.Known && e.NativeBasis.ScalarIsKnown(sim.ScalarU138) {
		return e.NativeBasis.Scalars[sim.ScalarU138]
	}
	return e.ActionClock.End
}

// carryKeptActors gives each carried member bound to a living actor of the
// ended mission the state that actor holds after the cull. A member the
// mission did not hold keeps the state it had. moved is keptMotions of the
// World before its reset; an actor not in it is read as the reset left him.
func carryKeptActors(world *sim.World, state *SnapshotSAVDocument, carried []mapload.PartyMember, byParty map[string]sim.EntityID, moved missionMotions) error {
	entities := make(map[sim.EntityID]sim.Entity)
	for _, e := range world.Entities() {
		entities[e.ID] = e
	}
	left := newMissionLeavings(world, state)
	if moved.kept != nil {
		left.affected = moved.affected
	}
	for i := range carried {
		id, bound := byParty[carried[i].ID]
		e, live := entities[id]
		if !bound || !live || !e.Alive() {
			continue
		}
		kept := moved.kept[id]
		if kept == nil {
			var err error
			if kept, err = left.motion(e); err != nil {
				return err
			}
		}
		left.members(kept, carried, byParty, entities)
		left.diary(kept, e)
		left.unnamed(kept, e, carried[i])
		carried[i].Kept = kept
	}
	return nil
}

// missionMotions is what keptMotions read, with the actors, fallen ones too,
// an effect stood on.
type missionMotions struct {
	kept     map[sim.EntityID]*mapload.KeptActor
	affected map[sim.EntityID]bool
}

// keptMotions reads what each living actor is doing before the mission's end
// resets him: the original's cull leaves Position, Mover and Order as they
// are (SAV-1353, SAV-1393). An actor whose walk has no saved form is left
// out, so that it holds up no mission's end.
func keptMotions(world *sim.World, state *SnapshotSAVDocument) missionMotions {
	out := missionMotions{kept: map[sim.EntityID]*mapload.KeptActor{}}
	if world == nil {
		return out
	}
	left := newMissionLeavings(world, state)
	out.affected = left.affected
	for _, e := range world.Entities() {
		if !e.Alive() {
			continue
		}
		if kept, err := left.motion(e); err == nil {
			out.kept[e.ID] = kept
		}
	}
	return out
}

// striking is the actors of w the last tick drew in a blow, a shot or a cast.
func (mw *mapWorld) striking(w *sim.World) map[sim.EntityID]bool {
	out := map[sim.EntityID]bool{}
	if mw == nil || w == nil || mw.world != w {
		return out
	}
	for _, e := range w.EntityView() {
		c := mw.casterClass(e.ID)
		out[e.ID] = e.Alive() && (mw.casting(e.ID) || c != nil && e.HasAttackTarget && e.AttackPhase != sim.AttackReady &&
			!e.Turning() && mw.swing[e.ID] < len(c.Anim.AttackTrack))
	}
	return out
}

// missionLeavings is what an ended mission holds of its actors: the imported
// motions, the loaded records, the Orders, the casts, the books' Spells and
// the actor Diaries.
type missionLeavings struct {
	world   *sim.World
	motions map[sim.EntityID]sim.SavedActorMotion
	present bool
	terrain uint32
	records map[sim.EntityID]*sav.DocumentRecordData
	orders  map[sim.EntityID]sim.SavedActorOrder
	diaries map[sim.EntityID]sim.SavedDiary
	books   []sim.BookContinuation
	scrolls []sim.ScrollCast
	// spells are the keys of each actor's book, by slot from 1.
	spells map[sim.EntityID]map[uint8]uint32
	// affected are the actors an effect stands on.
	affected map[sim.EntityID]bool
	// commands are the second game's command blocks.
	commands secondCommandSource
}

func newMissionLeavings(world *sim.World, state *SnapshotSAVDocument) missionLeavings {
	left := missionLeavings{world: world, motions: map[sim.EntityID]sim.SavedActorMotion{}, records: map[sim.EntityID]*sav.DocumentRecordData{},
		orders: map[sim.EntityID]sim.SavedActorOrder{}, diaries: map[sim.EntityID]sim.SavedDiary{},
		spells: map[sim.EntityID]map[uint8]uint32{}, affected: map[sim.EntityID]bool{}}
	for _, effect := range world.ActiveEffects() {
		left.affected[effect.Target] = true
	}
	actions := world.Actions()
	left.books, left.scrolls = actions.Books, actions.Scrolls
	if objects := world.SavedObjects(); objects != nil {
		keys := map[sim.SavedObjectID]uint32{}
		for _, spell := range objects.Spells {
			keys[spell.ID] = spell.This
		}
		for _, book := range objects.BookRoots {
			slots := map[uint8]uint32{}
			for at, id := range book.Slots {
				if key := keys[id]; id != 0 && key != 0 {
					slots[uint8(at+1)] = key
				}
			}
			left.spells[book.Entity] = slots
		}
	}
	if world.NativeMovers() {
		left.commands = newSecondCommandSource(world, func(id sim.EntityID) uint32 {
			e, _ := world.Entity(id)
			return e.SourceBinding.Identity
		}, func(id sim.EntityID, slot uint16) uint32 { return left.spells[id][uint8(slot)] })
	}
	motions, _, _, present := world.SavedActorMotions()
	left.present = present
	for _, m := range motions {
		left.motions[m.Entity] = m
	}
	if state != nil && state.Document != nil {
		if state.Document.World != nil {
			left.terrain = state.Document.World.TerrainIdentity
		}
		for _, a := range state.Actors {
			if !a.Retired && a.ObjectIndex != 0 && int(a.ObjectIndex) <= len(state.Document.Objects) {
				left.records[a.EntityID] = &state.Document.Objects[a.ObjectIndex-1]
			}
		}
	}
	_, orders, _ := world.SavedGroups()
	for _, o := range orders {
		left.orders[o.Entity] = o
	}
	for _, d := range world.SavedDiaries() {
		if d.Owner.IsActor() {
			left.diaries[d.Owner.Actor] = d
		}
	}
	return left
}

// motion is the carrier with the actor's Position, Mover, Order and the second
// game's command block. An actor
// no import gave a Position stands on the loaded terrain.
func (l missionLeavings) motion(e sim.Entity) (*mapload.KeptActor, error) {
	kept, err := keptFromMission(l.world, e, l.motions, l.present)
	if err != nil {
		return nil, err
	}
	if _, imported := l.motions[e.ID]; !imported && kept.PositionPresent {
		kept.Position.TerrainKey = l.terrain
	}
	l.order(kept, e)
	l.numbers(kept, e)
	if l.world.NativeMovers() {
		order := kept.Order
		if !kept.OrderPresent {
			order = sim.ConstructorOrder()
		}
		kept.Command = sav.CommandLeft(order[:], l.commands.keep(e))
	}
	return kept, nil
}

// numbers keeps what the cull leaves of the actor's own numbers: his kill
// value, the hand-over mark, the kinds he killed last and, for a Human of the ordinary arithmetic, the
// maxima, which no step of the mission's end derives (PARTY-ENDCULL-026,
// UNIT-351). The end of a standing effect does derive, so its bearer keeps
// none.
func (l missionLeavings) numbers(k *mapload.KeptActor, e sim.Entity) {
	k.HandedOver, k.VictimKinds = e.HandedOver, e.Values().VictimKinds
	source := e.ActorLoad.Source.Class
	if e.Humanoid || source == 2 {
		k.KillValue, k.KillValueHeld = e.XPValue, true
	}
	if e.Humanoid && source == 0 && !l.affected[e.ID] {
		k.HealthMax, k.ManaMax = e.MaxHP, e.MaxMana
	}
}

// order keeps the actor's Order and its word ring (SAV-1353), with the action
// that runs (SAV-1990). The keys of actors that went with the mission stay in
// it as numbers, as the original's stay as pointers (SAV-1991).
func (l missionLeavings) order(k *mapload.KeptActor, e sim.Entity) {
	order := sim.ConstructorOrder()
	raw := [144]byte(order[:144])
	var ring []uint16
	if o, held := l.orders[e.ID]; held {
		o = sim.ProjectActorRetreatOrder(e, l.world.ProjectActorAcquireOrder(e, o))
		raw, ring = o.Raw, o.Patrol
	} else {
		raw = sim.ProjectMotionOrder(raw, e)
	}
	raw = l.action(k, e, raw)
	writeCrossingProgress(raw[:], e)
	copy(order[:], raw[:])
	keepOrder(k, order, ring)
	for slot, key := range l.spells[e.ID] {
		if k.OrderSpell == 0 && key == binary.LittleEndian.Uint32(raw[orderSpellAt:]) {
			k.OrderSpell = slot
		}
	}
}

// orderSpellAt is the Order's Spell key, orderActorKeys its actor keys.
const orderSpellAt = 0x30

var orderActorKeys = [5]uint8{0x0c, 0x10, 0x18, 0x20, 0x28}

// action puts the strike, the pending order or the cast that runs into the
// actor's Order raw and its countdown into k, by the words of a mission SAVE.
func (l missionLeavings) action(k *mapload.KeptActor, e sim.Entity, raw [144]byte) [144]byte {
	le := binary.LittleEndian
	if countdown := worldOrderCountdown(e); e.HasAttackTarget && countdown != 0 {
		k.Timer = uint8(countdown)
	}
	if e.HasAttackTarget && e.Transit == 0 && !e.Turning() && !l.world.ActorMotionActive(e.ID) {
		m, between := l.motions[e.ID], l.world.BetweenStrikes(e)
		if _, progress := strikeWords(e, between, m.Current && m.ActorAction == 0 && raw[9] == 0); !between || raw[9] == 1 {
			raw[9] = progress
		}
	}
	if e.PendingOrder.Kind != sim.PendingNone {
		writePendingWords(raw[:], l.world, e)
	}
	target := func(id sim.EntityID, atCell bool) uint32 {
		if t, held := l.world.Entity(id); atCell {
			return 0
		} else if held && t.SourceBinding.Identity != 0 {
			return t.SourceBinding.Identity
		}
		return le.Uint32(raw[0x28:])
	}
	cast := func(c castOrderWords, spell uint16, remaining uint8) {
		if c.reach = raw[0x14]; c.reach == 0 {
			rule, _ := l.world.Spell(uint32(spell))
			c.reach = rule.MaxRange
		}
		raw = sim.ProjectActorRetreatOrder(e, sim.SavedActorOrder{Raw: c.put(l.world, e, raw)}).Raw
		if !c.armed {
			k.Timer = remaining
		}
	}
	for _, c := range l.books {
		if c.Caster != e.ID {
			continue
		}
		if c.Spell <= sim.BookWireSlots {
			k.OrderSpell = uint8(c.Spell)
		}
		// A refused cast leaves its operands beside the order that runs.
		if c.Phase != sim.BookPhaseRefused {
			cast(castOrderWords{kind: l.world.PendingCastKind(e.ID), step: c.Progress, armed: c.Phase == sim.BookPhaseApproach,
				retain: c.Retained && creatureHoldsSlots(e), repeats: c.Repeats, atCell: c.AtCell, target: target(c.Target, c.AtCell),
				spell: l.spells[e.ID][k.OrderSpell], x: c.X, y: c.Y}, c.Spell, c.Remaining)
		}
	}
	for _, c := range l.scrolls {
		id, _, known := sim.ScrollSpell(c.Item)
		if c.Caster != e.ID || c.Queued || !known {
			continue
		}
		if e.PendingOrder.Kind == sim.PendingScroll && !e.PendingOrder.RowAdmitted {
			continue
		}
		// The Spell of a begun scroll has no key here.
		cast(castOrderWords{kind: sim.CastOrderKind(c.AtCell), atCell: c.AtCell, target: target(c.Target, c.AtCell), x: c.X, y: c.Y}, id, c.Remaining)
	}
	return raw
}

// members names the carried members the kept Order's keys point at, so that
// the town SAVE points at their records there.
func (l missionLeavings) members(k *mapload.KeptActor, carried []mapload.PartyMember, byParty map[string]sim.EntityID, entities map[sim.EntityID]sim.Entity) {
	keepOrderMembers(k, carried, func(i int) uint32 { return entities[byParty[carried[i].ID]].SourceBinding.Identity })
}

func keepOrderMembers(k *mapload.KeptActor, party []mapload.PartyMember, key func(i int) uint32) {
	k.OrderMembers = nil
	if !k.OrderPresent {
		return
	}
	for _, at := range orderActorKeys {
		held := binary.LittleEndian.Uint32(k.Order[at:])
		for i := range party {
			if held != 0 && key(i) == held {
				k.OrderMembers = append(k.OrderMembers, mapload.KeptOrderMember{At: at, ID: party[i].ID})
				break
			}
		}
	}
}

// writeKeptOrderKeys points each kept Order at the records the document holds
// of the members and of the book's Spell it names; every other key stays the
// number it was (SAV-1991).
func writeKeptOrderKeys(doc *sav.DocumentData, party []mapload.PartyMember, actors []archiveIndex) error {
	for i, p := range party {
		if p.Kept == nil || !p.Kept.OrderPresent {
			continue
		}
		r := &doc.Objects[actors[i]-1]
		order, err := savedMotionRaw(r, "U158", 148)
		if err != nil {
			return err
		}
		for _, m := range p.Kept.OrderMembers {
			if at := slices.IndexFunc(party, func(o mapload.PartyMember) bool { return o.ID == m.ID }); at >= 0 {
				key, err := savedStructureValue(&doc.Objects[actors[at]-1], "Identity")
				if err != nil {
					return err
				}
				binary.LittleEndian.PutUint32(order[m.At:], key)
			}
		}
		refs, _ := savedObjectRefs(r, "Spells")
		if slot := int(p.Kept.OrderSpell); slot != 0 && slot <= len(refs) && refs[slot-1] != 0 {
			key, err := savedStructureValue(&doc.Objects[refs[slot-1]-1], "This")
			if err != nil {
				return err
			}
			binary.LittleEndian.PutUint32(order[orderSpellAt:], key)
		}
	}
	return nil
}

// diary keeps the actor's own Diary, when the World holds one for him.
func (l missionLeavings) diary(k *mapload.KeptActor, e sim.Entity) {
	if d, held := l.diaries[e.ID]; held {
		d.Owner = sim.SavedDiaryOwner{}
		k.Diary = &d
	}
}

// unnamed keeps the actor's bytes no evidence names: those the World's basis
// holds, else those of the record the mission was loaded with. The member's
// own Human tails win over both.
func (l missionLeavings) unnamed(k *mapload.KeptActor, e sim.Entity, member mapload.PartyMember) {
	tails, current := currentCityHumanTails(member)
	basis := sim.NativeBasisNow(e)
	record := l.records[e.ID]
	keepUnnamed(k, func(field string, value bool) []byte {
		if value {
			var v uint32
			if record != nil {
				v, _ = savedStructureValue(record, field)
			}
			for slot, name := range nativeScalarFields {
				if name == field && basis.ScalarIsKnown(slot) {
					if v = basis.Scalars[slot]; slot == sim.ScalarT08High {
						v <<= 16
					}
				}
			}
			return binary.LittleEndian.AppendUint32(nil, v)
		}
		held := map[string][]byte{"U114": basis.Base[:], "UD4": basis.Modifier[:], "UA6": basis.Attack[:], "UBE": basis.Defence[:]}[field]
		out := make([]byte, len(held))
		if record != nil {
			if raw, err := savedObjectRaw(record, field, len(held)); err == nil {
				copy(out, raw)
			}
		}
		for at := range out {
			if heldBasisByte(&basis, field, at) {
				out[at] = held[at]
			}
		}
		if current {
			switch field {
			case "UA6":
				copy(out[22:], tails[0][:])
			case "U114":
				copy(out[22:], tails[1][:])
			case "UD4":
				copy(out[40:], tails[2][:])
			}
		}
		return out
	})
}

// keepUnnamed fills the carrier's unnamed bytes from read, which answers the
// record bytes of a field; value marks a dword field. Bytes outside the spans
// savDocumentFallbacks names are cleared.
func keepUnnamed(k *mapload.KeptActor, read func(field string, value bool) []byte) {
	spans := unknownRecordSpans()
	k.Unnamed = nil
	for _, pattern := range slices.Sorted(maps.Keys(spans)) {
		field, value := strings.CutPrefix(pattern, "Human.v.")
		if !value {
			var raw bool
			if field, raw = strings.CutPrefix(pattern, "Human.r."); !raw {
				continue
			}
		}
		from := read(field, value)
		out := make([]byte, len(from))
		for _, span := range spans[pattern] {
			copyUnknownBytes(out, from, span.offsets)
		}
		if slices.ContainsFunc(out, func(b byte) bool { return b != 0 }) {
			k.Unnamed = append(k.Unnamed, mapload.KeptField{Name: field, Bytes: out})
		}
	}
	slices.SortFunc(k.Unnamed, func(a, b mapload.KeptField) int { return strings.Compare(a.Name, b.Name) })
}

// writeKeptUnnamed writes each member's carried unnamed bytes over the spans
// of his constructed record. A member with none keeps what the record holds,
// and his own Human tails stay as the constructor wrote them.
func writeKeptUnnamed(doc *sav.DocumentData, party []mapload.PartyMember, actors map[uint32]archiveIndex) {
	spans := unknownRecordSpans()
	for i, p := range party {
		index := actors[nativeCityIdentity(i)]
		if p.Kept == nil || len(p.Kept.Unnamed) == 0 || index == 0 {
			continue
		}
		r := &doc.Objects[index-1]
		from := sav.DocumentRecordData{Class: r.Class}
		_, tails := currentCityHumanTails(p)
		for _, f := range p.Kept.Unnamed {
			if tails && cityHumanTail[f.Name] {
				continue
			}
			if _, err := savedStructureValue(r, f.Name); err == nil && len(f.Bytes) == 4 {
				from.Values = append(from.Values, sav.DocumentValueData{Name: f.Name, Value: binary.LittleEndian.Uint32(f.Bytes)})
			} else {
				from.Raw = append(from.Raw, sav.DocumentRawData{Name: f.Name, Bytes: f.Bytes})
			}
		}
		graftUnknownRecord(r, &from, spans, nil)
	}
}

// writeTownDiaries gives each member's record the Diary he keeps.
func writeTownDiaries(b *generatedDocumentBuilder, party []mapload.PartyMember, actors []archiveIndex) error {
	for i, p := range party {
		if p.Kept == nil || p.Kept.Diary == nil || b.doc.Objects[actors[i]-1].Class == "Unit" {
			continue
		}
		record, err := sav.ProjectDocumentDiary(mustNewDiaryRecord(0, 0), savDiaryOf(*p.Kept.Diary))
		if err != nil {
			return err
		}
		index, err := b.append(record)
		if err != nil {
			return err
		}
		mustSetRefs(&b.doc.Objects[actors[i]-1], "Diary", []archiveIndex{index})
	}
	return nil
}

// keptDiaries are the Diaries the members of a fresh mission bring from the
// town: the original keeps the actor and his Diary across the join walk, which
// replaces his Mover and Order alone (SAV-1356). A Diary with no entry is the
// constructor's, which the World's start gives to whom it belongs.
func keptDiaries(ms *Mission) []sim.SavedDiary {
	var out []sim.SavedDiary
	for i, p := range ms.Party {
		if i < len(ms.Start.IDs) && p.Kept != nil && p.Kept.Diary != nil && !p.Kept.Diary.Untouched() {
			d := *p.Kept.Diary
			d.Owner = sim.SavedDiaryOwner{Actor: ms.Start.IDs[i]}
			out = append(out, d)
		}
	}
	return out
}

// keepStriking marks each carried member of party the mission left striking.
func keepStriking(carried, party []mapload.PartyMember, ids []sim.EntityID, striking map[sim.EntityID]bool) {
	for i, p := range party {
		if i >= len(ids) || !striking[ids[i]] {
			continue
		}
		if k := slices.IndexFunc(carried, func(m mapload.PartyMember) bool { return m.ID == p.ID }); k >= 0 && carried[k].Kept != nil {
			carried[k].Kept.Striking = true
		}
	}
}

// keptFromMission is the town state of one actor the cull kept: the cull's
// two stores, and the run end, timer byte, Mover and word lists the mission
// left, and the Position it left him at.
func keptFromMission(world *sim.World, e sim.Entity, motions map[sim.EntityID]sim.SavedActorMotion, present bool) (*mapload.KeptActor, error) {
	k := &mapload.KeptActor{State: cullActorState, Done: cullActorDone, Deadline: currentActionRunEnd(e)}
	if b := sim.NativeBasisNow(e); b.ScalarIsKnown(sim.ScalarU6C) {
		k.Timer = uint8(b.Scalars[sim.ScalarU6C])
	}
	block := constructedPositionBlock(e.X, e.Y, 0)
	defer func() { keepPosition(k, block) }()
	old, imported := motions[e.ID]
	if imported {
		block = positionBlock(old.Position)
	}
	if imported && old.Current {
		mover := old.SavedMover()
		sim.EditMoverHead(mover[:], func(h *sim.MoverHead) { h.Facing = e.Facing })
		keepMover(k, mover)
		k.StaticRoute, k.DynamicRoute = cloneWords(old.StaticRoute), cloneWords(old.DynamicRoute)
		return k, nil
	}
	constructed := false
	if !imported {
		old = sim.SavedActorMotion{Entity: e.ID}
		constructed = world.ApplyMover(e.ID, &old.Mover)
		if !constructed && present {
			return k, nil
		}
	}
	m, err := world.ProjectMotion(e, old, !present || constructed)
	if err != nil {
		return nil, fmt.Errorf("kept actor %d motion: %w", e.ID, err)
	}
	block = positionBlock(m.Position)
	keepMover(k, m.SavedMover())
	k.StaticRoute, k.DynamicRoute = cloneWords(m.StaticRoute), cloneWords(m.DynamicRoute)
	return k, nil
}

// keptFromCharacter is the carrier a town LOAD fills from an actor record. A
// Mover or Order the town writer's constructor would write anyway is left
// absent, and a record holding only the town-built values gives no carrier,
// so a town state crosses a SAVE and LOAD unchanged.
func keptFromCharacter(c sav.Character) *mapload.KeptActor {
	t := c.Town
	k := &mapload.KeptActor{State: t.State, Done: t.Done, Deadline: t.Deadline, Timer: t.Timer,
		StaticRoute: cloneWords(t.StaticRoute), DynamicRoute: cloneWords(t.DynamicRoute)}
	if len(t.Mover) == len(k.Mover) {
		keepMover(k, [180]byte(t.Mover))
	}
	if len(t.Order) == len(k.Order) {
		keepOrder(k, [148]byte(t.Order), t.OrderRing)
	} else if order := sim.ConstructorOrder(); sav.OrderOfCommand(order[:], t.Command) {
		keepOrder(k, order, t.OrderRing)
	}
	for _, spell := range c.Spells {
		if k.OrderPresent && spell.Key != 0 && spell.Key == binary.LittleEndian.Uint32(k.Order[orderSpellAt:]) {
			k.OrderSpell = uint8(spell.Slot)
		}
	}
	keepPosition(k, t.Position)
	if c.HasDiary {
		d := savedDiaryOf(sim.SavedDiaryOwner{}, c.Diary)
		k.Diary = &d
	}
	keepUnnamed(k, func(field string, _ bool) []byte { return t.Fields[field] })
	k.Built = k.State == townBuiltState && k.Done == townBuiltDone && k.Deadline == townBuiltDeadline && k.Timer == 0 &&
		!k.MoverPresent && !k.OrderPresent && k.StaticRoute == nil && k.DynamicRoute == nil
	if !k.Built && len(t.Command) != 0 {
		k.Command = slices.Clone(t.Command)
	}
	keepLoadedNumbers(k, c)
	if k.Built && !k.PositionPresent && k.Diary == nil && k.Unnamed == nil && !k.KillValueHeld {
		return nil
	}
	return k
}

// keepLoadedNumbers puts a Human record's maxima and kill value in the
// carrier. An actor the town built holds no maxima of his own and only a kill
// value his experience does not give. A pool at the word's end was wider when
// it was written, so it is derived.
func keepLoadedNumbers(k *mapload.KeptActor, c sav.Character) {
	if c.Class == "Unit" {
		return
	}
	maxHealth, maxMana := int32(int16(c.Stat(sav.StatHealthMax))), int32(int16(c.Stat(sav.StatManaMax)))
	if !k.Built && maxHealth > 0 && maxHealth < math.MaxInt16 && maxMana >= 0 && maxMana < math.MaxInt16 {
		k.HealthMax, k.ManaMax = maxHealth, maxMana
	}
	if raw := c.Town.Fields["T1C"]; len(raw) == 4 {
		k.KillValue, k.KillValueHeld = int32(binary.LittleEndian.Uint32(raw)), true
	}
	var xp [data.SkillSlots]int32
	for i := range xp {
		xp[i] = int32(c.SkillXP[i])
	}
	if k.Built && k.KillValue == sim.HumanExperienceValue(xp) {
		k.KillValue, k.KillValueHeld = 0, false
	}
}

// keepOrder puts an Order and its ring in the carrier, unless the ring is
// empty and the Order is the one the town writer's constructor writes, or the
// zero Order, which is the constructor's of older saves.
func keepOrder(k *mapload.KeptActor, order [148]byte, ring []uint16) {
	if len(ring) == 0 && (order == [148]byte{} || order == sim.ConstructorOrder()) {
		return
	}
	k.Order, k.OrderRing, k.OrderPresent = order, cloneWords(ring), true
}

// keepPosition puts a 12-byte Token Position in the carrier, unless it is the
// town writer's constructor value: cell 0,0 at its centre.
func keepPosition(k *mapload.KeptActor, block []byte) {
	if len(block) != 12 || slices.Equal(block, constructedPositionBlock(0, 0, 0)) {
		return
	}
	le := binary.LittleEndian
	k.Position, k.PositionPresent = sim.SavedActorPosition{Cell: le.Uint16(block), PackedCell: le.Uint16(block[2:]),
		FineX: block[4], FineY: block[5], Residue: le.Uint16(block[6:]), TerrainKey: le.Uint32(block[8:])}, true
}

// positionBlock is the 12-byte Token Position record of p.
func positionBlock(p sim.SavedActorPosition) []byte {
	b := binary.LittleEndian.AppendUint16(nil, p.Cell)
	b = binary.LittleEndian.AppendUint16(b, p.PackedCell)
	b = binary.LittleEndian.AppendUint16(append(b, p.FineX, p.FineY), p.Residue)
	return binary.LittleEndian.AppendUint32(b, p.TerrainKey)
}

// keepMover puts m in the carrier without its turn rate, which the Human's
// current basis supplies. A Mover one of the town writer's constructors
// writes anyway for an actor of m's mask (sim.TownConstructorMovers) stays
// absent, so the carrier has one shape whether a mission or a LOAD filled it.
func keepMover(k *mapload.KeptActor, m [180]byte) {
	sim.EditMoverHead(m[:], func(h *sim.MoverHead) { h.Rate = 0 })
	k.Mover, k.MoverPresent = m, !slices.Contains(sim.TownConstructorMovers(sim.MoverHeadOf(m[:]).Mask, 0), m)
	if !k.MoverPresent {
		k.Mover = [180]byte{}
	}
}

// cloneWords copies a word list; an empty list is nil, as the carrier holds it.
func cloneWords(w []uint16) []uint16 {
	if len(w) == 0 {
		return nil
	}
	return slices.Clone(w)
}

// keepLoadedTownActors fills the carrier of each restored member from the
// actor record it was restored from; the two lists are parallel. A member with
// pools of his own, from the file or a source actor, holds no maxima here. A
// packed word's middle byte above 0 is the hand-over mark (R2-ENGINE-5223). The
// kinds he killed last stand in no record; the restored member holds them.
func keepLoadedTownActors(party []mapload.PartyMember, chars []sav.Character, table *mapload.Table) {
	if len(party) != len(chars) {
		return
	}
	for i := range party {
		k := keptFromCharacter(chars[i])
		if k != nil && (party[i].Saved != nil || mapload.HasSourceActor(party[i])) {
			k.HealthMax, k.ManaMax = 0, 0
		}
		if table != nil && table.ActorKindWords && chars[i].DisplayBacking&handOverBand != 0 {
			if k == nil {
				k = townBuiltActor()
			}
			k.HandedOver = true
		}
		if held := party[i].Kept; held != nil && len(held.VictimKinds) != 0 {
			if k == nil {
				k = townBuiltActor()
			}
			k.VictimKinds = held.VictimKinds
		}
		party[i].Kept = k
		if basis := chars[i].Basis; basis != nil && table != nil && tableFiles(table).entryDerive && chars[i].Class == "Human" {
			party[i].KeepHalvedDefence(table, data.ReadHumanDefence(basis.Human.Fields.Defence[:]).Defence)
		}
	}
	for i := range party {
		if party[i].Kept != nil {
			keepOrderMembers(party[i].Kept, party, func(j int) uint32 { return chars[j].Key })
		}
	}
}

// writeTownActors writes each party actor's carried town state into the
// city's actor records, which follow the party's order. A member without a
// carrier was built in the town and holds the constructor's values.
func writeTownActors(city *sav.CityData, party []mapload.PartyMember) error {
	n := 0
	for _, o := range city.Objects {
		if o.Unit == nil || (o.Class != "Human" && o.Class != "Unit") {
			continue
		}
		if n >= len(party) {
			return fmt.Errorf("city actor records outnumber the party")
		}
		if err := writeTownActor(o.Unit, party[n].Kept); err != nil {
			return err
		}
		n++
	}
	if n != len(party) {
		return fmt.Errorf("city actor records number %d for a party of %d", n, len(party))
	}
	return nil
}

func writeTownActor(u *sav.CityUnitData, k *mapload.KeptActor) error {
	if len(u.Scalar1) != 19 || len(u.Scalar2) != 55 || len(u.Raw154) != 180 || len(u.Raw158) != 148 {
		return fmt.Errorf("city actor record has an unexpected scalar or object width")
	}
	if k == nil {
		binary.LittleEndian.PutUint32(u.Scalar1[4:8], townBuiltState)
		u.Scalar2[41] = townBuiltDone
		binary.LittleEndian.PutUint32(u.Scalar2[42:46], townBuiltDeadline)
		return nil
	}
	binary.LittleEndian.PutUint32(u.Scalar1[4:8], k.State)
	u.Scalar1[18] = k.Timer
	u.Scalar2[41] = k.Done
	binary.LittleEndian.PutUint32(u.Scalar2[42:46], k.Deadline)
	if k.HandedOver {
		// The packed kind word stands at 47; its third byte is the mark.
		u.Scalar2[47+2] = handOverBit >> 16
	}
	if k.MoverPresent {
		// The turn rate is the one the Human's current basis supplies.
		sim.CopyMover(u.Raw154, k.Mover, sim.KeepRate)
		u.Words15c, u.Words178 = slices.Clone(k.StaticRoute), slices.Clone(k.DynamicRoute)
	}
	if k.PositionPresent && len(u.Token) >= 12 {
		copy(u.Token, positionBlock(k.Position))
	}
	if k.OrderPresent {
		copy(u.Raw158, k.Order[:])
		u.Words158 = slices.Clone(k.OrderRing)
	}
	return nil
}

// missionPlayerColor is the Player +0x44 a mission's Player build stores for
// slot: the map's group colour plus one, or 1 when the map names no group for
// the slot (SAV-1359).
func missionPlayerColor(m *alm.Map, slot uint32) uint32 {
	if m != nil && slot > 0 && int(slot) <= len(m.Groups) {
		return m.Groups[slot-1].Color + 1
	}
	return 1
}

// writeTownPlayerColor writes the town's carried local Player +0x44 into the
// fresh Player record; byte 14 of its fixed run (SAV-1359).
func writeTownPlayerColor(city *sav.CityData, color uint8) error {
	for _, o := range city.Objects {
		if o.Class == "Player" && o.Player != nil {
			if len(o.Player.Fixed) != 51 {
				return fmt.Errorf("city Player record has an unexpected fixed width")
			}
			o.Player.Fixed[14] = color
			return nil
		}
	}
	return fmt.Errorf("city document has no Player record")
}
