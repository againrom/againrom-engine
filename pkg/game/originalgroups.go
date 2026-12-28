package game

import (
	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
	"encoding/binary"
	"fmt"
	"slices"
)

func originalGroupReference(r sav.ActorReference) sim.SavedGroupReference {
	v := sim.SavedGroupReference{Key: r.Key}
	if r.Resolved {
		v.Archive, v.Class = r.ArchiveIndex, 2
		if r.Class == "Player" {
			v.Class, v.Owner = 1, uint32(r.PlayerSlot)
		}
	}
	return v
}

// Apply after both living and late-dead admission, before candidate adoption.
// Dead identity is joined on the decoded archive identity, never MapUnitID.
func applyOriginalGroups(ms *Mission, dead []sav.DeadActor, report *OriginalSaveResume) error {
	if ms == nil || ms.actorRegistry == nil {
		return fmt.Errorf("original Groups: missing actor registry")
	}
	r := ms.actorRegistry
	bindings := map[archiveIndex]sim.EntityID{}
	entities := map[sim.EntityID]bool{}
	for _, e := range ms.World.Entities() {
		entities[e.ID] = true
	}
	for _, b := range r.actors {
		bindings[b.Source.ArchiveIndex] = b.ID
	}
	for _, d := range ms.World.OriginalDeadActors() {
		if !entities[d.ID] {
			continue
		}
		for _, a := range r.sources {
			if a.ArchiveIndex == d.Source.ArchiveIndex && a.Identity == d.Source.Identity {
				if id, exists := bindings[a.ArchiveIndex]; exists && id != d.ID {
					return fmt.Errorf("original Groups: duplicate bound archive %d", a.ArchiveIndex)
				}
				bindings[a.ArchiveIndex] = d.ID
			}
		}
	}
	groups := make([]sim.SavedGroup, len(r.groups))
	for i, source := range r.groups {
		g := &groups[i]
		g.ID, g.Selector = source.Ordinal, source.Selector
		g.Reference, g.Owner = originalGroupReference(source.Reference), originalGroupReference(source.Owner)
		copy(g.AI[:], source.AI[:76])
		g.Words, g.Path = source.Words, source.AIWords
		for _, archive := range source.Members {
			id, bound := bindings[archive]
			g.Members = append(g.Members, sim.SavedGroupMember{Archive: archive, Entity: id, Bound: bound})
		}
	}
	var orders []sim.SavedActorOrder
	// Token Identity is the writing-process address key (SAV-PTRMAP-035),
	// independently of archive, runtime, map and native identities. The actor
	// graph has already rejected duplicate nonzero keys; only admitted actors
	// may become typed targets. Misses retain the raw dword.
	targets := savedActorNames{}
	for _, a := range r.sources {
		if id, bound := bindings[a.ArchiveIndex]; bound {
			targets.bind(a.Identity, id)
		}
	}
	for _, a := range r.sources {
		if a.HasCommand && !a.HasOrder && (a.ActorState == 8 || a.ActorState == 0x11) {
			// Escort orders name their subject at +0x10 and range at +0x70
			// (R2-ENGINE-1184, R2-ENGINE-5460).
			a.HasOrder = sav.OrderOfCommand(a.Order[:], a.Command)
			if a.HasOrder {
				a.Order[0x70] = a.Command[0x70]
			}
		}
		if id, bound := bindings[a.ArchiveIndex]; bound && a.HasOrder {
			o := sim.SavedActorOrder{Entity: id, State: a.ActorState, Patrol: a.Patrol, RepairStage: a.Stage}
			copy(o.Raw[:], a.Order[:144])
			if e, held := ms.World.Entity(id); held && !e.Alive() && sim.LivingOnlyActorState(o.State) {
				// A body in a living-only state holds no ring: the writer writes none
				// and the reader drops a retained one.
				o.Patrol = nil
			}
			if a.Stage == 0 && (o.State == 8 || o.State == 0x11) {
				if target, ok := targets[binary.LittleEndian.Uint32(o.Raw[0x10:])]; ok && target != id {
					o.EscortTarget, o.EscortBound = target, true
				}
			}
			orders = append(orders, o)
		}
	}
	if err := ms.World.ImportOriginalGroups(groups, orders); err != nil {
		return err
	}
	// The second game's command holds the blow record, the stamp and the
	// alarm (R2-ENGINE-845, R2-ENGINE-846); +0x94 names the striker's key.
	var strikes []sim.LoadedStrike
	var commands []sim.SavedCommand
	keepCommand := func(id sim.EntityID, c sav.UnitCommand, body bool) {
		command := sim.SavedCommand{Entity: id, Bytes: c.Command, Body: body}
		for slot, spell := range c.CommandSpells {
			if target, held := targets[c.CommandRef(slot)]; held {
				command.Refs = append(command.Refs, sim.SavedCommandRef{Slot: uint8(slot), Entity: target})
			} else if spell != 0 {
				command.Refs = append(command.Refs, sim.SavedCommandRef{Slot: uint8(slot), Spell: spell})
			}
		}
		commands = append(commands, command)
	}
	for _, a := range r.sources {
		id, bound := bindings[a.ArchiveIndex]
		if bound && a.HasCommand {
			k, n := a.CommandStrike, a.CommandNotice
			row := sim.LoadedStrike{Entity: id, Attacker: targets[k.Striker], Struck: k.Striker != 0, Stamp: k.Stamp,
				Alarm: n[0], Notice: binary.LittleEndian.Uint16(n[4:]), Scans: n[6], Clock: k.Clock, Away: k.Away,
				AreaHits: k.AreaHits, CellMove: k.CellMove}
			if row.Attacker == id {
				row.Attacker = 0
			}
			strikes = append(strikes, row)
			keepCommand(id, a.UnitCommand, false)
		}
	}
	// A dead-list body past its dying has no actor record above.
	for _, d := range dead {
		for _, body := range ms.World.OriginalDeadActors() {
			if len(d.Command) == 0 || body.Source.Identity != d.Identity || body.Source.ArchiveIndex != d.ArchiveIndex ||
				slices.ContainsFunc(commands, func(c sim.SavedCommand) bool { return c.Entity == body.ID }) {
				continue
			}
			keepCommand(body.ID, d.UnitCommand, true)
		}
	}
	if err := ms.World.ImportLoadedStrikes(strikes); err != nil {
		return err
	}
	if err := ms.World.ImportSavedCommands(commands); err != nil {
		return err
	}
	ms.World.RebuildLoadedActorTraversal()
	report.GroupsRestored, report.GroupIssues = len(groups), ms.World.SavedGroupIssues()
	return nil
}
