package sim

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"slices"
	"sort"
)

// SavedStructureClass tags the archive class independently of the graphics kind.
// Subclasses use the base physical/area/inspection policy, not invented services.
type SavedStructureClass uint8

const (
	SavedBuilding SavedStructureClass = iota + 1
	SavedOutpost
	SavedTavern
	SavedShop
	GeneratedBuilding
	GeneratedOutpost
	GeneratedTavern
	GeneratedShop
	// SavedPointer is the second game's Pointer: a Building with one more
	// word, +0x6c (R2-ENGINE-603). It keeps the Building's policy.
	SavedPointer
	// SavedInn is the second game's Inn (R2-ENGINE-1820); its record is a
	// Building's and it keeps the Building's policy.
	SavedInn
)

// Known reports a class the saved structure section holds.
func (c SavedStructureClass) Known() bool { return c >= SavedBuilding && c <= SavedInn }

func (c SavedStructureClass) Generated() bool { return c >= GeneratedBuilding && c <= GeneratedShop }
func (c SavedStructureClass) BaseClass() SavedStructureClass {
	if c.Generated() {
		return c - 4
	}
	return c
}

// SavedStructure is typed retained source state beside a live Structure. Health,
// geometry and footprint masks belong to the live Structure. SourceKey is
// never a native handle. AuthoredIndex binds a compiled ALM script reference only
// when HasAuthored is true; absent ALM objects cannot resurrect on that path.
// Base52 is the Building's embedded 22-byte record, which no Building code
// writes after its zeroing constructor; it is the bytes a LOAD read (SAV-1385).
type SavedStructure struct {
	ID                        StructureID
	Class                     SavedStructureClass
	SourceKey                 uint32
	ArchiveIndex              archiveIndex
	AuthoredID, AuthoredIndex uint32
	HasAuthored               bool
	Position                  [12]byte
	RuntimeID                 uint32
	// Token0C is a word: the second game's Building rows run past 255. The
	// section holds its low byte; tokenRowFormVersion holds a higher byte.
	Token0C, Token0E, Token18 uint16
	Token1C, Reference        uint32
	Base52                    [22]byte
	Kind                      uint8
	Field46                   uint16
	Field48                   uint8
	Blocking                  uint32
	Tavern9C, Shop70          uint32
	OutpostWords              [4]uint32
	OutpostRecords            [][8]byte
	// Pointer6C is a SavedPointer's +0x6c word: a use runs that action when it
	// is above 0 (R2-ENGINE-5284). The section writes it after a Pointer's
	// record only.
	Pointer6C uint32
}

// UseKind retains the type word of a plain building when it names the
// saved table row. Older records with no matching word keep the byte.
func (s SavedStructure) UseKind() uint16 {
	if s.Class.BaseClass() == SavedBuilding && byte(s.Token0E) == s.Kind {
		return s.Token0E
	}
	return uint16(s.Kind)
}

// SavedStructureCell is the final cell overlay, in ascending packed-key order.
// A present cell with HasStructure=false preserves an explicit null overwrite.
// Baselines are retained for future recomputation, not mistaken for a current
// block plane. Dynamic actor occupancy remains the simulation's own state.
type SavedStructureCell struct {
	Cell                         uint16
	BaselineCost, BaselineStatic uint8
	ID                           StructureID
	HasStructure                 bool
}

func cloneSavedStructures(src []SavedStructure) []SavedStructure {
	out := slices.Clone(src)
	for i := range out {
		out[i].OutpostRecords = slices.Clone(out[i].OutpostRecords)
	}
	return out
}

// SavedStructures distinguishes absent legacy state from a saved empty roster.
func (w *World) SavedStructures() ([]SavedStructure, []SavedStructureCell, bool) {
	return cloneSavedStructures(w.savedStructures), slices.Clone(w.savedStructureCells), w.hasSavedStructures
}

// StructureRuntimeID is the runtime id a structure was made or saved with, or
// false where the World holds none.
func (w *World) StructureRuntimeID(id StructureID) (uint32, bool) {
	i, ok := slices.BinarySearchFunc(w.savedStructures, id, func(s SavedStructure, id StructureID) int {
		return cmp.Compare(s.ID, id)
	})
	if !ok {
		return 0, false
	}
	return w.savedStructures[i].RuntimeID, w.savedStructures[i].RuntimeID != 0
}

