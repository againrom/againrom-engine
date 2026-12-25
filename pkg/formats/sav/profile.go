package sav

import (
	"againrom/pkg/savedclass"
	"fmt"

	"againrom/pkg/scriptprofile"
)

// Profile is the game a SAV belongs to: the envelope magic, the serializer
// programmes the one document walk runs and the world-half widths. The two
// games share the envelope, the codec, the head, the Player-list position,
// the world selector and the trailer (R2-SESSION-017, R2-SESSION-018); a
// profile states only where the second game's serializers differ.
type Profile struct {
	// Game is the game the envelope alone names, the way base.Game
	// normalizes it. The Asg& envelope names none: the first game's
	// originals and both games' engine documents use it, and an engine
	// document names its game in its session record.
	Game string
	// Magic is the four envelope bytes at offset 0.
	Magic string

	programmes map[string][]step
	group      []step
	// cellLen is the stride of the terrain's second list and sessionLen the
	// extent of the session block (R2-SESSION-019, R2-ENGINE-603).
	cellLen, sessionLen int
	// cellTail is that a cell entry carries the first game's trigger tail
	// and residue at payload +0x2c..+0x33.
	cellTail          bool
	cellTriggerAt     int
	cellFootprintAt   int
	cellEmbeddedKeyAt int
	// leafState is that StateData checks a mission file's state store by
	// its grammar and root alone, leaving each leaf to the reader that takes
	// it: the second game's store holds an empty shortcut array (DIV-4154)
	// where the first game's exact shape wants four cells.
	leafState bool
	// readsMarked is that the game's lookup reads a state store record with
	// the deleted mark: the first game's does not test it (REG-101), the
	// second's does not find it (R2-ASSET-556).
	readsMarked bool
	// session is where the session block's fields lie.
	session sessionLayout
	// extraList is the counted Token list after the Sacks that only the
	// second game writes (R2-ENGINE-601).
	extraList bool
	// maxSpellID is the highest spell ID a book slot holds. The first game's
	// profile is the one every engine document uses, so it takes the longest
	// book too; a first-game World refuses a book past its own spells.
	maxSpellID uint32
	// mainSkill is that Humanoid's 24-byte experience block opens with the
	// main skill, then the experiences of skills 1..5 (R2-ENGINE-320); the
	// first game's block is six experiences.
	mainSkill        bool
	packedActorState bool
	// shortcutBytes is the width the state store's SpellBook/Shortcuts must
	// have; negative admits any width (DIV-4154).
	shortcutBytes int
	// optionOrder is the order a SAVE writes the GameOptions leaves in; nil
	// is name order.
	optionOrder []string
	// scenarioTail is that the campaign tail after the state store is the
	// pair list, the Scenario record and the nine client buffers
	// (R2-SESSION-021), not the first game's campaign record.
	scenarioTail bool
	// localHeader is that LOAD compares the version signed, decodes the
	// header's blob length and seeks the tail by its blob end, with no test
	// of one against the other (R2-ENGINE-723).
	localHeader bool
	// markerPair is that the document reads both trailer marker dwords
	// whatever the first holds (R2-SESSION-774).
	markerPair bool
	// wordSelection is that Objects/Selection is read through the word-array
	// reader: an int array gives each dword's low word and a scalar int gives
	// one word, the zero-extended low byte of its value (R2-ENGINE-4202).
	wordSelection bool
	// itemWord is that LOAD reads an Item's +0xe (R2-SESSION-314) and +0x47
	// (R2-ENGINE-210).
	itemWord bool
	// damageFifteens is that a Unit record's two damage bytes are the code of
	// intmath.FromFifteens (R2-ENGINE-483, R2-ENGINE-478 step 1). The first
	// game keeps the two bytes as they stand (HERO-DAMAGE-022, UNIT-176).
	damageFifteens bool
	// form is how a SAVE turns an engine document into this profile's
	// records; nil for the first game, whose records the engine writes.
	form *documentForm
	// playerFormation is the raw Player member holding the formation block
	// (PlayerTail); empty where no claim places one. R2-SESSION-020 leaves
	// the second game's 2,560 and 36 Player bytes unnamed.
	playerFormation string
	// creatureSpells is where a Unit record holds its class spell slots.
	creatureSpells creatureSpellWindow
}

// KillGradeBlock is the second game's Player member that holds the kill
// grades at +0x44: 2,560 bytes, one per creature serverID.
const KillGradeBlock = "PRaw2560"

// PlayerPreferenceName is the second game's Player member that holds the
// preference bytes: the first game's block, its formation byte at the same
// place, then the auto-cast mask and three bytes (R2-SESSION-150,
// R2-ENGINE-2312).
const (
	PlayerPreferenceName = "PRaw36"
	PlayerPreferenceLen  = 36
	PlayerAutoCastByte   = 0x20
)

