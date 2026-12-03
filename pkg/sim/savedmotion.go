package sim

import (
	"encoding/binary"
	"fmt"
	"slices"
	"sort"
)

// SavedActorPosition is the literal Token Position, including its independently
// stored packed-cell copy and otherwise uninterpreted residue/terrain key.
type SavedActorPosition struct {
	Cell, PackedCell uint16
	FineX, FineY     uint8
	Residue          uint16
	TerrainKey       uint32
}

func (p SavedActorPosition) centred() bool { return p.FineX == 128 && p.FineY == 128 }

// SavedActorMotion owns the current imported Position and mover, not a second
// renderer position. The two route lists are distinct from World.Route.
// Active executes only an admitted crossing to its first center. A centered
// pending turn uses the existing Mover bytes while Active stays false. Issue marks
// unsupported continuation/projection while preserving native saveability.
// Current becomes false when a later native producer supersedes this state.
type SavedActorMotion struct {
	Entity                    EntityID
	Position                  SavedActorPosition
	Mover                     [180]byte
	StaticRoute, DynamicRoute []uint16
	Current, Active           bool
	Issue                     string
	ActorAction               uint32
}

// SavedActorSlot separates an original numeric key from its exact native
// binding. Zero and unresolved keys are retained, never cast to EntityID.
type SavedActorSlot struct {
	Key    uint32
	Entity EntityID
	Bound  bool
}

// SavedActorCell retains an existing complete cell payload. Ground/Air are
// validated typed projections of its +04/+08 keys. No new payload is invented.
type SavedActorCell struct {
	Cell        uint16
	Ground, Air SavedActorSlot
	Payload     [52]byte
}

type SavedActorBlock struct {
	Cell        uint16
	Dyn, Static uint8
}

type savedActorMotionState struct {
	Motions []SavedActorMotion
	Blocks  []SavedActorBlock
}

func cloneActorMotions(s *savedActorMotionState) *savedActorMotionState {
	if s == nil {
		return nil
	}
	out := *s
	out.Motions, out.Blocks = slices.Clone(s.Motions), slices.Clone(s.Blocks)
	for i := range out.Motions {
		out.Motions[i].StaticRoute = slices.Clone(out.Motions[i].StaticRoute)
		out.Motions[i].DynamicRoute = slices.Clone(out.Motions[i].DynamicRoute)
	}
	return &out
}

// SavedActorMotions returns the imported motion, the per-cell records and the
// block deltas. Present reports the motion, the records or the planes.
func (w *World) SavedActorMotions() ([]SavedActorMotion, []SavedActorCell, []SavedActorBlock, bool) {
	cells := slices.Clone(w.cellRecords)
	s := cloneActorMotions(w.savedMotion)
	if s == nil {
		if w.savedCellPlanes != nil {
			// A World with planes and no imported motion holds its Block
			// records in the planes.
			return nil, cells, w.planeBlocks(0), true
		}
		// A slot table is the World's own occupancy, not imported authority.
		return nil, cells, nil, len(w.cellRecords) > 0 && !w.HoldsSlotTable()
	}
	return s.Motions, cells, s.Blocks, true
}

func (w *World) motionFor(id EntityID) *SavedActorMotion {
	if w.savedMotion == nil {
		return nil
	}
	i := sort.Search(len(w.savedMotion.Motions), func(i int) bool { return w.savedMotion.Motions[i].Entity >= id })
	if i == len(w.savedMotion.Motions) || w.savedMotion.Motions[i].Entity != id {
		return nil
	}
	return &w.savedMotion.Motions[i]
}

func (w *World) motionActive(id EntityID) bool {
	m := w.motionFor(id)
	return m != nil && m.Current && (m.Active || savedTurnQueued(m))
}

func (w *World) ActorMotionActive(id EntityID) bool { return w.motionActive(id) }

// savedStepActive reports a loaded step still between cells: a new order
// keeps it to its centre (noteActorMotionOrder), and in the first game a
// manual cast waits for that centre (MOVE-199).
func (w *World) savedStepActive(id EntityID) bool {
	m := w.motionFor(id)
	return m != nil && m.Current && m.Active && !w.game.castDropsLoadedStep
}

func (w *World) ActorFinePosition(id EntityID) (uint8, uint8, bool) {
	m := w.motionFor(id)
	if m == nil || !m.Current {
		return 0, 0, false
	}
	return m.Position.FineX, m.Position.FineY, true
}

func (w *World) SavedActorMotionIssues() []string {
	var out []string
	if w.savedMotion != nil {
		for _, m := range w.savedMotion.Motions {
			if m.Issue != "" {
				out = append(out, fmt.Sprintf("actor %d: %s", m.Entity, m.Issue))
			}
		}
	}
	return out
}

