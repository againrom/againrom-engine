package sim

import (
	"encoding/binary"
	"fmt"
	"slices"
	"sort"
)

// SavedCellActorSlot is an archive identity key for one of a saved cell
// record's two movement-domain actor slots, together with this build's own
// live rebind of it where the key names a current actor.
//
// SAV-CELLLOAD-110 names one rebind rule for all ten of a cell record's
// identity slots: a nonzero key is looked up in the archive identity map,
// and success replaces it with a live address, while zero and a failed
// lookup leave the saved value unchanged. Ground and Air are the two slots
// this build has a live actor registry for at LOAD; Bound reports whether
// that lookup found a current actor. This type deliberately does not reuse
// SavedActorSlot (savedmotion.go): the two are independent readers of the
// same rebind RULE for two different subsystems, not one shared mechanism,
// and conflating them would make this story's own resolution a special case
// of the unrelated motion-continuation overlay that type belongs to.
type SavedCellActorSlot struct {
	Key    uint32
	Entity EntityID
	Bound  bool
}

// SavedCellRecord is one archived cell's residual state: the fields no
// earlier story already carries in its own typed form (SAV-CELLLOAD-111).
// BaselineCost/BaselineStatic live in SavedStructureCell and the six trigger
// bytes in cellTail; this holds the layer count, both residue spans, the two
// movement-domain actor keys and their rebind, and the Sack/SpellEffect
// layer keys — carried opaquely because this build has no live identity
// registry for either class yet (docs/DIVERGENCES.md).
type SavedCellRecord struct {
	Cell                uint16
	LayerCount          uint8
	Residue0            uint8
	Residue1            [2]byte
	Ground, Air         SavedCellActorSlot
	Sack                uint32
	SpellEffects        [6]uint32
	UnresolvedBuilding  uint32
	HasFootprints       bool
	FootGround, FootAir SavedCellActorSlot
	HasEmbeddedKey      bool
	EmbeddedKey         uint16
}

// SavedCellRecords returns this world's carried cell-record residue, in
// ascending cell-key order. It is a fresh slice: mutating the result cannot
// reach the world it came from.
func (w *World) SavedCellRecords() []SavedCellRecord {
	out := make([]SavedCellRecord, len(w.savedCellRecords))
	copy(out, w.savedCellRecords)
	return out
}

// SetSavedCellRecords replaces the carried records outright, with no
// validation. Form85 gives the field a wire position
// (carriedresumebinary.go), so both staging round trips now carry it through
// UnmarshalBinary like every other field and neither calls this any more; it
// remains for a caller that wants to set the field directly without a
// byte-form round trip.
func (w *World) SetSavedCellRecords(records []SavedCellRecord) {
	w.savedCellRecords = append([]SavedCellRecord(nil), records...)
}

// Physical slot writers update the carried view at the same mutation point.
// They do not create an absent residue carrier or change the other layer.
func (w *World) syncCurrentCellActor(key uint16, layer int, slot SavedActorSlot) {
	i := sort.Search(len(w.savedCellRecords), func(i int) bool { return w.savedCellRecords[i].Cell >= key })
	if i == len(w.savedCellRecords) || w.savedCellRecords[i].Cell != key {
		return
	}
	value := SavedCellActorSlot{Key: slot.Key, Entity: slot.Entity, Bound: slot.Bound}
	if layer == 0 {
		w.savedCellRecords[i].Ground = value
	} else {
		w.savedCellRecords[i].Air = value
	}
}

func (w *World) syncCurrentCellSack(key uint16, identity uint32) {
	i := sort.Search(len(w.savedCellRecords), func(i int) bool { return w.savedCellRecords[i].Cell >= key })
	if i < len(w.savedCellRecords) && w.savedCellRecords[i].Cell == key {
		w.savedCellRecords[i].Sack = identity
	}
}

func (w *World) removeCurrentCellRecord(key uint16) {
	i := sort.Search(len(w.savedCellRecords), func(i int) bool { return w.savedCellRecords[i].Cell >= key })
	if i < len(w.savedCellRecords) && w.savedCellRecords[i].Cell == key {
		w.savedCellRecords = append(w.savedCellRecords[:i], w.savedCellRecords[i+1:]...)
	}
	w.removeCellChain(key)
}

func (w *World) SavedCellOrder() []uint16 {
	return slices.Clone(w.cellChain)
}

