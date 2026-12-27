package game

import (
	"fmt"

	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

func (s *CampaignSession) missionCityProvenance(in townInstall, city, captured Snapshot, world *sim.World) (*sav.CityProvenance, error) {
	var provenance *sav.CityProvenance
	var err error
	// A current mission SAV is itself the producer's detached document. Its
	// generated marker proves that it has no imported source roster to retain;
	// project the live native state again at the town boundary instead of
	// treating its generated actor records as an original Human basis.
	if captured.SavedDocument != nil && !generatedCurrentMissionDocument(captured.SavedDocument) {
		state, e := snapshotSavedDocument(&Mission{World: world, savedDocument: captured.SavedDocument, Start: mapload.Start{ConstructionTable: in.table}})
		if e != nil {
			return nil, e
		}
		if state == nil || state.Document == nil {
			return nil, originalCityUnsupportedf("mission city save has no complete source document")
		}
		seen := make(map[string]bool, len(city.Party))
		for _, kept := range city.Party {
			if kept.ID == "" || seen[kept.ID] {
				return nil, originalCityUnsupportedf("mission city roster has a missing or duplicate party ID")
			}
			seen[kept.ID] = true
		}
		var refs []archiveIndex
		bound := make(map[string]bool, len(city.Party))
		for i, member := range s.live.mission.party {
			if !seen[member.ID] {
				continue
			}
			var ref archiveIndex
			for _, binding := range state.Actors {
				if binding.EntityID == s.live.mission.ids[i] && !binding.Retired {
					if ref != 0 {
						return nil, originalCityUnsupportedf("mission city actor has repeated source binding")
					}
					ref = binding.ObjectIndex
				}
			}
			if ref == 0 {
				return nil, originalCityUnsupportedf("mission city actor has no exact source binding")
			}
			repairGeneratedHeroDefRow(state.Document, ref, member, world, s.live.mission.ids[i], in.table)
			refs = append(refs, ref)
			bound[member.ID] = true
		}
		provenance, err = sav.CityFromMissionDocument(*state.Document, refs)
		if err != nil {
			return nil, err
		}
		// A city.Party member the mission never carried in has no object the
		// frozen source document could ever bind. The one production route
		// here is a town-chapter companion grant (addChapterCompanions, the
		// campaign's AddHero): it appends straight to s.Carried after the document was
		// already frozen at mission entry, so no amount of searching finds her
		// there. She is appended the same way the native branch below already
		// builds this exact companion when it has no live entity either: fresh,
		// from the installed NPC table alone. Any other unbound shape keeps a
		// refusal that names the member and why.
		if len(bound) != len(city.Party) {
			hero := nativeCityHeroOf(city.Party)
			data := provenance.Data()
			for _, member := range city.Party {
				if bound[member.ID] {
					continue
				}
				if !nativeCityGraftableMember(member, in.campaign) {
					return nil, originalCityUnsupportedf("mission city member %q has no exact source binding and no native construction path", member.ID)
				}
				var gerr error
				data, gerr = graftNativeCityMember(data, member, hero, in.table)
				if gerr != nil {
					return nil, fmt.Errorf("mission city member %q: %w", member.ID, gerr)
				}
			}
			provenance, err = sav.CityFromData(data)
		}
	} else {
		if s.Town.progress != nil {
			return nil, originalCityUnsupportedf("source campaign lacks its mission or city document")
		}
		current := make(map[string]sim.Entity)
		for i, member := range s.live.mission.party {
			if i >= len(s.live.mission.ids) {
				continue
			}
			if e, ok := world.Entity(s.live.mission.ids[i]); ok && e.Alive() {
				current[member.ID] = e
			}
		}
		apply := func(unit *sav.CityUnitData, member mapload.PartyMember, table *mapload.Table) error {
			e, ok := current[member.ID]
			if !ok {
				if nativeCityGraftableMember(member, in.campaign) {
					return cityHumanSource{}.write(unit, member, table)
				}
				return originalCityUnsupportedf("native mission city lacks current member %s", member.ID)
			}
			return cityHumanSource{live: &e}.write(unit, member, table)
		}
		attach := func(objects []sav.CityObjectData, unit *sav.CityUnitData, member mapload.PartyMember, table *mapload.Table, owner uint32, seq *int) ([]sav.CityObjectData, error) {
			if _, exists := current[member.ID]; !exists && nativeCityGraftableMember(member, in.campaign) {
				return nativeCityAttachItems(objects, unit, member, table, owner, seq)
			}
			stacks, _ := world.CarriedStacks(current[member.ID].ID)
			return nativeMissionItems(objects, unit, member, table, owner, seq, stacks)
		}
		var cityData sav.CityData
		if err := nativeCityWideRows(city.Party, in.table); err != nil {
			return nil, err
		}
		cityData, err = nativeCityDataConstruct(nativeCityRosterMembers(city.Party), nativeCityHumanHiredMembers(city.Party), in.table, city.Difficulty, attach, apply, nil)
		if err == nil {
			err = nativeCityPlayerFormation(&cityData, captured.ApplicationState, world, nil)
		}
		if err == nil {
			provenance, err = sav.CityFromData(cityData)
		}
	}
	return provenance, err
}

func generatedCurrentMissionDocument(state *SnapshotSAVDocument) bool {
	return state != nil && state.Document != nil && state.Document.Marker == sav.GeneratedCityMarker
}

// repairGeneratedHeroDefRow corrects a frozen mission document's own Human
// row for the starting hero when that row was never his: a generated first
// mission has no preceding town, so its walked-in hero is built by the same
// generic, many-to-one TypeID search every other party member uses
// (mapload.ConstructActorBasis), landing on a real but generic sibling row
// instead of his own chargen one. The corresponding live actor carries this
// same generic row as its own committed SourceBinding for the whole mission
// already played, so it is left alone; only the frozen document object this
// export reads back out is repaired, using the same data.ChargenBase lookup
// chargen itself used to seed him, off the StartingHero/FigureDir this party
// member has carried untouched since. A document object that already names
// a different row, or an actor that is not both StartingHero and Generated,
// is untouched: this is a targeted repair of one known gap, not a general
// rewrite of the document's own reported identity.
func repairGeneratedHeroDefRow(doc *sav.DocumentData, ref archiveIndex, member mapload.PartyMember, world *sim.World, id sim.EntityID, t *mapload.Table) {
	if !member.StartingHero || doc == nil || ref == 0 || int(ref) > len(doc.Objects) || t == nil || t.Humans == nil {
		return
	}
	var generated bool
	if e, ok := world.Entity(id); ok {
		// Native current actors have no source binding at all. They are the
		// same source-free construction authority as an explicit generated
		// binding for this export repair; imported class-1/2 actors remain
		// protected from a chargen-row rewrite.
		generated = e.SourceBinding.Class == 0 || e.SourceBinding.Generated()
	}
	if !generated {
		return
	}
	fig := data.FigureDir(member.FigureDir)
	_, row, ok := data.ChargenBase(t.Humans, fig.Mage(), fig.Female())
	if !ok || row <= 0 || row > 255 {
		return
	}
	ignoreMissing := func(savedFault, string) error { return nil }
	_ = savedValueField(&doc.Objects[ref-1], "T0C", uint32(row), savedValueRule{fault: ignoreMissing})
}

// nativeMissionItems writes a returned member's worn items and pack from the
// current stacks. A retained source basis, a timed potion or a load snapshot
// that does not validate does not stop it: the snapshot is used only while it
// validates, and the record has no field for the rest (DIV-6679, DIV-6680).
func nativeMissionItems(objects []sav.CityObjectData, unit *sav.CityUnitData, member mapload.PartyMember, table *mapload.Table, owner uint32, seq *int, ordered []sim.ItemStack) ([]sav.CityObjectData, error) {
	var load *sim.ActorLoadSnapshot
	if member.Carry != nil && member.Carry.LiveLoad != nil && member.Carry.LiveLoad.Validate() == nil {
		load = member.Carry.LiveLoad
	}
	return nativeCityAttachItemsConstruct(objects, unit, member, table, owner, seq, load, ordered, true)
}
