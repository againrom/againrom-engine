package sim

import (
	"fmt"
	"slices"
	"sort"
)

// The CELL-RECORD TAIL instant 25 writes.
//
// `TRIG-CELLTAIL-035` reads the arm end to end: it takes `(spell, power, x, y)`,
// packs the addressed cell, and hands a helper six bytes that the helper stores
// at the cell's own dynamic record, `+0x2c..+0x31`. The helper creates the record
// where the cell has none. UNIT-M10ENTRY-055 adds the ground-footprint reader:
// spell bytes other than 0 and 26 request a cast at the entering actor. Spell
// 26 is the first game's cell move (cellMoveEvent, MOVE-129).
//
// IT IS ITS OWN RECORD AND NOT AN AREA EFFECT (D-5). celleffect.go holds the
// six-slot area-effect array instants 21, 24 and 29 work on. This is the dynamic
// cell record, a different object in the thing being reconstructed, and the two
// key a cell by two different expressions — see tailKey below. Folding them into
// one would make that difference a special case instead of a consequence.

// cellTailLen is how many bytes of the cell record this package models: the six
// the instant-25 helper stores. The record is 52 bytes in the original and the
// rest of it is not written by any arm this build has.
const cellTailLen = 6

// cellTail is one cell's tail: which cell, and the six bytes standing on it.
//
// Key is the packed cell and is the ONLY position this record carries, on
// cellEffect's own rule: a second pair of coordinates beside it could come to
// disagree with the key the arm actually addresses.
type cellTail struct {
	Key   uint16
	Bytes [cellTailLen]byte
	// Capped: the map's record casts at the game's map cast cap at most
	// (mapCastPower); a tail that does not state it casts whole. The saved
	// record has no word for it; LOAD asks the map.
	Capped bool
}

// tailKey is instant 25's own cell key: `(u8(y) << 8) OR u8(x)`.
//
// IT IS NOT cellKey (D-6). Instant 29's key is a 16-bit ADD over 16-bit
// truncations (`TRIG-CELLEFFECT-045`), so an x above 255 carries into the y
// byte; this one truncates BOTH operands to a byte first and ors them, so an x
// above 255 is masked and cannot carry. The two are written as two functions
// with this comment between them rather than shared, because a shared helper
// would have to be one of the two and would be wrong for the other.
func tailKey(x, y int32) uint16 {
	return uint16(uint8(y))<<8 | uint16(uint8(x))
}

// CellTail is one cell tail as a consumer sees it: where it stands, and its
// bytes.
type CellTail struct {
	X, Y   int32
	Bytes  [cellTailLen]byte
	Capped bool `json:",omitempty"`
}

// CellTails returns every cell tail standing on the world, in ascending cell
// key. It is a fresh slice, on Entities', Sacks' and CellEffects' own rule:
// mutating the result cannot reach the world it came from.
//
// The cell is read back through keyCell, which is celleffect.go's own reader of
// the high and low bytes of a packed cell. That is correct for both keys: the
// two combiners differ in what they do with an x above 255, and both leave x in
// the low byte and y in the high one.
func (w *World) CellTails() []CellTail {
	out := make([]CellTail, len(w.cellTails))
	for i, t := range w.cellTails {
		x, y := keyCell(t.Key)
		out[i] = CellTail{X: x, Y: y, Bytes: t.Bytes, Capped: t.Capped}
	}
	return out
}

// ImportOriginalCellTails overlays the saved projection after map construction.
// SAV-CELLLOAD-109 copies each saved payload onto its key or inserts a new key;
// construction-only records survive and duplicate saved keys are last-write-wins.
// This is not DeclareCellTails: saved keys are not subject to the fresh writer's
// block-plane gate or current map bounds. All six bytes survive, including zero,
// operation 26 and unknown operations. Nothing attaches or casts during restore.
func (w *World) ImportOriginalCellTails(tails []CellTail) error {
	for _, t := range tails {
		if t.X < 0 || t.X > 255 || t.Y < 0 || t.Y > 255 {
			return fmt.Errorf("sim: saved cell-tail position (%d,%d) exceeds byte coordinates", t.X, t.Y)
		}
	}
	for _, t := range tails {
		w.putCellTail(cellTail{Key: tailKey(t.X, t.Y), Bytes: t.Bytes, Capped: t.Capped})
	}
	return nil
}

// setCellTail is instant 25's whole arm.
//
// THE SIX BYTES ARE `{spell, power, 0, y, 0, y}`, each narrowed to a byte, and
// the authored x IS NOT AMONG THEM. That is what the helper is handed and it is
// not a simplification: the arm packs x into the key and then passes y twice.
//
// ONE TAIL PER CELL, OVERWRITTEN IN PLACE. The helper updates the cell's record
// where one exists and creates it where one does not, so a cell written twice
// carries the second node's bytes and not two records.
//
// THE SLICE IS KEPT SORTED BY KEY, which is placeCellEffect's own reason:
// canonical order is what makes the byte form a function of the logical
// world rather than of the order the writes happened in, and the digest is
// taken over exactly the bytes that form produces.
//
// A cell closed to the ground, as by a Wall of Earth, takes no write: by its
// plane bit 0 in both games (TRIG-CELLTAIL-035, R2-ENGINE-4852,
// R2-ENGINE-5807).
//
// NO VALUE IS REFUSED. There is no test on the spell or on the power, and
// none on a cell that lies outside this world's own
// bounds, because the key is a packed byte pair and every packing names some
// cell of the 256x256 space the key can address. Runtime footprint entry reads
// only byte-addressable cells inside the world. DeclareCellTails applies the
// initial installed-data writer's separate block-plane gate.
func (w *World) setCellTail(in ScriptInstant) {
	key := tailKey(in.Args[2], in.Args[3])
	planes := w.game.cellEntries && w.savedCellPlanes != nil
	if planes && w.savedCellPlanes.Dynamic[key]&1 != 0 {
		return
	}
	if !w.game.cellEntries && w.closedToTrap(int32(key&255), int32(key>>8)) {
		return
	}
	entry := planes && w.createSavedCell(key) == ""
	w.writeCellTail(key, w.cellTailBytes(in.Args))
	if entry {
		// A written event owns its cell's entry, and the write refreshes the
		// cell (R2-ENGINE-758, R2-ENGINE-1776).
		w.recomputeSavedCell(key)
		w.refreshPlaneBlocks(int32(key&255), int32(key>>8), 1)
	}
}

