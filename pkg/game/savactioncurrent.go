package game

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

type currentActionBinding struct {
	ID        sim.EntityID
	Structure bool
	Object    archiveIndex
	Missing   bool
}
type currentActionObject struct {
	ID     sim.SavedObjectID
	Object archiveIndex
	Item   *sim.SavedItemObject   `json:",omitempty"`
	Effect *sim.SavedEffectObject `json:",omitempty"`
	Spell  *sim.SavedSpellObject  `json:",omitempty"`
}
type currentGroupContinuation struct {
	Object       archiveIndex
	Inline       uint32
	ID           uint32
	Authored     bool
	RootOnly     bool
	RootSelector uint32
	RootMembers  []sim.EntityID
	// KeylessOwner is the Player key the writer minted for an owner
	// reference the World holds by slot alone. LOAD restores the keyless
	// reference while the file still names that key.
	KeylessOwner uint32 `json:",omitempty"`
	// Uncontained marks an authored Group no current Player held.
	Uncontained bool `json:",omitempty"`
}
type currentNativeArea struct {
	Object archiveIndex
	Policy sim.CurrentAreaPolicy
}
type currentNativeDelivery struct {
	Object archiveIndex
	Policy sim.CurrentDeliveryPolicy
}

const (
	currentCarrierBuildings uint32 = 1 << iota
	currentCarrierCellRecords
	currentCarrierDeadRoots
	currentCarrierDyingOwnerActors
	currentCarrierGroups
	currentCarrierMoverRoutes
	currentCarrierPlayers
	currentCarrierSacks
	currentCarrierSessionBlock
	currentCarrierSpellEffects
	currentCarrierTerrainBlockPlane
	currentCarrierAll = (currentCarrierTerrainBlockPlane << 1) - 1
)

// currentWriterCarriers are the carriers a SAVE builds from a World that holds
// the cell planes, and that LOAD of the written file binds as it binds an
// original's: the Blocks are the World's planes (currentSpatialPlanes) and the
// session block is the World's from its mission start. A town SAVE of an
// install whose Worlds hold the planes records the same bits. The other bits
// stay clear while a part of the carrier is not the World's (DIV-2885).
const currentWriterCarriers = currentCarrierTerrainBlockPlane | currentCarrierSessionBlock

type currentActionData struct {
	LiveSettings         []sim.LiveSetting  `json:",omitempty"`
	State                []currentState     `json:",omitempty"`
	HandSets             []sim.SavedHandSet `json:",omitempty"`
	structureGenerated   map[uint32]bool
	StructureBindings    *[]currentStructureBinding   `json:",omitempty"`
	NativeBasisWires     []currentNativeBasisWire     `json:",omitempty"`
	HeldNativeBasisWires bool                         `json:",omitempty"`
	RemovedNativeBases   []sim.NativeActorBasisRecord `json:",omitempty"`
	// DepartedBodies are the actors of the kept bodies (sim.DeadBody.Body), in
	// ID order. An older save has those of actors with no map unit and no party
	// entry only (constructedDeparted).
	DepartedBodies     []sim.BodyEntity     `json:",omitempty"`
	UnnamedBodyObjects []currentBodyUnnamed `json:",omitempty"`
	// ReuseList accepts earlier saves. A new session starts with an empty
	// list of raised units (R2-ENGINE-7494).
	ReuseList []sim.EntityID `json:",omitempty"`
	// BuildingCasters is the World's caster list; the engine's own document has
	// no list after its Sacks. BuildingCastersWritten says the list was carried:
	// an older save omits it and takes the list the map rebuild gives.
	BuildingCastersWritten bool                 `json:",omitempty"`
	BuildingCasters        []sim.BuildingCaster `json:",omitempty"`
	// DetectorsWritten says a held 0 is the actor's own See invisible radius;
	// an older save omits it (matchCurrentDetectors).
	DetectorsWritten bool `json:",omitempty"`
	// RuntimeOrphans are the World's orphan runtime ids, an empty list too. A
	// save without them follows the file's own replay (stateRuntimeOrphans).
	RuntimeOrphans *[]uint16 `json:",omitempty"`
	// WornSpellsWritten says a worn Weapon of the second game holds its Spell
	// as its equip built it; an older save omits it (matchCurrentWornSpells).
	WornSpellsWritten bool `json:",omitempty"`
	// ItemOperandsWritten: the file's zero item operands are kept.
	ItemOperandsWritten  bool `json:",omitempty"`
	Version              uint32
	WriterCarriers       uint32
	NativeHistoryVersion uint8              `json:",omitempty"`
	WorldMapReturn       *SnapshotMapReturn `json:",omitempty"`
	Bindings             []currentActionBinding
	Objects              []currentActionObject
	Actions              sim.ActionContinuations
	Program              *currentScriptProgram `json:",omitempty"`
	// A terminal body is owned by SAV's dead list. Its dormant action residue
	// remains with that exact root; it never resurrects a ticking Entity.
	Held             []sim.ActorContinuation
	TerminalMotions  []currentTerminalMotion `json:",omitempty"`
	Fog              *currentMissionFog      `json:",omitempty"`
	PendingMessages  []int32                 `json:",omitempty"`
	Options          []PendingGameOption
	Pending          *currentPendingQueue `json:",omitempty"`
	Bolts            []SnapshotSpellBolt
	SpellSounds      []spellSoundCue `json:",omitempty"`
	Heals            []SnapshotHealBurst
	TargetMarks      []SnapshotTargetMark `json:",omitempty"`
	Runs             []SnapshotCastRun
	Animation        []currentAnimationClock `json:",omitempty"`
	DeathAges        []currentDeathAge       `json:",omitempty"`
	Manifest         *currentActorManifest   `json:",omitempty"`
	VisualIdentities []SnapshotVisualIdentity
	VisualNext       sim.EntityID
	GroupTag         uint32
	Groups           []currentGroupContinuation
	GroupHighWater   uint32
	// GroupsConstructed states that the World held the registry its mission
	// start constructed, as play changed it (sim.World.GroupsConstructed).
	GroupsConstructed bool `json:",omitempty"`
	// GroupsNative states that the registry carries an older engine's native
	// Group records (sim.World.GroupsNative).
	GroupsNative       bool                          `json:",omitempty"`
	GroupPlayers       *bool                         `json:",omitempty"`
	GroupFormations    *bool                         `json:",omitempty"`
	GroupParticipants  *bool                         `json:",omitempty"`
	PlayerIdentities   *[]currentPlayerIdentity      `json:",omitempty"`
	DepartedCharacters []uint32                      `json:",omitempty"`
	AbsentPlayers      []currentAbsentPlayer         `json:",omitempty"`
	ArchiveCoordinates []currentArchiveCoordinate    `json:",omitempty"`
	ActorGroups        []currentActorGroupCoordinate `json:",omitempty"`
	PlayerSlots        []currentPlayerSlot           `json:",omitempty"`
	// AbsentSessionHead is a mark of an older engine SAV whose World held no
	// session head. LOAD binds the head the file holds and does not read it.
	AbsentSessionHead []byte              `json:",omitempty"`
	AbsentCellTails   currentCellAbsence  `json:",omitempty"`
	AbsentCellRecords currentCellAbsence  `json:",omitempty"`
	AbsentMotionCells currentCellAbsence  `json:",omitempty"`
	AbsentBlocks      currentBlockAbsence `json:",omitempty"`
	// AbsentDiaries is a mark of an older engine SAV whose World held no such
	// Diary. LOAD binds the Diary the file holds and does not read it.
	AbsentDiaries   []currentAbsentDiary    `json:",omitempty"`
	AbsentCellSacks []currentAbsentCellSack `json:",omitempty"`
	// AbsentStructureCells are the file's cells for which a World without cell
	// planes holds no baseline row. LOAD makes it none.
	AbsentStructureCells []currentAbsentStructureCell `json:",omitempty"`
	CellCosts            []sim.CurrentCellCost
	CellPlaneResidue     currentCellPlaneResidues `json:",omitempty"`
	SpellCasters         []currentSpellCaster
	WorldEffectTokens    []currentWorldEffectToken        `json:",omitempty"`
	ProjectileOwners     []sim.ProjectileOwner            `json:",omitempty"`
	EffectWidths         []currentEffectWidth             `json:",omitempty"`
	Values               map[sim.EntityID]sim.ActorValues `json:",omitempty"`
	Policy               *sim.CurrentWorldPolicy          `json:",omitempty"`
	Party                []currentPartyMember             `json:",omitempty"`
	Roster               []currentPartyMember             `json:",omitempty"`
	Inventory            *currentObjectGraph              `json:",omitempty"`
	Ownership            []currentOwnedObject             `json:",omitempty"`
	NativeAreas          []currentNativeArea              `json:",omitempty"`
	NativeDeliveries     []currentNativeDelivery          `json:",omitempty"`
	Session              *currentSessionData              `json:",omitempty"`
	Town                 *currentTownRows                 `json:",omitempty"`
	Mission              *currentMissionRows              `json:",omitempty"`
	// Residue holds each keyed residue carrier's rows under its name.
	Residue map[string]json.RawMessage `json:",omitempty"`
}

