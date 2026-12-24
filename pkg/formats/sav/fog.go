package sav

import (
	"againrom/pkg/formats/reg"
	"fmt"
)

// The explored-terrain record, in the uncompressed tail's state store
// (SAV-FOG-061).
//
// The section is `Fog` and it has two leaves. `FirstState` is an int and
// `Data` is an int32 array. `Data` is a run-length encoding of the map's
// explored bit over exactly width*height cells in linear order
// idx = col + row*width (TERR-EDGE-024). The first run carries the state
// `FirstState` records and the state flips at every run boundary.
//
// THE RECORD DOES NOT CARRY THE WIDTH. It carries a cell count, as the sum of
// its runs, and the linear order is only meaningful against a width the caller
// supplies. So this package decodes to a flat plane and reports the count; it
// divides by nothing. A consumer holding the map checks the product itself,
// which is what keeps this leaf free of a map.
//
// The between-mission save carries no `Fog` section at all, which is the store
// routine's own world-half guard. That is reported as absence and is not an
// error.

// fogSection and the two leaf names, spelled once.
const (
	fogSection    = "Fog"
	fogFirstState = "FirstState"
	fogData       = "Data"
)

// Fog is the decoded explored-terrain record.
type Fog struct {
	// FirstState is the leaf's own value, verbatim. The original writes the
	// masked bit rather than 0/1, so this is not a boolean and is not
	// narrowed to one.
	FirstState int32

	// Runs is the run-length encoding, verbatim and in order.
	Runs []int32

	// Cells is one byte per cell, 1 where the cell is explored and 0 where
	// it is not, in the linear order idx = col + row*width. Its length is
	// the sum of Runs, bounded by maxFogCells.
	Cells []byte

	// Set is how many of Cells are explored, counted during the decode so a
	// caller reporting it does not walk the plane again.
	Set int
}

// Fog decodes the explored-terrain record, and reports false where the save
// carries none.
//
// FALSE IS NOT AN ERROR. A save taken between missions has no `Fog` section —
// the store routine's world-half guard skips it — so "no record" is a lawful
// shape of the file and a caller distinguishes it from a malformed one by the
// error being nil.
//
// No list of runs is an error: DecodeFog reads each as an unsigned count.
func (f *File) Fog() (*Fog, bool, error) {
	r := f.StateLeaves()
	dataValue, ok, err := r.ReadLeaf("/Fog/Data")
	if err != nil {
		return nil, false, err
	}
	if !ok || dataValue.Dir || dataValue.Type != reg.TypeIntArray {
		return nil, false, nil
	}
	data := dataValue.Ints
	// FirstState is read after Data on purpose: a store carrying one leaf and
	// not the other is a store with no usable record, and Data is the leaf
	// that decides that. A missing FirstState leaf is state 0, the original's
	// getter default, so its first run is left uncoloured.
	firstValue, ok, err := r.ReadLeaf("/Fog/FirstState")
	if err != nil {
		return nil, false, err
	}
	var first int32
	if ok {
		if firstValue.Dir || firstValue.Type != reg.TypeInt {
			return nil, false, fmt.Errorf("sav: %s/%s is present and %s/%s is not",
				fogSection, fogData, fogSection, fogFirstState)
		}
		first = firstValue.Int
	}
	return DecodeFog(first, data), true, nil
}

// maxFogCells bounds the plane a record may ask for, far above any map.
const maxFogCells = 16 << 20

// DecodeFog is the one decoder of the record's two leaves. Both games OR the
// state into the tile word, so bit 15 of FirstState alone says whether the
// first run is explored (SAV-FOG-061, R2-ENGINE-4601); its other bits explore
// nothing. A run is an unsigned count, and one past the bound ends there.
func DecodeFog(first int32, runs []int32) *Fog {
	g := &Fog{FirstState: first, Runs: append([]int32(nil), runs...)}
	// The state flips at every run boundary, which is the load arm's own XOR.
	state := first & exploredBit
	for _, n := range runs {
		at := len(g.Cells)
		run := int(min(uint64(uint32(n)), uint64(maxFogCells-at)))
		g.Cells = append(g.Cells, make([]byte, run)...)
		if state != 0 {
			for i := range run {
				g.Cells[at+i] = 1
			}
			g.Set += run
		}
		state ^= exploredBit
	}
	return g
}

// Plane is the explored plane of a map of that many cells, the one rule of
// every LOAD: the runs fill it from cell 0, the cells past the last run stay
// unexplored and a surplus is dropped.
func (g *Fog) Plane(cells int) []byte {
	plane := make([]byte, max(cells, 0))
	copy(plane, g.Cells)
	return plane
}

// exploredBit is the tile-plane bit the record encodes, and the value the
// original's own load arm holds in EDI while it walks the plane
// (TERR-FOG-145). It is here because FirstState carries the MASKED bit rather
// than a 0/1 flag, so the flip between runs has to XOR the same value the file
// was written with — flipping against 1 would read a FirstState of 0x8000 as
// explored on every run.
const exploredBit int32 = 0x8000
