package game

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

func secondCatalogAt(l currentSecondLocation) int {
	return slices.IndexFunc(secondCatalog(), func(r WorldMapCatalogRecord) bool { return r.Kind == l.Kind && r.ID == l.ID })
}

// secondCatalogPlaces is the availability list a LOAD rebuilds: kind 1 takes
// the mission of that ID and any other kind the town, a miss adds nothing and
// a repeat keeps its first place (R2-SESSION-033).
func secondCatalogPlaces(saved []sav.SecondLocation) []currentSecondLocation {
	var out []currentSecondLocation
	for _, l := range saved {
		if l.ID > 0xffff {
			continue
		}
		at := currentSecondLocation{placeTown, int(l.ID)}
		if l.Kind == placeMission {
			at.Kind = placeMission
		}
		if secondCatalogAt(at) >= 0 && !slices.Contains(out, at) {
			out = append(out, at)
		}
	}
	return out
}

// secondCatalogRaw is a place's 16 bytes: the empty rectangle at its
// catalogue point (R2-SESSION-032, R2-SESSION-595), zero for a place a mod
// adds.
func secondCatalogRaw(l currentSecondLocation) (raw [16]byte) {
	if at := secondCatalogAt(l); at >= 0 {
		p := secondCatalog()[at].Point
		for i, v := range []int{p[0], p[1], p[0], p[1]} {
			binary.LittleEndian.PutUint32(raw[4*i:], uint32(v))
		}
	}
	return raw
}

// maxSecondCellBytes bounds the client cells a campaign keeps.
const maxSecondCellBytes = 1 << 20

func heldSecondCells(cells [9]sav.SecondBuffer) []sav.SecondBuffer {
	if !slices.ContainsFunc(cells[:], func(b sav.SecondBuffer) bool { return b.A != 0 || b.B != 0 || len(b.Data) != 0 }) {
		return nil
	}
	return cloneSecondCells(cells[:])
}

func cloneSecondCells(cells []sav.SecondBuffer) []sav.SecondBuffer {
	out := slices.Clone(cells)
	for i := range out {
		out[i].Data = slices.Clone(out[i].Data)
	}
	return out
}

func validateSecondCells(cells []sav.SecondBuffer) error {
	total := 0
	for _, c := range cells {
		total += len(c.Data)
	}
	if len(cells) != 0 && len(cells) != 9 || total > maxSecondCellBytes {
		return fmt.Errorf("current second campaign keeps %d client cells of %d bytes", len(cells), total)
	}
	return nil
}

// secondKeptRecords is what a loaded file's Player and Human records held
// that no current state produces. A member is 0 for the hero, else the
// identity word of his record.
type secondKeptRecords struct {
	// Preference is the preference bytes; an older SAVE holds the four past
	// the engine's 32.
	Preference []byte `json:",omitempty"`
	// Kills is the Player's own kill total and the grades it stood beside.
	Kills *secondKeptKills `json:",omitempty"`
	// Selected is a town file's selection; absent while none was loaded.
	Selected *secondKeptSelection `json:",omitempty"`
	Bags     []secondKeptBag      `json:",omitempty"`
}

type secondKeptKills struct {
	Total  uint32
	Grades [][2]uint16 `json:",omitempty"`
}

type secondKeptSelection struct{ Members []uint16 }

// secondKeptBag is a bag's stored insert index and its stored weight less
// the weight of its pieces: a bag operation adds and takes a piece's weight
// alone (R2-ENGINE-402).
type secondKeptBag struct {
	Member        uint16
	Index, Excess uint32
}

const maxSecondKeptRows = 8192

func (k *secondKeptRecords) clone() *secondKeptRecords {
	if k == nil {
		return nil
	}
	out := &secondKeptRecords{Preference: slices.Clone(k.Preference), Bags: slices.Clone(k.Bags)}
	if k.Kills != nil {
		out.Kills = &secondKeptKills{Total: killCount(k.Kills.Total), Grades: slices.Clone(k.Kills.Grades)}
	}
	if k.Selected != nil {
		out.Selected = &secondKeptSelection{Members: slices.Clone(k.Selected.Members)}
	}
	return out
}

