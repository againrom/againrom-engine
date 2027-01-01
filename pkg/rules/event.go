package rules

import "math"

type EventKind uint8

const (
	Training EventKind = iota
	Casting
	Weapon
	Experience
	AttackStarted
	AttackFinished
	Kill
	WalkCasting
	ClearingPath
	Damage
	SpellHit
	BeforeDamage
	MissionStarted
	MissionWon
	Pressing
	MissionSecond
	ItemUsed
	GearChanged
	// BetweenMissions is told by the campaign after a won mission, in no World.
	BetweenMissions
	eventCount
)

type Unit struct {
	ID              uint32
	HP, MaxHP, Mana int32
}

type LiveField struct {
	Mod, Key, Label         string
	Hero, RuleOnly, Boolean bool
	State, Mission          bool
	Choices, ChoiceLabels   []string
	Min, Max, Default       int32
	// Global is the number of the mod's global variable the field stands for,
	// 0 for none: its value is the global's and no live setting holds it.
	Global int32
}

func (r Rules) WithLiveFields(fields []LiveField, digest string) Rules {
	r.live, r.liveDigest = fields, digest
	return r
}

func (r Rules) LiveFields() []LiveField { return r.live }

type Change struct {
	Field int32
	Value int32
	Set   bool
	// Next is the change of a mod asked before that gave no answer.
	Next *Change
}

// HandSet is one of a hero's two hand sets as the weapon decision reads it:
// the item codes, 0 for an empty hand.
type HandSet struct {
	Weapon, Shield       uint16
	Ready, Worn, Allowed bool
	Reach                int32
}

type CastSpell struct {
	ID      uint16
	Cost    int32
	School  uint8
	Level   int32
	Attack  bool
	Targets []Unit
	// Word is the spell's name in the mod files, Range its reach in cells.
	Word  string
	Range int32
}

// CastAttack is one offer of an attack and what it would do: a listed pair,
// aimed at the unit or led to the cell (X, Y) ahead of it.
type CastAttack struct {
	Spell           uint16
	Target          uint32
	Lead, Overlap   bool
	Cost, Level, HP int32
	Damage          int64
	Friends, X, Y   int32
}

func CastAnswer(spell uint16, target uint32) int64 {
	return int64(spell)<<32 | int64(target)
}

const castLed int64 = 1 << 48

// LeadAnswer is CastAnswer of the pair's led offer.
func LeadAnswer(spell uint16, target uint32) int64 { return CastAnswer(spell, target) | castLed }

// SplitCast reads either answer.
func SplitCast(answer int64) (spell uint16, target uint32, led bool) {
	return uint16(answer >> 32), uint32(answer), answer&castLed != 0
}

func (e Event) CastChoice(answer int64) (uint16, uint32, bool) {
	for _, s := range e.Spells {
		for _, t := range s.Targets {
			if CastAnswer(s.ID, t.ID) == answer {
				return s.ID, t.ID, true
			}
		}
	}
	return 0, 0, false
}

type RisingText struct {
	Words       string
	RGB         uint32
	Drift, Rise int
	AutoSide    bool
}

type UnitText struct {
	Target uint32
	Text   RisingText
}

type Recipient struct {
	ID    uint32
	Party bool
}

type Gain struct {
	Unit   Unit
	Amount int64
	Skill  int32
}

// ScriptSecond is the number of ticks per second in a script.
const ScriptSecond = 16

type LiveStore interface {
	Live(id uint32, field int32) (int32, bool)
	WriteLive(id uint32, field, value int32) bool
}

// Act is what a script changes in a town or in a running mission.
// A refused call changes nothing. Orders wait until the end of the step.
type Act interface {
	// Units is a picture of the units after the calls so far.
	Units() UnitSource
	Spend(int) (int64, bool)
	Modify(unit Target, field Field, amount int64) (int64, bool)
	EnchantItem(unit Target, ref ItemRef, seen UnitSource) bool
	// GiveItem puts count things into the unit's pack, and TakeItem destroys
	// count things of the pack: all of them, or false and none. What the unit
	// wears is not in his pack. An error is a name nothing has.
	GiveItem(unit Target, name string, count uint32) (bool, error)
	TakeItem(unit Target, name string, count uint32) (bool, error)
	// SpawnUnit puts a unit on the cell. It returns the unit's id, or the plain
	// word of the refusal; an error is a name nothing has.
	SpawnUnit(name UnitName, x, y int32, owner UnitOwnerChoice) (id uint32, refused string, err error)
	// RemoveUnit takes a unit off the map without a death. It returns the plain
	// word of the refusal, empty for none.
	RemoveUnit(unit Target) (refused string, err error)
	// DealDamage takes health from a unit, which may die of it. It returns the
	// health taken, or the plain word of the refusal.
	DealDamage(unit Target, h Harm) (taken int64, refused string, err error)
	// CastSpell casts a spell without mana, book and turn. It returns the plain
	// word of the refusal, empty for none; an error is a spell no script casts.
	CastSpell(c SpellCast) (refused string, err error)
	// OrderUnit acts at the end of the step or refuses with unit, owner, mission, target or cell.
	OrderUnit(unit Target, o UnitOrder) (refused string, err error)
	// SetRelation changes how player from treats player to. It returns the plain
	// word of the refusal, empty for none.
	SetRelation(from, to int64, relation Relation) (refused string, err error)
	GiveExperience(to Target, amount int64, slot int32) ([]Gain, error)
}

type Target struct {
	Recipient
	Member string
}

// SpellPlace is a unit or a cell.
type SpellPlace struct {
	Unit   Target
	OnUnit bool
	X, Y   int32
}

// UnitOrder names a map order for one computer-controlled unit.
type UnitOrder struct {
	Word  string
	At    SpellPlace
	Aimed bool // False means the order has no target.
}

