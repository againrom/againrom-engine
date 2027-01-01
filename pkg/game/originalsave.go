// SAV import binds stored characters, their current state and the object graph.
// The same format carries original and generated sessions.

package game

import (
	"fmt"
	"slices"

	"againrom/pkg/base"
	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/reg"
	"againrom/pkg/formats/sav"
	"againrom/pkg/formats/textinput"
	"againrom/pkg/mapload"
	"againrom/pkg/random"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

type originalCityDocument interface {
	Roster() []sav.CityCharacter
	Marshal(sav.CityUpdate) ([]byte, error)
}

// originalCitySaveState is the session bridge from one imported original
// city to a later SAVE command. document is the detached semantic provenance
// supplied by pkg/formats/sav, never a File, raw .sav, or candidate byte slice.
// bindings join its provenance-local identities to stable PartyMember IDs, so a
// live ordering change cannot update the wrong character.
// SnapshotOriginalCity persists that contract through native city saves.
type originalCitySaveState struct {
	document                       originalCityDocument
	bindings                       []originalCityBinding
	partyImportVersion             uint32
	baselineOffered                int
	baselineDifficulty             mapload.Difficulty
	baselineCampaignMarkerSelected bool
	baselineQuickSpells            ui.ShortcutSlots
	unavailable                    error
	loadedState                    sav.DocumentStateData
}

type originalCityBinding struct {
	character    sav.CityCharacter
	partyID      string
	baseline     mapload.PartyMember
	training     []uint8
	sales        []SnapshotCitySale
	salesVersion uint8
	// Copied from the owning city DTO, not a new persisted field. Legacy
	// baselines compare source objects using their absent-weight import policy.
	partyImportVersion uint32
	inventory          []sav.CityInventoryItem
	inventoryErr       error
	spellRules         []sim.SpellRule
	gameRules          sim.Rules
	returned           *SnapshotCityReturn
	// setAside marks a character whose party member did not bind at a
	// mission return: the identity join stays, and nothing reads its
	// retained record.
	setAside bool
}

// originalCityUnsupportedError names a city construction or legacy input
// validation failure. It never selects another writer or format.
type originalCityUnsupportedError struct {
	reason string
}

func (err *originalCityUnsupportedError) Error() string {
	return err.reason
}

func originalCityUnsupportedf(format string, args ...any) error {
	return &originalCityUnsupportedError{reason: fmt.Sprintf(format, args...)}
}

func originalCityCharacters(sf *sav.File, table *mapload.Table) ([]sav.Character, error) {
	characters, err := sf.Party()
	persistent := characters[:0]
	for _, character := range characters {
		if persistentOriginalCharacter(character, table) {
			persistent = append(persistent, character)
		}
	}
	persistent, _, _ = leadFirst(persistent)
	return persistent, err
}

func bindOriginalCity(document originalCityDocument, source []sav.Character,
	live []mapload.PartyMember, sourceErr error, tables ...*mapload.Table) *originalCitySaveState {
	var rules []sim.SpellRule
	var gameRules sim.Rules
	if len(tables) != 0 {
		rules, gameRules = mapload.SpellRules(tables[0]), mapload.TableRules(tables[0])
	}
	state := &originalCitySaveState{document: document, partyImportVersion: currentCityPartyImportVersion}
	if sourceErr != nil {
		state.unavailable = fmt.Errorf("original-compatible town save cannot bind the decoded roster: %w", sourceErr)
		return state
	}
	if document == nil {
		state.unavailable = fmt.Errorf("original-compatible town save has no semantic city provenance")
		return state
	}
	if len(source) != len(live) {
		state.unavailable = fmt.Errorf("original-compatible town save decoded %d source characters but restored %d live members", len(source), len(live))
		return state
	}
	descriptors := document.Roster()
	byIdentity := make(map[uint32]sav.CityCharacter, len(descriptors))
	for _, descriptor := range descriptors {
		if descriptor.Identity == 0 {
			state.unavailable = fmt.Errorf("original-compatible town save has a zero character identity")
			return state
		}
		if _, duplicate := byIdentity[descriptor.Identity]; duplicate {
			state.unavailable = fmt.Errorf("original-compatible town save repeats character identity %#08x", descriptor.Identity)
			return state
		}
		byIdentity[descriptor.Identity] = descriptor
	}
	bySourceIdentity := make(map[uint32]originalCityBinding, len(source))
	usedPartyIDs := make(map[string]bool, len(live))
	for i, character := range source {
		member := live[i]
		if member.ID == "" {
			state.unavailable = fmt.Errorf("original-compatible town save restored source identity %#08x without a stable party ID", character.Key)
			return state
		}
		if usedPartyIDs[member.ID] {
			state.unavailable = fmt.Errorf("original-compatible town save restored duplicate party ID %q", member.ID)
			return state
		}
		usedPartyIDs[member.ID] = true
		descriptor, ok := byIdentity[character.Key]
		if !ok {
			state.unavailable = fmt.Errorf("original-compatible town save source identity %#08x has no semantic descriptor", character.Key)
			return state
		}
		if descriptor.Hero != member.StartingHero || uint16(descriptor.DefRow) != character.DefRow {
			state.unavailable = fmt.Errorf("original-compatible town save identity %#08x changed hero or definition identity during restore", character.Key)
			return state
		}
		if _, duplicate := bySourceIdentity[character.Key]; duplicate {
			state.unavailable = fmt.Errorf("original-compatible town save repeats restored source identity %#08x", character.Key)
			return state
		}
		bindCityHuman(document, descriptor, &member)
		member = mapload.CloneParty([]mapload.PartyMember{member})[0]
		live[i] = member
		binding := originalCityBinding{
			character:          descriptor,
			partyID:            member.ID,
			baseline:           mapload.CloneParty([]mapload.PartyMember{member})[0],
			spellRules:         rules,
			gameRules:          gameRules,
			salesVersion:       1,
			partyImportVersion: currentCityPartyImportVersion,
		}
		bindCityInventory(document, &binding)
		bySourceIdentity[character.Key] = binding
	}
	if len(bySourceIdentity) != len(descriptors) {
		state.unavailable = fmt.Errorf("original-compatible town save semantic roster has %d characters but only %d were faithfully restored", len(descriptors), len(bySourceIdentity))
		return state
	}
	state.bindings = make([]originalCityBinding, 0, len(descriptors))
	for _, descriptor := range descriptors {
		binding, ok := bySourceIdentity[descriptor.Identity]
		if !ok {
			state.unavailable = fmt.Errorf("original-compatible town save semantic identity %#08x was not restored", descriptor.Identity)
			return state
		}
		state.bindings = append(state.bindings, binding)
	}
	return state
}

func originalCityBaselineUpdate(character sav.CityCharacter) sav.CityCharacterUpdate {
	return sav.CityCharacterUpdate{
		Identity:    character.Identity,
		Name:        character.Name,
		Stats:       character.Stats,
		SkillLevels: character.SkillLevels,
		SkillXP:     character.SkillXP,
		Experience:  character.Experience,
	}
}

// captureSession records the imported town's native-only presentation state.
// Unmapped fields retain their baseline for the lossless native fallback.
// Shortcut provenance remains independently validated on native LOAD, while
// CityUpdate now writes the current bindings.
func (state *originalCitySaveState) captureSession(front *CampaignSession) {
	if state == nil || front == nil {
		return
	}
	state.baselineOffered = front.Offered
	state.baselineQuickSpells = front.quickSpells
	state.baselineDifficulty = front.Difficulty
	if front.Town != nil && front.Town.progress != nil {
		state.baselineCampaignMarkerSelected = front.Town.progress.markerSelected
	}
}

// OriginalSaveResume is what a resumed mission carried across from the save, and — as much
// as it is — WHAT IT DID NOT.
//
// It exists because a resume from this tree is a resumed PARTY inside a
// fresh mission (0147), plus the explored map (0150). The player's own
// characters come from the file: who they are, where they stand, their four
// statistics, both pool pairs, what they wear and what they carry. THE
// EXPLORED MAP COMES FROM A DIFFERENT REGION OF THE SAME FILE — the
// uncompressed tail's state store, not the compressed body's document
// (SAV-FOG-061) — which is why it arrives while the rest of the mission
// does not. Campaign progress is restored independently from the typed
// campaign tail. Ground sacks use the exact document projection. Non-party
// pools and books use the all-Player actor walk and a unique authored-map
// join after rearming (1094, 1105). The block-plane delta, unmatched world
// objects still restart.
//
// So this report is the divergence, counted. A resume that printed nothing would
// be a resume whose divergence was silent, and silent is the failure — and a
// resume that printed the WRONG units is the same failure wearing a number: this
// report said "MOVED 27" while the party it opened with was a fresh one.
type OriginalSaveResume struct {
	// Party is what the walk restored, counted. It is the axis a player checks
	// first, so it is the first field.
	Party RestoredParty

	// Mission and MapName are what the save named. MapName is the save's own
	// field, not the address the map was opened from, so a disagreement
	// between the two is visible.
	Mission int
	MapName string

	// Label is the save's slot text and Outcome its mission-outcome latch.
	Label   string
	Outcome uint8

	// Money is the human participant's purse, or zero if the save named no
	// human participant.
	Money uint32

	// HasWorld reports that the save carried a world half at all.
	HasWorld bool

	// Heads is how many placeable-object heads were located, Dead how many
	// of them carry a runtime id of 0, and Joined how many LIVING ones
	// matched a unit id the map carries.
	Heads, Dead, Joined int
	GroupsRestored      int
	GroupIssues         []string
	// WorldEffectsRefusal is the reason a held document's saved world effects
	// stayed unbound; empty when they bound or none were saved.
	WorldEffectsRefusal string
	// Reowned counts joined placements whose saved Player slot differs.
	Reowned int
	// Stocked counts exact non-party holdings restored across all Players.
	Stocked                                                          int
	StockParty, StockDead, StockOffMap, StockUnbound, StockUnmatched int
	// Pools counts the exact all-Player pool projection separately from the
	// heuristic position-head census. Excluded covers dead/off-map/dynamic
	// records; unmatched records name no current map actor.
	PoolsRestored, PoolsParty, PoolsExcluded, PoolsUnmatched             int
	ProfilesRestored, ProfilesParty, ProfilesExcluded, ProfilesUnmatched int
	Books                                                                originalBookCounts
	CorpsesRestored, TerminalRestored                                    int
	DyingRestored                                                        int // stage-1 actors retained in Player lists, outside the late-dead manager.
	// UnboundRestored counts dead actors carried with no authored map unit at
	// all (MapUnitID 0, SAV-DEADLOAD-125): never a live entity, held forever
	// at the imported tuple. Disjoint from CorpsesRestored/TerminalRestored.
	UnboundRestored int
	// Structures counts restored source records and absent authored placements.
	Structures originalStructureCounts

	// Moved is how many of the joined heads stood somewhere other than where
	// the map places them.
	Moved int

	// BlockRecords is the size of the block-plane delta, BlockNovel how many
	// of its cells the map's OWN derived plane leaves open, and BlockOccupied
	// how many carry an occupancy bit in the runtime byte.
	//
	// These are not applied (L-3). BlockNovel is the number that says how far
	// a resumed world's terrain stands from the saved one, and it is reported
	// in the encoding-independent form — "the save blocks a cell the map does
	// not" — because the save's block bits and this tree's derived plane are
	// two different encodings of blocking and a bitwise comparison of them
	// would be a claim nobody has established.
	BlockRecords, BlockNovel, BlockOccupied int
	// CellTriggerRecords counts saved records, including repeated keys. Only
	// their six trigger bytes are restored, not the other cell payload fields.
	CellTriggerRecords  int
	CellTriggersApplied bool

	// CellRecords counts saved cell-record rows, including repeated keys: the
	// complete residue this build has no other typed carrier for — layer
	// count, both residue spans, the Sack/SpellEffect identity keys and the two
	// movement-domain actor keys with their SAV-CELLLOAD-110 rebind.
	// BaselineCost/BaselineStatic and the Building key are counted by
	// Structures; the trigger tail by CellTriggerRecords.
	CellRecords        int
	CellRecordsApplied bool

	// SpellEffects counts top-level SpellEffect-list entries: the graph carried
	// by applyOriginalSpellEffects, typed children and object identity
	// preserved. Known AreaEffect consumers are bound separately.
	SpellEffects        int
	SpellEffectsApplied bool

	// Projectiles counts distinct restored Prj<id> sections: the manager's
	// allocator word and each one's sixteen leaves. The World flies them on
	// with those it releases itself (pkg/sim/unitshot.go).
	Projectiles        int
	ProjectilesApplied bool

	// Diaries counts the Diaries the World carries once LOAD is complete: the
	// Player's own inline Diary and the Diary of every Human or Humanoid it
	// builds, whichever Player owns it, less those its writer marked absent.
	// Each is typed sparse entries (SAV-667, SAV-668) bound to its owner
	// (sim.SavedDiaryOwner). The Player's pair counts his kills
	// (SAV-842); pkg/sim/diaryknowledge.go grades by it.
	Diaries        int
	DiariesApplied bool

	// Latches is how many of the session block's thousand fire-once trigger
	// latches were set when the save was taken. DiplomacyCells is the complete
	// matrix population carried with them. SessionApplied says both populations
	// reached the canonical world; it is false before a world exists and for a
	// save that has no world half.
	Latches             int
	DiplomacyCells      int
	SessionApplied      bool
	WinCount, LoseCount uint32
	Sacks, GroundItems  int
	GroundApplied       bool

	// UnheldResults are the nonzero result slots, index and value, past
	// the hundred the world holds; LOAD does not carry them.
	UnheldResults [][2]int32

	UnsupportedItemEffects int
	// Packed lists the worn records of living actors put in their packs.
	Packed []packedWorn
	// BodiesPartlyRead counts the dead bodies LOAD keeps without some of the
	// effects or things their records hold.
	BodiesPartlyRead int

	// FogCells is how many cells the save's explored-terrain record covers and
	// FogSet how many of them it records as explored. FogApplied says the plane
	// reached the running map screen; it is false on a path that builds no map
	// screen at all.
	//
	// FogCells is the record's own total and not the map's, so the two being
	// unequal is visible rather than folded away.
	FogCells, FogSet int
	FogApplied       bool
}

// originalFog is a decoded explored-terrain record sized to the map it was
// read against, carried from the prepare arm to the statement that can apply
// it. The after hook is the same post-start/pre-open carrier for state that
// needs a built Mission: original session continuity and saved actor stock.
//
// done is called by that statement with the answer, which is what lets the
// counted report say whether the plane reached the screen rather than whether
// it was decoded. It is nil on a path that has no report to print.
type originalFog struct {
	cols, rows int
	cells      []byte
	after      func(*Mission) error
	done       func(applied bool)
}

// originalSessionState decodes and validates the complete supported session
// handoff before any game-level mutation. A between-mission save has no world
// half and therefore no session; that absence is not an error.
func originalSessionState(f *sav.File) (sim.OriginalSession, bool, error) {
	if f == nil || f.World == nil {
		return sim.OriginalSession{}, false, nil
	}
	state, err := f.SessionState()
	if err != nil {
		return sim.OriginalSession{}, false, err
	}
	out := sim.OriginalSession{
		HasClock:       true,
		Clock:          sim.SessionClock{SubTick: state.SubTick, FullTick: state.FullTick},
		Registers:      state.Registers,
		WideRegisters:  state.WideRegisters,
		TriggerLatches: state.TriggerLatches,
		RawHead:        state.RawHead,
		RawMid:         state.RawMid,
		Diplomacy:      state.Diplomacy,
		Won:            state.Won,
		Lost:           state.Lost,
		DiplomacyOwner: state.DiplomacyOwner,
		FlagA48:        state.FlagA48,
		FlagA49:        state.FlagA49,
		SessionCounter: state.ValueA4C,
		OutcomeMid:     state.ValueB3B0,
	}
	participants := 0
	for _, p := range f.Players {
		if p.Participant == 0 {
			participants++
			out.Outcome = sim.Outcome(p.Outcome)
		}
	}
	if participants != 1 {
		return sim.OriginalSession{}, false, fmt.Errorf("original save session: %d human participants, want exactly one", participants)
	}
	if err := sim.ValidateOriginalSession(out); err != nil {
		return sim.OriginalSession{}, false, err
	}
	return out, true, nil
}

// applyOriginalSession is the only game-to-sim mutation seam for this state.
// It runs after StartMissionFrom compiled the map script and before openMission
// constructs NewAnnouncer. ImportOriginalSession repeats complete validation
// and commits both populations together.
func applyOriginalSession(ms *Mission, state sim.OriginalSession, present bool,
	r *OriginalSaveResume) error {
	if !present {
		return nil
	}
	if ms == nil || ms.World == nil {
		return fmt.Errorf("original save session: mission has no world")
	}
	if err := ms.World.ImportOriginalSession(state); err != nil {
		return err
	}
	if r != nil {
		r.DiplomacyCells = len(state.Diplomacy)
		r.SessionApplied = true
		r.WinCount, r.LoseCount = state.Won, state.Lost
		if len(state.WideRegisters) != 0 {
			r.UnheldResults = nil
		}
	}
	return nil
}

// readOriginalFog decodes the save's explored-terrain record against a
// decoded map, and reports nil where the save carries none.
//
// THE RECORD IS SIZED TO THE MAP HERE, not at the apply. The record carries a
// count and no width — the linear order idx = col + row*width is only
// meaningful against the map's own width — which is this function's whole
// reason for taking a map at all.
//
// A DECODE ERROR IS SWALLOWED INTO "NO RECORD". This runs inside a mission
// opener whose failure is a mission that does not open, and a malformed Fog
// section is not a reason to refuse a save whose party, positions and items
// read perfectly. The counted report is where its absence shows.
func readOriginalFog(m *alm.Map, f *sav.File, r *OriginalSaveResume) *originalFog {
	g, ok, err := f.Fog()
	if err != nil || !ok {
		return nil
	}
	return fogForMap(m, g, r)
}

// fogForMap sizes a decoded record to a decoded map (sav.Fog.Plane). It is
// separate from readOriginalFog so that the step can be exercised over a
// hand-built record: the decode itself is pkg/formats/sav's to witness.
func fogForMap(m *alm.Map, g *sav.Fog, r *OriginalSaveResume) *originalFog {
	r.FogCells, r.FogSet = len(g.Cells), g.Set
	cols, rows := int(m.Width), int(m.Height)
	if cols <= 0 || rows <= 0 {
		return nil
	}
	return &originalFog{cols: cols, rows: rows, cells: g.Plane(cols * rows)}
}

// originalOccupancyBits are bits 6 and 7 of a block record's runtime byte.
const originalOccupancyBits = 0xc0

func originalPartyCarriesMapUnit(party []mapload.PartyMember, mapUnitID uint16) bool {
	for _, p := range party {
		if p.Saved != nil && p.Saved.MapUnitID == mapUnitID {
			return true
		}
	}
	return false
}

// applyOriginalPositions validates the entire eligible join before changing the map.
// Only living Unit-derived owner-graph records can supply positions and owners. An absent
// map ID does not create an NPC; duplicate saved IDs or map targets are errors.
func applyOriginalPositions(m *alm.Map, f *sav.File, r *OriginalSaveResume) error {
	saved := make(map[uint16]sav.Actor)
	for _, a := range f.Actors {
		if a.Dead() || a.MapUnitID == 0 {
			continue
		}
		if _, exists := saved[a.MapUnitID]; exists {
			return fmt.Errorf("sav: ambiguous living actor map unit ID %d", a.MapUnitID)
		}
		saved[a.MapUnitID] = a
	}
	targets := make(map[uint16]bool)
	for _, u := range m.Units {
		if _, ok := saved[u.UnitID]; !ok {
			continue
		}
		if targets[u.UnitID] {
			return fmt.Errorf("sav: ambiguous map target unit ID %d", u.UnitID)
		}
		targets[u.UnitID] = true
	}
	for i := range m.Units {
		u := &m.Units[i]
		a, ok := saved[u.UnitID]
		if !ok {
			continue
		}
		r.Joined++
		x := uint32(a.Col())<<8 | uint32(a.FineX)
		y := uint32(a.Row())<<8 | uint32(a.FineY)
		if u.X>>8 != x>>8 || u.Y>>8 != y>>8 {
			r.Moved++
		}
		u.X, u.Y = x, y
		if u.Owner != uint32(a.OwnerSlot) {
			r.Reowned++
		}
		// Install the source owner before construction freezes owner-keyed
		// AI groups. Do not replay HandOver or invent saved group membership.
		u.Owner = uint32(a.OwnerSlot)
	}
	return nil
}

// censusOriginalBlocks measures the block-plane delta against what the map's own ingest
// derives, WITHOUT applying it (L-3).
//
// It counts the records naming a cell the derived plane leaves open. That is the
// encoding-independent question: the save's static byte and this tree's derived
// plane are two encodings of blocking and no claim relates them bit for bit, but
// "open" and "not open" mean the same thing in both.
func censusOriginalBlocks(m *alm.Map, f *sav.File, r *OriginalSaveResume) {
	if f.World == nil {
		return
	}
	r.BlockRecords = len(f.World.Blocks)
	plane := mapload.Passability(m)
	// The derived plane is row-major over the map's own extent, so its width
	// is the map's — but the derivation clamps an extent it cannot honour, so
	// the width is used only where it divides the plane exactly. A census is
	// not worth a wrong index.
	w := int(m.Width)
	if w <= 0 || len(plane) == 0 || len(plane)%w != 0 {
		w = 0
	}
	for _, rec := range f.World.Blocks {
		if rec.Dyn&originalOccupancyBits != 0 {
			r.BlockOccupied++
		}
		if w == 0 {
			continue
		}
		i := rec.Row()*w + rec.Col()
		if rec.Col() < w && i >= 0 && i < len(plane) && plane[i] == 0 {
			r.BlockNovel++
		}
	}
	for i := 0; i < 1000; i++ {
		v, err := f.TriggerLatch(i)
		if err != nil {
			return
		}
		if v != 0 {
			r.Latches++
		}
	}
	for i := len(sav.SessionState{}.Registers); ; i++ {
		v, err := f.TriggerResult(i)
		if err != nil {
			break
		}
		if v != 0 {
			r.UnheldResults = append(r.UnheldResults, [2]int32{int32(i), v})
		}
	}
}

// String is the report a driver prints.
//
// THE PARTY LINE COMES FIRST because it is the axis whose silence cost the owner
// a save: every count below it was already printed and correct while the party
// was a fresh one.
func (r OriginalSaveResume) String() string {
	world := "NO WORLD HALF"
	if r.HasWorld {
		continuity := "read and NOT APPLIED"
		if r.SessionApplied {
			continuity = "RESTORED (100 registers, 448 raw bytes)"
		}
		if len(r.UnheldResults) != 0 {
			continuity += fmt.Sprintf("; result slots past the 100 NOT CARRIED (index, value): %v", r.UnheldResults)
		}
		world = fmt.Sprintf("blocks %d (%d cells the map leaves open, %d occupied), "+
			"latches %d set, diplomacy %d cells, WIN/LOSE %d/%d and Player outcome %d %s",
			r.BlockRecords, r.BlockNovel, r.BlockOccupied, r.Latches,
			r.DiplomacyCells, r.WinCount, r.LoseCount, r.Outcome, continuity)
	}
	return fmt.Sprintf(
		"resume: mission %d map %q label %q outcome %d money %d\n"+
			"        %s\n"+
			"        owner-graph actors %d (%d excluded from living joins), joined %d to map units, MOVED %d, REOWNED %d, RESTOCKED %d\n"+
			"        %s\n"+
			"        %s\n"+
			"        ground sacks %d, item units %d, restored %t\n"+
			"        actor holdings %d RESTORED; party %d, dead/dying %d, off-map %d, unbound %d, unmatched %d skipped\n"+
			"        %d unsupported non-state-0 item effects (ground + holdings) reported and not applied\n"+
			"        cell-trigger records %d, six-byte overlay restored %t (operation26 relocation unsupported)\n"+
			"        cell-record residue %d rows, layer count/residue/Sack/SpellEffect keys and rebound Ground/Air carried %t\n"+
			"        spell-effect graph %d top-level records carried %t (targets, ordered delivery and known area payloads bound)\n"+
			"        projectile store %d distinct id(s), allocator/IDs/leaves carried %t (known coordinate/clock continuation bound separately)\n"+
			"        diaries %d carried (Player + Humanoid-owned), bound to their owner %t (entry meaning unknown; never simulated)\n"+
			"        actor pools %d RESTORED; party %d, excluded %d, unmatched %d skipped\n"+
			"        actor current profiles %d RESTORED; party %d, excluded %d, unmatched %d skipped\n"+
			"        actor spellbooks %d RESTORED (%d absent, %d empty, %d spells); party %d, excluded %d, unmatched %d skipped\n"+
			"        late corpses %d RESTORED, terminal actors %d RETAINED OUTSIDE PLAY, %d unbound (no authored map unit)\n"+
			"        dying owner-graph actors %d RESTORED with current pools, profile and holdings\n"+
			"        structures %d RESTORED (subclasses %d, unbound %d, unmatched %d); map-only %d removed; saved cell links retained\n"+
			"        source actor/load basis, equipment operands and container bookkeeping RESTORED\n"+
			"        supported living source actors bound by archive record; native identity/presentation retained\n"+
			"        saved Groups %d RESTORED; bounded continuation issues: %v\n"+
			"        saved world effects left unbound: %q\n"+
			"        NOT CARRIED: 18 bytes of still-unpromoted session gaps (SAV-SESS-031);\n"+
			"        Unbound Sack/SpellEffect keys, unsupported actor callbacks and\n"+
			"        effect payload components without a decoded field bridge;\n"+
			"        subclass services and structure destruction scheduling;\n"+
			"        complete original object graph and transitive Token/Position state\n"+
			"        remain outside this supported original-session handoff",
		r.Mission, r.MapName, r.Label, r.Outcome, r.Money,
		r.Party, r.Heads, r.Dead, r.Joined, r.Moved, r.Reowned, r.Stocked, world, r.fogLine(), r.Sacks, r.GroundItems, r.GroundApplied,
		r.Stocked, r.StockParty, r.StockDead, r.StockOffMap, r.StockUnbound, r.StockUnmatched,
		r.UnsupportedItemEffects,
		r.CellTriggerRecords, r.CellTriggersApplied,
		r.CellRecords, r.CellRecordsApplied,
		r.SpellEffects, r.SpellEffectsApplied,
		r.Projectiles, r.ProjectilesApplied,
		r.Diaries, r.DiariesApplied,
		r.PoolsRestored, r.PoolsParty, r.PoolsExcluded, r.PoolsUnmatched,
		r.ProfilesRestored, r.ProfilesParty, r.ProfilesExcluded, r.ProfilesUnmatched,
		r.Books.Restored, r.Books.Absent, r.Books.Empty, r.Books.Spells, r.Books.Party, r.Books.Excluded, r.Books.Unmatched,
		r.CorpsesRestored, r.TerminalRestored, r.UnboundRestored,
		r.DyingRestored,
		r.Structures.Restored, r.Structures.Subclasses, r.Structures.Unbound,
		r.Structures.Unmatched, r.Structures.Absent, r.GroupsRestored, r.GroupIssues, r.WorldEffectsRefusal)
}

// fogLine is the explored map's row of that report.
//
// IT STATES WHETHER THE PLANE REACHED THE SCREEN and not merely whether a
// record was read. The three cases are distinct and a reader has to be able to
// tell them apart: no record at all, which is what a between-mission save has;
// a record read on a path with no map screen; and a record that went in, whose
// cell count is printed so it can be checked against the file with savtool.
//
// THE PERCENTAGE IS OF THE RECORDED GRID and nothing else. How much of that the
// original DREW is not decoded — its render gate ORs neighbouring corner words,
// so the drawn extent may exceed the set cells — so this number is what the
// file holds, not a prediction of what a screen shows.
func (r OriginalSaveResume) fogLine() string {
	if r.FogCells == 0 {
		return "explored map: NO RECORD in this save"
	}
	pct := 100 * float64(r.FogSet) / float64(r.FogCells)
	if !r.FogApplied {
		return fmt.Sprintf("explored map: %d of %d cells (%.1f%%) read and NOT APPLIED "+
			"- no map screen on this path",
			r.FogSet, r.FogCells, pct)
	}
	return fmt.Sprintf("explored map: %d of %d cells (%.1f%%) RESTORED",
		r.FogSet, r.FogCells, pct)
}

// String is the party half of that report, in the reader's units.
func (p RestoredParty) String() string {
	if p.Fallback {
		return fmt.Sprintf("party: NO CHARACTER RESTORED -- opened with the fresh party (%v)", p.Err)
	}
	// THE LEADER IS NAMED IN THE FILE'S OWN UNITS, AND SO IS THE RULE THAT
	// FOUND HIM. "led from 1" says the participant's character was written
	// second and now leads; "led from 0" says the file already had him first.
	// Two of the three rules are this tree's own choice, so which one applied
	// is printed beside the position: a party ordered by the fallback is a
	// party ordered on an inference, and a reader is entitled to know which he
	// is looking at.
	lead := fmt.Sprintf("led from position %d by %s", p.LeadFrom, p.LeadRule)
	if p.LeadFrom < 0 {
		lead = p.LeadRule.String()
	}
	s := fmt.Sprintf("party: %d persistent characters restored, %d temporary allies excluded, "+
		"%d with statistics and pools, %d off their own Humans row\n"+
		"        %s\n"+
		"        %d claimed a map placement and %d of those records were withdrawn,\n"+
		"        %d rebound to the script so an arm naming one measures the character\n"+
		"        wearing %d pieces (%d to the pack for want of a slot), carrying %d, armed %d of %d\n"+
		"        %d character-owned skill/experience sets restored\n"+
		"        %d unsupported non-state-0 item effects reported and not applied\n"+
		"        %d spellbooks, %d learned spell memberships RESTORED\n"+
		"        %d saved spell parameter sets RESTORED; NOT APPLIED: %d journals holding %d entries\n"+
		"        %d carry capacities, %d own-weight/load words RESTORED",
		p.Characters, p.Temporary, p.Pools, p.Definitions,
		lead,
		len(p.MapUnitIDs), p.Withdrawn, p.Rebound,
		p.Worn, p.WornSpare, p.Carried, p.Weapons, p.Armed,
		p.Skills,
		p.UnsupportedItemEffects,
		p.SpellbookChars, p.SpellRecords, p.SpellParameters, p.JournalChars, p.JournalEntries,
		p.Capacity, p.Unknowns)
	if p.Err != nil {
		s += fmt.Sprintf("\n        WALK STOPPED SHORT: %v", p.Err)
	}
	return s
}

// clearRestoredMissionPosition removes coordinates and map placement IDs before
// entering another mission. They belong to the previous map; character pools
// and other saved values remain current. The next map then uses its own drop.
func clearRestoredMissionPosition(party []mapload.PartyMember) {
	for i := range party {
		if s := party[i].Saved; s != nil {
			s.Cell, s.MapUnitID = mapload.Cell{}, 0
		}
	}
}

// RestoreOriginal opens a mission or town from the original-format SAV graph.
// Bind the imported baseline before hired-roster growth can replace its slices.
// A hired squad is a saved group of its own (SAV-614, SAV-617); SAV-609's
// application map flags come from current state rather than a lazy UI cache.
// A save loaded under changed mods, or with worn things moved to a pack,
// answers that list as a *ui.ModLoadNotice; the load is complete.
func (f *FrontEnd) RestoreOriginal(saved []byte) (open ui.MapOpener, town bool, err error) {
	open, town, lost, err := f.restoreOriginal(saved, nil)
	if err == nil && len(lost) != 0 {
		err = &ui.ModLoadNotice{Changes: ui.ModMismatch{Reason: loadNoticeReason(lost), Rows: lost}}
	}
	return open, town, err
}

// restoreOriginal is RestoreOriginal; a non-nil guest replaces the guest
// record the save carries, as a guest's win brings her back to the stash.
// lost lists what a save loaded under changed mods no longer holds and the
// worn things the load put in a pack.
func (f *FrontEnd) restoreOriginal(saved []byte, guest *guestMission) (open ui.MapOpener, town bool, lost []ui.ModMismatchRow, err error) {
	err = readSave(saved, func(from sav.LoadSource) (err error) {
		open, town, lost, err = f.restoreSource(from, guest)
		return err
	})
	return open, town, lost, err
}

// restoreSource is restoreOriginal over what the LOAD reads of the file.
func (f *FrontEnd) restoreSource(from sav.LoadSource, guest *guestMission) (open ui.MapOpener, town bool, lost []ui.ModMismatchRow, err error) {
	src, err := f.sourceOf(from)
	if err != nil {
		return nil, false, nil, err
	}
	if guest != nil {
		// The records of the won links wait above the town's own list, each
		// replacing the town's record of his key.
		src.guest = guest.over(src.guest)
		// The game in progress holds what the stash kept.
		src.campaign.town.kept = nil
	}
	selectedMarkers, err := f.campaign().selectedMarkers(f, src)
	if err != nil {
		return nil, false, nil, err
	}
	in := f.originalInstall()
	// The LOAD's random session: the recorded seed in the launch mode, its
	// state carried through the load path's reseeds (SESS-083).
	var cancel func()
	src.currentRandom, cancel = f.prepareLoadRandom(src.campaign.randomSession)
	defer cancel()
	if src.campaign.mission == 0 {
		lost, err = f.restoreOriginalTown(src, in, selectedMarkers)
		town = err == nil
	} else {
		open, town, lost, err = f.restoreOriginalMission(src, in, selectedMarkers)
	}
	lost = append(src.leaves.lostRows(src.campaign.mission != 0), lost...)
	// A file that lost its end loads without the campaign record and says so;
	// one that needs what was lost is a damaged save (DIV-7379).
	if src.sf.LostEnd() {
		if err != nil {
			return open, town, lost, damagedSave(err)
		}
		lost = append([]ui.ModMismatchRow{{Kind: ui.ModMismatchCampaignLost}}, lost...)
	}
	return open, town, lost, err
}

// originalSourceOf is saved decoded as the LOAD reads it.
func (f *FrontEnd) originalSourceOf(saved []byte) (*originalSource, error) {
	var out *originalSource
	err := readSave(saved, func(from sav.LoadSource) (err error) {
		out, err = f.sourceOf(from)
		return err
	})
	return out, err
}

// sourceOf is from decoded.
func (f *FrontEnd) sourceOf(from sav.LoadSource) (*originalSource, error) {
	leaves, err := fileLeavesOf(from)
	if err != nil {
		return nil, err
	}
	saved := from.Saved
	if saved, err = repairLoadedEquipmentRows(saved, editionDialect(f.Base().Profile.Edition()).MapRuntimeIDs(), f.Table, leaves.mission != nil); err != nil {
		return nil, err
	}
	if err := validateOriginalGame(saved, f.Base().Profile.GameOf()); err != nil {
		return nil, err
	}
	var skills sim.Rules
	if f.Table != nil {
		skills = f.Table.Rules
	}
	mods := f.modContext()
	mods.Classes = f.originalInstall()
	source, err := decodeOriginalSource(saved, mods, skills, f.Campaign.Value(), f.missionPointed(), leaves)
	if e, ok := err.(missionLoadError); ok {
		return nil, e.localized(f.textSelector())
	}
	return source, err
}

// waitingRegistry is the party (each under his newest record) and records of
// stash, less those keyed in fallen, who fell in a link and stay gone. kept is
// what LOAD takes of those who still wait.
func (f *FrontEnd) waitingRegistry(stash []byte, won *guestMission, fallen []string) (ref, waiting []mapload.PartyMember, kept *keptPart, err error) {
	var src *originalSource
	var draft *CampaignSession
	err = readSave(stash, func(from sav.LoadSource) (err error) {
		if src, err = f.sourceOf(from); err != nil {
			return err
		}
		draft = &CampaignSession{}
		_, loss, err := draft.restoreOriginalTown(src, f.originalInstall(), f.Campaign.Value())
		if err != nil {
			return err
		}
		kept = &loss.kept
		return f.takeModLoss(draft, loss)
	})
	if err != nil {
		return nil, nil, nil, err
	}
	heroes := campaignHeroes{waiting: draft.Carried, records: src.guest, won: won, fallen: fallen}
	ref, waiting = heroes.parties()
	return ref, waiting, kept.keyed(draft.Carried).of(func(key string) bool { return !heroes.left(key) }), nil
}

// originalCampaignDecode is what an original SAV says about the campaign: the
// difficulty, the mission it was saved in, the town its campaign record
// describes and the current-session supplement when the file carries one.
type originalCampaignDecode struct {
	difficulty  mapload.Difficulty
	mission     int
	town        *Town
	progress    *campaignProgress
	session     *currentSessionData
	actions     *currentActionData
	document    *sav.DocumentData
	quickSpells ui.ShortcutSlots
	// fileSession is the session the file states in its own tail, nil when
	// an engine document or nothing states it.
	fileSession *currentSessionData
	// randomSession is the random session the file recorded, or one seeded
	// from the file's own bytes when it recorded none.
	randomSession random.Session
	// dropped are the campaign missions a town save under changed mods named
	// and the active campaign no longer declares (pruneUndeclaredMissions).
	dropped []int
	// lost names the towns and the main mission the campaign no longer has,
	// stands the town the party's place moved to, 0 where it did not.
	lost   []ui.ModMismatchRow
	stands int
}

// decodeOriginalCampaign decodes and validates the complete campaign
// projection of an original SAV over the install's campaign, from plain
// values. It changes nothing: a malformed campaign tail cannot install a
// party, purse, town or partial progress record. stated is what the file
// states in its own records: the ordinary bindings the supplement may
// replace, and a session a file without an engine document states. changed
// is a save admitted under changed mods.
func decodeOriginalCampaign(sf *sav.File, saved []byte, campaign Campaign, stated originalFileState, changed bool) (*originalCampaignDecode, error) {
	quickSpells := stated.quickSpells
	difficulty, err := fileCampaign(sf).headerDifficulty(sf.Head.Difficulty)
	if err != nil {
		return nil, err
	}
	// Decode and validate the complete campaign projection before changing any
	// front-end field. A malformed campaign tail therefore cannot install a
	// party, purse, town, or partial progress record.
	n := int(sf.Head.Mission)
	currentSession := stated.session
	var currentActions *currentActionData
	var currentDocument *sav.DocumentData
	savedRandom := random.Session{Seed: random.SeedOf(saved)}
	// A file whose own tail states the session has no engine document.
	if stated.session == nil {
		if doc, err := sav.DecodeDocumentData(saved); err == nil {
			recorded, ok, err := recordedSession(doc.State)
			if err != nil {
				return nil, err
			}
			if ok {
				savedRandom = recorded
			}
			a, err := readCurrentActions(&doc)
			if err != nil {
				return nil, err
			}
			if a != nil {
				if !ok {
					savedRandom = random.Session{}
				}
				currentSession = a.Session
				currentActions, currentDocument = a, &doc
			}
		}
	} else if n == 0 {
		doc, a, session, recorded, err := townFileState(saved, stated.session, base.Game(sf.EnvelopeGame()))
		if err != nil {
			if err := stated.leaves.misfit(err); err != nil {
				return nil, err
			}
		}
		if recorded != nil {
			savedRandom = *recorded
		}
		if session != nil {
			currentSession, currentActions, currentDocument = session, a, doc
		}
	} else {
		if currentSession, err = missionSession(stated.leaves, stated.session, base.Game(sf.EnvelopeGame())); err != nil {
			return nil, err
		}
	}
	if currentSession != nil && currentSession.Difficulty != nil {
		difficulty = *currentSession.Difficulty
	}
	restoredTown := NewTown(campaign.townData(currentSession.statesCampaign()))
	var restoredProgress *campaignProgress
	var dropped []int
	var lost []ui.ModMismatchRow
	var stands int
	projection, ok, err := sf.Campaign()
	if err != nil {
		return nil, err
	}
	if currentActions == nil && stated.session == nil {
		flag, found, err := sf.StateLeaves().ReadLeaf("/CurrentState/InBattle")
		if err != nil {
			return nil, err
		}
		explicit := found && !flag.Dir && flag.Type == reg.TypeInt
		switch {
		case explicit && flag.Int == 0:
			n = 0
		case n == 0 && (explicit || sf.World != nil):
			if ok && projection.SelectedMission != 0 {
				n = int(projection.SelectedMission)
			} else if number, valid := missionNumber(MapEntry{FromArchive: true, Source: sf.Head.MapName}); valid && uint64(number) <= 0xffffffff {
				n = number
			} else if explicit {
				return nil, fmt.Errorf("original save: no mission number for battle")
			}
		}
	}
	if ok && currentSession.statesCampaign() {
		if projection.Main.Mission != uint32(n) || projection.SelectedMission != uint32(n) {
			return nil, fmt.Errorf("current second campaign document does not match its mission")
		}
	} else if ok {
		if changed {
			if n == 0 {
				lost = standInMain(campaign, &projection)
			}
			dropped = pruneUndeclaredMissions(campaign, &projection)
			if n != 0 && slices.Contains(dropped, n) {
				return nil, missionLoadError{word: "load.mods.no_mission", name: fmt.Sprint(n)}
			}
		}
		healGuestChapter(&projection, currentSession, n)
		liftSideAges(campaign, &projection, currentSession)
		progress, err := campaignProgressFromSAV(campaign, projection)
		if err != nil {
			return nil, err
		}
		restoredProgress = progress
		restoredTown = newTownFromCampaignProgress(campaign, progress)
	}
	if n == 0 {
		restoredTown.lastMap = sf.Head.MapName
	}
	restoredTown.trace = savedTraceFlags(sf.Trailer)
	quickSpells, err = currentQuickSpells(sf, quickSpells, currentSession)
	if err != nil {
		return nil, err
	}
	if currentSession != nil {
		restoredTown.second = currentSession.Second.restore()
		restoredTown.second.bindRows(campaign.Towns)
		for _, r := range currentSession.Taken {
			restoredTown.taken[offerRef{r.Chapter, TownBuilding(r.Building), r.Index}] = true
		}
		restoredTown.offerLabels = cloneOfferLabels(currentSession.OfferLabels)
		towns := currentSession.Towns
		if changed {
			var gone []ui.ModMismatchRow
			towns, gone = restoredTown.heldTowns(towns, currentSession.Won)
			if lost = append(lost, gone...); len(gone) != 0 {
				stands = towns.Town
			}
			currentSession.ConsumedHeroGrants = slices.DeleteFunc(slices.Clone(currentSession.ConsumedHeroGrants), func(chapter int) bool {
				return len(campaign.Chapters[chapter].AddHero) == 0
			})
		}
		if err := restoredTown.restoreTowns(towns); err != nil {
			return nil, err
		}
		for _, n := range currentSession.Won {
			restoredTown.won[n] = true
		}
		if currentSession.DocumentMission != nil {
			restoredTown.docMission = *currentSession.DocumentMission
		}
		if err := validateSnapshotHeroGrants(campaign, currentSession.ConsumedHeroGrants); err != nil {
			return nil, err
		}
		for _, chapter := range currentSession.ConsumedHeroGrants {
			restoredTown.consumeHeroGrants(chapter, campaign.Chapters[chapter].AddHero)
		}
	}
	// A guest's mission is no record of the waiting campaign; the guest record
	// is checked against the active mods after this decode (restoreGuest).
	location := n
	if n == 0 && restoredProgress != nil && currentSession != nil && currentSession.GuestWaiting {
		location = restoredProgress.selected
	}
	if restoredProgress != nil && currentSession != nil && currentSession.Guest != nil && currentSession.Guest.Number == n && n != 0 {
		location = restoredProgress.selected
	}
	if err := validateCampaignLocation(campaign, restoredProgress, location, "original save"); err != nil {
		return nil, err
	}
	if n == 0 && campaign.completedBy(restoredTown) {
		return nil, errCompletedCampaignFile
	}
	return &originalCampaignDecode{difficulty: difficulty, mission: n, town: restoredTown, progress: restoredProgress,
		session: currentSession, actions: currentActions, document: currentDocument, quickSpells: quickSpells,
		fileSession: stated.session, randomSession: savedRandom, dropped: dropped, lost: lost, stands: stands}, nil
}

// healGuestChapter puts the campaign record of a save inside a guest's mission
// back on the chapter the campaign waits in, as restoreTown writes it now. An
// older save moved the record to the guest's mission when that is a main one;
// the waiting town's own SAV, which the guest record holds, states the chapter.
func healGuestChapter(p *sav.CampaignProjection, s *currentSessionData, n int) {
	if n == 0 || int(p.Main.Mission) != n || s == nil || s.Guest == nil || s.Guest.Number != n ||
		len(s.Guest.Stash) == 0 {
		return
	}
	raw, err := sav.LoadDocument(s.Guest.Stash, savedLeafValue)
	if err != nil {
		return
	}
	sf, err := sav.Open(raw.Saved)
	if err != nil {
		return
	}
	w, ok, err := sf.Campaign()
	if err != nil || !ok || w.Main.Mission == p.Main.Mission {
		return
	}
	p.Main, p.Children, p.Mercenaries = w.Main, w.Children, w.Mercenaries
	p.InnNPC, p.InnMission, p.TCMission, p.ShopMission = w.InnNPC, w.InnMission, w.TCMission, w.ShopMission
	p.SelectedMission, p.AutoGetMission, p.LastMission = w.SelectedMission, w.AutoGetMission, w.LastMission
}

// restoreOriginalTown installs the between-mission game an original SAV
// describes. The city is completed on a detached session: a hired-roster
// refusal must not replace the running campaign, counters or observer. Under
// changed mods the town takes away what they no longer hold before the
// install, and the list of it is returned.
func (f *FrontEnd) restoreOriginalTown(src *originalSource, in originalInstall, selectedMarkers map[int]bool) ([]ui.ModMismatchRow, error) {
	draftAudio := ui.NewAudioScope(f.SoundPlayer)
	defer draftAudio.Destroy()
	var draft CampaignSession
	report, loss, err := draft.restoreOriginalTown(src, in, f.Campaign.Value())
	if err != nil {
		return nil, err
	}
	if err := f.takeModLoss(&draft, loss); err != nil {
		return nil, fmt.Errorf("original between-mission save: %w", err)
	}
	if err := src.settleHires(&draft, &f.InstallResources, &loss); err != nil {
		return nil, fmt.Errorf("original between-mission save: %w", err)
	}
	src.returnToTown(&draft, &f.InstallResources, &loss)
	if err := src.renewTownBooks(&draft, &f.InstallResources); err != nil {
		return nil, fmt.Errorf("original between-mission save: %w", err)
	}
	f.Units = cloneCandidateUnits(f.Units)
	f.installCandidate(&restoreCandidate{fame: draft.fame, quickSpells: src.quickSpells, offered: src.offered(),
		difficulty: src.campaign.difficulty, town: draft.Town, carried: draft.Carried,
		originalCity: draft.originalCity, townOnly: true, worldSelectedOnce: selectedMarkers, worldMapReturn: src.worldMapReturn(),
		randomSession: &src.currentRandom, guest: src.guest, guestWaiting: src.campaign.session != nil && src.campaign.session.GuestWaiting})
	f.CampaignSession.reportTown(src, report)
	rows := f.townRows(loss.rows, draft.Carried, in.selector)
	for _, p := range report.Packed {
		rows = addPackedRow(rows, draft.Carried[p.member].Name, p, in.table, &f.Words, in.selector)
	}
	return rows, nil
}

// restoreOriginalMission prepares the mission an original SAV was saved in and
// returns the opener that commits it.
func (f *FrontEnd) restoreOriginalMission(src *originalSource, in originalInstall, selectedMarkers map[int]bool) (ui.MapOpener, bool, []ui.ModMismatchRow, error) {
	names, err := src.savedMap(&f.InstallResources, in.selector)
	if err != nil {
		return nil, false, nil, err
	}
	plan, err := src.planMission(in, cloneCandidateUnits(f.Units), selectedMarkers)
	if err != nil {
		return nil, false, nil, err
	}
	candidate := plan.candidate
	candidate.randomSession = &src.currentRandom
	if src.guest != nil && src.guest.hero == nil && src.guest.leavesHeroOut() && len(src.guest.stash) != 0 {
		if ref, _, _, err := f.waitingRegistry(src.guest.stash, nil, nil); err == nil && len(ref) != 0 {
			src.guest.hero = guestHeroOf(ref)
		}
	}
	candidate.guest = src.guest
	if candidate.town != nil {
		candidate.town.guest = src.guest
	}
	var liveBank *[1024]int32
	if file := src.campaign.fileSession; file.statesCampaign() {
		liveBank = &file.Second.Bank
	}
	var lost []ui.ModMismatchRow
	open := f.requestOpener(missionRequest{n: src.campaign.mission, party: plan.restored, initialPurse: plan.savedPurse, liveBank: liveBank,
		prepare: src.prepareMission(in, plan), activate: &candidate.activate, units: candidate.units,
		difficulty: src.campaign.difficulty, town: candidate.town, savedMap: originalMapName(src.sf.Head.MapName), savedSize: names, fill: f.campaignFill(),
		loaded: func(mw *mapWorld) {
			if names != nil && names.bytes != nil {
				mw.mission.state.mapOf = names.Map
			}
			lost = src.missionRows(mw, in.selector)
		}})
	candidate.prepared.viewer, candidate.prepared.tick, candidate.prepared.order, candidate.prepared.cadence,
		candidate.prepared.affect, candidate.prepared.advance, candidate.prepared.attack, candidate.prepared.grab,
		candidate.prepared.stance, candidate.prepared.march, err = open()
	if err != nil {
		return nil, false, nil, err
	}
	if candidate.activate == nil {
		return nil, false, nil, fmt.Errorf("prepared original mission has no live-driver commit")
	}
	return openPrepared(candidate.prepared, func() { f.installCandidate(candidate) }), false, lost, nil
}

// OriginalSaveLabel is the row the LOAD GAME window shows for one such file.
//
// IT IS BUILT FROM THE HEAD ALONE so that listing a directory of saves costs one
// short read each and never a full decode — the same bargain SaveLabel makes for
// our own format. A file that will not read has no label and is dropped from the
// list by the caller, not shown as a row that would refuse when chosen.
//
// selector IS THE READER'S OWN CHOICE, not a fact read from the file — see
// asciiLabel's own doc for why.
func OriginalSaveLabel(saved []byte, selector int) (string, error) {
	sf, err := sav.Open(saved)
	if err != nil {
		return "", err
	}
	return originalSaveLabelOf(sf.Label, selector), nil
}

// asciiLabel makes a label drawable, decoding it through the CURRENT
// install's own single-byte page rather than refusing every byte past ASCII.
//
// WHICH PAGE A GIVEN .sav's LABEL WAS ACTUALLY WRITTEN IN IS STILL NOT A FACT
// THIS TREE KNOWS. The format spec calls the region a string and does not say
// what encodes it; one save in the corpus begins with the byte 0xE0, which is
// a Cyrillic letter in more than one of the pages this game is known to use
// and a DIFFERENT letter in each. That is still true and still unresolved.
//
// WHAT CHANGED IS THAT THIS BUILD NOW WRITES ONE ITSELF: a SAV label this
// build's own SAVE dialog produces is encoded through textinput.EncodeRune
// under the selected install's own selector (playerMissionSave), the same
// mechanism already used to draw every other installed string.
// Decoding through textinput.DecodeByte — its exact inverse — is
// therefore an EXACT, lossless read of what THIS BUILD wrote, not a guess.
// For a label this build did not write (a genuinely original .sav, or a
// stray byte a stray writer produced), the same decode is still only a
// CHOSEN DEFAULT: the current install's own code page, on the same
// convention every other piece of installed text already draws through,
// rather than an invented fact about that file's own origin. A byte the
// chosen page cannot represent — a control byte, or the one Windows-1251
// gap (textinput.DecodeByte) — still becomes '?', so a name's length and
// shape survive even where a letter cannot.
//
// This is no longer an open question on the write side (golden rule 4 is
// satisfied by round-tripping our own encoder, not by guessing); it remains
// one for a label this build never wrote, which is why the fallback stays.
func asciiLabel(raw []byte, selector int) string {
	var out []rune
	for _, c := range raw {
		if c == 0 {
			// A NUL ends a C string; nothing past it is label.
			break
		}
		if r, ok := textinput.DecodeByte(c, selector); ok {
			out = append(out, r)
			continue
		}
		out = append(out, '?')
	}
	return string(out)
}