// BuiltPlayerPreference is the preference bytes of a Player record whose
// engine block is tail.
func BuiltPlayerPreference(tail []byte) [PlayerPreferenceLen]byte {
	return [PlayerPreferenceLen]byte(preferenceFill(tail))
}

// FirstGame is the first game's profile, the one every engine document uses.
// Both profiles name every field, so each flag is a value read of its row.
var FirstGame = &Profile{Game: "", Magic: Magic, programmes: programmes, group: groupProgramme,
	cellLen: cellRecLen, sessionLen: sessionLen, cellTail: true, cellTriggerAt: 0x2c, cellFootprintAt: 0, cellEmbeddedKeyAt: 0,
	leafState: false, readsMarked: true, session: firstSessionLayout, extraList: false, maxSpellID: bookIDCeiling, mainSkill: false, packedActorState: false,
	shortcutBytes: 16, optionOrder: nil, scenarioTail: false, localHeader: false, markerPair: false, wordSelection: false, itemWord: false, damageFifteens: false, form: nil,
	playerFormation: PlayerTailName, creatureSpells: firstCreatureSpells}

// SecondGame is the second game's `Bsg&` profile. Its Token head stores the
// +0x0c word as u16 (38 bytes, R2-ENGINE-209); Unit carries a 184-byte sixth
// raw block; Humanoid has no Diary reference (R2-ENGINE-208); Player writes
// 2,560 raw bytes before its groups and 36 after them, with no Diary
// (R2-SESSION-020); Pointer is a Building with one more DWORD
// (R2-ENGINE-603); Outpost and Inn write a Building alone (R2-SESSION-502,
// R2-ENGINE-2372) and Building has no Tavern (R2-ENGINE-1820). Humanoid's raw
// 24 holds the main skill and the five school experiences (R2-ENGINE-320).
var SecondGame = &Profile{Game: "rom2", Magic: "Bsg&", programmes: secondProgrammes(), group: groupProgramme,
	cellLen: secondCellLen, sessionLen: secondSessionLen, cellTail: false, cellTriggerAt: 0x34, cellFootprintAt: 0x2c, cellEmbeddedKeyAt: 0x3a,
	leafState: true, readsMarked: false, session: secondSessionLayout, extraList: true, maxSpellID: bookIDCeiling, mainSkill: true, packedActorState: true,
	shortcutBytes: -1, optionOrder: secondOptionOrder, scenarioTail: true, localHeader: true, markerPair: true, wordSelection: true, itemWord: true, damageFifteens: true, form: secondForm,
	playerFormation: "", creatureSpells: secondCreatureSpells}

