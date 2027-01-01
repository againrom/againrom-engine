package game

import (
	"errors"
	"fmt"
	"os"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/reg"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/random"
	"againrom/pkg/render/terrain"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// originalSource is what an original SAV says, decoded and validated from the
// file's bytes, the install's mod context and its campaign alone. Decoding it
// changes no game state. The mission members are zero for a between-mission
// save.
type originalSource struct {
	saved []byte
	// mods is what the mod mark gave the LOAD: the worn layers and, under
	// changed mods, what they no longer hold.
	mods        modMarkLoad
	sf          *sav.File
	quickSpells ui.ShortcutSlots
	campaign    *originalCampaignDecode

	tails             []sim.CellTail
	hasTails          bool
	cellRecords       []sav.Cell
	hasCellRecords    bool
	spellEffects      []sav.SpellEffect
	hasSpellEffects   bool
	projectiles       sav.ProjectileStore
	hasProjectiles    bool
	diaryChars        []sav.Character
	diaryPlayerRec    *sav.Record
	session           sim.OriginalSession
	hasSession        bool
	ground            []sim.Sack
	groundIDs         []uint32
	hasGround         bool
	groundUnsupported int
	pools             []sav.ActorPools
	profiles          []sav.ActorCurrent
	corpses           []sav.ActorCurrent
	holdings          []sav.ActorHoldings
	books             []sav.ActorSpellbook
	dead              []sav.DeadActor
	graph             sav.SavedActorGraph
	buildings         []sav.Building
	hasBuildings      bool
	virtualCasters    []sav.VirtualCaster
	missionDocument   *SnapshotSAVDocument
	documentOrigins   []sav.DocumentObjectOrigin
	// heldDocument is the decoded document a partial missionDocument could
	// not admit; the population and the world effects are read through it.
	heldDocument *heldDocument
	// fileView is that the first frame comes from the file's state store
	// when it has no complete document.
	fileView bool
	// characterName is the name the second game's REG Character/Name leaf
	// gives the local character, overwriting the document's copy; nil where
	// the file states none (R2-SESSION-661).
	characterName *string
	// currentRandom is the random session the LOAD begins.
	currentRandom random.Session
	// guest is the mod mission or waiting guest the save records.
	guest            *guestMission
	missingLocations func([]mapload.PartyMember) characterLocations
	// mission is what a mission file states beside its records, nil for any
	// other file; startRoster is the map's persons as its start made them.
	mission     *currentMissionRows
	startRoster map[sim.EntityID]mapload.PartyMember
	// goneMembers are the numbers the script names members without a unit by
	// until the units have theirs, by the members' own numbers.
	goneMembers map[sim.EntityID]sim.EntityID
	// leaves is what the file states beside its records, nil for a source no
	// LOAD of a file made.
	leaves *fileLeaves
}

// decodeOriginalSource decodes the complete original SAV in saved over the
// install's mod context, its active rules and its campaign. A mission number
// of zero is a between-mission save.
func decodeOriginalSource(saved []byte, mods mapload.ModContext, skills sim.Rules, campaign Campaign, pointed func(int) bool, leaves *fileLeaves) (*originalSource, error) {
	marked, err := applyModMark(saved, mods, skills)
	if err != nil {
		return nil, err
	}
	saved = marked.saved
	sf, err := sav.Open(saved)
	if err != nil {
		return nil, damagedSave(err)
	}
	stated, err := fileStateOf(fileCampaign(sf), sf)
	if err != nil {
		return nil, damagedSave(err)
	}
	stated.leaves = leaves
	tails, hasTails, err := originalCellTails(sf)
	if err != nil {
		return nil, damagedSave(err)
	}
	cellRecords, hasCellRecords, err := originalCellRecords(sf)
	if err != nil {
		return nil, damagedSave(err)
	}
	spellEffects, hasSpellEffects, err := originalSpellEffects(sf)
	if err != nil {
		return nil, damagedSave(err)
	}
	// A malformed book must never remove a character or publish the old
	// template fallback. Validate before either town or mission changes state.
	if _, err := sf.Party(); errors.Is(err, sav.ErrSpellbook) {
		return nil, damagedSave(err)
	}
	// Diary owners require the raw PartyWalk records. Ordinary walk failures
	// remain tolerated; malformed books have already been refused.
	diaryChars, diaryPlayerRec, _ := sf.PartyWalk()
	decoded, err := decodeOriginalCampaign(sf, saved, campaign, stated, marked.changed)
	if err != nil {
		return nil, err
	}
	if decoded.stands != 0 {
		marked.locations = marked.locations.inTown(decoded.town.holdsTown, 0, 0, decoded.stands)
	}
	places, moved, locations := decoded.town.bankCampaign().settlePlaces(campaign.Towns, mods.Missions, marked.changed, marked.locations)
	marked.dropped, marked.locations = moved, locations
	if decoded.town != nil {
		_ = seatTownCarriers(townMarked, carrierTown{t: decoded.town, s: &Snapshot{liveEntry: marked.liveEntry, globals: marked.globals, registers: marked.documents, reports: marked.reports, hirePaid: marked.hirePaid, hireMarks: marked.hireMarks, hireFacts: marked.hireFacts, hireMods: marked.hireMods, dead: marked.dead, locations: marked.locations, kept: marked.kept}})
	}
	if marked.changed {
		marked.dropped = slices.Concat(decoded.lost, moved, droppedMissionRows(append(decoded.dropped, places...)))
		if s := decoded.session; decoded.mission != 0 && s != nil && !s.GuestWaiting && s.Guest != nil {
			waiting := &currentSessionData{Guest: s.Guest.Previous, GuestWaiting: true}
			marked.dropped = append(marked.dropped, adoptChangedGuests(waiting, mods)...)
			s.Guest.Previous = waiting.Guest
		} else {
			marked.dropped = append(marked.dropped, adoptChangedGuests(s, mods)...)
		}
	}
	identity, err := restoreMissionIdentity(decoded.mission, decoded.session, mods)
	if err != nil {
		return nil, err
	}
	n := decoded.mission
	quickSpells := decoded.quickSpells
	session, hasSession, err := originalSessionState(sf)
	if err != nil {
		return nil, err
	}
	characterName, err := originalCharacterName(sf, decoded.mission != 0)
	if err != nil {
		return nil, err
	}
	src := &originalSource{saved: saved, mods: marked, sf: sf, quickSpells: quickSpells, campaign: decoded,
		tails: tails, hasTails: hasTails, cellRecords: cellRecords, hasCellRecords: hasCellRecords,
		spellEffects: spellEffects, hasSpellEffects: hasSpellEffects, diaryChars: diaryChars, diaryPlayerRec: diaryPlayerRec,
		session: session, hasSession: hasSession, guest: identity.record, fileView: stated.fileView,
		characterName: characterName, leaves: leaves}
	if decoded.town != nil && marked.locations == nil && pointed != nil {
		src.missingLocations = func(party []mapload.PartyMember) characterLocations {
			rows := mods.Missions.ForHero(campaignHero(identity.record, party))
			return deriveLocations(rows, func(n int) bool { return decoded.town.won[n] }, pointed)
		}
	}
	if n != 0 {
		if leaves != nil {
			leaves.stateMission(src)
		}
		if src.mods.changed && src.mission != nil {
			src.mods.moveClasses(mods, nil, nil, src.mission)
			src.mods.moveRowCodes(src.mission)
		}
		src.projectiles, src.hasProjectiles, err = originalProjectiles(sf)
		if err != nil {
			return nil, damagedSave(err)
		}
		src.missionDocument, src.documentOrigins, src.heldDocument = decodeSavedRecord(saved)
		if doc := src.missionDocument.Document; doc != nil && doc.Head.Mission == 0 {
			doc.Head.Mission = uint32(n)
		}
		if err := validateOriginalApplicationSource(src.missionDocument.Document); err != nil {
			return nil, err
		}
		src.graph, err = currentActorGraph(sf, src.missionDocument, src.documentOrigins)
		if err == nil {
			src.graph, err = src.missionBodyGraph(src.graph)
		}
		if err != nil {
			return nil, src.misfitOf(err)
		}
		src.ground, src.groundIDs, src.hasGround, src.groundUnsupported, err = originalGroundState(sf)
		if err != nil {
			return nil, err
		}
		current := currentActorArchives(src.graph)
		src.pools, err = sf.ActorPools(current...)
		if err != nil {
			return nil, damagedSave(err)
		}
		src.profiles, err = sf.ActorCurrentProfiles(current...)
		if err != nil {
			return nil, damagedSave(err)
		}
		src.corpses, err = sf.CorpseProfiles(current...)
		if err != nil {
			return nil, damagedSave(err)
		}
		src.holdings, err = sf.ActorHoldings(current...)
		if err != nil {
			return nil, damagedSave(err)
		}
		src.books, err = sf.ActorSpellbooks(current...)
		if err != nil {
			return nil, damagedSave(err)
		}
		src.dead, err = sf.DeadActors()
		if err != nil {
			return nil, damagedSave(err)
		}
		src.buildings, src.hasBuildings, err = sf.Buildings()
		if err != nil {
			return nil, damagedSave(err)
		}
		src.virtualCasters, err = sf.VirtualCasters()
		if err != nil {
			return nil, damagedSave(err)
		}
	}
	return src, nil
}

// originalCharacterNameBytes is the size of the original's application name
// field; its last byte is held as the terminator (R2-ENGINE-614).
const originalCharacterNameBytes = 32

// originalCharacterName is the name the second game's mission entry reads
// from the REG Character/Name leaf, which overwrites the name the document
// carried (R2-SESSION-661). A store without the leaf keeps the document's
// name; the getter's default is not modelled. The first game's hero keeps
// the name of his own record (UNIT-686).
func originalCharacterName(sf *sav.File, mission bool) (*string, error) {
	if sf == nil || !mission || !fileCampaign(sf).loadsCharacterName {
		return nil, nil
	}
	node, present, err := sf.StateLeaves().ReadLeaf("/Character/Name")
	if err != nil {
		return nil, err
	}
	if !present {
		return nil, nil
	}
	if node.Dir || node.Type != reg.TypeString {
		return nil, fmt.Errorf("original character name: invalid source shape")
	}
	name := node.Str
	if len(name) >= originalCharacterNameBytes {
		name = name[:originalCharacterNameBytes-1]
	}
	return &name, nil
}

// applyOriginalCharacterName gives the party's starting hero the name the
// second game's REG Character/Name leaf names. OwnName is a companion's mark.
func applyOriginalCharacterName(party []mapload.PartyMember, name *string) {
	if name == nil {
		return
	}
	for i := range party {
		if party[i].StartingHero {
			party[i].Name = *name
			return
		}
	}
}

// originalInstall is the install's values a restore of an original SAV reads:
// the definitions table and body list, the default starting weapon, the
// archives and the text selector labels are drawn in.
type originalInstall struct {
	units       *terrain.UnitSet
	structures  *terrain.StructureSet
	table       *mapload.Table
	bodies      data.BodyList
	startWeapon *data.Weapon
	archives    *Archives
	selector    int
}

// originalInstall is this install's values for a restore of an original SAV.
// The selector is read here, when the restore starts.
func (in *InstallResources) originalInstall() originalInstall {
	selector := in.textSelector()
	return originalInstall{units: in.Units, structures: in.Structures, table: in.Table, bodies: in.Bodies, startWeapon: in.StartWeapon.Value(),
		archives: in.Archives, selector: selector}
}

// restoreOriginalTown builds the between-mission game an original SAV
// describes on this session, which it first clears. A hired-roster refusal
// returns with the error and nothing else changed, because the caller hands in
// a session that is not the running one.
func (s *CampaignSession) restoreOriginalTown(src *originalSource, in originalInstall, campaign Campaign) (RestoredParty, modTownLoss, error) {
	src.nameStandIn(in)
	sf, saved := src.sf, src.saved
	quickSpells, difficulty, restoredTown := src.quickSpells, src.campaign.difficulty, src.campaign.town
	currentSession, currentActions, currentDocument := src.campaign.session, src.campaign.actions, src.campaign.document
	var cityDocument originalCityDocument
	var cityCharacters []sav.Character
	var cityErr error
	cityDocument, cityErr = sf.CityProvenance()
	var partyErr error
	cityCharacters, partyErr = originalCityCharacters(sf, in.table)
	if cityErr == nil && partyErr != nil {
		cityErr = partyErr
	}
	s.clear(campaign)
	s.quickSpells, s.Difficulty, s.Town = quickSpells, difficulty, restoredTown
	s.bindAudience()
	if s.Town != nil && tableFiles(in.table).loadedTavernStock {
		chars, _ := sf.Party()
		s.Town.tavernIDs, s.Town.tavernStockIDs = loadedTavernIDs(saved, chars, in.table), nil
	}
	s.fame = fameFromCurrentTown(restoredTown, currentSession)
	restored, report := RestoreParty(sf, s.nextParty(func() []mapload.PartyMember {
		return MissionParty(in.startWeapon, in.bodies, in.table)
	}), in.bodies, in.table)
	// The current action supplement carries the live city policy (including
	// native-only Book modes). Provenance baselines must remain the semantic
	// source reconstruction used by cold LOAD; otherwise a BookLegacy current
	// value is persisted as a source baseline and the next source-free import
	// rejects its own current-state save. Keep this source party before the
	// current action replaces restored below; NameParty stabilizes its IDs.
	semanticBaseline := mapload.CloneParty(restored)
	mapload.NameParty(semanticBaseline)
	clearRestoredMissionPosition(semanticBaseline)
	var cityObjects *cityObjectTopology
	current, currentChars, hasCurrent, err := restoreCurrentCityParty(currentDocument, currentActions, in.table, &cityObjects)
	records := src.campaign.fileSession != nil
	if err != nil && records {
		current, currentChars, hasCurrent, cityObjects, err = nil, nil, false, nil, src.leaves.misfit(err)
	}
	if err != nil {
		return report, modTownLoss{}, err
	}
	var loadedBag []sim.ItemInstance
	if c := secondOf(s); records && c != nil && len(c.party) != 0 {
		loadedBag = *c.heroBag()
		for i := range loadedBag {
			loadedBag[i] = mapload.SettleCapacity(loadedBag[i], in.table)
		}
	}
	if hasCurrent {
		// Replay takes the timer from the actor before the policy replaces the party.
		if cityErr == nil && !report.Fallback && slices.ContainsFunc(current, func(p mapload.PartyMember) bool { return p.PotionEffect != nil }) {
			_, cityErr = bindOriginalCityActors(currentDocument, semanticBaseline, cityCharacters, in.table)
		}
		// The current party replaces the reconstructed one and what it packed.
		report.Packed = nil
		if currentActions.Town != nil {
			secondPartyItems.takeLoadedBag(current, in.table, loadedBagWeight(cityCharacters, currentChars, in.table))
		}
		restored, cityCharacters = current, currentChars
		keepLoadedTownActors(restored, currentChars, in.table)
		clearRestoredMissionPosition(restored)
	} else {
		mapload.NameParty(restored)
		clearRestoredMissionPosition(restored)
		// A file that states its session in its own tail has no city
		// records of the first game's shapes: its town is built from the
		// party, as a new campaign's is, and the hero's bag is the
		// session's (secondFileSession).
		if records {
			if err := secondPartyItems.takeLoadedPack(restored, in.table, len(loadedBag)); err != nil {
				return report, modTownLoss{}, err
			}
			// A partial town can lack the graph. Keep its readable party.
			if doc, err := sav.DecodeDocumentData(saved); err == nil && !report.Fallback {
				_, _ = bindOriginalCityActors(&doc, restored, cityCharacters, in.table)
			}
			femaleTownParty(restored, cityCharacters, in.table)
			keepLoadedTownActors(restored, cityCharacters, in.table)
		} else if !report.Fallback {
			doc, err := sav.DecodeDocumentData(saved)
			if err != nil {
				return report, modTownLoss{}, err
			}
			actors, err := bindOriginalCityActors(&doc, restored, cityCharacters, in.table)
			if err != nil {
				return report, modTownLoss{}, err
			}
			cityObjects, err = captureOriginalCityTopology(&doc, actors)
			if err != nil {
				return report, modTownLoss{}, err
			}
			for i, member := range restored {
				carry, pieces := member.Carry, cityCharacters[i].Items
				if carry != nil && carry.OrderedStacks == nil && needsPackRecords(carry.ItemInstances, len(pieces)) {
					carry.OrderedStacks = restoredPackRecords(pieces, in.table)
					if mapload.ValidatePartyLoad(member) != nil {
						carry.OrderedStacks = nil
					}
				}
			}
			keepLoadedTownActors(restored, cityCharacters, in.table)
		}
	}
	if currentActions != nil && currentActions.Town != nil {
		currentActions.Town.keepActors(restored)
	}
	cityObjects.publishSessionEntry()
	s.Town.cityObjects = cityObjects
	layersOff, err := applyModPositions(restored, src.mods.layers, tableModContext(in.table).Items, src.mods.changed)
	if err != nil {
		return report, modTownLoss{}, err
	}
	if !hasCurrent {
		cityObjects.renumberPositions(restored)
	}
	loss, err := src.mods.townLoss(saved, restored, cityCharacters, cityObjects, layersOff, in.table)
	if err != nil {
		return report, modTownLoss{}, err
	}
	if err := s.forgetGoneSpells(src, in.table, cityObjects, &loss, restored, semanticBaseline); err != nil {
		return report, modTownLoss{}, err
	}
	if a := currentActions; a != nil && a.Town != nil && a.Town.Loose && len(loss.items) == 0 {
		s.Town.cityObjects = nil
	}
	s.Carried = restored
	if src.missingLocations != nil {
		s.Town.locations = src.missingLocations(restored)
	}
	s.Town.camp = s.Town.campaign()
	// Bind before rebuilding hires: the overlay mutates this party slice,
	// and the hired roster then copies those overlaid values.
	if cityErr != nil {
		s.originalCity = &originalCitySaveState{unavailable: fmt.Errorf("original-compatible town save provenance: %w", cityErr)}
		if doc, err := sav.DecodeDocumentData(saved); err == nil {
			s.originalCity.loadedState = doc.State
		}
	} else {
		bindingParty := restored
		if hasCurrent {
			bindingParty = semanticBaseline
		}
		s.originalCity = bindOriginalCity(cityDocument, cityCharacters, bindingParty, nil, in.table)
		s.originalCity.captureSession(s)
	}
	s.loadDigits(cityCharacters, sf.WordSelection(), tableDialect(in.table))
	for _, p := range sf.Players {
		if p.Participant == 0 {
			s.Town.gold = purseGold(p.Money)
			if currentSession != nil && currentSession.WideGold != nil {
				if word, _ := purseWord(*currentSession.WideGold); word == p.Money {
					s.Town.gold = *currentSession.WideGold
				}
			}
			s.Town.playerColor = uint8(p.Fields.Value["F44"])
			s.Town.loadedMark = s.Town.playerColor > 1
			break
		}
	}
	archived := carrierTown{t: s.Town, player: src.diaryPlayerRec, table: in.table}
	if currentActions != nil {
		archived.rows = currentActions.Town
	}
	if err := seatTownCarriers(townArchive, archived); err != nil {
		return report, modTownLoss{}, err
	}
	// A current SAV binds its group actors through its document, an
	// original file through its provenance.
	if err := s.adoptTownGroups(originalTownInputs{src: src, session: s, hasCurrent: hasCurrent, cityDocument: cityDocument,
		cityErr: cityErr, actions: currentActions, party: s.Carried, chars: cityCharacters}); err != nil {
		return report, modTownLoss{}, err
	}
	if err := s.restoreHiredMercenaries(in.table); err != nil {
		return report, modTownLoss{}, fmt.Errorf("original between-mission save: %w", err)
	}
	s.Town.settleCityGroups(s.Carried)
	return report, loss, nil
}

// restoredTownOffer is the number of missions the saved session had offered.
func (src *originalSource) offered() int {
	if src.campaign.session != nil {
		return src.campaign.session.Offered
	}
	return 0
}

// worldMapReturn is the world-map position the saved town was returning from,
// copied, or nil.
func (src *originalSource) worldMapReturn() *SnapshotMapReturn {
	if a := src.campaign.actions; a != nil && a.WorldMapReturn != nil {
		state := *a.WorldMapReturn
		return &state
	}
	return nil
}

// reportTown prints the between-mission restore line for the town the session
// now holds.
func (s *CampaignSession) reportTown(src *originalSource, report RestoredParty) {
	if src.campaign.progress != nil {
		fmt.Fprintf(os.Stderr, "original between-mission save: %s; campaign main %d selected %d restored; money %d\n",
			report, s.Town.Chapter(), s.Town.selectedMission(), s.Town.Gold())
	} else {
		fmt.Fprintf(os.Stderr, "original between-mission save: %s; no campaign record; fresh campaign state; money %d\n",
			report, s.Town.Gold())
	}
}

// originalMissionPlan is the mission half of a restore before the map exists:
// the candidate, the party restored from the file and the saved purse.
type originalMissionPlan struct {
	candidate  *restoreCandidate
	restored   []mapload.PartyMember
	report     RestoredParty
	savedPurse *uint32
}

// planMission builds the candidate of a mission SAV and its restored party.
// units is the candidate's unit bundle. A refusal changes nothing.
func (src *originalSource) planMission(in originalInstall, units *terrain.UnitSet, selectedMarkers map[int]bool) (*originalMissionPlan, error) {
	src.nameStandIn(in)
	if err := src.readyGoneSpells(in); err != nil {
		return nil, err
	}
	sf, n := src.sf, src.campaign.mission
	restoredTown, currentSession := src.campaign.town, src.campaign.session
	if _, ok := MissionMap(n); !ok {
		return nil, fmt.Errorf("mission %d: not a campaign mission number", n)
	}
	// Map construction and map-dependent validation can still refuse this
	// load. Keep the active session untouched until the complete candidate is
	// ready, using the same prepare/commit boundary as native Restore. Its
	// fallback party must be fresh, never the previous game's Carried roster.
	candidate := &restoreCandidate{
		quickSpells:       src.quickSpells,
		difficulty:        src.campaign.difficulty,
		town:              restoredTown,
		fame:              fameFromCurrentTown(restoredTown, currentSession),
		units:             units,
		worldSelectedOnce: selectedMarkers,
	}
	fresh := MissionParty(in.startWeapon, in.bodies, in.table)
	if src.graph.CurrentPopulation || src.mission.namesParty() {
		fresh = nil
	}
	restored, report := restoreFileParty(sf, fresh, in.bodies, in.table, restoredTown, src.mission, src.mods.changed || restoredTown.hiresLeveled())
	src.mission.seatParty(restored, report.SourceOffsets, src.graph)
	if src.missingLocations != nil {
		restoredTown.locations = src.missingLocations(restored)
	}
	applyOriginalCharacterName(restored, src.characterName)
	mapload.NameParty(restored)
	if src.mods.changed {
		if err := src.mods.loss.takeWaitingLoss(src, in.table, src.mods.loss.spells, restored); err != nil {
			return nil, err
		}
	}
	entry := slices.DeleteFunc(slices.Clone(src.mods.layers), func(l modMarkPosition) bool {
		return !l.party() || !slices.ContainsFunc(restored, func(p mapload.PartyMember) bool { return p.ID == l.Member })
	})
	if _, err := applyModPositions(restored, entry, tableModContext(in.table).Items, src.mods.changed); err != nil {
		return nil, err
	}
	// Until the mission ends the campaign's party is the file's, the
	// World's own heroes, not a fresh one; the mission's end replaces it
	// from the World.
	if !report.Fallback && len(restored) != 0 {
		carried := mapload.CloneParty(restored)
		mapload.NameParty(carried)
		clearRestoredMissionPosition(carried)
		if src.mods.changed {
			for i := range carried {
				townSpells{gone: goneSpells(in.table)}.forget(&carried[i])
			}
		}
		candidate.carried = carried
	}
	var savedPurse *uint32
	for _, p := range sf.Players {
		if p.Participant == 0 {
			money := p.Money
			savedPurse = &money
			break
		}
	}
	if savedPurse != nil {
		candidate.town.gold = purseGold(*savedPurse)
	}
	if currentSession != nil {
		candidate.offered = currentSession.Offered
		if currentSession.MissionGold != nil {
			candidate.town.gold = purseGold(uint32(*currentSession.MissionGold))
			if currentSession.WideGold != nil {
				candidate.town.gold = *currentSession.WideGold
			}
		}
	}
	return &originalMissionPlan{candidate: candidate, restored: restored, report: report, savedPurse: savedPurse}, nil
}

// populationDocument is the decoded document that lists the file's actors: a
// second-game file of the original holds it beside its partial state.
func (src *originalSource) populationDocument() *SnapshotSAVDocument {
	if held := src.heldDocument; held != nil {
		return &SnapshotSAVDocument{Document: held.doc}
	}
	return src.missionDocument
}

// prepareMission is the hook the mission opener runs between decoding the map
// and starting the world. The opener installs the returned fog plane after it.
func (src *originalSource) prepareMission(in originalInstall, plan *originalMissionPlan) func(*alm.Map) (*originalFog, error) {
	sf, n, restored, report := src.sf, src.campaign.mission, plan.restored, plan.report
	graph, dead, hasGround := src.graph, src.dead, src.hasGround
	// The opener installs the returned fog plane after prepare.
	return func(m *alm.Map) (*originalFog, error) {
		if src.mods.changed {
			src.changedMap(m)
		}
		r := OriginalSaveResume{
			Party:    report,
			Mission:  n,
			MapName:  sf.Head.MapName,
			HasWorld: hasGround,
			Label:    asciiLabel(sf.Label, in.selector),
			Heads:    len(sf.Actors),
		}
		for _, p := range sf.Players {
			if p.Participant == 0 {
				r.Outcome, r.Money = p.Outcome, p.Money
				break
			}
		}
		for _, a := range sf.Actors {
			if a.Dead() {
				r.Dead++
			}
		}
		// Retain the saved population before joining exact authored placements.
		if !report.Fallback || graph.CurrentPopulation || src.mission.namesParty() {
			retainSavedActorPlacements(m, graph, dead, src.populationDocument())
		}
		registry, err := prepareOriginalActorRegistry(m, graph, restored, &r)
		if err != nil {
			return nil, src.misfitOf(err)
		}
		if len(src.mods.classes) != 0 {
			registry.numberLast(src.mods.classes, src.archiveObjects())
		}
		censusOriginalBlocks(m, sf, &r)
		// Report after the opener applies the fog plane.
		report := func(applied bool) {
			r.FogApplied = applied
			fmt.Fprintln(os.Stderr, r)
			if src.mods.changed {
				fmt.Fprintln(os.Stderr, missionWords(in.selector).Text("load.mods.kept"))
			}
		}
		g := readOriginalFog(m, sf, &r)
		if g == nil {
			// Optional fog does not suppress actor/equipment restoration.
			g = &originalFog{}
		}
		g.after = func(ms *Mission) error {
			if ms.changedMods = src.mods.changed; ms.changedMods {
				ms.goneSpells = goneSpells(in.table)
			}
			otherBooks := ms.changedMods || src.mods.unmarked
			if otherBooks {
				ms.World.AwaitLoadedBooks()
			}
			l := originalLoad{ms: ms, src: src, in: in, registry: registry, r: &r, candidate: plan.candidate}
			var own []sim.SpellRule
			if gone := src.mods.loss.ending; gone != 0 {
				own = ms.World.LendLoadedSpells(gone)
			}
			for _, step := range originalLoadSteps() {
				if err := step.run(l); err != nil {
					return src.misfitOf(err)
				}
			}
			if err := l.takeLeftThings(); err != nil {
				return err
			}
			if src.mods.aliases != nil {
				ms.ownAliases = src.mods.aliases
				mapload.DeclareScriptItems(ms.World, in.table, ms.ownAliases)
			}
			if err := l.restoreWorldPositions(); err != nil {
				return err
			}
			if len(src.mods.layers) > 0 {
				if err := ms.World.ReleaseIdleSessions(); err != nil {
					return err
				}
			}
			l.endGoneSpells(own)
			if err := l.takeGoneSpells(); err != nil {
				return err
			}
			if err := l.takeGoneClasses(); err != nil {
				return err
			}
			l.returnToMission()
			if otherBooks {
				ms.World.RenewLoadedBooks()
			}
			currentGroups, _, _ := ms.World.SavedGroups()
			r.GroupsRestored, r.GroupIssues = len(currentGroups), ms.World.SavedGroupIssues()
			// Counted last: the document import and the absence policy replace
			// what applyOriginalDiaries carried.
			r.Diaries = len(ms.World.SavedDiaries())
			ms.World.RepairCellEvents()
			ms.originalSaveReport = &r
			return nil
		}
		g.done = report
		return g, nil
	}
}

// restoreWorldPositions puts on each party member, actor and kept body what the
// mark names. The mission start dressed them as their rows state, so each is
// stripped too: the save is the truth.
func (l originalLoad) restoreWorldPositions() error {
	party := slices.DeleteFunc(slices.Clone(l.src.mods.layers), func(p modMarkPosition) bool { return !p.party() })
	items := tableModContext(l.in.table).Items
	off, err := applyModPositions(l.ms.Party, party, items, l.src.mods.changed)
	if err != nil {
		return err
	}
	for i, id := range l.ms.Start.IDs {
		if i < len(l.ms.Party) {
			l.bareLayers(id, slices.DeleteFunc(slices.Clone(party), func(p modMarkPosition) bool { return p.Member != l.ms.Party[i].ID }))
			for _, p := range off {
				if p.Member == l.ms.Party[i].ID {
					l.packLayers(id, false, []modMarkPosition{p}, items)
				}
			}
		}
		if i < len(l.ms.Party) && !l.ms.World.SetPositions(id, l.ms.Party[i].Positions) {
			return modMarkRefusal("invalid wear positions on %q", l.ms.Party[i].ID)
		}
	}
	for _, e := range l.ms.World.Entities() {
		if !slices.Contains(l.ms.Start.IDs, e.ID) && !l.ms.World.SetPositions(e.ID, nil) {
			return modMarkRefusal("invalid wear positions on actor %d", e.ID)
		}
	}
	type wearer struct {
		id   sim.EntityID
		body bool
	}
	var order []wearer
	marks := map[wearer][]modMarkPosition{}
	for _, p := range l.src.mods.layers {
		if p.party() {
			continue
		}
		k := wearer{p.Roster, p.Body}
		if marks[k] == nil {
			order = append(order, k)
		}
		marks[k] = append(marks[k], p)
	}
	for _, k := range order {
		first := marks[k][0]
		member, inRoster := l.ms.Start.Roster[k.id]
		if !inRoster && !first.Unit && !first.Body {
			return modMarkRefusal("unknown roster member %d", k.id)
		}
		one := []mapload.PartyMember{{ID: first.Member}}
		off, err := applyModPositions(one, marks[k], items, l.src.mods.changed)
		if err != nil {
			return err
		}
		worn := one[0].Positions
		if _, live := l.ms.World.Entity(k.id); live || k.body {
			l.bareLayers(k.id, marks[k])
			l.packLayers(k.id, k.body, off, items)
		} else if inRoster {
			for _, p := range marks[k] {
				if v, ok := p.bare(l.src.mods.loss.mods); ok {
					v.Member, v.who = member.ID, member.Name
					l.src.mods.loss.kept.Things = append(l.src.mods.loss.kept.Things, v)
				}
			}
			for _, v := range off {
				row, thing := v.lost(l.src.mods.loss.mods)
				row.Who = member.Name
				l.src.mods.loss.add(row)
				if thing != nil {
					thing.Member, thing.who = member.ID, member.Name
					l.src.mods.loss.kept.Things = append(l.src.mods.loss.kept.Things, *thing)
				}
			}
		}
		if inRoster {
			for _, item := range one[0].CarriedItems {
				packLostPosition(&member, item)
			}
		}
		if k.body {
			if err := l.ms.World.RestoreBodyPositions(k.id, worn); err != nil {
				return modMarkRefusal("invalid wear positions on body %d: %v", k.id, err)
			}
			continue
		}
		if _, live := l.ms.World.Entity(k.id); live && !l.ms.World.SetPositions(k.id, worn) {
			return modMarkRefusal("invalid wear positions on %q", first.Member)
		}
		if inRoster {
			member.Positions = worn
			l.ms.Start.Roster[k.id] = member
		}
	}
	return nil
}

// originalLoad is what an original LOAD step reads and writes: the mission
// the opener built, the source and install the LOAD reads, the actor
// registry the prepare hook built and the report the steps fill.
type originalLoad struct {
	ms       *Mission
	src      *originalSource
	in       originalInstall
	registry *originalActorRegistry
	r        *OriginalSaveResume
	// candidate is the campaign the LOAD commits.
	candidate *restoreCandidate
}

// scriptRecordSource translates the saved actor registry into the record tables
// a script binds against: the registry's units and dead bodies, the saved
// structures, the groups and the players.
func (l originalLoad) scriptRecordSource() scriptRecordSource {
	ms, src := l.ms, l.src
	units := l.registry.numbered()
	base := mapload.ScriptUnits(ms.Map, ms.Party, l.in.table)
	for _, body := range src.dead {
		_, named := units[body.MapUnitID]
		if id, ok := base[body.MapUnitID]; ok && !named && body.MapUnitID != 0 {
			units[body.MapUnitID] = id
		}
	}
	l.bindReturning(units)
	source := scriptRecordSource{
		Units:      units,
		Structures: mapload.ScriptStructures(ms.Map),
		Groups:     make(map[uint32]bool),
		Players:    make(map[uint32]bool),
	}
	if rows, _, ok := ms.World.SavedStructures(); ok {
		source.Structures = make(map[uint16]sim.StructureID)
		authoredWord := make(map[uint16]bool)
		for _, row := range rows {
			word := savedStructureWord(row.AuthoredID)
			if word == 0 {
				continue
			}
			if _, held := source.Structures[word]; !held || row.HasAuthored || !authoredWord[word] {
				source.Structures[word] = row.ID
				authoredWord[word] = row.HasAuthored
			}
		}
	}
	for _, g := range l.registry.groups {
		source.Groups[g.Selector] = true
	}
	for _, player := range src.sf.Players {
		source.Players[uint32(player.Slot)] = true
	}
	return source
}

// bindScriptRecords uses the admitted identities before the session presets
// constants (SAV-1705). A current SAV carries its own compiled program.
func (l originalLoad) bindScriptRecords() error {
	ms, src := l.ms, l.src
	s := ms.World.Script()
	if !src.hasSession || s == nil || s.Extended() || !mapload.BindsScriptRecords(s.Dialect().Profile()) {
		return nil
	}
	if a := src.campaign.actions; a != nil && a.Program != nil {
		return nil
	}
	source := l.scriptRecordSource()
	party, ids := l.scriptParty()
	source.Party = ids
	bind := func() (*sim.Script, error) {
		return ms.bindScript(l.in.table, campaignScriptRefsWith(ms.Map, l.in.table, party, ms.Number, &source))
	}
	program, err := bind()
	if err != nil || program == nil {
		return err
	}
	// The script names a gone unit no more, as after the next LOAD.
	if gone := l.goneMapUnits(source.Units); len(gone) != 0 {
		for _, c := range program.Checks() {
			_, one := gone[c.Unit]
			_, two := gone[c.Unit2]
			src.mods.loss.goal = src.mods.loss.goal || c.HasUnit && one || c.HasUnit2 && two
		}
		for _, number := range gone {
			delete(source.Units, number)
		}
		if program, err = bind(); err != nil || program == nil {
			return err
		}
	}
	return ms.World.RestoreScriptProgram(program)
}

// restoreOutposts uses the placements before LOAD moved or dropped actors.
// If the map no longer builds under the installed mods, keep the templates
// the loaded population supplied. Neither build runs the start actions.
func (l originalLoad) restoreOutposts() error {
	ms, table := l.ms, l.in.table
	if !mapload.Outposts(ms.Map, table).Runs || len(ms.authoredUnits) == 0 {
		return nil
	}
	m := *ms.Map
	m.Units = ms.authoredUnits
	mapload.WithdrawBorderPlacements(&m, table)
	withdrawSavedPartyPlacements(&m, ms.Party)
	source := ms.World
	if !slices.Equal(m.Units, ms.Map.Units) {
		start, err := startMissionFromWith(&m, ms.Address, ms.Number, table, l.src.campaign.difficulty, ms.Party, nil)
		if err == nil {
			source = start.World
		}
	}
	ms.World.AdoptLoadedOutposts(source)
	return nil
}

// originalLoadStep is one step of an original LOAD once the fog plane is
// applied. apply binds the step's arguments from the load; a step without
// apply runs every carrier row that decodes carrier.
type originalLoadStep struct {
	apply   func(l originalLoad) error
	carrier carrierRecord
}

func (s originalLoadStep) run(l originalLoad) error {
	if s.apply != nil {
		return s.apply(l)
	}
	return decodeWorldCarriersFrom(s.carrier, carrierDecode{w: l.ms.World, ms: l.ms, src: l.src, report: l.r, table: l.in.table})
}

// originalLoadSteps is the order of an original LOAD's World writes once the
// fog plane is applied. The after hook runs the steps in table order; a new
// record is placed here, by its row.
func originalLoadSteps() []originalLoadStep {
	return []originalLoadStep{
		{apply: func(l originalLoad) error { return applyOriginalCellTails(l.ms, l.src.tails, l.src.hasTails, l.r) }},
		{apply: func(l originalLoad) error {
			return applyOriginalStructuresCurrent(l.ms, l.src.buildings, l.src.hasBuildings, l.in.table, l.in.archives.Containers, l.src.missionDocument, l.r, l.src.campaign.actions, l.src.sf)
		}},
		{apply: func(l originalLoad) error { l.src.adoptMissionState(l.ms); return nil }},
		{apply: func(l originalLoad) error {
			return applyOriginalCellRecords(l.ms, l.src.cellRecords, l.src.hasCellRecords, l.registry, l.r)
		}},
		{apply: func(l originalLoad) error {
			return applyOriginalSpellEffects(l.ms, l.src.spellEffects, l.src.hasSpellEffects, l.r)
		}},
		{apply: func(l originalLoad) error {
			return applyOriginalProjectiles(l.ms, l.src.projectiles, l.src.hasProjectiles, l.r)
		}},
		{apply: func(l originalLoad) error {
			return applyOriginalGround(l.ms, l.src.ground, l.src.groundIDs, l.src.hasGround, l.src.groundUnsupported, l.in.table, l.r)
		}},
		{apply: func(l originalLoad) error {
			l.src.keepStartRoster(l.ms)
			return admitOriginalActorRegistry(l.ms, l.registry, l.in.table, l.src.missionDocument)
		}},
		{carrier: archiveLiving},
		{apply: originalLoad.bindScriptRecords},
		{apply: func(l originalLoad) error { return applyOriginalSession(l.ms, l.src.session, l.src.hasSession, l.r) }},
		{apply: func(l originalLoad) error {
			return restoreOriginalActors(l.ms, l.src.holdings, l.src.pools, l.src.books, l.in.table, l.r, l.src.profiles)
		}},
		{apply: func(l originalLoad) error {
			return applyOriginalFacings(l.ms, l.src.sf.Actors, l.r.Party.SourceOffsets)
		}},
		{carrier: archiveDead},
		{apply: func(l originalLoad) error {
			corpses := slices.DeleteFunc(slices.Clone(l.src.books), func(b sav.ActorSpellbook) bool { return !b.Corpse })
			if err := applyOriginalActorSpellbooks(l.ms, corpses, l.r); err != nil {
				return err
			}
			return applyOriginalActorProfiles(l.ms, l.src.corpses, l.r)
		}},
		{apply: func(l originalLoad) error { return applyOriginalGroups(l.ms, l.src.dead, l.r) }},
		{apply: func(l originalLoad) error {
			return importSavedDocument(l.ms, l.src.missionDocument, l.src.documentOrigins)
		}},
		{apply: func(l originalLoad) error {
			return restoreOriginalRandomState(l.ms, l.src.campaign.randomSession, l.src.currentRandom)
		}},
		{apply: func(l originalLoad) error {
			return importOriginalCellPlanes(l.ms, l.in.archives.Containers, l.in.table.ModTerrain(), l.src.heldDocument, l.src.mission.heldPlanes())
		}},
		{apply: func(l originalLoad) error { return importSecondPlayers(l.ms, l.src.heldDocument) }},
		{apply: func(l originalLoad) error { return importSavedSackObjects(l.ms, l.ms.savedDocument) }},
		{apply: func(l originalLoad) error { return applyOriginalDying(l.ms, l.r) }},
		{apply: func(l originalLoad) error { return importOriginalActorEffects(l.ms, l.src.heldDocument) }},
		{apply: func(l originalLoad) error {
			return importOriginalWorldEffects(l.ms, l.in.table, l.in.archives.Containers, l.src.heldDocument, l.r)
		}},
		{apply: func(l originalLoad) error { return importRecordedWalks(l.ms, l.src.heldDocument, l.src.mission != nil) }},
		{apply: originalLoad.settleMissionBodies},
		{apply: originalLoad.restoreMissionNumbers},
		// The members of an Outpost are named by the numbers the units keep.
		{apply: originalLoad.restoreOutposts},
		{apply: originalLoad.currentActions},
		{apply: func(l originalLoad) error {
			restoreLoadedRuntimeIDs(l.ms, l.src.missionDocument, l.src.documentOrigins, l.src.campaign.actions)
			return nil
		}},
		{apply: func(l originalLoad) error { return l.src.readMissionApplication(l.ms) }},
		// The selection and the numbered groups above name units by the records
		// they are bound to; the rows take that binding off our own.
		{apply: originalLoad.restoreMissionRows},
		{apply: func(l originalLoad) error { l.ms.resumeBookWalk = true; return nil }},
		{carrier: entryRecord},
	}
}