// closedToTrap is dynamic bit 0 of the cell (x, y) in the first game: the
// saved planes' byte, or without them the grid's ground and wall bits.
func (w *World) closedToTrap(x, y int32) bool {
	if w.groundBlockedSackCell(x, y) {
		return true
	}
	i, ok := w.cellIndex(x, y)
	return ok && w.savedCellPlanes == nil && i < len(w.grid) && w.grid[i]&blockMagicWall != 0
}

type cellTailRule uint8

const (
	cellTailLegacy cellTailRule = iota
	cellTailTargeted
)

var cellTailEncoders = [...]func([scriptParams]int32) [cellTailLen]byte{
	cellTailLegacy:   firstGameCellTailBytes,
	cellTailTargeted: targetedCellTailBytes,
}

// cellTailBytes is the six bytes instant 25 stores (R2-ENGINE-673).
func (w *World) cellTailBytes(a [scriptParams]int32) [cellTailLen]byte {
	return cellTailEncoders[w.game.cellTail](a)
}

func firstGameCellTailBytes(a [scriptParams]int32) [cellTailLen]byte {
	return [cellTailLen]byte{byte(a[0]), byte(a[1]), 0, byte(a[3]), 0, byte(a[3])}
}

// targetedCellTailBytes is the second game's record: with p4 zero, the node's
// own cell is both the source and the target; otherwise (p4, p5) and (p6, p7)
// (R2-ENGINE-1775, both clients). A later write replaces the cell's event
// (R2-ENGINE-1776).
func targetedCellTailBytes(a [scriptParams]int32) [cellTailLen]byte {
	if a[4] == 0 {
		return [cellTailLen]byte{byte(a[0]), byte(a[1]), byte(a[2]), byte(a[3]), byte(a[2]), byte(a[3])}
	}
	return [cellTailLen]byte{byte(a[0]), byte(a[1]), byte(a[4]), byte(a[5]), byte(a[6]), byte(a[7])}
}

// RepairCellEvents rewrites a second-game cell event an older build stored in
// the first game's form, which holds no target (DIV-4701). Only a tail whose
// bytes are exactly that form of its own script node changes, so a LOAD of any
// other save, or a second LOAD of a repaired one, changes nothing.
func (w *World) RepairCellEvents() {
	if w.script == nil || w.game.cellTail == cellTailLegacy {
		return
	}
	for _, in := range w.script.instants {
		if in.Op != ScriptInstantCellTail {
			continue
		}
		key := tailKey(in.Args[2], in.Args[3])
		at := sort.Search(len(w.cellTails), func(i int) bool { return w.cellTails[i].Key >= key })
		if at < len(w.cellTails) && w.cellTails[at].Key == key && w.cellTails[at].Bytes == firstGameCellTailBytes(in.Args) {
			w.writeCellTail(key, w.cellTailBytes(in.Args))
		}
	}
}

// EventCells are the cells whose record of a World with cell planes holds the
// trigger beside cellTails, in the game that keeps it apart: a script put it
// there in play. The record of a trigger the map brought holds none, and nor
// does any that a LOAD of the records makes.
func (w *World) EventCells() (cells []uint16) {
	if !w.game.cellEntries || w.savedCellPlanes == nil {
		return nil
	}
	for _, t := range w.cellTails {
		if c := w.motionCell(t.Key); c != nil && t.Bytes != [cellTailLen]byte{} && [cellTailLen]byte(c.Payload[0x2c:0x32]) == t.Bytes {
			cells = append(cells, t.Key)
		}
	}
	return cells
}

// RestoreEventCells puts the triggers of cells in their records.
func (w *World) RestoreEventCells(cells []uint16) {
	if len(cells) == 0 || w.savedCellPlanes == nil {
		return
	}
	w.cellRecords = slices.Clone(w.cellRecords)
	for _, t := range w.cellTails {
		if slices.Contains(cells, t.Key) {
			w.syncSavedCellTail(t.Key, t.Bytes)
		}
	}
}

// writeCellTail puts an uncapped record on a cell.
func (w *World) writeCellTail(key uint16, bytes [cellTailLen]byte) {
	w.putCellTail(cellTail{Key: key, Bytes: bytes})
}

func (w *World) putCellTail(t cellTail) {
	key, bytes := t.Key, t.Bytes
	if bytes != [cellTailLen]byte{} {
		w.touchCellChain(key)
	}
	i := sort.Search(len(w.cellTails), func(i int) bool { return w.cellTails[i].Key >= key })
	if i < len(w.cellTails) && w.cellTails[i].Key == key {
		w.cellTails[i] = t
		w.syncSavedCellTail(key, bytes)
		return
	}
	w.cellTails = append(w.cellTails, cellTail{})
	copy(w.cellTails[i+1:], w.cellTails[i:])
	w.cellTails[i] = t
	w.syncSavedCellTail(key, bytes)
}
