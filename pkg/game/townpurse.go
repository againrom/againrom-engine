package game

import "math"

// townPurse is how a game's town reads the participant's 32-bit purse
// (PARTY-MONEY-016). The first game's shop gate and school compare it signed
// (TOWN-563), so a purse a script took below zero shows negative and buys
// nothing; the second game's readers are unread and keep the unsigned reading
// (DIV-6129). The purse word keeps its 32 bits either way.
type townPurse struct{ signed bool }

// gold is the town balance of purse word w.
func (p townPurse) gold(w uint32) int {
	if p.signed {
		return int(int32(w))
	}
	return int(w)
}

// word is the purse word of town balance g, and whether g fits the game's
// reading of 32 bits.
func (p townPurse) word(g int) (uint32, bool) {
	low := 0
	if p.signed {
		low = math.MinInt32
	}
	return uint32(g), g >= low && g <= math.MaxUint32
}