func writeCurrentActions(doc *sav.DocumentData, a *currentActionData) error {
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return sav.SetNativeActions(&doc.State, b)
}

func readCurrentActions(doc *sav.DocumentData) (*currentActionData, error) {
	if doc == nil {
		return nil, nil
	}
	b, present, err := sav.NativeActions(doc.State)
	if err != nil || !present {
		return nil, err
	}
	decoded, err := decodeCurrentActions(b)
	if err != nil {
		return nil, err
	}
	a := *decoded
	if a.Version > 1 || a.NativeHistoryVersion > 1 {
		return nil, newerSave(fmt.Errorf("current action version %d/%d is newer than this build", a.Version, a.NativeHistoryVersion))
	}
	if a.Version != 1 || len(a.State) > 1<<20 || len(a.Bindings) > 131072 || len(a.Actions.Actors) > 32767 || len(a.CellCosts) > 65536 || len(a.SpellCasters) > 65534 || len(a.AbsentStructureCells) > 65536 || len(a.WorldEffectTokens) > 65534 {
		return nil, fmt.Errorf("current action version/population is invalid")
	}
	if a.WriterCarriers & ^currentCarrierAll != 0 {
		return nil, newerSave(fmt.Errorf("current action writer carriers contain unknown bits"))
	}
	if err := validateDepartedBodies(&a); err != nil {
		return nil, err
	}
	if a.Program != nil && (doc.World == nil || a.Policy == nil) {
		return nil, fmt.Errorf("current script program lacks world/register policy")
	}
	if err := matchCurrentNativeBasis(doc, &a); err != nil {
		return nil, err
	}
	if p := a.WorldMapReturn; p != nil && (doc.Head.Mission != 0 || p.Mission <= 0 || p.Shown < 0) {
		return nil, fmt.Errorf("current world-map return is invalid")
	}
	if _, err := matchingCurrentEffectWidths(doc, a.EffectWidths); err != nil {
		return nil, err
	}
	if len(a.EffectWidths) != 0 && a.Values == nil {
		return nil, fmt.Errorf("current effect widths lack actor values")
	}
	if _, err := matchingCurrentPlaneResidue(doc, a.CellPlaneResidue); err != nil {
		return nil, err
	}
	if (a.GroupPlayers == nil) != (a.GroupFormations == nil) || a.GroupPlayers != nil && (a.Groups == nil || *a.GroupFormations && !*a.GroupPlayers) {
		return nil, fmt.Errorf("current Group carrier presence is incomplete or conflicting")
	}
	if a.GroupParticipants != nil && a.GroupPlayers == nil && a.PlayerIdentities == nil {
		return nil, fmt.Errorf("current Participant presence lacks exact Player identities")
	}
	if err := validateCurrentSession(a.Session); err != nil {
		return nil, err
	}
	if err := validateCurrentCarrierAbsence(doc, &a); err != nil {
		return nil, err
	}
	if err := validateCurrentAbsentPlayers(doc, &a); err != nil {
		return nil, err
	}
	if err := validateCurrentArchiveCoordinates(doc, &a); err != nil {
		return nil, err
	}
	if err := validateCurrentStructureBindings(doc, &a); err != nil {
		return nil, err
	}
	if err := validateCurrentActorManifest(&a); err != nil {
		return nil, err
	}
	if err := validateResidueCarriers(&a); err != nil {
		return nil, err
	}
	actorBindings := make(map[sim.EntityID]bool, len(a.Bindings))
	for _, binding := range a.Bindings {
		if !binding.Structure {
			actorBindings[binding.ID] = true
		}
	}
	if err := checkResidueActorBindings(&a, actorBindings); err != nil {
		return nil, err
	}
	return &a, nil
}

func validateCurrentDepartedCharacters(rows []uint32) error {
	if len(rows) > 131072 {
		return fmt.Errorf("current departed character population is invalid")
	}
	seen := make(map[uint32]bool, len(rows))
	for _, id := range rows {
		if seen[id] {
			return fmt.Errorf("current departed character identity is repeated")
		}
		seen[id] = true
	}
	return nil
}

func restoreCurrentDepartedCharacters(mw *mapWorld, rows []uint32, identities map[sim.EntityID]sim.EntityID) error {
	if len(rows) == 0 {
		return nil
	}
	if mw == nil || mw.mission == nil {
		return fmt.Errorf("current departed characters lack a mission")
	}
	guarded := make(map[sim.EntityID]bool, len(mw.mission.guarded))
	for _, id := range mw.mission.guarded {
		guarded[id] = true
	}
	seen := make(map[sim.EntityID]bool, len(rows))
	resolved := make([]sim.EntityID, 0, len(rows))
	for _, raw := range rows {
		old := sim.EntityID(raw)
		id, ok := identities[old]
		if !ok {
			return fmt.Errorf("current departed character %d lacks an actor binding", old)
		}
		if !guarded[id] {
			return fmt.Errorf("current departed character %d is not guarded", id)
		}
		if seen[id] {
			return fmt.Errorf("current departed character identity is repeated")
		}
		seen[id] = true
		resolved = append(resolved, id)
	}
	if mw.mission.departed == nil {
		mw.mission.departed = make(map[sim.EntityID]bool)
	}
	for _, id := range resolved {
		mw.mission.departed[id] = true
	}
	return nil
}

