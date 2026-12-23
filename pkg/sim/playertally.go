package sim

import (
	"encoding/binary"
	"fmt"

	"againrom/pkg/scriptprofile"
)

// PlayerTally is a Player's three counts: kills of monsters (+0x48), kills of
// hero-typed units (+0x4c) and teardowns of the main character (+0x54).
// Monsters stays zero outside a session in a game whose Diary states that
// count.
type PlayerTally struct {
	Monsters, Players, Deaths uint32
}

// playerTallyMost is where the two saturated words of a save stop.
const playerTallyMost = 0xffff

// playerTallyFormVersion wraps only Worlds holding a nonzero tally.
const playerTallyFormVersion byte = 163

const playerTallyRowLen = 16

// PlayerTally is roster slot slot's counts; zero outside the roster.
func (w *World) PlayerTally(slot uint32) PlayerTally {
	if slot >= w.players() {
		return PlayerTally{}
	}
	return w.tallies[slot]
}

// SetPlayerTally seats a slot's counts from a saved Player or the town.
func (w *World) SetPlayerTally(slot uint32, t PlayerTally) bool {
	if slot >= w.players() {
		return false
	}
	// A session's counts go to the character file, whose fields are dwords and
	// hold the monster count in both games (HERO-247, R2-SESSION-517).
	if !w.build.SessionMap {
		t.Monsters = min(t.Monsters, diaryBodies[w.game.diary].monstersMost)
		t.Players, t.Deaths = min(t.Players, playerTallyMost), min(t.Deaths, playerTallyMost)
	}
	w.tallies[slot] = t
	return true
}

// tallyKill adds the victim to its credited killer's Player: the killer is a
// hero-typed unit that is not dead, the victim's type selects the count.
func (w *World) tallyKill(victim, killer Entity) {
	if !InPersistBand(killer.TypeID) || killer.Dead() || killer.Owner >= w.players() {
		return
	}
	t := w.tallies[killer.Owner]
	switch {
	case InPersistBand(victim.TypeID):
		t.Players++
	default:
		t.Monsters++
	}
	w.SetPlayerTally(killer.Owner, t)
}

// tallyDeath counts the teardown of a Player's main character.
func (w *World) tallyDeath(e Entity) {
	if !w.HumanOwner(e.Owner) || !w.mainBody(e) {
		return
	}
	t := w.PlayerTally(e.Owner)
	t.Deaths++
	w.SetPlayerTally(e.Owner, t)
}

func (w *World) appendPlayerTallies(b []byte) []byte {
	ws := beginWrapper(b)
	for slot, t := range w.tallies {
		if t == (PlayerTally{}) {
			continue
		}
		for _, v := range [4]uint32{uint32(slot), t.Monsters, t.Players, t.Deaths} {
			b = binary.LittleEndian.AppendUint32(b, v)
		}
	}
	if len(b) == ws.at {
		return b
	}
	return endWrapper(b, ws, playerTallyFormVersion)
}

func (w *World) unmarshalPlayerTallies(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed player tally section") }
	env, ok := readWrapper(data, playerTallyFormVersion)
	if !ok {
		return fail()
	}
	s := env.section()
	if len(s) == 0 || len(s)%playerTallyRowLen != 0 {
		return fail()
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	for at := 0; at < len(s); at += playerTallyRowLen {
		slot := binary.LittleEndian.Uint32(s[at:])
		if slot >= scriptprofile.MaxPlayers {
			return fail()
		}
		next.tallies[slot] = PlayerTally{binary.LittleEndian.Uint32(s[at+4:]), binary.LittleEndian.Uint32(s[at+8:]), binary.LittleEndian.Uint32(s[at+12:])}
	}
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	next.markAllSpeedSlowed()
	*w = next
	return nil
}

// TalliesMonsters reports whether the Player tally, not the Diary, states
// the monster count.
func (w *World) TalliesMonsters() bool { return diaryBodies[w.game.diary].monstersMost != 0 }
