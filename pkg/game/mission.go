package game

import (
	"fmt"
	"slices"
	"strings"

	"againrom/pkg/campaignset"
	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
)

// NPCRegistry is the ADDRESS the scenario NPC table is loaded from: the campaign
// container's identity segment and the entry inside it.
//
// It is composed from the prefix this package already derives for its map
// addresses, so a renamed container moves the maps and the registry together. A
// second spelling is how half a container's addresses come to name an identity
// nothing in the set answers.
var NPCRegistry = scenarioPrefix + "npc.reg"

// MissionMap is the address campaign mission n's map is read at, and whether n
// names a mission at all.
//
// The address is the campaign container's identity segment, the number in
// DECIMAL, and the map extension — the original composes the same name from the
// same number, and the leading identity segment is what dispatches the address to
// that container rather than to the loose tree.
//
// A number that is not positive names no mission and is refused HERE, before
// anything is opened: 0 is the number a save taken outside a mission carries and
// a negative one is a caller's arithmetic, and neither should reach an archive as
// a lookup that merely happens to miss.
//
// An upper bound is deliberately not applied. The campaign declares a mission
// count and the original rejects a request above ten times it; this asks the
// container instead, so a modded scenario archive answers for its own contents
// and an absent map fails at the read with its address in the message.
func MissionMap(n int) (string, bool) {
	return campaignset.MapAddress(n)
}

// Mission is a started campaign mission: the map it was built from, the world
// that was built, and what the start decided.
//
// The DECODED MAP comes back beside the world because everything this story does
// not own needs it — the script, the mission's text, the tiles a viewer draws —
// and re-decoding to get at it would be both wasteful and a second chance to
// disagree about what the file says.
type Mission struct {
	// salvage is the SAVE's that projects this copy, nil elsewhere.
	salvage      *saveSalvage
	rolesUnbound bool
	changedMods  bool
	// goneSpells are the spells of absent mods a changed save may hold.
	goneSpells uint32
	// mapOf is the owner of a loaded mission's map where another mod replaces
	// it now (missionNames.Map), nil elsewhere.
	mapOf      *string
	modLoss    *missionLoss
	ownAliases map[data.ItemCode]uint16

	// Number is the mission the world was built for.
	Number int

	// Address is where its map was read, so a report can name the file without
	// recomposing the address and getting it subtly different.
	Address string

	// Map is the decoded map, exactly as the archive holds it.
	Map *alm.Map

	// World is the built world: the map's own placements, then the party,
	// RUNNING the mission's compiled script. A map whose script will not decode
	// runs none — see RaiseErr.
	World *sim.World

	// Start is where the start put the party, and how it decided.
	Start mapload.Start

	// Party is the members this mission was started with, in the order the
	// start took them — so Party[i] is the member standing on Start.Cells[i]
	// and carrying entity Start.IDs[i].
	//
	// IT IS KEPT BECAUSE THE TWO HALVES OF A CHARACTER MEET NOWHERE ELSE. The
	// world keeps what the fold produced and drops what produced it — a hero's
	// statistics are a loader input and reach no entity field, no byte form and
	// no digest — so a reader that wants to say "this entity's numbers came from
	// these statistics" needs the member beside the id, and this is the last
	// place both exist.
	Party []mapload.PartyMember

	ActorManifest      *SnapshotActorManifest
	actorRegistry      *originalActorRegistry
	originalSaveReport *OriginalSaveResume
	// resumeBookWalk is set by the SAV LOAD. The resume re-derives the
	// player's actors on the first tick; of that derive only the book walk
	// runs here, before that tick's commands (MAGIC-420, DIV-4054).
	resumeBookWalk bool
	savedDocument  *SnapshotSAVDocument
	// waiting and screen are what a mission file's rows hold for the driver.
	waiting *missionWaiting
	screen  *missionScreen
	// authoredUnits are the map's placements before any withdrawal. Nil
	// when the mission did not open through startMission.
	authoredUnits      []alm.Unit
	missingClasses     []uint16
	entryShortcutCells [9]sav.SecondBuffer
	// fileApplication is a mission file's own application state when the
	// file has no complete document to give it.
	fileApplication *fileApplication
	pendingPickups  []heldStack
	// secondGroups is the compile's answer for the type-10 pass of a fresh entry.
	secondGroups []sim.OutpostRef

	// DeadArt resolves a virtual corpse's TypeID. Original LOAD and the admitted
	// document on native LOAD both reconstruct this presentation-only map.
	DeadArt map[sim.EntityID]uint16

	// Raises is every announcement this mission's script can raise: a latch and
	// an event number, in trigger order and then in action-slot order.
	//
	// ScriptRaises pairs the map's action ids with the running program's
	// slots, including a program kept from a save.
	Raises []mapload.ScriptRaise

	// Dialogues, ActionOf and CheckOf are the compile's answers for an
	// interactive dialogue: the file names a raise of mapload.InteractiveEvent
	// opens, and the compiled subscripts of the action and condition node ids
	// a reply names. They are nil for a script that raises no interactive
	// dialogue.
	Dialogues         []string
	ActionOf, CheckOf map[uint32]int32

	// RaiseErr is why Raises is empty, for a mission whose script would not
	// decode. It is carried rather than returned for the reason FontErr is: the
	// mission still starts, and an install whose map holds a script this build
	// cannot read is a fact about that install that should not vanish.
	RaiseErr error

	// OmittedActions and OmittedChecks name the nodes the binder left unbuilt.
	OmittedActions, OmittedChecks []uint32
}

