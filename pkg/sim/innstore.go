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
	OfferPasses                   uint8          `json:",omitempty"`
	// Count is a hunt's kill count; zero on every other kind.
	Count uint8 `json:",omitempty"`
	// Progress is the kills counted toward Count; zero on every other kind.
	Progress uint8 `json:",omitempty"`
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
		hunt := q.Kind == innKill || q.Kind == innHunt
		if !hunt && (q.Kind < innEscort || q.Kind > innMessage || q.Target == 0 || q.Target == q.Giver || q.Count != 0) ||
			hunt && (q.Target != 0 || q.Kind == innKill && q.Count != 1 || q.Count == 0 || q.Count > innHuntMost) ||
			q.State > innOffered || q.Owner == 0 || q.Progress > q.Count ||
			q.Kind == innParcel && (q.Subject == 0 || q.Subject > 65535) ||
			len(q.Prizes) > 254 || q.Ready && q.State != innFinished || !q.Ready && len(q.Prizes) > 0 ||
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
