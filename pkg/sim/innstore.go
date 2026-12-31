package sim

import (
	"encoding/json"
	"fmt"
	"slices"
)

type innRecords struct {
	InnQuests []InnQuest      `json:",omitempty"`
	InnGuests []BuildingVisit `json:",omitempty"`
	// InnPasses are the Inns whose counter is above 0, ascending by key.
	InnPasses []InnPasses `json:",omitempty"`
	InnKills  []InnKill   `json:",omitempty"`
}

type InnKill struct {
	Killer      uint32   `json:",omitempty"`
	HasUnit     bool     `json:",omitempty"`
	Unit        EntityID `json:",omitempty"`
	Key         uint32   `json:",omitempty"`
	LastOfGroup bool     `json:",omitempty"`
	Group       uint32   `json:",omitempty"`
	Party       uint32   `json:",omitempty"`
	LastOfOwner bool     `json:",omitempty"`
	Owner       uint32   `json:",omitempty"`
}

// InnPasses is the counter of the Inn with key Inn: the building passes since
// it was made or last cleared its offers (R2-ENGINE-5079).
type InnPasses struct {
	Inn    uint32
	Passes uint8
}

// innPassLimit is the count above which an Inn with no visitor clears its
// offers; the counter is held at one above it while a visitor stays.
const innPassLimit = 0x78

type innRecordFields struct {
	InnQuests, InnGuests, InnPasses, InnKills json.RawMessage
}

func (fields innRecordFields) decode() (innRecords, error) {
	var records innRecords
	var err error
	if len(fields.InnQuests) > 0 {
		// An older save's offer carries its own count, which is dropped.
		rows, err := currentROM2Rows[struct {
			InnQuest
			OfferPasses uint8
		}](fields.InnQuests, maxROM2Groups)
		if err != nil {
			return records, err
		}
		for _, row := range rows {
			records.InnQuests = append(records.InnQuests, row.InnQuest)
		}
	}
	if len(fields.InnGuests) > 0 {
		records.InnGuests, err = currentROM2Rows[BuildingVisit](fields.InnGuests, maxROM2Groups)
		if err != nil {
			return records, err
		}
	}
	if len(fields.InnPasses) > 0 {
		records.InnPasses, err = currentROM2Rows[InnPasses](fields.InnPasses, maxROM2Groups)
		if err != nil {
			return records, err
		}
	}
	if len(fields.InnKills) > 0 {
		records.InnKills, err = currentROM2Rows[InnKill](fields.InnKills, maxROM2Groups)
	}
	return records, err
}

func (r innRecords) present() bool {
	return len(r.InnQuests) != 0 || len(r.InnGuests) != 0 || len(r.InnPasses) != 0 || len(r.InnKills) != 0
}

// saved is a copy of what a SAV keeps: every record but the counters, which a
// LOAD starts again at 0 (R2-ENGINE-5676). A SAV has no place for the kills
// that wait, so it holds them counted.
func (r innRecords) saved() innRecords {
	out := innRecords{InnQuests: cloneInnQuests(r.InnQuests), InnGuests: slices.Clone(r.InnGuests)}
	for _, ev := range r.InnKills {
		out.creditKill(ev)
	}
	return out
}

// restoreMissionInns gives w the quests and the visitors of a mission file. A
// row of no unit inside an Inn, or of no quest, is left out alone.
func (w *World) restoreMissionInns(quests []InnQuest, guests []BuildingVisit, leftOut func(error) error) error {
	var next innRecords
	for _, q := range quests {
		if err := (innRecords{InnQuests: []InnQuest{q}}).validate(); err != nil {
			if err := leftOut(err); err != nil {
				return err
			}
			continue
		}
		next.InnQuests = append(next.InnQuests, q)
	}
	for _, v := range guests {
		i := indexOfEntity(w.entities, v.Entity)
		s, ok := w.scriptStructure(v.Structure, true)
		if i < 0 || !w.entities[i].OffMap || !ok || w.BuiltClass(s.Kind) != VisitInn {
			if err := leftOut(fmt.Errorf("sim: unit %d is not inside inn %d", v.Entity, v.Structure)); err != nil {
				return err
			}
			continue
		}
		next.InnGuests = append(next.InnGuests, v)
	}
	if err := next.validate(); err != nil {
		return leftOut(err)
	}
	w.inn = next.saved()
	return nil
}

// RestartInnPasses sets every Inn's counter to 0, as a LOAD does.
func (w *World) RestartInnPasses() { w.inn.InnPasses = nil }

// innRecordFormVersion carries the Inn records of a World without the second
// game's script section, which carries its own; a World with none writes no
// form, so every first-game World without an Inn keeps its bytes.
const innRecordFormVersion byte = 156

func (w *World) appendInnRecords(b []byte) []byte {
	if w.game.holdsScriptState || !w.inn.present() {
		return b
	}
	ws := beginWrapper(b)
	raw, _ := json.Marshal(w.inn)
	return endWrapper(append(b, raw...), ws, innRecordFormVersion)
}

