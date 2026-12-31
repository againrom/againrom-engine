package game

import (
	"againrom/pkg/savedclass"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

type SnapshotSAVWorldEffects struct {
	Version       uint32
	TokenObjects  []archiveIndex
	SpellNodes    []SnapshotSAVSpellNode
	Areas         []SnapshotSAVArea
	Projectiles   bool
	ProjectileIDs []uint16
	Unavailable   string
}

// The DTO indices are actual archive-object bindings. A Token identity key
// only resolves cell-layer keys after uniqueness has been proved separately.
type SnapshotSAVArea struct {
	ID                      uint32
	ObjectIndex, ChildIndex archiveIndex
}

// importOriginalWorldEffects binds the loaded file's world effects and
// projectiles to the World's drivers. A partial state binds them through the
// document it held, its actors by their exact import origins, and keeps only
// their family. A held document the binder refuses keeps its
// records carried and unbound, as a partial state did before; the LOAD is
// not refused for them, and the load report names the refusal. The binder
// reads the World and writes it only in its two closing imports, so the
// drivers the first import armed are put back when the second refuses, and a
// refused bind leaves the World as it was.
func importOriginalWorldEffects(ms *Mission, table *mapload.Table, src entrySource, held *heldDocument, report *OriginalSaveResume) error {
	state := ms.savedDocument
	if state == nil || state.Document != nil || held == nil || held.doc.World == nil {
		return bindOriginalWorldEffects(ms, table, src, state)
	}
	before := ms.World.SavedWorldEffectDrivers()
	view, err := bindHeldWorldEffects(ms, table, src, state, held)
	if err != nil {
		report.WorldEffectsRefusal = err.Error()
		if restore := ms.World.ImportOriginalWorldEffectDrivers(before); restore != nil {
			return restore
		}
		return nil
	}
	state.LoadedEffects, err = loadedEffectFamily(view)
	return err
}

// heldActors is held's document bound to the World's actors.
func heldActors(ms *Mission, state *SnapshotSAVDocument, held *heldDocument) (*SnapshotSAVDocument, error) {
	actors, _, err := savedActorBindings(ms.World, held.origins)
	if err != nil {
		return nil, err
	}
	sortSavedActors(actors)
	return &SnapshotSAVDocument{Version: state.Version, Document: held.doc, Actors: actors}, nil
}

func bindHeldWorldEffects(ms *Mission, table *mapload.Table, src entrySource, state *SnapshotSAVDocument, held *heldDocument) (*SnapshotSAVDocument, error) {
	view, err := heldActors(ms, state, held)
	if err != nil {
		return nil, err
	}
	// A cloud binds to the cell rows the one motion importer reads. The held
	// document gives it those rows, each slot bound to the actor its key names,
	// and the actors keep the motion the engine built them.
	if err := importSavedActorMotions(ms, view, true); err != nil {
		return nil, err
	}
	if err := bindOriginalWorldEffects(ms, table, src, view); err != nil {
		return nil, err
	}
	// The cell planes of a held document precede its rows, so the import's
	// rewrite of the layered cells' costs falls here (DIV-1842).
	ms.World.RewriteImportedLayerCosts()
	return view, nil
}

// Keep cell order for each active cloud.
func bindCloudCells(world *sim.World, areas []sim.SavedAreaDriver) {
	var layers [len(sim.SavedCellRecord{}.SpellEffects)]map[uint32][]int
	anyCloud := false
	for i, d := range areas {
		if d.Mode != sim.AreaModeCloud || int(d.Layer) >= len(layers) {
			continue
		}
		if layers[d.Layer] == nil {
			layers[d.Layer] = make(map[uint32][]int)
		}
		layer := layers[d.Layer]
		layer[d.Identity] = append(layer[d.Identity], i)
		anyCloud = true
	}
	if !anyCloud {
		return
	}
	for _, c := range world.SavedCellRecords() {
		for layer, identity := range c.SpellEffects {
			for _, i := range layers[layer][identity] {
				areas[i].Cells = append(areas[i].Cells, c.Cell)
			}
		}
	}
}

func bindOriginalWorldEffects(ms *Mission, table *mapload.Table, src entrySource, state *SnapshotSAVDocument) error {
	if state == nil || state.Document == nil {
		return nil
	}
	projectiles := ms.World.SavedProjectiles()
	if len(state.Document.World.Effects) == 0 && len(projectiles.Items) == 0 {
		return nil
	}
	meta := &SnapshotSAVWorldEffects{Version: 1}
	drivers := &sim.SavedWorldEffects{}
	family, err := worldEffectRecords(state.Document)
	if err != nil {
		return err
	}
	for _, index := range family {
		token, err := savedItemToken(&state.Document.Objects[index-1])
		if err != nil {
			return err
		}
		drivers.Tokens = append(drivers.Tokens, token)
		meta.TokenObjects = append(meta.TokenObjects, index)
	}
	incoming := savedDocumentIncoming(state.Document)
	identityCount := map[uint32]int{}
	for _, object := range state.Document.Objects {
		if identity, err := savedStructureValue(&object, "Identity"); err == nil && identity != 0 {
			identityCount[identity]++
		}
	}
	var graph *sim.SavedSpellGraph
	if needsSpellGraph(state.Document) {
		var err error
		graph, err = bindSavedSpellGraph(state, ms.World, meta, drivers)
		if err != nil {
			return err
		}
	}
	var effects []sim.SavedSpellEffect
	if graph == nil && len(state.Document.World.Effects) != 0 {
		effects = ms.World.SavedSpellEffects()
	}
	for root, index := range state.Document.World.Effects {
		if graph != nil {
			break
		}
		object := &state.Document.Objects[index-1]
		if object.Class != savedclass.AreaEffectName || incoming[index] != 1 {
			meta.unavailable("SpellTransport/PointEffect scheduling, PE44 and shared world-effect lifetimes remain unbound")
			continue
		}
		refs, ok := savedObjectRefs(object, "AE44")
		if !ok || len(refs) != 1 || refs[0] == 0 || incoming[refs[0]] != 1 {
			meta.unavailable("AreaEffect has absent/shared payload lifetime")
			continue
		}
		child := &state.Document.Objects[refs[0]-1]
		ref, err := savedStructureValue(object, "Reference")
		if err != nil {
			return err
		}
		childRef, err := savedStructureValue(child, "Reference")
		if err != nil {
			return err
		}
		if ref != 0 || childRef != 0 {
			meta.unavailable("AreaEffect caster/reference lifecycle remains unbound")
			continue
		}
		mode, err := savedStructureValue(object, "T08")
		if err != nil {
			return err
		}
		spell, err := savedStructureValue(object, "T0C")
		if err != nil {
			return err
		}
		identity, err := savedStructureValue(object, "Identity")
		if err != nil {
			return err
		}
		position, err := savedMotionRaw(object, "Block12", 12)
		if err != nil {
			return err
		}
		d := sim.SavedAreaDriver{ID: uint32(root + 1), Root: int32(root), Identity: identity, Key: binary.LittleEndian.Uint16(position), Mode: sim.AreaModeBlast, Spell: uint16(spell), Layer: 255}
		if mode&2 != 0 {
			d.Mode = sim.AreaModeRing
		} else if mode&1 != 0 {
			d.Mode = sim.AreaModeCloud
		}
		// The staged program and the cell layer belong to the row's arm: a
		// second-game row runs a first-game arm under its own id.
		arm := ms.World.SpellArm(d.Spell)
		if d.Mode == sim.AreaModeRing && !sim.AreaArmStaged(arm) {
			meta.unavailable("AreaEffect has no established staged program")
			continue
		}
		if d.Mode == sim.AreaModeCloud {
			layer, known := sim.AreaArmLayer(arm)
			if identity == 0 || identityCount[identity] != 1 {
				meta.unavailable("AreaEffect cloud layer/identity is not uniquely bound")
				continue
			}
			if known {
				d.Layer = layer
			}
		}
		if !sim.AreaArmInert(ms.World.SpellArm(d.Spell)) && !sim.SavedAreaPayloadSupported(ms.World, effects[root].AE44) {
			meta.unavailable("AreaEffect payload application is unbound: EDD48 field bridge or unsupported ordinary effect")
		}
		drivers.Areas = append(drivers.Areas, d)
		meta.Areas = append(meta.Areas, SnapshotSAVArea{ID: d.ID, ObjectIndex: index, ChildIndex: refs[0]})
	}
	if graph == nil {
		bindCloudCells(ms.World, drivers.Areas)
	}
	if len(projectiles.Items) > 0 {
		meta.Projectiles = true
		var definitions *data.Projectiles
		registryTried := false
		runtimeIDs := map[uint32]sim.EntityID{}
		duplicates := map[uint32]bool{}
		for _, binding := range state.Actors {
			if binding.Retired {
				continue
			}
			id, err := savedStructureValue(&state.Document.Objects[binding.ObjectIndex-1], "RuntimeID")
			if err != nil {
				return err
			}
			if existing, exists := runtimeIDs[id]; exists && existing != binding.EntityID {
				duplicates[id] = true
			}
			runtimeIDs[id] = binding.EntityID
		}
		for _, dead := range ms.World.OriginalDeadActors() {
			id := dead.Source.State.RuntimeID
			if id == 0 {
				continue
			}
			if existing, exists := runtimeIDs[id]; exists && existing != dead.ID {
				duplicates[id] = true
			}
			runtimeIDs[id] = dead.ID
		}
		leaves := state.Document.State.LeafIndex()
		for _, p := range projectiles.Items {
			if !completeSavedProjectileRecord(leaves, p.ID) {
				meta.unavailable("projectile constructor-default or ambiguous source leaves remain unbound")
				continue
			}
			if p.Action < 0 || p.Action > 255 || p.Dir < 0 || p.Dir > 255 || p.ActionDir < 0 || p.ActionDir > 255 || p.ActionTarget < 0 || p.ActionTarget > 65535 || p.Picture < 0 || p.ActionPhase < 0 || int64(p.ActionPhase)+int64(p.ActionSegments) >= 2147483647 || p.ActionSegments < 0 || p.ActionSegments > 65535 {
				meta.unavailable("projectile out-of-domain action continuation is unbound")
				continue
			}
			if !registryTried {
				registryTried = true
				if table != nil && table.Projectiles != nil {
					definitions = table.Projectiles
				} else {
					var err error
					definitions, err = loadProjectileRecordsOrAbsent(src)
					if err != nil {
						return err
					}
				}
			}
			d := sim.SavedProjectileDriver{ID: p.ID}
			if definitions == nil {
				// Without the registry a record is armed with no phase count,
				// as the live cast producer builds it from the same install.
				meta.unavailable("projectile phase registry unavailable; continuation is armed without a phase count")
			} else if definition, found := definitions.ByID(p.Picture); found {
				if definition.Phases <= 0 || definition.Phases > 65535 {
					meta.unavailable("projectile registry phase domain is unsupported")
					continue
				}
				d.Phases = uint16(definition.Phases)
			}
			if p.ActionTarget != 0 {
				id, found := runtimeIDs[uint32(p.ActionTarget)]
				if duplicates[uint32(p.ActionTarget)] {
					meta.unavailable("projectile target runtime ID has no unique current actor")
					continue
				}
				if !found {
					id = sim.DetachedProjectileTarget
				}
				d.Target, d.HasTarget = id, true
				_, materialized := ms.World.Entity(id)
				d.TargetDetached = !materialized
			}
			drivers.Projectiles = append(drivers.Projectiles, d)
			meta.ProjectileIDs = append(meta.ProjectileIDs, d.ID)
			// The unbound mark is the original SAV's, the first game's
			// rows, for every save.
			if rules.PictureCapabilityOf(rules.SpellGameFirst, p.Picture).Unbound {
				meta.unavailable(unboundProjectileConsumers)
			}
			meta.unavailable("native removed-target policy retains the last current aim; original target lifetime remains unproved")
			meta.unavailable("projectile direction-sector and target-altitude arithmetic remain unproved; retained direction fields are unchanged")
		}
		slices.Sort(meta.ProjectileIDs)
		slices.SortFunc(drivers.Projectiles, func(a, b sim.SavedProjectileDriver) int { return int(a.ID) - int(b.ID) })
	}
	if len(drivers.Areas)+len(drivers.Projectiles)+len(drivers.Tokens) > 0 || graph != nil {
		if err := ms.World.ImportOriginalWorldEffectDrivers(drivers); err != nil {
			return err
		}
	}
	if graph != nil {
		if err := ms.World.ImportSavedSpellGraph(graph); err != nil {
			return err
		}
	}
	state.WorldEffects = meta
	return nil
}

// loadedEffectFamily keeps of a bound state only its World effect list and
// the records it reaches, renumbered in visit order, with its WorldEffects
// remapped to them. Nil when the state bound no world effect or projectile.
func loadedEffectFamily(state *SnapshotSAVDocument) (*SnapshotSAVDocument, error) {
	if state.WorldEffects == nil {
		return nil, nil
	}
	family, err := worldEffectRecords(state.Document)
	if err != nil {
		return nil, err
	}
	moved := make([]archiveIndex, len(state.Document.Objects)+1)
	for i, index := range family {
		moved[index] = archiveIndex(i + 1)
	}
	doc := &sav.DocumentData{Version: state.Document.Version, FileVersion: state.Document.FileVersion, Game: state.Document.Game, World: &sav.DocumentWorldData{}}
	for _, index := range family {
		r := cloneEffectRecord(state.Document.Objects[index-1])
		for i := range r.RefSlots {
			for j, child := range r.RefSlots[i].Objects {
				r.RefSlots[i].Objects[j] = moved[child]
			}
		}
		doc.Objects = append(doc.Objects, r)
	}
	for _, root := range state.Document.World.Effects {
		doc.World.Effects = append(doc.World.Effects, moved[root])
	}
	out := &SnapshotSAVDocument{Version: state.Version, Document: doc, WorldEffects: state.WorldEffects}
	return out, remapSavedWorldEffects(out, moved)
}

// cloneLoadedEffects copies a partial state's world-effect family; every
// record it holds is one its effect list reaches.
func cloneLoadedEffects(src *SnapshotSAVDocument) (*SnapshotSAVDocument, error) {
	if src == nil {
		return nil, nil
	}
	if src.Version != snapshotSAVDocumentVersion || src.Document == nil || src.Document.World == nil || src.WorldEffects == nil || src.Unavailable != "" || len(src.Actors) != 0 || src.LoadedEffects != nil ||
		src.GroupBindings != nil || src.PlayerRoots != nil || src.PlayerPurses != nil || src.Objects != nil || src.ActorEffects != nil || src.ReferenceMisses != nil {
		return nil, fmt.Errorf("saved SAV world-effect family is invalid")
	}
	meta, err := cloneSavedWorldEffects(src.WorldEffects, src.Document)
	if err != nil {
		return nil, err
	}
	out, err := loadedEffectFamily(&SnapshotSAVDocument{Version: src.Version, Document: src.Document, WorldEffects: meta})
	if err != nil {
		return nil, err
	}
	if out == nil || len(out.Document.Objects) != len(src.Document.Objects) {
		return nil, fmt.Errorf("saved SAV world-effect family holds a record its list does not reach")
	}
	return out, nil
}

// worldEffectSource is the loaded state whose world-effect family a SAVE
// writes: a complete document's own, or the family a partial state kept.
func worldEffectSource(loaded *SnapshotSAVDocument) *SnapshotSAVDocument {
	if loaded != nil && loaded.Document == nil {
		return loaded.LoadedEffects
	}
	return loaded
}

func cloneSavedWorldEffects(src *SnapshotSAVWorldEffects, doc *sav.DocumentData) (*SnapshotSAVWorldEffects, error) {
	if src == nil {
		return nil, nil
	}
	fail := func() (*SnapshotSAVWorldEffects, error) {
		return nil, fmt.Errorf("invalid saved world-effect metadata")
	}
	if src.Version != 1 || doc == nil || doc.World == nil || len(src.Areas) > 0x7fff || len(src.Unavailable) > 4096 || strings.ContainsRune(src.Unavailable, 0) {
		return fail()
	}
	if len(src.TokenObjects) > 65534 {
		return fail()
	}
	tokenSeen := map[archiveIndex]bool{}
	for _, object := range src.TokenObjects {
		if int(object) > len(doc.Objects) || object != 0 && tokenSeen[object] {
			return fail()
		}
		tokenSeen[object] = true
	}
	if len(src.SpellNodes) > 65534 {
		return fail()
	}
	spellSeen := map[archiveIndex]bool{}
	for _, row := range src.SpellNodes {
		if int(row.ObjectIndex) > len(doc.Objects) || int(row.PayloadIndex) > len(doc.Objects) || row.ObjectIndex != 0 && spellSeen[row.ObjectIndex] {
			return fail()
		}
		if row.ObjectIndex != 0 {
			spellSeen[row.ObjectIndex] = true
		}
	}
	if len(src.ProjectileIDs) > 65535 || len(src.ProjectileIDs) > 0 && !src.Projectiles {
		return fail()
	}
	for i, id := range src.ProjectileIDs {
		if i > 0 && src.ProjectileIDs[i-1] >= id {
			return fail()
		}
	}
	incoming := savedDocumentIncoming(doc)
	seen := map[archiveIndex]bool{}
	for i, row := range src.Areas {
		if row.ID == 0 || i > 0 && src.Areas[i-1].ID >= row.ID || int(row.ObjectIndex) > len(doc.Objects) || int(row.ChildIndex) > len(doc.Objects) {
			return fail()
		}
		if row.ObjectIndex == 0 {
			if row.ChildIndex != 0 {
				return fail()
			}
			continue
		}
		if seen[row.ObjectIndex] || len(src.SpellNodes) == 0 && (row.ChildIndex == 0 || seen[row.ChildIndex] || incoming[row.ObjectIndex] != 1 || incoming[row.ChildIndex] != 1) {
			return fail()
		}
		seen[row.ObjectIndex], seen[row.ChildIndex] = true, true
		object := &doc.Objects[row.ObjectIndex-1]
		refs, ok := savedObjectRefs(object, "AE44")
		if object.Class != savedclass.AreaEffectName || len(src.SpellNodes) == 0 && !slices.Contains(doc.World.Effects, row.ObjectIndex) || !ok || !slices.Equal(refs, []archiveIndex{row.ChildIndex}) {
			return fail()
		}
	}
	return savedMetaClone(src)
}

func remapSavedWorldEffects(state *SnapshotSAVDocument, permutation []archiveIndex) error {
	if state.WorldEffects == nil {
		return nil
	}
	for i, object := range state.WorldEffects.TokenObjects {
		if int(object) >= len(permutation) {
			return fmt.Errorf("world effect Token binding is outside permutation")
		}
		state.WorldEffects.TokenObjects[i] = permutation[object]
	}
	for i := range state.WorldEffects.SpellNodes {
		r := &state.WorldEffects.SpellNodes[i]
		for _, index := range []*archiveIndex{&r.ObjectIndex, &r.PayloadIndex} {
			if int(*index) >= len(permutation) || *index != 0 && permutation[*index] == 0 {
				return fmt.Errorf("implicit spell graph retirement")
			}
			*index = permutation[*index]
		}
	}
	for i := range state.WorldEffects.Areas {
		row := &state.WorldEffects.Areas[i]
		for _, index := range []*archiveIndex{&row.ObjectIndex, &row.ChildIndex} {
			if int(*index) >= len(permutation) || *index != 0 && permutation[*index] == 0 {
				return fmt.Errorf("implicit world-effect retirement")
			}
			*index = permutation[*index]
		}
	}
	return nil
}

func validateSavedWorldEffectsWorld(state *SnapshotSAVDocument, world *sim.World) error {
	if state != nil && state.Document == nil && state.LoadedEffects != nil {
		// A partial state's World binds its graph to the family it kept and
		// its projectiles to no record; the SAVE checks the document it
		// writes from both.
		if g := world.SavedSpellGraph(); g != nil && (state.LoadedEffects == nil || len(state.LoadedEffects.WorldEffects.SpellNodes) != len(g.Nodes)) {
			return fmt.Errorf("spell graph document lost")
		}
		return nil
	}
	if err := validateSavedSpellGraph(state, world); err != nil {
		return err
	}
	drivers := world.SavedWorldEffectDrivers()
	// A first-game World holds the driver table from construction; an empty
	// one with no area or projectile binding answers as a World without
	// effects.
	if drivers == nil || len(drivers.Areas)+len(drivers.Projectiles) == 0 && (state == nil || state.WorldEffects == nil || len(state.WorldEffects.Areas)+len(state.WorldEffects.ProjectileIDs) == 0) {
		if state != nil && state.WorldEffects != nil && len(state.WorldEffects.Areas)+len(state.WorldEffects.ProjectileIDs) > 0 &&
			(len(world.SavedSpellEffects()) != 0 || len(world.SavedProjectiles().Items) != 0) {
			return fmt.Errorf("native world-effect drivers lost")
		}
		return nil
	}
	if state == nil && onlyNativeProjectiles(world, drivers) {
		return nil
	}
	if state == nil || state.Document == nil || state.WorldEffects == nil || len(state.WorldEffects.Areas) != len(drivers.Areas) || len(state.WorldEffects.ProjectileIDs) != len(drivers.Projectiles) {
		return fmt.Errorf("native world-effect bindings lost")
	}
	var effects []sim.SavedSpellEffect
	for i, d := range drivers.Areas {
		if i == 0 && world.SavedSpellGraph() != nil {
			break
		}
		row := state.WorldEffects.Areas[i]
		if row.ID != d.ID || (row.ObjectIndex == 0) != (d.Root < 0) {
			return fmt.Errorf("native area identity/retirement differs")
		}
		if d.Root < 0 {
			continue
		}
		if int(d.Root) >= len(state.Document.World.Effects) || state.Document.World.Effects[d.Root] != row.ObjectIndex {
			return fmt.Errorf("native area root order differs")
		}
		if effects == nil {
			effects = world.SavedSpellEffects()
		}
		e := effects[d.Root]
		object := &state.Document.Objects[row.ObjectIndex-1]
		identity, _ := savedStructureValue(object, "Identity")
		spell, _ := savedStructureValue(object, "T0C")
		rawMode, _ := savedStructureValue(object, "T08")
		mode := uint8(sim.AreaModeBlast)
		if rawMode&2 != 0 {
			mode = sim.AreaModeRing
		} else if rawMode&1 != 0 {
			mode = sim.AreaModeCloud
		}
		pos, err := savedMotionRaw(object, "Block12", 12)
		if err != nil || binary.LittleEndian.Uint16(pos) != d.Key || identity != d.Identity || spell != uint32(d.Spell) || mode != d.Mode {
			return fmt.Errorf("native area Token binding differs")
		}
		se40, _ := savedStructureValue(object, "SE40")
		se41, _ := savedStructureValue(object, "SE41")
		if se40 != uint32(e.SE40) || se41 != uint32(e.SE41) {
			return fmt.Errorf("native area common state differs")
		}
		if e.AE44 == nil {
			return fmt.Errorf("native area payload lost")
		}
		child := &state.Document.Objects[row.ChildIndex-1]
		rootRef, err := savedStructureValue(object, "Reference")
		childRef, childErr := savedStructureValue(child, "Reference")
		if err != nil || childErr != nil || rootRef != 0 || childRef != 0 {
			return fmt.Errorf("native area unbound caster/reference introduced")
		}
		if child.Class != e.AE44.Class {
			return fmt.Errorf("native area payload class differs")
		}
		for _, field := range []struct {
			name string
			want uint32
		}{{"E0C", uint32(e.AE44.E0C)}, {"E3C", uint32(e.AE44.E3C)}, {"E3D", uint32(e.AE44.E3D)}, {"E40", e.AE44.E40}} {
			got, err := savedStructureValue(child, field.name)
			if err != nil || got != field.want {
				return fmt.Errorf("native area payload %s differs", field.name)
			}
		}
		if child.Class == savedclass.DirectDamageName {
			block, err := savedMotionRaw(child, "EDD48", 24)
			if err != nil || !slices.Equal(block, e.AE44.DirectDamage[:]) {
				return fmt.Errorf("native area direct payload differs")
			}
		}
		counter, err := savedStructureValue(object, "AE4C")
		if err != nil || counter != uint32(e.AE4C) {
			return fmt.Errorf("native area countdown differs")
		}
		block, err := savedMotionRaw(object, "AE48", 4)
		if err != nil || !slices.Equal(block, e.AE48[:]) {
			return fmt.Errorf("native area stage differs")
		}
	}
	projectiles := world.SavedProjectiles()
	byID := make(map[uint16]*sim.SavedProjectile, len(projectiles.Items))
	for i := range projectiles.Items {
		p := &projectiles.Items[i]
		if byID[p.ID] == nil {
			byID[p.ID] = p
		}
	}
	var structures []sim.Structure
	var bodies []sim.OriginalDeadRecord
	unrecorded := unrecordedUnits(state, world)
	for i, d := range drivers.Projectiles {
		if state.WorldEffects.ProjectileIDs[i] != d.ID {
			return fmt.Errorf("native projectile identity differs")
		}
		if d.Retired || !d.HasTarget {
			continue
		}
		target := byID[d.ID]
		if target == nil {
			return fmt.Errorf("native projectile missing")
		}
		found := false
		if d.TargetStructure {
			// Accept the building's index or its runtime ID.
			if structures == nil {
				structures = world.Structures()
			}
			for _, s := range structures {
				if sim.EntityID(s.ID) != d.Target {
					continue
				}
				id, ok := world.StructureRuntimeID(s.ID)
				found = int32(s.ID) == target.ActionTarget || ok && int32(id) == target.ActionTarget
				break
			}
			if !found {
				return fmt.Errorf("native projectile structure target differs")
			}
			continue
		}
		e, live := world.Entity(d.Target)
		if live && (e.SourceBinding.Class == 0 || e.SourceBinding.RuntimeID == 0 || unrecorded[e.ID]) {
			// A native actor holds no source runtime identity; the writer
			// assigns its wire identity at SAVE and rewrites the leaf. One
			// made since the LOAD holds his own, and has no record here yet.
			found = !d.TargetDetached && sim.ProjectileTargetKey(e) == target.ActionTarget
		}
		for _, a := range state.Actors {
			if found {
				break
			}
			if a.EntityID == d.Target {
				if a.Retired {
					found = d.TargetDetached
					break
				} // bounded tombstone: retain the last aim point
				id, err := savedStructureValue(&state.Document.Objects[a.ObjectIndex-1], "RuntimeID")
				if err == nil && id == uint32(target.ActionTarget) {
					found = true
				}
				break
			}
		}
		if !found {
			if bodies == nil {
				bodies = world.OriginalDeadActors()
			}
			for _, dead := range bodies {
				if dead.ID != d.Target || dead.Source.State.RuntimeID != uint32(target.ActionTarget) {
					continue
				}
				for _, index := range state.Document.DeadActors {
					object := &state.Document.Objects[index-1]
					identity, _ := savedStructureValue(object, "Identity")
					runtime, _ := savedStructureValue(object, "RuntimeID")
					if identity == dead.Source.Identity && (runtime == dead.Current.RuntimeID || runtime == dead.Source.State.RuntimeID) {
						found = true
						break
					}
				}
			}
		}
		if !found && d.TargetDetached {
			found = !live
		}
		if !found {
			return fmt.Errorf("native projectile runtime target differs")
		}
	}
	if state.WorldEffects.Projectiles {
		return validateSavedProjectileDocument(state.Document, projectiles, state.WorldEffects.ProjectileIDs)
	}
	return nil
}

// unboundProjectileConsumers names behaviour the engine does not run for a
// projectile in flight of a listed picture. It describes missing consumers, not
// a missing field: the record itself is written from current state or the
// loaded Document, so it never refuses a save.
const unboundProjectileConsumers = "projectile picture-specific notification, view-slot, quake and chain-link consumers are not bound"

// unboundCarriedWorldEffects marks a World that carries a loaded file's spell
// effects or projectiles with no continuation bound to them.
const unboundCarriedWorldEffects = "legacy native world effects have no current continuation bindings"

// leaveUnboundEffectsOut drops from a SAVE's copy of the World what a LOAD
// without a complete document carried with no continuation: each projectile
// no driver row moves, and the file's spell effects when no spell graph or
// area driver binds them. A partial legacy input whose document did not
// decode binds none; the World's loaded-record carrier names that
// LOAD. Every writer of the document then reads the same effects.
func leaveUnboundEffectsOut(w *sim.World) bool {
	if w.LoadedRecord() != sim.LoadedWithoutDocument {
		return false
	}
	driven := map[uint16]bool{}
	d := w.SavedWorldEffectDrivers()
	if d != nil {
		for _, p := range d.Projectiles {
			driven[p.ID] = true
		}
	}
	store := w.SavedProjectiles()
	store.Items = slices.DeleteFunc(store.Items, func(p sim.SavedProjectile) bool { return !driven[p.ID] })
	store.IDs = slices.DeleteFunc(store.IDs, func(id uint16) bool { return !driven[id] })
	w.SetSavedProjectiles(store)
	if w.SavedSpellGraph() == nil && (d == nil || len(d.Areas) == 0) {
		w.SetSavedSpellEffects(nil)
	}
	return true
}

func (m *SnapshotSAVWorldEffects) unavailable(reason string) {
	if !strings.Contains(m.Unavailable, reason) {
		if m.Unavailable != "" {
			m.Unavailable += "; "
		}
		m.Unavailable += reason
	}
}

// onlyNativeProjectiles reports a world whose only carried effects are records
// this engine released at native actors. No Document binds them, and a world
// written without a Document carries them in its own form.
func onlyNativeProjectiles(world *sim.World, drivers *sim.SavedWorldEffects) bool {
	if len(drivers.Areas) != 0 || world.SavedSpellGraph() != nil {
		return false
	}
	for _, d := range drivers.Projectiles {
		if d.Retired {
			continue
		}
		if !d.HasTarget || d.TargetStructure {
			// A burst record names no target, and a structure is no actor; a
			// loaded record has a Document.
			continue
		}
		e, live := world.Entity(d.Target)
		if d.TargetDetached || !live || e.SourceBinding.Class != 0 {
			return false
		}
	}
	return true
}