// StartMission reads campaign mission n out of the opened archives and builds its
// world with the party standing where the map's script says a mission begins.
//
// IT OPENS NOTHING. Both files it reads — the map and the definition table
// behind the table argument — come through the filesystem the caller already
// holds, so no path outside the given archives can be reached and no asset root
// is spelled here (golden rule 3).
//
// The table is an ARGUMENT and not something loaded here, for the reason the
// world builder takes one: what a placement resolves to is a property of the
// installed files, and a loader that reached for them itself would give one
// mission two worlds depending on when it was called. LoadDefinitionsOf is what builds
// it, once, at front-end construction.
//
// Every failure names the address it happened at. A number naming no entry, an
// entry that will not decode and a world the builder refuses are three different
// messages, because they are three different things wrong with an install.
func StartMission(fsys entrySource, n int, t *mapload.Table, diff mapload.Difficulty,
	party []mapload.PartyMember) (*Mission, error) {
	addr, ok := MissionMap(n)
	if !ok {
		return nil, fmt.Errorf("mission %d: not a campaign mission number", n)
	}
	return startMissionAt(fsys, heroMissionMap(addr, n, tableMissions(t), party), n, t, diff, party)
}

// startMissionAt is StartMission over the map at addr, which a mod may have
// chosen for the party's hero.
func startMissionAt(fsys entrySource, addr string, n int, t *mapload.Table, diff mapload.Difficulty,
	party []mapload.PartyMember) (*Mission, error) {
	if fsys == nil {
		return nil, fmt.Errorf("read %s: no archive", addr)
	}
	b, err := fsys.ReadFile(addr)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", addr, err)
	}
	m, err := tableFiles(t).openMap(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", addr, err)
	}
	mapload.WithdrawBorderPlacements(m, t)
	return StartMissionFrom(m, addr, n, t, diff, party)
}

// StartMissionFrom is StartMission over a map ALREADY DECODED, and it is what
// StartMission is defined in terms of.
//
// It exists for the front end's own door. Opening a mission needs both a
// world and a viewer, and the viewer's load path decodes the map on the way
// to building the terrain — so a door calling StartMission would decode
// the same bytes a second time, and "the world and the terrain on screen
// describe the same map" would become a consistency check somebody has to
// keep rather than a property of there being one decoded map.
//
// addr is where m came from and is used only to name a failure, so a caller that
// decoded the bytes itself still reports the entry rather than a bare error.
func StartMissionFrom(m *alm.Map, addr string, n int, t *mapload.Table, diff mapload.Difficulty,
	party []mapload.PartyMember) (*Mission, error) {
	ms, _, err := startCarriedMission(m, addr, n, t, diff, party, missionCarry{place: true,
		row: rowAdjust{list: newMissionIdentity(n, nil, tableMissions(t)).adjust(campaignHero(nil, party)), hero: heroKey(party)}})
	return ms, err
}