func (w *World) touchCellChain(key uint16) {
	if !w.game.cellEntries || slices.Contains(w.cellChain, key) {
		return
	}
	w.cellChain = append(w.cellChain, key)
}

func (w *World) removeCellChain(key uint16) {
	if !w.game.cellEntries {
		return
	}
	if i := slices.Index(w.cellChain, key); i >= 0 {
		w.cellChain = append(w.cellChain[:i], w.cellChain[i+1:]...)
	}
}

func (w *World) savedCellFootprintBits(key uint16) (ground, air bool) {
	i := sort.Search(len(w.savedCellRecords), func(i int) bool { return w.savedCellRecords[i].Cell >= key })
	if i == len(w.savedCellRecords) || w.savedCellRecords[i].Cell != key {
		return false, false
	}
	r := w.savedCellRecords[i]
	if r.HasFootprints {
		return r.FootGround.Key != 0 || r.FootGround.Bound, r.FootAir.Key != 0 || r.FootAir.Bound
	}
	return r.Ground.Key != 0 || r.Ground.Bound, r.Air.Key != 0 || r.Air.Bound
}

func (w *World) ensureSavedCellRecord(key uint16) (*SavedCellRecord, bool) {
	i := sort.Search(len(w.savedCellRecords), func(i int) bool { return w.savedCellRecords[i].Cell >= key })
	if i < len(w.savedCellRecords) && w.savedCellRecords[i].Cell == key {
		return &w.savedCellRecords[i], false
	}
	w.savedCellRecords = append(w.savedCellRecords, SavedCellRecord{})
	copy(w.savedCellRecords[i+1:], w.savedCellRecords[i:])
	w.savedCellRecords[i] = SavedCellRecord{Cell: key}
	if c := w.motionCell(key); c != nil {
		// The new row continues the entry it describes.
		r, p := &w.savedCellRecords[i], w.savedCellPayload(*c)
		r.LayerCount, r.Residue0 = p[2], p[3]
		copy(r.Residue1[:], p[50:])
		r.Ground, r.Air = SavedCellActorSlot(c.Ground), SavedCellActorSlot(c.Air)
		for n := range r.SpellEffects {
			r.SpellEffects[n] = binary.LittleEndian.Uint32(p[20+4*n:])
		}
	}
	w.touchCellChain(key)
	return &w.savedCellRecords[i], true
}

func (w *World) footprintLayerSlot(r *SavedCellRecord, layer int) *SavedCellActorSlot {
	if layer == 1 {
		return &r.FootAir
	}
	return &r.FootGround
}

// setFootprint stores actor i in the cell's footprint slot of its layer, where
// no other object holds it, and refreshes the cell; a missing entry is created
// first (R2-ENGINE-1213, R2-ENGINE-758).
func (w *World) setFootprint(i int, key uint16) {
	e := &w.entities[i]
	layer := e.Domain.layer()
	if slot := w.footprintSlot(key, layer); slot != nil && (slot.Bound || slot.Key != 0) {
		return
	}
	if w.savedCellPlanes != nil && w.createSavedCell(key) != "" {
		return
	}
	rec, _ := w.ensureSavedCellRecord(key)
	rec.HasFootprints = true
	*w.footprintLayerSlot(rec, layer) = SavedCellActorSlot{Key: w.motionActorKey(e.ID), Entity: e.ID, Bound: true}
	w.refreshFootprintCell(key, layer, true)
}

// clearFootprint empties the cell's footprint slot when it holds actor i,
// refreshes the cell and deletes an entry that is now empty.
func (w *World) clearFootprint(i int, key uint16) {
	e := &w.entities[i]
	layer := e.Domain.layer()
	slot := w.footprintSlot(key, layer)
	if slot == nil || !slot.Bound || slot.Entity != e.ID {
		return
	}
	*slot = SavedCellActorSlot{}
	w.refreshFootprintCell(key, layer, false)
	if w.savedCellPlanes != nil {
		w.deleteEmptySavedCell(key)
	}
}

// refreshFootprintCell is the cell's refresh after its footprint slot changed.
// A cell whose Building reference resolves to nothing keeps its bytes but the
// layer's bit.
func (w *World) refreshFootprintCell(key uint16, layer int, held bool) {
	p := w.savedCellPlanes
	if p == nil || w.motionCell(key) != nil && w.recomputeSavedCell(key) == "" {
		return
	}
	p.Dynamic[key] &^= 0x40 << layer
	if held {
		p.Dynamic[key] |= 0x40 << layer
	}
}

