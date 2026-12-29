package game

import (
	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
)

// figureLayer is a worn item of an added place as the doll shows it; Code is
// its picture's.
type figureLayer struct {
	mod.WearPosition
	Code data.ItemCode
}

func (l figureLayer) paths(dir data.FigureDir) []string {
	paths := []string{data.ItemFigureLayerPath(dir, l.Code)}
	if data.HasItemFigureSecondaryLayer(l.Code.B()) {
		paths = append(paths, data.ItemFigureSecondaryLayerPath(dir, l.Code))
	}
	return paths
}
func figureLayersFor(list []sim.Position, t *mapload.Table) []figureLayer {
	var out []figureLayer
	for _, p := range list {
		if m, ok := mapload.PositionFor(t, p.Item.Code); ok {
			out = append(out, figureLayer{m.Position, mapload.ItemFace(t, p.Item)})
		}
	}
	return out
}
func (mw *mapWorld) activeLayers(id sim.EntityID) []sim.Position {
	if mw.world == nil {
		return nil
	}
	return mw.world.Positions(id)
}

// wornLayers is what an entity wears in added places, as its doll shows it.
func (mw *mapWorld) wornLayers(id sim.EntityID) []figureLayer {
	if mw.mission == nil {
		return nil
	}
	return figureLayersFor(mw.activeLayers(id), mw.mission.table)
}

func (mw *mapWorld) positionRule(id sim.EntityID, item sim.ItemInstance) (string, int) {
	if mw.mission == nil {
		return "", 0
	}
	t := mw.mission.table
	if m, ok := mapload.PositionFor(t, item.Code); ok {
		p := mw.missionPartyMember(id)
		if p == nil {
			if placed, ok := mw.rosterMember(id); ok {
				p = &placed
			}
		}
		if p == nil || !wearAdmits(t, p.Mage, mapload.CodeOf(item)) {
			return m.Position.Key, 0
		}
		return m.Position.Key, m.Position.Slot
	}
	return "", 0
}