// missionCarry is the carry row of a mission start: what the start does with
// the party and the table beside the decoded map. The headless start places
// the party with its mission row and carries nothing else; the door fills the
// row from the campaign it enters from.
type missionCarry struct {
	place       bool      // the party is placed on the map with row's adjust list
	row         rowAdjust // the mission row's adjust list and the main hero
	authored    []alm.Unit
	materialize bool                                // each placed member's carry is materialized
	draws       func() *sim.Draws                   // the start's seeded draws; nil for fixed draws
	table       func(*mapload.Table) *mapload.Table // the start's table over the placed one
}

// startCarriedMission is the one start of decoded map m as mission n for the
// door and the headless start: the party placed and carried as c says, the
// world built, the authored placements kept. It reads no install. It returns
// the table the world was built with.
func startCarriedMission(m *alm.Map, addr string, n int, t *mapload.Table, diff mapload.Difficulty,
	party []mapload.PartyMember, c missionCarry) (*Mission, *mapload.Table, error) {
	placed, authored := party, c.authored
	if c.place {
		var err error
		if placed, authored, t, err = placeParty(m, t, party, c.authored, c.row); err != nil {
			return nil, nil, err
		}
		if c.materialize {
			for i, member := range placed {
				placed[i] = entryMember(member, t)
			}
		}
	}
	var draws *sim.Draws
	if c.draws != nil {
		draws = c.draws()
	}
	if c.table != nil {
		t = c.table(t)
	}
	ms, err := startMissionFromWith(m, addr, n, t, diff, placed, draws)
	if err != nil {
		return nil, nil, err
	}
	ms.authoredUnits = authored
	// Only fresh starts place the party. Both forms of a LOAD keep the saved pools.
	if c.place && tableFiles(t).entryDerive {
		mapload.DeriveAtEntry(ms.World, ms.Party, ms.Start.IDs, t)
	}
	return ms, t, nil
}

// rowAdjust tracks the main hero and the items held during one adjustment pass.
type rowAdjust struct {
	list []mod.Adjustment
	hero string
	held []sim.ItemInstance
}

// placeParty is a fresh start's one party step, the door's and a headless
// one's: each member takes the row's adjustment on his copy, then his own
// placement is withdrawn; nil authored is m's own. The table it answers
// adjusts the map's companions (Table.Adjust) and lays at a member's cell
// the items he had no room for (Spill).
func placeParty(m *alm.Map, t *mapload.Table, party []mapload.PartyMember,
	authored []alm.Unit, row rowAdjust) ([]mapload.PartyMember, []alm.Unit, *mapload.Table, error) {
	placed := append([]mapload.PartyMember(nil), party...)
	spill := map[int][]sim.ItemInstance{}
	if slices.ContainsFunc(row.list, givesDocuments) {
		row.held = append(row.held, startHoldings(m, t, placed, spill)...)
	}
	table := t
	give := func(key string, p *mapload.PartyMember) ([]sim.ItemInstance, bool, error) {
		a := adjustFor(table, row.list, key, row.hero)
		if len(a) == 0 {
			return nil, false, nil
		}
		next := mapload.CloneParty([]mapload.PartyMember{*p})[0]
		items, err := row.give(&next, a, table)
		if err != nil {
			return nil, false, err
		}
		*p = next
		return items, true, nil
	}
	for h := range (campaignHeroes{party: placed}).walk() {
		items, _, err := give(h.key, h.member())
		if err != nil {
			return nil, nil, nil, err
		}
		if len(items) != 0 {
			spill[h.index] = items
		}
	}
	if t != nil && len(row.list) != 0 {
		started := *t
		started.Adjust = func(npc int, p *mapload.PartyMember) ([]sim.ItemInstance, bool) {
			items, ok, _ := give(companionKey(npc), p)
			return items, ok
		}
		started.Spill = spill
		t = &started
	}
	if m == nil {
		return placed, authored, t, nil
	}
	if authored == nil {
		authored = m.Units
	}
	mapload.WithdrawPartyPlacements(m, t, placed, authored)
	return placed, authored, t, nil
}

// startHoldings are the items a mission start holds beside the member it
// adjusts: the party, the map's ground and unit-bag items, the waiting
// records and what already lies spilled.
func startHoldings(m *alm.Map, t *mapload.Table, party []mapload.PartyMember, spill map[int][]sim.ItemInstance) []sim.ItemInstance {
	out := append(membersItems(t, campaignHeroes{party: party}), mapload.MapItems(m, t)...)
	if t != nil {
		out = append(out, membersItems(t, campaignHeroes{waiting: t.Waiting})...)
	}
	for _, items := range spill {
		out = append(out, items...)
	}
	return out
}

