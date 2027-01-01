package sim

import (
	"encoding/binary"
	"fmt"
	"slices"
	"sort"
)

// The readers of the actors' orders, attacks and casts: an engine document's
// continuation and the rows beside a mission's records are both read here.

// restoreAction gives e the attack, the queued orders, the retreat, the
// escort, the patrol and the marks of v.
func (n *World) restoreAction(e *Entity, v ActorContinuation) error {
	e.ActorState, e.AttackTarget, e.AttackTargetKind, e.HasAttackTarget = v.ActorState, v.AttackTarget, v.AttackTargetKind, v.HasAttackTarget
	e.Retreat = RetreatContinuation{}
	if v.Retreat != nil {
		e.Retreat = *v.Retreat
	}
	e.PendingAttackTarget, e.PendingAttackTargetKind, e.HasPendingAttackTarget = v.PendingAttackTarget, v.PendingAttackTargetKind, v.HasPendingAttackTarget
	e.PendingAttackRow, e.PendingOrder = v.PendingAttackRow, v.PendingOrder
	e.ClearPath = v.ClearPath
	if e.ClearPath >= clearLimit {
		e.ClearPath = 0
	}
	e.AcquirePursuit, e.PursuitIdle = v.AcquirePursuit, v.PursuitIdle
	e.AttackPhase, e.AttackCountdown, e.CastWait = v.AttackPhase, v.AttackCountdown, v.CastWait
	if at := v.BlessPrepared; at != 0 && at-1 > n.tick {
		return fmt.Errorf("sim: invalid Bless mark")
	}
	if at := v.TeleportPrepared; at != 0 && (at-1 > n.tick || v.BlessPrepared != 0) {
		return fmt.Errorf("sim: invalid Teleport mark")
	}
	if v.Summoner != nil {
		e.summonKey = summonKeyOf(*v.Summoner)
	}
	e.teleportPrepared = v.TeleportPrepared
	e.blessPrepared = v.BlessPrepared
	e.FlightRun = FlightRun{}
	if v.FlightRun != nil {
		e.FlightRun = *v.FlightRun
		if !validFlightRun(e.FlightRun) {
			return fmt.Errorf("sim: invalid flight release run")
		}
	}
	e.PatrolHeadX, e.PatrolHeadY, e.PatrolTailX, e.PatrolTailY, e.PatrolLeg = v.PatrolHeadX, v.PatrolHeadY, v.PatrolTailX, v.PatrolTailY, v.PatrolLeg
	e.EscortTarget, e.HasEscortTarget, e.EscortRange = v.EscortTarget, v.HasEscortTarget, v.EscortRange
	e.EscortOrder, e.EscortTurnPending = v.EscortOrder, v.EscortTurnPending
	return nil
}

// restoreContinuation gives order o what v states over its loaded bytes.
func (o *SavedActorOrder) restoreContinuation(v *ActionOrderContinuation, actors []Entity) error {
	if err := v.restoreProjected(o); err != nil {
		return err
	}
	if v.Authored {
		o.authorNative()
	}
	o.State, o.Authored, o.RepairStage, o.settled = v.State, v.Authored, v.RepairStage, v.Settled
	o.Raw[8], o.Raw[9], o.Raw[0x15] = v.Inner, v.Progress, v.Retry
	o.FallenSlot, o.FallenTarget = v.FallenSlot, v.FallenTarget
	if o.FallenSlot != 0 && !o.validFallenSlot() {
		return fmt.Errorf("sim: invalid fallen command slot")
	}
	if anchor := v.AbsentSpellKey; anchor != nil && *anchor == binary.LittleEndian.Uint32(o.Raw[0x30:]) {
		binary.LittleEndian.PutUint32(o.Raw[0x30:], 0)
	}
	if k := v.Strike; k != nil {
		if *k == (SavedStrike{}) || k.Attacker != 0 && indexOfEntity(actors, k.Attacker) < 0 {
			return fmt.Errorf("sim: invalid order strike continuation")
		}
		o.Strike = *k
	}
	return nil
}

