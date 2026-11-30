package scriptprofile

// OuterCellAt is the one place that orders a relation's cells outside the
// first game's square. For a side by side matrix it returns the index of cell
// [from][to] among those cells in row-major order: a row inside the square
// gives its columns from FirstPlayers on, a row past it gives every column.
// It reports false for a cell inside the square, which the first game's typed
// block holds.
func OuterCellAt(side, from, to int) (int, bool) {
	if from < FirstPlayers {
		if to < FirstPlayers {
			return 0, false
		}
		return from*(side-FirstPlayers) + to - FirstPlayers, true
	}
	return FirstPlayers*(side-FirstPlayers) + (from-FirstPlayers)*side + to, true
}

// OuterCellCount is how many cells of a side by side matrix lie outside the
// first game's square; zero for a side that does not exceed it.
func OuterCellCount(side int) int {
	if side <= FirstPlayers {
		return 0
	}
	return side*side - FirstPlayers*FirstPlayers
}
