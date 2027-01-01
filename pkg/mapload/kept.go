package mapload

import (
	"slices"

	"againrom/pkg/sim"
)

// KeptActor is the actor state a party member holds in the town between two
// missions: the end-of-mission cull's stores and what the mission left in
// the fields the cull does not touch (SAV-1353), or the same fields a town
// LOAD read. A nil KeptActor is an actor built in the town, which holds Unit
// constructor values. A value is replaced whole, never written through.
type KeptActor struct {
	// State is the actor state dword +0x50.
	State uint32
	// Done is the byte +0x136 the tick-list walk tests (SAV-1354).
	Done uint8
	// Deadline is the action-run end +0x138; the regeneration rate compares
	// the session sub-tick with it (SAV-1355).
	Deadline uint32
	// Timer is the byte +0x6c.
	Timer uint8
	// Mover is the 180-byte Mover record when the source holds one; the
	// next mission's placement reads its word +0x80 (SAV-1356). Its turn
	// rate byte 10 is 0: the actor's current basis supplies it.
	Mover        [180]byte
	MoverPresent bool
	// StaticRoute and DynamicRoute are the Mover's word lists +0x15c and
	// +0x178 (SAV-1357).
	StaticRoute, DynamicRoute []uint16
	// Order is the 148-byte Order record and its word ring, when one of its
	// bytes is not the constructor's.
	Order        [148]byte
	OrderRing    []uint16
	OrderPresent bool
	// OrderSpell is the slot of the member's own book whose Spell the Order
	// names, 0 for none, and OrderMembers are the party members it names. The
	// Order's other keys name nobody in the town.
	OrderSpell   uint8
	OrderMembers []KeptOrderMember
	// Position is the cell, sub-cell and terrain word the actor left the
	// mission with (SAV-1393). It places nobody: the next mission's join walk
	// gives a start cell.
	Position        sim.SavedActorPosition
	PositionPresent bool
	// Diary is the actor's own Diary with no owner named, nil for none.
	Diary *sim.SavedDiary
	// Unnamed are the actor's bytes whose meaning no evidence names, by SAV
	// field name in name order, zero outside the unnamed spans. A field whose
	// unnamed bytes are all zero is left out.
	Unnamed []KeptField
	// Built marks an actor the town built and no mission has kept: his record
	// holds the constructor's run end, which is not a run he made.
	Built bool
	// Striking says the mission's last tick drew him in his blow, shot or
	// cast (SHOP-345). No SAVE holds it, so a LOAD clears it.
	Striking bool
	// HealthMax and ManaMax are the maxima a member of the ordinary
	// arithmetic holds until his next derive: experience earned after the
	// last one does not move them (UNIT-351, PARTY-ENDCULL-026). A zero
	// HealthMax holds none, and both are derived.
	HealthMax, ManaMax int32
	// DefenceLost is what a fall took off the Defence until his next derive
	// (UNIT-709). Not in the leaf.
	DefenceLost int32 `json:"-"`
	// KillValue is a Human's +0x1c, what a kill of him pays by; only an item
	// use or his constructor computes it (HERO-453, R2-ENGINE-4957).
	KillValue     int32
	KillValueHeld bool
	// HandedOver is the second game's mark of a unit a script or the Inn
	// gave; no store was found that clears it (R2-ENGINE-6289).
	HandedOver bool
	// VictimKinds is the second game's list of the kinds he killed last, which
	// no mission's end clears (R2-ENGINE-2978); nil when empty.
	VictimKinds []sim.VictimKindCount `json:",omitempty"`
	// Command is the second game's command block the mission left, of which
	// the Order holds the action alone (R2-ENGINE-6253); nil for none.
	Command []byte `json:",omitempty"`
}

// changeKept replaces p's carrier, if he has one, by a changed copy.
func (p *PartyMember) changeKept(change func(*KeptActor)) {
	if p.Kept != nil {
		next := *p.Kept
		change(&next)
		p.Kept = &next
	}
}

