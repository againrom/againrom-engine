package sim

import (
	"encoding/binary"
	"fmt"
	"slices"
	"sort"

	"againrom/pkg/rules"
	"againrom/pkg/savedclass"
)

// SavedWorldEffects binds only proved consumers of the carried SAV records.
// Nil is the legacy native boundary: loading an old carrier never starts a
// timer from a historical Document. IDs are stable import ordinals, not Token
// addresses or native EntityIDs. A retired area has Root == -1.
type SavedWorldEffects struct {
	Areas       []SavedAreaDriver
	Projectiles []SavedProjectileDriver
	Tokens      []SavedObjectToken `json:",omitempty"`
}

type SavedAreaDriver struct {
	ID       uint32
	Root     int32
	Identity uint32
	Key      uint16
	Layer    uint8
	Mode     uint8
	Spell    uint16
	Cells    []uint16
}

type SavedProjectileDriver struct {
	ID             uint16
	Phases         uint16
	Target         EntityID
	HasTarget      bool
	Retired        bool
	TargetDetached bool // native removal policy; source actiontarget remains carried
	// TargetStructure marks Target as a StructureID: a shot at a structure
	// homes on it like a unit (SAV-1197).
	TargetStructure bool
	Owner           uint32 // draw-only: the caster's owner slot; no SAV field carries it
}

func cloneSavedWorldEffects(src *SavedWorldEffects) *SavedWorldEffects {
	if src == nil {
		return nil
	}
	out := *src
	out.Areas = slices.Clone(src.Areas)
	for i := range out.Areas {
		out.Areas[i].Cells = slices.Clone(out.Areas[i].Cells)
	}
	out.Projectiles = slices.Clone(src.Projectiles)
	out.Tokens = slices.Clone(src.Tokens)
	return &out
}

func (w *World) SavedWorldEffectDrivers() *SavedWorldEffects {
	return cloneSavedWorldEffects(w.savedWorldEffects)
}

// ImportOriginalWorldEffectDrivers arms existing saved values, without using
// a fresh-cast constructor or applying their payload at LOAD.
func (w *World) ImportOriginalWorldEffectDrivers(src *SavedWorldEffects) error {
	next := *w
	next.savedWorldEffects = cloneSavedWorldEffects(src)
	next.constructEffectDriver()
	if err := next.savedWorldEffectsFault(); err != nil {
		return err
	}
	w.savedWorldEffects = next.savedWorldEffects
	return nil
}

