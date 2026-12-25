package sim

import (
	"fmt"
	"slices"

	"againrom/pkg/scriptprofile"
)

// THE RELATION: which roster slot treats which other roster slot as an enemy.
//
// It is the first question the engagement decision asks and the only one whose
// answer no rule of this package can derive — a group looks at everything it can
// see and keeps what this says is hostile. With nothing written nobody is
// hostile to anybody and no unit ever finds an enemy, which is exactly the state
// every world built before this file existed was in (AI-DIPLO-004).
//
// IT IS DIRECTIONAL, and that is a measurement rather than a convenience. Over
// the 38 shipped maps 102 of 866 ordered off-diagonal pairs disagree with their
// mirror on the hostility bit, across 19 maps (AI-DIPLO-005): guards attack
// monsters that will not start a fight with guards. A symmetric store is the
// wrong shape, and it is the wrong shape in a way that would look right on most
// maps.

// THE WIDTH is how many Player numbers the relation describes per side, and it
// is the game's profile value scriptprofile.Profile.Players. It is a DECODED
// LIMIT and not a capacity of ours: the first game's session constructor zeroes
// 2500 bytes at the matrix's base and indexes it at stride 50 (AI-DIPLO-004);
// the second game's zeroes 4900 and indexes at stride 70 (R2-ENGINE-1794,
// R2-ENGINE-2073). No shipped map ships more than sixteen players. The base
// byte form carries the first game's square for every game, with no length of
// its own; a wider game's other cells travel in the wide Players form, written
// only when one of them is not zero, so a World using Players below 50 keeps
// its bytes and its hash.

// firstWidth is the width of a relation that names none: the first game's.
const firstWidth = scriptprofile.FirstPlayers

// relationLen is the base form's relation block: the first game's square.
const relationLen = firstWidth * firstWidth

// relationWidths are the widths of the games' profiles, the only ones a
// relation table is built at.
var relationWidths = [...]uint32{scriptprofile.FirstPlayers, scriptprofile.SecondPlayers}

// relationHostile is bit 0: "the row's slot treats the column's slot as an
// enemy". It is THE ONLY BIT any rule in this build reads.
//
// The others are carried and never interpreted. Bit 1 locks the pair against
// being turned hostile by combat — it is the one thing that stops a blow,
// since turnHostile declines to set bit 0 wherever bit 1 is already set — and
// bit 2 is read by the engine's own mask and used by no shipped map; bit 2
// alone still belongs to a writer this story does not implement, and masking
// it away here would make two matrices the byte form distinguishes into one
// world.
const relationHostile = 1 << 0

// relationLocked is bit 1: the pair is allied and stays that way, against
// combat. turnHostile reads it: a cell with bit 1 set is never FLIPPABLE, so
// the lock holds against every blow.
const relationLocked = 1 << 1

// relationVision is bit 4 of [owner][viewer] and relationSighted bit 3 of
// [viewer][owner]: either lets the viewer's fog take the owner's bodies in
// the second game (R2-ENGINE-4130, R2-ENGINE-2652).
const (
	relationVision  = 1 << 4
	relationSighted = 1 << 3
)

// Relations is one world's relation, indexed [me][him] by Player number, at
// its game's width.
//
// THE ZERO VALUE IS THE EMPTY RELATION of the first game's width and carries
// no storage at all. That is
// what makes "a world named no relation" and "a world named the all-zero matrix"
// one world in the fields, in the bytes and in the digest, with no flag
// recording which way it was built — the rule the three per-cell planes already
// follow, reached here without materialising the matrix for every world that
// will never write one.
//
// It is a TYPE and not a bare slice on the world because the stride is the
// failure worth designing out. A transposed index is not a crash and not a
// refusal: it is a different, entirely plausible game, in which the guards
// attack the monsters that would not have attacked them. One type means one
// place computes the offset.
type Relations struct {
	// cells is the matrix in row-major order at stride width, or nil for the
	// empty relation. Nothing outside this file reads it directly.
	cells []byte
	// width is the matrix side; zero is firstWidth.
	width uint32
}

