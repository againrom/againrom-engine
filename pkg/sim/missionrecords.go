package sim

import (
	"fmt"
	"slices"
)

// MissionWords are the words of an actor whose record in a mission file holds
// the value a save of the original has there. Template is the template word of
// the actor's binding.
type MissionWords struct {
	Actor     EntityID
	ManaFloor *uint16 `json:",omitempty"`
	TokenRow  *uint16 `json:",omitempty"`
	Template  *uint32 `json:",omitempty"`
	KindWord  *uint16 `json:",omitempty"`
}

func (w *World) restoreMissionWords(row MissionWords) error {
	i := indexOfEntity(w.entities, row.Actor)
	if i < 0 || w.entities[i].SourceBinding.Class == 0 || row.ManaFloor != nil && w.entities[i].ActorLoad.Source.Class == 0 {
		return fmt.Errorf("sim: actor %d has no words of a record", row.Actor)
	}
	e := &w.entities[i]
	if row.ManaFloor != nil {
		e.ActorLoad.Source.ManaFloor = *row.ManaFloor
	}
	if row.TokenRow != nil {
		e.SourceBinding.TokenRow = *row.TokenRow
	}
	if row.Template != nil {
		e.SourceBinding.DisplayBacking = *row.Template
	}
	if row.KindWord != nil {
		e.KindWord = *row.KindWord
	}
	return nil
}

// restoreItemTable takes from the item table the codes LOAD put into it beside
// codes; none leaves the table.
func (w *World) restoreItemTable(codes []uint16) {
	if len(codes) == 0 {
		return
	}
	held := make(map[uint16]bool, len(codes))
	for _, code := range codes {
		held[code] = true
	}
	w.itemWeights = slices.DeleteFunc(slices.Clone(w.itemWeights), func(row ItemWeight) bool { return !held[row.Code] })
}

// MissionBody is a unit that fell in the mission and whose body still lies in
// it with all his record holds: his stage of decay, and the words the record
// of a body states otherwise.
type MissionBody struct {
	Entity                  EntityID
	Stage                   DecayStage
	ActorState              uint8
	PostX, PostY            int32
	Withdraw, Wimpy         int32
	ScanRange, SeeInvisible uint8
}

// MissionBodies are the bodies of w past their fall. A body an original's save
// brought is none of them: LOAD joins it to the map's unit.
func (w *World) MissionBodies() (out []MissionBody) {
	loaded := make(map[EntityID]bool, len(w.originalDead))
	for i := range w.originalDead {
		loaded[w.originalDead[i].ID] = true
	}
	for i := range w.entities {
		e := &w.entities[i]
		if e.Alive() || e.Decay < DecayBones || e.Decay > decayLast || loaded[e.ID] {
			continue
		}
		out = append(out, MissionBody{Entity: e.ID, Stage: e.Decay, ActorState: e.ActorState, PostX: e.PostX, PostY: e.PostY,
			Withdraw: e.Withdraw, Wimpy: e.Wimpy, ScanRange: e.ScanRange, SeeInvisible: e.SeeInvisible})
	}
	return out
}

// RestoreMissionBodies gives the actors LOAD read from the full records of
// bodies the state of rows. LOAD holds each at the end of his fall.
func (w *World) RestoreMissionBodies(rows []MissionBody) error {
	next, named := slices.Clone(w.entities), make(map[EntityID]bool, len(rows))
	for _, row := range rows {
		if named[row.Entity] {
			return fmt.Errorf("sim: two rows of body %d", row.Entity)
		}
		named[row.Entity] = true
		i := indexOfEntity(next, row.Entity)
		if i < 0 || next[i].Alive() || row.Stage < DecayBones || row.Stage > decayLast {
			return fmt.Errorf("sim: actor %d is no body of the mission", row.Entity)
		}
		e := &next[i]
		e.Decay, e.Dwell, e.CorpseDecayed, e.SuppressCorpseLoot = row.Stage, 0, true, true
		e.Stride, e.Transit, e.TransitTotal = NativeStride{}, 0, 0
		e.ActorState, e.PostX, e.PostY = row.ActorState, row.PostX, row.PostY
		e.Withdraw, e.Wimpy, e.ScanRange, e.SeeInvisible = row.Withdraw, row.Wimpy, row.ScanRange, row.SeeInvisible
	}
	w.entities = next
	return nil
}

// BodyClaim is the claim the walk of a body left (walkClaim): LOAD takes up the
// movement of the living alone.
type BodyClaim struct {
	Entity EntityID
	Claim  walkClaim
}

