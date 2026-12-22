package game

import (
	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"fmt"
	"image"
	"slices"
)

// SnapshotSpellBolt is the wire form of a cast object an earlier build kept
// outside the World. Every object in flight is now a World record that SAVE
// writes as a Prj section, so nothing writes this form; an old envelope's rows
// are read and dropped. SnapshotHealBurst is the frontend's current shower.
type SnapshotSpellBolt struct {
	From, To         image.Point
	Picture          int
	Owner            uint32
	Age, Life, Delay int
	Seed             uint32
	Tag              int
	Facing           uint8
	Centered         bool
	// Launch is the start offset from From's centre (castOffset). An
	// envelope written before it existed restores zero: the object then
	// starts at its caster's cell centre for the rest of its short life.
	Launch image.Point
}
type SnapshotHealBurst struct {
	At          image.Point
	Picture     int
	Owner, Seed uint32
	Tile        int
	Drain       bool
	Age         int
}
type SnapshotTargetMark struct {
	Entity  sim.EntityID
	Element uint32
	Seed    uint32
}
type SnapshotCastRun struct {
	Entity            sim.EntityID
	Left, Span, Swing int
	Phase             sim.AttackPhase
	// Spell is the spell the run's hook sounds; a row without it is silent.
	Spell uint16 `json:",omitempty"`
}
type SnapshotVisualIdentity struct{ Entity, Label sim.EntityID }

// Native IDs supply the initial seed vocabulary. Once LOAD changes local IDs,
// these labels and their allocator remain independent of that address space.
// SAVE previews the same assignments without changing presentation state.
func (mw *mapWorld) currentVisualIdentities() ([]SnapshotVisualIdentity, sim.EntityID) {
	if mw.world == nil {
		return nil, mw.visualNext
	}
	var out []SnapshotVisualIdentity
	next := mw.visualNext
	localNext, _ := mw.world.NextEntityID()
	if mw.visualIDs == nil {
		next = localNext
	}
	for _, e := range mw.world.Entities() {
		label := e.ID
		if mw.visualIDs != nil {
			var ok bool
			label, ok = mw.visualIDs[e.ID]
			if !ok {
				label = next + e.ID - mw.visualLocalNext
			}
		}
		out = append(out, SnapshotVisualIdentity{e.ID, label})
	}
	if mw.visualIDs != nil {
		next += localNext - mw.visualLocalNext
	}
	return out, next
}
func (mw *mapWorld) restoreVisualIdentities(rows []SnapshotVisualIdentity, next sim.EntityID) {
	mw.visualIDs = nil
	mw.visualNext = next
	mw.visualLocalNext = 0
	if mw.world != nil {
		mw.visualLocalNext, _ = mw.world.NextEntityID()
	}
	if rows != nil {
		mw.visualIDs = map[sim.EntityID]sim.EntityID{}
		for _, v := range rows {
			mw.visualIDs[v.Entity] = v.Label
		}
	}
}
func (mw *mapWorld) visualActorLabel(id sim.EntityID) sim.EntityID {
	if mw.visualIDs == nil {
		return id
	}
	rows, next := mw.currentVisualIdentities()
	mw.restoreVisualIdentities(rows, next)
	if label, ok := mw.visualIDs[id]; ok {
		return label
	}
	return id
}
func (mw *mapWorld) visualCastSeed(caster, target sim.EntityID, spell int, atCell bool) uint32 {
	if mw.visualIDs == nil {
		return castSeed(caster, target, spell)
	}
	rows, next := mw.currentVisualIdentities()
	mw.restoreVisualIdentities(rows, next)
	if label, ok := mw.visualIDs[caster]; ok {
		caster = label
	}
	if !atCell {
		if label, ok := mw.visualIDs[target]; ok {
			target = label
		}
	}
	return castSeed(caster, target, spell)
}

type presentationSeedRule uint8

const (
	seedLive presentationSeedRule = iota
	seedScript
	seedTargetMark // caster 0 is literal
	seedRestored   // SAV-1202
)

type presentationIdentity struct {
	rule           presentationSeedRule
	caster, target sim.EntityID
	spell          int
	atCell         bool
	from, to       image.Point
	index          int
	record         uint16
}

func liveCastIdentity(ev sim.CastEvent) presentationIdentity {
	return presentationIdentity{rule: seedLive, caster: ev.Caster, target: ev.Target, spell: int(ev.Spell), atCell: ev.AtCell}
}

