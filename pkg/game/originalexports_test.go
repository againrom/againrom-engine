package game

import (
	"errors"
	"fmt"
	"maps"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// exportOriginalMissionSession writes a world's hundred live trigger-result
// registers and its two carried raw session spans into a decoded original
// save's own world half, at the offsets SAV-SESS-031 gives them
// (docs/story/1101_1200/1130/story.md). It is the native-writer half of this story: the
// counterpart read is SessionState, and the counterpart mutation seam is
// applyOriginalSession (originalsave.go).
//
// IT NEVER TOUCHES THE BETWEEN-MISSION FORM. A city save has no world half at
// all (SAV-SESS-031), so f.World == nil there refuses rather than
// silently doing nothing — a caller that reaches this function for a town
// save has already mismatched a save to a save kind.
func exportOriginalMissionSession(f *sav.File, w *sim.World) error {
	if f == nil || f.World == nil {
		return fmt.Errorf("original mission session export: this save has no world session")
	}
	if w == nil {
		return fmt.Errorf("original mission session export: nil world")
	}
	regs := w.ScriptRegisters()
	for i, v := range regs {
		if err := f.SetTriggerResult(i, v); err != nil {
			return err
		}
	}
	if err := f.SetRawHead(w.RawSessionHead()); err != nil {
		return err
	}
	return f.SetRawMid(w.RawSessionMid())
}

// exportOriginalCellRecords writes a world's complete live cell-record table
// back into a decoded original save's own world half — the counterpart write
// to applyOriginalCellRecords, applyOriginalCellTails and applyOriginalStructures
// together, the same building-block role exportOriginalMissionSession plays
// for the session block (docs/story/1101_1200/1130/story.md). It targets the SAME open
// *sav.File the mission was resumed from, row for row: SAV-CELLLOAD-109
// neither adds nor removes records on LOAD, so this build's own record count
// and archive order already equal the file's, and each row keeps its own
// saved key rather than one re-derived from any live map order.
//
// BaselineCost/BaselineStatic and the Building link come from
// SavedStructureCell; the Building key itself is not carried there as a raw
// dword, so it is re-derived from the matching SavedStructure's own
// SourceKey. The trigger tail comes from CellTails. Ground, Air, Sack and
// SpellEffects come from SavedCellRecord and are written back as their own
// carried raw key, never reconstructed from Bound/Entity: this field has no
// rebuild rule (savedcellrecord.go doc comment), so the raw key already IS
// the byte-fidelity path, the same choice rawSessionHead/rawSessionMid made.
//
// A row whose key this build's own carriers no longer hold (a class of
// gameplay-driven removal none of the three overlay's own import functions
// perform, so unreached today) writes its zero baseline/residue/key values
// rather than refusing outright, on exportOriginalMissionSession's own
// preference for an explicit partial answer over an aborted export.
//
// IT NEVER TOUCHES THE BETWEEN-MISSION FORM, on exportOriginalMissionSession's
// own rule: a city save has no world half, so f.World == nil there refuses.
func exportOriginalCellRecords(f *sav.File, w *sim.World) error {
	if f == nil || f.World == nil {
		return fmt.Errorf("original cell records export: this save has no world session")
	}
	if w == nil {
		return fmt.Errorf("original cell records export: nil world")
	}
	existing, present, err := f.Cells()
	if err != nil {
		return err
	}
	if !present {
		return fmt.Errorf("original cell records export: this save has no world session")
	}
	structures, structCells, _ := w.SavedStructures()
	sourceKey := make(map[sim.StructureID]uint32, len(structures))
	for _, s := range structures {
		sourceKey[s.ID] = s.SourceKey
	}
	cellByKey := make(map[uint16]sim.SavedStructureCell, len(structCells))
	for _, c := range structCells {
		cellByKey[c.Cell] = c
	}
	tails := w.CellTails()
	tailByKey := make(map[uint16][6]byte, len(tails))
	for _, t := range tails {
		tailByKey[uint16(uint8(t.Y))<<8|uint16(uint8(t.X))] = t.Bytes
	}
	records := w.SavedCellRecords()
	recByKey := make(map[uint16]sim.SavedCellRecord, len(records))
	for _, rec := range records {
		recByKey[rec.Cell] = rec
	}
	for i, old := range existing {
		c := sav.Cell{Key: old.Key}
		if sc, ok := cellByKey[old.Key]; ok {
			c.BaselineCost, c.BaselineStatic = sc.BaselineCost, sc.BaselineStatic
			if sc.HasStructure {
				c.Building = sourceKey[sc.ID]
			}
		}
		if rec, ok := recByKey[old.Key]; ok {
			c.LayerCount, c.Residue0, c.Residue1 = rec.LayerCount, rec.Residue0, rec.Residue1
			c.Ground, c.Air, c.Sack, c.SpellEffects = rec.Ground.Key, rec.Air.Key, rec.Sack, rec.SpellEffects
		}
		if tail, ok := tailByKey[old.Key]; ok {
			c.Trigger = tail
		}
		if err := f.SetCell(i, c); err != nil {
			return err
		}
	}
	return nil
}

// exportOriginalDiaries writes a world's carried Diary list back into a
// decoded original save, the counterpart of the LOAD that carried it. It
// patches each existing Diary record matched by owner: the walked Player's
// inline Diary, and for an actor the Diary of the record whose archive index
// the entity's source binding, or a departed owner's retained source, names. A
// party member of an Againrom SAV has no binding on the World, so indices gives
// the record LOAD built it from.
// Any Player's Human or Humanoid may own one. It has no production caller and
// refuses a save with no world half.
func exportOriginalDiaries(f *sav.File, w *sim.World, indices map[sim.EntityID]archiveIndex) error {
	if w == nil {
		return fmt.Errorf("original diaries export: nil world")
	}
	archiveIndexByEntity := maps.Clone(indices)
	if archiveIndexByEntity == nil {
		archiveIndexByEntity = make(map[sim.EntityID]archiveIndex, len(w.Entities()))
	}
	for _, d := range w.OriginalDeadActors() {
		if d.Source.ArchiveIndex != 0 {
			archiveIndexByEntity[d.ID] = d.Source.ArchiveIndex
		}
	}
	for _, e := range w.Entities() {
		if e.SourceBinding.ArchiveIndex != 0 {
			archiveIndexByEntity[e.ID] = e.SourceBinding.ArchiveIndex
		}
	}
	return exportDiaries(f, w.SavedDiaries(), archiveIndexByEntity)
}

// loadedArchiveIndices is the archive index of the record LOAD built each actor
// of ms from.
func loadedArchiveIndices(ms *Mission) map[sim.EntityID]archiveIndex {
	out := map[sim.EntityID]archiveIndex{}
	if ms.actorRegistry != nil {
		for _, b := range ms.actorRegistry.actors {
			out[b.ID] = b.Source.ArchiveIndex
		}
	}
	return out
}

func exportDiaries(f *sav.File, diaries []sim.SavedDiary, archiveIndexByEntity map[sim.EntityID]archiveIndex) error {
	if f == nil || f.World == nil {
		return fmt.Errorf("original diaries export: this save has no world session")
	}
	_, playerRec, err := f.PartyWalk()
	if playerRec == nil {
		if err != nil {
			return fmt.Errorf("original diaries export: %w", err)
		}
		return fmt.Errorf("original diaries export: this save has no player record")
	}
	owners, err := f.DiaryOwners()
	if err != nil {
		return fmt.Errorf("original diaries export: %w", err)
	}
	actorDiaries := map[archiveIndex]*sav.Record{}
	for _, o := range owners {
		if o.Actor && o.Diary != nil {
			actorDiaries[o.ArchiveIndex] = o.Diary
		}
	}
	for _, d := range diaries {
		var rec *sav.Record
		if d.Owner.PlayerID != 0 {
			continue // This export patches the walked Player and actors only.
		}
		if d.Owner.Player {
			refs := playerRec.Refs["Diary"]
			if len(refs) == 0 {
				return fmt.Errorf("original diaries export: player record has no diary to patch")
			}
			rec = refs[0]
		} else {
			archiveIndex, ok := archiveIndexByEntity[d.Owner.Actor]
			if !ok {
				return fmt.Errorf("original diaries export: actor %d has no archive index to resolve", d.Owner.Actor)
			}
			if rec = actorDiaries[archiveIndex]; rec == nil {
				return fmt.Errorf("original diaries export: actor %d (archive index %d) has no diary record to patch", d.Owner.Actor, archiveIndex)
			}
		}
		if err := f.SetDiary(rec, sav.Diary{Length: d.Length, Entries: savedDiaryEntriesToSav(d.Entries), Self: rec.Value["D2C"]}); err != nil {
			return fmt.Errorf("original diaries export: %w", err)
		}
	}
	return nil
}

// liveGroundContainerTail resolves one file Sack's own container tail
// through the SavedObjectContainer ledger importSavedSackObjects already
// populates (savsackobjects.go) — the single live carrier of a
// ground Sack's own +0x1c/+0x20 pair on, joined here by the archive Identity
// both sides key on, exactly like the file-vs-live corpus audit
// (originalgroundcontainers1136_corpus_test.go).
//
// present is false when importSavedSackObjects declined to adopt this file
// Sack at all (ambiguous cell, non-unique identity, no matching empty native
// Sack, and so on: savsackobjects.go's own coverage reasons) — a real,
// pre-existing outcome this function does not treat as an error or paper
// over with an invented value.
func liveGroundContainerTail(registry *sim.SavedObjects, identity uint32) (sav.GroundContainerTail, bool) {
	if registry == nil {
		return sav.GroundContainerTail{}, false
	}
	for _, s := range registry.Sacks {
		if s.Token.Identity != identity {
			continue
		}
		container, ok := savedSackContainer(registry, s.ID)
		if !ok {
			return sav.GroundContainerTail{}, false
		}
		return sav.GroundContainerTail{Identity: identity, InsertIndex: container.InsertIndex, Accumulator: container.Accumulator}, true
	}
	return sav.GroundContainerTail{}, false
}

// exportOriginalGroundContainers writes a world's live ground-container
// tails back into a decoded original save's own world half.
//
// It reads the file's own current Sack list first and rewrites only the two
// tail dwords each already has a recorded offset for (sav.SetGroundContainerTails),
// on exportOriginalCellRecords' own contract: no Sack, Item or Effect record
// is added, removed or relocated. A Sack importSavedSackObjects declined to
// adopt has no live tail to re-derive, so export refuses rather than fall
// back to the file's own stale copy. The corpus census finds zero
// such Sacks over the full preserved corpus, EN and RU.
//
// NO PRODUCTION CALLER INVOKES THIS. This project has no production mission
// SAVE path yet (owner rule); it is an unshipped round-trip building block,
// checked only by the corpus audit
// (originalgroundcontainers1136_corpus_test.go).
//
// IT NEVER TOUCHES THE BETWEEN-MISSION FORM, on exportOriginalCellRecords'
// own rule: a city save has no world half, so f.World == nil there refuses.
func exportOriginalGroundContainers(f *sav.File, w *sim.World) error {
	if f == nil || f.World == nil {
		return fmt.Errorf("original ground containers export: this save has no world session")
	}
	if w == nil {
		return fmt.Errorf("original ground containers export: nil world")
	}
	source, present, err := f.GroundSacks()
	if err != nil {
		return err
	}
	if !present {
		return fmt.Errorf("original ground containers export: this save has no world session")
	}
	registry := w.SavedObjects()
	tails := make([]sav.GroundContainerTail, len(source))
	for i, sack := range source {
		tail, ok := liveGroundContainerTail(registry, sack.Identity)
		if !ok {
			return fmt.Errorf("original ground containers export: Sack %#x has no live container", sack.Identity)
		}
		tails[i] = tail
	}
	return f.SetGroundContainerTails(tails)
}

// exportOriginalMoverRoutes writes a world's carried mover block and both
// saved route lists back into a decoded original save's own actors — the
// mover/route counterpart to exportOriginalSpellEffects and
// exportOriginalCellRecords, the same building-block role for this table.
// It targets the SAME open *sav.File the mission was resumed from, joining
// each SavedActorMotion to its own archive record by
// Entity.SourceBinding.ArchiveIndex — never position, which every tick can
// move, and SourceBinding carries no MapUnitID at all. sourceBindingsFault
// (pkg/sim/sourcebinding.go) is the invariant that keeps ArchiveIndex unique
// across every bound entity, which is what makes it a safe map key here. The
// function refuses rather than silently reshaping a route whose element
// count no longer matches the file's own declared count
// (sav.SetActorMoverRoute).
//
// IT NEVER TOUCHES THE BETWEEN-MISSION FORM: a city save has no world half,
// so f.World == nil there refuses, on exportOriginalCellRecords' own rule.
//
// This is a round-trip building block, not a production SAVE entry point:
// this project ships no original-format SAVE command, the same standing gap
// exportOriginalSpellEffects and exportOriginalCellRecords already carry
// (docs/story/1101_1200/1130/story.md, docs/story/1101_1200/1132/story.md).
//
// Every motion is attempted (F-5): one actor's binding or route-length
// failure must not leave every actor after it in file iteration order
// unexamined and unpatched, silently keeping their file bytes stale rather
// than reporting them too. The caller sees every failing record from one
// call, not one per retry.
func exportOriginalMoverRoutes(f *sav.File, w *sim.World) error {
	if f == nil || f.World == nil {
		return fmt.Errorf("original mover/route export: this save has no world session")
	}
	if w == nil {
		return fmt.Errorf("original mover/route export: nil world")
	}
	motions, _, _, present := w.SavedActorMotions()
	if !present {
		return fmt.Errorf("original mover/route export: this world carries no saved motion state")
	}
	byEntity := make(map[sim.EntityID]archiveIndex, len(w.Entities()))
	for _, e := range w.Entities() {
		if e.SourceBinding.Class != 0 {
			byEntity[e.ID] = e.SourceBinding.ArchiveIndex
		}
	}
	var errs []error
	for _, m := range motions {
		archiveIndex, ok := byEntity[m.Entity]
		if !ok {
			errs = append(errs, fmt.Errorf("original mover/route export: actor %d has no archive binding", m.Entity))
			continue
		}
		if err := f.SetActorMoverRoute(archiveIndex, m.Mover, m.StaticRoute, m.DynamicRoute); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func savedProjectileToSav(p sim.SavedProjectile) sav.Projectile {
	return sav.Projectile{
		ID: p.ID, X: p.X, Y: p.Y, Z: p.Z, Picture: p.Picture, Dir: p.Dir, Phase: p.Phase,
		LastAction: p.LastAction, Action: p.Action, ActionDir: p.ActionDir, ActionTarget: p.ActionTarget,
		ActionX: p.ActionX, ActionY: p.ActionY, ActionZ: p.ActionZ, ActionPhase: p.ActionPhase,
		ActionSegments: p.ActionSegments, ActionSpell: p.ActionSpell,
	}
}

// exportOriginalProjectiles writes a world's carried Projectiles store back
// into a decoded original save's own world half — the counterpart write to
// applyOriginalProjectiles, exportOriginalCellRecords' own building-block
// role for a different section of the same state store. Unlike
// exportOriginalCellRecords it does not iterate the file's own existing rows
// first: the Projectiles subtree carries its own id set rather than a fixed
// per-cell table, so the carried store's own FreeIndex/IDs/Items REPLACE the
// file's Projectiles subtree outright, on sav.SetProjectiles' own contract
// (always the complete canonical shape, SAV-PROJSTORE-428).
//
// NO PRODUCTION CALLER INVOKES THIS. This project has no production mission
// SAVE path yet (owner rule); it is an unshipped round-trip building block,
// checked only by the corpus audit
// (originalprojectiles1133_corpus_test.go).
//
// IT NEVER TOUCHES THE BETWEEN-MISSION FORM, on exportOriginalCellRecords'
// own rule: a city save has no world half, so f.World == nil there refuses.
func exportOriginalProjectiles(f *sav.File, w *sim.World) error {
	if f == nil || f.World == nil {
		return fmt.Errorf("original projectiles export: this save has no world session")
	}
	if w == nil {
		return fmt.Errorf("original projectiles export: nil world")
	}
	saved := w.SavedProjectiles()
	store := sav.ProjectileStore{FreeIndex: saved.FreeIndex, IDs: append([]uint16(nil), saved.IDs...)}
	store.Items = make([]sav.Projectile, len(saved.Items))
	for i, p := range saved.Items {
		store.Items[i] = savedProjectileToSav(p)
	}
	return f.SetProjectiles(store)
}

// This historical fixed-shape helper is retained for round-trip callers.
// Ordinary SAVE uses the current Document producer, including graph retirement.
func exportOriginalSpellEffects(f *sav.File, w *sim.World) error {
	if f == nil || f.World == nil {
		return fmt.Errorf("original spell effects export: this save has no world session")
	}
	if w == nil {
		return fmt.Errorf("original spell effects export: nil world")
	}
	_, present, err := f.SpellEffects()
	if err != nil {
		return err
	}
	if !present {
		return fmt.Errorf("original spell effects export: this save has no world session")
	}
	conv := newSavedSpellEffectConverter()
	saved := w.SavedSpellEffects()
	out := make([]sav.SpellEffect, len(saved))
	for i, s := range saved {
		out[i] = conv.toSav(s)
	}
	return f.SetSpellEffects(out)
}

// savedSpellEffectConverter is spellEffectConverter reversed, for
// exportOriginalSpellEffects. sav.SetSpellEffects itself only reads Class and
// each record's own scalar/presence fields (spelleffect.go), never the value
// struct's own Off, so leaving Off zero here is not a loss.
type savedSpellEffectConverter struct {
	effects map[*sim.SavedEffect]*sav.Effect
	nested  map[*sim.SavedSpellEffect]*sav.SpellEffect
}

func newSavedSpellEffectConverter() *savedSpellEffectConverter {
	return &savedSpellEffectConverter{
		effects: map[*sim.SavedEffect]*sav.Effect{},
		nested:  map[*sim.SavedSpellEffect]*sav.SpellEffect{},
	}
}

func (c *savedSpellEffectConverter) toSav(s sim.SavedSpellEffect) sav.SpellEffect {
	return sav.SpellEffect{
		Class: s.Class, SE40: s.SE40, SE41: s.SE41,
		PE48: c.effect(s.PE48), PE44: s.PE44,
		AE48: s.AE48, AE4C: s.AE4C, AE44: c.effect(s.AE44),
		ST44: c.nestedPtr(s.ST44), ST48: c.nestedPtr(s.ST48), ST4C: s.ST4C,
	}
}

func (c *savedSpellEffectConverter) effect(s *sim.SavedEffect) *sav.Effect {
	if s == nil {
		return nil
	}
	if out, ok := c.effects[s]; ok {
		return out
	}
	out := &sav.Effect{Class: s.Class, E3C: s.E3C, E3D: s.E3D, E40: s.E40, E0C: s.E0C,
		DirectDamage: s.DirectDamage}
	c.effects[s] = out
	return out
}

func (c *savedSpellEffectConverter) nestedPtr(s *sim.SavedSpellEffect) *sav.SpellEffect {
	if s == nil {
		return nil
	}
	if out, ok := c.nested[s]; ok {
		return out
	}
	out := &sav.SpellEffect{}
	c.nested[s] = out
	*out = c.toSav(*s)
	return out
}
