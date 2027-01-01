package game

import (
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
)

// importOriginalCellPlanes runs only on a private original-LOAD candidate.
// SAV-LOAD-057/TERR-PASS-053 construct ALM cost/height first, then overlay only
// static/dynamic Blocks. SAV-CELLLOAD-109/110 do not recompute these planes or
// copy Cell.Cost into current cost. Later ordinary cell operations own those
// writes. This does not replay the still-unknown pre-entry bootstrap tick.
// A held document, which no claim admits as complete, supplies the same block
// rows, so its saved cloud areas bind to the planes. native is that the World
// which wrote the file held planes: an install without a cost table gives
// them out of the map then.
func importOriginalCellPlanes(ms *Mission, source entrySource, groups *mod.TerrainData, held *heldDocument, native bool) error {
	if ms == nil || ms.World == nil || ms.savedDocument == nil {
		return nil
	}
	doc := ms.savedDocument.Document
	fromHeld := false
	if doc == nil && held != nil && held.doc.World != nil {
		doc = held.doc
		fromHeld = true
	}
	if doc == nil || doc.World == nil {
		return nil
	}
	base, err := readOriginalCellPlanes(ms.Map, source, groups)
	if err != nil {
		return err
	}
	if base == nil {
		wantNative := fromHeld || native
		if !wantNative {
			if actions, _ := readCurrentActions(doc); actions != nil && actions.Policy.PlaneCarrier {
				wantNative = true
			}
		}
		if !ms.World.UsesCellEntries() || !wantNative || ms.Map == nil {
			return nil
		}
		base = ms.World.CellPlanes(sim.CellPlaneStart{Overlay: ms.Map.Overlay})
		base.Costs[0] = 255
	}
	blocks := make([]sim.SavedActorBlock, 0, len(doc.World.Blocks))
	for _, block := range doc.World.Blocks {
		blocks = append(blocks, sim.SavedActorBlock{Cell: block.Cell, Dyn: block.Dyn, Static: block.Static})
	}
	planes := ms.World.CellPlanes(sim.CellPlaneStart{Base: base, Document: true, Blocks: blocks})
	if fromHeld && ms.World.UsesCellEntries() && ms.Map != nil {
		for i := range doc.World.Cells {
			c := &doc.World.Cells[i]
			key := c.Cell
			if c.Cost|c.Static != 0 || c.GroundActor|c.AirActor == 0 || c.Building != 0 ||
				int(key&255) >= ms.Map.Width || int(key>>8) >= ms.Map.Height || base.Cost[key] == 0 {
				continue
			}
			c.Cost, c.Static = base.Cost[key], base.Static[key]
		}
	}
	if err := ms.World.ImportOriginalCellPlanes(planes); err != nil {
		return err
	}
	// MOVE-086: the original keeps terrain ingest's byte in a loaded layered
	// cell until a later recompute. The import has no cost plane, so the engine
	// rewrites those cells here.
	ms.World.RewriteImportedLayerCosts()
	return nil
}

// heldPlanes reports the rows of a World with cell planes (sim.NativeForm).
func (r *currentMissionRows) heldPlanes() bool {
	return r != nil && (r.Form == nil || r.Form.Planes)
}

func readOriginalCellPlanes(m *alm.Map, source entrySource, groups *mod.TerrainData) (*sim.SavedCellPlanes, error) {
	if source == nil {
		return nil, nil
	}
	registry, ok, err := mapRegistry(source, terrainCostsAddress)
	if err != nil || !ok {
		return nil, err // Preserve absent authority on partial/custom inputs.
	}
	return mapload.OriginalTerrainPlanesWith(m, registry.Costs, groups)
}
