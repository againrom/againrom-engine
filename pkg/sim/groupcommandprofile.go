package sim

// runsGroupOrder reports whether opcode 6's sub-command sub acts in this
// game: the shared ten arms and, where dwells, sub-command 18.
func (p *groupRouteProfile) runsGroupOrder(sub int32) bool {
	return groupOrderSupported(sub) || p.dwells && sub == subCommandDwell
}

// scriptGuardProgramme is the programme byte a script's Guard or Dwell
// writes, its own number 1 or 18 in both games (R2-ENGINE-1893).
func scriptGuardProgramme(sub int32) uint8 {
	if sub == subCommandDwell {
		return secondGuardRoute
	}
	return orderGuard
}