// currentTypedIdentityIndex resolves a key within its record class.
// currentStructureObjects is each live structure's Document object. A world
// created by the engine can hold live structures before it has any imported
// SavedStructures provenance; currentSpatial writes those structures to
// World.Buildings in the world's stable structure order.
func currentStructureObjects(doc *sav.DocumentData, w *sim.World) (map[sim.EntityID]archiveIndex, error) {
	byStructure := map[sim.EntityID]archiveIndex{}
	structures, _, _ := w.SavedStructures()
	for _, v := range structures {
		index, err := currentTypedIdentityIndex(doc, savedStructureClass(v.Class), v.SourceKey)
		if err != nil {
			return nil, err
		}
		byStructure[sim.EntityID(v.ID)] = index
	}
	for i, v := range w.Structures() {
		if _, ok := byStructure[sim.EntityID(v.ID)]; ok || doc.World == nil || i >= len(doc.World.Buildings) {
			continue
		}
		byStructure[sim.EntityID(v.ID)] = doc.World.Buildings[i]
	}
	return byStructure, nil
}

func currentTypedIdentityIndex(doc *sav.DocumentData, class string, key uint32) (archiveIndex, error) {
	if key == 0 {
		return 0, nil
	}
	if doc == nil || class == "" {
		return 0, fmt.Errorf("current typed identity %#x lacks an expected SAV class", key)
	}
	var index archiveIndex
	for i, record := range doc.Objects {
		if record.Class != class {
			continue
		}
		for _, value := range record.Values {
			if (value.Name != "Identity" && value.Name != "This") || value.Value != key {
				continue
			}
			if index != 0 && index != archiveIndex(i+1) {
				return 0, fmt.Errorf("current SAV identity %#x is ambiguous within class %s", key, class)
			}
			index = archiveIndex(i + 1)
		}
	}
	return index, nil
}

func sourceActorDocumentClass(class uint8) string {
	switch class {
	case 1, sim.GeneratedUnitBinding:
		return "Unit"
	case 2, sim.GeneratedHumanBinding:
		return "Human"
	case 3:
		return "Humanoid"
	default:
		return ""
	}
}

