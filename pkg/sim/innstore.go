package sim

import (
	"encoding/json"
	"fmt"
	"slices"
)

type innRecords struct {
	InnQuests []InnQuest      `json:",omitempty"`
	InnGuests []BuildingVisit `json:",omitempty"`
}

type innRecordFields struct {
	InnQuests, InnGuests json.RawMessage
}

func (fields innRecordFields) decode() (innRecords, error) {
	var records innRecords
	var err error
	if len(fields.InnQuests) > 0 {
		records.InnQuests, err = currentROM2Rows[InnQuest](fields.InnQuests, maxROM2Groups)
		if err != nil {
			return records, err
		}
	}
	if len(fields.InnGuests) > 0 {
		records.InnGuests, err = currentROM2Rows[BuildingVisit](fields.InnGuests, maxROM2Groups)
	}
	return records, err
}

func (r innRecords) present() bool { return len(r.InnQuests) != 0 || len(r.InnGuests) != 0 }

func (r innRecords) clone() innRecords {
	return innRecords{InnQuests: cloneInnQuests(r.InnQuests), InnGuests: slices.Clone(r.InnGuests)}
}

type InnQuest struct {
	Kind, State                   uint8
	Owner, Giver, Target, Subject uint32
	Reward                        int32
	Duration, Start               uint32         `json:",omitempty"`
	Prizes                        []ItemInstance `json:",omitempty"`
	Ready                         bool           `json:",omitempty"`
	// Enchant is the worn slot 1..12 the last prize was copied from, the
	// enchant entry (R2-ENGINE-3890); zero when the list has none.
	Enchant     uint8 `json:",omitempty"`
	OfferPasses uint8 `json:",omitempty"`
	// Count is a hunt's kill count or a summons quest's threshold; zero on
	// every other kind.
	Count uint8 `json:",omitempty"`
	// Progress is the kills counted toward Count; zero on every other kind.
	Progress uint8 `json:",omitempty"`
	// Party is the owner of a group kill's or raid's group; zero on every
	// other kind.
	Party uint32 `json:",omitempty"`
}

// innTargets is what each quest kind keeps in Target: no Inn, another Inn
// than the giver, or the giving Inn itself.
var innTargets = map[uint8]uint8{innKill: 0, innHunt: 0, innGroupKill: 0, innRival: 0,
	innEscort: 1, innParcel: 1, innMessage: 1, innZombies: 2, innSkeletons: 2, innGhosts: 2, innIntercept: 2, innRaid: 2}

// validInnQuest reports whether q's fields fit its kind.
func validInnQuest(q InnQuest) bool {
	place, known := innTargets[q.Kind]
	switch {
	case !known,
		place == 0 && q.Target != 0,
		place == 1 && (q.Target == 0 || q.Target == q.Giver),
		place == 2 && q.Target != q.Giver,
		q.Party != 0 && q.Kind != innGroupKill && q.Kind != innRaid:
		return false
	}
	switch q.Kind {
	case innKill:
		return q.Count == 1
	case innHunt:
		return q.Count != 0 && q.Count <= innHuntMost
	case innZombies, innSkeletons, innGhosts:
		return q.Count >= 3 && q.Count <= 9 && q.Subject == 0
	case innParcel:
		return q.Count == 0 && q.Subject != 0 && q.Subject <= 65535
	}
	return q.Count == 0
}

func cloneInnQuests(rows []InnQuest) []InnQuest {
	out := slices.Clone(rows)
	for i, q := range out {
		out[i].Prizes = slices.Clone(q.Prizes)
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
	rows := r.InnQuests
	if len(rows) > maxROM2Groups {
		return fmt.Errorf("sim: too many inn quests")
	}
	for _, q := range rows {
		if !validInnQuest(q) || q.State > innOffered || q.Owner == 0 || q.Progress > q.Count ||
			len(q.Prizes) > 254 || q.Enchant > EquipSlots || q.Enchant != 0 && len(q.Prizes) == 0 || q.Ready && q.State != innFinished || !q.Ready && len(q.Prizes) > 0 ||
			q.OfferPasses > 121 || q.State != innOffered && q.OfferPasses != 0 {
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