func (n *World) actionFault(e Entity) error {
	if err := escortResidueFault(e); err != nil {
		return err
	}
	if !e.AttackPhase.defined() || e.AttackTargetKind > AttackTargetStructure || !e.ActionClock.Known && e.ActionClock.End != 0 {
		return fmt.Errorf("sim: invalid current action operands")
	}
	if e.AcquirePursuit && (!e.HasAttackTarget || e.AttackTargetKind != AttackTargetUnit || indexOfEntity(n.entities, e.AttackTarget) < 0 || e.AttackTarget == e.ID) {
		return fmt.Errorf("sim: acquisition pursuit requires a current unit victim")
	}
	if e.PursuitIdle && (!e.HasAttackTarget || e.AttackTargetKind != AttackTargetUnit || e.AcquirePursuit) {
		return fmt.Errorf("sim: idle pursuit requires a current unit victim")
	}
	return nil
}

func (n *World) restoreEffectCasters(casters []AttachedEffectCaster) error {
	n.attached = slices.Clone(n.attached)
	rows := map[[2]uint32]int{}
	for _, row := range casters {
		key := [2]uint32{uint32(row.Target), uint32(row.Spell)}
		i := attachedIndex(n.attached, row.Target, row.Spell, rows[key])
		if i < 0 {
			// Builds before 0.89.0 also wrote the row of a unit that is no
			// actor any more.
			if indexOfEntity(n.entities, row.Target) < 0 {
				continue
			}
			return fmt.Errorf("sim: current effect caster lost its attachment")
		}
		rows[key]++
		n.attached[i].Caster, n.attached[i].HasCaster, n.attached[i].Script = row.Caster, row.HasCaster, row.Script
	}
	return nil
}

func (n *World) restoreBooks(books []BookContinuation) error {
	n.bookCasts = nil
	for _, v := range books {
		c := bookCast{v.Caster, v.Target, v.Spell, v.X, v.Y, v.Remaining, bookPhase(v.Phase), v.Progress, v.Complete, v.AtCell, v.Retained, v.Paid, v.Repeats, v.Unbidden, ActorCast{}, false}
		if v.Flight != nil {
			c.Flight, c.HoldsFlight = *v.Flight, true
		}
		if fault := bookCastFault(c); fault != "" {
			return fmt.Errorf("sim: current book: %s", fault)
		}
		if indexOfEntity(n.entities, c.Caster) < 0 {
			return fmt.Errorf("sim: current book caster is absent")
		}
		n.bookCasts = append(n.bookCasts, c)
	}
	sort.Slice(n.bookCasts, func(i, j int) bool { return n.bookCasts[i].Caster < n.bookCasts[j].Caster })
	for i := 1; i < len(n.bookCasts); i++ {
		if n.bookCasts[i-1].Caster == n.bookCasts[i].Caster {
			return fmt.Errorf("sim: repeated book caster")
		}
	}
	return nil
}

func (n *World) restoreStructureUses(uses []StructureUse) error {
	n.structureUses = slices.Clone(uses)
	slices.SortFunc(n.structureUses, func(a, b StructureUse) int {
		if a.Entity < b.Entity {
			return -1
		}
		if a.Entity > b.Entity {
			return 1
		}
		return 0
	})
	for i, use := range n.structureUses {
		actor := indexOfEntity(n.entities, use.Entity)
		structure := indexOfStructure(n.structures, use.Structure)
		if i > 0 && n.structureUses[i-1].Entity == use.Entity || actor < 0 || structure < 0 || !n.entities[actor].Alive() && !n.entities[actor].HealthOnly() || n.entities[actor].OffMap {
			return fmt.Errorf("sim: invalid current structure use")
		}
	}
	return nil
}
