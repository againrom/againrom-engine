package base

// GameRow is one game the engine runs, stated as data: the files that tell
// its install apart, its edition, the profile of an install of it no known
// build or language names, and the words a mod names all its bases by.
type GameRow struct {
	Game Game

	// Marks are the files an install of the game ships beside the five
	// archives. A root holding every one of them is the game's; a row with
	// none fits every root.
	Marks []string

	Edition Edition

	// Unrecognised is the profile of a root of the game that matches no
	// known build and no known language.
	Unrecognised Profile

	// ModFamily are the words a mod's applies-to list names every base of
	// the game by, beside each base's own id.
	ModFamily []string

	// NoTableArchive is that a loose definition table stands for world.res
	// (DAT-137).
	NoTableArchive bool
}

// games is the one table of games. The first row is the default game: the
// empty Game, a game without a row and a root holding no other row's marks
// are it. A further game is a further row.
var games = []GameRow{
	{Game: GameROM1, Edition: firstEdition, Unrecognised: unrecognised, ModFamily: []string{"rom1"}, NoTableArchive: true},
	{Game: GameROM2, Marks: []string{"allods2.exe", "scenario.dll"}, Edition: secondEdition, Unrecognised: unrecognisedROM2, ModFamily: []string{"rom2"}},
}

// Games are the games the engine runs, in table order.
func Games() []Game {
	out := make([]Game, len(games))
	for i, r := range games {
		out[i] = r.Game
	}
	return out
}

// row is g's row; the empty game and a game without a row read the default
// game's.
func (g Game) row() *GameRow {
	for i := range games {
		if games[i].Game == g {
			return &games[i]
		}
	}
	return &games[0]
}

// ModFamily are the words a mod's applies-to list names every base of game g
// by.
func (g Game) ModFamily() []string { return g.row().ModFamily }

// rootGame is the row of the game whose marks a root holds, by present: the
// row with the most marks among those whose every mark is present. Every
// mark of every row is asked, so an ambiguous name is reported whichever
// row it belongs to.
func rootGame(present func(name string) (bool, error)) (*GameRow, error) {
	var best *GameRow
	for i := range games {
		r, all := &games[i], true
		for _, name := range r.Marks {
			ok, err := present(name)
			if err != nil {
				return nil, err
			}
			all = all && ok
		}
		if all && (best == nil || len(r.Marks) > len(best.Marks)) {
			best = r
		}
	}
	if best == nil {
		best = &games[0]
	}
	return best, nil
}

// unrecognisedID reports whether id is the id of some game's unrecognised
// build.
func unrecognisedID(id string) bool {
	for _, r := range games {
		if r.Unrecognised.ID == id {
			return true
		}
	}
	return false
}