// secondForm is the second game's records written from an engine document:
// the trailer's two words are 0xBADFACE1 (R2-SESSION-018); Player's 2,560
// raw bytes and 36 preference bytes are a new Player's (R2-ENGINE-675,
// DIV-4305) until ProfileKeeps.Players holds its own; Unit's sixth raw
// block is the engine order's fields and the constructor's under the kept
// ones (DIV-4471, DIV-4479); the Diary sites drop; the Token and
// Effect words keep their low 16 bits (R2-ENGINE-209). The town writer's
// SpellBook/Shortcuts array has no element (R2-SESSION-285). A Building the
// World holds as a Pointer is a Pointer record with its word (R2-ENGINE-603),
// one it holds as an Inn an Inn record, as a Shop a Shop with its word.
var secondForm = &documentForm{marker: 0xbadface1, global: 0xbadface1, emptyArrays: []string{"/SpellBook/Shortcuts"}, dropClasses: []string{"Diary"},
	pointer: formRetype{from: "Building", to: "Pointer", word: "P6C"}, inn: formRetype{from: "Building", to: "Inn"}, shop: formRetype{from: "Building", to: "Shop", word: "S70"},
	// The key list holds the cells 0x807 up to 0xedee whose plane-two byte
	// exceeds 0x0f (R2-SESSION-019); the entry map is written bucket by
	// bucket, (key >> 4) mod 100, each entry holding its own key at +0x3a
	// (R2-SESSION-310, R2-SESSION-311) and its ground and air occupant
	// again at +0x2c and +0x30. Result slot 901 is 1: only the
	// session init writes it (R2-SESSION-313); the diplomacy block opens
	// 1 1 0 0, the constructor's bytes (R2-ENGINE-760). The server gives
	// Player P sight by Player Q's bodies from bit 0x10 of M[Q][P]
	// (R2-ENGINE-826).
	terrain: &terrainForm{from: 0x807, to: 0xedee, above: 0x0f, buckets: 100, keyAt: 0x3a - 0x2c, groundAt: 0x2c - 0x2c, airAt: 0x30 - 0x2c, eventAt: 0x34 - 0x2c},
	results: map[int]int32{901: 1}, diplomacyHead: []byte{1, 1, 0, 0}, diplomacyOwner: 0x50000001, sightBit: 0x10,
	// The original's attack planner reads the target of order 3 before any
	// null test (R2-ENGINE-936), and its order-3 setter stores a target
	// (R2-ENGINE-937). An attack with no target to write is the record of
	// a unit with no order: order 12, state 0 (R2-SESSION-356).
	killBlock: KillGradeBlock, preference: PlayerPreferenceName,
	order: &formOrder{code: "U50", state: "U54", phase: "U58", from: "U158", into: "URaw184", attack: 3, idle: 12, patrol: 0xa, target: 0x0c,
		walk: &formWalk{programmeAt: 0x20, programme: 4, state: 1, order: 1, prepared: 1, held: 0xb},
		// The cast orders' target, spell and cell (R2-ENGINE-541) and the
		// escort orders' target (R2-ENGINE-1726).
		operands: map[uint32][]formOperand{
			0xd: {{0x28, 4}, {0x30, 4}}, 0xe: {{0x30, 4}, {commandCell, 2}},
			8: {{0x10, 4}, {0x70, 1}}, 0x11: {{0x10, 4}, {0x70, 1}},
			// The patrol's point and latch (R2-ENGINE-1624).
			0xa: {{commandCursor, 6}},
			// The support order's own cast at a unit (R2-ENGINE-4865).
			0x17: {{8, 1}, {commandRange, 1}, {0x28, 4}, {0x30, 4}},
		},
		casting: map[uint32]byte{0x17: 8}},
	fields: []formField{
		{site: formRaw, name: PlayerTailName, into: []formAdd{{KillGradeBlock, zeroFill(2560)}, {PlayerPreferenceName, preferenceFill}}},
		{site: formRaw, name: "U158", into: []formAdd{{"URaw184", commandFill}}},
		{site: formInline, name: "Diary"},
		{site: formSlot, name: "Diary"},
		{site: formRaw, name: "O6C"},
		{site: formValue, name: "O80"},
		{site: formValue, name: "O84"},
		{site: formValue, name: "O88"},
		{site: formValue, name: "O8C"},
		{site: formWord, name: "T0C"},
		{site: formWord, name: "E0C"},
	}}

const (
	secondCellLen    = 62
	secondSessionLen = 10374
)

// sessionLayout places the session block's fields: offsets from the block's
// first byte, the result slot count and the diplomacy matrix side.
type sessionLayout struct {
	results, latches, rawHead, rawMid, diplomacy, won, lost int
	resultCount, diplomacySide                              int
}

var firstSessionLayout = sessionLayout{
	results: sessTriggerResults, latches: sessTriggerLatches, rawHead: sessRawHead, rawMid: sessRawMid,
	diplomacy: sessDiplomacy, won: sessWon, lost: sessLose,
	resultCount: triggerResultCount, diplomacySide: scriptprofile.FirstPlayers,
}

// secondSessionLayout reads the second game's widths (R2-SESSION-019) with
// the first game's fields by position: 1,000 result slots, the 1,000 latches,
// the two raw regions, an 8-byte head and a 70x70 matrix, then the same
// 18-byte tail. The slot and matrix readings are inference (DIV-4170).
var secondSessionLayout = sessionLayout{
	results: 0, latches: 4000, rawHead: 5000, rawMid: 5048,
	diplomacy: 5456, won: 10362, lost: 10370,
	resultCount: 1000, diplomacySide: scriptprofile.SecondPlayers,
}

// profiles are the envelopes Open accepts, by magic.
var profiles = []*Profile{FirstGame, SecondGame}

// ProfileOf answers the profile whose magic opens b.
func ProfileOf(b []byte) (*Profile, bool) {
	if len(b) < 4 {
		return nil, false
	}
	for _, p := range profiles {
		if string(b[:4]) == p.Magic {
			return p, true
		}
	}
	return nil, false
}

// ProfileNamed answers the profile of a document's game: empty is the
// first game's Asg& profile.
func ProfileNamed(game string) (*Profile, error) {
	for _, p := range profiles {
		if p.Game == game {
			return p, nil
		}
	}
	return nil, fmt.Errorf("sav: no document profile for game %q", game)
}

// cellPrefix is the payload bytes of a terrain entry read through the first
// game's cell fields; cellRest the entry bytes after them, carried whole.
func (p *Profile) cellPrefix() int {
	if p.cellTail {
		return cellRecLen - 2
	}
	return 0x2c
}