// ImportOriginalActorMotions adopts a detached batch on the caller's private
// load candidate. Its restored session timestamp need not be zero. Existing
// motion authority cannot be replaced through this one-time import operation.
// Semantic unsupported cases stay readable with an issue; malformed bindings
// fail atomically. Nil in all three arguments explicitly means absent authority.
func (w *World) ImportOriginalActorMotions(motions []SavedActorMotion, cells []SavedActorCell, blocks []SavedActorBlock) error {
	if w == nil || w.savedMotion != nil || len(w.cellRecords) > 0 {
		return fmt.Errorf("saved motion requires a candidate without motion authority")
	}
	if motions == nil && cells == nil && blocks == nil {
		w.savedMotion = nil
		return nil
	}
	s := cloneActorMotions(&savedActorMotionState{Motions: motions, Blocks: blocks})
	records := slices.Clone(cells)
	if records == nil {
		records = []SavedActorCell{}
	}
	sort.Slice(s.Motions, func(i, j int) bool { return s.Motions[i].Entity < s.Motions[j].Entity })
	// The game bridge supplies the final overlay per key, not archive history.
	sort.Slice(records, func(i, j int) bool { return records[i].Cell < records[j].Cell })
	sort.Slice(s.Blocks, func(i, j int) bool { return s.Blocks[i].Cell < s.Blocks[j].Cell })
	staged := *w
	staged.entities = slices.Clone(w.entities)
	staged.routes = slices.Clone(w.routes)
	// Cell rows alone leave a native-mover World holding planes and records
	// only, with no actor motion to carry.
	kept := moverBodies[w.game.movers].keepMotion(s, motions == nil && blocks == nil)
	staged.savedMotion = kept
	staged.cellRecords = records
	for i := range s.Motions {
		m := &s.Motions[i]
		at := indexOfEntity(staged.entities, m.Entity)
		if at < 0 {
			return fmt.Errorf("saved motion names missing actor %d", m.Entity)
		}
		e := &staged.entities[at]
		nameClaimedRouteCell(&m.Mover)
		m.Current, m.Active, m.Issue = true, false, ""
		e.X, e.Y = int32(m.Position.Cell&255), int32(m.Position.Cell>>8)
		e.clearTransit()
		e.Facing = m.Mover[0]
		e.clearTurn()
		m.Issue = staged.motionAdmissionIssue(*m, *e)
		m.Active = m.Issue == "" && (m.Position.FineX != 128 || m.Position.FineY != 128)
		if !m.Active && m.Issue == "" && !pendingSavedMotionTurn(*m) {
			// A motion imported already centered has no crossing for
			// advanceSavedMotion to finish; this is its only entry point.
			if staged.beginSavedRouteContinuation(at, m) {
				if err := mintedContinuationFault(*m, *e, staged.routes[at]); err != nil {
					return fmt.Errorf("saved motion actor %d: %w", m.Entity, err)
				}
			}
		}
	}
	if err := staged.savedMotionFault(); err != nil {
		return err
	}
	w.entities, w.savedMotion, w.routes, w.cellRecords = staged.entities, kept, staged.routes, records
	w.dropMovers()
	w.refreshSavedPlaneBlocks()
	return nil
}

// mintedContinuationFault mirrors, at the one moment they are still
// guaranteed true, the position and liveness invariants savedMotionFault
// applies to a Current motion. beginSavedRouteContinuation immediately
// clears Current, so savedMotionFault's own !m.Current branch never
// re-derives them for the motions this story mints; this stands in their
// place, checked once, here, before the staged import commits.
//
// It is deliberately NOT folded into savedMotionFault itself. Once native
// movement has taken even one step along the continued route, m.Position
// (frozen until death or splitSavedMotions restores it) and the entity's
// own X/Y (updated every step, advanceSavedMotion/step.go) disagree. Re-running this
// comparison at an arbitrary later Save or Load would refuse every ordinary
// save taken after the unit's first native step past where continuation
// began, not merely a hostile one.
//
// route is the exact []cell beginSavedRouteContinuation just wrote to
// w.routes[i]. World.UnmarshalBinary's decodeRoutes (binary.go) has two
// further refusals for a stored route besides the bounds/adjacency/domain
// ones motionAdmissionIssue already mirrors before continuation ever runs: a
// route on an entity with no target, and a route whose last cell is not that
// target (F-1). beginSavedRouteContinuation sets e.HasTarget and
// e.TargetX/TargetY from route's own last element in the same two statements
// that write w.routes[i], so neither shape is reachable through this call
// site today; both are checked here anyway; a future change that separated
// those two writes would otherwise silently mint a continuation the byte
// form refuses, exactly as the domain check's own absence once did.
func mintedContinuationFault(m SavedActorMotion, e Entity, route []cell) error {
	if e.X != int32(m.Position.Cell&255) || e.Y != int32(m.Position.Cell>>8) {
		return fmt.Errorf("minted continuation Position disagrees with the actor it began from")
	}
	if m.Position.Cell != m.Position.PackedCell {
		return fmt.Errorf("minted continuation Position cell representations disagree")
	}
	if !e.Alive() || e.OffMap {
		return fmt.Errorf("minted continuation names a dead or off-map actor")
	}
	if !e.HasTarget || len(route) == 0 {
		return fmt.Errorf("minted continuation route names an actor with no target")
	}
	if last := route[len(route)-1]; last.x != e.TargetX || last.y != e.TargetY {
		return fmt.Errorf("minted continuation route ends elsewhere than the actor's target")
	}
	return nil
}

