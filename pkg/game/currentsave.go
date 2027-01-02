package game

import (
	"encoding/binary"
	"fmt"
	"os"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/random"
	"againrom/pkg/sim"
)

var errSavingUnavailable = fmt.Errorf("saving is not available for this game yet")

// ExportCurrentSave constructs one document from a captured session. The save
// point determines its shape; provenance supplies only unmodelled residue.
func (f *FrontEnd) ExportCurrentSave(s Snapshot, label string) ([]byte, error) {
	s.game = s.game.Normal()
	if err := f.admitSave(s); err != nil {
		return nil, err
	}
	if s.Mission == 0 {
		s.Party = currentCityParty(s.Party, f.Table)
		if len(s.World) != 0 || s.Residue.hasMissionState() {
			return nil, errTownHoldsMission
		}
	}
	s.second, s.Party, s.QuickSpells = s.second.settled(int(s.Mission)), settledParty(s.Party), settledShortcuts(s.QuickSpells)
	shop, err := f.resolveShopSnapshot(s)
	if s.salvage.refuses(err) {
		return nil, err
	} else if err == nil {
		s = shop
	}
	f.seatCarriedCampaignRecord(&s)
	if s.Mission != 0 && f.live != nil && f.live.mission != nil && f.live.mission.state != nil {
		m := f.live.mission.state.Map
		base := sim.Terrain{Cost: mapload.Cost(m), Height: mapload.Height(m)}
		s.terrainBase = &base
	}
	form := editionSavedForms(s.game.Edition())[savedFormKind(s)]
	var doc sav.DocumentData
	if s.Mission == 0 {
		doc, err = f.currentCityDocument(s, form.records.WordSelection())
	} else {
		doc, err = f.currentMissionDocument(s)
	}
	if err != nil {
		return nil, err
	}
	if err := projectCurrentSession(&doc, s, f.Table); s.salvage.refuses(err) {
		return nil, err
	}
	doc.Label = []byte(label)
	doc.Head.MapName = originalMapName(doc.Head.MapName)
	repairSavedParticipants(&doc)
	doc, _, err = sav.ReindexDocumentData(doc)
	if err != nil {
		return nil, err
	}
	if err := projectCurrentRuntimeIDs(&doc, s); s.salvage.refuses(err) {
		return nil, err
	}
	doc, err = sav.CompleteDocumentKeys(doc)
	if err != nil {
		return nil, err
	}
	if err := writeWorldCarriers(carrierSave{f: f, s: &s, doc: &doc}, keysStage); s.salvage.refuses(err) {
		return nil, err
	}
	sealCastSources(&doc)
	repairEquipmentRecords(&doc, nil)
	// A mod that changes no game state is not written into the mark.
	marked := f.ModSet().Marked()
	lifted := marked.Empty() && f.files().liftedSkillWords
	if marked.Empty() && !lifted {
		projectOriginalAttack(&doc)
	}
	if err := markDocumentForMods(&doc, marked, f.modContext().Items, s.markedPositions(f.Table), s.globals, s.registers, s.reports, s.locations, &s); s.salvage.refuses(err) {
		return nil, err
	}
	// The zero session writes no leaf, so a game that never chose a seed
	// writes the bytes it wrote before the session existed; a LOAD of an
	// engine SAV without the leaf begins the zero session again.
	if rs := s.randomSession; rs != (random.Session{}) {
		if err := sav.SetNativeSession(&doc.State, sav.NativeSession{Seed: rs.Seed, Mode: uint32(rs.Mode), Shared: rs.Shared, Reseeds: rs.Reseeds}); s.salvage.refuses(err) {
			return nil, err
		}
	}
	if !lifted {
		clampOriginalLevels(&doc)
	}
	if err := f.clampOriginalView(&doc); s.salvage.refuses(err) {
		return nil, err
	}
	if err := writeWorldCarriers(carrierSave{f: f, s: &s, doc: &doc}, lateStage); s.salvage.refuses(err) {
		return nil, err
	}
	if err := markKeptItemOperands(&doc, f.Table); s.salvage.refuses(err) {
		return nil, err
	}
	if err := stateRuntimeOrphans(&doc, s); s.salvage.refuses(err) {
		return nil, err
	}
	raw, err := sav.EncodeDocumentData(doc)
	if err != nil {
		return nil, err
	}
	// The game's saved form of the document's kind; the engine's own
	// document travels in its leaf where the form writes other records.
	native, leaf, err := form.write(f, s, doc)
	if err != nil {
		return nil, err
	}
	if !leaf {
		return raw, nil
	}
	if s.Mission == 0 {
		// The engine document alone states a town whose rows cannot be built:
		// no row of it is written then, and the LOAD reads that document.
		town, err := markTownFile(native, doc, s)
		for i := 0; err == nil && i < len(townLeafSteps); i++ {
			var written []byte
			if written, err = sav.EncodeDocumentData(town.file); err == nil {
				err = townLeafSteps[i](town, f, written)
			}
		}
		if err == nil {
			native = town.file
		} else {
			fmt.Fprintf(os.Stderr, "town save: only the engine document states this town: %v\n", err)
		}
	}
	if native, err = sav.StoreEngineDocument(native, raw); err != nil {
		return nil, err
	}
	return sav.EncodeDocumentData(native)
}