// refreshCellEntry refreshes a cell entry after one of its slots changed, and
// deletes it when nothing is left in it.
func (w *World) refreshCellEntry(key uint16) {
	if !w.game.cellEntries || w.savedCellPlanes == nil || w.motionCell(key) == nil {
		return
	}
	ground, air := w.savedCellFootprintBits(key)
	w.refreshFootprintCell(key, 0, ground)
	w.refreshFootprintCell(key, 1, air)
	w.deleteEmptySavedCell(key)
}

// footprintSlot is the cell's footprint slot on the layer, nil where the cell
// holds none.
func (w *World) footprintSlot(key uint16, layer int) *SavedCellActorSlot {
	at := sort.Search(len(w.savedCellRecords), func(k int) bool { return w.savedCellRecords[k].Cell >= key })
	if at == len(w.savedCellRecords) || w.savedCellRecords[at].Cell != key || !w.savedCellRecords[at].HasFootprints {
		return nil
	}
	return w.footprintLayerSlot(&w.savedCellRecords[at], layer)
}

func (w *World) tracksCellFootprints() bool {
	return w.game.cellEntries && (len(w.savedCellRecords) > 0 || w.savedCellPlanes != nil)
}

func (w *World) ownsSavedFootprint(id EntityID, layer int, key uint16) bool {
	if !w.game.cellEntries {
		return false
	}
	slot := w.footprintSlot(key, layer)
	return slot != nil && slot.Bound && slot.Entity == id
}

// footprintSquares are the anchors of the squares actor i's footprint covers:
// the cell it stands on, and the other cell of a step it is in or has listed.
func (w *World) footprintSquares(i int) (squares [2]cell, n int) {
	e := &w.entities[i]
	if !counted(e) {
		return squares, 0
	}
	squares[0] = cell{x: e.X, y: e.Y}
	if h, ok := e.heldCell(); ok {
		squares[1] = h
		return squares, 2
	}
	if at, held := w.claimOf(i).first(); held {
		squares[1] = at
		return squares, 2
	}
	return squares, 1
}

// footprintRing is the side of the square a footprint pass covers.
func footprintRing(size uint8) uint8 { return uint8(footprintSide(size)) + 2 }

// eachRingCell visits the (size + 2) square around actor i's cell and reports
// whether one of the squares covers the visited cell.
func (w *World) eachRingCell(i int, squares []cell, visit func(key uint16, covered bool) bool) {
	e := &w.entities[i]
	eachFootprintCell(footprintRing(e.TokenSize), e.X-1, e.Y-1, edgeKeepAll, func(x, y int32) bool {
		key, ok := savedPlaneKey(x, y)
		if !ok {
			return true
		}
		covered := false
		for _, s := range squares {
			covered = covered || footprintsOverlap(x, y, 1, s.x, s.y, e.TokenSize)
		}
		return visit(key, covered)
	})
}

// passFootprint is the footprint pass over actor i's ring: the squares are set
// and every other cell is cleared of the actor. Without a square it clears the
// whole ring (R2-ENGINE-1213, R2-ENGINE-2317).
func (w *World) passFootprint(i int, squares ...cell) {
	w.eachRingCell(i, squares, func(key uint16, covered bool) bool {
		if covered {
			w.setFootprint(i, key)
		} else {
			w.clearFootprint(i, key)
		}
		return true
	})
	e := &w.entities[i]
	w.refreshPlaneBlocks(e.X-1, e.Y-1, footprintRing(e.TokenSize))
}

// syncFootprint brings the footprint slots of actor i's ring to the cells it
// holds and claims, by a pass that clears and a pass that sets. A ring that
// agrees is not written.
func (w *World) syncFootprint(i int) {
	if !w.tracksCellFootprints() {
		return
	}
	e := &w.entities[i]
	layer := e.Domain.layer()
	squares, n := w.footprintSquares(i)
	agrees := true
	w.eachRingCell(i, squares[:n], func(key uint16, covered bool) bool {
		slot := w.footprintSlot(key, layer)
		held := slot != nil && slot.Bound && slot.Entity == e.ID
		if covered && !held {
			p := w.savedCellPlanes
			agrees = slot != nil && (slot.Bound || slot.Key != 0) || p != nil && w.motionCell(key) == nil && p.CostKnown[key] == 0
		} else {
			agrees = covered || !held
		}
		return agrees
	})
	if agrees {
		return
	}
	w.passFootprint(i)
	if n > 0 {
		w.passFootprint(i, squares[:n]...)
	}
}

