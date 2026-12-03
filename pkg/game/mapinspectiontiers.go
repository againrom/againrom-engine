package game

import (
	"image"
	"math"
	"sync"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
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
		out = append(out, unitTier{Face: uint16(k), Index: r.Index, Name: x.table.Units.EntryName(r.Index)})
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
	lang := ""
	if x.archives != nil {
		lang = x.archives.Base.Profile.Language
	}
	return words.For(lang).Text(id)
}

// AddUnitIdentity adds a unit at cell who is the identity choice value: a
// new record with that identity's class and secondary keys, keyed to it by
// the identity field's writer, as one edit, owned by the map's second roster
// slot when it has one and the first otherwise (DIV-3209).
func (s *mapInspectionEdits) AddUnitIdentity(cell image.Point, value int64) (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	return s.change(func(m *mapedit.Editor) (bool, error) {
		if err := s.admitCell(m, cell, "unit cell", ui.KindUnit, admitAdd); err != nil {
			return false, err
		}
		id, ok := s.identityOf(value)
		if !ok {
			return false, wordErr("editor.err.identity")
		}
		return s.placeRecord(m, cell, ui.KindUnit, value, id)
	})
}

// newUnitOwner is the roster slot a unit added to the map view takes: the
// map's second (its first when it has one).
func newUnitOwner(view *alm.Map) uint32 { return uint32(min(2, max(1, len(view.Groups)))) }

// placeNewUnit builds a new unit record with the format's two key words at
// cell, owned by newUnitOwner, and places it. The template unit is the map's
// first.
func placeNewUnit(m *mapedit.Editor, cell image.Point, keys [2]uint32) (int, error) {
	view, err := m.Map()
	if err != nil {
		return -1, err
	}
	x, y := cellWords(cell, newUnitFraction, newUnitFraction)
	rec, err := m.NewUnit(mapedit.UnitGiven{X: x, Y: y, Owner: newUnitOwner(view), Keys: keys})
	if err != nil {
		return -1, err
	}
	return m.PlaceUnit(rec)
}

// addNewUnit places a new unit of the identity id at cell. A row that places
// by copy keys it by server id and type id and refuses a map without a unit,
// a person (971 of 1066 installed persons carry the type id), and a type id
// of 0 (R2-ENGINE-2283), below 0 or oversize; the other row keys it by class
// and secondary key.
func (s *mapInspectionEdits) addNewUnit(m *mapedit.Editor, cell image.Point, id mapload.Identity) (int, error) {
	r := rowFor(m)
	if m.UnitCount() < r.minTemplateUnits {
		return -1, wordErr("editor.map.secondtemplate")
	}
	if word := r.unitRefusals[id.Kind]; word != "" {
		return -1, wordErr(word, s.inspector.identityName(id))
	}
	placement, ok := mapload.Place(alm.Unit{}, id, s.inspector.table, s.mission())
	if !ok {
		return -1, wordErr("editor.err.identitykey")
	}
	var keys [2]uint32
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
			keys[i] = placement.ServerID
		case "field08":
			typeID, _, _ := data.UnitKeyPair(s.inspector.table.Units.EntryParams(id.Row))
			if typeID <= 0 || typeID > math.MaxInt16 {
				return -1, wordErr("editor.map.secondtypeid", s.inspector.identityName(id))
			}
			keys[i] = uint32(typeID)
		}
	}
	return placeNewUnit(m, cell, keys)
}