func (f *FrontEnd) currentMissionDocument(s Snapshot) (sav.DocumentData, error) {
	if s.ghost == nil && f.live != nil && f.live.world != nil {
		ghost := f.live.world.Ghost()
		s.ghost = &ghost
	}
	var w sim.World
	if err := w.UnmarshalBinary(s.World); err != nil {
		return sav.DocumentData{}, err
	}
	decodeWorldCarriers(s, &w)
	if leaveAbsentCarriersOut(&w) {
		raw, err := w.MarshalBinary()
		if err != nil {
			return sav.DocumentData{}, err
		}
		s.World = raw
	}
	// SAV-BLOCK-011/TERR-PASS-053: the caller's own NativeMissionTerrain
	// choice, not whether a prior document exists -- an ordinary mission's
	// own first-ever SAVE also has no prior document, and that save's round
	// trip through this engine still needs currentWorldDocument's baseline
	// per-cell fallback to reload byte for byte. Only NativeMissionTerrain
	// switches this document's own currentSpatial/currentBlockPlaneDelta
	// scope to the sweep-window delta the original writer keeps, and gates
	// the same recompute pass's Capacity/own-weight repair (UNIT-CTOR-004/
	// SAV-792, worldsave.go's own doc comment on currentWorldDocument).
	native := s.NativeMissionTerrain
	var err error
	_ = decodeWorldCarriersFrom(materialRecord, carrierDecode{w: &w, s: &s})
	s.SavedDocument, err = f.materializeCurrentWorld(s, &w)
	if err != nil {
		return sav.DocumentData{}, err
	}
	campaign, err := f.campaignRecord(s, missionRecord)
	if s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	} else if err == nil {
		s.Campaign = campaign
	}
	s.CampaignState = true
	return currentWorldDocument(s, native, f.Table)
}

func (f *FrontEnd) currentCityBase(s Snapshot, wordSelection bool) (sav.DocumentData, []int, error) {
	return cityBaseDocument(f.Table, s, wordSelection)
}

