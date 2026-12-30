package game

import (
	"fmt"
	"slices"

	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// currentBodyUnnamed names the objects of a kept body that the World held
// without an identity: positions of its effects, and places of items whose
// own objects had none. The record names them with keys of that SAVE.
type currentBodyUnnamed struct {
	ID      sim.EntityID
	Effects []uint32 `json:",omitempty"`
	Items   []uint32 `json:",omitempty"`
}

// captureDepartedBodies puts in the actions leaf what the records of the
// kept bodies cannot say: the actor as he left the field, and which objects
// the World held unnamed.
func captureDepartedBodies(w *sim.World, a *currentActionData) {
	for _, body := range w.DeadBodies() {
		if body.Body != nil {
			a.DepartedBodies = append(a.DepartedBodies, *body.Body)
		}
		row := currentBodyUnnamed{ID: body.ID}
		for i, effect := range body.Effects {
			if effect.Token.Identity == 0 {
				row.Effects = append(row.Effects, uint32(i))
			}
		}
		eachBodyItem(body, func(place uint32, item sim.ItemInstance) {
			owns := len(item.Effects) != 0 || item.SourceEquipment.Spell.Present
			if _, named := body.ChildrenAt(place); item.NativeRecord != nil && owns && !named {
				row.Items = append(row.Items, place)
			}
		})
		if len(row.Effects)+len(row.Items) != 0 {
			a.UnnamedBodyObjects = append(a.UnnamedBodyObjects, row)
		}
	}
}

// eachBodyItem visits the items of a kept body by place (sim.ItemChildren).
func eachBodyItem(body sim.DeadBody, visit func(place uint32, item sim.ItemInstance)) {
	for slot, item := range sim.Worn(&body.Worn) {
		if !item.Empty() {
			visit(uint32(slot), item)
		}
	}
	for i, st := range body.Carried {
		visit(uint32(sim.EquipSlots+i), st.Instance())
	}
}

func validateDepartedBodies(a *currentActionData) error {
	if len(a.DepartedBodies) > 65535 || len(a.UnnamedBodyObjects) > 65535 {
		return fmt.Errorf("departed bodies exceed their bound")
	}
	for i, e := range a.DepartedBodies {
		if i > 0 && e.ID <= a.DepartedBodies[i-1].ID {
			return fmt.Errorf("departed body %d is out of order", e.ID)
		}
	}
	return nil
}

// deadRecordReader reads kept bodies from the dead actor records of one
// document. The zero policy maps are those of a file with no actions leaf.
type deadRecordReader struct {
	loss    *missionLoss
	doc     *sav.DocumentData
	table   *mapload.Table
	items   map[archiveIndex]currentOwnedObject
	unnamed map[sim.EntityID]currentBodyUnnamed
}

func newDeadRecordReader(doc *sav.DocumentData, a *currentActionData, table *mapload.Table) deadRecordReader {
	r := deadRecordReader{doc: doc, table: table, items: map[archiveIndex]currentOwnedObject{}, unnamed: map[sim.EntityID]currentBodyUnnamed{}}
	for _, row := range a.Ownership {
		if row.Kind == 1 && row.Object != 0 && row.ID == 0 {
			r.items[row.Object] = row
		}
	}
	for _, row := range a.UnnamedBodyObjects {
		r.unnamed[row.ID] = row
	}
	return r
}

// body reads the items and effects of the dead actor record object, in slot,
// container and list order. An object it cannot read stays out of the result.
// effects chooses the effects that are the body's and not live attachments.
func (d deadRecordReader) body(id sim.EntityID, object archiveIndex, effects func(sim.SavedEffectObject) bool) sim.DeadBody {
	out := sim.DeadBody{ID: id}
	if d.doc == nil || object == 0 || int(object) > len(d.doc.Objects) {
		return out
	}
	r := &d.doc.Objects[object-1]
	unnamed := d.unnamed[id]
	read := func(ref archiveIndex, place int) (sim.ItemStack, bool) {
		if ref == 0 {
			return sim.ItemStack{}, false
		}
		row, known := d.items[ref]
		if !known {
			row = currentOwnedObject{Object: ref, Kind: 1, WeightKnown: true, EquipmentKnown: true, NativeRecordKnown: true}
		}
		v, err := readCurrentItem(d.doc, row, d.table)
		if err != nil {
			return sim.ItemStack{}, false
		}
		if v.Value.NativeRecord != nil && !slices.Contains(unnamed.Items, uint32(place)) {
			if children := d.children(ref); len(children.Effects) != 0 || children.Spell != 0 {
				children.Place = uint32(place)
				out.Children = append(out.Children, children)
			}
		}
		if d.loss != nil {
			p := sim.LoadedPlace{Body: true}
			p.Owner.Entity = id
			if place < sim.EquipSlots {
				p.Owner.Slot = uint32(place + 1)
			} else {
				p.Index = uint32(place - sim.EquipSlots)
			}
			d.loss.remember(ref, p)
		}
		return v.Value, true
	}
	equipment, _ := readSavEquipment(r, deadBodyEquipment, savedObjectRefsGetter(r))
	for slot, ref := range sim.Worn(&equipment.Refs) {
		if v, ok := read(ref, slot); ok {
			out.Worn[slot] = v.Instance()
		}
	}
	refs, _ := savedObjectRefs(r, "Inventory")
	for _, ref := range refs {
		if v, ok := read(ref, sim.EquipSlots+len(out.Carried)); ok {
			out.Carried = append(out.Carried, v)
		}
	}
	refs, _ = savedObjectRefs(r, "Effects")
	for _, ref := range refs {
		if ref == 0 || int(ref) > len(d.doc.Objects) {
			continue
		}
		v, err := savedEffectRecord(&d.doc.Objects[ref-1])
		if err != nil || !effects(v) {
			continue
		}
		if slices.Contains(unnamed.Effects, uint32(len(out.Effects))) {
			v.Token.Identity = 0
		}
		out.Effects = append(out.Effects, sim.BodyEffect{Token: v.Token, Value: v.Value, Spell: v.E0C})
	}
	return out
}

// children is the identity of the objects the item record ref owns.
func (d deadRecordReader) children(ref archiveIndex) sim.ItemChildren {
	var out sim.ItemChildren
	r := &d.doc.Objects[ref-1]
	refs, _ := savedObjectRefs(r, "Effects")
	for _, child := range refs {
		if v, err := savedEffectRecord(&d.doc.Objects[child-1]); err == nil {
			out.Effects = append(out.Effects, v.Token)
		}
	}
	if refs, _ = savedObjectRefs(r, "WeaponSpell"); len(refs) == 1 && refs[0] != 0 {
		out.Spell, _ = savedStructureValue(&d.doc.Objects[refs[0]-1], "This")
	}
	return out
}

func everyBodyEffect(sim.SavedEffectObject) bool { return true }

// endedEffect is an effect the timer has ended: no attachment runs it, and
// only a dead body still holds it.
func endedEffect(v sim.SavedEffectObject) bool { return v.Value.Mode&sim.EffectEnded != 0 }

// endedDeadEffect reports whether index is an ended Effect of the dead root
// object.
func endedDeadEffect(doc *sav.DocumentData, object, index archiveIndex) bool {
	if index == 0 || int(index) > len(doc.Objects) || !slices.Contains(doc.DeadActors, object) {
		return false
	}
	v, err := savedEffectRecord(&doc.Objects[index-1])
	return err == nil && endedEffect(v)
}

// deadBodyEffects chooses the effects of the dead record object that the
// kept body holds. A record with no actor on the field gives them all.
func deadBodyEffects(doc *sav.DocumentData, object archiveIndex, field bool, live *liveEffectReader) func(sim.SavedEffectObject) bool {
	if !field {
		return everyBodyEffect
	}
	if _, ok := retainedDeadEffects(doc, object); ok && !live.holds(object) {
		return everyBodyEffect
	}
	return endedEffect
}

// restoreDeadBodies gives the World the kept body of each dead actor record
// of a native save: the actor from the actions leaf, his items and effects
// from the record, which is their only holder.
func restoreDeadBodies(ms *Mission, a *currentActionData, table *mapload.Table) error {
	doc := ms.savedDocument.Document
	reader, live := newDeadRecordReader(doc, a, table), &liveEffectReader{doc: doc}
	departed := map[sim.EntityID]sim.BodyEntity{}
	for _, e := range a.DepartedBodies {
		departed[e.ID] = e
	}
	var rows []sim.DeadBody
	seen := map[sim.EntityID]bool{}
	add := func(id sim.EntityID, object archiveIndex, itemsOnField bool) *sim.DeadBody {
		_, field := ms.World.Entity(id)
		reader.loss = nil
		if !itemsOnField {
			reader.loss = ms.modLoss
		}
		body := reader.body(id, object, deadBodyEffects(doc, object, field, live))
		if itemsOnField {
			body.Worn, body.Carried, body.Children = [sim.EquipSlots]sim.ItemInstance{}, nil, nil
		}
		if e, held := departed[id]; held && !field {
			body.Body = &e
		}
		seen[id] = true
		rows = append(rows, body)
		return &rows[len(rows)-1]
	}
	var rebuild []sim.CurrentTerminalActor
	for _, row := range ms.World.CurrentTerminalActors() {
		if row.LeavesNoBody() || a.Values[row.ID].CurrentTerminal == nil {
			continue
		}
		object, _, err := currentTerminalActionObject(ms.savedDocument, a, row.ID)
		if err != nil {
			return err
		}
		if body := add(row.ID, object, false); body.Body == nil {
			rebuild = append(rebuild, row)
		}
	}
	for _, d := range ms.World.OriginalDeadActors() {
		if object := deadRootOf(doc, d.Source); object != 0 && !seen[d.ID] {
			add(d.ID, object, false)
		}
	}
	for _, b := range a.Bindings {
		if !b.Structure && !b.Missing && !seen[b.ID] && slices.Contains(doc.DeadActors, b.Object) {
			if e, field := ms.World.Entity(b.ID); field && e.Dead() {
				add(b.ID, b.Object, true)
			}
		}
	}
	built, err := constructedDeparted(ms, table, mapload.Difficulty(doc.Head.Difficulty), rebuild)
	if err != nil {
		return err
	}
	for i := range rows {
		if e, ok := built[rows[i].ID]; ok {
			rows[i].Body = &e
		}
	}
	return ms.World.RestoreDeadBodies(rows)
}

// deadRootOf is the dead root of the source's Identity and class, or 0 when
// none or more than one holds it.
func deadRootOf(doc *sav.DocumentData, s sim.OriginalDeadSource) archiveIndex {
	var object archiveIndex
	for _, root := range doc.DeadActors {
		if root == 0 || int(root) > len(doc.Objects) || root == object {
			continue
		}
		r := &doc.Objects[root-1]
		if key, err := savedStructureValue(r, "Identity"); err == nil && key == s.Identity && r.Class == savedActorClass(s.Class) {
			if object != 0 {
				return 0
			}
			object = root
		}
	}
	return object
}

// constructedDeparted builds the bodies of departed actors a save without
// their DepartedBodies holds, as a fresh mission constructs them: from the
// map placement, or from the party member.
func constructedDeparted(ms *Mission, t *mapload.Table, diff mapload.Difficulty, rows []sim.CurrentTerminalActor) (map[sim.EntityID]sim.BodyEntity, error) {
	out := map[sim.EntityID]sim.BodyEntity{}
	if len(rows) == 0 || ms.Map == nil {
		return out, nil
	}
	placed, err := placementActors(ms.Map, t, diff)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		e, ok := placed[row.MapUnitID]
		if row.MapUnitID == 0 {
			if i := slices.Index(ms.Start.IDs, row.ID); i >= 0 && i < len(ms.Party) {
				e, ok = departedMember(ms.Map, t, diff, ms.Party[i])
			}
		}
		if ok {
			e.ID = row.ID
			e.X, e.Y, e.HP, e.Decay = int32(row.Cell&255), int32(row.Cell>>8), row.HP, sim.DecayStage(row.Stage)
			out[row.ID] = sim.BodyEntity(e)
		}
	}
	return out, nil
}

