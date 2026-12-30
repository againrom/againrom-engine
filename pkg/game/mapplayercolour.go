package game

import (
	"slices"

	"againrom/pkg/formats/alm"
)

// ownerColourSource is the column a mission's owners take their colour
// from: the owner's own ordinal, or the colour of its map player row.
type ownerColourSource uint8

const (
	ownerOrdinalColours ownerColourSource = iota
	playerRowColours
)

// missionColourSource is the column a mission's owners take: a mod's map
// always its player rows, a shipped map the game's files' column.
func missionColourSource(id missionIdentity, files *gameFiles) ownerColourSource {
	if id.modMap() {
		return playerRowColours
	}
	return files.shippedOwnerColours
}

// usePlayerColours gives each owner of m the colour source names. The
// ordinal column shades owner n as n, the shade an owner outside the table
// keeps.
func (mw *mapWorld) usePlayerColours(m *alm.Map, source ownerColourSource) {
	if m == nil {
		return
	}
	mw.playerColours = make([]uint32, len(m.Groups))
	for i, p := range m.Groups {
		mw.playerColours[i] = [...]uint32{ownerOrdinalColours: uint32(i + 1), playerRowColours: p.Color}[source]
	}
	if mw.view != nil {
		mw.view.SetPlayerColours(mw.playerColours)
	}
}

// playerNumbers are the numbers of players who join in the order of asked: the
// number one asks for, taken as it is, else the smallest of 1 to 15 that no
// player before him holds (R2-ENGINE-5673).
func playerNumbers(asked []uint8) []uint8 {
	out := make([]uint8, 0, len(asked))
	for _, n := range asked {
		if n == 0 {
			for n = 1; slices.Contains(out, n); n++ {
			}
		}
		out = append(out, n)
	}
	return out
}

// seatPlayerNumbers gives each numbered seat the colour row under its number.
// An owner between the map's roster and a seat keeps the shade of his slot.
func seatPlayerNumbers(c carrierSeat) error {
	mw := c.mw
	for _, s := range c.r.fill.seats {
		if s.number == 0 || s.slot == 0 {
			continue
		}
		for n := uint32(len(mw.playerColours)); n < s.slot; n++ {
			mw.playerColours = append(mw.playerColours, n+1)
		}
		mw.playerColours[s.slot-1] = uint32(s.number) - 1
		mw.showPlayerNumbers()
	}
	return nil
}

func (mw *mapWorld) showPlayerNumbers() {
	if mw.view != nil {
		mw.view.SetPlayerColours(mw.playerColours)
		mw.view.UseOwnerMinimapMark()
	}
}

func (mw *mapWorld) ownerShade(owner uint32) uint32 {
	if owner > 0 && uint64(owner) <= uint64(len(mw.playerColours)) {
		return mw.playerColours[owner-1] & 15
	}
	return owner & 15
}
