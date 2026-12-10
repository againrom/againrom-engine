package game

import "math"

// purseGold is the town balance of the participant's 32-bit purse word
// (PARTY-MONEY-016). Both games compare the purse signed: the first game's
// shop gate and school (TOWN-563, TOWN-616), the second game's shop buy and
// client total (R2-ENGINE-3573, R2-ENGINE-3574). So a purse a script took
// below zero shows negative and buys nothing; the word keeps its 32 bits.
func purseGold(w uint32) int { return int(int32(w)) }

// purseWord is the purse word of town balance g, and whether g fits 32 bits.
// A balance above the signed range is a session an older build wrote with
// an unsigned reading; it keeps the same word.
func purseWord(g int) (uint32, bool) {
	return uint32(g), g >= math.MinInt32 && g <= math.MaxUint32
}
