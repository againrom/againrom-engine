package game

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"

	"againrom/pkg/base"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// currentMissionRows is what a mission file in the second game's records
// states beside them in the actions leaf, for a LOAD that has no engine
// document: what the records cannot hold.
type currentMissionRows struct {
	// Kinds are the units' kinds. A unit no row names keeps the kind LOAD
	// gives his record.
	Kinds []currentMissionKind `json:",omitempty"`
	// Party and Roster are the members and the constructed persons who are
	// units of our own: what they entered the mission with.
	Party  []currentMissionPerson `json:",omitempty"`
	Roster []currentMissionPerson `json:",omitempty"`
	Groups *currentMissionGroups  `json:",omitempty"`
	// Traversal is the order the units act in, by their Token Identity keys.
	Traversal []uint32 `json:",omitempty"`
	// Relations are the cells of the relation matrix the file states otherwise.
	Relations []sim.RelationCell `json:",omitempty"`
	// Activity are the script marks of Groups whose records hold another.
	Activity []sim.CurrentROM2GroupActivity `json:",omitempty"`
	// Unlisted are the marked Group records that count for nothing in the
	// World, which does not list their Groups.
	Unlisted []sim.CurrentROM2GroupActivity `json:",omitempty"`
	// Listed is the whole list of Groups of a mission of our own, in the place
	// of Activity and Unlisted: it was made at the map's start, and LOAD makes
	// one of the units that stand now. A file without the row states no list.
	Listed *currentMissionList `json:",omitempty"`
	// ScriptNames are what the records left out of the script name.
	ScriptNames []currentMissionNames `json:"Names,omitempty"`
	// Numbers are the numbers of the units in the World.
	Numbers []currentMissionNumbers `json:",omitempty"`
	// Apart are the members of the party the records do not name as such.
	Apart []currentMissionMember `json:",omitempty"`
	// Beside are the units of the party's Player who are no members and whom a
	// LOAD of the records alone takes for some, by the keys of their records.
	Beside []uint32 `json:",omitempty"`
	// EntityIDFloor is the lowest number a new actor may take, absent where it
	// is the one after the last actor and body.
	EntityIDFloor uint64 `json:",omitempty"`
	// Random is the World's random stream and the session it belongs to.
	Random *uint64 `json:",omitempty"`
	// Unclocked are the units whose action clock has not begun.
	Unclocked []uint32 `json:",omitempty"`
	// RuntimeOrphans are the runtime ids no object carries.
	RuntimeOrphans []uint16 `json:",omitempty"`
	// Motions are the turns, steps and walks the records give otherwise. An
	// Entity in them is the key of the unit's record.
	Motions []sim.MissionMotion `json:",omitempty"`
	// Steps are the last steps of the units that stand.
	Steps []currentMissionSteps `json:",omitempty"`
	// Actions are the orders, the attacks and the casts of all units, by the
	// keys of their records.
	Actions *sim.MissionActions `json:",omitempty"`
	// Spells are the effects the mission cast itself.
	Spells *currentMissionSpells `json:",omitempty"`
	// Form is the spatial form of a mission no LOAD began: the records of any
	// save give a World cell planes and a roster of a save's buildings.
	Form *sim.NativeForm `json:",omitempty"`
	// Order is a party of three or more in its own order, by the keys of the
	// members' records: the list of the records is the order of the file.
	Order []uint32 `json:",omitempty"`
	// Costs are the cells whose cost is not the one a LOAD gives of the map: a
	// recompute left it, and the records have no plane of costs.
	Costs []sim.CurrentCellCost `json:",omitempty"`
	// Unrecorded are the cells without a record, which the file has one for:
	// SAVE writes it for a unit whose cell never had one.
	Unrecorded []uint16 `json:",omitempty"`
	// Untailed are the cells with a record and no trigger: SAVE writes an empty
	// one, and a unit of several cells stops its walk over events at a cell
	// that has one (requestFootprintCasts).
	Untailed []uint16 `json:",omitempty"`
	// Recordless are the cells with a trigger or slots and no record, which the
	// file has one for.
	Recordless []uint16 `json:",omitempty"`
	// Slotless are the cells with a record and no slots, which the file has
	// slots for, and those of Recordless without slots.
	Slotless []uint16 `json:",omitempty"`
	// Events are the cells whose record holds the trigger a script put there in
	// play (sim.World.EventCells).
	Events []uint16 `json:",omitempty"`
	// Unpriced are the cells without a building which the file has a record for
	// and a loaded mission without cell planes holds no price of.
	Unpriced []uint16 `json:",omitempty"`
	// MadeOwner is the owner word of the relation matrix SAVE made for a
	// mission without one.
	MadeOwner uint32 `json:",omitempty"`
	// Bodies are the units that fell in the mission, by the keys of their
	// records, which hold all they were (sim.MissionBody).
	Bodies []sim.MissionBody `json:",omitempty"`
	// Words are the words of units whose records hold the original's fixed ones.
	Words []currentMissionWords `json:",omitempty"`
	// Weighed are the codes of the item table: LOAD puts the things of all
	// records in it.
	Weighed []uint16 `json:",omitempty"`
	// Scorched are the burnt cells the map shows.
	Scorched []uint16 `json:",omitempty"`
	// Owners are the owners of the projectiles in flight, which the map draws
	// them by.
	Owners []sim.ProjectileOwner `json:",omitempty"`
	// Kept is the play no record holds (currentMissionKept).
	Kept *currentMissionKept `json:",omitempty"`
	// Marks are the marks of spells on the units and their last book spells.
	Marks []sim.MissionMark `json:",omitempty"`
	// Claims are the claims the walks of the bodies left, with their Groups.
	Claims []sim.BodyClaim `json:",omitempty"`
	// Planes are the cells whose block bytes a LOAD of the records changes.
	Planes []sim.SavedActorBlock `json:",omitempty"`
	// Tokens are those of the loaded effects, ended ones too, where the records
	// give others.
	Tokens *currentMissionTokens `json:",omitempty"`
	// Casters are the casting buildings, where an owner has no Player's record.
	Casters []sim.BuildingCaster `json:",omitempty"`
	// Sacks are the things on the ground that leave their weight and operands
	// to the item table: a record states them for every thing.
	Sacks []sim.PlainSack `json:",omitempty"`
	// Codes are the equipment codes the item table has no operands for: the
	// units of a record make LOAD build them (mapload.DeclareSourceConstructors).
	Codes []uint16 `json:",omitempty"`
	// NoHealing are the Players without a healing policy, whose mages heal
	// by the rule without one: a Player's record always states a share.
	NoHealing []uint32 `json:",omitempty"`
	// Reserves are the mana reserves of units that are not their Player's: the
	// second game's derive sets a fixed one, and a record of a unit has none.
	Reserves []currentMissionReserve `json:",omitempty"`
	// AutoSpells are the series of automatic spells: a unit's command has one
	// place, which holds the first spell of his series.
	AutoSpells []currentMissionSeries `json:",omitempty"`
	// Balances and SackGold are the money of Players and of sacks above what
	// 32 bits hold (sim.CurrentWorldPolicy).
	Balances []byte `json:",omitempty"`
	SackGold []byte `json:",omitempty"`
	// Waiting is what waits beside the World for time to go on.
	Waiting *missionWaiting `json:",omitempty"`
	// Screen is what the driver shows of the mission.
	Screen *missionScreen `json:",omitempty"`
	// Spare is the random session of a mission without the session leaf that
	// LOAD reads by these rows when the engine document does not open.
	Spare *sav.NativeSession `json:",omitempty"`
}

