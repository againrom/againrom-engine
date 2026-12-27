package game

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// This is a current native-state producer, not a claim about original heap
// defaults. All 76 AI bytes, both lists and the selector come from the current
// registry. SAV-GRPAI-563 proves that LOAD replaces the final four AI
// pointer bytes; zero is the encoder's deterministic transport spelling there.
func newSavedGroupRecord() sav.DocumentRecordData {
	return sav.DocumentRecordData{
		Class:    "Group",
		Values:   []sav.DocumentValueData{{Name: "G1C"}, {Name: "G40"}, {Name: "G44"}},
		Raw:      []sav.DocumentRawData{{Name: "G20"}, {Name: "G3C", Bytes: make([]byte, 80)}, {Name: "G4C"}},
		Counts:   []sav.DocumentCountData{{Name: "Actors"}, {Name: "G20"}, {Name: "G4C"}},
		RefSlots: []sav.DocumentRefsData{{Name: "Actors"}},
	}
}

// Generated native command Groups carry a typed slot, not a source address.
// Their exact native container identifies the Player that append installed as
// owner. Without an exact container, the Player must hold the typed owner
// Slot (firstSlotPlayer). This is separate from imported owner precedence
// (SAV-GRPOWNER-561), where owner and enclosing Player can disagree.
func validateAuthoredSavedGroupAuthority(state *SnapshotSAVDocument, binding SnapshotSAVGroupBinding, group sim.SavedGroup) error {
	if !binding.Authored || !group.Authored || binding.ContainerID != group.ContainerID ||
		group.Reference != (sim.SavedGroupReference{}) || binding.Reference != (SnapshotSAVGroupReferenceBinding{}) ||
		group.Owner.Class != 1 || group.Owner.Key != 0 || group.Owner.Archive != 0 ||
		binding.Owner.Class != 1 || binding.Owner.ObjectIndex != binding.PlayerObject || binding.Owner.Owner != group.Owner.Owner {
		return fmt.Errorf("Group %d lacks exact native command reference authority", group.ID)
	}
	slot, err := savedStructureValue(&state.Document.Objects[binding.PlayerObject-1], "Slot")
	if err != nil || uint32(uint16(slot)) != group.Owner.Owner {
		return fmt.Errorf("Group %d owner differs from its native command Player", group.ID)
	}
	return nil
}

func bindAuthoredSavedGroup(state *SnapshotSAVDocument, group sim.SavedGroup, players map[uint32]archiveIndex) (SnapshotSAVGroupBinding, error) {
	b := SnapshotSAVGroupBinding{ID: group.ID, Authored: true, ContainerID: group.ContainerID, PlayerObject: players[group.ContainerID]}
	if b.ContainerID == 0 && group.Owner.Class == 1 {
		// A Group no current Player holds (two Players share
		// its owner Slot) is written in the first Player of that Slot, the
		// rule the export applies to an actor's owner.
		var err error
		if b.PlayerObject, err = firstSlotPlayer(state, group.Owner.Owner); err != nil {
			return b, err
		}
	}
	if !state.GroupBindings.PlayersPresent || b.PlayerObject == 0 {
		return b, fmt.Errorf("Group %d lacks an exact native Player container", group.ID)
	}
	key, err := savedStructureValue(&state.Document.Objects[b.PlayerObject-1], "This")
	if err != nil || key == 0 {
		return b, fmt.Errorf("Group %d Player lacks a serializable identity", group.ID)
	}
	b.Owner = SnapshotSAVGroupReferenceBinding{ObjectIndex: b.PlayerObject, Class: 1, Key: key, Owner: group.Owner.Owner}
	return b, validateAuthoredSavedGroupAuthority(state, b, group)
}

// firstSlotPlayer is the document object of the first bound Player of this
// Slot, or zero when none is.
func firstSlotPlayer(state *SnapshotSAVDocument, slot uint32) (archiveIndex, error) {
	for _, player := range state.GroupBindings.Players {
		value, err := savedStructureValue(&state.Document.Objects[player.ObjectIndex-1], "Slot")
		if err != nil {
			return 0, err
		}
		if uint32(uint16(value)) == slot {
			return player.ObjectIndex, nil
		}
	}
	return 0, nil
}