func validateSavedStructures(structures []Structure, source []SavedStructure, cells []SavedStructureCell) error {
	if len(structures) != len(source) {
		return fmt.Errorf("saved structures: roster/source count mismatch")
	}
	keys := make(map[uint32]bool, len(source))
	archives := make(map[archiveIndex]bool, len(source))
	authored := make(map[uint32]bool, len(source))
	for i, s := range source {
		if s.ID != structures[i].ID || (i > 0 && s.ID <= source[i-1].ID) {
			return fmt.Errorf("saved structures: invalid native ordering at %d", i)
		}
		if !s.Class.Known() || s.SourceKey == 0 || keys[s.SourceKey] || (!s.Class.Generated() && s.ArchiveIndex == 0) || (s.Class.Generated() && s.ArchiveIndex != 0) || s.ArchiveIndex != 0 && archives[s.ArchiveIndex] {
			return fmt.Errorf("saved structures: invalid class/source identity at %d", i)
		}
		keys[s.SourceKey], archives[s.ArchiveIndex] = true, true
		if (!s.HasAuthored && s.AuthoredIndex != 0) ||
			(s.HasAuthored && (s.AuthoredID == 0 || authored[s.AuthoredIndex] || uint32(s.ID) != s.AuthoredIndex)) {
			return fmt.Errorf("saved structures: ambiguous authored binding at %d", i)
		}
		if s.HasAuthored {
			authored[s.AuthoredIndex] = true
		}
		st := structures[i]
		if st.Col != int32(s.Position[0]) || st.Row != int32(s.Position[1]) {
			return fmt.Errorf("saved structures: position disagrees at %d", i)
		}
		if s.Class.BaseClass() != SavedOutpost && (s.OutpostWords != [4]uint32{} || len(s.OutpostRecords) != 0) {
			return fmt.Errorf("saved structures: Outpost state on another class")
		}
		if s.Class.BaseClass() != SavedShop && s.Shop70 != 0 {
			return fmt.Errorf("saved structures: Shop state on another class")
		}
		if s.Class.BaseClass() != SavedTavern && s.Tavern9C != 0 {
			return fmt.Errorf("saved structures: Tavern state on another class")
		}
		if s.Class != SavedPointer && s.Pointer6C != 0 {
			return fmt.Errorf("saved structures: Pointer state on another class")
		}
	}
	for i, c := range cells {
		if i > 0 && c.Cell <= cells[i-1].Cell {
			return fmt.Errorf("saved structures: cell order is not canonical")
		}
		if (c.HasStructure && indexOfStructure(structures, c.ID) < 0) || (!c.HasStructure && c.ID != 0) {
			return fmt.Errorf("saved structures: invalid cell %04x binding", c.Cell)
		}
	}
	return nil
}

// ConstructSavedStructures attaches semantic authority to the existing fresh
// constructor roster. Its geometry and attachment mask already own the grid;
// this never applies LOAD's terrain replacement or replays attachment.
func (w *World) ConstructSavedStructures(source []SavedStructure, cells []SavedStructureCell) error {
	if w == nil || w.tick != 0 || w.hasSavedStructures {
		return fmt.Errorf("saved structures: constructor requires a fresh unbound world")
	}
	for _, s := range source {
		if !s.Class.Generated() {
			return fmt.Errorf("saved structures: constructor requires generated provenance")
		}
	}
	// A Building takes the id of its map id where the game keys it so
	// (R2-ENGINE-857), else the allocator's, in row order (SAV-1368).
	source = cloneSavedStructures(source)
	marks := w.runtimeIDMarks()
	for i := range source {
		if source[i].RuntimeID == 0 {
			source[i].RuntimeID = w.mapRuntimeID(source[i].AuthoredID)
		}
		if source[i].RuntimeID == 0 {
			source[i].RuntimeID = marks.LowestClear()
			marks.Mark(source[i].RuntimeID)
		}
	}
	if err := validateSavedStructures(w.structures, source, cells); err != nil {
		return err
	}
	if len(cells) != len(w.structureSlots) {
		return fmt.Errorf("saved structures: constructor cell roster differs from current aliases")
	}
	for _, cell := range cells {
		index, present := w.structureSlots[cell.Cell]
		if !cell.HasStructure || !present || w.structures[index].ID != cell.ID {
			return fmt.Errorf("saved structures: constructor cell ownership differs from current aliases")
		}
	}
	w.savedStructures, w.savedStructureCells, w.hasSavedStructures = cloneSavedStructures(source), slices.Clone(cells), true
	w.rebuildStructureSlots()
	w.attachStructureRecords()
	// An entry that stood before the roster holds its cell's baselines too, as
	// every entry a LOAD reads does (SAV-CELLENTRY-582).
	// Without cell planes a record holds its two slots and no baseline.
	if w.savedCellPlanes != nil {
		for _, c := range w.cellRecords {
			w.syncSavedStructureCell(c)
		}
	}
	return nil
}