// dropKeptPools ends p's held maxima and halved Defence, as a derive does.
func (p *PartyMember) dropKeptPools() {
	p.changeKept(func(k *KeptActor) { k.HealthMax, k.ManaMax, k.DefenceLost = 0, 0, 0 })
}

// KeepHalvedDefence holds defence, when it is half of what p derives to.
func (p *PartyMember) KeepHalvedDefence(t *Table, defence int32) {
	d, _, _ := PartyDisplayWithTable(*p, t)
	if full := d.Combat.Defence; defence != full && defence == full/2 {
		p.changeKept(func(k *KeptActor) { k.DefenceLost = full - defence })
	}
}

// KillValue is the member's +0x1c now: the one he holds, else the one his
// constructor computes from his experience.
func (p PartyMember) KillValue() int32 {
	switch {
	case p.Kept != nil && p.Kept.KillValueHeld:
		return p.Kept.KillValue
	case p.Carry != nil:
		return sim.HumanExperienceValue(p.Carry.SkillXP)
	}
	return sim.HumanExperienceValue(p.Hero.Reward().SkillXP)
}

// KeptOrderMember is a party member a key of the kept Order names, and the
// key's place in it.
type KeptOrderMember struct {
	At uint8
	ID string
}

// KeptField is one field of an actor record.
type KeptField struct {
	Name  string
	Bytes []byte
}

// startKept starts a kept actor with the action-run end it carried, which
// no STORE, cull or LOAD rewrites; against the restarted sub-tick it keeps
// the regeneration rate at 1 until the clock passes it by 80 (SAV-1355). An
// actor built in the town starts with an unknown run end instead. Either
// keeps the pack insert index, the automatic spells, the kill value, the
// hand-over mark and the kinds he killed last.
func startKept(e *sim.Entity, p PartyMember) {
	e.AutoSpells = p.AutoSpells
	if p.Carry == nil || p.Carry.LiveLoad == nil {
		e.PackIndex = p.PackIndex
	}
	if p.Kept == nil {
		return
	}
	if !p.Kept.Built {
		e.ActionClock = sim.ActionClock{Known: true, End: p.Kept.Deadline}
	}
	if p.Kept.KillValueHeld {
		e.XPValue = p.Kept.KillValue
	}
	e.HandedOver = p.Kept.HandedOver
	e.HoldVictimKinds(p.Kept.VictimKinds)
}

// Clone copies every list.
func (k *KeptActor) Clone() *KeptActor {
	if k == nil {
		return nil
	}
	out := *k
	out.StaticRoute = slices.Clone(k.StaticRoute)
	out.DynamicRoute = slices.Clone(k.DynamicRoute)
	out.OrderRing, out.Command = slices.Clone(k.OrderRing), slices.Clone(k.Command)
	out.OrderMembers = slices.Clone(k.OrderMembers)
	out.VictimKinds = slices.Clone(k.VictimKinds)
	if k.Diary != nil {
		diary := *k.Diary
		diary.Entries = slices.Clone(k.Diary.Entries)
		diary.CountTail, diary.WordTail = slices.Clone(k.Diary.CountTail), slices.Clone(k.Diary.WordTail)
		out.Diary = &diary
	}
	out.Unnamed = slices.Clone(k.Unnamed)
	for i := range out.Unnamed {
		out.Unnamed[i].Bytes = slices.Clone(out.Unnamed[i].Bytes)
	}
	return &out
}

// DeriveAtEntry ends the held maxima after placement. The spawn already
// used the full experience for every other native field (UNIT-1005). A plain
// Unit derives nothing and keeps his maxima (UNIT-DERIVE-003).
func DeriveAtEntry(w *sim.World, party []PartyMember, ids []sim.EntityID, t *Table) {
	for i := range party[:min(len(party), len(ids))] {
		p := &party[i]
		if p.UnitMember() {
			continue
		}
		p.dropKeptPools()
		d, _, _ := PartySpawnWithTable(*p, t)
		if !p.Profile.HealthColumn {
			d.HealthMax = 0
		}
		if !p.Profile.ManaColumn {
			d.ManaMax = -1
		}
		w.DeriveEntryPools(ids[i], d.HealthMax, d.ManaMax)
	}
}
