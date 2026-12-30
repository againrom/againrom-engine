package game

import (
	"cmp"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// cityTokenRuntimeID reads the creation-order id at head +12 of a placeable
// head; a token too short to hold it has none (SAV-TOKEN-034, SAV-ID-015).
func cityTokenRuntimeID(token []byte) (uint32, bool) {
	if len(token) < 16 {
		return 0, false
	}
	return binary.LittleEndian.Uint32(token[12:16]), true
}

// cityTokenIdentity reads the identity word at head +29 of a placeable head;
// a token too short to hold it has none (SAV-TOKEN-034).
func cityTokenIdentity(token []byte) (uint32, bool) {
	if len(token) < 33 {
		return 0, false
	}
	return binary.LittleEndian.Uint32(token[29:33]), true
}

// setCityTokenRuntimeID writes the creation-order id of a full head.
func setCityTokenRuntimeID(token []byte, id uint32) {
	binary.LittleEndian.PutUint32(token[12:16], id)
}

// setCityTokenIdentity writes the identity word of a full head.
func setCityTokenIdentity(token []byte, identity uint32) {
	binary.LittleEndian.PutUint32(token[29:33], identity)
}

// cityObjectToken is the placeable head of an object that carries one.
func cityObjectToken(o sav.CityObjectData) []byte {
	switch {
	case o.Unit != nil:
		return o.Unit.Token
	case o.Item != nil:
		return o.Item.Token
	case o.Effect != nil:
		return o.Effect.Token
	}
	return nil
}

// projectCurrentRuntimeIDs writes the runtime-id edges of a SAVE from the
// World: each carried projectile's actiontarget and the selection. Every
// placeable record already holds the id its World object carries; no id is
// renumbered (SAV-1371, DIV-2504).
func projectCurrentRuntimeIDs(doc *sav.DocumentData, s Snapshot) error {
	var w sim.World
	if len(s.World) != 0 {
		if err := w.UnmarshalBinary(s.World); err != nil {
			return err
		}
	}
	actors := map[sim.EntityID]uint32{}
	for _, e := range w.Entities() {
		actors[e.ID] = e.SourceBinding.RuntimeID
	}
	// A body a dead manager holds carries its id there, not on the Entity.
	for _, d := range w.OriginalDeadActors() {
		if actors[d.ID] == 0 {
			actors[d.ID] = d.Current.RuntimeID
		}
	}
	structures := map[sim.EntityID]uint32{}
	if rows, _, present := w.SavedStructures(); present {
		for _, row := range rows {
			structures[sim.EntityID(row.ID)] = row.RuntimeID
		}
	}
	var drivers *sim.SavedWorldEffects
	if len(s.World) != 0 {
		drivers = w.SavedWorldEffectDrivers()
	}
	leaves := doc.State.LeafIndex()
	seenRoots := map[string]bool{}
	for _, record := range doc.State.ValueRecords {
		root, _ := splitStatePath(record.Path)
		if len(root) < 3 || seenRoots[root] || !stateRootMatches(doc.State.RootKind, record.Path, "Prj"+root[3:]) {
			continue
		}
		seenRoots[root] = true
		path := "/Prj" + root[3:] + "/actiontarget"
		i, present, err := leaves.Single(path)
		if err != nil {
			return err
		} else if !present || drivers == nil {
			continue
		}
		id, err := strconv.ParseUint(root[3:], 10, 16)
		if err != nil {
			return err
		}
		for _, d := range drivers.Projectiles {
			if d.ID != uint16(id) || !d.HasTarget || d.TargetDetached {
				continue
			}
			target, found := actors[d.Target]
			if d.TargetStructure {
				target, found = structures[d.Target]
			}
			if !found {
				continue
			}
			doc.State.ValueRecords[i].Value.Int32 = int32(target)
		}
	}
	app := s.ApplicationState
	if _, err := leaves.Patch("/Objects/Selection", func(leaf *sav.CityStateValueData) error {
		if len(leaf.Bytes)%4 != 0 {
			return fmt.Errorf("current selection has a partial runtime ID")
		}
		if app == nil || app.LocalOnly {
			return nil
		}
		for n := 0; n < len(leaf.Bytes)/4 && n < len(app.View.Selection); n++ {
			if id, found := actors[sim.EntityID(app.View.Selection[n])]; found {
				binary.LittleEndian.PutUint32(leaf.Bytes[4*n:], id)
			}
		}
		return nil
	}); err != nil {
		return err
	}
	a, err := readCurrentActions(doc)
	if err != nil || a == nil {
		return err
	}
	for id, value := range a.Values {
		value.RuntimeID = nil
		a.Values[id] = value
	}
	if a.StructureBindings != nil {
		for i := range *a.StructureBindings {
			(*a.StructureBindings)[i].RuntimeID = nil
		}
	}
	return anchorGeneratedRecords(doc, a)
}

// anchorGeneratedRecords stores a in doc with the anchor of each generated
// record as the document now holds it.
func anchorGeneratedRecords(doc *sav.DocumentData, a *currentActionData) error {
	for i := range a.ArchiveCoordinates {
		row := &a.ArchiveCoordinates[i]
		if row.Generated {
			anchor := currentArchiveModeAnchor(&doc.Objects[row.Object-1])
			row.ModeAnchor = &anchor
		}
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return sav.SetNativeActions(&doc.State, raw)
}

// adoptMapRuntimeIDs gives the map-placed objects of a mission file their ids
// in the game that keys them by map id (base is not 0). An older engine gave
// them the allocator's ids, below base; it reports whether it changed any.
// The hero's Player's actors keep theirs: a companion holds the map id of the
// mission he joined in (R2-SESSION-360). So does every actor of a file that
// holds one under its map id's: a low id there is a companion given away.
func adoptMapRuntimeIDs(doc *sav.DocumentData, base uint32) (bool, error) {
	if base == 0 || doc.World == nil {
		return false, nil
	}
	var player uint32
	hero, heroErr := secondTownHeroRecord(*doc)
	if heroErr == nil {
		player, heroErr = savedStructureValue(&doc.Objects[hero-1], "Reference")
	}
	placed := map[int]bool{}
	for _, object := range doc.World.Buildings {
		placed[int(object)-1] = true
	}
	var units []int
	keyed := false
	for i := range doc.Objects {
		if r := &doc.Objects[i]; r.Class == "Unit" || r.Class == "Human" {
			id, _ := savedStructureValue(r, "RuntimeID")
			keyed = keyed || id >= base
			if owner, err := savedStructureValue(r, "Reference"); heroErr == nil && err == nil && owner != player {
				units = append(units, i)
			}
		}
	}
	for _, i := range units {
		placed[i] = !keyed
	}
	keys := map[uint32]uint32{}
	for i := range doc.Objects {
		r := &doc.Objects[i]
		was, err := savedStructureValue(r, "RuntimeID")
		id, idErr := savedStructureValue(r, "T08")
		key := sim.MapRuntimeID(base, id)
		if !placed[i] || err != nil || idErr != nil || was == 0 || was >= base || key == 0 {
			continue
		}
		keys[was] = key
		if err := savedStructureSetValue(r, "RuntimeID", key); err != nil {
			return false, err
		}
	}
	if len(keys) == 0 {
		return false, nil
	}
	if err := renameStateRuntimeIDs(&doc.State, keys); err != nil {
		return false, err
	}
	a, err := readCurrentActions(doc)
	if err != nil {
		return false, err
	}
	if a != nil {
		if err := anchorGeneratedRecords(doc, a); err != nil {
			return false, err
		}
	}
	return true, nil
}

// renameStateRuntimeIDs writes the new id where a state leaf names an object
// by its old one: each entry of the selection and of the numbered groups and
// each projectile's actiontarget (R2-ENGINE-614, R2-SESSION-245).
func renameStateRuntimeIDs(st *sav.DocumentStateData, keys map[uint32]uint32) error {
	renamed := func(id uint32) uint32 {
		if to, found := keys[id]; found {
			return to
		}
		return id
	}
	leaves := st.LeafIndex()
	lists := []string{"/Objects/Selection"}
	for n := range sav.ObjectGroups {
		lists = append(lists, sav.ObjectGroupPath(n))
	}
	for _, path := range lists {
		if _, err := leaves.Patch(path, func(leaf *sav.CityStateValueData) error {
			for n := 0; n+4 <= len(leaf.Bytes); n += 4 {
				binary.LittleEndian.PutUint32(leaf.Bytes[n:], renamed(binary.LittleEndian.Uint32(leaf.Bytes[n:])))
			}
			return nil
		}); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for _, record := range st.ValueRecords {
		root, _ := splitStatePath(record.Path)
		if len(root) < 3 || seen[root] || !stateRootMatches(st.RootKind, record.Path, "Prj"+root[3:]) {
			continue
		}
		seen[root] = true
		if _, err := leaves.Patch("/Prj"+root[3:]+"/actiontarget", func(leaf *sav.CityStateValueData) error {
			leaf.Int32 = int32(renamed(uint32(leaf.Int32)))
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

// mintCityRuntimeID is the runtime id the next Unit of a city document takes:
// the lowest clear bit over the Tokens its objects carry.
func mintCityRuntimeID(objects []sav.CityObjectData) (uint32, error) {
	return mintCityRuntimeIDHolding(objects, nil)
}

// mintCityRuntimeIDHolding also treats the held ids as taken.
func mintCityRuntimeIDHolding(objects []sav.CityObjectData, held []uint32) (uint32, error) {
	set := sim.NewRuntimeIDSet()
	for _, id := range held {
		set.Mark(id)
	}
	for _, o := range objects {
		if id, ok := cityTokenRuntimeID(cityObjectToken(o)); ok {
			set.Mark(id)
		}
	}
	id := set.LowestClear()
	if id == 0 {
		return 0, fmt.Errorf("city document has no free runtime id")
	}
	return id, nil
}

// cityRuntimeIDs is what a town SAVE tells the city constructor about the
// loaded file: the id each bound member keeps and the ids held (SAV-1371).
type cityRuntimeIDs struct {
	kept map[string]uint32
	held []uint32
}

// mint is a member's saved id, else the lowest clear id.
func (r *cityRuntimeIDs) mint(objects []sav.CityObjectData, member mapload.PartyMember) (uint32, error) {
	if r == nil {
		return mintCityRuntimeID(objects)
	}
	if id, ok := r.kept[member.ID]; ok {
		return id, nil
	}
	return mintCityRuntimeIDHolding(objects, r.held)
}

// townRuntimeIDs: each actor the loaded file binds keeps its saved id; those
// and the loaded Item and Effect ids are held before a new member takes the
// lowest clear id (SAV-TOKEN-034, SAV-1474, SAV-1371, MOVE-ID-016).
func townRuntimeIDs(party []mapload.PartyMember, loaded *SnapshotOriginalCity) *cityRuntimeIDs {
	ids := &cityRuntimeIDs{kept: map[string]uint32{}}
	if loaded == nil || loaded.Unavailable != "" {
		return ids
	}
	byIdentity := map[uint32]uint32{}
	for _, o := range loaded.Document.Objects {
		token := cityObjectToken(o)
		id, hasID := cityTokenRuntimeID(token)
		if o.Unit != nil {
			if identity, ok := cityTokenIdentity(token); ok && hasID && cityGraftActorClass(o.Class) {
				byIdentity[identity] = id
			}
		} else if hasID {
			ids.held = append(ids.held, id)
		}
	}
	listed := map[string]bool{}
	for _, p := range party {
		listed[p.ID] = true
	}
	taken, kept := map[uint32]bool{}, keptMembers(party)
	for _, b := range loaded.Bindings {
		id := byIdentity[b.Identity]
		if id != 0 && id <= 0xFFFF && b.PartyID != "" && (!b.SetAside || kept[b.PartyID]) && listed[b.PartyID] && !taken[id] {
			if _, dup := ids.kept[b.PartyID]; !dup {
				ids.kept[b.PartyID] = id
				taken[id] = true
				ids.held = append(ids.held, id)
			}
		}
	}
	return ids
}

// carry gives each member of party the loaded file binds to no id the one he
// holds in the town.
func (r *cityRuntimeIDs) carry(party []mapload.PartyMember, held map[string]uint32) {
	for _, p := range party {
		id := held[p.ID]
		if _, bound := r.kept[p.ID]; id == 0 || bound || slices.Contains(r.held, id) {
			continue
		}
		r.kept[p.ID] = id
		r.held = append(r.held, id)
	}
}

// runtimeIDLoads lists the Token-derived records of a loaded document in
// archive order, the order World LOAD marks their saved ids (SAV-1371).
func runtimeIDLoads(doc *sav.DocumentData, origins []sav.DocumentObjectOrigin) []sim.RuntimeIDLoad {
	if doc == nil {
		return nil
	}
	ordered := slices.Clone(origins)
	slices.SortFunc(ordered, func(a, b sav.DocumentObjectOrigin) int { return cmp.Compare(a.ArchiveIndex, b.ArchiveIndex) })
	var out []sim.RuntimeIDLoad
	for _, origin := range ordered {
		if origin.ObjectIndex == 0 || int(origin.ObjectIndex) > len(doc.Objects) {
			continue
		}
		r := &doc.Objects[origin.ObjectIndex-1]
		if id, err := savedStructureValue(r, "RuntimeID"); err == nil {
			out = append(out, sim.RuntimeIDLoad{Saved: id, Sack: r.Class == "Sack"})
		}
	}
	return out
}

// stateRuntimeOrphans writes the World's orphans into the finished document of
// a mission SAVE where the replay the next LOAD makes of its records would give
// others (SAV-1371). An original file saved as it was loaded states none.
func stateRuntimeOrphans(doc *sav.DocumentData, s Snapshot) error {
	if s.Mission == 0 {
		return nil
	}
	var w sim.World
	if err := w.UnmarshalBinary(s.World); err != nil {
		return err
	}
	decodeWorldCarriers(s, &w)
	origins, err := sav.DocumentOrigins(*doc)
	if err != nil {
		return err
	}
	orphans := w.RuntimeOrphans()
	w.RestoreRuntimeIDs(runtimeIDLoads(doc, origins))
	if slices.Equal(w.RuntimeOrphans(), orphans) {
		return nil
	}
	a, err := readCurrentActions(doc)
	if err != nil || a == nil {
		return err
	}
	if orphans == nil {
		orphans = []uint16{}
	}
	a.RuntimeOrphans = &orphans
	return writeCurrentActions(doc, a)
}

// restoreLoadedRuntimeIDs rebuilds the World's runtime-id allocator from the
// document a LOAD read: a file that states its orphans gives them, and a file
// without them follows its records' replay (SAV-1371).
func restoreLoadedRuntimeIDs(ms *Mission, state *SnapshotSAVDocument, origins []sav.DocumentObjectOrigin, actions *currentActionData) {
	if state == nil || state.Document == nil {
		return
	}
	var actors []sim.ActorRuntimeIDLoad
	for _, b := range state.Actors {
		if b.Retired || b.ObjectIndex == 0 || int(b.ObjectIndex) > len(state.Document.Objects) {
			continue
		}
		if id, err := savedStructureValue(&state.Document.Objects[b.ObjectIndex-1], "RuntimeID"); err == nil {
			actors = append(actors, sim.ActorRuntimeIDLoad{Entity: b.EntityID, Saved: id})
		}
	}
	ms.World.RestoreActorRuntimeIDs(actors)
	if actions != nil && actions.RuntimeOrphans != nil {
		restoreRuntimeOrphans(ms.World, *actions.RuntimeOrphans)
		return
	}
	ms.World.RestoreRuntimeIDs(runtimeIDLoads(state.Document, origins))
}

// restoreRuntimeOrphans gives w the orphans a file states.
func restoreRuntimeOrphans(w *sim.World, ids []uint16) {
	records := make([]sim.RuntimeIDLoad, len(ids))
	for i, id := range ids {
		records[i] = sim.RuntimeIDLoad{Saved: uint32(id)}
	}
	w.RestoreRuntimeIDs(records)
}