func (w *World) motionAdmissionIssue(m SavedActorMotion, e Entity) string {
	if !e.Alive() || e.OffMap {
		return "original motion is not an on-map living crossing"
	}
	if m.Position.Cell != m.Position.PackedCell {
		return "Position cell representations disagree"
	}
	if _, ok := w.cellIndex(e.X, e.Y); !ok {
		return "original Position is outside the native map"
	}
	// StaticRoute/DynamicRoute elements are the packed cell `(y<<8)|x`
	// MOVE-ROUTE-004 defines and SAV-630 confirms by both the save and the
	// load arm; a hostile or truncated file can still claim a cell the
	// native map never had, which must refuse admission rather than index
	// out of bounds later.
	//
	// SAV-630's own corpus corroboration reads every one of 1,556 consecutive
	// element pairs WITHIN either list (1,146 static, 410 dynamic) as
	// Chebyshev-distance exactly 1 — never 0, never >1. beginSavedRouteContinuation
	// (pkg/sim/savedmotionroute.go) hands a list straight to w.routes[i], the
	// same wire form UnmarshalBinary refuses to decode a non-neighbour pair
	// into (binary.go's own "which are not neighbours" check): admission is
	// the place to refuse a file that violates this ahead of that later,
	// harder-to-diagnose failure, on the out-of-bounds check just above's own
	// precedent. This checks each list's OWN internal pairs only, never a
	// pair spanning the two lists: DIV-951 does not concatenate them.
	// A route cell this unit's own domain cannot cross is expected input:
	// MOVE-ROUTE-004 states the original's own route extractor "does not
	// re-test passability", so a route may name a closed cell. The route is
	// kept and the byte form holds it.
	for _, route := range [2][]uint16{m.StaticRoute, m.DynamicRoute} {
		prevX, prevY, has := int32(0), int32(0), false
		for _, packed := range route {
			x, y := int32(packed&0xff), int32(packed>>8)
			_, ok := w.cellIndex(x, y)
			if !ok {
				return "saved route names a cell outside the native map"
			}
			if has {
				dx, dy := x-prevX, y-prevY
				if dx < 0 {
					dx = -dx
				}
				if dy < 0 {
					dy = -dy
				}
				if dx > 1 || dy > 1 || (dx == 0 && dy == 0) {
					return "saved route has two consecutive cells that are not neighbours"
				}
			}
			prevX, prevY, has = x, y, true
		}
	}
	if m.Position.centred() {
		if binary.LittleEndian.Uint16(m.Mover[0xaa:]) != 0 || binary.LittleEndian.Uint16(m.Mover[0xac:]) != 0 {
			return "centered mover has unsupported pending operands"
		}
		if pendingSavedMotionTurn(m) && MoverHeadOf(m.Mover[:]).Rate == 0 {
			return "centered original turn has zero RotationSpeed"
		}
		return ""
	}
	o := w.savedOrder(e.ID)
	if o == nil || o.RepairStage != 0 || o.Raw[9] != 3 {
		return "noncentered mover lacks supported progress3"
	}
	if binary.LittleEndian.Uint16(m.Mover[0xaa:]) == 0 || binary.LittleEndian.Uint16(m.Mover[0xac:]) >= binary.LittleEndian.Uint16(m.Mover[0xaa:]) {
		return "active mover has unsupported elapsed/total"
	}
	if m.Mover[0xb0] == 0 && m.Mover[0xb1] == 0 || binary.LittleEndian.Uint16(m.Mover[0xae:]) > 7 {
		return "active mover has unsupported direction/steps"
	}
	if e.Turning() || w.orderState(&e).charging() || w.orderState(&e).scrollBegun() {
		return "active mover conflicts with a native action"
	}
	return ""
}