// currentMissionKind is one kind and the Token Identity keys of its units. A
// row without keys is every unit the other rows do not name. Recorded units
// keep the kind LOAD gives them.
type currentMissionKind struct {
	Units    []uint32 `json:",omitempty"`
	Recorded bool     `json:",omitempty"`
	Kind     sim.ActorKind
}

// currentMissionReserve is a mana reserve in percent and the keys of its units.
type currentMissionReserve struct {
	Percent uint32
	Units   []uint32
}

// currentMissionSeries is the series of the unit whose record has the key Unit.
type currentMissionSeries struct {
	Unit       uint32
	AutoSpells sim.AutoSpells `json:"AutoSpell"`
}

// missionSeries are the series of w's units by the keys of their records.
func missionSeries(w *sim.World, keys map[sim.EntityID]uint32) (out []currentMissionSeries) {
	for _, e := range w.EntityView() {
		if key := keys[e.ID]; key != 0 && e.AutoSpells.Series() {
			out = append(out, currentMissionSeries{Unit: key, AutoSpells: e.AutoSpells})
		}
	}
	return out
}

// missionReserves are the reserves of held by the keys of the units.
func missionReserves(held *currentActionData, keys map[sim.EntityID]uint32) (out []currentMissionReserve) {
	for _, id := range slices.Sorted(maps.Keys(held.Values)) {
		r := held.Values[id].ManaReserve
		if r == nil || keys[id] == 0 {
			continue
		}
		at := slices.IndexFunc(out, func(o currentMissionReserve) bool { return o.Percent == r.Value })
		if at < 0 {
			at, out = len(out), append(out, currentMissionReserve{Percent: r.Value})
		}
		out[at].Units = append(out[at].Units, keys[id])
	}
	return out
}