// cityBaseDocument is the city document skeleton of a snapshot's party: its
// units, groups and application state, over the definition table.
func cityBaseDocument(table *mapload.Table, s Snapshot, wordSelection bool) (sav.DocumentData, []int, error) {
	empty := func(objects []sav.CityObjectData, u *sav.CityUnitData, p mapload.PartyMember, t *mapload.Table, owner uint32, seq *int) ([]sav.CityObjectData, error) {
		u.ContainerFlag, u.ContainerTails[0] = 1, p.PackAt().Field(sim.NewPackIndex)
		u.Equipment = make([]archiveIndex, 13)
		if p.Book.WirePresent(p.KnownSpells) {
			u.SpellbookFlag, u.SpellbookCount = 1, 1
		}
		return objects, nil
	}
	applyHuman := func(unit *sav.CityUnitData, member mapload.PartyMember, table *mapload.Table) error {
		if err := (cityHumanSource{town: true}).write(unit, member, table); s.salvage.refuses(err) {
			return err
		}
		// The member's held placement cell is the cell the town SAVE names.
		if c := member.Saved; c != nil && c.Cell.X >= 0 && c.Cell.X <= 0xff && c.Cell.Y >= 0 && c.Cell.Y <= 0xff && len(unit.Token) >= 2 {
			binary.LittleEndian.PutUint16(unit.Token, uint16(c.Cell.Y)<<8|uint16(c.Cell.X))
		}
		if _, current := currentCityHumanTails(member); current {
			return nil
		}
		if s.OriginalCity != nil && s.CityObjects != nil {
			if tails, retained := cityHumanTailsByParty(s.CityObjects.HumanTails, member.ID); retained {
				copy(unit.RawA6[22:24], tails[0][:])
				copy(unit.Raw114[22:24], tails[1][:])
				copy(unit.RawD4[40:42], tails[2][:])
			}
		}
		return nil
	}
	ids := townRuntimeIDs(s.Party, s.OriginalCity)
	ids.carry(s.Party, s.partyIDs)
	city, err := nativeCityDataConstruct(s.Party, nil, table, s.Difficulty, empty, applyHuman, ids)
	if err != nil {
		return sav.DocumentData{}, nil, err
	}
	if err := writeTownActors(&city, s.Party); s.salvage.refuses(err) {
		return sav.DocumentData{}, nil, err
	}
	if err := writeTownPlayerColor(&city, s.playerColor); s.salvage.refuses(err) {
		return sav.DocumentData{}, nil, err
	}
	order := writeCityGroups(&city, s.Party, s.cityGroups)
	city.MapName = s.LastMap
	if err := nativeCityPlayerFormation(&city, s.ApplicationState, nil, s.townOptions); s.salvage.refuses(err) {
		return sav.DocumentData{}, nil, err
	}
	if err := projectCityApplication(&city, s.ApplicationState, gameBookRows(s.game), s.townOptions); s.salvage.refuses(err) {
		return sav.DocumentData{}, nil, err
	}
	writeTownGroups(&city, s.townOptions, cityNumberedUnits(city, s.Party), wordSelection)
	base, err := sav.CityFromData(city)
	if err != nil {
		return sav.DocumentData{}, nil, err
	}
	doc, err := base.DocumentData()
	if err != nil {
		return sav.DocumentData{}, nil, err
	}
	nativeCityHeadRows(&doc, s.Party, table)
	grafted, err := graftSnapshotCityResidue(doc, s)
	if s.salvage.refuses(err) {
		return sav.DocumentData{}, nil, err
	} else if err == nil {
		doc = grafted
	}
	if err := seatTownCarriers(townWrite, carrierTown{s: &s, doc: &doc}); s.salvage.refuses(err) {
		return sav.DocumentData{}, nil, err
	}
	return doc, order, nil
}