// constructCurrentGroupRoster projects the Group roster onto a document the
// mission SAVE is constructing, which holds no Group record yet. Every live
// Group is written: a member or reference whose object is gone is null, as
// LOAD reads its key (SAV-GRPLOAD-560). Trial runs still find a Group of a
// broken registry; it is left out, its members get constructed actor roots,
// and GroupBindings.Unavailable names the first such gap.
func constructCurrentGroupRoster(state *SnapshotSAVDocument, world *sim.World, groups []sim.SavedGroup) error {
	first := ""
	for {
		gap, err := projectSavedGroupRoster(groupRosterTrial(state), world, groups)
		if err != nil {
			return err
		}
		if gap == "" {
			break
		}
		if first == "" {
			first = gap
		}
		if len(groups) == 0 {
			state.GroupBindings.Unavailable = first
			return nil
		}
		kept := slices.DeleteFunc(slices.Clone(groups), func(g sim.SavedGroup) bool {
			return strings.Contains(gap+" ", fmt.Sprintf("Group %d ", g.ID))
		})
		if len(kept) == len(groups) {
			kept = nil
		}
		groups = kept
	}
	gap, err := projectSavedGroupRoster(state, world, groups)
	if err != nil {
		return err
	}
	if gap != "" {
		return fmt.Errorf("current Group roster changed between trial and write: %s", gap)
	}
	state.GroupBindings.Unavailable = first
	return nil
}

// groupRosterTrial is a copy of state whose binding lists, actor list and
// object list a roster projection may change without touching state.
func groupRosterTrial(state *SnapshotSAVDocument) *SnapshotSAVDocument {
	trial := *state
	doc := *state.Document
	doc.Objects = slices.Clone(doc.Objects)
	trial.Document = &doc
	b := *state.GroupBindings
	b.Groups, b.Members, b.Players = slices.Clone(b.Groups), slices.Clone(b.Members), slices.Clone(b.Players)
	trial.GroupBindings = &b
	trial.Actors = slices.Clone(state.Actors)
	return &trial
}