func (w *World) savedMotionFault() error {
	s := w.savedMotion
	if s == nil {
		return w.cellRecordFault()
	}
	if len(s.Motions) > 1<<20 || len(w.cellRecords) > 65536 || len(s.Blocks) > 65536 {
		return fmt.Errorf("saved motion population exceeds bounds")
	}
	span := uint64(12) + uint64(len(w.cellRecords))*64 + uint64(len(s.Blocks))*4
	for i, m := range s.Motions {
		if i > 0 && s.Motions[i-1].Entity >= m.Entity || len(m.StaticRoute) > 65536 || len(m.DynamicRoute) > 65536 || len(m.Issue) > 256 {
			return fmt.Errorf("invalid saved motion identity/count/issue")
		}
		span += 211 + uint64(len(m.Issue)) + 2*uint64(len(m.StaticRoute)+len(m.DynamicRoute))
		if span > maxSavedMotionBytes {
			return fmt.Errorf("saved motion byte population exceeds bounds")
		}
		at := indexOfEntity(w.entities, m.Entity)
		if !m.Current {
			if m.Active || m.Issue == "" {
				return fmt.Errorf("superseded motion lacks its explicit issue")
			}
			continue
		}
		if at < 0 || w.entities[at].X != int32(m.Position.Cell&255) || w.entities[at].Y != int32(m.Position.Cell>>8) {
			return fmt.Errorf("saved motion Position disagrees with current actor")
		}
		if _, inside := w.cellIndex(w.entities[at].X, w.entities[at].Y); !inside && (m.Active || m.Issue == "") {
			return fmt.Errorf("out-of-map saved motion lacks its inactive issue")
		}
		if m.Issue == "" && (!w.entities[at].Alive() || w.entities[at].OffMap || m.Position.Cell != m.Position.PackedCell || !m.Active && (m.Position.FineX != 128 || m.Position.FineY != 128 || binary.LittleEndian.Uint16(m.Mover[0xaa:]) != 0 || binary.LittleEndian.Uint16(m.Mover[0xac:]) != 0 || pendingSavedMotionTurn(m) && MoverHeadOf(m.Mover[:]).Rate == 0)) {
			return fmt.Errorf("unsupported saved motion lacks its explicit issue")
		}
		if m.Active && w.entities[at].OffMap {
			return fmt.Errorf("off-map actor has an active saved crossing")
		}
		if m.Active && (!w.entities[at].Alive() || m.Position.Cell != m.Position.PackedCell || m.Position.centred() || binary.LittleEndian.Uint16(m.Mover[0xaa:]) == 0 || binary.LittleEndian.Uint16(m.Mover[0xac:]) >= binary.LittleEndian.Uint16(m.Mover[0xaa:]) || binary.LittleEndian.Uint16(m.Mover[0xae:]) > 7 || m.Mover[0xb0] == 0 && m.Mover[0xb1] == 0 || w.entities[at].Transit != 0 || w.entities[at].Stride.Present) {
			return fmt.Errorf("invalid active saved crossing")
		}
	}
	if err := w.cellRecordFault(); err != nil {
		return err
	}
	for i, c := range s.Blocks {
		if i > 0 && s.Blocks[i-1].Cell >= c.Cell {
			return fmt.Errorf("saved actor block cells are not strictly ordered")
		}
	}
	return nil
}

// cellRecordFault validates the per-cell records: strictly ordered cells and
// typed slots that agree with the payload keys and bind one key per actor.
func (w *World) cellRecordFault() error {
	if len(w.cellRecords) > 65536 {
		return fmt.Errorf("saved actor cell population exceeds bounds")
	}
	boundKeys := make(map[uint32]EntityID)
	actorKeys := make(map[EntityID]uint32)
	for i, c := range w.cellRecords {
		if i > 0 && w.cellRecords[i-1].Cell >= c.Cell {
			return fmt.Errorf("saved actor cells are not strictly ordered")
		}
		for layer, slot := range []SavedActorSlot{c.Ground, c.Air} {
			// A native actor (no motion record) may hold a slot without a key
			// until SAVE supplies it; an imported mover's slot carries its key.
			native := w.motionFor(slot.Entity) == nil
			if slot.Key != binary.LittleEndian.Uint32(c.Payload[4+4*layer:]) || !slot.Bound && slot.Entity != 0 || slot.Bound && slot.Key == 0 && !native {
				return fmt.Errorf("saved actor cell %04x has an invalid typed slot", c.Cell)
			}
			if !slot.Bound || slot.Key == 0 {
				continue
			}
			if prior, present := boundKeys[slot.Key]; present && prior != slot.Entity {
				return fmt.Errorf("saved actor key binds multiple actors")
			}
			if prior, present := actorKeys[slot.Entity]; present && prior != slot.Key {
				return fmt.Errorf("saved actor binds multiple original keys")
			}
			if at := indexOfEntity(w.entities, slot.Entity); at >= 0 {
				if key := w.entities[at].SourceBinding.Identity; key != 0 && key != slot.Key {
					return fmt.Errorf("saved actor cell key disagrees with source identity")
				}
			}
			boundKeys[slot.Key], actorKeys[slot.Entity] = slot.Entity, slot.Key
		}
	}
	return nil
}

