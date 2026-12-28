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

type relationLine struct {
	bit, local, other byte
	gained, lost      int
	patch             bool
}

var firstRelationLines = []relationLine{
	{8, 0, 2, 142, 144, false},
	{1, 1, 0, 148, 146, false},
}

// R2-ENGINE-2652, R2-ENGINE-7878. The local byte also contributes its own bits.
var secondRelationLines = []relationLine{
	{8, 8, 16, patchSlotSightNotices, patchSlotSightNotices + 2, true},
	{64, 64, 1, 148, 146, false},
	{32, 32, 2, 142, 144, false},
}

func (files *gameFiles) relationWord(local, other byte) byte {
	var v byte
	for _, r := range files.relationLines {
		if local&r.local != 0 || other&r.other != 0 {
			v |= r.bit
		}
	}
	return v
}
func (mw *mapWorld) diplomacyRow() map[uint32]byte {
	files := mw.files()
	row, now := map[uint32]byte{}, mw.world.Relations()
	for _, other := range mw.lockstep.players {
		if other == mw.localSlot || other < files.firstRelationSlot {
			continue
		}
		row[other] = files.relationWord(now.Byte(mw.localSlot, other), now.Byte(other, mw.localSlot))
	}
	return row
}

// Each change requests sound 15. A local war order skips its echo (MENU-517).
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
			changed &^= diplomacyBits[ui.DiplomacyEnemy]
		}
		for _, r := range mw.files().relationLines {
			if changed&r.bit == 0 {
				continue
			}
			row := r.lost
			if now[other]&r.bit != 0 {
				row = r.gained
			}
			if r.patch {
				pair := mw.view.Words().SightNotices[(row-patchSlotSightNotices)/2]
				if pair[0] == "" && pair[1] == "" {
					continue
				}
				mw.postNameParts(pair[0], pair[1], other, relationLineLife)
			} else if !mw.postNameLine(row, other, relationLineLife) {
				continue
			}
			mw.view.PlayUISound(ui.UISoundQuestNotice)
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
	mw.postNameParts(lines[row], lines[row+1], owner, life)
	return true
}

func (mw *mapWorld) postNameParts(prefix, suffix string, owner uint32, life time.Duration) {
	if !strings.HasSuffix(prefix, " ") {
		prefix += " "
	}
	if !strings.HasPrefix(suffix, " ") {
		suffix = " " + suffix
	}
	mw.view.PostMessage(prefix+mw.cheatDisplayPlayerName(owner)+suffix, ui.MessageWhite, life)
}