var orderTargets = [...]struct {
	word       string
	unit, cell bool
}{
	{"none", false, false},
	{"guard", false, false},
	{"stand", false, false},
	{"roam", false, false},
	{"move", true, true},
	{"attack_move", true, true},
	{"patrol", true, true},
	{"attack", true, false},
	{"defend", true, false},
	{"follow", true, false},
}

// OrderTarget reports the targets an order takes. A known order with
// neither target takes no aim.
func OrderTarget(word string) (unit, cell, ok bool) {
	for _, row := range orderTargets {
		if row.word == word {
			return row.unit, row.cell, true
		}
	}
	return false, false, false
}

func OrderWords() []string {
	words := make([]string, len(orderTargets))
	for i, row := range orderTargets {
		words[i] = row.word
	}
	return words
}

// SpellCast is a spell of a script, which flies from From to At. Power 0 is the
// one the map's own script takes when it names none.
type SpellCast struct {
	Spell    string
	From, At SpellPlace
	Power    int32
}

// Harm is the harm of a script. Armour stops none of it.
type Harm struct {
	Amount int64
	// By is whose harm it is when Sourced.
	By      Target
	Sourced bool
	// Kind is the skill whose protection counts, the zero Field for none.
	Kind Field
}

type Field struct {
	Kind string
	Slot int
	Mage bool
}

// Pool reports health and mana, which stop at their maximum.
func (f Field) Pool() bool { return f.Kind == "hp" || f.Kind == "mana" }

// PoolGain is how much of amount a pool of value takes up to high.
func PoolGain(value, high, amount int64) int64 {
	if amount <= 0 {
		return amount
	}
	return min(amount, max(high-value, 0))
}

type Event struct {
	Store LiveStore
	// Press is set for Pressing alone.
	Press *Press
	// Act is nil outside a step.
	Act   Act
	Cause string
	// Spell and Effect name the spell and the effect it left on Enemy.
	// Healed is the health the spell or the spent item gave.
	Spell, Effect                  string
	Healed                         int64
	Item                           string
	PutOn, TakenOff                []string
	Skill                          int32
	Worth, Value, Damage, HitWorth int64
	// Rolled is the harm of BeforeDamage before armour and every resistance.
	Rolled                    int64
	NoHero, NoEnemy           bool
	Hit, Felled, SkillAtLimit bool
	Party                     []Unit
	// Side makes the party and the skill when asked, where Party and Skill are
	// not filled.
	Side    func() (party []Unit, skill int32)
	Give    func(Recipient, int64, int32) []Gain
	Current func() []Gain
	Texts   *[]UnitText
	// Passed is how many lines of Texts stand from mods that gave no answer:
	// they are shown even when the answer is refused.
	Passed *int
	Read   func(field int32) int32
	Change *Change
	// By is the place in Decision.Mod, from 1, of the mod whose answer stands.
	By   *int
	Tick uint64
	// Chance answers true in percent of 100 calls. A percent past 0..100 is not
	// ok and takes no number. It is nil outside a step.
	Chance func(percent int32) (hit, ok bool)
	// Units answers for the units as they are now; nil in an event told
	// outside a World.
	Units UnitSource
	// Mission is the number of the mission, 0 in a network game.
	Mission int32
	// Next, of BetweenMissions, is the mission that opens without a town, 0 for
	// none.
	Next                int32
	Hero, Enemy, Fallen Unit
	Ally                bool
	Miss                bool
	Amount              int64
	Spells              []CastSpell
	// Distance is the gap to Enemy in cells, touching 1; Casting says a visible
	// enemy winds up a spell.
	Distance    int32
	Casting     bool
	Sets        [2]HandSet
	Held        HandSet
	WeaponPhase string
	// ByHand: the player himself changed the hero's hands in this fight.
	ByHand bool
	// Attacks makes the attack offers when asked, false past the visit limit.
	Attacks  func() ([]CastAttack, bool)
	HealCost int32
}

type Decision struct {
	// Mod lists the active mod IDs in their order.
	Mod    string
	Digest string
	Calls  uint16
	Decide func(event Event, overLimit bool) int64
	Trace  func(event Event, answer int64, gain int32)
	Reject func(event Event, reason string)
	// Knows, of Pressing, reports that the mods hold the page and the function
	// of an order.
	Knows func(PressOrder) bool
}

func (r Rules) WithDecision(kind EventKind, d Decision) Rules {
	r.events[kind] = d
	return r
}

func (r *Rules) Listens(kind EventKind) bool { return r.events[kind].Decide != nil }

// Listening reports that some event of a World or press of a page has a
// function: each may put a unit on the map. Between missions there is no map.
func (r *Rules) Listening() bool {
	for i := range r.events {
		if EventKind(i) != BetweenMissions && r.events[i].Decide != nil {
			return true
		}
	}
	return false
}

func (r Rules) Decision(kind EventKind) Decision { return r.events[kind] }

// Missed answers BeforeDamage with a miss, HarmAnswer with a harm held to
// 0..2147483647; 0 lets the harm stand.
const Missed int64 = -1

func HarmAnswer(n int64) int64 { return min(max(n, 0), math.MaxInt32) + 1 }

// HarmLeft is what answer leaves of harm.
func HarmLeft(answer, harm int64) (left int64, missed bool) {
	switch {
	case answer < 0:
		return 0, true
	case answer > 0:
		return answer - 1, false
	}
	return harm, false
}

type Calls [eventCount]uint16

func (c *Calls) Ask(kind EventKind, d Decision, event Event) int64 {
	if d.Decide == nil {
		return 0
	}
	if c[kind] >= d.Calls {
		d.Decide(event, true)
		return 0
	}
	c[kind]++
	return d.Decide(event, false)
}