// presentationSeed is the one figure-seed resolver.
func (mw *mapWorld) presentationSeed(id presentationIdentity) uint32 {
	switch id.rule {
	case seedScript:
		return uint32(id.from.X|id.from.Y<<8) ^ uint32(id.to.X|id.to.Y<<8)<<16 ^ uint32(id.index+1)
	case seedTargetMark:
		return castSeed(0, mw.visualActorLabel(id.target), id.spell)
	case seedRestored:
		return restoredDefaultSeed(id.record)
	}
	return mw.visualCastSeed(id.caster, id.target, id.spell, id.atCell)
}

func restoredDefaultSeed(record uint16) uint32 { return uint32(record) + 1 }

func validateCastRuns(runs []SnapshotCastRun) error {
	seen := map[sim.EntityID]bool{}
	for _, r := range runs {
		if seen[r.Entity] || r.Left < 1 || r.Span < r.Left || r.Swing < -1 || r.Phase > sim.AttackBoundaryTwo {
			return fmt.Errorf("invalid current cast animation")
		}
		seen[r.Entity] = true
	}
	return nil
}
func (mw *mapWorld) restoreCastRuns(runs []SnapshotCastRun) {
	mw.castRun = map[sim.EntityID]castRun{}
	for _, r := range runs {
		if r.Swing >= r.Span {
			continue
		}
		mw.castRun[r.Entity] = mw.placeCastRun(r.Entity, castRun{span: r.Span, spell: r.Spell})
		mw.swing[r.Entity] = r.Swing
		mw.phase[r.Entity] = r.Phase
	}
}
func validateSpellBolts(bolts []SnapshotSpellBolt) error {
	if len(bolts) > 65536 {
		return fmt.Errorf("current visual population exceeds bound")
	}
	for _, b := range bolts {
		if b.Age < 0 || b.Life <= 0 || b.Age >= b.Life || b.Delay < 0 || b.Picture < 0 {
			return fmt.Errorf("invalid current spell visual lifetime")
		}
	}
	return nil
}
func validateHealBursts(heals []SnapshotHealBurst) error {
	if len(heals) > 65536 {
		return fmt.Errorf("current visual population exceeds bound")
	}
	for _, b := range heals {
		if b.Age < 0 || b.Age >= healBurstLife || b.Picture < 0 || b.Tile < 1 {
			return fmt.Errorf("invalid current heal visual lifetime")
		}
	}
	return nil
}
func validateVisualIdentities(rows []SnapshotVisualIdentity) error {
	ids, labels := map[sim.EntityID]bool{}, map[sim.EntityID]bool{}
	for _, v := range rows {
		if ids[v.Entity] || labels[v.Label] {
			return fmt.Errorf("repeated current visual identity")
		}
		ids[v.Entity], labels[v.Label] = true, true
	}
	return nil
}
func (mw *mapWorld) restoreHealBursts(heals []SnapshotHealBurst) {
	mw.healBursts = nil
	for _, b := range heals {
		mw.healBursts = append(mw.healBursts, healBurst{b.At, b.Picture, b.Owner, b.Seed, b.Tile, b.Drain, b.Age, 0})
	}
}

func validateTargetMarks(rows []SnapshotTargetMark) error {
	if len(rows) > 65536 {
		return fmt.Errorf("current target mark population exceeds bound")
	}
	seen := map[[2]uint32]bool{}
	for _, r := range rows {
		kind, count := r.Element>>16, uint16(r.Element)
		key := [2]uint32{uint32(r.Entity), kind}
		// A shower mark is one per kind and lives 32 rebuilds; a driver's
		// held element may repeat and counts down from 0xffff.
		shower, held := false, false
		for _, g := range base.Games() {
			game := data.SpellPresentationNamed(g.Edition().Spells).Game
			switch rules.PictureCapabilityOf(game, int32(kind)).Mark {
			case rules.TargetMarkNone:
			case rules.TargetMarkHeld:
				held = true
			default:
				shower = true
			}
		}
		if count == 0 || !held && (!shower || count > healBurstLife || seen[key]) {
			return fmt.Errorf("invalid current target mark")
		}
		seen[key] = true
	}
	return nil
}

func (mw *mapWorld) restoreTargetMarks(rows []SnapshotTargetMark) {
	mw.markElements = slices.DeleteFunc(mw.markElements, func(el markElement) bool { return el.Transient || el.Driver })
	mw.fadingMarks = nil
	for _, r := range rows {
		e, ok := mw.entity(r.Entity)
		if !ok || e.OffMap {
			continue
		}
		kind := int(r.Element >> 16)
		driver := rules.PictureCapabilityOf(mw.world.SpellGame(), int32(kind)).Mark == rules.TargetMarkHeld
		mw.markElements = append(mw.markElements, markElement{Entity: r.Entity, Kind: kind, Picture: kind,
			Count: uint16(r.Element), Transient: !driver, Driver: driver, Seed: r.Seed, Identity: targetMarkIdentity(e)})
	}
}