func (w *World) savedWorldEffectsFault() error {
	s := w.savedWorldEffects
	if s == nil {
		return nil
	}
	fail := func() error { return fmt.Errorf("sim: invalid retained world-effect continuation") }
	if len(s.Areas) > 0x7fff || len(s.Projectiles) > 0xffff || len(s.Tokens) > 65534 {
		return fail()
	}
	roots := map[int32]bool{}
	identities := map[uint32]bool{}
	layers := map[[2]uint32][]uint16{}
	for _, cell := range w.savedCellRecords {
		for layer, key := range cell.SpellEffects {
			if key != 0 {
				k := [2]uint32{uint32(layer), key}
				layers[k] = append(layers[k], cell.Cell)
			}
		}
	}
	for i, a := range s.Areas {
		if a.ID == 0 || i > 0 && s.Areas[i-1].ID >= a.ID || a.Root < -1 || a.Root >= int32(len(w.savedSpellEffects)) || a.Mode < areaModeBlast || a.Mode > areaModeCloud || a.Spell == 0 || a.Spell > BookIDs || a.Mode == areaModeCloud && (int(a.Layer) >= len(areaLayerSpells) || a.Identity == 0 || identities[a.Identity]) || len(a.Cells) > 65536 {
			return fail()
		}
		identities[a.Identity] = true
		if a.Mode != areaModeCloud && (a.Layer != 255 || len(a.Cells) != 0) {
			return fail()
		}
		if a.Root == -1 && len(a.Cells) == 0 {
			continue
		}
		if !slices.Equal(a.Cells, layers[[2]uint32{uint32(a.Layer), a.Identity}]) {
			return fail()
		}
		if a.Root >= 0 {
			if roots[a.Root] {
				return fail()
			}
			roots[a.Root] = true
		}
		e, bound := w.savedAreaValue(a)
		if bound && !e.IsArea() || a.Mode == areaModeRing && ringStageCount(w.spellArm(a.Spell)) == 0 {
			return fail()
		}

		for j, key := range a.Cells {
			x, y := keyCell(key)
			if x >= w.bounds.Width || y >= w.bounds.Height || j > 0 && a.Cells[j-1] >= key {
				return fail()
			}
		}
		if err := w.savedAreaCellsFault(a); err != nil {
			return err
		}
	}
	for i, d := range s.Projectiles {
		if i > 0 && s.Projectiles[i-1].ID >= d.ID || !d.HasTarget && (d.Target != 0 || d.TargetDetached || d.TargetStructure) || d.TargetStructure && d.TargetDetached {
			return fail()
		}
		p := w.savedProjectile(d.ID)
		if d.Retired {
			if p != nil {
				return fail()
			}
			continue
		}
		if p == nil || p.Picture < 0 || p.ActionSegments < 0 || p.ActionSegments > 65535 || p.ActionPhase < 0 || int64(p.ActionPhase)+int64(p.ActionSegments) >= 2147483647 || p.ActionZ != 0 || p.Z != 0 || (p.ActionTarget != 0) != d.HasTarget {
			return fail()
		}
		if d.TargetStructure {
			if indexOfStructure(w.structures, StructureID(d.Target)) < 0 {
				return fail()
			}
			continue
		}
		if d.HasTarget {
			i := indexOfEntity(w.entities, d.Target)
			if d.TargetDetached {
				if i >= 0 {
					return fail()
				}
				continue
			}
			if i < 0 {
				return fail()
			}
			live := i >= 0 && (!w.entities[i].SourceBinding.hasRuntimeID() || w.entities[i].SourceBinding.RuntimeID == uint32(p.ActionTarget))
			dead := false
			for _, record := range w.originalDead {
				if record.ID == d.Target && record.Source.State.RuntimeID == uint32(p.ActionTarget) {
					dead = true
					break
				}
			}
			if !live && !dead {
				return fail()
			}
		}
	}
	return nil
}

func (w *World) savedProjectile(id uint16) *SavedProjectile {
	for i := range w.savedProjectiles.Items {
		if w.savedProjectiles.Items[i].ID == id {
			return &w.savedProjectiles.Items[i]
		}
	}
	return nil
}

// A residual layer key does not supply the baseline or current occupants for
// TERR-STRUCT-078. Admit a cloud only with both current cell owners and planes.
// Check every dependency before retirement can publish even its first clear.
func (w *World) savedAreaCellsFault(d SavedAreaDriver) error {
	if d.Mode != areaModeCloud {
		return nil
	}
	if len(d.Cells) > 0 && w.savedCellPlanes == nil {
		return fmt.Errorf("retained cloud lacks saved plane authority")
	}
	owners := 0
	for _, r := range w.savedCellRecords {
		if r.SpellEffects[d.Layer] == d.Identity {
			owners++
		}
	}
	if owners != len(d.Cells) {
		return fmt.Errorf("retained world-effect residual cell population differs")
	}
	for _, key := range d.Cells {
		at := sort.Search(len(w.savedCellRecords), func(i int) bool { return w.savedCellRecords[i].Cell >= key })
		if at == len(w.savedCellRecords) || w.savedCellRecords[at].Cell != key || w.savedCellRecords[at].SpellEffects[d.Layer] != d.Identity {
			return fmt.Errorf("retained world-effect cell %04x lacks its residual layer owner", key)
		}
		r := w.savedCellRecords[at]
		c := w.motionCell(key)
		if c == nil {
			return fmt.Errorf("retained cloud cell %04x lacks its current Cell payload", key)
		}
		if c.Payload[2] != r.LayerCount {
			return fmt.Errorf("retained cloud cell %04x layer count owners differ", key)
		}
		for layer, identity := range r.SpellEffects {
			if binary.LittleEndian.Uint32(c.Payload[20+4*layer:]) != identity {
				return fmt.Errorf("retained cloud cell %04x layer payload owners differ", key)
			}
		}
		value, bound := w.savedAreaValue(d)
		if !bound || savedAreaContains(d, int32(value.AE48[1]), key) {
			if issue := w.savedCellRecomputeIssue(*c); issue != "" {
				return fmt.Errorf("retained cloud cell %04x: %s", key, issue)
			}
		}
	}
	return nil
}