// Rebuild only inline Player lists from the authoritative current registry.
// Removed Groups consume no archive identity. The enclosing transaction's
// reindex operation still refuses an edit that would orphan any graph object.
func projectSavedGroupRoster(state *SnapshotSAVDocument, world *sim.World, groups []sim.SavedGroup) (string, error) {
	bindings := state.GroupBindings
	old := make(map[uint32]SnapshotSAVGroupBinding, len(bindings.Groups))
	for _, b := range bindings.Groups {
		if !b.RootOnly {
			old[b.ID] = b
		}
	}
	players := make(map[uint32]archiveIndex, len(bindings.Players))
	for _, p := range bindings.Players {
		players[p.ID] = p.ObjectIndex
	}
	currentPlayers, present := world.SavedGroupPlayers()
	if present != (bindings.PlayersPresent && !bindings.PlayersConstructed) || present && len(currentPlayers) != len(nativeSavedPlayerBindings(bindings)) {
		return "native Player containers lack persisted exact bindings", nil
	}
	for _, p := range currentPlayers {
		index := players[p.ID]
		if index == 0 {
			return "native Player lacks a persisted exact binding", nil
		}
		slot, err := savedStructureValue(&state.Document.Objects[index-1], "Slot")
		if err != nil || p.Slot != uint32(uint16(slot)) {
			return "native Player slot differs from its exact document object", nil
		}
	}
	bound, unresolved := make(map[sim.EntityID]archiveIndex), make(map[archiveIndex]archiveIndex)
	for _, m := range bindings.Members {
		if m.Bound {
			bound[m.EntityID] = m.ObjectIndex
		} else {
			unresolved[m.UnresolvedHandle] = m.ObjectIndex
		}
	}
	actors := make(map[sim.EntityID]archiveIndex, len(state.Actors))
	entities := make(map[sim.EntityID]sim.Entity)
	for _, e := range world.Entities() {
		entities[e.ID] = e
	}
	for _, a := range state.Actors {
		if !a.Retired {
			actors[a.EntityID] = a.ObjectIndex
		}
	}
	byPlayer := make(map[archiveIndex][]sav.DocumentRecordData)
	var next []SnapshotSAVGroupBinding
	for _, g := range groups {
		b, existed := old[g.ID]
		var record sav.DocumentRecordData
		if existed {
			if bindings.FormationsPresent && savedFormationOwnerDiffers(bindings, b, g) {
				return fmt.Sprintf("Group %d changed exact formation owner", g.ID), nil
			}
			if g.Authored != b.Authored || g.ContainerID != b.ContainerID {
				return fmt.Sprintf("Group %d changed container or construction authority", g.ID), nil
			}
			record = state.Document.Objects[b.PlayerObject-1].Groups[b.InlineIndex]
		} else {
			var err error
			if g.Authored {
				b, err = bindAuthoredSavedGroup(state, g, players)
			} else {
				b, err = bindCurrentSavedGroup(state, world, g, players)
			}
			if err != nil {
				return err.Error(), nil
			}
			record = newSavedGroupRecord()
			if b.Reference == (SnapshotSAVGroupReferenceBinding{}) {
				g.Reference = sim.SavedGroupReference{}
			}
			if b.Owner == (SnapshotSAVGroupReferenceBinding{}) {
				g.Owner = sim.SavedGroupReference{}
			}
		}
		if g.Authored {
			if err := validateAuthoredSavedGroupAuthority(state, b, g); err != nil {
				return err.Error(), nil
			}
		}
		owner := g.Owner
		if g.Authored {
			// Translate typed native owner to the separately bound wire key.
			// The native record keeps its zero source key unchanged.
			owner.Key = b.Owner.Key
		}
		refKey, err := savedGroupReferenceKey(state.Document, b.Reference, g.Reference)
		if err != nil {
			return err.Error(), nil
		}
		ownerKey, err := savedGroupReferenceKey(state.Document, b.Owner, owner)
		if err != nil {
			return err.Error(), nil
		}
		current := g
		current.Authored = false // only after constructor/reference authority above
		current.Members = nil
		var members []archiveIndex
		for _, m := range g.Members {
			object := unresolved[m.Archive]
			if m.Bound {
				object = bound[m.Entity]
				if object == 0 && actors[m.Entity] != 0 {
					object, bound[m.Entity] = actors[m.Entity], actors[m.Entity]
					bindings.Members = append(bindings.Members, SnapshotSAVGroupMemberBinding{EntityID: m.Entity, ObjectIndex: object, Bound: true})
				}
			}
			if object == 0 && (m.Bound || m.Archive != 0) {
				continue
			}
			members, current.Members = append(members, object), append(current.Members, m)
			// Ordinary append's owner is current; PARTY-JOIN-025 changes
			// actor+14 before adding the handover Group to its destination.
			// Do not retain a pre-handover Token owner in the output. An actor
			// of another owner keeps his own (SAV-GRPOWNER-561).
			if e, exists := entities[m.Entity]; g.Authored && m.Bound && exists && e.Owner == g.Owner.Owner {
				if err := savedActorSetValue(&state.Document.Objects[object-1], "Reference", ownerKey); err != nil {
					return "", err
				}
			}
		}
		if err := projectSavedGroupFields(&record, current, members, refKey, ownerKey); err != nil {
			return err.Error(), nil
		}
		b.InlineIndex = uint32(len(byPlayer[b.PlayerObject]))
		byPlayer[b.PlayerObject] = append(byPlayer[b.PlayerObject], record)
		next = append(next, b)
	}
	seen := make(map[archiveIndex]bool)
	for _, index := range state.Document.Players {
		if index != 0 && !seen[index] {
			state.Document.Objects[index-1].Groups = byPlayer[index]
			seen[index] = true
		}
	}
	slices.SortFunc(next, func(a, b SnapshotSAVGroupBinding) int { return cmp.Compare(a.ID, b.ID) })
	bindings.Groups = next
	slices.SortFunc(bindings.Members, savedGroupMemberCompare)
	// A Group field or actor root the projection cannot write is a gap: the
	// save keeps the loaded document's Groups.
	if err := appendCurrentActorRoots(state, world); err != nil {
		return err.Error(), nil
	}
	return "", nil
}
