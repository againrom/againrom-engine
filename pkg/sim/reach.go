package sim

// InReach reports whether attacker a's blow would reach t: the blow's own test,
// exported so a front end that voices the swing asks the same boundary. It is a
// pure read.
func (w *World) InReach(a, t Entity) bool { return w.blowInReach(a, t) }