// BodyClaims are the claims of the bodies of w, at any stage.
func (w *World) BodyClaims() (out []BodyClaim) {
	for i := range w.entities {
		e := &w.entities[i]
		if c := w.walkClaimOf(e.ID); c != (walkClaim{}) && !e.Alive() && !e.HealthOnly() {
			out = append(out, BodyClaim{Entity: e.ID, Claim: c})
		}
	}
	return out
}

func (w *World) restoreBodyClaim(row BodyClaim) error {
	i := indexOfEntity(w.entities, row.Entity)
	if i < 0 || w.entities[i].Alive() || w.entities[i].HealthOnly() {
		return fmt.Errorf("sim: the claim of %d is of no body", row.Entity)
	}
	w.setWalkClaim(row.Entity, row.Claim)
	return nil
}

// MissionMark is what the last spells left on an actor: the mark the map still
// draws, its ticks and its spell, and the book spell he last admitted. A
// record has no mark, and LOAD does not take the book spell from it.
type MissionMark struct {
	Entity   EntityID
	Ticks    uint16 `json:",omitempty"`
	Spell    uint8  `json:",omitempty"`
	Admitted uint16 `json:",omitempty"`
}

// MissionMarks are the marks of w's actors.
func (w *World) MissionMarks() (out []MissionMark) {
	for i := range w.entities {
		e := &w.entities[i]
		if e.SpellFX != 0 || e.AdmittedBookSpell != 0 {
			out = append(out, MissionMark{Entity: e.ID, Ticks: e.SpellFX, Spell: e.SpellFXSpell, Admitted: e.AdmittedBookSpell})
		}
	}
	return out
}

func (w *World) restoreMissionMark(row MissionMark) error {
	i := indexOfEntity(w.entities, row.Entity)
	if i < 0 || !w.admitsSpellID(int(row.Admitted)) {
		return fmt.Errorf("sim: the mark of actor %d does not fit", row.Entity)
	}
	e := &w.entities[i]
	e.SpellFX, e.SpellFXSpell, e.AdmittedBookSpell = row.Ticks, row.Spell, row.Admitted
	return nil
}

// planeBorder is the byte of both planes at the rim of the map, which LOAD
// builds with the map.
const planeBorder = 0x1f

// LoosePlanes are the block bytes of w that a LOAD of the blocks file does not
// give: file has others, or a layer is taken where no unit stands, which LOAD
// frees. The blocks end before the last rows of a map of full height: a unit
// there has no block.
func (w *World) LoosePlanes(file []SavedActorBlock) (out []SavedActorBlock) {
	p := w.savedCellPlanes
	if p == nil {
		return nil
	}
	held := make(map[uint16]SavedActorBlock, len(file))
	for _, b := range file {
		held[b.Cell] = b
	}
	units := tickRouteScratch(w)
	defer releaseRouteScratch(units)
	for key := range p.Dynamic {
		b := SavedActorBlock{Cell: uint16(key), Dyn: p.Dynamic[key], Static: p.Static[key]}
		if key < planeBlockFirst || key > planeBlockLast {
			if (b.Dyn > 15 || b.Static > 15) && (b.Dyn != planeBorder || b.Static != planeBorder) {
				out = append(out, b)
			}
			continue
		}
		was, stated := held[b.Cell]
		if stated && was != b || !stated && b.Dyn > 15 || w.looselyTaken(units, b) {
			out = append(out, b)
		}
	}
	return out
}

func (w *World) looselyTaken(units *routeScratch, b SavedActorBlock) bool {
	i, inside := w.cellIndex(int32(b.Cell&255), int32(b.Cell>>8))
	if !inside {
		return false
	}
	for _, d := range []Domain{DomainGround, DomainAir} {
		if layer := d.layer(); b.Dyn&(0x40<<layer) != 0 && units.at(layer, i) == 0 {
			return true
		}
	}
	return false
}

// restoreLoosePlanes puts rows into the block planes; a World without planes
// takes none.
func (w *World) restoreLoosePlanes(rows []SavedActorBlock) error {
	if w.savedCellPlanes == nil || len(rows) == 0 {
		return nil
	}
	next, planes := *w, *w.savedCellPlanes
	next.savedCellPlanes, next.grid, next.savedMotion = &planes, slices.Clone(w.grid), cloneActorMotions(w.savedMotion)
	for _, b := range rows {
		planes.Static[b.Cell], planes.Dynamic[b.Cell] = b.Static, b.Dyn
		next.syncNativeSavedPlaneCell(b.Cell)
	}
	next.refreshSavedPlaneBlocks()
	if err := next.savedCellPlaneStateFault(); err != nil {
		return err
	}
	*w = next
	return nil
}