func (f *FrontEnd) currentCityDocument(s Snapshot, wordSelection bool) (sav.DocumentData, error) {
	doc, order, err := f.currentCityBase(s, wordSelection)
	if err != nil {
		return sav.DocumentData{}, err
	}
	projection, err := newCityObjectProjection(s.CityObjects, s.Party, f.Table)
	if err != nil {
		return sav.DocumentData{}, err
	}
	if err := projection.constructSpellRecords(doc); s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	keys, err := reserveCurrentCityDocumentKeys(doc, projection.graph, 65536)
	if err != nil {
		return sav.DocumentData{}, err
	}
	b := generatedDocumentBuilder{doc: doc, table: f.Table, reservedKeys: keys}
	b.reserveCurrentParty(s.Party)
	a := currentActionData{Version: 1}
	if f.Table != nil && f.Table.TerrainCosts != nil {
		a.WriterCarriers = currentWriterCarriers
	}
	var actors []archiveIndex
	for i, r := range doc.Objects {
		if r.Class == "Human" || r.Class == "Unit" {
			actors = append(actors, archiveIndex(i+1))
		}
	}
	if len(actors) != len(s.Party) {
		return sav.DocumentData{}, fmt.Errorf("city actor construction lost a party member")
	}
	if order != nil {
		// The document lists actors group by group. Bind each back to its
		// party member, which is the order everything below reads.
		byMember := make([]archiveIndex, len(actors))
		for k, member := range order {
			byMember[member] = actors[k]
		}
		actors = byMember
	}
	if err := projection.emit(&b, &a); s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	for i, index := range actors {
		if err := projection.holdings(&b, index, s.Party[i]); s.salvage.refuses(err) {
			return sav.DocumentData{}, err
		}
		if dose := s.Party[i].PotionEffect; dose != nil {
			record, err := newEffectAttachment(mapload.SpellGameOf(f.Table), *dose)
			if err != nil {
				// An older unrepresentable record stays in the city policy.
				continue
			}
			if _, err := appendActorEffect(&b.doc, index, record); err != nil {
				return sav.DocumentData{}, err
			}
			actor := &b.doc.Objects[index-1]
			mask, err := savedStructureValue(actor, "U144")
			if s.salvage.refuses(err) {
				return sav.DocumentData{}, err
			}
			savedObjectSetValue(actor, "U144", mask|1)
		}
	}
	if err := writeTownDiaries(&b, s.Party, actors); s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	b.doc.GlobalDWord = cityHireCost(s, f.Table)
	for _, index := range b.doc.Players {
		p := &b.doc.Objects[index-1]
		mustSetValue(p, "Money", sim.PurseWord(int64(s.Gold)))
		mustSetText(p, "Name", nativeCityHeroOf(s.Party).Name)
	}
	if err := projectCurrentCityParty(&b.doc, s.Party, actors, &a, f.Table); s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	if err := writeKeptOrderKeys(&b.doc, s.Party, actors); s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	campaign, err := f.campaignRecord(s, townRecord)
	if s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	b.doc, _, err = sav.ReindexDocumentData(b.doc)
	if err != nil {
		return sav.DocumentData{}, err
	}
	doc, err = sav.ProjectDocumentCampaign(b.doc, campaign)
	if err != nil {
		return sav.DocumentData{}, err
	}
	difficulty, err := campaignDifficulty(int64(s.Difficulty))
	if s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	writeDifficulty(&doc, campaignOf(s.game), difficulty)
	shortcuts, err := quickSpellsToOriginalIndices(s.QuickSpells, campaignOf(s.game))
	if s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	writeQuickSpellLeaf(&doc, shortcuts)
	return doc, nil
}

func (b *generatedDocumentBuilder) currentCityHoldings(index archiveIndex, member mapload.PartyMember, a *currentActionData, locations ...*[]currentPartyHoldingLocation) error {
	projection, err := newCityObjectProjection(nil, []mapload.PartyMember{member}, b.table)
	if err != nil {
		return err
	}
	if err := projection.emit(b, a); err != nil {
		return err
	}
	return projection.holdings(b, index, member, locations...)
}
func currentCityItem(item sim.ItemInstance, t *mapload.Table) sim.ItemInstance {
	kind := item.Kind
	item = cityItemWeight(mapload.SourceConstructedItem(item, t))
	item.Kind = kind
	item.ObjectID = 0
	return item
}

// townApplicationOptions selects with the source directory kinds, then captures
// canonical names for the transient town options used by the native producers.
func townApplicationOptions(city *SnapshotOriginalCity) ([]sav.CityStateRecordData, error) {
	if city == nil {
		return nil, nil
	}
	state := sav.DocumentStateData{RootKind: city.Document.State.RootKind, DirectoryRecords: city.Document.State.DirectoryRecords, ValueRecords: city.Document.State.ValueRecords}
	if city.Unavailable != "" {
		state = city.loadedState
	}
	var out []sav.CityStateRecordData
	for _, path := range append([]string{"/GameOptions/Formation"}, cityApplicationLeaves...) {
		value, present, err := state.ReadLeaf(path)
		if err != nil {
			return nil, err
		}
		if present && value.Kind == 2 {
			out = append(out, sav.CityStateRecordData{Path: path, Value: value})
		}
	}
	for n := range sav.ObjectGroups {
		if value, present, err := state.ReadLeaf(sav.ObjectGroupPath(n)); err == nil && present && (value.Kind == 6 || value.Kind == 2) {
			out = append(out, sav.CityStateRecordData{Path: sav.ObjectGroupPath(n), Value: value})
		}
	}
	return inGameBookOrder(out, savedSession(state)), nil
}
