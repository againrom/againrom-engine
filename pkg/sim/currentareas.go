package sim

import (
	"encoding/binary"
	"fmt"
	"slices"
)

type CurrentAreaPolicy struct {
	DerivedPayload bool `json:",omitempty"`
	// WholePair: the damage pair exceeds the payload's two bytes.
	WholePair  bool `json:",omitempty"`
	Power      uint16
	CloudPhase uint8
	RingLife   uint16
	Caster     EntityID
	HasCaster  bool
	Script     bool `json:",omitempty"`

	// RingCells are the cells that no cell record and no program gives back:
	// the last painted ones of a sampled staged program, and those of a cloud
	// whose arm has no cell layer.
	RingCells []uint16 `json:",omitempty"`
}

// zero reports a policy holding no field at all.
func (p CurrentAreaPolicy) zero() bool {
	return !p.DerivedPayload && !p.WholePair && p.Power == 0 && p.CloudPhase == 0 && p.RingLife == 0 && p.Caster == 0 && !p.HasCaster && !p.Script && len(p.RingCells) == 0
}

type CurrentAreaPayload struct {
	Radius  uint8
	Stopped bool
	Payload SavedEffect
}

type CurrentAreaRestore struct {
	Node   uint32
	Fine   AimFine
	Policy CurrentAreaPolicy
	// Lost: no row states the area.
	Lost bool
}

// OwnsArea reports node id as an area with its payload that one holder alone
// reaches.
func (g *SavedSpellGraph) OwnsArea(id uint32) bool {
	if id == 0 || int(id) > len(g.Nodes) {
		return false
	}
	if n := g.Nodes[id-1]; n.Retired || !n.Value.IsArea() || n.Value.AE44 == nil {
		return false
	}
	count := 0
	for _, root := range g.Roots {
		if root == id {
			count++
		}
	}
	for _, other := range g.Nodes {
		if other.Primary == id || other.Fallback == id {
			count++
		}
	}
	return count == 1
}