// Bind to the current archive before further graph projection. The format
// layer relocates these addresses with every reindex/retirement; final key
// completion is independent. Constructor objects may still have a zero wire key.
func projectCurrentActions(doc *sav.DocumentData, state *SnapshotSAVDocument, w *sim.World, s Snapshot, table *mapload.Table, captured ...sim.CurrentWorldPolicy) error {
	a := currentActionData{HandSets: w.SavedHandSets(), Version: 1, Actions: w.Actions(), RemovedNativeBases: w.RemovedNativeActorBases()}
	if err := a.captureLive(w); err != nil {
		return err
	}
	captureDepartedBodies(w, &a)
	if _, held := w.SavedCellPlanes(); held {
		a.WriterCarriers = currentWriterCarriers
	}
	a.Program = captureCurrentScriptProgram(w)
	if _, err := a.Program.compile(); err != nil {
		return err
	}
	policy := w.CurrentPolicy()
	if len(captured) != 0 {
		policy = captured[0]
	}
	base := sim.Terrain{}
	if s.terrainBase != nil {
		base = *s.terrainBase
	}
	policy.KeepTerrainDeviations(base, w.Bounds())
	a.Policy = &policy
	a.Values = make(map[sim.EntityID]sim.ActorValues)
	for _, e := range w.Entities() {
		v := e.Values()
		v.Widths = append(v.Widths, nativeNumbers(w, e, table)...)
		if policy.GroupCarrier || e.CorpseRemoved() {
			group := e.Group
			v.NativeGroup = &group
		}
		a.Values[e.ID] = v
	}
	for _, dead := range w.OriginalDeadActors() {
		if dead.Source.MapUnitID != 0 || dead.Current.Stage < 2 || dead.Current.Stage >= 5 ||
			dead.Source.State.Stage != dead.Current.Stage || dead.Source.State.HP == dead.Current.HP {
			continue
		}
		value := a.Values[dead.ID]
		value.DeadSourceHealth = &sim.ActorDeadSourceHealth{Wire: dead.Current.HP, Value: dead.Source.State.HP}
		a.Values[dead.ID] = value
	}
	if err := captureCurrentTerminalValues(w, &a); err != nil {
		return err
	}
	a.DetectorsWritten = table != nil
	a.WornSpellsWritten = w.NativeMovers()
	a.BuildingCastersWritten = w.SavesBuildingCasters()
	if a.BuildingCastersWritten {
		a.BuildingCasters = w.BuildingCasters()
	}
	var objectErr error
	a.Inventory, a.Ownership, objectErr = captureCurrentObjects(state, w)
	if objectErr != nil {
		return objectErr
	}
	markWideItems(doc.Objects, a.Ownership, table)
	a.Actions.Reservations = sim.ActionReservations{}
	for i, id := range s.CurrentPartyIDs {
		if i < len(s.Party) {
			a.Party = append(a.Party, captureCurrentParty(id, s.Party[i]))
		}
	}
	for id, p := range s.CurrentRoster {
		a.Roster = append(a.Roster, captureCurrentParty(id, p))
	}
	slices.SortFunc(a.Roster, func(x, y currentPartyMember) int { return int(x.Entity) - int(y.Entity) })
	groups, _, hasGroups := w.SavedGroups()
	if err := captureCurrentPlayerIdentities(state, w, &a); err != nil {
		return err
	}
	if hasGroups && state.GroupBindings != nil {
		_, players := w.SavedGroupPlayers()
		_, formations := w.SavedPlayerFormations()
		a.GroupPlayers, a.GroupFormations = &players, &formations
		_, participants := w.PlayerParticipants()
		a.GroupParticipants = &participants
		a.Groups = make([]currentGroupContinuation, 0, len(groups))
		a.GroupHighWater = w.GroupHighWater()
		a.GroupsConstructed, a.GroupsNative = w.GroupsConstructed(), w.GroupsNative()
		for _, g := range groups {
			found := false
			for _, b := range state.GroupBindings.Groups {
				if b.ID == g.ID && !b.RootOnly {
					row := currentGroupContinuation{Object: b.PlayerObject, Inline: b.InlineIndex, ID: g.ID, Authored: g.Authored, Uncontained: players && g.Authored && g.ContainerID == 0}
					if !g.Authored && g.Owner.Class == 1 && g.Owner.Key == 0 && g.Owner.Archive == 0 && b.Owner.Class == 1 {
						row.KeylessOwner = b.Owner.Key
					}
					a.Groups = append(a.Groups, row)
					found = true
					break
				}
			}
			if !found && state.GroupBindings.Unavailable != "" {
				continue // a Group the roster left out
			}
			if !found {
				return fmt.Errorf("current Group lost its exact binding")
			}
		}
		for _, b := range state.GroupBindings.Groups {
			if b.RootOnly {
				if err := validateActorRootGroup(doc, b); err != nil {
					return err
				}
				r := &doc.Objects[b.PlayerObject-1].Groups[b.InlineIndex]
				selector, err := savedStructureValue(r, "G1C")
				if err != nil {
					return err
				}
				row := currentGroupContinuation{Object: b.PlayerObject, Inline: b.InlineIndex, ID: b.ID, RootOnly: true, RootSelector: selector}
				refs, _ := savedObjectRefs(r, "Actors")
				for _, object := range refs {
					found := false
					for _, actor := range state.Actors {
						if actor.ObjectIndex == object && !actor.Retired {
							row.RootMembers = append(row.RootMembers, actor.EntityID)
							found = true
							break
						}
					}
					if !found {
						return fmt.Errorf("current actor root lacks a live member binding")
					}
				}
				a.Groups = append(a.Groups, row)
			}
		}
	}
	seenIdentity := map[uint32]archiveIndex{}
	for i, r := range doc.Objects {
		for _, v := range r.Values {
			if (v.Name != "Identity" && v.Name != "This") || v.Value == 0 {
				continue
			}
			if seenIdentity[v.Value] != 0 {
				return fmt.Errorf("current action object identity is ambiguous")
			}
			seenIdentity[v.Value] = archiveIndex(i + 1)
		}
	}
	terminal := map[sim.EntityID]bool{}
	for _, e := range w.Entities() {
		terminal[e.ID] = !e.Alive() && e.CorpseRemoved()
	}
	byActor := map[sim.EntityID]archiveIndex{}
	for _, b := range state.Actors {
		if !b.Retired {
			if b.ObjectIndex == 0 || int(b.ObjectIndex) > len(doc.Objects) {
				return fmt.Errorf("current action actor lost its object")
			}
			byActor[b.EntityID] = b.ObjectIndex
		}
	}
	terminalBindings, err := currentTerminalActorBindings(state, w)
	if err != nil {
		return err
	}
	for id, object := range terminalBindings {
		if object == 0 || int(object) > len(doc.Objects) {
			return fmt.Errorf("current terminal actor %d has no exact object", id)
		}
		if old, ok := byActor[id]; ok && old != object {
			return fmt.Errorf("current terminal actor %d conflicts with object %d", id, old)
		}
		byActor[id] = object
	}
	// An already imported held body has no ticking action producer. Retain its
	// own last residue by the exact current dead-root key, after current state.
	previous, err := readCurrentActions(state.Document)
	if err != nil {
		return err
	}
	byStructure, err := currentStructureObjects(doc, w)
	if err != nil {
		return err
	}
	for _, dead := range w.OriginalDeadActors() {
		if dead.Current.Stage >= 2 {
			class := sourceActorDocumentClass(dead.Source.Class)
			if class == "" {
				return fmt.Errorf("current action dead actor %d has no SAV class binding", dead.ID)
			}
			index, err := currentTypedIdentityIndex(doc, class, dead.Source.Identity)
			if err != nil {
				return err
			}
			byActor[dead.ID] = index
		}
	}
	if err := writeResidueCarriers(residueProjection{r: s.Residue, s: s, w: w, a: &a, actors: byActor, structures: byStructure}); err != nil {
		return err
	}
	if err := validateResidueCarriers(&a); err != nil {
		return err
	}
	// An inert body's old endpoints use the old carrier's local labels. Resolve
	// every one through its bound object before assigning this save's labels.
	// Missing endpoints get distinct local labels without mutating the World.
	oldLabels := map[[2]uint32]sim.EntityID{}
	nextLabel := sim.EntityID(0)
	for id := range byActor {
		if id >= nextLabel {
			nextLabel = id + 1
		}
	}
	for id := range byStructure {
		if id >= nextLabel {
			nextLabel = id + 1
		}
	}
	oldRef := func(id sim.EntityID, structure bool) (sim.EntityID, error) {
		kind := uint32(0)
		if structure {
			kind = 1
		}
		label := [2]uint32{kind, uint32(id)}
		if v, ok := oldLabels[label]; ok {
			return v, nil
		}
		for _, binding := range previous.Bindings {
			if binding.ID != id || binding.Structure != structure {
				continue
			}
			current := byActor
			if structure {
				current = byStructure
			}
			if !binding.Missing && binding.Object > 0 && int(binding.Object) <= len(state.Document.Objects) {
				prior := &state.Document.Objects[binding.Object-1]
				key, e := savedStructureValue(prior, "Identity")
				if e != nil {
					return 0, e
				}
				currentIndex, e := currentTypedIdentityIndex(doc, prior.Class, key)
				if e != nil {
					return 0, e
				}
				for candidate, index := range current {
					if index != 0 && index == currentIndex {
						oldLabels[label] = candidate
						return candidate, nil
					}
				}
			}
			if nextLabel == 0 {
				return 0, fmt.Errorf("current action local label namespace exhausted")
			}
			v := nextLabel
			nextLabel++
			oldLabels[label] = v
			return v, nil
		}
		return 0, fmt.Errorf("held action endpoint lacks its previous binding")
	}
	for _, dead := range w.OriginalDeadActors() {
		if dead.Current.Stage < 2 {
			continue
		}
		index := byActor[dead.ID]
		if index == 0 {
			return fmt.Errorf("held action body lost its SAV root")
		}
		byActor[dead.ID] = index
		if previous == nil || terminal[dead.ID] {
			continue
		}
		for _, v := range previous.Held {
			for _, binding := range previous.Bindings {
				if binding.Structure || binding.ID != v.Entity || binding.Object == 0 || int(binding.Object) > len(state.Document.Objects) {
					continue
				}
				key, e := savedStructureValue(&state.Document.Objects[binding.Object-1], "Identity")
				if e == nil && key == dead.Source.Identity {
					copy := sim.ActionContinuations{Actors: []sim.ActorContinuation{v}}
					if err := copy.RemapActors(oldRef); err != nil {
						return err
					}
					a.Held = append(a.Held, copy.Actors[0])
				}
			}
		}
	}
	type typed struct {
		id        sim.EntityID
		structure bool
	}
	seen := map[typed]bool{}
	ref := func(id sim.EntityID, structure bool) (sim.EntityID, error) {
		k := typed{id, structure}
		if seen[k] {
			return id, nil
		}
		seen[k] = true
		index := byActor[id]
		if structure {
			index = byStructure[id]
		}
		a.Bindings = append(a.Bindings, currentActionBinding{ID: id, Structure: structure, Object: index, Missing: index == 0})
		return id, nil
	}
	for _, tail := range a.Inventory.PackTails {
		if _, err := ref(tail.Entity, false); err != nil {
			return err
		}
	}
	if err := a.Actions.RemapActors(ref); err != nil {
		return err
	}
	if err := a.Program.remap(ref); err != nil {
		return err
	}
	if err := bindResidueActors(&a, true, ref); err != nil {
		return err
	}
	for _, body := range w.OriginalDeadActors() {
		if _, err := ref(body.ID, false); err != nil {
			return err
		}
	}
	// Terminal actors are reached only through Values. Visiting it in ascending
	// ID keeps one state's Bindings in one order (DIV-1501).
	for _, id := range slices.Sorted(maps.Keys(a.Values)) {
		if _, err := ref(id, false); err != nil {
			return err
		}
	}
	if registry := w.SavedObjects(); registry != nil {
		var owners []sim.SavedObjectOwner
		for _, container := range registry.Containers {
			owners = append(owners, container.Owner)
		}
		for _, root := range registry.ItemRoots {
			owners = append(owners, root.Owner)
		}
		for _, root := range registry.BookRoots {
			if _, err := ref(root.Entity, false); err != nil {
				return err
			}
		}
		for _, owner := range owners {
			if owner.Kind == sim.SavedOwnerActorPack || owner.Kind == sim.SavedOwnerActorWorn {
				if _, err := ref(owner.Entity, false); err != nil {
					return err
				}
			}
		}
	}
	for _, p := range append(slices.Clone(a.Party), a.Roster...) {
		if _, err := ref(p.Entity, false); err != nil {
			return err
		}
	}
	if err := (&sim.ActionContinuations{Actors: a.Held}).RemapActors(ref); err != nil {
		return err
	}
	if err := bindResidueActors(&a, false, ref); err != nil {
		return err
	}
	for _, v := range a.Actions.Actors {
		if byActor[v.Entity] == 0 {
			return fmt.Errorf("current action actor has no exact document binding")
		}
	}
	for _, area := range w.CellEffects() {
		if area.HasCaster {
			if _, err := ref(area.Caster, false); err != nil {
				return err
			}
		}
	}
	for _, d := range w.NativeSpellDeliverySaveStates() {
		if d.HasCaster {
			if _, err := ref(d.Caster, false); err != nil {
				return err
			}
		}
		if d.HasTarget {
			if _, err := ref(d.Target, false); err != nil {
				return err
			}
		}
		if d.Policy.Structure != nil {
			if _, err := ref(*d.Policy.Structure, true); err != nil {
				return err
			}
		}
	}
	if state.Objects != nil {
		objectIndices := savedObjectIndices(state.Objects)
		children := map[sim.SavedObjectID]bool{}
		for _, r := range a.Actions.Reservations.Effects {
			children[r.ID] = true
		}
		for _, r := range a.Actions.Reservations.Spells {
			children[r.ID] = true
		}
		for id := range children {
			index := objectIndices[id]
			if index == 0 {
				continue
			}
			if int(index) > len(doc.Objects) {
				return fmt.Errorf("current reserved object has no archive binding")
			}
			a.Objects = append(a.Objects, currentActionObject{ID: id, Object: index})
		}
		slices.SortFunc(a.Objects, func(x, y currentActionObject) int {
			if x.ID < y.ID {
				return -1
			}
			if x.ID > y.ID {
				return 1
			}
			return 0
		})
	}
	if g := w.SavedSpellGraph(); g != nil && state.WorldEffects != nil {
		for i, n := range g.Nodes {
			if !n.Retired && n.HasCaster {
				if i >= len(state.WorldEffects.SpellNodes) {
					return fmt.Errorf("current spell caster lost its node binding")
				}
				a.SpellCasters = append(a.SpellCasters, currentSpellCaster{Object: state.WorldEffects.SpellNodes[i].ObjectIndex, Caster: byActor[n.Caster]})
			}
		}
	}
	a.Manifest, err = captureCurrentActorManifest(doc, state, w, s.ActorManifest)
	if err != nil {
		return err
	}
	projectCurrentHiredNames(doc, &a, table)
	if err := bindCurrentPartyRecords(&a, doc); err != nil {
		return err
	}
	if err := stripCurrentPartyValues(&a, w, table); err != nil {
		return err
	}
	if err := bindCurrentBookPolicies(doc, state, &a); err != nil {
		return err
	}
	if err := projectCurrentPlayerSlots(doc, &a, w); err != nil {
		return err
	}
	if err := captureCurrentAbsentPlayers(doc, state, &a); err != nil {
		return err
	}
	if err := captureCurrentArchiveCoordinates(doc, state, w, &a); err != nil {
		return err
	}
	if err := captureCurrentStructureBindings(doc, w, &a); err != nil {
		return err
	}
	captureCurrentManaReserves(doc, state, w, &a)
	if err := captureCurrentDead(doc, state, w, &a); err != nil {
		return err
	}
	if err := captureCurrentTerminalMotions(w, &a); err != nil {
		return err
	}
	if err := captureCurrentEffectWidths(doc, state, w, &a); err != nil {
		return err
	}
	if err := captureCurrentWorldEffectTokens(state, w, &a); err != nil {
		return err
	}
	a.ProjectileOwners = w.ProjectileOwners()
	if err := captureCurrentNativeBasis(doc, &a); err != nil {
		return err
	}
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return sav.SetNativeActions(&doc.State, b)
}