func (w *World) savedAreaValue(d SavedAreaDriver) (SavedSpellEffect, bool) {
	if d.Root >= 0 && int(d.Root) < len(w.savedSpellEffects) {
		return w.savedSpellEffects[d.Root], true
	}
	if g := w.savedSpellGraph; g != nil && d.ID > 0 && int(d.ID) <= len(g.Nodes) {
		return g.Nodes[d.ID-1].Value, true
	}
	return SavedSpellEffect{}, false
}

func (w *World) retireSavedArea(index int) {
	s := w.savedWorldEffects
	d := &s.Areas[index]
	if err := w.savedAreaCellsFault(*d); err != nil {
		// An externally broken current owner stays intact and is refused by
		// MarshalBinary with the same diagnostic. Never save a partial cleanup.
		return
	}
	root := d.Root
	w.captureSavedGraphAreas()
	if w.savedSpellGraph != nil {
		defer w.refreshSavedSpellGraph()
		defer w.retireSavedSpellNode(d.ID)
	}
	value, _ := w.savedAreaValue(*d)
	radius := int32(value.AE48[1])
	if root >= 0 {
		w.savedSpellEffects = slices.Delete(w.savedSpellEffects, int(root), int(root)+1)
		for j := range s.Areas {
			if s.Areas[j].Root > root {
				s.Areas[j].Root--
			}
		}
	}
	if d.Mode == areaModeCloud {
		for _, key := range slices.Clone(d.Cells) {
			if savedAreaContains(*d, radius, key) {
				w.clearSavedAreaLayer(key, int(d.Layer))
				w.deleteEmptyAreaCell(key)
			}
		}
		w.refreshSavedPlaneBlocks()
	}
	d.Root, d.Cells = -1, nil
}

// SAV-1033: direct damage carries frozen base/spread/school at bytes19..21.
// Other combat operands have no constructor writer in the traced population.
func SavedAreaPayloadSupported(e *SavedEffect) bool {
	if e.IsDirectDamage() {
		for _, v := range e.DirectDamage[:19] {
			if v != 0 {
				return false
			}
		}
		return e.DirectDamage[21] <= 5
	}
	_, _, ok := savedAreaPayload(e)
	return ok
}

// applySavedDirectDamage writes a frozen direct-damage payload's base, spread
// and school onto the rule that carries it.
func applySavedDirectDamage(rule *SpellRule, p *SavedEffect) {
	rule.Damaging, rule.Restorative = true, false
	rule.DamageMin = int32(p.DirectDamage[19])
	rule.DamageMax = rule.DamageMin + int32(p.DirectDamage[20])
	rule.School = p.DirectDamage[21]
}

func savedAreaContains(d SavedAreaDriver, radius int32, key uint16) bool {
	cx, cy := keyCell(d.Key)
	x, y := keyCell(key)
	return x >= cx-radius && x <= cx+radius && y >= cy-radius && y <= cy+radius
}

func savedAreaPayload(e *SavedEffect) (EffectKind, EffectMode, bool) {
	if e == nil || !e.IsPlain() || e.E3D > 8 {
		return 0, 0, false
	}
	kind := effectKindOfNumber(e.E3C)
	mode := EffectMode(e.E3D)
	if e.E3D == 2 {
		mode = EffectContinuous
	}
	return kind, mode, kind != EffectNone && e.E0C > 0 && e.E0C <= BookIDs
}

// savedPayload is one saved effect payload decoded from its wire layout: the
// frozen direct-damage block, or the ordinary kind, mode, magnitude and
// duration the point and area apply paths both read.
type savedPayload struct {
	direct bool
	kind   EffectKind
	mode   EffectMode
	mag    int32
	dur    uint16
}

// readSavedPayload is the one reader of a saved effect payload's layout.
func readSavedPayload(e *SavedEffect) (savedPayload, bool) {
	if e.IsDirectDamage() && SavedAreaPayloadSupported(e) {
		return savedPayload{direct: true}, true
	}
	kind, mode, ok := savedAreaPayload(e)
	if !ok {
		return savedPayload{}, false
	}
	return savedPayload{
		kind: kind, mode: mode,
		mag: itemEffectScalar(ItemEffect{Mode: uint8(mode), Operand: e.E40}),
		dur: uint16(e.E40 >> 16),
	}, true
}

