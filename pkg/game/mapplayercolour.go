package game

import "againrom/pkg/formats/alm"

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

func (mw *mapWorld) ownerShade(owner uint32) uint32 {
	if owner > 0 && uint64(owner) <= uint64(len(mw.playerColours)) {
		return mw.playerColours[owner-1] & 15
	}
	return owner & 15
}