func (w *World) unmarshalInnRecords(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed Inn record section") }
	env, ok := readWrapper(data, innRecordFormVersion)
	if !ok {
		return fail()
	}
	var fields innRecordFields
	if err := json.Unmarshal(env.section(), &fields); err != nil {
		return fail()
	}
	records, err := fields.decode()
	if err != nil || !records.present() || records.validate() != nil {
		return fail()
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	next.inn = records
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}

type InnQuest struct {
	Kind, State                   uint8
	Owner, Giver, Target, Subject uint32
	Reward                        int32
	Duration, Start               uint32 `json:",omitempty"`
	// Arrived is the clock at the arrival of a delivery under a time limit;
	// zero before it, without a limit and in an older save.
	Arrived uint32         `json:",omitempty"`
	Prizes  []ItemInstance `json:",omitempty"`
	// PrizeCounts is each prize item's unit count when one entry holds more
	// than one unit; empty means one unit each (R2-ENGINE-3970).
	PrizeCounts []uint16 `json:",omitempty"`
	Ready       bool     `json:",omitempty"`
	// Enchant is the worn slot the last prize was copied from, the
	// enchant entry (R2-ENGINE-3890); zero when the list has none.
	Enchant uint8 `json:",omitempty"`
	// Ally is the ally entry's word, class word OR level byte shifted 8
	// (R2-ENGINE-4231); zero when the list has none.
	Ally uint16 `json:",omitempty"`
	// Count is a hunt's kill count or a summons quest's threshold; zero on
	// every other kind.
	Count uint8 `json:",omitempty"`
	// Progress is the kills counted toward Count; zero on every other kind.
	Progress uint8 `json:",omitempty"`
	// Party is the owner of a group kill's or raid's group; zero on every
	// other kind.
	Party uint32 `json:",omitempty"`
	// SeenClass is a unit subject's class plus one and SeenCol, SeenRow its
	// cell, as the quest was taken; the card names the unit from them once the
	// unit has left the world. Zero on every other kind.
	SeenClass        int32 `json:",omitempty"`
	SeenCol, SeenRow int32 `json:",omitempty"`
}

// NamesUnit reports that Subject is the number of a unit.
func (q InnQuest) NamesUnit() bool {
	row, _ := innKindOf(q.Kind)
	return row.subject == InnSubjectUnit || row.subject == InnSubjectHero
}

// validInnQuest reports whether q's fields fit its kind's row.
func validInnQuest(q InnQuest) bool {
	row, known := innKindOf(q.Kind)
	return known && row.valid(q)
}

func cloneInnQuests(rows []InnQuest) []InnQuest {
	out := slices.Clone(rows)
	for i, q := range out {
		out[i].Prizes = slices.Clone(q.Prizes)
		out[i].PrizeCounts = slices.Clone(q.PrizeCounts)
		for n, item := range q.Prizes {
			out[i].Prizes[n] = item.Clone()
		}
	}
	return out
}

func (r innRecords) validate() error {
	if len(r.InnGuests) > maxROM2Groups {
		return fmt.Errorf("sim: too many inn visitors")
	}
	seen := make(map[EntityID]bool, len(r.InnGuests))
	for _, v := range r.InnGuests {
		if v.Class != VisitInn || seen[v.Entity] {
			return fmt.Errorf("sim: invalid inn visitor %d", v.Entity)
		}
		seen[v.Entity] = true
	}
	if len(r.InnPasses) > maxROM2Groups {
		return fmt.Errorf("sim: too many inn counters")
	}
	for i, p := range r.InnPasses {
		if p.Passes == 0 || p.Passes > innPassLimit+1 || i > 0 && p.Inn <= r.InnPasses[i-1].Inn {
			return fmt.Errorf("sim: invalid counter of inn %d", p.Inn)
		}
	}
	if len(r.InnKills) > maxROM2Groups {
		return fmt.Errorf("sim: too many pending inn kills")
	}
	for _, k := range r.InnKills {
		if !k.HasUnit && !k.LastOfGroup && !k.LastOfOwner ||
			!k.HasUnit && (k.Unit != 0 || k.Key != 0) ||
			!k.LastOfGroup && (k.Group != 0 || k.Party != 0) ||
			!k.LastOfOwner && k.Owner != 0 {
			return fmt.Errorf("sim: invalid pending inn kill")
		}
	}
	rows := r.InnQuests
	if len(rows) > maxROM2Groups {
		return fmt.Errorf("sim: too many inn quests")
	}
	for _, q := range rows {
		if !validInnQuest(q) || q.State > innOffered || q.Owner == 0 || q.Progress > q.Count ||
			len(q.Prizes) > 254 || len(q.PrizeCounts) != 0 && len(q.PrizeCounts) != len(q.Prizes) ||
			q.Enchant != 0 && len(q.Prizes) == 0 || q.Ally != 0 && !q.Ready || q.Ready && q.State != innFinished || !q.Ready && len(q.Prizes) > 0 {
			return fmt.Errorf("sim: invalid inn quest for player %d at inn %d", q.Owner, q.Giver)
		}
		for _, u := range q.Prizes {
			if u.Code == 0 || u.ObjectID != 0 || len(u.Effects) > 4096 || u.ValidateWeight() != nil {
				return fmt.Errorf("sim: invalid inn reward")
			}
		}
	}
	return nil
}