func resolveCurrentActions(ms *Mission, a *currentActionData) (map[sim.EntityID]sim.EntityID, error) {
	state := ms.savedDocument
	actors := map[archiveIndex]sim.EntityID{}
	for _, b := range state.Actors {
		if !b.Retired {
			actors[b.ObjectIndex] = b.EntityID
		}
	}
	for _, dead := range ms.World.OriginalDeadActors() {
		class := sourceActorDocumentClass(dead.Source.Class)
		object, err := currentTypedIdentityIndex(state.Document, class, dead.Source.Identity)
		if err != nil {
			return nil, err
		}
		if object != 0 {
			actors[object] = dead.ID
		}
	}
	terminal, err := currentTerminalActorObjects(state, ms.World)
	if err != nil {
		return nil, err
	}
	for object, id := range terminal {
		if old, ok := actors[object]; ok && old != id {
			return nil, fmt.Errorf("current terminal actor object %d conflicts with actor %d", object, old)
		}
		actors[object] = id
	}
	structures := map[archiveIndex]sim.EntityID{}
	ss, _, _ := ms.World.SavedStructures()
	for _, v := range ss {
		object, err := currentTypedIdentityIndex(state.Document, savedStructureClass(v.Class), v.SourceKey)
		if err != nil {
			return nil, err
		}
		if object != 0 {
			structures[object] = sim.EntityID(v.ID)
		}
	}
	actorMap, structureMap := map[sim.EntityID]sim.EntityID{}, map[sim.EntityID]sim.EntityID{}
	seenObjects := map[[2]uint32]bool{}
	// Missing actors keep their saved identity; missing structures get a local
	// tombstone. Both stay reserved and absent until the normal lifetime gate;
	// LOAD neither cancels nor refunds the action.
	for _, b := range a.Bindings {
		out, objects := actorMap, actors
		kind := uint32(0)
		if b.Structure {
			out, objects, kind = structureMap, structures, 1
		}
		if _, ok := out[b.ID]; ok {
			return nil, fmt.Errorf("repeated current action identity")
		}
		if b.Missing {
			if b.Object != 0 {
				return nil, fmt.Errorf("missing current action identity has an object")
			}
			id := b.ID
			if b.Structure {
				var ok bool
				id, ok = ms.World.NextEntityID()
				if !ok {
					return nil, fmt.Errorf("current action tombstone namespace exhausted")
				}
			}
			ms.World.ReserveEntityIDs([]sim.EntityID{id})
			out[b.ID] = id
			continue
		}
		id, ok := objects[b.Object]
		k := [2]uint32{kind, uint32(b.Object)}
		if !ok || b.Object == 0 || seenObjects[k] {
			return nil, fmt.Errorf("current action object binding is absent or repeated: id %d kind %d object %d", b.ID, kind, b.Object)
		}
		seenObjects[k] = true
		out[b.ID] = id
	}
	ref := func(id sim.EntityID, structure bool) (sim.EntityID, error) {
		m := actorMap
		if structure {
			m = structureMap
		}
		n, ok := m[id]
		if !ok {
			return 0, fmt.Errorf("current action endpoint lacks a binding")
		}
		return n, nil
	}
	if err := a.Actions.RemapActors(ref); err != nil {
		return nil, err
	}
	if a.Program != nil {
		if err := a.Program.remap(ref); err != nil {
			return nil, err
		}
	}
	for i := range a.Groups {
		for j, id := range a.Groups[i].RootMembers {
			n, err := ref(id, false)
			if err != nil {
				return nil, err
			}
			a.Groups[i].RootMembers[j] = n
		}
	}
	owner := func(o *sim.SavedObjectOwner) error {
		if o.Kind == sim.SavedOwnerActorPack || o.Kind == sim.SavedOwnerActorWorn {
			var err error
			o.Entity, err = ref(o.Entity, false)
			return err
		}
		return nil
	}
	for i := range a.Ownership {
		if err := owner(&a.Ownership[i].Owner); err != nil {
			return nil, err
		}
	}
	for i := range a.NativeAreas {
		p := &a.NativeAreas[i].Policy
		if p.HasCaster {
			var err error
			p.Caster, err = ref(p.Caster, false)
			if err != nil {
				return nil, err
			}
		}
	}
	for i := range a.NativeDeliveries {
		p := &a.NativeDeliveries[i].Policy
		if p.HasCaster {
			var err error
			p.Caster, err = ref(p.Caster, false)
			if err != nil {
				return nil, err
			}
		}
		if p.MissingTarget != nil {
			id, err := ref(*p.MissingTarget, false)
			if err != nil {
				return nil, err
			}
			p.MissingTarget = &id
		}
		if p.Structure != nil {
			id, err := ref(*p.Structure, true)
			if err != nil {
				return nil, err
			}
			p.Structure = &id
		}
	}
	if a.Inventory != nil {
		for i, tail := range a.Inventory.PackTails {
			id, err := ref(tail.Entity, false)
			if err != nil {
				return nil, err
			}
			a.Inventory.PackTails[i].Entity = id
		}
		for i := range a.Inventory.Containers {
			if err := owner(&a.Inventory.Containers[i].Owner); err != nil {
				return nil, err
			}
		}
		for i, entity := range a.Inventory.BookActors {
			var err error
			a.Inventory.BookActors[i], err = ref(entity, false)
			if err != nil {
				return nil, err
			}
		}
	}
	if a.Values != nil {
		next := make(map[sim.EntityID]sim.ActorValues, len(a.Values))
		live := make(map[sim.EntityID]int32)
		for _, entity := range ms.World.Entities() {
			live[entity.ID] = entity.HP
		}
		for id, v := range a.Values {
			n, err := ref(id, false)
			if err != nil {
				return nil, err
			}
			for _, b := range a.Bindings {
				hp, present := live[n]
				if b.ID == id && !b.Structure && !b.Missing && present {
					record := &state.Document.Objects[b.Object-1]
					stage, err := savedStructureValue(record, "Stage")
					if err != nil {
						return nil, err
					}
					dwell, err := savedStructureValue(record, "U6C")
					if err != nil {
						return nil, err
					}
					v.Decay = sim.DecayStage(stage)
					if sim.LifeStanding.Holds(int64(hp), 0, false) && stage == 1 && !v.RaisedDying {
						// Current health supersedes a stale Stage 1.
						v.Decay, v.Dwell = sim.DecayNone, 0
					} else if stage != 0 {
						v.Dwell = uint16(int8(dwell))
					} else {
						v.Dwell = 0
					}
					break
				}
			}
			next[n] = v
		}
		a.Values = next
	}
	if a.Manifest != nil {
		for i := range a.Manifest.Actors {
			var err error
			a.Manifest.Actors[i].Entity, err = ref(a.Manifest.Actors[i].Entity, false)
			if err != nil {
				return nil, err
			}
		}
	}
	for _, rows := range [][]currentPartyMember{a.Party, a.Roster} {
		for i := range rows {
			id, err := ref(rows[i].Entity, false)
			if err != nil {
				return nil, err
			}
			rows[i].Entity = id
		}
	}
	if err := (&sim.ActionContinuations{Actors: a.Held}).RemapActors(ref); err != nil {
		return nil, err
	}
	for i := range a.RemovedNativeBases {
		id, err := ref(a.RemovedNativeBases[i].ID, false)
		if err != nil {
			return nil, err
		}
		a.RemovedNativeBases[i].ID = id
	}
	slices.SortFunc(a.RemovedNativeBases, func(x, y sim.NativeActorBasisRecord) int {
		if x.ID < y.ID {
			return -1
		}
		if x.ID > y.ID {
			return 1
		}
		return 0
	})
	return actorMap, nil
}