// startMissionFromWith places the party with draws; nil is the placement
// sequence at its fixed seed.
func startMissionFromWith(m *alm.Map, addr string, n int, t *mapload.Table, diff mapload.Difficulty,
	party []mapload.PartyMember, draws *sim.Draws) (*Mission, error) {
	for _, p := range party {
		if err := mapload.ValidatePartyLoad(p); err != nil {
			return nil, err
		}
		h, ok := p.OriginalHumanState()
		if p.OriginalHuman != nil && !ok {
			// Native fallback cannot reconstruct either observed source pair.
			if err := p.OriginalHuman.State.FighterProjectionError(); err != nil {
				return nil, fmt.Errorf("%s: %s: %w", addr, p.ID, err)
			}
		}
		if ok {
			if err := h.ProjectionError(); err != nil {
				return nil, fmt.Errorf("%s: %s: %w", addr, p.ID, err)
			}
		}
	}
	party = mapload.NormalizePartyShieldLoadouts(party, t)
	ms := &Mission{Number: n, Address: addr, Map: m, Party: mapload.OwnParty(party)}
	s, err := ms.bindScript(t, campaignScriptRefs(m, t, party, n))
	if err != nil {
		return nil, err
	}
	ms.World, ms.Start, err = mapload.StartCampaignMissionScriptedWith(m, t, diff, party, n, s, draws)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", addr, err)
	}
	setPartyWords(partyBuilt, ms.World, ms.Party, ms.Start.IDs, false)
	return ms, nil
}

// bindScript keeps the trigger announcements and the compiled slots from
// the same binding. An undecodable map still starts with its error recorded.
func (ms *Mission) bindScript(t *mapload.Table, refs mapload.ScriptRefs) (*sim.Script, error) {
	refs.Records = true
	s, rep, raiseErr := tableFiles(t).scriptCompiler.Compile(ms.Map, refs)
	ms.Raises, ms.RaiseErr = rep.Raises, raiseErr
	ms.bindDialogueNodes(rep)
	ms.secondGroups = rep.SecondGroups
	ms.OmittedActions, ms.OmittedChecks = rep.OmittedActions, rep.OmittedChecks
	return s, nil
}

func (ms *Mission) bindDialogueNodes(rep mapload.ScriptReport) {
	ms.Dialogues, ms.ActionOf, ms.CheckOf = rep.Dialogues, rep.ActionOf, rep.CheckOf
}

// scriptRecordSource supplies the four record tables of a script reference
// table: a nil source is the map's own tables, and a non-nil source is the
// registry's tables after an original LOAD.
type scriptRecordSource struct {
	Units      map[uint16]sim.EntityID
	Structures map[uint16]sim.StructureID
	Groups     map[uint32]bool
	Players    map[uint32]bool
	// Party are the numbers of the party's members, nil for those a start of
	// the map gives.
	Party []sim.EntityID
}

// campaignScriptRefs resolves a map script's hero-band references against the
// party, then the map's named placements, at mission n's start, with the
// map's own record tables.
func campaignScriptRefs(m *alm.Map, table *mapload.Table, party []mapload.PartyMember, n int) mapload.ScriptRefs {
	return campaignScriptRefsWith(m, table, party, n, nil)
}

// campaignScriptRefsWith builds the script reference table from the hero band
// and the source's record tables.
func campaignScriptRefsWith(m *alm.Map, table *mapload.Table, party []mapload.PartyMember, n int, source *scriptRecordSource) mapload.ScriptRefs {
	var placed []heroScanActor
	for _, p := range mapload.PlacedHeroes(m, table, party, n) {
		placed = append(placed, heroScanActor{ID: sim.EntityID(p.Record), Traits: p.Traits})
	}
	refs := campaignScriptPartyRefs(m, table, party, func(i int) sim.EntityID {
		if source != nil && source.Party != nil {
			return source.Party[i]
		}
		return mapload.PartyEntity(m, i)
	}, placed)
	refs.OwnItems = mapload.OwnScriptItems(m, table)
	if source == nil {
		refs.Units, refs.Structures = mapload.ScriptUnits(m, party, table), mapload.ScriptStructures(m)
		return refs
	}
	refs.Units, refs.Structures = source.Units, source.Structures
	refs.Groups, refs.Players = source.Groups, source.Players
	return refs
}

