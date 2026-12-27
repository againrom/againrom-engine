package sim

import "strings"

// InnAllyRow is one Units row the Inn's ally chooser reads: its name, its
// class word (parameter 29), its face (parameter 30) and its experience
// value (parameter 37) (R2-ENGINE-4230, R2-ENGINE-4231).
type InnAllyRow struct {
	Name          string
	TypeID, Face  int32
	ExperienceVal int32
}

// innAllyRowSkipped is the chooser's row test (R2-ENGINE-4230): an empty
// name, a name holding ".5", a class word outside 0x40..0x62, the classes
// 0x52 and 0x59, and class 0x45 with face 1 never enter the choice.
func innAllyRowSkipped(r InnAllyRow) bool {
	return r.Name == "" || strings.Contains(r.Name, ".5") || r.TypeID < 0x40 || r.TypeID > 0x62 ||
		r.TypeID == 0x52 || r.TypeID == 0x59 || r.TypeID == 0x45 && r.Face == 1
}

// innAllyChoice is the ally the reward list offers for the argument v: the
// first row with the highest experience value above 1 and at most v; false
// when no row qualifies (R2-ENGINE-4231).
func innAllyChoice(rows []InnAllyRow, v int32) (InnAllyRow, bool) {
	best, found := int32(1), false
	var pick InnAllyRow
	for _, r := range rows {
		if innAllyRowSkipped(r) || r.ExperienceVal > v || r.ExperienceVal <= best {
			continue
		}
		best, pick, found = r.ExperienceVal, r, true
	}
	return pick, found
}

// innAllyHeld reports whether the owner's units hold an unsummoned unit above
// -10 health of a chooser class: the gate that withholds the ally entry
// (R2-ENGINE-4231). No name is tested; class 0x45 with level byte 1 is not
// counted.
func (w *World) innAllyHeld(owner uint32) bool {
	for _, e := range w.entities {
		if e.Owner != owner || e.summonKey != 0 || LifeBones.Holds(int64(e.HP), 0, false) || e.TypeID < 0x40 || e.TypeID > 0x62 ||
			e.TypeID == 0x52 || e.TypeID == 0x59 || e.TypeID == 0x45 && w.innLevel(e) == 1 {
			continue
		}
		return true
	}
	return false
}

// innAlly is the ally entry's word, class word OR level byte shifted 8, for a
// reward x; zero when the map holds no Units table, the gate holds or no row
// qualifies. The argument is x / 16 truncated toward zero.
func (w *World) innAlly(owner uint32, x int32) uint16 {
	if w.innMap.AllyRows == nil || w.innAllyHeld(owner) {
		return 0
	}
	row, ok := innAllyChoice(w.innMap.AllyRows(), x/16)
	if !ok {
		return 0
	}
	return uint16(row.TypeID) | uint16(row.Face)<<8
}

// innAllyJoin is the ally entry's selection: the Units row the word names is
// built for the visitor's player and placed by the positioning search at the
// visitor's cell with radius 5 (R2-ENGINE-2369). An absent row or a failed
// placement leaves the list spent.
func (w *World) innAllyJoin(e Entity, word uint16) bool {
	if w.innMap.AllyCreature == nil {
		return true
	}
	c, ok := w.innMap.AllyCreature(int32(word&0xff), int32(word>>8))
	if !ok {
		return true
	}
	actor := c.Actor
	actor.Owner, actor.summonKey = e.Owner, 0
	id, err := w.createActor(actor, c.Pack, c.Worn, e.X, e.Y, secondPlacement(e.X, e.Y, 5), true)
	if err == nil {
		w.dressAdded(id, c.Positions)
		w.setInnLevel(id, uint8(word>>8))
		w.castObservation.recordCreatedActor(id, c.Name)
	}
	return true
}
