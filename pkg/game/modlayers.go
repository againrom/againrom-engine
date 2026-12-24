package game

import (
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// figureLayer is one clothing layer composed into a doll: the equipment slot it
// is placed against, whether it goes under or over what is worn there, and the
// item whose worn picture it is drawn with.
type figureLayer struct {
	Anchor int
	Depth  int8
	Code   data.ItemCode
}

// paths are the pictures the layer paints: the item's figure sheet and, for an
// anchor slot that draws a second sheet, the second.
func (l figureLayer) paths(dir data.FigureDir) []string {
	out := []string{data.ItemFigureLayerPath(dir, l.Code)}
	if data.HasItemFigureSecondaryLayer(l.Anchor) {
		out = append(out, data.ItemFigureSecondaryLayerPath(dir, l.Code))
	}
	return out
}

// figureLayersFor turns worn layer codes into what the doll composes. A code
// no mod item names as a layer draws nothing.
func figureLayersFor(layers []uint16, t *mapload.Table) []figureLayer {
	var out []figureLayer
	for _, code := range layers {
		if m, ok := mapload.LayerItem(t, code); ok {
			out = append(out, figureLayer{Anchor: int(m.Anchor), Depth: m.Layer, Code: data.ItemCode(m.Code)})
		}
	}
	return out
}

// activeLayers is the layers the member of entity id wears that the entity's
// pack still backs. A layer whose unit left the pack is not worn, so a sale, a
// drop or a trade takes the layer off. The member is not changed: a mission
// opens before its pack is filled, and a layer must survive that moment.
func (mw *mapWorld) activeLayers(id sim.EntityID) []uint16 {
	member := mw.missionPartyMember(id)
	if member == nil || len(member.Layers) == 0 {
		return nil
	}
	carried, ok := mw.world.Carried(id)
	if !ok {
		return slices.Clone(member.Layers)
	}
	return mapload.ActiveLayers(member.Layers, carried)
}

// orderLayer is the inventory's gesture on a layer item. In a network game it
// is an order of the turn, so every machine changes the hero in the same tick.
func (mw *mapWorld) orderLayer(id sim.EntityID, layer mapload.ModItem) {
	if mw.lockstep != nil {
		mw.pending = append(mw.pending, sim.WearLayer(id, layer.Code))
		return
	}
	mw.toggleLayer(id, layer)
}

// applyLayerOrders toggles, before the step, the layers the queued orders name
// whose unit is still in the pack; settleWorn derives the numbers after it.
func (mw *mapWorld) applyLayerOrders() {
	for i, c := range mw.pending {
		if c.Kind != sim.KindWearLayer || i < len(mw.pendingIgnored) && mw.pendingIgnored[i] || mw.mission == nil {
			continue
		}
		carried, _ := mw.world.Carried(c.Entity)
		if layer, ok := mapload.LayerItem(mw.mission.table, c.Spell); ok && slices.Contains(carried, c.Spell) {
			mw.toggleLayer(c.Entity, layer)
		}
	}
}

// toggleLayer wears the layer item, or takes it off when it is already worn. A
// layer is one unit of the pack item that stays in the pack, so its weight is
// the pack's. Wearing replaces the layer already worn at the same anchor and
// depth. The wear rule of the item's table applies to the subject, and an actor
// whose statistics come from an original save refuses a layer, since its
// derived values are not recomputed from items.
func (mw *mapWorld) toggleLayer(id sim.EntityID, layer mapload.ModItem) {
	member := mw.missionPartyMember(id)
	if member == nil {
		return
	}
	worn := slices.Clone(mw.activeLayers(id))
	e, ok := mw.entity(id)
	mayWear := ok && e.ActorLoad.Source.Class == 0 && wearAdmits(mw.mission.table, member.Mage, data.ItemCode(layer.Code))
	next, refusal := toggleWornLayer(worn, layer, mw.mission.table, mayWear)
	member.Layers = next
	if refusal != "" && mw.playerMayManage(id, false) {
		mw.refuseLayer()
	}
}

// refuseLayer posts the town's wear refusal on the map message line, so a
// layer the member cannot wear is not a silent no-op.
func (mw *mapWorld) refuseLayer() {
	if mw.view != nil {
		mw.view.PostMessage("he cannot wear that", ui.MessageWhite, announceLife)
	}
}

// shopToggleLayer is the town's wear gesture for a clothing layer: the pack cell
// dropped on the doll puts the layer on, or takes it off when it is worn. The
// bool reports whether the cell holds a layer at all. Every other route that
// would wear a layer in a slot (the shelf, the table) is refused in
// shopWearInstance.
func (t *shopController) shopToggleLayer(i int) (ui.TownAction, bool) {
	stacks := t.shopPackStacks()
	k := t.packStack(i)
	if k < 0 || k >= len(stacks) {
		return ui.TownAction{}, false
	}
	layer, ok := mapload.LayerItem(t.in.Table, stacks[k].Code)
	if !ok {
		return ui.TownAction{}, false
	}
	member := t.shopPartyMember(t.shopMemberIndex())
	if member == nil {
		return ui.TownAction{}, true
	}
	removing := slices.Contains(member.Layers, layer.Code)
	next, refusal := toggleWornLayer(member.Layers, layer, t.in.Table, !mapload.HasSourceActor(*member) && t.shopUsable(data.ItemCode(layer.Code)))
	if refusal != "" {
		return ui.TownAction{}, true
	}
	member.Layers = next
	t.composeShopFaces()
	if removing {
		return ui.TownInfo("removed"), true
	}
	return ui.TownInfo("worn"), true
}

// wearLayer is the layers with one more worn. A layer already worn at the same
// anchor and depth is replaced.
func wearLayer(worn []uint16, layer mapload.ModItem, t *mapload.Table) []uint16 {
	next := worn[:0:0]
	for _, code := range worn {
		if other, ok := mapload.LayerItem(t, code); ok && other.Anchor == layer.Anchor && other.Layer == layer.Layer {
			continue
		}
		next = append(next, code)
	}
	return append(next, layer.Code)
}

// layerRefused is the refusal word of toggleWornLayer: the member may not wear
// the layer. The caller decides whether to show it.
const layerRefused = "layer.refused"

// toggleWornLayer is the one builder of a layer toggle: the worn list with the
// layer taken off when it is worn, else with it put on in place of the layer at
// its anchor and depth. mayWear is the caller's answer for the member and the
// wear rule; a refused wear returns the list unchanged and layerRefused.
func toggleWornLayer(worn []uint16, layer mapload.ModItem, table *mapload.Table, mayWear bool) ([]uint16, string) {
	if i := slices.Index(worn, layer.Code); i >= 0 {
		return slices.Delete(slices.Clone(worn), i, i+1), ""
	}
	if !mayWear {
		return worn, layerRefused
	}
	return wearLayer(worn, layer, table), ""
}