func (k *secondKeptRecords) validate() error {
	if k == nil {
		return nil
	}
	if len(k.Preference) != 0 && len(k.Preference) != sav.PlayerPreferenceLen && len(k.Preference) != sav.PlayerPreferenceLen-sav.PlayerTailLen || len(k.Bags) > maxSecondKeptRows ||
		k.Kills != nil && len(k.Kills.Grades) > killGradeLen || k.Selected != nil && len(k.Selected.Members) > maxSecondKeptRows {
		return fmt.Errorf("current second campaign keeps malformed record fields")
	}
	return nil
}

// takePlayerPreference keeps the formation and the automatic casting the
// local Player's block holds when he leaves mission w: the town uses the same
// Player, and its entry sends neither (R2-ENGINE-5506).
func (c *secondCampaign) takePlayerPreference(w *sim.World, slot uint32) {
	mode, found := w.CommandFormationMode(slot)
	if !found {
		mode = newPlayerFormation
	}
	c.keepPreference(sav.PlayerTailFormationByte, mode)
	c.keepPreference(sav.PlayerAutoCastByte, byte(w.AutoCast(slot)))
}

// takeTownFormation and takeTownAutoCast keep what OK in the town's Game
// Options sends for the same two bytes (R2-ENGINE-5286, R2-ENGINE-5280).
func (c *secondCampaign) takeTownFormation(value int) {
	c.keepPreference(sav.PlayerTailFormationByte, sim.FormationModeOfSetting(int32(value)))
}

func (c *secondCampaign) takeTownAutoCast(value int) {
	c.keepPreference(sav.PlayerAutoCastByte, byte(sim.DefaultAutoCast.WithLevel(sim.AutoCastLevel(value))))
}

// keepPreference writes one byte of the local Player's kept block.
func (c *secondCampaign) keepPreference(at int, value byte) {
	if c == nil {
		return
	}
	if c.kept = c.kept.clone(); c.kept == nil {
		c.kept = &secondTailKept{Pairs: slices.Clone(secondNewPairs)}
	}
	if c.kept.Records == nil {
		c.kept.Records = &secondKeptRecords{}
	}
	var tail [sav.PlayerTailLen]byte
	next := sav.BuiltPlayerPreference(tail[:])
	switch held := c.kept.Records.Preference; len(held) {
	case len(next):
		copy(next[:], held)
	case len(next) - sav.PlayerTailLen:
		copy(next[sav.PlayerTailLen:], held)
	}
	next[at] = value
	c.kept.Records.Preference = next[:]
}

// playerTable is the local Player's table as the other Players' are held.
func (k *secondKeptRecords) playerTable(slot uint32, nth uint16) sim.SavedPlayerTable {
	row := sim.SavedPlayerTable{Slot: slot, Nth: nth}
	if k != nil {
		row.Preference = k.Preference
		if k.Kills != nil {
			row.Grades = k.Kills.Grades
		}
	}
	return row
}

// counted is the kills the engine counts from the loaded grades alone.
func (k *secondKeptKills) counted(table *mapload.Table) (kills uint32) {
	for _, g := range k.Grades {
		row := data.FindUnitByServerID(table.Units, int32(g[0]))
		if row <= 0 || g[0] == 0 {
			continue
		}
		if typeID, _, ok := data.UnitKeyPair(table.Units.EntryParams(row)); !ok || !sim.InPersistBand(typeID) {
			kills += uint32(g[1])
		}
	}
	return kills
}