// currentMissionPerson is a member whose Entity is zero: the LOAD numbers its
// actors anew, and Unit is his record's key.
type currentMissionPerson struct {
	Unit   uint32
	Member currentPartyMember
}

// leftOutMissionRow says that one row does not fit. What it is about goes on
// by the records, and the other rows hold.
func leftOutMissionRow(err error) {
	fmt.Fprintf(os.Stderr, "mission save: a row of the leaf %s is left out: %v\n", sav.NativeActionsName, err)
}

// stateMissionRows writes the rows where they can be built; the engine document
// states the mission in any case.
func stateMissionRows(s Snapshot, w *sim.World, table *mapload.Table, doc, out *sav.DocumentData) {
	if err := writeMissionRows(s, w, table, doc, out); err != nil {
		fmt.Fprintf(os.Stderr, "mission save: only the engine document states what the records cannot hold: %v\n", err)
	}
}

// writeMissionRows puts in out, the file's records, what the World w and the
// party of s hold beside the records. doc is the engine's own document, which names each
// actor's record. Every file gets the leaf: by it LOAD knows the file for one
// of ours.
func writeMissionRows(s Snapshot, w *sim.World, table *mapload.Table, doc, out *sav.DocumentData) error {
	held, err := readCurrentActions(doc)
	if err != nil || held == nil {
		return err
	}
	keys := missionUnitKeys(held, doc)
	kinds := w.ActorKinds()
	rows := currentMissionRows{}
	if rows.Kinds, err = groupMissionKinds(kinds, keys); err != nil {
		return err
	}
	rows.stateWorld(w, doc, out, held, keys)
	rows.stateClocks(w, keys)
	rows.Sacks, rows.Codes, rows.NoHealing = w.PlainSacks(), w.PlainCodes(), playersWithoutHealing(w, out)
	records, err := missionUnitRecords(out)
	if err != nil {
		return err
	}
	rows.Numbers, rows.Steps = missionNumbers(keys, records), missionStepRows(w, keys)
	rows.stateMotions(w, out, records, keys)
	rows.stateActions(w, out, records, keys)
	rows.Waiting, rows.Screen = missionWaitingOf(w, held, keys), missionScreenOf(held, keys)
	if held.Policy != nil {
		rows.Balances, rows.SackGold = held.Policy.WideBalances, held.Policy.WideSackGold
	}
	rows.Spells, rows.Form = missionSpells(w, doc, out, held, keys), w.NativeForm()
	if rows.Form != nil && !rows.Form.Imported && held.Policy != nil && held.Policy.ROM2 != nil {
		rows.Activity, rows.Unlisted = nil, nil
		rows.Listed = &currentMissionList{Rows: held.Policy.ROM2.Groups}
	}
	rows.ScriptNames = missionScriptNames(w, keys)
	if rows.heldPlanes() {
		rows.Unrecorded, rows.Untailed = unrecordedCells(held)
		rows.Recordless = beyondUnrecorded(held.AbsentCellRecords, rows.Unrecorded)
		rows.Slotless = beyondUnrecorded(held.AbsentMotionCells, rows.Unrecorded)
		rows.Events = w.EventCells()
	} else if rows.Form.Imported {
		// The form of a mission of ours keeps the cells with a building alone.
		for _, c := range absentStructureCells(out, w) {
			rows.Unpriced = append(rows.Unpriced, c.Cell)
		}
	}
	rows.stateRecords(w, out, records, keys)
	rows.Casters, rows.Reserves = unownedBuildingCasters(w, out), missionReserves(held, keys)
	rows.AutoSpells = missionSeries(w, keys)
	own := make(map[sim.EntityID]bool, len(kinds))
	for _, k := range kinds {
		own[k.ID] = k.Kind.Own() && keys[k.ID] != 0
	}
	people := func(from []currentPartyMember, admits func(id sim.EntityID) bool) (to []currentMissionPerson) {
		for _, p := range from {
			if id := p.Entity; own[id] && p.Template == nil && admits(id) {
				p.Entity = 0
				to = append(to, currentMissionPerson{Unit: keys[id], Member: p})
			}
		}
		return to
	}
	member := func(id sim.EntityID) bool {
		return slices.ContainsFunc(held.Party, func(p currentPartyMember) bool { return p.Entity == id })
	}
	rows.Party = people(held.Party, func(sim.EntityID) bool { return true })
	rows.Roster = people(held.Roster, func(id sim.EntityID) bool {
		// A person the map placed has his entry from the map's start.
		e, ok := w.Entity(id)
		return ok && e.MapUnitID == 0 && !member(id)
	})
	rows.stateApart(s, w, table, held, keys)
	rows.stateBeside(s, table, out, keys)
	rows.Costs = slices.Clone(held.CellCosts)
	for _, r := range held.CellPlaneResidue {
		if r.Fields&currentPlaneCost != 0 {
			rows.Costs = append(rows.Costs, sim.CurrentCellCost{Cell: r.Cell, Cost: r.Cost})
		}
	}
	if len(held.Party) > 2 {
		for _, p := range held.Party {
			rows.Order = append(rows.Order, keys[p.Entity])
		}
	}
	session, stated, refused := missionFileSession(doc, held)
	head := stated && !begunHere(w, table)
	if head {
		rows.stateKept(held, keys)
	} else if stated {
		rows.Spare = &session
	}
	if err := writeTownRows(out, &currentActionData{Version: 1, Mission: &rows, Town: missionTownRows(held.Session, out.SecondTail)}); err != nil {
		return err
	}
	if refused != nil || !head {
		return refused
	}
	return sav.SetNativeSession(&out.State, session)
}

