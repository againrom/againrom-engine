package sim

// strikeDistance is the strike distance of two bodies at rest on their cells.
func strikeDistance(a, t Entity) int32 {
	return strikeDistanceFrom(reachFinePoint, &World{}, a, t)
}
