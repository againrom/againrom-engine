package game

import "againrom/pkg/sim"

// purseGold is the town balance of the participant's 32-bit purse word
// (PARTY-MONEY-016). Both games compare the purse signed: the first game's
// shop gate and school (TOWN-563, TOWN-616), the second game's shop buy and
// client total (R2-ENGINE-3573, R2-ENGINE-3574). So a purse a script took
// below zero shows negative and buys nothing; the word keeps its 32 bits.
func purseGold(w uint32) int { return int(sim.GoldFromWord(w)) }

// A negative balance still fits the Money word. A larger balance keeps
// the nearest signed value there and the whole balance in the session.
func purseWord(g int) (uint32, bool) {
	word := sim.PurseWord(int64(g))
	return word, purseGold(word) == g
}