// playersWithoutHealing are the slots of file's Player records whose World has
// no healing policy.
func playersWithoutHealing(w *sim.World, file *sav.DocumentData) (out []uint32) {
	for i := range file.Objects {
		if file.Objects[i].Class != "Player" {
			continue
		}
		slot, err := savedStructureValue(&file.Objects[i], "Slot")
		if _, present := w.AutoHealing(slot); err == nil && !present && !slices.Contains(out, slot) {
			out = append(out, slot)
		}
	}
	return out
}

// missionFileSession is the random session of a mission its file's records and
// rows can state. They cannot under a mod, whose mark names objects by their
// numbers in the engine document, nor where a number of held is above its field
// in the records and no row states it (exceedsSAV). In the session leaf it makes
// LOAD read them, but for a mission that keeps the engine document first
// (begunHere).
func missionFileSession(doc *sav.DocumentData, held *currentActionData) (session sav.NativeSession, stated bool, err error) {
	if _, marked, err := sav.NativeMods(doc.State); marked || err != nil {
		return session, false, err
	}
	if doc.WideArchive() || held.exceedsMissionRows(doc) {
		return session, false, nil
	}
	session, _, err = sav.ReadNativeSession(doc.State)
	return session, err == nil, err
}

// missionTownRows are the rows of the campaign a mission of session s belongs
// to, beside tail, the campaign tail of its file. The tail keeps the client's
// cells of every campaign, so the rows do not repeat them.
func missionTownRows(s *currentSessionData, tail *sav.SecondTail) *currentTownRows {
	if !s.statesCampaign() || tail == nil {
		return nil
	}
	c := s.Second.clone()
	file := &currentSecondCampaign{Bank: c.Bank, Available: secondCatalogPlaces(tail.Locations), Shop: fileSecondShop(tail)}
	if int(tail.Current) < len(file.Available) {
		file.Current = file.Available[tail.Current]
	}
	out := townRows(*s, Snapshot{second: c, Won: s.Won}, Snapshot{second: file}, 0, false)
	// The LOAD of a mission starts from the install's campaign, that of a town
	// from one without chapters, whose labels townRows leaves out.
	out.Session.OfferLabels = s.OfferLabels
	if out.Tail = (&secondTailKept{Pairs: slices.Clone(secondNewPairs)}); c.Kept != nil {
		out.Tail = c.Kept
		out.Tail.Cells = nil
	}
	for i, v := range c.Bank {
		if v != tail.Bank[i] {
			out.Bank = append(out.Bank, currentBankCell{Cell: uint16(i), Value: v})
		}
	}
	out.EntryTown = c.EntryTown
	return out
}

// missionSession is the session of the campaign whose mission file has the
// leaves and the tail file; file itself without such rows.
func missionSession(leaves *fileLeaves, file *currentSessionData, game base.Game) (*currentSessionData, error) {
	if leaves == nil || leaves.mission == nil || leaves.mission.Town == nil || !file.statesCampaign() {
		return file, nil
	}
	s, err := leaves.mission.Town.session(file, game)
	if err != nil {
		return file, leaves.misfit(err)
	}
	if kept := s.Second.Kept.clone(); kept != nil && file.Second.Kept != nil {
		kept.Cells = file.Second.Kept.Cells
		s.Second.Kept = kept
	}
	return s, nil
}

