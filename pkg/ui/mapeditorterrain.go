package ui

import (
	"image"
	"strconv"
	"strings"
)

// InspectionWholeMap is the optional seam of a host whose document takes the
// whole-map terrain commands. Each call that changes the map is one edit: one
// undo step, one document; a call that changes nothing answers nil. Every
// run draws another result.
type InspectionWholeMap interface {
	RandomTerrain() (*InspectionDocument, error)
	RandomHeights(r Relief) (*InspectionDocument, error)
	ReliefDefaults() Relief
	// CheckRelief refuses, in words, settings RandomHeights would refuse.
	CheckRelief(r Relief) error
	// ResizeMap answers what r moves, removes or leaves outside; a dry r,
	// or a resize that keeps the sides, returns no document.
	ResizeMap(r MapResize) (MapResizeReport, *InspectionDocument, error)
}

// MapResize is a resize of the open map: its new sides; the anchor of the
// old content on each axis, 0 at the left or top edge, 1 in the centre, 2 at
// the right or bottom edge; whether what falls outside is removed; and
// whether the call only answers.
type MapResize struct {
	Width, Height int
	Anchor        image.Point
	Crop, Dry     bool
}

// MapResizeRecord is a record or script node: its kind and index before the
// resize, and its first cell before and after unless it is Cellless, a
// record with no cell that a crop's removal took with another.
type MapResizeRecord struct {
	Kind     RecordKind
	Index    int
	From, To image.Point
	Cellless bool
}

// SplitResizeScenery counts scenery cells and leaves the remaining rows in order.
func SplitResizeScenery(rows []MapResizeRecord) (records []MapResizeRecord, scenery int) {
	for _, row := range rows {
		if row.Kind == KindScenery {
			scenery++
		} else {
			records = append(records, row)
		}
	}
	return records, scenery
}

// MapResizeReport is where the old top-left cell lands and the records and
// nodes a resize moves, removes and, refused, leaves outside. Stays are the
// script nodes a crop cannot remove, which keep a cell off the map. Flagged,
// on a dry crop, is how many script nodes the map check would name for a cell
// off the map or a missing record that it does not name so now.
type MapResizeReport struct {
	Offset                         image.Point
	Moved, Removed, Stays, Outside []MapResizeRecord
	OutsideMessage                 string
	Flagged                        int
}

// InspectionAreaCopy is the optional seam of a host whose copy also takes the
// terrain under a cell rectangle: the tiles, heights and objects of box with
// the records refs, as one clip, whose paste puts box's top-left cell on the
// target cell. refs may be empty. MoveArea moves the records refs and the
// objects of box by offset cells as one edit: the objects go as a paste of
// box's area puts them, the cells they leave hold none, and the tiles and
// heights stay.
type InspectionAreaCopy interface {
	CopyArea(refs []RecordRef, box image.Rectangle) (InspectionClip, string, error)
	MoveArea(refs []RecordRef, box image.Rectangle, offset image.Point) (SelectionEdit, error)
}

// The starting height a new map offers: 64 by default, 0 to 126 typed
// (TERR-246). A source of another height carries NewMapAltitude and the
// number before any NewMapMultiplayer.
const (
	NewMapAltitude        = "/altitude"
	NewMapDefaultAltitude = 64
	NewMapTopAltitude     = 126
	// NewMapLand carries a chosen ground's tile word, after NewMapAltitude.
	NewMapLand = "/land/"
)

// newLands are the grounds the question about the new map of source offers.
func (e *MapEditor) newLands(source string) []EditorLand {
	maps := e.maps
	if game := ParseMapSource(source).Game; game != "" && e.gameHost != nil {
		maps = e.gameHost.NewMaps(game)
	}
	for _, m := range maps {
		if len(m.Lands) != 0 {
			return m.Lands
		}
	}
	return nil
}

// wholeMapHost is the document's whole-map seam while it can be edited.
func (e *MapEditor) wholeMapHost() (InspectionWholeMap, bool) {
	if e.doc == nil || e.catalog || !e.editable() {
		return nil, false
	}
	h, ok := Seam[InspectionWholeMap](e.doc.Edits)
	return h, ok
}

// keyRandom runs a whole-map command: random terrain at once, random heights
// through its settings window.
func (e *MapEditor) keyRandom(key string) error {
	if e.doc == nil || e.catalog {
		return nil
	}
	h, ok := e.wholeMapHost()
	if !ok {
		e.noteSelection(e.word("editor.random.nohost"), nil)
		return nil
	}
	e.leave(leaveDrag | leavePick)
	if key == "randomheights" {
		e.openRelief(h)
		return nil
	}
	if _, err := e.commandRandomize(wholeMap{}); err != nil {
		e.message = err.Error()
		return err
	}
	e.noteSelection(e.word("editor.random.terraindone"), nil)
	return nil
}

// The sides a new map takes: from, to and in steps of, in cells.
const (
	newMapLeast = 32
	newMapMost  = 256
	newMapStep  = 8
)

// newMapSize is the size typed for a new map as a source writes it, and
// whether it is two sides a map takes.
func newMapSize(text string) (string, bool) {
	wide, tall, _ := strings.Cut(strings.NewReplacer("X", "x", " ", "x").Replace(strings.TrimSpace(text)), "x")
	sides := []string{wide, strings.TrimLeft(tall, "x")}
	for i, side := range sides {
		n, err := strconv.Atoi(side)
		if err != nil || n < newMapLeast || n > newMapMost || n%newMapStep != 0 {
			return "", false
		}
		sides[i] = strconv.Itoa(n)
	}
	return sides[0] + "x" + sides[1], true
}

// newAltitude is the starting height typed into the new-map question, and
// whether it is a whole number from 0 to NewMapTopAltitude.
func newAltitude(text string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(text))
	return n, err == nil && n >= 0 && n <= NewMapTopAltitude
}

// newMapAltitudeSource is source with the starting height h; the default
// height leaves source as it is.
func newMapAltitudeSource(source string, h int) string {
	if h == NewMapDefaultAltitude {
		return source
	}
	return source + NewMapAltitude + strconv.Itoa(h)
}