func (w *World) invalidateActorMotion(id EntityID, reason string) {
	if m := w.motionFor(id); m != nil && m.Current {
		m.Current, m.Active, m.Issue = false, false, reason
		w.releaseMotionClaim(m)
	}
}

// clearRestoredFelledActions clears a loaded dying actor's actions. The load
// ends the saved continuation without lowering the claim bit the file holds:
// only play releases it.
func (w *World) clearRestoredFelledActions(i int) {
	if m := w.motionFor(w.entities[i].ID); m != nil && m.Current {
		m.Current, m.Active, m.Issue = false, false, "native death supersedes original movement"
	}
	w.clearFelledActions(i)
}

func (w *World) noteActorMotionOrder(id EntityID) {
	if m := w.motionFor(id); m != nil && m.Current {
		m.Issue = "native order supersedes original route continuation"
		if !m.Active {
			m.Current = false
			w.releaseMotionClaim(m)
		}
	}
}

// releaseMotionClaim lowers the ground or air claim bit over the cells a mover
// saved as its claim and origin, outside its own footprint and where no other
// unit holds or claims them. The native order or step that ends the saved
// continuation leaves nothing else to release the bit, and a search reads the
// plane (AI-888).
func (w *World) releaseMotionClaim(m *SavedActorMotion) {
	at := indexOfEntity(w.entities, m.Entity)
	if w.savedCellPlanes == nil || at < 0 {
		return
	}
	e := &w.entities[at]
	layer := e.Domain.layer()
	changed := false
	for _, offset := range []int{0x80, 0xa6} {
		packed := binary.LittleEndian.Uint16(m.Mover[offset:])
		if packed == 0 {
			continue
		}
		eachFootprintCell(e.TokenSize, int32(packed&255), int32(packed>>8), edgeKeepAll, func(cx, cy int32) bool {
			key, ok := savedPlaneKey(cx, cy)
			if !ok || entityCoversCell(e, cx, cy) || w.motionReservedByOther(e.ID, layer, cx, cy) {
				return true
			}
			if c := w.motionCell(key); c != nil && motionSlot(c, layer).Key != 0 {
				return true
			}
			if bit := byte(0x40) << layer; w.savedCellPlanes.Dynamic[key]&bit != 0 {
				w.savedCellPlanes.Dynamic[key] &^= bit
				changed = true
			}
			return true
		})
	}
	if changed {
		w.refreshSavedPlaneBlocks()
	}
}

// motionReservedByOther reports that another actor of the layer holds a saved
// claim over (x, y).
func (w *World) motionReservedByOther(id EntityID, layer int, x, y int32) bool {
	for _, m := range w.savedActorMotionList() {
		if m.Entity == id {
			continue
		}
		other := indexOfEntity(w.entities, m.Entity)
		if other >= 0 && w.entities[other].Domain.layer() == layer && w.motionReserves(&m, x, y) {
			return true
		}
	}
	return false
}

func (w *World) motionCell(key uint16) *SavedActorCell {
	i := sort.Search(len(w.cellRecords), func(i int) bool { return w.cellRecords[i].Cell >= key })
	if i == len(w.cellRecords) || w.cellRecords[i].Cell != key {
		return nil
	}
	return &w.cellRecords[i]
}

func motionSlot(c *SavedActorCell, layer int) *SavedActorSlot {
	if layer == 0 {
		return &c.Ground
	}
	return &c.Air
}

func (w *World) currentMotionSlot(slot SavedActorSlot) bool {
	if slot.Key == 0 {
		return false
	}
	if !slot.Bound {
		return true
	}
	m := w.motionFor(slot.Entity)
	return m != nil && m.Current
}

// A reservation is a typed actor-owned footprint at the literal mover+80
// packed cell. Zero means absent under MOVE-CLAIM-007. No source pointer is
// interpreted here, and the actual saved slots remain independent.
func (w *World) motionReserves(m *SavedActorMotion, x, y int32) bool {
	if m == nil || !m.Current || !m.Active && !savedTurnQueued(m) {
		return false
	}
	at := indexOfEntity(w.entities, m.Entity)
	if at < 0 {
		return false
	}
	for _, offset := range []int{0x80, 0xa6} {
		key := binary.LittleEndian.Uint16(m.Mover[offset:])
		if key != 0 && footprintsOverlap(x, y, 1, int32(key&255), int32(key>>8), w.entities[at].TokenSize) {
			return true
		}
	}
	return false
}