// seatParty puts the restored party in the order its file's rows give. The
// first member is the hero in any order.
func (r *currentMissionRows) seatParty(party []mapload.PartyMember, offsets []int, graph sav.SavedActorGraph) {
	if r == nil || len(r.Order) == 0 || len(offsets) != len(party) || len(party) < 3 {
		return
	}
	place := map[int]int{}
	for _, a := range graph.Actors {
		if at := slices.Index(r.Order, a.Identity); at >= 0 && a.Identity != 0 {
			place[a.Off] = at + 1
		}
	}
	seats := make([]int, len(party))
	for i := range seats {
		seats[i] = i
		if place[offsets[i]] == 0 {
			return
		}
	}
	slices.SortStableFunc(seats[1:], func(a, b int) int { return place[offsets[a]] - place[offsets[b]] })
	members, from := slices.Clone(party), slices.Clone(offsets)
	for i, at := range seats {
		party[i], offsets[i] = members[at], from[at]
	}
}

// groupMissionKinds gives units of one kind one row, in entity order. The
// largest row of our own units names none of them where it is longer than the
// recorded units' row, which then names its own.
func groupMissionKinds(kinds []sim.ActorKindRow, keys map[sim.EntityID]uint32) ([]currentMissionKind, error) {
	var out []currentMissionKind
	at := map[string]int{}
	recorded, rest := -1, -1
	for _, k := range kinds {
		key := keys[k.ID]
		if key == 0 {
			continue
		}
		name := ""
		if k.Recorded {
			k.Kind = sim.ActorKind{}
		} else {
			raw, err := sim.SparseJSON(k.Kind)
			if err != nil {
				return nil, err
			}
			name = string(raw)
		}
		i, seen := at[name]
		if !seen {
			i = len(out)
			at[name] = i
			out = append(out, currentMissionKind{Recorded: k.Recorded, Kind: k.Kind})
			if k.Recorded {
				recorded = i
			}
		}
		out[i].Units = append(out[i].Units, key)
	}
	for i := range out {
		if i != recorded && out[i].Kind.Own() && (rest < 0 || len(out[i].Units) > len(out[rest].Units)) {
			rest = i
		}
	}
	if rest >= 0 && (recorded < 0 || len(out[rest].Units) > len(out[recorded].Units)) {
		out[rest].Units = nil
	} else if recorded >= 0 {
		out = slices.Delete(out, recorded, recorded+1)
	}
	return out, nil
}

// readMissionRows reads the actions leaf of a mission file.
func readMissionRows(raw []byte) (*currentActionData, error) {
	a, err := decodeCurrentActions(raw)
	if err != nil {
		return nil, err
	}
	if a.Version != 1 || a.Mission == nil {
		return nil, fmt.Errorf("version %d holds no mission rows of this build", a.Version)
	}
	return a, nil
}

// keepStartRoster keeps the entries the map's start gave its persons, before
// the actor registry makes them anew out of the records.
func (src *originalSource) keepStartRoster(ms *Mission) {
	if src.mission != nil {
		src.startRoster = maps.Clone(ms.Start.Roster)
	}
}

// restoreMissionRows gives the World, its units and the persons what the
// file's rows state. A row of one unit, order, effect or cell that does not
// fit is left out alone. The kinds of the units, the registry of Groups and
// the members of the party stand together: where one of them does not fit the
// leaf is not of this file, and no row changes anything (fileLeaves.misfit).
func (l originalLoad) restoreMissionRows() error {
	if l.src.mission == nil {
		return nil
	}
	if err := l.applyMissionRows(l.src.mission); err != nil {
		return l.src.leaves.misfit(err)
	}
	return nil
}

// errNoMember: the records name no member of the party, and no row fits.
var errNoMember = errors.New("the party has no member")