func (w *World) syncFootprints() {
	if !w.tracksCellFootprints() {
		return
	}
	for i := range w.entities {
		w.syncFootprint(i)
	}
}

// setActorCell writes the cell of actor i, the one writer of X and Y in play:
// the footprint leaves the ring around the old cell first.
func (w *World) setActorCell(i int, x, y int32) {
	e := &w.entities[i]
	if e.X == x && e.Y == y {
		return
	}
	w.releaseFootprint(i)
	e.X, e.Y = x, y
}

// moveActorCell is setActorCell for a move without a step: on a World that
// keeps cell entries the occupant slots leave and enter with the actor
// (R2-ENGINE-1213).
func (w *World) moveActorCell(i int, x, y int32) {
	slots := w.game.cellEntries && w.savedCellPlanes != nil && !w.entities[i].OffMap
	w.releaseFootprint(i)
	if slots {
		w.leavePresenceCells(i)
	}
	w.entities[i].X, w.entities[i].Y = x, y
	if slots {
		w.enterPresenceCells(i)
	}
}

func (w *World) releaseFootprint(i int) {
	if w.tracksCellFootprints() {
		w.passFootprint(i)
	}
}

// ImportOriginalCellRecords overlays the saved projection after map
// construction, the same overlay point ImportOriginalCellTails uses: this is
// an independent reader of the same source table SAV-CELLLOAD-109 describes,
// not a second writer of live gameplay state, so it does not gate on or
// interact with cellTails or savedStructureCells. The caller has already
// applied SAV-CELLLOAD-109's own last-write-wins duplicate-key rule; this
// only sorts and validates the result is then strictly ascending.
func (w *World) ImportOriginalCellRecords(records []SavedCellRecord) error {
	out := append([]SavedCellRecord(nil), records...)
	sort.Slice(out, func(i, j int) bool { return out[i].Cell < out[j].Cell })
	for i := 1; i < len(out); i++ {
		if out[i].Cell == out[i-1].Cell {
			return fmt.Errorf("sim: saved cell records have duplicate key %04x", out[i].Cell)
		}
	}
	w.savedCellRecords = out
	if w.game.cellEntries {
		// An entry of the map's own construction stands before the read ones.
		chain := make([]uint16, 0, len(records))
		for _, key := range w.cellChain {
			if !slices.ContainsFunc(records, func(r SavedCellRecord) bool { return r.Cell == key }) {
				chain = append(chain, key)
			}
		}
		for _, r := range records {
			chain = append(chain, r.Cell)
		}
		w.cellChain = chain
	}
	return nil
}

// CellFootprints is the footprint table of a SAVE: for each cell the record
// key of its ground and air footprint holder. Live actors mark the squares
// they cover and head for, the first holder keeping a cell; a loaded cell
// record then overrides its cell with its footprint slots, a slot bound to a
// live actor taking that actor's key where it has one. keys names each live
// actor's record key.
func (w *World) CellFootprints(keys map[EntityID]uint32) map[uint16][2]uint32 {
	out := map[uint16][2]uint32{}
	mark := func(ax, ay int32, size uint8, layer int, key uint32) {
		if key == 0 {
			return
		}
		side := int32(max(uint8(1), size))
		for y := int32(0); y < side; y++ {
			for x := int32(0); x < side; x++ {
				cell := uint16(ax+x) | uint16(ay+y)<<8
				fp := out[cell]
				if fp[layer] == 0 {
					fp[layer] = key
					out[cell] = fp
				}
			}
		}
	}
	for _, e := range w.Entities() {
		if !e.Alive() || e.OffMap {
			continue
		}
		layer := 0
		if e.Domain == DomainAir {
			layer = 1
		}
		key := keys[e.ID]
		mark(e.X, e.Y, e.TokenSize, layer, key)
		if target, ok := w.EntityFootprintTarget(e.ID); ok {
			mark(target.X, target.Y, e.TokenSize, layer, key)
		}
	}
	resolve := func(slot SavedCellActorSlot) uint32 {
		if slot.Bound {
			if k := keys[slot.Entity]; k != 0 {
				return k
			}
		}
		return slot.Key
	}
	for _, row := range w.SavedCellRecords() {
		if row.HasFootprints {
			out[row.Cell] = [2]uint32{resolve(row.FootGround), resolve(row.FootAir)}
		}
	}
	return out
}