func (w *World) motionOwnsCell(id EntityID, layer int, x, y int32) bool {
	m := w.motionFor(id)
	if m == nil || !m.Current {
		return false
	}
	if x >= 0 && x < 256 && y >= 0 && y < 256 {
		if c := w.motionCell(uint16(y)<<8 | uint16(x)); c != nil {
			slot := motionSlot(c, layer)
			if slot.Bound && slot.Entity == id {
				return true
			}
		}
	}
	return w.motionReserves(m, x, y)
}

func (w *World) occupySavedMotions(s *routeScratch) {
	for _, c := range w.cellRecords {
		if at, ok := w.cellIndex(int32(c.Cell&255), int32(c.Cell>>8)); ok {
			for layer, slot := range []SavedActorSlot{c.Ground, c.Air} {
				if w.currentMotionSlot(slot) {
					s.occ[layer*int(gridCells(w.bounds))+at]++
				}
			}
		}
	}
	if w.savedMotion == nil {
		return
	}
	for i := range w.savedMotion.Motions {
		m := &w.savedMotion.Motions[i]
		at := indexOfEntity(w.entities, m.Entity)
		// A queued turn holds the cell it claimed before it (MOVE-219).
		if !m.Current || !m.Active && !savedTurnQueued(m) || at < 0 {
			continue
		}
		e := &w.entities[at]
		seen := map[uint16]bool{}
		for _, offset := range []int{0x80, 0xa6} {
			key := binary.LittleEndian.Uint16(m.Mover[offset:])
			if key == 0 {
				continue
			}
			eachFootprintCell(e.TokenSize, int32(key&255), int32(key>>8), edgeClipTo(w.bounds), func(x, y int32) bool {
				n, _ := w.cellIndex(x, y)
				k := uint16(y)<<8 | uint16(x)
				if seen[k] {
					return true
				}
				seen[k] = true
				c := w.motionCell(k)
				if c == nil || !motionSlot(c, e.Domain.layer()).Bound || motionSlot(c, e.Domain.layer()).Entity != e.ID {
					s.occ[int(e.Domain.layer())*int(gridCells(w.bounds))+n]++
				}
				return true
			})
		}
	}
}