func (l originalLoad) applyMissionRows(rows *currentMissionRows) error {
	records := l.src.populationDocument().bodyRecords()
	if records == nil {
		return fmt.Errorf("the records are not complete")
	}
	units, err := l.missionUnits(records)
	if err != nil {
		return err
	}
	kinds, err := units.kinds(l.ms.World, rows.Kinds)
	if err != nil {
		return err
	}
	c := rows.continuation(records, units)
	c.ScriptNames = rows.namedByScript(l.ms.World, units)
	rows.records(&c, units)
	rows.Kept.by(units, &c)
	world := *l.ms.World
	if rows.Groups != nil {
		if err := rows.Groups.restore(&world); err != nil {
			return err
		}
	}
	// After the Groups: a member's archive number follows his unit's kind.
	if err := world.RestoreActorKinds(kinds); err != nil {
		return err
	}
	world.RestorePlainSacks(rows.Sacks)
	world.RestorePlainCodes(rows.Codes)
	world.ForgetAutoHealing(rows.NoHealing...)
	effects := l.ms.savedDocument
	if rows.Spells != nil {
		own := world
		if family, err := rows.Spells.restore(&own, effects, units); err != nil {
			leftOutMissionRow(err)
		} else {
			next := *effects
			next.LoadedEffects = family
			world, effects = own, &next
		}
	}
	own := world
	if family, err := restoreMissionTokens(&own, effects.LoadedEffects, rows.Tokens); err != nil {
		leftOutMissionRow(err)
	} else {
		next := *effects
		next.LoadedEffects = family
		world, effects = own, &next
	}
	world.SetProjectileOwners(rows.Owners)
	if rows.Form != nil {
		// After the areas: a wall of fire closes its cells in the map's grid.
		if err := world.RestoreNativeForm(*rows.Form, mapload.Planes(l.ms.Map, l.in.table).Block); err != nil {
			leftOutMissionRow(err)
		}
		restoreUnpriced(&world, rows.Unpriced)
	}
	if rows.heldPlanes() {
		if err := restoreUnrecorded(&world, rows.Unrecorded, rows.Untailed, rows.Recordless, rows.Slotless); err != nil {
			leftOutMissionRow(err)
		}
		world.RestoreEventCells(rows.Events)
	}
	restoreMissionCosts(&world, rows.Costs)
	if err := world.RestoreMissionContinuation(c); err != nil {
		return err
	}
	effects = rows.generatedWords(effects, units)
	if err := l.settleOrderWords(&world, records, units); err != nil {
		leftOutMissionRow(err)
	}
	rows.restoreClocks(&world, l.src.leaves.random, l.src.currentRandom)
	unit := func(key sim.EntityID) (sim.EntityID, bool) { return units.unit(uint32(key)) }
	waiting := rows.Waiting.by(unit)
	screen := rows.Screen.by(func(key sim.EntityID) (sim.EntityID, bool) {
		id, ok := unit(key)
		if ok {
			_, ok = world.Entity(id)
		}
		return id, ok
	})
	party, ids := slices.Clone(l.ms.Party), slices.Clone(l.ms.Start.IDs)
	roster := rows.rosterBeside(units, &world, l.ms.Start.Roster)
	if len(rows.Kinds) == 0 {
		if party, ids = l.seatApart(rows.Apart, units, records, &world, party, ids); len(ids) != len(l.ms.Start.IDs) {
			l.ms.Party, l.ms.Start.IDs = party, ids
			setPartyWords(partyBuilt, &world, party, ids, false)
		}
		if len(ids) == 0 && rows.namesParty() {
			return errNoMember
		}
		*l.ms.World, l.ms.Start.Roster, l.ms.savedDocument, l.ms.waiting, l.ms.screen = world, roster, effects, waiting, screen
		return nil
	}
	draft := *l.ms
	draft.World = &world
	if roster == nil {
		roster = map[sim.EntityID]mapload.PartyMember{}
	}
	built := map[sim.EntityID]bool{}
	for _, b := range l.registry.actors {
		built[b.ID] = b.New || b.Party
	}
	for _, k := range kinds {
		if entry, ok := l.src.startRoster[k.ID]; ok && k.Kind.Own() && !built[k.ID] {
			roster[k.ID] = entry
		}
	}
	party, ids = rows.seatOwn(units, &world, party, ids)
	members, persons := rows.persons(units, ids)
	var a currentActionData
	if a.Party, err = units.people(&a, members); err != nil {
		return err
	}
	if a.Roster, err = units.people(&a, persons); err != nil {
		return err
	}
	if err := bindCurrentPartyRecords(&a, records); err != nil {
		return err
	}
	a.Roster = slices.DeleteFunc(a.Roster, func(p currentPartyMember) bool {
		_, err := p.restoreFromCurrent(draft.World, l.in.table)
		if err != nil {
			leftOutMissionRow(err)
		}
		return err != nil
	})
	if err := restoreCurrentPartyMembers(&draft, &a, l.in.table); err != nil {
		return err
	}
	for i, p := range a.Party {
		at := slices.Index(ids, p.Entity)
		if at < 0 || at >= len(party) {
			return fmt.Errorf("actor %d is no member of the party", p.Entity)
		}
		party[at] = draft.Party[i]
	}
	for _, p := range a.Roster {
		roster[p.Entity] = draft.Start.Roster[p.Entity]
	}
	if party, ids = l.seatApart(rows.Apart, units, records, &world, party, ids); len(ids) == 0 && rows.namesParty() {
		return errNoMember
	}
	for _, id := range ids {
		if !slices.Contains(l.ms.Start.IDs, id) {
			delete(roster, id)
		}
	}
	// restoreCurrentPartyMembers saw the own members alone.
	setPartyWords(partyBuilt, &world, party, ids, false)
	*l.ms.World, l.ms.Party, l.ms.Start.IDs, l.ms.Start.Roster, l.ms.savedDocument = world, party, ids, roster, effects
	l.ms.waiting, l.ms.screen = waiting, screen
	return nil
}