// relationTable is the ONE BUILDER of a relation table: width by width cells,
// a copy of cells when it holds width² of them, all zero when it holds none.
// A width no game's profile states is refused, and so is any other length,
// rather than padded or truncated — newGrid's own rule, which keeps the
// encoding injective.
//
// It COPIES, so the caller's slice stays the caller's to reuse or mutate and a
// relation cannot change under a world that is being advanced.
func relationTable(width uint32, cells []byte) (Relations, error) {
	if !slices.Contains(relationWidths[:], width) {
		return Relations{}, fmt.Errorf("sim: no game's relation is %d Players wide", width)
	}
	n := int(width) * int(width)
	if len(cells) == 0 {
		return Relations{cells: make([]byte, n), width: width}, nil
	}
	if len(cells) != n {
		return Relations{}, fmt.Errorf("sim: relation carries %d byte(s), want %d for %d Players",
			len(cells), n, width)
	}
	return Relations{cells: slices.Clone(cells), width: width}, nil
}

// NewRelations returns the relation carrying cells: the EMPTY relation when
// cells is empty, and otherwise the table of the game whose width squared is
// len(cells) (relationTable).
func NewRelations(cells []byte) (Relations, error) {
	if len(cells) == 0 {
		return Relations{}, nil
	}
	for _, width := range relationWidths {
		if len(cells) == int(width)*int(width) {
			return relationTable(width, cells)
		}
	}
	return Relations{}, fmt.Errorf("sim: relation carries %d byte(s), which is no game's square", len(cells))
}

// Width is the matrix side: the Player numbers 0 through Width-1 index it.
func (r Relations) Width() uint32 {
	if r.width == 0 {
		return firstWidth
	}
	return r.width
}

// relationIndex is the offset of cell [from][to], and whether the matrix holds
// one at all.
//
// It is the ONE place the stride is written down. A Player outside the matrix
// has no cell — Player 0 because it names no roster entry at all, and a Player
// at or past the width because the matrix ends there — and both answer the
// same way, so no caller has two out-of-range rules to keep in agreement.
func (r Relations) relationIndex(from, to uint32) (int, bool) {
	if from == 0 || to == 0 {
		return 0, false
	}
	return r.storedIndex(from, to)
}

func (r Relations) storedIndex(from, to uint32) (int, bool) {
	w := r.Width()
	if from >= w || to >= w {
		return 0, false
	}
	return int(from)*int(w) + int(to), true
}

// materialise gives r its storage on the first write.
func (r *Relations) materialise() {
	if r.cells == nil {
		*r, _ = relationTable(r.Width(), nil)
	}
}

// Stored is the whole byte at [from][to], row 0 and column 0 included, and
// zero where the matrix holds no such cell.
func (r Relations) Stored(from, to uint32) byte {
	i, ok := r.storedIndex(from, to)
	if !ok || r.cells == nil {
		return 0
	}
	return r.cells[i]
}

// Set writes v at [from][to], materialising the matrix if this is the first
// write.
//
// A Player the matrix does not hold is IGNORED rather than refused. The caller
// is a map loader replaying the engine's own store, and the engine's store is a
// byte write into a fixed block: a roster naming a Player past the block writes
// nowhere and carries on, and an error here would turn a map the original loads
// into a map this tree will not. A Player number at or past the width is
// ignored the same way by every writer here (DIV-5510).
func (r *Relations) Set(from, to uint32, v byte) {
	i, ok := r.relationIndex(from, to)
	if !ok {
		return
	}
	r.materialise()
	r.cells[i] = v
}

// turnHostile sets bit 0 at [from][to] when that cell is FLIPPABLE — its low
// two bits both clear — and leaves every other cell byte-for-byte alone. A
// cell already hostile, or locked by bit 1, is declined rather than
// overwritten, and no bit above bit 0 is ever written. Materialises the
// matrix on that write, exactly as Set does.
//
// A slot the matrix does not hold is a NO-OP, not a refusal —
// relationIndex's own rule, reused rather than re-decided here, so there is
// no second out-of-range test to keep in agreement. Called with such a slot
// on an empty relation, it does not materialise the matrix either: nothing
// is written, so there is nothing to allocate for.
//
// IT TAKES ONE DIRECTION. The caller makes the second call for the mirror
// cell; a symmetric helper here would flip both cells under one test and get
// exactly the pairs that matter wrong — one already hostile, the other
// still clear.
func (r *Relations) turnHostile(from, to uint32) {
	i, ok := r.relationIndex(from, to)
	if !ok {
		return
	}
	if r.cells != nil && r.cells[i]&(relationHostile|relationLocked) != 0 {
		return
	}
	r.materialise()
	r.cells[i] |= relationHostile
}