func restoreOriginalActions(ms *Mission, table *mapload.Table) error {
	if ms.savedDocument == nil {
		return nil
	}
	a, err := readCurrentActions(ms.savedDocument.Document)
	if err != nil {
		return err
	}
	if a == nil {
		return reconcileSavedTerminalRegistry(ms)
	}
	original := ms
	staged := *ms
	raw, err := ms.World.MarshalBinary()
	if err != nil {
		return err
	}
	world := *ms.World
	staged.World = &world
	if err := staged.World.UnmarshalBinary(raw); err != nil {
		return err
	}
	staged.savedDocument, err = cloneSavedDocument(ms.savedDocument)
	if err != nil {
		return err
	}
	ms = &staged
	if a.Program != nil {
		// Local map-only endpoints must not enter the saved identity namespace.
		if err := restoreCurrentScriptProgram(ms, table, &currentScriptProgram{Dialect: a.Program.Dialect}); err != nil {
			return err
		}
	}
	absentPlayers, err := matchCurrentAbsentPlayers(ms.savedDocument.Document, a)
	if err != nil {
		return err
	}
	if err := decodeWorldCarriersFrom(identityRecord, carrierDecode{w: ms.World, ms: ms, state: ms.savedDocument, actions: a, table: table}); err != nil {
		return err
	}
	if ms.modLoss != nil && ms.savedDocument.Objects != nil {
		ms.modLoss.locations(ms.World, savedObjectIndices(ms.savedDocument.Objects))
	}
	archiveCoordinates, err := prepareCurrentArchiveCoordinates(ms, a)
	if err != nil {
		return err
	}
	if err := restoreCurrentPlayerSlots(ms, a.PlayerSlots); err != nil {
		return err
	}
	if err := restoreCurrentPlayerIdentities(ms, a); err != nil {
		return err
	}
	if err := bindCurrentPartyRecords(a, ms.savedDocument.Document); err != nil {
		return err
	}
	actorIDs, err := resolveCurrentActions(ms, a)
	if err != nil {
		return err
	}
	terminalMotions, err := readCurrentTerminalMotions(ms, a, actorIDs)
	if err != nil {
		return err
	}
	if a.Policy != nil {
		if err := ms.World.RestoreCurrentClock(a.Policy.TickHigh, a.Policy.ClockKnown); err != nil {
			return err
		}
		if err := ms.World.RestoreCurrentSpellDurations(a.Policy.SpellPolicies); err != nil {
			return err
		}
	}
	areas, err := restoreCurrentAreas(ms, a.NativeAreas, a.NativeDeliveries)
	if err != nil {
		return err
	}
	if err := restoreCurrentSpellCasters(ms, a.SpellCasters); err != nil {
		return err
	}
	if err := restoreCurrentSpellDeliveries(ms, a.NativeDeliveries); err != nil {
		return err
	}
	// Remove transport-only containment before restoring native dispatch order.
	// A native registry with absent Players may order Groups across wire roots.
	if a.GroupPlayers != nil && a.GroupFormations != nil {
		if err := ms.World.RestoreGroupCarrierPresence(*a.GroupPlayers, *a.GroupFormations); err != nil {
			return err
		}
	}
	if a.GroupParticipants != nil && !*a.GroupParticipants {
		if err := ms.World.RestorePlayerParticipants(nil, false); err != nil {
			return err
		}
	}
	if a.PlayerIdentities == nil && (a.GroupParticipants == nil || !*a.GroupParticipants) {
		ms.World.RestoreCurrentPlayerRegistryAbsent()
	}
	if a.Groups != nil {
		bindings := ms.savedDocument.GroupBindings
		if bindings == nil || len(a.Groups) != len(bindings.Groups) {
			return fmt.Errorf("incomplete current Group bindings")
		}
		var rows []sim.GroupContinuation
		next := make([]SnapshotSAVGroupBinding, 0, len(a.Groups))
		current, _, _ := ms.World.SavedGroups()
		highWater := a.GroupHighWater
		nextID := highWater
		for _, row := range a.Groups {
			nextID = max(nextID, row.ID)
		}
		for _, row := range a.Groups {
			found := false
			for _, b := range bindings.Groups {
				if b.PlayerObject == row.Object && b.InlineIndex == row.Inline {
					if row.RootOnly {
						neutral, err := actorRootGroupNeutral(ms.savedDocument.Document, b)
						if err != nil {
							return err
						}
						var members []sim.EntityID
						var selector uint32
						for _, g := range current {
							if g.ID == b.ID {
								selector = g.Selector
								for _, m := range g.Members {
									if !m.Bound {
										neutral = false
									}
									members = append(members, m.Entity)
								}
							}
						}
						if !neutral || selector != row.RootSelector || !slices.Equal(members, row.RootMembers) {
							if nextID == ^uint32(0) {
								return fmt.Errorf("current ordinary Group exhausted native identity space")
							}
							// An ordinary edit makes this an actual current Group.
							// The absence leaf never replaces its AI or membership.
							nextID++
							highWater = nextID
							row.ID, row.RootOnly, row.Authored = nextID, false, false
							for _, id := range members {
								if v, ok := a.Values[id]; ok {
									v.NativeGroup = nil
									a.Values[id] = v
								}
							}
						}
					}
					rows = append(rows, sim.GroupContinuation{Group: b.ID, ID: row.ID, Authored: row.Authored, RootOnly: row.RootOnly, KeylessOwner: row.KeylessOwner, Uncontained: row.Uncontained})
					b.ID, b.Authored, b.RootOnly = row.ID, row.Authored, row.RootOnly
					if row.Uncontained {
						b.ContainerID = 0
					}
					if b.RootOnly {
						if err := validateActorRootGroup(ms.savedDocument.Document, b); err != nil {
							return err
						}
					}
					next = append(next, b)
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("current Group archive binding is absent")
			}
		}
		absent := absentCurrentPlayerIDs(bindings, next, absentPlayers)
		if err := ms.World.RestoreGroupContinuations(rows, highWater, absent...); err != nil {
			return err
		}
		slices.SortFunc(next, func(x, y SnapshotSAVGroupBinding) int { return int(x.ID) - int(y.ID) })
		bindings.Groups = next
	}
	if a.GroupPlayers != nil && a.GroupFormations != nil {
		bindings := ms.savedDocument.GroupBindings
		bindings.PlayersConstructed, bindings.FormationsPresent = !*a.GroupPlayers, *a.GroupFormations
		if !*a.GroupPlayers {
			for i := range bindings.Groups {
				if !bindings.Groups[i].RootOnly {
					bindings.Groups[i].ContainerID = 0
				}
			}
		}
	}
	live := map[sim.EntityID]bool{}
	for _, e := range ms.World.Entities() {
		live[e.ID] = true
	}
	for _, v := range a.Held {
		if live[v.Entity] {
			v.ImportedMotion = false
			a.Actions.Actors = append(a.Actions.Actors, v)
		}
	}
	objects := map[sim.SavedObjectID]sim.SavedObjectID{}
	if a.Inventory != nil {
		objects, err = restoreCurrentObjects(ms, a.Inventory, a.Ownership, table)
		if err != nil {
			return err
		}
	} else if ms.savedDocument.Objects != nil {
		indices := savedObjectIndices(ms.savedDocument.Objects)
		for _, b := range a.Objects {
			if b.ID == 0 || objects[b.ID] != 0 || b.Object == 0 {
				return fmt.Errorf("invalid shared reservation identity")
			}
			for id, index := range indices {
				if index == b.Object {
					objects[b.ID] = id
				}
			}
			if objects[b.ID] == 0 {
				return fmt.Errorf("shared reservation object was not imported")
			}
		}
	}
	if a.Policy != nil {
		regs := ms.savedDocument.Document.World.Session.Results
		a.Policy.CurrentRegisters = &regs
	}
	if err := matchCurrentStationaryPositions(ms, a); err != nil {
		return err
	}
	matchCurrentManaReserves(ms, a)
	matchCurrentDetectors(ms, a)
	matchCurrentWornSpells(ms, a)
	matchCurrentWithdrawalThresholds(ms, a)
	if err := decodeWorldCarriersFrom(selectionRecord, carrierDecode{w: ms.World, ms: ms, state: ms.savedDocument, actions: a, table: table}); err != nil {
		return err
	}
	if err := decodeWorldCarriersFrom(orderRecord, carrierDecode{w: ms.World, ms: ms, state: ms.savedDocument, actions: a}); err != nil {
		return err
	}
	if err := matchCurrentEffectWidths(ms, a); err != nil {
		return err
	}
	if err := readCurrentCastFlights(ms.savedDocument, a); err != nil {
		return err
	}
	if err := ms.World.RestoreCurrentContinuation(a.Policy, a.Values, a.Actions, objects, terminalMotions...); err != nil {
		return err
	}
	// The World's cell planes and the actors' final state are settled only now.
	restoreAbsentStructureCells(ms.World, a.AbsentStructureCells)
	if err := settleLoadedOrderWords(ms); err != nil {
		return err
	}
	if err := ms.World.RestoreNativeActorBases(a.RemovedNativeBases); err != nil {
		return err
	}
	if err := decodeWorldCarriersFrom(tokenRecord, carrierDecode{w: ms.World, ms: ms, state: ms.savedDocument, actions: a}); err != nil {
		return err
	}
	if err := restoreLegacyNativeObservations(ms, a); err != nil {
		return err
	}
	if err := restoreCurrentArchiveCoordinates(ms, a, archiveCoordinates); err != nil {
		return err
	}
	if err := decodeWorldCarriersFrom(actionsRecord, carrierDecode{w: ms.World, ms: ms, state: ms.savedDocument, actions: a}); err != nil {
		return err
	}
	if a.Policy != nil && ms.savedDocument.WorldEffects != nil {
		meta := ms.savedDocument.WorldEffects
		if a.Policy.EffectDriverCarrier != nil && !*a.Policy.EffectDriverCarrier {
			meta.Areas, meta.ProjectileIDs, meta.Projectiles = nil, nil, false
		}
		if a.Policy.SpellGraphCarrier != nil && !*a.Policy.SpellGraphCarrier {
			meta.SpellNodes = nil
		}
	}
	if a.Policy != nil && !a.Policy.GroupCarrier && ms.savedDocument.GroupBindings != nil {
		ms.savedDocument.GroupBindings.FormationsPresent = false
	}
	repairCurrentNativePacks(ms, a, actorIDs)
	if ms.modLoss != nil {
		ms.modLoss.remove(ms.World, a, actorIDs)
	}
	if err := restoreCurrentPartyMembers(ms, a, table); err != nil {
		return err
	}
	if err := a.restoreLive(ms, actorIDs); err != nil {
		return err
	}
	settleHeroTypes(ms)
	if a.Program == nil {
		if err := restoreCurrentScriptProgram(ms, table, nil); err != nil {
			return err
		}
	}
	if err := restoreCurrentActorManifest(ms, a, table); err != nil {
		return err
	}
	if a.Program != nil {
		if err := restoreCurrentScriptProgram(ms, table, a.Program); err != nil {
			return err
		}
		keepScriptBindings(ms, table)
	}
	if err := decodeWorldCarriersFrom(cellRecord, carrierDecode{w: ms.World, ms: ms, state: ms.savedDocument, actions: a}); err != nil {
		return err
	}
	// Extend detached bindings for reserved objects created by the same import.
	// They have no ordinary archive root and remain exclusively session-owned.
	r := ms.World.SavedObjects()
	if r != nil && ms.savedDocument.Objects != nil {
		appendMissing := func(rows *[]SnapshotSAVObjectBinding, id sim.SavedObjectID) {
			for _, b := range *rows {
				if b.ID == id {
					return
				}
			}
			*rows = append(*rows, SnapshotSAVObjectBinding{ID: id, Unavailable: savedActiveScrollUnavailable})
		}
		for _, v := range r.Items {
			appendMissing(&ms.savedDocument.Objects.Items, v.ID)
		}
		for _, v := range r.Effects {
			appendMissing(&ms.savedDocument.Objects.Effects, v.ID)
		}
		for _, v := range r.Spells {
			appendMissing(&ms.savedDocument.Objects.Spells, v.ID)
		}
	}
	if err := reconcileSavedTerminalRegistry(ms); err != nil {
		return err
	}
	if err := bindCurrentPlayerRoots(ms.savedDocument, ms.World); err != nil {
		return err
	}
	if a.GroupsConstructed {
		ms.World.AdoptConstructedGroups(a.GroupsNative)
	}
	// The ordinary records of every area and delivery the restores above made
	// native are the World's now: leave them out of the retained document, as
	// the document of a save does (retireCurrentAreaDocument).
	if err := retireCurrentAreaDocument(ms, areas, a.NativeDeliveries); err != nil {
		return err
	}
	if slices.ContainsFunc(a.NativeAreas, func(row currentNativeArea) bool {
		return !slices.ContainsFunc(areas, func(own currentNativeArea) bool { return own.Object == row.Object })
	}) {
		if err := forgetAreaRows(ms.savedDocument.Document); err != nil {
			return err
		}
	}
	if err := restoreHandSets(ms.World, a.HandSets, actorIDs); err != nil {
		return err
	}
	*original.World = *ms.World
	ms.World = original.World
	*original = *ms
	return nil
}

func (mw *mapWorld) restoreOriginalActionView() error {
	ms := mw.mission.state
	if ms.savedDocument == nil {
		return nil
	}
	a, err := readCurrentActions(ms.savedDocument.Document)
	if err != nil || a == nil {
		return err
	}
	// View-only identity resolution must not reserve missing targets again.
	byObject := map[archiveIndex]sim.EntityID{}
	for _, b := range ms.savedDocument.Actors {
		if !b.Retired {
			byObject[b.ObjectIndex] = b.EntityID
		}
	}
	for _, dead := range ms.World.OriginalDeadActors() {
		for i, r := range ms.savedDocument.Document.Objects {
			key, err := savedStructureValue(&r, "Identity")
			if err == nil && key == dead.Source.Identity {
				byObject[archiveIndex(i+1)] = dead.ID
			}
		}
	}
	terminal, err := currentTerminalActorObjects(ms.savedDocument, ms.World)
	if err != nil {
		return err
	}
	for object, id := range terminal {
		if old, ok := byObject[object]; ok && old != id {
			return fmt.Errorf("current terminal actor object %d conflicts with actor %d", object, old)
		}
		byObject[object] = id
	}
	ids, gone := map[sim.EntityID]sim.EntityID{}, map[sim.EntityID]bool{}
	for _, b := range a.Bindings {
		if !b.Structure && b.Missing {
			ids[b.ID] = b.ID
		}
		if !b.Structure && !b.Missing {
			id, ok := byObject[b.Object]
			if ok {
				ids[b.ID] = id
			} else if ms.changedMods {
				gone[b.ID] = true
			}
		}
	}
	a.forgetActors(gone)
	if err := loadResidueCarriers(residueLoad{mw: mw, a: a, ids: ids, objects: byObject}); err != nil {
		return err
	}
	if len(a.DeathAges) != 0 {
		mw.view.SetEntities(mw.entityDraws())
	}
	return nil
}