// RestoreCurrentAreas makes the areas of rows the World's own. An area that is
// lost, or whose row does not fit it, ends on the World's next tick.
func (w *World) RestoreCurrentAreas(rows []CurrentAreaRestore) error {
	if len(rows) == 0 {
		return nil
	}
	n := *w
	n.savedSpellGraph = cloneSavedSpellGraph(w.savedSpellGraph)
	n.savedWorldEffects = cloneSavedWorldEffects(w.savedWorldEffects)
	n.savedMotion = cloneActorMotions(w.savedMotion)
	n.cellRecords = slices.Clone(w.cellRecords)
	n.savedCellRecords = slices.Clone(w.savedCellRecords)
	n.effects = slices.Clone(w.effects)
	if n.savedSpellGraph == nil {
		return fmt.Errorf("sim: native areas lack decoded nodes")
	}
	order := n.CurrentWorldEffectOrder()
	converted := map[uint32]uint32{}
	for _, row := range rows {
		id, p := row.Node, row.Policy
		if _, ok := converted[id]; ok || !n.savedSpellGraph.OwnsArea(id) {
			return fmt.Errorf("sim: invalid native area binding")
		}
		if !p.HasCaster {
			p.Caster = 0
		}
		node := &n.savedSpellGraph.Nodes[id-1]
		at := slices.IndexFunc(n.savedWorldEffects.Areas, func(d SavedAreaDriver) bool { return d.ID == id })
		if at < 0 {
			return fmt.Errorf("sim: native area driver is absent")
		}
		d := &n.savedWorldEffects.Areas[at]
		v := node.Value
		e := cellEffect{Key: d.Key, Spell: d.Spell, Mode: d.Mode, Direction: savedAreaDirection(v.AE48[2]), Fine: row.Fine, Remaining: v.AE4C,
			Caster: p.Caster, HasCaster: p.HasCaster, Script: p.Script, Power: p.Power, Phase: p.CloudPhase, Cells: slices.Clone(d.Cells),
			Current: &CurrentAreaPayload{Radius: v.AE48[1], Stopped: v.SE40 != 0, Payload: *v.AE44}}
		fits := !row.Lost
		if d.Mode == areaModeRing {
			delay := ringStageDelay(n.spellArm(e.Spell))
			phase := int(v.AE48[3])*3 + 2 - int(v.AE4C) - 3 + int(delay)
			if v.AE4C > 2 || phase < 0 || phase > 255 {
				fits, phase = false, 0
			}
			e.Phase = uint8(phase)
			e.Remaining = p.RingLife
			if ringStageDraws(n.spellArm(e.Spell)) {
				fits = fits && n.sampledRingCells(e, p.RingCells)
				e.Cells = slices.Clone(p.RingCells)
			} else if int(e.Phase) >= int(delay) {
				e.Cells = canonicalCells(n.ringStageCells(e, (int(e.Phase)-int(delay))/3))
			} else {
				e.Cells = nil
			}
		} else if d.Unlayered() {
			fits = fits && n.unlayeredCellsFit(e, p.RingCells)
			e.Cells = slices.Clone(p.RingCells)
		}
		if !fits {
			e.Cells, e.Current.Stopped = nil, true
		}
		// Absence belongs to the native constructor only while all ordinary
		// payload operands still match it. An edited ordinary value stays live.
		if p.DerivedPayload {
			if rule, ok := n.findSpell(uint32(e.Spell)); ok {
				// A direct-damage area may have obtained its pair from the
				// caster at impact (Fire Sacrifice). Publish that pair on the
				// native cellEffect before asking whether the payload is derived;
				// otherwise a cold SAVE would retain an artificial Current node
				// and report a different constructor shape.
				if areaRow(w.spellArm(e.Spell)).sacrifice && e.Current.Payload.IsDirectDamage() && SavedAreaPayloadSupported(w, &e.Current.Payload) {
					e.DamageMin = int32(e.Current.Payload.DirectDamage[19])
					e.DamageMax = e.DamageMin + int32(e.Current.Payload.DirectDamage[20])
				}
				if !e.Current.Stopped && e.Current.Radius == rule.Radius && e.Current.Payload == n.writeSavedPayload(n.areaPayloadSource(e, rule)) {
					e.Current = nil
				}
			}
		}

		converted[id] = uint32(len(n.effects))
		n.effects = append(n.effects, e)
		for i := range n.savedCellRecords {
			r := &n.savedCellRecords[i]
			for layer, key := range r.SpellEffects {
				if key != d.Identity || key == 0 {
					continue
				}
				r.SpellEffects[layer] = 0
				if c := n.motionCell(r.Cell); c != nil {
					binary.LittleEndian.PutUint32(c.Payload[20+layer*4:], 0)
				}
			}
			r.LayerCount = 0
			for _, key := range r.SpellEffects {
				if key != 0 {
					r.LayerCount++
				}
			}
			if c := n.motionCell(r.Cell); c != nil {
				c.Payload[2] = r.LayerCount
			}
		}
		d.Cells, d.Root = nil, -1
		n.retireSavedSpellNode(id)
	}
	indices := make([]uint32, len(n.savedSpellGraph.Nodes)+1)
	var nodes []SavedSpellNode
	for i, node := range n.savedSpellGraph.Nodes {
		id := uint32(i + 1)
		if _, native := converted[id]; !native {
			indices[id] = uint32(len(nodes) + 1)
			nodes = append(nodes, node)
		}
	}
	for i := range nodes {
		nodes[i].Primary, nodes[i].Fallback = indices[nodes[i].Primary], indices[nodes[i].Fallback]
	}
	for i, id := range n.savedSpellGraph.Roots {
		n.savedSpellGraph.Roots[i] = indices[id]
	}
	n.savedSpellGraph.Nodes = nodes
	n.savedWorldEffects.Areas = slices.DeleteFunc(n.savedWorldEffects.Areas, func(d SavedAreaDriver) bool {
		_, native := converted[d.ID]
		return native
	})
	for i := range n.savedWorldEffects.Areas {
		n.savedWorldEffects.Areas[i].ID = indices[n.savedWorldEffects.Areas[i].ID]
	}
	n.refreshSavedSpellGraph()
	n.effectOrder = order
	for i, ref := range n.effectOrder {
		if ref.Kind == EffectSavedGraph {
			if at, ok := converted[ref.Index]; ok {
				n.effectOrder[i] = WorldEffectRef{EffectNativeArea, at}
			} else {
				n.effectOrder[i].Index = indices[ref.Index]
			}
		}
	}
	n.compactEffectOrder()
	if err := n.worldEffectOrderFault(); err != nil {
		return err
	}
	if err := n.savedSpellGraphFault(true); err != nil {
		return err
	}
	if err := n.savedWorldEffectsFault(); err != nil {
		return err
	}
	*w = n
	return nil
}

// unlayeredCellsFit admits the cells of a row as those of a cloud without a
// cell layer: each once in the order of the keys, on the map and within the
// cloud's radius, or a wall's two cells.
func (w *World) unlayeredCellsFit(e cellEffect, cells []uint16) bool {
	reach := max(int32(e.Current.Radius), 2)
	cx, cy := keyCell(e.Key)
	for i, k := range cells {
		x, y := keyCell(k)
		if i > 0 && cells[i-1] >= k || x >= w.bounds.Width || y >= w.bounds.Height || max(x-cx, cx-x, y-cy, cy-y) > reach {
			return false
		}
	}
	return true
}

// sampledRingCells admits the saved cells of a sampled staged record: at most
// the one cell a stage paints, -2..3 from the anchor and inside the stage's
// 8..dimension-9 inset.
func (w *World) sampledRingCells(e cellEffect, cells []uint16) bool {
	if len(cells) > 1 {
		return false
	}
	cx, cy := keyCell(e.Key)
	for _, k := range cells {
		x, y := keyCell(k)
		dx, dy := int32(uint8(x-cx+2)), int32(uint8(y-cy+2))
		if dx > 5 || dy > 5 || x < 8 || y < 8 || x > w.bounds.Width-9 || y > w.bounds.Height-9 {
			return false
		}
	}
	return true
}
