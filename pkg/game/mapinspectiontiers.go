package game

import (
	"image"
	"math"
	"sync"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// unitTier is one Units row a creature's class offers: the secondary key
// (`+0x0a`, the row's face column) that selects it, the row, and the row's
// name in the install's own bytes.
type unitTier struct {
	Face  uint16
	Index int
	Name  string
}

// tiersOf lists, in key order, each secondary key 0..255 that resolves u's
// class through the Units arm to a row no lower key already reached
// (ALM-CLS-052, UNIT-PROTO-008). It is empty for a human placement, one that
// another arm takes, and a missing table.
func (x *MapInspector) tiersOf(u alm.Unit) []unitTier {
	if x.table == nil {
		return nil
	}
	// Only the keys resolution reads remain in the cache key.
	key := alm.Unit{ClassID: u.ClassID, Flags: u.Flags, DefID: u.DefID, ServerID: u.ServerID}
	if c := x.tiers; c != nil {
		c.mu.Lock()
		defer c.mu.Unlock()
		if tiers, ok := c.byKey[key]; ok {
			return tiers
		}
	}
	var out []unitTier
	seen := map[int]bool{}
	for k := 0; k <= math.MaxUint8; k++ {
		probe := u
		probe.ClassSubID = uint16(k)
		r := mapload.Resolve(probe, x.table)
		if r.Arm != mapload.ArmUnits || !r.Found() || seen[r.Index] {
			continue
		}
		seen[r.Index] = true
		out = append(out, unitTier{Face: uint16(k), Index: r.Index, Name: x.fontUTF8(x.table.Units.EntryName(r.Index))})
	}
	if c := x.tiers; c != nil {
		if c.byKey == nil {
			c.byKey = map[alm.Unit][]unitTier{}
		}
		c.byKey[key] = out
	}
	return out
}

// tierCache holds tiersOf's answers by the keys resolution reads. The table
// it was filled from is the inspector's, which never changes.
type tierCache struct {
	mu    sync.Mutex
	byKey map[alm.Unit][]unitTier
}

// word is the install language's editor word id as UTF-8 text.
func (x *MapInspector) word(id string) string {
	return words.For(x.pageLanguage()).Text(id)
}

// AddUnitIdentity adds a unit at cell who is the identity choice value: a
// new record with that identity's class and secondary keys, keyed to it by
// the identity field's writer, as one edit, owned by the map's second roster
// slot when it has one and the first otherwise (DIV-3209).
func (s *mapInspectionEdits) AddUnitIdentity(cell image.Point, value int64) (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	return s.change(func(m *mapedit.Editor) (bool, error) {
		if err := s.admitCell(m, cell, wordRef("editor.cell.unit"), ui.KindUnit, admitAdd); err != nil {
			return false, err
		}
		id, ok := s.identityOf(value)
		if !ok {
			return false, wordErr("editor.err.identity")
		}
		return s.placeRecord(m, cell, ui.KindUnit, value, id)
	})
}

// newRecordOwner is the roster slot a new unit or structure of the map view
// starts with, until the author chooses another: of the players the human does
// not play, the one with most of the map's records of kind, the first of them
// where none has any. The game seats the human at sim.SelfSlot; his party
// arrives by itself, and a building of his opens the fog round it
// (TERR-FOG-276). A map with no other player gives the human's slot.
func newRecordOwner(view *alm.Map, kind ui.RecordKind) uint32 {
	held := make([]int, len(view.Groups)+1)
	count := func(slot uint32) {
		if slot < uint32(len(held)) {
			held[slot]++
		}
	}
	if kind == ui.KindStructure {
		for _, o := range view.Objects {
			count(o.Field0E & 0xffff)
		}
	} else {
		for _, u := range view.Units {
			count(u.Owner)
		}
	}
	best := 0
	for slot := 1; slot < len(held); slot++ {
		if slot != sim.SelfSlot && (best == 0 || held[slot] > held[best]) {
			best = slot
		}
	}
	if best == 0 {
		return sim.SelfSlot
	}
	return uint32(best)
}

// placeNewUnit builds a new unit record with the format's two key words and
// the flag word at cell, owned by newRecordOwner, and places it.
func placeNewUnit(m *mapedit.Editor, cell image.Point, keys [2]uint32, flags uint32) (int, error) {
	view, err := m.Map()
	if err != nil {
		return -1, err
	}
	x, y := cellWords(cell, newUnitFraction, newUnitFraction)
	rec, err := m.NewUnit(mapedit.UnitGiven{X: x, Y: y, Owner: newRecordOwner(view, ui.KindUnit), Keys: keys, Flags: flags})
	if err != nil {
		return -1, err
	}
	return m.PlaceUnit(rec)
}

// addNewUnit places a new unit of the identity id at cell, keyed by class and
// secondary key or by server id and lookup word. The second pair carries the
// person flag, which picks the Humans rows (R2-ENGINE-2654), and refuses a
// type id the lookup word cannot hold (R2-ENGINE-2283).
func (s *mapInspectionEdits) addNewUnit(m *mapedit.Editor, cell image.Point, id mapload.Identity) (int, error) {
	placement, ok := mapload.Place(alm.Unit{}, id, s.inspector.table, s.mission())
	if !ok {
		return -1, wordErr("editor.err.identitykey")
	}
	var keys [2]uint32
	var flags uint32
	for i, field := range m.NewUnitKeys() {
		switch field {
		case "class":
			keys[i] = uint32(uint16(placement.ClassID))
		case "tier":
			keys[i] = uint32(placement.ClassSubID)
		case "definition":
			if placement.ServerID == 0 {
				return -1, wordErr("editor.err.identitykey")
			}
			keys[i], flags = placement.ServerID, placement.Flags
		case "field08":
			var typeID int32
			if id.Kind == mapload.UnitPerson {
				typeID, _ = data.HumanTypeID(s.inspector.table.Humans.EntryParams(id.Row))
			} else {
				typeID, _, _ = data.UnitKeyPair(s.inspector.table.Units.EntryParams(id.Row))
			}
			if typeID <= 0 || typeID > math.MaxInt16 {
				return -1, wordErr("editor.map.secondtypeid", s.inspector.identityName(id))
			}
			keys[i] = uint32(typeID)
		}
	}
	return placeNewUnit(m, cell, keys, flags)
}