// persons are the rows of the members by where their units are now: those of
// the loaded party ids, and those of actors a script gave to another Player,
// who stand beside the party as the constructed persons do. A dead one is in
// neither: Apart states him.
func (r *currentMissionRows) persons(units missionUnits, ids []sim.EntityID) (members, others []currentMissionPerson) {
	gone := func(p currentMissionPerson) bool {
		_, actor := units.actors[p.Unit]
		return (!actor || units.fallen[p.Unit]) && units.records[p.Unit] != 0
	}
	others = slices.DeleteFunc(slices.Clone(r.Roster), gone)
	for _, p := range r.Party {
		if gone(p) {
			continue
		}
		if id, actor := units.actors[p.Unit]; actor && !slices.Contains(ids, id) {
			others = append(others, p)
		} else {
			members = append(members, p)
		}
	}
	return members, others
}

// missionUnits are the records of a file's units and the actors LOAD made of
// them, by Token Identity key.
type missionUnits struct {
	records map[uint32]archiveIndex
	actors  map[uint32]sim.EntityID
	// bodies are the bodies LOAD keeps beside their records.
	bodies map[uint32]sim.EntityID
	// fallen are the actors who are bodies of the mission.
	fallen map[uint32]bool
	order  []uint32
}

// unit is the actor or the body with key.
func (u missionUnits) unit(key uint32) (sim.EntityID, bool) {
	id, ok := u.actors[key]
	if !ok {
		id, ok = u.bodies[key]
	}
	return id, ok
}

// unrecordedCells are the cells whose records are in the file alone: the World
// has neither a record nor a trigger for them. In untailed the World lacks the
// trigger and has something else.
func unrecordedCells(held *currentActionData) (unrecorded, untailed []uint16) {
	absent := func(rows currentCellAbsence) map[uint16]bool {
		cells := make(map[uint16]bool, len(rows))
		for _, r := range rows {
			cells[r.Cell] = true
		}
		return cells
	}
	records, slots := absent(held.AbsentCellRecords), absent(held.AbsentMotionCells)
	for _, r := range held.AbsentCellTails {
		if records[r.Cell] && slots[r.Cell] {
			unrecorded = append(unrecorded, r.Cell)
		} else {
			untailed = append(untailed, r.Cell)
		}
	}
	return unrecorded, untailed
}

// restoreUnrecorded takes from w the records of cells that LOAD made of a
// file's and the mission had none for, the empty triggers of untailed, the
// record alone of recordless and the slots alone of slotless.
func restoreUnrecorded(w *sim.World, cells, untailed, recordless, slotless []uint16) error {
	if _, planes := w.SavedCellPlanes(); len(cells)+len(untailed)+len(recordless)+len(slotless) == 0 || !planes {
		return nil
	}
	gone, bare := make(map[uint16]bool, len(cells)), make(map[uint16]bool, len(untailed))
	for _, c := range cells {
		gone[c] = true
	}
	for _, c := range untailed {
		bare[c] = true
	}
	var tails, records, slots []uint16
	for _, r := range w.CellTails() {
		if key := uint16(r.X) | uint16(r.Y)<<8; gone[key] || bare[key] && r.Bytes == [6]byte{} {
			tails = append(tails, key)
		}
	}
	bareRecords := make(map[uint16]bool, len(recordless))
	for _, c := range recordless {
		bareRecords[c] = true
	}
	for _, r := range w.SavedCellRecords() {
		if gone[r.Cell] || bareRecords[r.Cell] {
			records = append(records, r.Cell)
		}
	}
	for _, c := range slotless {
		gone[c] = true // the triggers and records of gone are listed above
	}
	_, motion, _, _ := w.SavedActorMotions()
	for _, r := range motion {
		if gone[r.Cell] {
			slots = append(slots, r.Cell)
		}
	}
	return w.RestoreCurrentCarrierAbsence(tails, records, nil, slots)
}