// attachStructureRecords gives every Building cell of a World with cell
// planes the record the attach writes (TERR-240): a cell without one gets a
// zeroed record with the cell's baselines and this-record bit 5, and the
// record names its Building at +12. The structure cell then reads the record,
// as a LOAD reads it, and the cell is recomputed: its blocking mask sets or
// clears Static and Dynamic bits 0 and 2.
func (w *World) attachStructureRecords() {
	p := w.savedCellPlanes
	if p == nil {
		return
	}
	keys := make(map[StructureID]uint32, len(w.savedStructures))
	for _, s := range w.savedStructures {
		keys[s.ID] = s.SourceKey
	}
	for _, sc := range slices.Clone(w.savedStructureCells) {
		if !sc.HasStructure {
			continue
		}
		if w.motionCell(sc.Cell) == nil {
			c := SavedActorCell{Cell: sc.Cell}
			c.Payload[0], c.Payload[1] = sc.BaselineCost, sc.BaselineStatic
			at := sort.Search(len(w.cellRecords), func(i int) bool { return w.cellRecords[i].Cell >= sc.Cell })
			w.cellRecords = slices.Insert(w.cellRecords, at, c)
			p.Static[sc.Cell] |= 0x20
		}
		c := w.motionCell(sc.Cell)
		binary.LittleEndian.PutUint32(c.Payload[12:], keys[sc.ID])
		w.syncSavedStructureCell(*c)
		w.recomputeSavedCell(sc.Cell)
	}
}

// RestoreAbsentStructureCells removes, from a World without cell planes, the
// rows a LOAD read for cells the saved World held none for. A row with a
// Building or with other baselines stays.
func (w *World) RestoreAbsentStructureCells(rows []SavedStructureCell) {
	if w.savedCellPlanes != nil || len(rows) == 0 {
		return
	}
	absent := make(map[SavedStructureCell]bool, len(rows))
	for _, r := range rows {
		absent[r] = true
	}
	w.savedStructureCells = slices.DeleteFunc(slices.Clone(w.savedStructureCells), func(c SavedStructureCell) bool { return absent[c] })
	w.rebuildStructureSlots()
}

// ImportOriginalStructures replaces the roster and its explicit cell occupancy
// atomically on an unadvanced construction candidate. The caller supplies a
// terrain-only baseline with the saved static block overlay already applied.
// It deliberately never invokes the constructor footprint attachment routine.
func (w *World) ImportOriginalStructures(structures []Structure, source []SavedStructure, cells []SavedStructureCell, grid []byte) error {
	if w == nil || w.tick != 0 {
		return fmt.Errorf("saved structures: requires an unadvanced world")
	}
	if len(grid) != len(w.grid) {
		return fmt.Errorf("saved structures: block plane extent mismatch")
	}
	for _, b := range grid {
		if b&(gridReserved&^blockStaticObject) != 0 {
			return fmt.Errorf("saved structures: reserved block bits")
		}
	}
	cs, ss, cc := slices.Clone(structures), cloneSavedStructures(source), slices.Clone(cells)
	sort.Slice(cs, func(i, j int) bool { return cs[i].ID < cs[j].ID })
	sort.Slice(ss, func(i, j int) bool { return ss[i].ID < ss[j].ID })
	// Input cells are archive-ordered; duplicate keys have last-write semantics.
	last := make(map[uint16]SavedStructureCell, len(cc))
	for _, c := range cc {
		last[c.Cell] = c
	}
	cc = cc[:0]
	for _, c := range last {
		cc = append(cc, c)
	}
	sort.Slice(cc, func(i, j int) bool { return cc[i].Cell < cc[j].Cell })
	if err := validateSavedStructures(cs, ss, cc); err != nil {
		return err
	}
	w.structures, w.savedStructures, w.savedStructureCells = cs, ss, cc
	w.hasSavedStructures = true
	w.grid = slices.Clone(grid)
	// On a World with cell planes the planes own the grid's block bits, and a
	// cell record names only a Building of the imported roster.
	w.syncNativeSavedPlaneGrid()
	for i := range w.cellRecords {
		if w.savedCellPlanes == nil {
			break
		}
		key := binary.LittleEndian.Uint32(w.cellRecords[i].Payload[12:])
		if _, _, found := w.savedCellBuilding(key); key != 0 && !found {
			binary.LittleEndian.PutUint32(w.cellRecords[i].Payload[12:], 0)
		}
	}
	w.rebuildStructureSlots()
	return nil
}
