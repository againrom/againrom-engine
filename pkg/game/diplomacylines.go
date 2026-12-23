package game

import (
	"slices"
	"strings"
	"time"

	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// relationLineLife is how long a diplomacy line stands (MENU-517).
const relationLineLife = 3 * time.Second

// The two states of a diplomacy row's cell a line tells: the other player is
// allied with the local one, and the local player is at war with him.
const (
	relationRowAllied byte = 1 << 3
	relationRowWar    byte = 1 << 0
)

// diplomacyLineRows is the main.txt line before the player's name for each
// state gained and lost; the line after it follows the name (MENU-517).
var diplomacyLineRows = [...]struct {
	bit          byte
	gained, lost int
}{
	{relationRowAllied, 142, 144},
	{relationRowWar, 148, 146},
}

// diplomacyRow is the local player's own row as the message carries it: for
// each other human player, whether that player allied himself with the local
// one and whether the local one is at war with him (MENU-517).
func (mw *mapWorld) diplomacyRow() map[uint32]byte {
	row, now := map[uint32]byte{}, mw.world.Relations()
	for _, other := range mw.lockstep.players {
		if other == mw.localSlot {
			continue
		}
		var v byte
		if now.Byte(other, mw.localSlot)&2 != 0 {
			v |= relationRowAllied
		}
		if now.Byte(mw.localSlot, other)&1 != 0 {
			v |= relationRowWar
		}
		row[other] = v
	}
	return row
}

// observeDiplomacy posts one line with the sound of slot 15 for each state of
// the row that changed since the last turn. The local player's own word in
// cmds posts none: his row is not sent back to him (MENU-517).
func (mw *mapWorld) observeDiplomacy(cmds []sim.Command) {
	was, now := mw.lockstep.diplomacy, mw.diplomacyRow()
	mw.lockstep.diplomacy = now
	if mw.view == nil {
		return
	}
	for _, other := range mw.lockstep.players {
		old, known := was[other]
		if !known || other == mw.localSlot {
			continue
		}
		changed := old ^ now[other]
		if slices.ContainsFunc(cmds, func(c sim.Command) bool {
			return c.Kind == sim.KindSetRelation && c.Player == mw.localSlot && c.X == int32(other)
		}) {
			changed &^= relationRowWar
		}
		for _, r := range diplomacyLineRows {
			if changed&r.bit == 0 {
				continue
			}
			row := r.lost
			if now[other]&r.bit != 0 {
				row = r.gained
			}
			if mw.postNameLine(row, other, relationLineLife) {
				mw.view.PlayUISound(ui.UISoundQuestNotice)
			}
		}
	}
}

// postNameLine posts a player's name between main.txt lines row and row+1,
// white. It reports false where the install holds no such lines.
func (mw *mapWorld) postNameLine(row int, owner uint32, life time.Duration) bool {
	if mw.mission == nil || mw.mission.src == nil {
		return false
	}
	lines := installText(mw.mission.src, cheatLinesSource.at(), InstallTextCode(mw.mission.src, mw.mission.edition())).lines()
	if row < 0 || row+1 >= len(lines) {
		return false
	}
	prefix, suffix := lines[row], lines[row+1]
	if !strings.HasSuffix(prefix, " ") {
		prefix += " "
	}
	if !strings.HasPrefix(suffix, " ") {
		suffix = " " + suffix
	}
	mw.view.PostMessage(prefix+mw.cheatDisplayPlayerName(owner)+suffix, ui.MessageWhite, life)
	return true
}