// savedPayloadSource is the data one saved effect payload is built from: the
// spell it names, the rule and power word its table damage or point effect
// reads, the point-effect target, the mode bits whose word carries a duration,
// and an explicit damage pair that replaces the table damage.
type savedPayloadSource struct {
	spell        uint8
	rule         SpellRule
	power        int32
	target       int
	timedMask    EffectMode
	damage       bool // base and spread replace the table damage
	base, spread int64
	inert        bool // no point effect without damage
	bare         bool // the bare Effect naming the spell, built later
}

// writeSavedPayload is the one producer of a saved effect payload, the
// layout readSavedPayload reads: frozen direct damage, a point effect, or the
// bare Effect naming the spell.
func (w *World) writeSavedPayload(s savedPayloadSource) SavedEffect {
	out := SavedEffect{Class: savedclass.EffectName, E0C: s.spell}
	switch {
	case s.bare:
	case s.damage || s.rule.Damaging:
		base, spread := s.base, s.spread
		if !s.damage {
			base, spread = w.spellRow().damageUnder(w.rules, s.rule, s.power)
		}
		out.Class = savedclass.DirectDamageName
		out.DirectDamage[19], out.DirectDamage[20], out.DirectDamage[21] = clampByte(base), clampByte(spread), s.rule.School
	case !s.inert:
		kind, magnitude, duration, mode := w.pointEffect(s.target, s.rule, s.power)
		out.E3C, out.E3D = OriginalEffectKind(kind), uint8(mode)
		out.E40 = uint32(magnitude)
		if mode&s.timedMask != 0 {
			out.E40 = uint32(uint16(magnitude)) | uint32(duration)<<16
		}
	}
	return out
}

func (w *World) applySavedAreaPayload(d SavedAreaDriver, e SavedSpellEffect, cells []uint16, caster ...EntityID) {
	if areaRow(w.spellArm(d.Spell)).inert {
		return
	}
	payload, ok := readSavedPayload(e.AE44)
	if !ok {
		return
	}
	if payload.direct {
		if rule, ok := w.findSpell(uint32(d.Spell)); ok {
			applySavedDirectDamage(&rule, e.AE44)
			area := cellEffect{Key: d.Key, Spell: d.Spell, Mode: d.Mode}
			if len(caster) != 0 {
				area.Caster, area.HasCaster = caster[0], true
			}
			w.applyAreaCells(area, rule, cells)
		}
		return
	}
	rule, ok := w.findSpell(uint32(e.AE44.E0C))
	if !ok {
		return
	}
	for _, key := range cells {
		x, y := keyCell(key)
		ground, air := w.cellLayerOccupants(x, y)
		groups := [][]int{ground}
		if d.Mode != areaModeCloud {
			groups = append(groups, air)
		}
		for _, group := range groups {
			for _, at := range group {
				if !spellTargetable(w.entities[at], rule) || len(caster) != 0 && !w.areaHitAllowed(indexOfEntity(w.entities, caster[0]), rule, w.entities[at]) {
					continue
				}
				ci := -1
				if len(caster) != 0 {
					ci = indexOfEntity(w.entities, caster[0])
				}
				applied := w.applyPointEffect(ci, at, rule, payload.kind, payload.mag, payload.dur, payload.mode)
				if applied {
					w.markSpellEffect(at, rule.ID)
					if w.areaHitCountsAsBlow(rule) && len(caster) != 0 {
						w.answerAreaBlow(indexOfEntity(w.entities, caster[0]), at)
					}
				}
			}
		}
	}
}

// savedAreaCell reads a saved record as an area; no payload applies nothing.
func savedAreaCell(d SavedAreaDriver, e SavedSpellEffect) cellEffect {
	current := &CurrentAreaPayload{Radius: e.AE48[1], Stopped: e.SE40 != 0}
	if e.AE44 != nil {
		current.Payload = *e.AE44
	}
	return cellEffect{Key: d.Key, Spell: d.Spell, Mode: d.Mode, Direction: e.AE48[2] >> 5, Remaining: e.AE4C, Current: current}
}