// secondLoadedRecords reads sf's first Player and, for a town file, its
// members; nil when each field holds what the engine writes without it.
func secondLoadedRecords(sf *sav.File, town bool) (*secondKeptRecords, error) {
	player, err := sf.Walk()
	if err != nil || player == nil {
		return nil, nil
	}
	out := &secondKeptRecords{}
	if raw := player.Raw[sav.PlayerPreferenceName]; len(raw) == sav.PlayerPreferenceLen && heldPreference(raw) {
		out.Preference = slices.Clone(raw)
	}
	kills := &secondKeptKills{Total: killCount(player.Value["F48"])}
	if block := player.Raw[sav.KillGradeBlock]; len(block) == killGradeLen {
		kills.Grades = heldKillGrades(block)
	}
	if kills.Total != 0 || len(kills.Grades) != 0 {
		out.Kills = kills
	}
	if town {
		var selected []int32
		stated := false
		if store, ok := sf.StateStore(); ok {
			selected, stated = store.Section("Objects").Child("Selection").IntList()
		}
		if len(selected) > maxSecondKeptRows {
			return nil, fmt.Errorf("second-game save selects %d actors", len(selected))
		}
		members := map[uint32]uint16{}
		heroSelected := secondKeptSelection{}
		seen := map[*sav.Record]bool{}
		for _, a := range player.Refs["Actors"] {
			if a.Class != "Human" || seen[a] {
				continue
			}
			seen[a] = true
			member := uint16(a.Value["U148"])
			if hero := player.Value["Hero"]; hero != 0 && a.Value["Identity"] == hero {
				member = 0
				heroSelected.Members = []uint16{0}
			} else if member == 0 {
				continue
			}
			if key := a.Value["RuntimeID"]; key != 0 {
				members[key] = member
			}
			out.keepMember(member, a)
		}
		out.Selected = &secondKeptSelection{}
		for _, key := range selected {
			if member, found := members[uint32(uint16(key))]; found {
				out.Selected.Members = append(out.Selected.Members, member)
			}
		}
		if !stated || slices.Equal(out.Selected.Members, heroSelected.Members) {
			out.Selected = nil
		}
	}
	if len(out.Preference) == 0 && out.Kills == nil && out.Selected == nil && len(out.Bags) == 0 {
		return nil, nil
	}
	return out, out.validate()
}

// keepMember notes a member's bag fields. A piece past its weight word leaves
// no excess to tell: the rest is its own weight (recordUnitWeight).
func (k *secondKeptRecords) keepMember(member uint16, a *sav.Record) {
	if index, held := a.Value["Inventory1C"]; held {
		var sum uint32
		past := false
		for _, it := range a.Refs["Inventory"] {
			sum += uint32(int16(it.Value["F4A"])) * it.Value["F42"]
			past = past || it.Value["F4A"] == math.MaxInt16
		}
		excess := a.Value["Inventory20"] - sum
		if past {
			excess = 0
		}
		if index != 0x7fff || excess != 0 {
			k.Bags = append(k.Bags, secondKeptBag{member, index, excess})
		}
	}
}

func (c *currentSecondCampaign) keptRecords() *secondKeptRecords {
	if c == nil || c.Kept == nil {
		return nil
	}
	return c.Kept.Records
}

func (h *formHolding) keptRecords() *secondKeptRecords { return h.s.second.keptRecords() }

// member is the kept member record i is; a mission's is the hero alone.
func (h *formHolding) member(i int) (uint16, bool) {
	if archiveIndex(i+1) == h.hero {
		return 0, true
	}
	if h.s.Mission != 0 || h.doc.Objects[i].Class != "Human" {
		return 0, false
	}
	v, err := savedStructureValue(&h.doc.Objects[i], "U148")
	return uint16(v), err == nil && uint16(v) != 0
}

func (h *formHolding) memberRecord(member uint16) int {
	for i := range h.doc.Objects {
		if m, ok := h.member(i); ok && m == member {
			return i
		}
	}
	return -1
}

func (h *formHolding) keptBag(i int) *secondKeptBag {
	kept := h.keptRecords()
	member, ok := h.member(i)
	if kept == nil || !ok {
		return nil
	}
	at := slices.IndexFunc(kept.Bags, func(b secondKeptBag) bool { return b.Member == member })
	if at < 0 {
		return nil
	}
	return &kept.Bags[at]
}

// takeKeptIndex gives the hero's bag the insert index a loaded file held; the
// kept rows then state a new bag's, and a row that keeps nothing else goes.
func (c *secondCampaign) takeKeptIndex() {
	if c.kept == nil || c.kept.Records == nil {
		return
	}
	k := c.kept.Records
	for i := range k.Bags {
		if b := &k.Bags[i]; b.Index != sim.SecondNewPackIndex {
			if at := sim.PackIndexOf(b.Index); b.Member == 0 && c.current.kind == placeTown && c.heroMember().PackIndex == 0 {
				c.heroMember().PackIndex = at
			}
			b.Index = sim.SecondNewPackIndex
		}
	}
	k.Bags = slices.DeleteFunc(k.Bags, func(b secondKeptBag) bool { return b.Excess == 0 })
}