func (p *Profile) cellRest() int { return p.cellLen - 2 - p.cellPrefix() }

// wideResults and wideDiplomacy are the session's result slots past the
// first game's hundred and its matrix entries outside the first game's
// 50x50, which the first game's typed block does not hold.
func (p *Profile) wideResults() int { return p.session.resultCount - triggerResultCount }

func (p *Profile) wideDiplomacy() int {
	return scriptprofile.OuterCellCount(p.session.diplomacySide)
}

// profile is the file's profile; a File built by hand is the first game's.
func (f *File) profile() *Profile {
	if f == nil || f.Profile == nil {
		return FirstGame
	}
	return f.Profile
}

// PlayerFormation is the raw Player member that holds the formation block,
// false where no claim places one.
func (p *Profile) PlayerFormation() (string, bool) { return p.playerFormation, p.playerFormation != "" }

// DamageFifteens reports whether a Unit record's damage pair is the code of
// intmath.FromFifteens.
func (p *Profile) DamageFifteens() bool { return p != nil && p.damageFifteens }

// WordSelection reports whether the profile reads Objects/Selection through
// the word-array reader.
func (p *Profile) WordSelection() bool { return p != nil && p.wordSelection }

// WordSelection reports whether the file's document reads Objects/Selection
// through the word-array reader.
func (f *File) WordSelection() bool { return f != nil && f.profile().wordSelection }

// SecondGame reports that the file is a second-game `Bsg&` save.
func (f *File) SecondGame() bool { return f.profile() == SecondGame }

// EnvelopeGame is the game the file's envelope names; empty for Asg&.
func (f *File) EnvelopeGame() string { return f.profile().Game }

func secondProgrammes() map[string][]step {
	out := make(map[string][]step, len(programmes)+1)
	for class, prog := range programmes {
		out[class] = prog
	}
	token := make([]Member, len(tokenMembers))
	copy(token, tokenMembers)
	for i := range token {
		if token[i].Name == "T0C" {
			token[i].Kind = KindU16
		}
	}
	out["Token"] = []step{{op: stpRun, members: token}}
	effect := make([]Member, len(effectMembers))
	copy(effect, effectMembers)
	for i := range effect {
		if effect[i].Name == "E0C" {
			effect[i].Kind = KindU16
		}
	}
	out[savedclass.EffectName] = []step{{op: stpClass, class: "Token"}, {op: stpRun, members: effect}}
	out["Unit"] = unitProgramme(Member{Name: "URaw184", Kind: KindRaw, Len: 184})
	out["Humanoid"] = humanoidProgramme(false)
	out["Player"] = []step{
		{op: stpRun, members: playerMembers},
		{op: stpRun, members: []Member{{Name: KillGradeBlock, Kind: KindRaw, Len: 2560}}},
		{op: stpGroups, name: "Groups"},
		{op: stpRun, members: []Member{{Name: PlayerPreferenceName, Kind: KindRaw, Len: PlayerPreferenceLen}}},
	}
	out["Pointer"] = []step{
		{op: stpClass, class: "Building"},
		{op: stpRun, members: []Member{{Name: "P6C", Kind: KindU32}}},
	}
	out["Outpost"] = []step{{op: stpClass, class: "Building"}}
	out["Inn"] = []step{{op: stpClass, class: "Building"}}
	delete(out, "Tavern")
	delete(out, "Diary")
	return out
}

// profile answers the walk's profile; nil is the first game.
func (w *walker) profile() *Profile {
	if w.prof == nil {
		return FirstGame
	}
	return w.prof
}

// profile answers the profile of the walk that read the record.
func (r *Record) profile() *Profile {
	if r == nil || r.prof == nil {
		return FirstGame
	}
	return r.prof
}

// humanoidXP splits a Humanoid's experience block into the main skill and
// the six per-skill experiences; the first game's block has no main skill.
func humanoidXP(r *Record, block []byte) (main uint32, xp [CharacterSkillSlots]uint32) {
	for i := range xp {
		xp[i] = u32(block, 4*i)
	}
	if r.profile().mainSkill {
		main, xp[0] = xp[0], 0
	}
	return main, xp
}

// programmes answers the walk's programme table.
func (w *walker) programmes() map[string][]step {
	if w.prof == nil {
		return programmes
	}
	return w.prof.programmes
}

// groupProgramme answers the walk's inline Group programme.
func (w *walker) groupSteps() []step {
	if w.prof == nil {
		return groupProgramme
	}
	return w.prof.group
}

// bookIDCeiling is the highest spell ID a book of either game holds
// (R2-ENGINE-019, R2-SESSION-237); a first-game book holds 28 of them.
const bookIDCeiling = 29