// advanceSavedMotion is the only active imported displacement. Its known step
// and cleanup follow MOVE-STEP-010, MOVE-CLOCK-032 and MOVE-CLAIM-007/REFRESH-012; complete
// boundary callbacks are not claimed by the current-state projection.
// New-cell construction, failed attachment and full cell recomputation are
// unimplemented branches, not unknown constructor laws (SAV-CELLENTRY-582).
func (w *World) advanceSavedMotion(i int, scratch *routeScratch) bool {
	e := &w.entities[i]
	m := w.motionFor(e.ID)
	if m == nil || !m.Current {
		return false
	}
	if !m.Active {
		advanced := w.advanceSavedTurn(i, m)
		if advanced && !m.Current {
			// Route handoff releases imported occupancy just as crossing
			// completion does. The native actor now owns its current cell.
			touched := []uint16{m.Position.Cell}
			for _, offset := range []int{0x80, 0xa6} {
				if key := binary.LittleEndian.Uint16(m.Mover[offset:]); key != 0 {
					touched = append(touched, key)
				}
			}
			w.refreshMotionBlocks(i, touched)
			scratch.occupy(w)
			moverBodies[w.game.movers].listClaim(w, scratch, i, m)
		}
		return advanced
	}
	// AI-ORDER-039/MOVE-STEP-040: progress3 publishes actor+54=1 on
	// this executed actor update, independently of reaching the center.
	nativeStride := m.Issue == "" && m.NativeStrideCompatible()
	m.ActorAction = 1
	p := m.Position
	touched := []uint16{p.Cell}
	for _, offset := range []int{0x70, 0x80, 0xa6} {
		if key := binary.LittleEndian.Uint16(m.Mover[offset:]); key != 0 {
			touched = append(touched, key)
		}
	}
	sx, sy := strideStep(int32(p.Cell&255)<<8|int32(p.FineX), int32(p.Cell>>8)<<8|int32(p.FineY),
		int8(m.Mover[0xb0]), int8(m.Mover[0xb1]), binary.LittleEndian.Uint16(m.Mover[0xae:]))
	x, y := uint16(sx), uint16(sy)
	next := p
	next.Cell, next.PackedCell = uint16(y>>8)<<8|uint16(x>>8), uint16(y>>8)<<8|uint16(x>>8)
	next.FineX, next.FineY = uint8(x), uint8(y)
	entered := next // entry caches precede the final fractional snap
	elapsed := binary.LittleEndian.Uint16(m.Mover[0xac:]) + 1
	arrives := elapsed >= binary.LittleEndian.Uint16(m.Mover[0xaa:])
	if arrives {
		next.FineX, next.FineY = 128, 128
	}
	arrives = standingBodies[w.game.standing].arrived(next, arrives)
	if next.Cell != p.Cell {
		if issue := w.motionBoundaryIssue(i, next.Cell); issue != "" {
			m.Active, m.Issue = false, issue
			return true
		}
		// MOVE-STEP-010 hands the old packed cell to the occupancy marker.
		// The qualified native stride instead retains its accepted origin:
		// a negative diagonal can cross its two near-cell boundaries on
		// adjacent ticks, without starting a second stride (DIV-1189).
		if !nativeStride {
			putStrideOrigin(&m.Mover, p.PackedCell)
		}
		if w.moveMotionSlots(i, next.Cell) {
			// SAV-CELLLEAVE-584: successful detach stores the actor's old
			// Position bytes0/1/4/5, not the queried footprint cell.
			putLeaveCache(&m.Mover, p)
		}
		// SAV-CELLFAIL-583: the entry's cell and fraction cache writes
		// occur before its per-cell loop and before the caller's snap.
		putEntryCache(&m.Mover, entered.Cell, entered.FineX, entered.FineY)
		if m.Issue == "" && !nativeStride {
			m.Issue = "original boundary speed callback is not executed"
		}
		if w.savedCellPlanes == nil {
			w.requestFootprintCasts(i, int32(next.Cell&255), int32(next.Cell>>8))
		}
	}
	m.Position = next
	w.setActorCell(i, int32(next.Cell&255), int32(next.Cell>>8))
	putStrideElapsed(&m.Mover, elapsed)
	if arrives {
		m.Active = false
		m.ActorAction = 0 // SAV-CROSSNEXT-585: progress3 center completion
		endStride(&m.Mover)
		if o := w.savedOrder(e.ID); o != nil {
			o.Raw[9] = 0
		}
		if pendingSavedMotionTurn(*m) && MoverHeadOf(m.Mover[:]).Rate == 0 && m.Issue == "" {
			m.Issue = "centered original turn has zero RotationSpeed"
		}
		// A pending turn owns the following body updates before route
		// handoff. Other named gaps still defer the continuation (DIV-952).
		// Arrival consumes the dynamic list independently of the turn leaf.
		if m.Issue != "" || pendingSavedMotionTurn(*m) || !w.beginSavedRouteContinuation(i, m) {
			m.DynamicRoute = nil
		}
	}
	touched = append(touched, next.Cell)
	w.refreshMotionBlocks(i, touched)
	scratch.occupy(w)
	return true
}

// Update only existing block deltas touched by this actor's physical transition.
// The lower six dynamic bits and complete static byte remain source-owned.
// Missing delta records are not invented from translated native terrain.
func (w *World) refreshMotionBlocks(i int, touched []uint16) {
	if w.savedCellPlanes != nil {
		w.refreshPlaneMotionReservations(i, touched)
		return
	}
	e := w.entities[i]
	m := w.motionFor(e.ID)
	for j := range w.savedMotion.Blocks {
		b := &w.savedMotion.Blocks[j]
		x, y := int32(b.Cell&255), int32(b.Cell>>8)
		covered := false
		for _, key := range touched {
			if footprintsOverlap(x, y, 1, int32(key&255), int32(key>>8), e.TokenSize) {
				covered = true
				break
			}
		}
		if !covered {
			continue
		}
		// An existing cell record is the explicit owner of its actor bits.
		c := w.motionCell(b.Cell)
		if c == nil {
			continue
		}
		for layer, mask := range []byte{0x40, 0x80} {
			if layer != e.Domain.layer() {
				continue
			}
			occupied := w.currentMotionSlot(*motionSlot(c, layer))
			for k := range w.savedMotion.Motions {
				o := &w.savedMotion.Motions[k]
				at := indexOfEntity(w.entities, o.Entity)
				if at >= 0 && w.entities[at].Domain.layer() == layer && w.motionReserves(o, x, y) {
					occupied = true
				}
			}
			if occupied {
				b.Dyn |= mask
			} else {
				b.Dyn &^= mask
			}
		}
	}
	if m != nil {
		for _, c := range w.cellRecords {
			if !entityCoversCell(&e, int32(c.Cell&255), int32(c.Cell>>8)) {
				continue
			}
			at := sort.Search(len(w.savedMotion.Blocks), func(k int) bool { return w.savedMotion.Blocks[k].Cell >= c.Cell })
			if at == len(w.savedMotion.Blocks) || w.savedMotion.Blocks[at].Cell != c.Cell {
				m.Issue = "current actor occupancy requires an unrepresented block delta"
			}
		}
	}
}

