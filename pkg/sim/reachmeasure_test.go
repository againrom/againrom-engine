package sim

// strikeDistance is the cell-centre strike distance the reach tests compare
// against.
func strikeDistance(a, t Entity) int32 {
	return strikeDistanceFrom(reachCellCentre, nil, a, t)
}