// changeRelation is instant opcode 10's write: the relation cell at
// [from][to] becomes (cell &^ 3) + p2 — a READ-MODIFY-WRITE and not an
// assignment, so bits 2 to 7 survive untouched. p2 is ADDED rather than
// or-ed in, so a p2 of 4 or more carries into those surviving bits and the
// sum truncates in the byte exactly as every other byte in this matrix does;
// nothing here clamps it.
//
// IT IS turnHostile's SIBLING, materialising the matrix on first write and
// going through relationIndex for the same out-of-range no-op, on the same
// grounds Set and turnHostile already state. It is deliberately UNLIKE
// turnHostile in the one place that matters: turnHostile declines a pair
// that is already hostile or locked by bit 1, and this write tests neither
// before it stores.
func (r *Relations) changeRelation(from, to uint32, p2 int32) {
	i, ok := r.relationIndex(from, to)
	if !ok {
		return
	}
	r.materialise()
	r.cells[i] = byte(int32(r.cells[i]&^3) + p2)
}

// setBits writes the bits of mask at [from][to] from v and keeps the cell's
// other bits; the Diplomacy Settings window names all eight. A cell it would
// leave unchanged is not written, so an empty relation stays empty.
func (r *Relations) setBits(from, to uint32, mask, v byte) {
	i, ok := r.relationIndex(from, to)
	if !ok || r.Byte(from, to)&mask == v&mask {
		return
	}
	r.materialise()
	r.cells[i] = r.cells[i]&^mask | v&mask
}

// Byte is the whole byte at [from][to], and zero where the matrix holds no such
// cell. Every bit above bit 0 reaches a caller through this and through nothing
// else.
func (r Relations) Byte(from, to uint32) byte {
	i, ok := r.relationIndex(from, to)
	if !ok || r.cells == nil {
		return 0
	}
	return r.cells[i]
}

// Hostile reports whether slot from treats slot to as an enemy: bit 0 of
// [from][to].
//
// IT IS NOT SYMMETRIC and it is not reflexive-by-rule. A map forces its own
// diagonal to 2, whose bit 0 is clear, so a slot is not hostile to itself on any
// map that authored one — but that is the map's doing rather than this
// function's, and a caller that wrote a 1 there would get a slot at war with
// itself, exactly as the original would.
func (r Relations) Hostile(from, to uint32) bool {
	return r.Byte(from, to)&relationHostile != 0
}

// Locked reports whether the relation from slot from toward slot to carries
// relationLocked — bit 1 — regardless of what bit 0 says.
func (r Relations) Locked(from, to uint32) bool {
	return r.Byte(from, to)&relationLocked != 0
}

// materialised is r with its matrix PRESENT: a fresh copy of its width² bytes,
// all-zero where r carried none.
//
// It is newGrid's rule and it is here for newGrid's reason. A world takes its
// relation through this at construction and hands one back through it at every
// read, so inside a world there is exactly ONE representation of "nobody is
// hostile to anybody" — not a nil that behaves like a zeroed matrix and a zeroed
// matrix, kept in agreement by whoever remembers. Nothing downstream can ask
// which way a world was built, because nothing stores it.
//
// It copies for the reason the entity slice and the three planes do: the
// caller's bytes stay the caller's, and a relation cannot change under a world
// that is being advanced.
func (r Relations) materialised() Relations {
	out, _ := relationTable(r.Width(), r.cells)
	return out
}