// heroScanActor is a named map placement the ordinal scan reaches after the
// party, with the entity it is bound to.
type heroScanActor struct {
	ID     sim.EntityID
	Traits data.HeroTraits
}

// campaignScriptPartyRefs binds the hero band (value 10001+k) through the
// binder, mapload.BindHeroBand: the party in list order, then placed in scan
// order (TRIG-MAPORD-105, TRIG-MAPORD-108). It also binds the name band
// 11001..11008 from the same party and the map's placed units (TRIG-456).
// Members count as named; a map for several players resolves nothing. A party
// it resolves against is the binding roster (ScriptRefs.Roster).
func campaignScriptPartyRefs(m *alm.Map, table *mapload.Table, party []mapload.PartyMember, entity func(int) sim.EntityID, placed []heroScanActor) mapload.ScriptRefs {
	var refs mapload.ScriptRefs
	if len(party) == 0 || m != nil && alm.SessionMode(m.Meta.Word70) {
		return refs
	}
	refs.Roster, refs.PartyHeroes = true, true
	refs.AbsentHero = table != nil && table.GuestHero != nil
	traits := make([]data.HeroTraits, len(placed))
	for i, a := range placed {
		traits[i] = a.Traits
	}
	mapload.BindHeroBand(table, party, traits, func(k, i int) {
		if i < len(party) {
			bindHeroOrdinal(&refs, k, entity(i))
			return
		}
		bindHeroOrdinal(&refs, k, placed[i-len(party)].ID)
	})
	bindScriptNames(m, table, party, entity, &refs)
	return refs
}

// bindScriptNames binds the name band: party members in list order, then placed
// units in map order, the first player's before the rest (TRIG-456). A name with
// no match stays unbound.
func bindScriptNames(m *alm.Map, table *mapload.Table, party []mapload.PartyMember, entity func(int) sim.EntityID, refs *mapload.ScriptRefs) {
	if table == nil || table.Humans == nil {
		return
	}
	for i := range party {
		row := mapload.PartyHumanRow(party[i], party[i], table)
		if row <= 0 || row >= table.Humans.Len() {
			continue
		}
		bindScriptNameActor(refs, table.Humans.EntryName(row), entity(i))
	}
	if m == nil {
		return
	}
	for _, first := range []bool{true, false} {
		for i, u := range m.Units {
			if (u.Owner == 1) != first {
				continue
			}
			r := mapload.Resolve(u, table)
			if r.Arm == mapload.ArmUnits || !r.Found() || r.Index <= 0 || r.Index >= table.Humans.Len() {
				continue
			}
			bindScriptNameActor(refs, table.Humans.EntryName(r.Index), sim.EntityID(i))
		}
	}
}

// bindScriptNameActor binds the name-band values rowName answers and no actor
// holds yet.
func bindScriptNameActor(refs *mapload.ScriptRefs, rowName string, id sim.EntityID) {
	for k, name := range mapload.ScriptHeroNames {
		if !strings.HasPrefix(rowName, "PC_"+name) {
			continue
		}
		v := uint32(mapload.ScriptNameBandLow + k)
		if refs.Roles == nil {
			refs.Roles = make(map[uint32]sim.EntityID)
		}
		if _, bound := refs.Roles[v]; !bound {
			refs.Roles[v] = id
		}
	}
}

// bindHeroOrdinal binds hero-band value 10001+k to id unless it is bound.
func bindHeroOrdinal(refs *mapload.ScriptRefs, k int, id sim.EntityID) {
	switch k {
	case 0:
		if !refs.HasHero {
			refs.Hero, refs.HasHero = id, true
		}
	case 1:
		if !refs.HasCompanion {
			refs.Companion, refs.HasCompanion = id, true
		}
	default:
		if refs.Roles == nil {
			refs.Roles = make(map[uint32]sim.EntityID)
		}
		if _, bound := refs.Roles[uint32(10001+k)]; !bound {
			refs.Roles[uint32(10001+k)] = id
		}
	}
}

// entrySource is the one thing StartMission needs of a filesystem: the bytes
// behind an address. It is an interface so the entry point is drivable from a
// stub holding two entries, which is what lets the address derivation and every
// failure message be tested with no archive on disk.
type entrySource interface {
	ReadFile(name string) ([]byte, error)
}
