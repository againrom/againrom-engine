package game

import (
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// The second game's Player record holds its kill grades in the raw
// member sav.KillGradeBlock: 2,560 bytes at Player +0x44, one byte per
// creature serverID, byte 0 never a count and serverIDs above 0x9ff without
// a byte (R2-ENGINE-1272, R2-SESSION-417). The engine counts a kill under
// the creature's Units row, so a SAVE maps each Diary row to the row's
// serverID and a LOAD maps each serverID back through the Units table.

const (
	killGradeLen = 2560
	// killGradeLastID is the largest serverID the block holds a byte for.
	killGradeLastID = killGradeLen - 1
)

// playerDiaryRecord is the Diary record of a Player record; nil without one.
func playerDiaryRecord(r *sav.DocumentRecordData) *sav.DocumentRecordData {
	for j := range r.Inline {
		if r.Inline[j].Record.Class == "Diary" {
			return &r.Inline[j].Record
		}
	}
	return nil
}

// diaryUntouchedRemaining is the word a Diary row holds before any kill; the
// remainder falls once per kill, so the kills a row holds are the fall.
const diaryUntouchedRemaining = 1024

// secondPlayerTables is each Player's kill-grade block and preference bytes
// in doc, the document a SAVE has projected the current Diaries into: the
// loaded tables, the local Player's the campaign's and any other's w's, under
// the Diary's grades, the formation doc holds for the slot and the auto-cast
// setting: a mission's local Player writes his in force, the unstored default
// too (R2-ENGINE-5506), any other a stored one (R2-ENGINE-675,
// R2-SESSION-150). A Player with none keeps the tables a Player is built with.
func secondPlayerTables(s Snapshot, w *sim.World, doc *sav.DocumentData, table *mapload.Table) (map[uint16]sav.PlayerKeep, error) {
	out, seen, local := map[uint16]sav.PlayerKeep{}, map[uint32]uint16{}, false
	for _, object := range doc.Players {
		if object == 0 || int(object) > len(doc.Objects) {
			continue
		}
		r := &doc.Objects[object-1]
		slot, err := savedStructureValue(r, "Slot")
		if err != nil {
			return nil, err
		}
		participant, err := savedStructureValue(r, "Participant")
		if err != nil {
			return nil, err
		}
		nth := seen[slot]
		seen[slot]++
		tail, err := savedActorRaw(r, sav.PlayerTailName, sav.PlayerTailLen)
		if err != nil {
			return nil, err
		}
		built := sav.BuiltPlayerPreference(tail)
		preference := built[:]
		grades := make([]byte, killGradeLen)
		keep := func(raw []byte, rows [][2]uint16) {
			switch len(raw) {
			case len(preference):
				copy(preference, raw)
				if nth == 0 && w != nil && w.HoldsFormation(slot) {
					preference[sav.PlayerTailFormationByte] = tail[sav.PlayerTailFormationByte]
				}
			case len(preference) - sav.PlayerTailLen:
				copy(preference[sav.PlayerTailLen:], raw)
			}
			for _, g := range rows {
				if g[0] < killGradeLen {
					grades[g[0]] = byte(g[1])
				}
			}
		}
		first := participant == 0 && !local
		local = local || first
		if row, ok := loadedPlayerTable(s, w, first, slot, nth); ok {
			keep(row.Preference, row.Grades)
		}
		if w != nil && (first || w.AutoCastStored(slot)) {
			preference[sav.PlayerAutoCastByte] = byte(w.AutoCast(slot))
		}
		block, _, err := secondKillRecord(r, table)
		if err != nil {
			return nil, err
		}
		for id, g := range block {
			if g != 0 {
				grades[id] = g
			}
		}
		out[object] = sav.PlayerKeep{KillGrades: grades, Preference: preference}
	}
	return out, nil
}

// loadedPlayerTable is the table a LOAD held for the Player: the local
// Player's, which the campaign keeps across missions, or the Nth Player of
// slot's, which w holds.
func loadedPlayerTable(s Snapshot, w *sim.World, local bool, slot uint32, nth uint16) (sim.SavedPlayerTable, bool) {
	if local {
		kept := s.second.keptRecords()
		return kept.playerTable(slot, nth), kept != nil
	}
	if w == nil {
		return sim.SavedPlayerTable{}, false
	}
	rows := w.SavedPlayerTables()
	at := slices.IndexFunc(rows, func(t sim.SavedPlayerTable) bool { return t.Slot == slot && t.Nth == nth })
	if at < 0 {
		return sim.SavedPlayerTable{}, false
	}
	return rows[at], true
}

// secondKillRecord is the one reading of a Player's Diary a SAVE writes
// from: the grade block, each byte capped by the Diary's count, and
// the owner's +0xa48 count, one per counted kill with no cap
// (R2-ENGINE-772). A victim whose class word, the Units row's type id, lies
// in 0x21..0x3f goes to +0xa4c, not +0xa48, so its row adds a grade byte and
// no kill to the count. A row's kills are the larger of its capped count and
// the fall of its remainder, which an original's file holds in the same
// pair.
func secondKillRecord(player *sav.DocumentRecordData, table *mapload.Table) ([]byte, uint32, error) {
	rec := playerDiaryRecord(player)
	if rec == nil || table == nil || table.Units == nil {
		return nil, 0, nil
	}
	d, err := sav.ReadDocumentDiary(*rec)
	if err != nil {
		return nil, 0, err
	}
	block := make([]byte, killGradeLen)
	var kills uint32
	for _, e := range d.Entries {
		if e.Index <= 0 || e.Index >= table.Units.Len() || e.Count == 0 {
			continue
		}
		params := table.Units.EntryParams(e.Index)
		if typeID, _, ok := data.UnitKeyPair(params); !ok || !sim.InPersistBand(typeID) {
			kills += max(e.Count, uint32(max(0, diaryUntouchedRemaining-int(e.Remaining))))
		}
		id, ok := data.UnitServerID(params)
		if !ok || id < 1 || id > killGradeLastID {
			continue
		}
		block[id] = max(block[id], byte(min(e.Count, 0xff)))
	}
	return block, kills, nil
}

// killGradeDiary is the local Player's Diary an original second-game file
// holds in its Player record's kill-grade block, by Units row; false for a
// record without the block or with an all-zero block.
func killGradeDiary(player *sav.Record, table *mapload.Table) (sim.SavedDiary, bool) {
	if player == nil || table == nil || table.Units == nil {
		return sim.SavedDiary{}, false
	}
	entries := killGradeEntries(player.Raw[sav.KillGradeBlock], table)
	if len(entries) == 0 {
		return sim.SavedDiary{}, false
	}
	return sim.SavedDiary{Owner: sim.SavedDiaryOwner{Player: true}, Length: table.Units.Len(), Entries: entries}, true
}

// killGradeEntries is the one reading of a kill-grade block, a SAVE's or a
// character file's: each count under its serverID's Units row.
func killGradeEntries(block []byte, table *mapload.Table) []sim.SavedDiaryEntry {
	if len(block) != killGradeLen || table == nil || table.Units == nil {
		return nil
	}
	var entries []sim.SavedDiaryEntry
	for id := 1; id <= killGradeLastID; id++ {
		if block[id] == 0 {
			continue
		}
		row := data.FindUnitByServerID(table.Units, int32(id))
		if row <= 0 {
			continue
		}
		count := uint32(block[id])
		entries = append(entries, sim.SavedDiaryEntry{Index: row, Count: count, Remaining: uint16(max(0, 1024-int(count)))})
	}
	slices.SortFunc(entries, func(a, b sim.SavedDiaryEntry) int { return a.Index - b.Index })
	return entries
}

// raisedKillGrades is a character file's kill-grade block raised to counts,
// one a look. A count above what the block gives the look goes to the byte of
// the look's first row; no other byte moves (DIV-7188).
func raisedKillGrades(w *sim.World, counts []sim.SavedDiaryEntry, block []byte, table *mapload.Table) []byte {
	if table == nil || table.Units == nil || len(block) != 0 && len(block) != killGradeLen {
		return block
	}
	held := map[int]uint32{}
	for _, e := range w.DiaryCounts(killGradeEntries(block, table)) {
		held[e.Index] = e.Count
	}
	out := make([]byte, killGradeLen)
	copy(out, block)
	for _, e := range counts {
		id, ok := data.UnitServerID(table.Units.EntryParams(e.Index))
		if ok && id >= 1 && id <= killGradeLastID && e.Count > held[e.Index] {
			out[id] = byte(min(uint32(out[id])+e.Count-held[e.Index], e.Count))
		}
	}
	return out
}

// killGradeSum is the sum of the card grades counts give.
func killGradeSum(counts []sim.SavedDiaryEntry) (sum uint32) {
	for _, e := range counts {
		sum += min(e.Count>>1, sim.KnowledgeFull)
	}
	return sum
}

// importSecondPlayers reads the Player records of a held document: each
// Player's formation into its slot, and the tables of every Player but the
// first, whose tables the campaign keeps.
func importSecondPlayers(ms *Mission, held *heldDocument) error {
	if held == nil {
		return nil
	}
	var rows []sim.SavedPlayerTable
	seen, local := map[uint32]uint16{}, false
	for _, object := range held.doc.Players {
		if object == 0 || int(object) > len(held.doc.Objects) {
			continue
		}
		r := &held.doc.Objects[object-1]
		preference, err := savedActorRaw(r, sav.PlayerPreferenceName, sav.PlayerPreferenceLen)
		if err != nil {
			continue
		}
		slot, err := savedStructureValue(r, "Slot")
		if err != nil {
			return err
		}
		row := sim.SavedPlayerTable{Slot: slot, Nth: seen[slot], Preference: preference}
		seen[slot]++
		if row.Nth == 0 {
			ms.World.ImportPlayerFormation(slot, preference[sav.PlayerTailFormationByte])
		}
		if !local {
			local = true
			continue
		}
		if block, err := savedActorRaw(r, sav.KillGradeBlock, killGradeLen); err == nil {
			row.Grades = heldKillGrades(block)
		}
		if len(row.Grades) != 0 || heldPreference(preference) {
			rows = append(rows, row)
		}
	}
	return ms.World.ImportSavedPlayerTables(rows)
}

// heldKillGrades is each nonzero byte of a kill-grade block by its place.
func heldKillGrades(block []byte) (rows [][2]uint16) {
	for id, g := range block {
		if g != 0 {
			rows = append(rows, [2]uint16{uint16(id), uint16(g)})
		}
	}
	return rows
}

// newPlayerFormation is the formation byte a Player is built with
// (AI-FORM-037).
const newPlayerFormation = 2

// heldPreference reports preference bytes other than a new Player's.
func heldPreference(raw []byte) bool {
	var tail [sav.PlayerTailLen]byte
	tail[sav.PlayerTailFormationByte] = newPlayerFormation
	built := sav.BuiltPlayerPreference(tail[:])
	return !slices.Equal(raw, built[:])
}
