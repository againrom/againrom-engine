package game

import (
	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// A Player record states kills of monsters in F48, kills of hero-typed units
// in F4C and the main character's deaths in F54.

// killCount is a stored monster kill count as LOAD takes it. A zero stored
// without the key reads as the key, and kills counted on top of it stand above
// the key (R2-ENGINE-323); no play reaches that number.
func killCount(stored uint32) uint32 {
	if stored >= sav.UnkeyedZero {
		return stored - sav.UnkeyedZero
	}
	return stored
}

func savedPlayerTally(r *sav.DocumentRecordData) (t sim.PlayerTally, err error) {
	for name, at := range map[string]*uint32{"F48": &t.Monsters, "F4C": &t.Players, "F54": &t.Deaths} {
		if *at, err = savedStructureValue(r, name); err != nil {
			return sim.PlayerTally{}, err
		}
	}
	t.Monsters = killCount(t.Monsters)
	return t, nil
}

// writePlayerTally writes t over r.
func writePlayerTally(r *sav.DocumentRecordData, t sim.PlayerTally) error {
	if err := savedActorSetValue(r, "F48", t.Monsters); err != nil {
		return err
	}
	if err := savedActorSetValue(r, "F4C", t.Players); err != nil {
		return err
	}
	return savedActorSetValue(r, "F54", t.Deaths)
}

func archivedPlayerTally(player *sav.Record) sim.PlayerTally {
	if player == nil {
		return sim.PlayerTally{}
	}
	return sim.PlayerTally{Monsters: killCount(player.Value["F48"]), Players: player.Value["F4C"], Deaths: player.Value["F54"]}
}

// projectTownTally writes the town's counts into the local Player of a city
// document.
func projectTownTally(doc *sav.DocumentData, t sim.PlayerTally) error {
	for i := range doc.Objects {
		r := &doc.Objects[i]
		if r.Class != "Player" {
			continue
		}
		participant, err := savedStructureValue(r, "Participant")
		if err != nil {
			return err
		}
		if participant == 0 {
			if err := writePlayerTally(r, t); err != nil {
				return err
			}
		}
	}
	return nil
}

func carryTownTally(c carrierTown) error {
	if c.t != nil && c.w != nil {
		c.t.tally = c.w.PlayerTally(sim.SelfSlot)
		c.t.tally.Monsters = killCount(c.t.tally.Monsters)
	}
	return nil
}

// seatTownTally gives a fresh mission the town's counts, and a fresh session
// those of its players' character files (HERO-246).
func seatTownTally(c carrierSeat) error {
	if c.r.fresh() {
		for _, s := range c.r.fill.seats {
			c.ms.World.SetPlayerTally(s.slot, s.tally)
		}
	}
	if c.r.fresh() && c.r.town != nil && len(c.r.fill.seats) == 0 {
		c.ms.World.SetPlayerTally(c.r.fill.localRosterSlot(), c.r.town.tally)
	}
	return nil
}
