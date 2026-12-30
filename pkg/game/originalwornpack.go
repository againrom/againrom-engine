package game

import (
	"math"
	"slices"
	"strconv"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// seatWorn stands one unit of a worn record in slot, counted from 1 (0 names
// none), when that slot is free, and answers how many of its count units have
// no place on the body and go to the wearer's pack. It is the one placement of
// the mission LOAD and the town LOAD (DIV-748).
func seatWorn(worn *[sim.EquipSlots]sim.ItemInstance, slot int, item sim.ItemInstance, count int) int {
	if slot <= 0 || slot > len(worn) || !worn[slot-1].Empty() {
		return count
	}
	worn[slot-1] = item.Clone()
	return count - 1
}

// packedWorn is one worn record LOAD put in its wearer's pack, whole or, when
// one unit stays on, in part. A mission names the wearer by unit, a party restore by its place in the
// restored party.
type packedWorn struct {
	unit   sim.EntityID
	member int
	item   sim.ItemInstance
	count  int
	whole  bool
}

// packOnLoad moves the weight of packed records from the worn sum to the pack's
// and shifts the stored load by the change (ITEM-LOAD-005). A record without a
// pack gets one, so no thing is lost. The pack may pass the capacity.
func packOnLoad(load *sim.ActorLoadSnapshot, packed []packedWorn) {
	if load == nil || len(packed) == 0 {
		return
	}
	var worn, carried int64
	for _, p := range packed {
		if p.whole {
			worn += int64(p.item.Weight)
		}
		carried += int64(p.item.Weight) * int64(p.count)
	}
	before := load.Inventory.CurrentLoad()
	load.Inventory.ContainerPresent = true
	own := int64(load.Inventory.OwnWeight)
	load.Inventory.OwnWeight = int32(max(own-worn, min(own, 0)))
	load.Inventory.Accumulator = int32(min(int64(load.Inventory.Accumulator)+carried, math.MaxInt32))
	load.Load += load.Inventory.CurrentLoad() - before
	if load.Movement.Present {
		load.Movement.Load = load.Load
	}
}

// addPackedRow lists one packed record under the player's names of its wearer
// and its thing; equal rows are one row with their count summed.
func addPackedRow(rows []ui.ModMismatchRow, who string, p packedWorn, table *mapload.Table, words *ui.Words, selector int) []ui.ModMismatchRow {
	what := asciiLabel([]byte(itemLineName(p.item, table, words)), selector)
	who = asciiLabel([]byte(who), selector)
	i := slices.IndexFunc(rows, func(r ui.ModMismatchRow) bool {
		return r.Kind == ui.ModMismatchWornPacked && r.Who == who && r.Setting == what
	})
	if i < 0 {
		rows = append(rows, ui.ModMismatchRow{Kind: ui.ModMismatchWornPacked, Who: who, Setting: what, Saved: "0"})
		i = len(rows) - 1
	}
	n, _ := strconv.Atoi(rows[i].Saved)
	n += p.count
	rows[i].Saved, rows[i].What = strconv.Itoa(n), what
	if n > 1 {
		rows[i].What += " x" + rows[i].Saved
	}
	return rows
}

// missionPackedRows names what a mission LOAD packed for the player's own
// units; other units' things move without a word. A LOAD without an actor
// registry keeps the party's own restore, so its records are listed too.
func missionPackedRows(mw *mapWorld, selector int) []ui.ModMismatchRow {
	ms := mw.mission.state
	report := ms.OriginalSaveReport()
	words := mw.drawnNameWords()
	var rows []ui.ModMismatchRow
	if ms.actorRegistry == nil {
		for _, p := range report.Party.Packed {
			rows = addPackedRow(rows, mw.mission.party[p.member].Name, p, mw.mission.table, words, selector)
		}
	}
	for _, p := range report.Packed {
		e, ok := mw.world.Entity(p.unit)
		member := mw.missionPartyMember(p.unit)
		if !ok || member == nil && e.Owner != mw.localSlot {
			continue
		}
		who := mw.shownName(p.unit)
		if who == "" && member != nil {
			who = member.Name
		}
		rows = addPackedRow(rows, who, p, mw.mission.table, words, selector)
	}
	if n := report.BodiesPartlyRead; n != 0 {
		rows = append(rows, ui.ModMismatchRow{Kind: ui.ModMismatchBody, Saved: strconv.Itoa(n)})
	}
	if ms.rolesUnbound {
		rows = append(rows, ui.ModMismatchRow{Kind: ui.ModMismatchRoles})
	}
	return rows
}

// loadNoticeReason is the window a completed load's rows open: a lost part of
// the file stands first, then the changed
// mods' list when any row is theirs, the bodies' when any row is one, else the
// packed things' own.
func loadNoticeReason(rows []ui.ModMismatchRow) ui.ModMismatchReason {
	reason := ui.ModMismatchPacked
	for _, r := range rows {
		switch r.Kind {
		case ui.ModMismatchCampaignLost:
			return ui.ModMismatchLostEnd
		case ui.ModMismatchPart:
			return ui.ModMismatchLostPart
		case ui.ModMismatchWornPacked:
		case ui.ModMismatchBody:
			reason = ui.ModMismatchBodies
		case ui.ModMismatchRoles:
			reason = ui.ModMismatchUnbound
		default:
			return ui.ModMismatchChanged
		}
	}
	return reason
}