// secondBagIndex is a bag's current insert index; a new bag's is the second
// game's constructor value (R2-ENGINE-402, R2-SESSION-165).
func secondBagIndex(h *formHolding, i int) (uint32, bool) {
	r := &h.doc.Objects[i]
	index, err := savedStructureValue(r, "Inventory1C")
	if err != nil {
		return sim.SecondNewPackIndex, true
	}
	if held, _ := savedStructureValue(r, "HasInventory"); index == 0 && held == 0 {
		return sim.SecondNewPackIndex, true
	}
	return sim.PackIndexOf(index).Field(sim.SecondNewPackIndex), true
}

func secondUnitManaReserve(h *formHolding, i int) (uint32, bool) {
	r := &h.doc.Objects[i]
	held, err := savedStructureValue(r, "UA0")
	if err != nil || held != 0 {
		return 0, false
	}
	maximum, err := savedStructureValue(r, "ManaMax")
	return maximum, err == nil
}

// secondNewHeroManaReserve is the word of a hero built in the first town and
// not yet placed: his whole mana, stored before he has an owner
// (R2-ENGINE-5853). A robe taken off leaves it (R2-ENGINE-6146); a change that
// derives him counts it anew, and a hero a file or a mission gave keeps his.
func secondNewHeroManaReserve(h *formHolding, i int) (uint32, bool) {
	if h.s.Mission != 0 || archiveIndex(i+1) != h.hero || len(h.s.Party) == 0 || (h.s.Party[0].Kept != nil && !h.s.Party[0].Kept.Built) || h.s.Party[0].Regeared {
		return 0, false
	}
	maximum, err := savedStructureValue(&h.doc.Objects[i], "ManaMax")
	return maximum, err == nil
}

// secondStoodState is the state word +0x50 the stand-down stores.
const secondStoodState = 12

// secondPartyState is a party member's state word where the engine keeps no
// order of his. A mission's placement stands each living member down before
// the first save (R2-ENGINE-5850), and the town stands a new companion down
// where the constructor's word stays the new hero's alone (R2-ENGINE-5854).
func secondPartyState(h *formHolding, i int) (uint32, bool) {
	r := &h.doc.Objects[i]
	raw, err := savedActorRaw(r, "U50", 4)
	if err != nil {
		return 0, false
	}
	state, hero := binary.LittleEndian.Uint32(raw), archiveIndex(i+1) == h.hero
	if h.s.Mission == 0 {
		return secondStoodState, state == townBuiltState && !hero
	}
	health, err := savedStructureValue(r, "Health")
	return secondStoodState, state == 0 && err == nil && sim.LifeStanding.Holds(int64(int16(health)), 0, false) && (hero || h.carriedMember(i))
}

// carriedMember reports whether record i is a member the party brought into
// the mission, by the map id his record holds.
func (h *formHolding) carriedMember(i int) bool {
	id, err := savedStructureValue(&h.doc.Objects[i], "T08")
	if err != nil {
		return false
	}
	for n := range h.s.CurrentPartyIDs {
		if n < len(h.s.Party) && h.s.Party[n].Saved != nil && uint32(h.s.Party[n].Saved.MapUnitID) == id {
			return true
		}
	}
	return false
}

// secondItemWords writes each current item's +0xe and +0x47 to its record.
func secondItemWords(h *formHolding) error {
	for _, row := range h.items {
		if row.Kind != 1 || row.Object == 0 || int(row.Object) > len(h.doc.Objects) {
			continue
		}
		for _, v := range []sav.DocumentValueData{{Name: "T0E", Value: uint32(row.Word.Word())}, {Name: "F47", Value: uint32(row.Word.Last())}} {
			if v.Value == 0 {
				continue
			}
			if err := savedStructureSetValue(&h.doc.Objects[row.Object-1], v.Name, v.Value); err != nil {
				return err
			}
		}
	}
	return nil
}