func (w *World) tickSavedArea(i int, obs *castObs) {
	s := w.savedWorldEffects
	d := &s.Areas[i]
	if d.Root < 0 {
		return
	}
	e := &w.savedSpellEffects[d.Root]
	area := savedAreaCell(*d, *e)
	if area.stopped() {
		w.retireSavedArea(i)
		return
	}
	rule, _ := w.findSpell(uint32(d.Spell))
	switch d.Mode {
	case areaModeCloud:
		if e.AE48[0] == 0 {
			w.paintSavedArea(i)
			return
		}
		spent, pulse := area.advanceCloud()
		if spent {
			w.retireSavedArea(i)
			return
		}
		e.AE4C = area.Remaining
		if pulse {
			w.pulseAreaCloud(area, rule)
		}
	case areaModeRing:
		if e.AE4C > 0 {
			e.AE4C--
			return
		}
		e.AE4C = 2
		if w.paintAreaRingStage(&area, rule, int(e.AE48[3]), obs) {
			e.AE48[3]++
			w.retireSavedArea(i)
			return
		}
		e.AE48[3]++
	case areaModeBlast:
		x, y := keyCell(d.Key)
		w.fireAreaBlast(&area, rule, x, y)
		w.retireSavedArea(i)
	}
}

func (w *World) stepSavedWorldEffects(obs *castObs) {
	w.stepWorldSpellEffects(obs)
	w.releaseDueBursts()
	defer w.clearRetiredWorldEffectCarriers()
	s := w.savedWorldEffects
	if s == nil {
		return
	}

	for i := range s.Projectiles {
		w.stepSavedProjectile(&s.Projectiles[i])
	}
}

// stepSavedProjectile is one driver call of one carried projectile.
func (w *World) stepSavedProjectile(d *SavedProjectileDriver) *ProjectileMark {
	if d.Retired {
		return nil
	}
	p := w.savedProjectile(d.ID)
	if p.ActionSegments == 0 {
		w.savedProjectiles.Items = slices.DeleteFunc(w.savedProjectiles.Items, func(p SavedProjectile) bool { return p.ID == d.ID })
		w.savedProjectiles.IDs = slices.DeleteFunc(w.savedProjectiles.IDs, func(id uint16) bool { return id == d.ID })
		d.Retired = true
		return nil
	}
	resolved := false
	var mark *ProjectileMark
	if d.TargetStructure {
		if at := indexOfStructure(w.structures, StructureID(d.Target)); at >= 0 {
			p.ActionX, p.ActionY = structureAimPoints[w.game.projectileAim](w.structures[at])
			resolved = true
		}
	} else if d.HasTarget && !d.TargetDetached {
		deadTarget := false
		for _, dead := range w.OriginalDeadActors() {
			if dead.ID == d.Target {
				deadTarget = true
				if dead.Current.RuntimeID != 0 {
					p.ActionX, p.ActionY = int32(dead.Current.Cell&255)*256+int32(dead.Current.FineX), int32(dead.Current.Cell>>8)*256+int32(dead.Current.FineY)
					resolved = true
				}
				break
			}
		}
		if at := indexOfEntity(w.entities, d.Target); !deadTarget && at >= 0 {
			target := w.entities[at]
			p.ActionX, p.ActionY = w.projectileAimPoint(target)
			resolved = true
		}
		if resolved && p.ActionSegments > 0 && rules.PictureCapabilityOf(w.SpellGame(), p.Picture).Mark != rules.TargetMarkNone {
			mark = &ProjectileMark{Target: d.Target, Picture: p.Picture}
			if at := indexOfEntity(w.entities, d.Target); at >= 0 {
				mark.Binding = w.entities[at].SourceBinding
			}
			w.castObservation.recordProjectileMark(*mark)
		}
	}
	// ANIM-139: an action-1 call that resolves its target aims actiondir from
	// the shot's pre-move point at the target, and every action-1 call copies
	// actiondir to dir; an unresolved target keeps the last actiondir.
	if p.Action == 1 {
		if resolved {
			p.ActionDir = ProjectileDirection(p.ActionX-p.X, p.ActionY-p.Y)
		}
		p.Dir = p.ActionDir
	}
	// ANIM-PROJ-025: signed division truncates toward zero; the final
	// positive segment reaches the current target, the next tick reaps it.
	p.ActionPhase++
	// The update arm is the identifier's rule in this World's game
	// (rules.EffectDriveOf). A ramp writes no position and keeps its frame
	// outside counters 1..13 (MAGIC-BOLTSTILL-072, ANIM-BOLTRAMP-035, MAGIC-281).
	drive := rules.EffectDriveOf(w.SpellGame(), p.Picture)
	if drive.Frame == rules.FrameRamp {
		if phase, ok := rules.RampFrame(p.ActionPhase); ok {
			p.Phase = phase
		}
	} else {
		switch drive.Motion {
		case rules.EffectFollow:
			p.X, p.Y, p.Z = p.ActionX, p.ActionY, p.ActionZ
		case rules.EffectFollowFound:
			if resolved {
				p.X, p.Y, p.Z = p.ActionX, p.ActionY, p.ActionZ
			}
		case rules.EffectTravel:
			p.X += (p.ActionX - p.X) / p.ActionSegments
			p.Y += (p.ActionY - p.Y) / p.ActionSegments
			p.Z += (p.ActionZ - p.Z) / p.ActionSegments
		}
		// ANIM-PHASECLOCK-028, ANIM-149, R2-ENGINE-992.
		if phase, ok := rules.EffectFrameAt(drive.Frame, p.ActionPhase, d.Phases, resolved); ok {
			p.Phase = phase
		}
	}
	w.castObservation.recordProjectilePhase(w, *p, *d)
	p.LastAction = p.Action
	p.ActionSegments--
	return mark
}

