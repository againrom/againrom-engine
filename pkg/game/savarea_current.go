package game

import (
	"againrom/pkg/savedclass"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// Native roots are constructed only on the detached final SAV document. The
// live world and its import bindings keep their independent identities.
func projectNativeAreas(doc *sav.DocumentData, world *sim.World) error {
	areas, err := world.NativeAreaSaveStates()
	if err != nil || len(areas) == 0 {
		return err
	}
	if len(doc.Objects)+2*len(areas) > sav.MaxArchiveIndex {
		return fmt.Errorf("current areas exceed archive object limit")
	}
	keys, err := sav.ReserveDocumentKeys(*doc, 2*len(areas))
	if err != nil {
		return err
	}
	actions, err := readCurrentActions(doc)
	if err != nil {
		return err
	}
	if actions == nil {
		return fmt.Errorf("native area lacks current action bindings")
	}
	baseline := newCellPlanes(world, doc.World, false)
	for n, a := range areas {
		token := currentSpellToken(doc, keys[2*n], a.Spell, a.Key, a.Fine)
		if a.Mode == sim.AreaModeCloud {
			token.T08 = 1
		} else if a.Mode == sim.AreaModeRing {
			token.T08 = 2
		}
		root := savedObjectRecord(savedclass.AreaEffectName, &token)
		stopped := uint32(0)
		if a.Stopped {
			stopped = 1
		}
		savedObjectSetValue(&root, "SE40", stopped)
		savedObjectSetValue(&root, "SE41", 1)
		savedObjectSetValue(&root, "AE4C", uint32(a.Remaining))
		root.Raw = append(root.Raw, sav.DocumentRawData{Name: "AE48", Bytes: []byte{1, a.Radius, a.Direction, a.Stage}})
		slices.SortFunc(root.Raw, func(a, b sav.DocumentRawData) int { return strings.Compare(a.Name, b.Name) })
		payload := a.Payload
		child := savedCurrentEffectRecord(sim.SavedEffectObject{Token: sim.SavedObjectToken{Identity: keys[2*n+1]}, E0C: payload.E0C,
			Value: sim.ItemEffect{Kind: payload.E3C, Mode: payload.E3D, Operand: payload.E40}})
		child.Class = payload.Class
		if child.Class == savedclass.DirectDamageName {
			child.Raw = append(child.Raw, sav.DocumentRawData{Name: "EDD48", Bytes: slices.Clone(payload.DirectDamage[:])})
		}
		index := archiveIndex(len(doc.Objects) + 1)
		actions.NativeAreas = append(actions.NativeAreas, currentNativeArea{Object: index, Policy: a.Policy})
		savedObjectSetRefs(&root, "AE44", []archiveIndex{index + 1}, false)
		doc.Objects = append(doc.Objects, root, child)
		doc.World.Effects = append(doc.World.Effects, index)
		if a.Mode != sim.AreaModeCloud {
			continue
		}
		// Without a layer the row alone names the cells.
		layer, layered := sim.AreaArmLayer(world.SpellArm(a.Spell))
		for _, key := range a.Cells {
			at := slices.IndexFunc(doc.World.Cells, func(c sav.DocumentCellData) bool { return c.Cell == key })
			if at < 0 {
				// Insert before the first later key, the place a LOAD's ordered
				// cell list gives this record on the next SAVE.
				at = slices.IndexFunc(doc.World.Cells, func(c sav.DocumentCellData) bool { return c.Cell > key })
				if at < 0 {
					at = len(doc.World.Cells)
				}
				doc.World.Cells = slices.Insert(doc.World.Cells, at, currentAreaCellRecord(baseline, key))
			}
			if !layered {
				continue
			}
			cell := &doc.World.Cells[at]
			cell.Layers[layer] = token.Identity
			cell.LayerCount = 0
			for _, pointer := range cell.Layers {
				if pointer != 0 {
					cell.LayerCount++
				}
			}
		}
	}
	raw, err := json.Marshal(actions)
	if err != nil {
		return err
	}
	if err := sav.SetNativeActions(&doc.State, raw); err != nil {
		return err
	}
	indexed, _, err := sav.ReindexDocumentData(*doc)
	if err != nil {
		return err
	}
	*doc = indexed
	return nil
}

// A cloud over a cell with no record creates one, as the layer attach does
// (MAGIC-AREAEND-041, SAV-CELLENTRY-582): 52 zero bytes, then the cell's
// current cost and static bytes as its baselines. Static drops the record bit
// 0x20, which no cell without a record carries (TERR-PASS-051). Without
// original planes the bytes are the ones this producer writes for the cell's
// block row (projectCurrentTerrain) and its terrain cost.
func currentAreaCellRecord(baseline func(uint16) (byte, byte, byte, bool), key uint16) sav.DocumentCellData {
	cost, static, _, _ := baseline(key)
	return sav.DocumentCellData{Cell: key, Cost: cost, Static: static &^ 0x20}
}

// restoreCurrentAreas makes the World's own the lying areas rows state, and
// those of rowlessAreas to end them. It gives the rows of all it took: a row
// that names no such area is left out.
func restoreCurrentAreas(ms *Mission, rows []currentNativeArea, deliveries []currentNativeDelivery) ([]currentNativeArea, error) {
	state := ms.savedDocument
	meta := state.WorldEffects
	stated := len(rows)
	rows = append(slices.Clone(rows), rowlessAreas(ms, rows, deliveries)...)
	if len(rows) == 0 {
		return nil, nil
	}
	if meta == nil {
		leftOutMissionRow(fmt.Errorf("the file holds no effect of %d area rows", len(rows)))
		return nil, nil
	}
	if err := ensureCurrentSpellGraph(ms); err != nil {
		return nil, err
	}
	graph := ms.World.SavedSpellGraph()
	var native []sim.CurrentAreaRestore
	var taken []currentNativeArea
	converted := map[uint32]bool{}
	for i, row := range rows {
		id := uint32(slices.IndexFunc(meta.SpellNodes, func(b SnapshotSAVSpellNode) bool { return b.ObjectIndex == row.Object }) + 1)
		if row.Object == 0 || converted[id] || !graph.OwnsArea(id) {
			leftOutMissionRow(fmt.Errorf("object %d is no lying area of its own", row.Object))
			continue
		}
		_, fine, err := savedSpellPoint(state, row.Object)
		if err != nil {
			return nil, err
		}
		native = append(native, sim.CurrentAreaRestore{Node: id, Fine: fine, Policy: row.Policy, Lost: i >= stated})
		taken = append(taken, row)
		converted[id] = true
	}
	if err := ms.World.RestoreCurrentAreas(native); err != nil {
		return nil, err
	}
	remapCurrentSpellMetadata(meta, converted)
	return taken, nil
}

// rowlessAreas are rows for the lying clouds that no cell record holds and no
// row names.
func rowlessAreas(ms *Mission, rows []currentNativeArea, deliveries []currentNativeDelivery) []currentNativeArea {
	meta, drivers := ms.savedDocument.WorldEffects, ms.World.SavedWorldEffectDrivers()
	if meta == nil || drivers == nil {
		return nil
	}
	named := map[archiveIndex]bool{0: true}
	for _, row := range rows {
		named[row.Object] = true
	}
	for _, row := range deliveries {
		named[row.Object] = true
	}
	var out []currentNativeArea
	for _, d := range drivers.Areas {
		at := slices.IndexFunc(meta.Areas, func(a SnapshotSAVArea) bool { return a.ID == d.ID })
		if d.Root >= 0 && d.Unlayered() && at >= 0 && !named[meta.Areas[at].ObjectIndex] {
			out = append(out, currentNativeArea{Object: meta.Areas[at].ObjectIndex})
		}
	}
	return out
}

// forgetAreaRows takes from doc's leaf the area rows LOAD left out: SAVE
// retires the object of every row it finds there.
func forgetAreaRows(doc *sav.DocumentData) error {
	a, err := readCurrentActions(doc)
	if err != nil || a == nil || len(a.NativeAreas) == 0 {
		return err
	}
	a.NativeAreas = nil
	raw, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return sav.SetNativeActions(&doc.State, raw)
}

func ensureCurrentSpellGraph(ms *Mission) error {
	state := ms.savedDocument
	meta := state.WorldEffects
	if meta == nil {
		return fmt.Errorf("current effect has no ordinary binding")
	}
	if ms.World.SavedSpellGraph() == nil {
		drivers := ms.World.SavedWorldEffectDrivers()
		if drivers == nil {
			drivers = &sim.SavedWorldEffects{}
		}
		drivers.Areas, meta.Areas, meta.SpellNodes = nil, nil, nil
		g, err := bindSavedSpellGraph(state, ms.World, meta, drivers)
		if err != nil {
			return err
		}
		if err := ms.World.ImportOriginalWorldEffectDrivers(drivers); err != nil {
			return err
		}
		if err := ms.World.ImportSavedSpellGraph(g); err != nil {
			return err
		}
	}
	return nil
}

func remapCurrentSpellMetadata(meta *SnapshotSAVWorldEffects, converted map[uint32]bool) {
	indices := make([]uint32, len(meta.SpellNodes)+1)
	var nodes []SnapshotSAVSpellNode
	for i, node := range meta.SpellNodes {
		if !converted[uint32(i+1)] {
			indices[i+1] = uint32(len(nodes) + 1)
			nodes = append(nodes, node)
		}
	}
	meta.SpellNodes = nodes
	meta.Areas = slices.DeleteFunc(meta.Areas, func(a SnapshotSAVArea) bool { return converted[a.ID] })
	for i := range meta.Areas {
		meta.Areas[i].ID = indices[meta.Areas[i].ID]
	}
}

// Keep the ordinary indices stable until every decoded current binding has
// been consumed. Only then can ownership transfer retire its transport nodes.
func retireCurrentAreaDocument(ms *Mission, rows []currentNativeArea, deliveries []currentNativeDelivery) error {
	if len(rows) == 0 && len(deliveries) == 0 {
		return nil
	}
	state := ms.savedDocument
	var removed []archiveIndex
	for _, row := range rows {
		removed = append(removed, row.Object)
	}
	for _, row := range deliveries {
		removed = append(removed, row.Object)
	}
	state.Document.World.Effects = slices.DeleteFunc(state.Document.World.Effects, func(id archiveIndex) bool { return slices.Contains(removed, id) })
	retired, err := retiredActorClosure(state.Document, removed, nil)
	if err != nil {
		return err
	}
	doc, permutation, err := sav.RetireDocumentData(*state.Document, retired)
	if err != nil {
		return err
	}
	state.Document = &doc
	return remapSavedSackDocument(state, permutation)
}
