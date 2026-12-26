package base

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"againrom/pkg/formats/res"
	"againrom/pkg/installpath"
)

// GameRow is one game the engine runs, stated as data: the archive entries
// that tell its install apart, its edition, the profile of an install of it no known
// build or language names, and the words a mod names all its bases by.
type GameRow struct {
	Game Game

	// Marks are entries of the game's archives, each as "archive/entry". A
	// root whose archives hold every one of them is the game's; a row with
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
	{Game: GameROM2, Marks: []string{"world/data/itemname.bin"}, Edition: secondEdition, Unrecognised: unrecognisedROM2, ModFamily: []string{"rom2"}},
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

// MixedError is a root whose main archive is a known build of one game and
// whose other archives are another game's.
type MixedError struct {
	Root       string
	Main, Rest string // the titles of the two games
}

func (e *MixedError) Error() string {
	return fmt.Sprintf("%s: main.res is of %s, world.res is of %s; take all the archives from one game", e.Root, e.Main, e.Rest)
}

// title is the game's name.
func (r *GameRow) title() string {
	return strings.TrimSuffix(r.Unrecognised.Title, ", unrecognised build")
}

// markedGame is the row of the game whose marks a root's archives hold: the
// row with the most marks among those whose every mark is present, the first
// row when there is none. read reports that every marked archive was read, so
// that an absent mark is a statement about the root. Every mark of every row is
// asked, so an ambiguous name is reported whichever row it belongs to.
func markedGame(files *installpath.Resolver) (best *GameRow, read bool, err error) {
	read = true
	for i := range games {
		r, all := &games[i], true
		for _, mark := range r.Marks {
			ok, readable, err := holds(files, mark)
			if err != nil {
				return nil, false, err
			}
			all, read = all && ok, read && readable
		}
		if all && (best == nil || len(r.Marks) > len(best.Marks)) {
			best = r
		}
	}
	if best == nil {
		best = &games[0]
	}
	return best, read, nil
}

// holds reports whether the archive mark names holds the entry mark names, and
// whether that archive could be read. Only an ambiguous name is an error.
func holds(files *installpath.Resolver, mark string) (found, read bool, err error) {
	archive, entry, _ := strings.Cut(mark, "/")
	f, err := files.Open(archive + ".res")
	if errors.Is(err, installpath.ErrAmbiguous) {
		return false, false, err
	}
	if err != nil {
		return false, false, nil
	}
	defer f.Close()
	at, ok := f.(io.ReaderAt)
	st, err := f.Stat()
	if !ok || err != nil || st.Mode()&fs.ModeType != 0 {
		return false, false, nil
	}
	index, err := res.ReadIndex(at, st.Size())
	if err != nil {
		return false, false, nil
	}
	return index.Has(entry), true, nil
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