// Once every carried effect has left the world, its retired import ordinals
// cannot be reached by a later tick. Keep mixed live/retired carriers intact
// while the live roots still need their stable IDs. A retired projectile row
// leaves at once: a record names itself, and SAVE writes no retired record.
func (w *World) clearRetiredWorldEffectCarriers() {
	g, s := w.savedSpellGraph, w.savedWorldEffects
	dropped := false
	if s != nil {
		n := len(s.Projectiles)
		s.Projectiles = slices.DeleteFunc(s.Projectiles, func(d SavedProjectileDriver) bool { return d.Retired })
		dropped = len(s.Projectiles) != n
	}
	if g != nil && len(g.Roots) != 0 {
		return
	}
	residue := dropped || g != nil && len(g.Nodes) != 0
	if s != nil {
		residue = residue || len(s.Areas)+len(s.Projectiles) != 0
		for _, area := range s.Areas {
			if area.Root >= 0 || len(area.Cells) != 0 {
				return
			}
		}
		for _, projectile := range s.Projectiles {
			if !projectile.Retired {
				return
			}
		}
	}
	if !residue {
		return
	}
	w.savedSpellGraph, w.savedWorldEffects = nil, nil
	w.constructEffectDriver()
	w.compactEffectOrder()
}

// Source current motion is authoritative when present. After native movement
// takes over, use the retained accepted stride and paid transit steps, never a
// newly derived speed or the already-published destination cell center.
func (w *World) savedProjectileTargetPoint(e Entity) (int32, int32) {
	if fx, fy, ok := w.ActorFinePosition(e.ID); ok {
		return e.X*256 + int32(fx), e.Y*256 + int32(fy)
	}
	if e.Stride.Present && e.Transit > 0 {
		return e.Stride.finePoint(int32(e.TransitTotal-e.Transit), int32(e.TransitTotal))
	}
	return e.X*256 + 128, e.Y*256 + 128
}

// Native removal policy (not a claim about ROM1's unresolved target lifetime):
// capture the actual current position before deleting the entity, preserve the
// source actiontarget key and finish the local countdown toward that last point.
func (w *World) detachSavedProjectileTargets(id EntityID) {
	if w.savedWorldEffects == nil {
		return
	}
	at := indexOfEntity(w.entities, id)
	if at < 0 {
		return
	}
	x, y := w.projectileAimPoint(w.entities[at])
	for _, dead := range w.OriginalDeadActors() {
		if dead.ID == id && dead.Current.RuntimeID != 0 {
			x, y = int32(dead.Current.Cell&255)*256+int32(dead.Current.FineX), int32(dead.Current.Cell>>8)*256+int32(dead.Current.FineY)
			break
		}
	}
	for i := range w.savedWorldEffects.Projectiles {
		d := &w.savedWorldEffects.Projectiles[i]
		if !d.Retired && d.HasTarget && !d.TargetDetached && !d.TargetStructure && d.Target == id {
			if p := w.savedProjectile(d.ID); p != nil {
				p.ActionX, p.ActionY = x, y
			}
			d.TargetDetached = true
		}
	}
}