// restoreUnpriced takes from w, a World without cell planes, the prices of
// cells without a building.
func restoreUnpriced(w *sim.World, cells []uint16) {
	unpriced := make(map[uint16]bool, len(cells))
	for _, c := range cells {
		unpriced[c] = true
	}
	_, held, _ := w.SavedStructures()
	w.RestoreAbsentStructureCells(slices.DeleteFunc(held, func(c sim.SavedStructureCell) bool { return c.HasStructure || !unpriced[c.Cell] }))
}

// restoreMissionCosts gives the cells of w the costs of rows. A World without
// cell planes prices its cells by the map alone.
func restoreMissionCosts(w *sim.World, rows []sim.CurrentCellCost) {
	if _, held := w.SavedCellPlanes(); !held {
		return
	}
	_, cells, _, _ := w.SavedActorMotions()
	recorded := make(map[uint16]bool, len(cells))
	for _, c := range cells {
		recorded[c.Cell] = true
	}
	for _, row := range rows {
		var err error
		if recorded[row.Cell] {
			err = w.RestoreCurrentCellCosts([]sim.CurrentCellCost{row})
		} else {
			err = w.RestoreCurrentCellCosts(nil, sim.CurrentCellPlaneResidue{Cell: row.Cell, Cost: &row.Cost})
		}
		if err != nil {
			leftOutMissionRow(err)
		}
	}
}

func (l originalLoad) missionUnits(doc *sav.DocumentData) (missionUnits, error) {
	u := missionUnits{actors: map[uint32]sim.EntityID{}, bodies: map[uint32]sim.EntityID{}, fallen: map[uint32]bool{}}
	var err error
	if u.records, err = missionUnitRecords(doc); err != nil {
		return u, err
	}
	for _, b := range l.registry.actors {
		if key := b.Source.Identity; key != 0 {
			u.actors[key], u.fallen[key] = b.ID, b.Source.CurrentEntity
			u.order = append(u.order, key)
		}
	}
	for _, d := range l.ms.World.OriginalDeadActors() {
		if _, held := l.ms.World.Entity(d.ID); held && d.Source.Identity != 0 {
			u.bodies[d.Source.Identity] = d.ID
		}
	}
	return u, nil
}

func missionUnitRecords(doc *sav.DocumentData) (map[uint32]archiveIndex, error) {
	records := map[uint32]archiveIndex{}
	for i := range doc.Objects {
		r := &doc.Objects[i]
		if r.Class != "Unit" && r.Class != "Human" && r.Class != "Humanoid" {
			continue
		}
		if key, _ := savedStructureValue(r, "Identity"); key != 0 {
			if records[key] != 0 {
				return nil, fmt.Errorf("two units have the key %#x", key)
			}
			records[key] = archiveIndex(i + 1)
		}
	}
	return records, nil
}

// kinds are the rows by the actors of w. A body LOAD keeps without its record
// has no kind to restore.
func (u missionUnits) kinds(w *sim.World, rows []currentMissionKind) ([]sim.ActorKindRow, error) {
	var out []sim.ActorKindRow
	add := func(key uint32, k *currentMissionKind) {
		id, ok := u.actors[key]
		if !ok || k.Recorded {
			return
		}
		if e, ok := w.Entity(id); ok && e.SourceBinding.Class != 0 {
			out = append(out, sim.ActorKindRow{ID: id, Kind: k.Kind})
		}
	}
	named := map[uint32]bool{}
	var rest *currentMissionKind
	for i := range rows {
		k := &rows[i]
		if len(k.Units) == 0 {
			if rest != nil || k.Recorded {
				return nil, fmt.Errorf("two rows name no unit")
			}
			rest = k
		}
		for _, key := range k.Units {
			if u.records[key] == 0 || named[key] {
				return nil, fmt.Errorf("no unit, or one named before, has the key %#x", key)
			}
			named[key] = true
			add(key, k)
		}
	}
	for _, key := range u.order {
		if rest != nil && !named[key] {
			add(key, rest)
		}
	}
	return out, nil
}

// people are the rows as the engine's own document has them, each bound in a
// to his actor and his record.
func (u missionUnits) people(a *currentActionData, rows []currentMissionPerson) (out []currentPartyMember, err error) {
	for _, row := range rows {
		id, ok := u.actors[row.Unit]
		p := row.Member
		if !ok || u.records[row.Unit] == 0 || p.Entity != 0 || p.Template != nil {
			return nil, fmt.Errorf("no unit for the person with the key %#x", row.Unit)
		}
		p.Entity = id
		a.Bindings = append(a.Bindings, currentActionBinding{ID: id, Object: u.records[row.Unit]})
		out = append(out, p)
	}
	return out, nil
}