// sized is r at width: the cells both widths hold keep their bytes, a cell
// only the new width holds is zero. A World takes its relation through it at
// the width of its game's profile when the game is chosen.
func (r Relations) sized(width uint32) Relations {
	if r.Width() == width {
		return r.materialised()
	}
	out, err := relationTable(width, nil)
	if err != nil {
		return r.materialised()
	}
	keep := min(r.Width(), width)
	for from := range keep {
		for to := range keep {
			out.cells[int(from)*int(width)+int(to)] = r.Stored(from, to)
		}
	}
	return out
}

// fitPlayers puts the World's Player-indexed state at its game's width: the
// relation sized to it and every per-Player cell at or past it back to its
// constructed value. It runs where the World's game is chosen.
func (w *World) fitPlayers() {
	n := w.players()
	w.relations = w.relations.sized(n)
	for i := n; i < scriptprofile.MaxPlayers; i++ {
		w.purses[i], w.formations[i] = 0, formationDefault
		w.tallies[i], w.unpaidOwners[i] = PlayerTally{}, false
		w.autoHealing[i], w.autoCastSetting[i] = autoHealingPolicy{}, 0
	}
}

// playerListLen reports whether a saved per-Player list of n entries fits a
// World of the given width: n is the width, or the first game's width
// (playerListWidth).
func playerListLen(n int, width uint32) bool {
	return n == int(width) || n == firstWidth
}

// playerListWidth is how many entries the World's saved per-Player lists of
// automatic healing and casting carry: the first game's width unless a Player
// past it holds an entry, so a World that names no Player past 49 keeps its
// bytes.
func (w *World) playerListWidth() int {
	for i := firstWidth; i < int(w.players()); i++ {
		if w.autoHealing[i].Present || w.autoCastSetting[i].Level() != 0 {
			return int(w.players())
		}
	}
	return firstWidth
}

// encodeInto writes the matrix's first-game square, relationLen bytes in
// row-major order, at the front of b: the base form's relation block.
//
// The nil arm keeps the function TOTAL rather than covering a state a world can
// be in: a world's relation is materialised at construction, so the encoder
// never reaches it. An all-zero block is what the empty relation is, and the
// caller's buffer is freshly allocated and therefore already one.
func (r Relations) encodeInto(b []byte) {
	if r.cells == nil {
		return
	}
	w := int(r.Width())
	for from := range firstWidth {
		copy(b[from*firstWidth:(from+1)*firstWidth], r.cells[from*w:from*w+firstWidth])
	}
}

// Cells is a copy of the whole matrix, Width² bytes in row-major order: the
// session matrix a SAV of the World's game holds.
func (r Relations) Cells() []byte {
	return r.materialised().cells
}

// withSquare is r materialised with the first game's square taken from sq, a
// first-game table.
func (r Relations) withSquare(sq Relations) Relations {
	out, in := r.materialised(), sq.materialised()
	w := int(out.Width())
	for from := range firstWidth {
		copy(out.cells[from*w:from*w+firstWidth], in.cells[from*firstWidth:(from+1)*firstWidth])
	}
	return out
}

// appendOuter appends the cells outside the first game's square in the order
// scriptprofile.OuterCellAt gives them. The SAV document's SessionDiplomacy
// keeps the same order. A first-game table has none.
func (r Relations) appendOuter(b []byte) []byte {
	w := int(r.Width())
	at := len(b)
	b = append(b, make([]byte, scriptprofile.OuterCellCount(w))...)
	for from := range w {
		for to := range w {
			if i, outer := scriptprofile.OuterCellAt(w, from, to); outer {
				b[at+i] = r.Stored(uint32(from), uint32(to))
			}
		}
	}
	return b
}

// withOuter is r materialised with the cells outside the first game's square
// taken from cells, appendOuter's order; it reports false when cells is not
// that many bytes.
func (r Relations) withOuter(cells []byte) (Relations, bool) {
	w := int(r.Width())
	if len(cells) != scriptprofile.OuterCellCount(w) {
		return r, false
	}
	out := r.materialised()
	for from := range w {
		for to := range w {
			if i, outer := scriptprofile.OuterCellAt(w, from, to); outer {
				out.cells[from*w+to] = cells[i]
			}
		}
	}
	return out, true
}
