package game

import (
	"fmt"

	"againrom/pkg/campaignset"
	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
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
	// authoredUnits are the map's placements before any withdrawal. Nil
	// when the mission did not open through startMission.
	authoredUnits []alm.Unit
	// fileApplication is a mission file's own application state when the
	// file has no complete document to give it.
	fileApplication *fileApplication
	pendingPickups  []heldStack

	// DeadArt resolves a virtual corpse's TypeID. Original LOAD and the admitted
	// document on native LOAD both reconstruct this presentation-only map.
	DeadArt map[sim.EntityID]uint16

	// Raises is every announcement this mission's script can raise: a latch and
	// an event number, in trigger order and then in action-slot order.
	//
	// IT IS THE COMPILE'S ANSWER. The builder is the one place holding both an
	// authored action id and the compiled instant it became, while build-time
	// actions become no instant and leave no runtime trigger slot.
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

	// OmittedActions and OmittedChecks are the authored node ids the compile
	// left unbuilt for this party (DIV-1658); no compiled instant or register
	// stands for them.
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
	mapload.WithdrawBorderPlacements(m)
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
		row: rowAdjust{list: newMissionIdentity(n, nil, tableMissions(t)).adjust(), hero: heroKey(party)}})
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
	return ms, t, nil
}

// rowAdjust is a mission row's adjust list and the main hero's registry key.
type rowAdjust struct {
	list []mod.Adjustment
	hero string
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
	for i, member := range party {
		a, ok := adjustFor(t, row.list, registryKey(member), row.hero)
		if !ok {
			continue
		}
		member = mapload.CloneParty([]mapload.PartyMember{member})[0]
		items, err := adjustMember(&member, a, t, startHoldings(m, t, placed, spill)...)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("adjust %s: %v", a.Character, err)
		}
		if len(items) != 0 {
			spill[i] = items
		}
		placed[i] = member
	}
	if t != nil && len(row.list) != 0 {
		table, started := t, *t
		started.Adjust = func(npc int, p *mapload.PartyMember) ([]sim.ItemInstance, bool) {
			a, ok := adjustFor(table, row.list, companionKey(npc), row.hero)
			if !ok {
				return nil, false
			}
			next := mapload.CloneParty([]mapload.PartyMember{*p})[0]
			items, err := adjustMember(&next, a, table, startHoldings(m, table, placed, spill)...)
			if err != nil {
				return nil, false
			}
			*p = next
			return items, true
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
	mapload.WithdrawPartyPlacements(m, t, placed)
	return placed, authored, t, nil
}

// startHoldings are the items a mission start holds beside the member it
// adjusts: the party, the map's ground and unit-bag items, the waiting
// records and what already lies spilled.
func startHoldings(m *alm.Map, t *mapload.Table, party []mapload.PartyMember, spill map[int][]sim.ItemInstance) []sim.ItemInstance {
	out := append(membersItems(t, party), mapload.MapItems(m, t)...)
	if t != nil {
		out = append(out, membersItems(t, t.Waiting)...)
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
	// THE COMPILE COMES FIRST, because the world is built to RUN its program:
	// the mission's world is the scripted one, so its triggers are evaluated as
	// it is stepped, its latches are set, and its outcome follows from them.
	// Until T7 the program was compiled here and thrown away, and a mission
	// therefore ran no script at all — no trigger fired, no latch was ever
	// set, and no outcome was ever reached on a real install.
	//
	// The unit table is the map's own; a reference the binder cannot resolve is
	// reported by the compile and is not this call's business, exactly as it is
	// not almtool's. The report is carried for its RAISE LIST, which is the
	// compile's own answer and not the compiled program's — see
	// Mission.Raises.
	//
	// A SCRIPT THAT WILL NOT DECODE IS NOT FATAL, and its error is CARRIED
	// rather than returned. That is the mission-start path's own behaviour, not
	// a softening of it: DropCells already answers a body it cannot tile with no
	// cells and no complaint, so a start over such a map already succeeds and
	// refusing here would make one story's tolerance another's error. It is kept
	// rather than discarded, because a mission whose script will not read is a
	// fact about that install and dropping it is how such a thing goes unnoticed
	// — the same reason the front end keeps FontErr. Such a mission starts with
	// a nil program, which is the world it has always been given.
	//
	// The hero band is resolved here from the party, before the world is built,
	// because the world is built to run the compiled program. A party of none
	// binds nobody.
	edition := tableEdition(t)
	s, rep, raiseErr := tableFiles(t).scriptCompiler.Compile(m, campaignScriptRefs(m, t, party, n))
	// Mission 40 is owner-authored to protect the persistent companion added by
	// scenario NPC 22. The shipped map has no VIP node for her, so this cannot be
	// recovered from the ALM script; the stable party identity is the campaign
	// reference that survives both an ordinary carry and an original-save load.
	// Compile the rule into the simulation script rather than deciding loss in
	// the client. That gives save-loaded and fresh worlds the same hashed rule,
	// and leaves every other party member outside the objective.
	if companion := edition.CompanionObjectiveMission; companion != 0 && n == companion {
		for i := range party {
			if !party[i].Membership().Matches(mapload.CompanionMember, 22) && party[i].ID != "npc:22" {
				continue
			}
			critical := mapload.PartyEntity(m, i)
			var err error
			s, err = s.WithVIP(critical)
			if err != nil {
				return nil, fmt.Errorf("%s: add mission-40 companion objective: %w", addr, err)
			}
			break
		}
	}
	w, st, err := mapload.StartCampaignMissionScriptedWith(m, t, diff, party, n, s, draws)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", addr, err)
	}
	own := mapload.OwnParty(party)
	// The quest documents of a sack pick-up go to the starting hero, bound
	// here where every start path builds its World.
	ms := &Mission{Number: n, Address: addr, Map: m, World: w, Start: st, Party: own,
		Raises: rep.Raises, Dialogues: rep.Dialogues, ActionOf: rep.ActionOf, CheckOf: rep.CheckOf,
		RaiseErr: raiseErr, OmittedActions: rep.OmittedActions, OmittedChecks: rep.OmittedChecks}
	ms.bindSackDocuments()
	return ms, nil
}

// bindSackDocuments names the starting hero of the mission's party as the
// holder of the quest documents a sack pick-up takes. The build calls it, and
// so does a load that replaces the party.
func (ms *Mission) bindSackDocuments() {
	ms.World.SetSackDocuments(questDocuments(ms.Party, ms.Start.IDs))
}

// campaignScriptRefs resolves a map script's hero-band references against the
// party, then the map's named placements, at mission n's start.
func campaignScriptRefs(m *alm.Map, table *mapload.Table, party []mapload.PartyMember, n int) mapload.ScriptRefs {
	var placed []heroScanActor
	for _, p := range mapload.PlacedHeroes(m, table, party, n) {
		placed = append(placed, heroScanActor{ID: sim.EntityID(p.Record), Traits: p.Traits})
	}
	refs := campaignScriptPartyRefs(m, table, party, func(i int) sim.EntityID { return mapload.PartyEntity(m, i) }, placed)
	refs.Units, refs.Structures = mapload.ScriptUnits(m, party), mapload.ScriptStructures(m)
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
// order (TRIG-MAPORD-105, TRIG-MAPORD-108). Members count as named; a map
// with player capacity above one resolves nothing. A party it resolves
// against is the binding roster (ScriptRefs.Roster).
func campaignScriptPartyRefs(m *alm.Map, table *mapload.Table, party []mapload.PartyMember, entity func(int) sim.EntityID, placed []heroScanActor) mapload.ScriptRefs {
	var refs mapload.ScriptRefs
	if len(party) == 0 || m != nil && m.Meta.Word70 > 1 {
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
	return refs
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
