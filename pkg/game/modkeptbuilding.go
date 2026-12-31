package game

import (
	"encoding/binary"
	"encoding/json"
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// keptBuilding is a building of a mod that is off, as it stood in its mission.
type keptBuilding struct {
	Mission int                 `json:"mission,omitempty"`
	Mod     string              `json:"mod"`
	Key     string              `json:"key"`
	Name    string              `json:"name,omitempty"`
	Place   sim.LoadedStructure `json:"place"`
	// Goods name the mod things its shop sells.
	Goods []modMarkItem `json:"goods,omitempty"`
}

// keptBuildingOf keeps u, which mission n held.
func keptBuildingOf(g goneClass, u sim.LoadedStructure, n int, items []mapload.ModItem) keptBuilding {
	k := keptBuilding{Mission: n, Mod: g.Mod, Key: g.Key, Name: g.Name, Place: u}
	k.eachGood(func(s *sim.ItemStack) bool {
		s.ObjectID, s.NativeRecord = 0, nil
		if m, ok := mapload.ModItemOf(items, mapload.CodeOf(s.ItemInstance)); ok && !slices.ContainsFunc(k.Goods, func(v modMarkItem) bool { return v.Code == s.Code && v.Own == s.Own }) {
			k.Goods = append(k.Goods, modMarkItem{Code: s.Code, Own: s.Own, Mod: m.Mod, Key: m.Key, MaterialMod: m.MaterialMod, Material: m.Material})
		}
		return true
	})
	return k
}

// eachGood gives each stack of the shop to good and drops it on false.
func (k *keptBuilding) eachGood(good func(*sim.ItemStack) bool) {
	if k.Place.Shop == nil {
		return
	}
	shop := *k.Place.Shop
	for i, shelf := range shop.Shelves {
		shop.Shelves[i] = nil
		for _, s := range shelf {
			if s.Count == 0 || good(&s) {
				shop.Shelves[i] = append(shop.Shelves[i], s)
			}
		}
	}
	k.Place.Shop = &shop
}

// returnBuildings puts back the kept buildings of this mission whose mod is on
// again and answers those that wait. Those of another mission are over.
func (l originalLoad) returnBuildings(kept *keptPart) (left []keptBuilding) {
	if kept == nil {
		return nil
	}
	loss, told := &l.src.mods.loss, countedRows{}
	for _, v := range kept.Buildings {
		if v.Mission != l.src.campaign.mission {
			continue
		}
		if !loss.mods.on[v.Mod] {
			left = append(left, v)
			continue
		}
		g := goneClass{ModClassName: mapload.ModClassName{Mod: v.Mod, Key: v.Key, Name: v.Name}, building: true}
		id, _, held := classNow(tableModContext(l.in.table).BuildingNames, g.ModClassName)
		switch {
		case !held:
			told.add(g.row(ui.ModFateExpired))
		case l.returnBuilding(v, id):
			told.add(g.row(ui.ModFateReturned))
		default:
			told.add(ui.ModMismatchRow{Kind: ui.ModMismatchWaits, What: g.label()})
			left = append(left, v)
		}
	}
	told.tell(&loss.modTownLoss)
	return left
}

// returnBuilding puts v back under its mod's present number kind, bound to its
// place of the map if the map still has it.
func (l originalLoad) returnBuilding(v keptBuilding, kind int) bool {
	loss, ms, w := &l.src.mods.loss, l.ms, l.ms.World
	var gone []modMarkItem
	v.eachGood(func(s *sim.ItemStack) bool {
		i := slices.IndexFunc(v.Goods, func(m modMarkItem) bool { return m.Code == s.Code && m.Own == s.Own })
		if i < 0 {
			return true
		}
		m, ok := v.Goods[i].now(loss.mods.items)
		if ok {
			recodeItem(&s.ItemInstance, m.ItemCode())
		} else {
			gone = append(gone, v.Goods[i])
		}
		return ok
	})
	u := v.Place
	st, s := &u.Structure, &u.Source
	for _, word := range []*uint16{&s.Token0C, &s.Token0E} {
		if *word == uint16(s.Kind) {
			*word = uint16(kind)
		}
	}
	s.Kind = uint8(kind)
	slot := st.UseAmount
	mapload.StructureUseMetadata(st, s.UseKind(), l.in.table)
	if sim.PointerKind(st.Kind) {
		st.UseAmount = slot
	}
	if word := savedStructureWord(s.AuthoredID); s.HasAuthored && (uint64(s.AuthoredIndex) >= uint64(len(ms.Map.Objects)) || word == 0 ||
		ms.Map.Objects[s.AuthoredIndex].Field12 != word || slices.ContainsFunc(w.Structures(), func(o sim.Structure) bool { return o.ID == st.ID })) {
		s.HasAuthored, s.AuthoredIndex = false, 0
	}
	if s.Reference != 0 || !s.HasAuthored {
		s.Reference = l.playerKey(st.Owner)
	}
	id, ok := w.ReturnLoadedStructure(u, l.freeStructureKey(s.SourceKey))
	if !ok {
		return false
	}
	if rootSavedStructure(ms.savedDocument, w, id) != nil {
		w.TakeLoadedStructures([]sim.StructureID{id})
		return false
	}
	for _, m := range gone {
		loss.unheld(m)
	}
	return true
}

// playerKey is the key the records of the save name player slot by, 0 for none.
func (l originalLoad) playerKey(slot uint32) uint32 {
	if l.src.sf != nil {
		for _, p := range l.src.sf.Players {
			if key, ok := p.Field("This"); ok && uint32(p.Slot) == slot {
				return key
			}
		}
	}
	return 0
}

// freeStructureKey is key, or the next one nothing of the mission is known by.
func (l originalLoad) freeStructureKey(key uint32) uint32 {
	raw, err := l.ms.World.MarshalBinary()
	if err != nil {
		return 0
	}
	used := map[uint32]bool{0: true}
	for at := 0; at+4 <= len(raw); at++ {
		used[binary.LittleEndian.Uint32(raw[at:])] = true
	}
	if doc := l.ms.savedDocument.whole(); doc != nil {
		for _, r := range doc.Objects {
			for _, v := range r.Values {
				if v.Name == "Identity" || v.Name == "This" {
					used[v.Value] = true
				}
			}
		}
	}
	for used[key] {
		key += 16
	}
	return key
}

// dropStructureBindings takes the rows that pair the records of doc with the
// buildings of the World out of its actions. Each SAVE writes them anew.
func dropStructureBindings(doc *sav.DocumentData) error {
	raw, held, err := sav.NativeActions(doc.State)
	if err != nil || !held {
		return err
	}
	var rows map[string]json.RawMessage
	if err := json.Unmarshal(raw, &rows); err != nil {
		return err
	}
	delete(rows, "StructureBindings")
	if raw, err = json.Marshal(rows); err != nil {
		return err
	}
	return sav.SetNativeActions(&doc.State, raw)
}

// rootSavedStructure adds the record and the cells of building id to the
// document the next SAVE writes into, which must hold every building.
func rootSavedStructure(state *SnapshotSAVDocument, w *sim.World, id sim.StructureID) error {
	held := state.whole()
	if held == nil || held.World == nil {
		return nil
	}
	doc, err := sav.CloneDocumentData(*held)
	if err != nil {
		return err
	}
	if err := dropStructureBindings(&doc); err != nil {
		return err
	}
	sources, cells, _ := w.SavedStructures()
	i := slices.IndexFunc(sources, func(s sim.SavedStructure) bool { return s.ID == id })
	r := mustNewRecord(savedStructureClass(sources[i].Class))
	mustSetValue(&r, "Identity", sources[i].SourceKey)
	if err := projectSavedStructureRecord(&r, sources[i], w.Structures()[i]); err != nil {
		return err
	}
	doc.Objects = append(doc.Objects, r)
	doc.World.Buildings = append(doc.World.Buildings, archiveIndex(len(doc.Objects)))
	last := make(map[uint16]int, len(doc.World.Cells))
	for at, c := range doc.World.Cells {
		last[c.Cell] = at
	}
	for _, c := range cells {
		if !c.HasStructure || c.ID != id {
			continue
		}
		at, ok := last[c.Cell]
		if !ok {
			at = len(doc.World.Cells)
			doc.World.Cells = append(doc.World.Cells, sav.DocumentCellData{Cell: c.Cell, Cost: c.BaselineCost, Static: c.BaselineStatic})
		}
		doc.World.Cells[at].Building = sources[i].SourceKey
	}
	next, permutation, err := sav.ReindexDocumentData(doc)
	if err != nil {
		return err
	}
	if err := remapSavedSackDocument(state, permutation); err != nil {
		return err
	}
	state.Document = &next
	return nil
}

// seatKeptPart drops what the kept part holds of the run a mission begun anew
// replaces.
func seatKeptPart(c carrierSeat) error {
	if c.r.fresh() && c.r.town != nil {
		c.r.town.kept = c.r.town.kept.ended()
	}
	return nil
}