func (w *World) motionBoundaryIssue(i int, cell uint16) string {
	e := w.entities[i]
	if w.savedCellPlanes != nil {
		if issue := w.planeMotionBoundaryIssue(i, cell); issue != "" {
			return issue
		}
	}
	if !w.terrainOpenFootprint(e, int32(cell&255), int32(cell>>8)) {
		return "crossing requires unsupported blocked terrain attachment"
	}
	issue := ""
	eachFootprintCell(e.TokenSize, int32(cell&255), int32(cell>>8), edgeKeepAll, func(x, y int32) bool {
		if _, ok := w.cellIndex(x, y); !ok || x > 255 || y > 255 {
			issue = "crossing reaches unsupported map boundary"
			return false
		}
		c := w.motionCell(uint16(y)<<8 | uint16(x))
		if c == nil {
			if w.savedCellPlanes == nil {
				issue = "crossing needs unimplemented new cell construction"
				return false
			}
			return true
		}
		slot := motionSlot(c, e.Domain.layer())
		if w.savedCellPlanes == nil && slot.Key != 0 && (!slot.Bound || slot.Entity != e.ID) {
			issue = "crossing requires unsupported failed cell attachment"
			return false
		}
		return true
	})
	if issue != "" {
		return issue
	}
	if !w.occupancyOpenFootprint(newRouteScratch(w), i, int32(cell&255), int32(cell>>8)) {
		return "crossing requires unsupported contested reservation attachment"
	}
	if w.motionActorKey(e.ID) == 0 {
		return "crossing has no source actor key for new cell slots"
	}
	return ""
}

func (w *World) moveMotionSlots(i int, to uint16) bool {
	if w.savedCellPlanes != nil {
		return w.movePlaneMotionSlots(i, to)
	}
	e := w.entities[i]
	actorKey := w.motionActorKey(e.ID)
	layer := e.Domain.layer()
	detached := false
	for k := range w.cellRecords {
		c := &w.cellRecords[k]
		slot := motionSlot(c, layer)
		if slot.Bound && slot.Entity == e.ID && entityCoversCell(&e, int32(c.Cell&255), int32(c.Cell>>8)) {
			*slot = SavedActorSlot{}
			binary.LittleEndian.PutUint32(c.Payload[4+4*int(layer):], 0)
			w.syncCurrentCellActor(c.Cell, layer, *slot)
			detached = true
			// SAV-CELLLEAVE-584: residue and unused tail bytes do not
			// retain an otherwise empty node. Keeping it needs a visible
			// coverage gap until deletion and baseline restoration execute.
			if motionCellDeletionEligible(c.Payload) {
				w.motionFor(e.ID).Issue = "original empty cell deletion and baseline restoration are not executed"
			}
		}
	}
	eachFootprintCell(e.TokenSize, int32(to&255), int32(to>>8), edgeKeepAll, func(cx, cy int32) bool {
		c := w.motionCell(uint16(cy*256 + cx))
		*motionSlot(c, layer) = SavedActorSlot{Key: actorKey, Entity: e.ID, Bound: true}
		binary.LittleEndian.PutUint32(c.Payload[4+4*int(layer):], actorKey)
		w.syncCurrentCellActor(c.Cell, layer, *motionSlot(c, layer))
		return true
	})
	return detached
}

func motionCellDeletionEligible(payload [52]byte) bool {
	if payload[2] != 0 || payload[0x2c] != 0 {
		return false
	}
	for _, offset := range []int{4, 8, 12, 16} {
		if binary.LittleEndian.Uint32(payload[offset:]) != 0 {
			return false
		}
	}
	return true
}

// Source identity or an independently supplied unique typed slot is the only
// admissible new slot key. EntityID is never serialized as an original key.
func (w *World) motionActorKey(id EntityID) uint32 {
	at := indexOfEntity(w.entities, id)
	if at < 0 {
		return 0
	}
	var slots []uint32
	for _, c := range w.cellRecords {
		for _, slot := range [2]SavedActorSlot{c.Ground, c.Air} {
			if slot.Bound && slot.Entity == id {
				slots = append(slots, slot.Key)
			}
		}
	}
	return motionKeyAcross(w.entities[at].SourceBinding.Identity, slots)
}

// motionKeyAcross settles an actor's key from its source identity and the
// keys of the slots bound to it, in cell order; 0 when they disagree.
func motionKeyAcross(key uint32, slots []uint32) uint32 {
	for _, slot := range slots {
		if key != 0 && key != slot {
			return 0
		}
		key = slot
	}
	return key
}