// departedMember constructs a departed party member as a mission start
// constructs him, or nothing when the start cannot.
func departedMember(m *alm.Map, t *mapload.Table, diff mapload.Difficulty, member mapload.PartyMember) (sim.Entity, bool) {
	world, start, err := mapload.StartMission(m, t, diff, []mapload.PartyMember{member})
	if err != nil || len(start.IDs) != 1 {
		return sim.Entity{}, false
	}
	return world.Entity(start.IDs[0])
}

// placementActors constructs the map's placed actors as a fresh mission does,
// keyed by map unit ID. A map unit ID placed twice maps to nothing.
func placementActors(m *alm.Map, t *mapload.Table, diff mapload.Difficulty) (map[uint16]sim.Entity, error) {
	spawn, err := mapload.FromALMWith(m, t, diff)
	if err != nil {
		return nil, fmt.Errorf("dead actor placements: %w", err)
	}
	out, seen := map[uint16]sim.Entity{}, map[uint16]int{}
	for _, e := range spawn.Entities() {
		if e.MapUnitID != 0 {
			seen[e.MapUnitID]++
			out[e.MapUnitID] = e
		}
	}
	for id, n := range seen {
		if n > 1 {
			delete(out, id)
		}
	}
	return out, nil
}

// deadContentHolders are the IDs whose items the kept body holds. Their
// entities hold none, so no live item pass reads either.
func deadContentHolders(w *sim.World) map[sim.EntityID]bool {
	out := map[sim.EntityID]bool{}
	for _, b := range w.DeadBodies() {
		if _, field := w.Entity(b.ID); !field || b.HoldsItems() {
			out[b.ID] = true
		}
	}
	return out
}
