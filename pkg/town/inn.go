package town

import (
	"fmt"
	"slices"
)

// OfferRow is one tavern or inn option: kind, topic and NPC record, and the
// predicates that admit it; an empty predicate admits. Kind 3 is a talk
// that makes mission Topic available.
type OfferRow struct {
	Kind  int `json:"kind"`
	Topic int `json:"topic"`
	NPC   int `json:"npc"`
	// Town is the town the row is offered in; 0 offers it in every town.
	Town int `json:"town,omitempty"`
	// Stages are the stages the row is offered at; empty offers it at
	// every stage.
	Stages []int `json:"stages,omitempty"`
	// After, when positive, offers the row only at a stage above it.
	After int `json:"after,omitempty"`
	// Zero, Nonzero and One are bank slots that must hold zero, a value
	// other than zero, and one; Any are slots of which at least one must
	// hold a value other than zero.
	Zero    []int `json:"zero,omitempty"`
	Nonzero []int `json:"nonzero,omitempty"`
	One     []int `json:"one,omitempty"`
	Any     []int `json:"any,omitempty"`
	// Place names the building of a chapter town that hands the row's
	// mission out: empty for the tavern's or inn's talk, else PlaceShop or
	// PlaceSchool, whose rows name no NPC record.
	Place string `json:"place,omitempty"`
	// From, when positive and no stage is stated, offers the row at every
	// stage from it on, until the row's mission is won.
	From int `json:"from,omitempty"`
	// When are the row's conditions, which must all hold: the one list
	// every key of a condition reads into (Form names the key).
	When []OfferCondition `json:"when,omitempty"`
	// MissionKey is the mod mission row key the row named its mission by;
	// Topic holds that row's number.
	MissionKey string `json:"mission-key,omitempty"`
	// Talk, when set, is the dialogue of a mod's dialogue folder the talk
	// plays in place of the install's talk text.
	Talk TalkDialogue `json:"talk,omitzero"`
	// Accept and Reject are what a mod's own hire answers to Hire in the
	// second game: when he comes, and while he rests. His Talk is what he tells
	// of himself.
	Accept TalkDialogue `json:"accept,omitzero"`
	Reject TalkDialogue `json:"reject,omitzero"`
	// Lasts is the row's lifetime in main missions from its chapter: 0 the
	// original's (the talk stands in its chapter, a taken mission stays two
	// main missions), N both for N main missions, LastsUntilWon until the
	// row's mission is won.
	Lasts int `json:"lasts,omitempty"`
	// Once makes a talk row with nothing to give play its Talk once: the first
	// opening marks it heard and its building offers it no more.
	Once bool `json:"once,omitempty"`
	// Speaker, when set, is the mod speaker record that speaks for a talk
	// row's NPC record: its face on the pages of a Talk that name no speaker
	// and on the pages the install's text gives that record, and its figure
	// in the tavern's talk cell. NPC still names the row.
	Speaker int `json:"speaker,omitempty"`
	// Order places a talk row among the rows of its NPC record in one stage
	// (DIV-6355): the record sits once and offers the lowest order not yet
	// taken, won or heard. In a tavern it is part of the row's key. The
	// game's own rows are order 0; a negative order stands before them.
	Order int `json:"order,omitempty"`
	// Things makes a shop row a goods row: the items the shops always have
	// while the row stands. It hands out no mission and joins no catalog.
	Things []string `json:"things,omitempty"`
	// Hire and Terms make the row a hire's: the game's hire number and what
	// holds of him at every chapter or stage from From on, each value until a
	// row of a later From states it. Who says who a mod's own hire is. The row
	// joins no catalog.
	Hire  int       `json:"hire,omitempty"`
	Terms HireTerms `json:"terms,omitzero"`
	Who   HireWho   `json:"who,omitzero"`
}

// MaxOfferOrder bounds a row's order on both sides of 0.
const MaxOfferOrder = 64

// LastsUntilWon is the Lasts of a row that stands until its mission is won.
const LastsUntilWon = -1

// TalkDialogue names dialogue Name of mod Mod's dialogue folder.
type TalkDialogue struct {
	Mod  string `json:"mod,omitempty"`
	Name string `json:"name,omitempty"`
}

// NamedTalk is a dialogue of a row under the row's key for it.
type NamedTalk struct {
	Key string
	*TalkDialogue
}

// Talks are the dialogues r names.
func (r *OfferRow) Talks() []NamedTalk {
	return slices.DeleteFunc([]NamedTalk{{"talk", &r.Talk}, {"accept", &r.Accept}, {"reject", &r.Reject}},
		func(t NamedTalk) bool { return t.Name == "" })
}

// NamesTalk reports that r names a dialogue called name.
func (r OfferRow) NamesTalk(name string) bool {
	return slices.ContainsFunc(r.Talks(), func(t NamedTalk) bool { return t.Name == name })
}

// The hero words of a condition.
const (
	HeroWarrior = "warrior"
	HeroMage    = "mage"
	HeroMale    = "male"
	HeroFemale  = "female"
)

// HeroWords are the words a hero condition takes.
var HeroWords = []string{HeroWarrior, HeroMage, HeroMale, HeroFemale}

// The places a companion condition looks in.
const (
	CompanionInParty = "party"
	CompanionMet     = "met"
)

// OfferCondition is one condition of a row; exactly one of its kinds is
// set. Won names a mission that must be won; Global a mod global's
// comparison; Chapter compares the current main mission by Cmp, a script
// comparison code; Companion is a character key that must stand In the
// party or among the met characters; Hero a starting hero word.
type OfferCondition struct {
	Won       int         `json:"won,omitempty"`
	Global    OfferGlobal `json:"global,omitzero"`
	Chapter   int         `json:"chapter,omitempty"`
	Cmp       int32       `json:"cmp,omitempty"`
	Companion string      `json:"companion,omitempty"`
	In        string      `json:"in,omitempty"`
	Hero      string      `json:"hero,omitempty"`
	// Member is the registry key Companion names, set when the row is
	// layered.
	Member string `json:"member,omitempty"`
	// Form is the towns-file key the condition was stated by, FormWhen for
	// the when list; the test of the condition does not read it.
	Form string `json:"-"`
}

// The forms of a condition: the keys of a towns file that state one.
const (
	FormWhen   = ""
	FormWon    = "won"
	FormGlobal = "global"
	FormClass  = "class"
	FormSex    = "sex"
)

// Stated are the row's conditions of form, in row order.
func (r OfferRow) Stated(form string) []OfferCondition {
	var out []OfferCondition
	for _, c := range r.When {
		if c.Form == form {
			out = append(out, c)
		}
	}
	return out
}

// State replaces the row's conditions of form with list, each of form, after
// the conditions of the other forms.
func (r *OfferRow) State(form string, list ...OfferCondition) {
	when := slices.DeleteFunc(slices.Clone(r.When), func(c OfferCondition) bool { return c.Form == form })
	for _, c := range list {
		c.Form = form
		when = append(when, c)
	}
	if len(when) == 0 {
		when = nil
	}
	r.When = when
}

// Global is the row's condition of form FormGlobal on a mod global; unset
// when the row states none.
func (r OfferRow) Global() OfferGlobal {
	for _, c := range r.Stated(FormGlobal) {
		return c.Global
	}
	return OfferGlobal{}
}

// Globals are the row's conditions on a mod global, of every form, in row
// order; each keeps the form it was read from.
func (r OfferRow) Globals() []OfferCondition {
	var out []OfferCondition
	for _, c := range r.When {
		if c.Global.Set() {
			out = append(out, c)
		}
	}
	return out
}

// StandsAt reports whether the row stands at stage, by its stages, its
// floor and its lifetime; stride is the step between main missions. A row
// that stands from a stage on, or until won, stands at every later stage.
func (r OfferRow) StandsAt(stage, stride int) bool {
	lo, hi := r.span(stride)
	if len(r.Stages) > 1 || len(r.Stages) == 1 && r.Lasts == 0 {
		return slices.Contains(r.Stages, stage)
	}
	return lo == 0 && hi == 0 || stage >= lo && (hi == 0 || stage < hi)
}

// span is the stages the row stands in, from lo up to hi, hi 0 for no end;
// both 0 for a row that states no stage. Stride 0 leaves a lifetime open.
func (r OfferRow) span(stride int) (lo, hi int) {
	switch {
	case len(r.Stages) == 0:
		return r.From, 0
	case r.Lasts == LastsUntilWon || r.Lasts > 0 && stride == 0:
		return r.Stages[0], 0
	case r.Lasts > 0:
		return r.Stages[0], r.Stages[0] + r.Lasts*stride
	}
	return r.Stages[0], r.Stages[0] + 1
}

// Ended reports that the row's lifetime in main missions is over at stage.
func (r OfferRow) Ended(stage, stride int) bool {
	_, hi := r.span(stride)
	return r.Lasts > 0 && hi > 0 && stage >= hi
}

// UntilWon reports that the row stands until its own mission is won.
func (r OfferRow) UntilWon() bool {
	return r.Kind == OfferMission && (len(r.Stages) == 0 && r.From > 0 || r.Lasts == LastsUntilWon)
}

// OfferGlobal is a row's condition on a global of mod Mod (DIV-5765): the
// row is offered while global ID compares by Cmp, a script comparison code,
// with Value. ID 0 states no condition.
type OfferGlobal struct {
	Mod   string `json:"mod,omitempty"`
	ID    int32  `json:"id,omitempty"`
	Cmp   int32  `json:"cmp,omitempty"`
	Value int32  `json:"value,omitempty"`
}

// Set reports that g states a condition.
func (g OfferGlobal) Set() bool { return g.ID != 0 }

const (
	PlaceShop   = "shop"
	PlaceSchool = "school"
)

// HeroSlots are the bank slots that hold the starting hero's class and sex,
// nonzero for a mage and for a female hero.
type HeroSlots struct {
	Mage   int `json:"mage"`
	Female int `json:"female"`
}

// OfferTable names a catalog's row shape by its mod table: a tavern row is
// one chapter of a catalog town, its mission the topic; an inn row takes
// the whole shape.
type OfferTable string

const (
	TavernTable OfferTable = "tavern"
	InnTable    OfferTable = "inn"
	// ShopTable and SchoolTable are the mod tables of a tavern catalog's
	// rows that a shop and a school hand out.
	ShopTable   OfferTable = PlaceShop
	SchoolTable OfferTable = PlaceSchool
	// HireTable is the mod table of the hires.
	HireTable OfferTable = "hire"
)

// Catalog is the catalog offer table whose rows mod table t writes.
func (t OfferTable) Catalog() OfferTable {
	if t == ShopTable || t == SchoolTable {
		return TavernTable
	}
	return t
}

// Of is the mod table that writes row r of catalog table t.
func (t OfferTable) Of(r OfferRow) OfferTable {
	if t == TavernTable && r.Place != "" {
		return OfferTable(r.Place)
	}
	return t
}

// Place is the building a row of mod table t names; empty for a talk.
func (t OfferTable) Place() string {
	if t == ShopTable || t == SchoolTable {
		return string(t)
	}
	return ""
}

const (
	OfferTalk    = 0
	OfferMission = 3
)

// OfferKey names a row: town, chapter, NPC and order in a tavern, town,
// chapter and mission in a shop or school, topic and NPC in an inn, the hire
// number, as NPC, and the first stage, as Chapter, in a hire's row. Table is
// the mod table that writes the row.
type OfferKey struct {
	Table                            OfferTable
	Town, Chapter, Topic, NPC, Order int
}

func (t OfferTable) Key(r OfferRow) OfferKey {
	switch t = t.Catalog().Of(r); t {
	case TavernTable:
		return OfferKey{Table: t, Town: r.Town, Chapter: r.Chapter(), NPC: r.NPC, Order: r.Order}
	case ShopTable, SchoolTable:
		return OfferKey{Table: t, Town: r.Town, Chapter: r.Chapter(), Topic: r.Topic}
	case HireTable:
		return OfferKey{Table: t, Chapter: r.From, NPC: r.Hire}
	}
	return OfferKey{Table: t, Topic: r.Topic, NPC: r.NPC}
}

func (k OfferKey) String() string {
	switch k.Table {
	case TavernTable:
		if k.Order != 0 {
			return fmt.Sprintf("town %d chapter %d npc %d order %d", k.Town, k.Chapter, k.NPC, k.Order)
		}
		return fmt.Sprintf("town %d chapter %d npc %d", k.Town, k.Chapter, k.NPC)
	case ShopTable, SchoolTable:
		return fmt.Sprintf("town %d chapter %d mission %d", k.Town, k.Chapter, k.Topic)
	case HireTable:
		if k.Chapter != 0 {
			return fmt.Sprintf("hire %d from %d", k.NPC, k.Chapter)
		}
		return fmt.Sprintf("hire %d", k.NPC)
	}
	return fmt.Sprintf("topic %d npc %d", k.Topic, k.NPC)
}

// Chapter is the row's one stage, or its floor when it states no stage,
// else 0.
func (r OfferRow) Chapter() int {
	switch len(r.Stages) {
	case 0:
		return r.From
	case 1:
		return r.Stages[0]
	}
	return 0
}

// meets reports whether r and o, rows of one catalog, stand in a common stage.
// A row with a lifetime counts as standing from its stage on: the
// catalog does not know the step between main missions.
func (r OfferRow) meets(o OfferRow) bool {
	after := max(r.After, o.After)
	if len(r.Stages) < 2 {
		r, o = o, r
	}
	if len(r.Stages) > 1 {
		return slices.ContainsFunc(r.Stages, func(s int) bool { return s > after && o.StandsAt(s, 0) })
	}
	rlo, rhi := r.span(0)
	olo, ohi := o.span(0)
	lo := max(rlo, olo, after+1)
	return (rhi == 0 || lo < rhi) && (ohi == 0 || lo < ohi)
}

func MissionKind(mission int) int {
	if mission != 0 {
		return OfferMission
	}
	return OfferTalk
}

// ChapterOffer is the tavern row of npc in chapter of town id.
func ChapterOffer(id, chapter, npc, mission int) OfferRow {
	row := OfferRow{Kind: MissionKind(mission), Topic: mission, NPC: npc, Town: id}
	if chapter != 0 {
		row.Stages = []int{chapter}
	}
	return row
}

// HireOffer is the row of hire n that states nothing yet.
func HireOffer(n int) OfferRow { return OfferRow{Hire: n} }

func (r OfferRow) Equal(o OfferRow) bool {
	return r.Kind == o.Kind && r.Topic == o.Topic && r.NPC == o.NPC && r.Town == o.Town && r.After == o.After &&
		slices.Equal(r.Stages, o.Stages) && slices.Equal(r.Zero, o.Zero) && slices.Equal(r.Nonzero, o.Nonzero) &&
		slices.Equal(r.One, o.One) && slices.Equal(r.Any, o.Any) &&
		r.Place == o.Place && r.From == o.From && slices.Equal(r.When, o.When) && r.MissionKey == o.MissionKey && r.Talk == o.Talk && r.Accept == o.Accept && r.Reject == o.Reject && r.Lasts == o.Lasts &&
		r.Once == o.Once && r.Speaker == o.Speaker && r.Order == o.Order && slices.Equal(r.Things, o.Things) && r.Hire == o.Hire && r.Terms == o.Terms && r.Who.Equal(o.Who)
}

func (r OfferRow) Gates() [][]int { return [][]int{r.Zero, r.Nonzero, r.One, r.Any} }

// OfferError is a refusal of row Row.
type OfferError struct {
	Row OfferKey
	Err error
}

func (e *OfferError) Error() string { return e.Err.Error() }
func (e *OfferError) Unwrap() error { return e.Err }

func OfferErrorf(key OfferKey, format string, args ...any) error {
	return &OfferError{Row: key, Err: fmt.Errorf(format, args...)}
}

// validateOffers checks each row's bounds and key against its table; a
// chapter seats an NPC record in one town, its rows there told apart by
// their order. A refusal is an OfferError.
func (c *Catalog) validateOffers(towns map[int]bool) error {
	t := c.OfferTable
	switch {
	case t == "" && c.Offers == nil:
		return nil
	case t != TavernTable && t != InnTable:
		return fmt.Errorf("town catalog %s: offer table %q is neither %q nor %q", c.Catalog, t, TavernTable, InnTable)
	}
	tavern := t == TavernTable
	minNPC, topic := 1, "topic"
	if tavern {
		minNPC, topic = 0, "mission"
	}
	seen := map[OfferKey]bool{}
	speaks := map[int][]OfferRow{}
	hands := map[string][]OfferRow{}
	for _, r := range c.Offers {
		k := t.Key(r)
		talk := r.Place == ""
		bad := func(format string, args ...any) error {
			return OfferErrorf(k, "town catalog %s: %s row %v: "+format, append([]any{c.Catalog, k.Table, k}, args...)...)
		}
		switch {
		case (tavern || r.Town != 0) && !towns[r.Town]:
			return bad("town %d is not a town of the catalog", r.Town)
		case !tavern && r.Place != "":
			return bad("an inn row states no building")
		case !talk && r.Place != PlaceShop && r.Place != PlaceSchool:
			return bad("place %q is neither %q nor %q", r.Place, PlaceShop, PlaceSchool)
		case tavern && len(r.Stages) == 0 && r.From == 0:
			return bad("%d chapters are stated; a tavern row stands in one", len(r.Stages))
		case tavern && len(r.Stages) > 1:
			return bad("%d chapters are stated; a tavern row stands in one", len(r.Stages))
		case r.From < 0:
			return bad("from %d is negative", r.From)
		case len(r.Stages) != 0 && r.From != 0:
			return bad("chapter %d and from %d are both stated; a row stands in one chapter or from one on", r.Stages[0], r.From)
		case tavern && r.Chapter() <= 0:
			return bad("chapter %d is not positive", r.Chapter())
		case !talk && r.NPC != 0:
			return bad("npc %d is stated; a %s row names no NPC record", r.NPC, k.Table)
		case !talk && r.Topic <= 0:
			return bad("mission %d is not positive; a %s row hands out a mission", r.Topic, k.Table)
		case r.NPC < minNPC || r.NPC > maxTavernValue:
			return bad("npc %d is outside the range %d to %d", r.NPC, minNPC, maxTavernValue)
		case r.Topic < 0 || r.Topic > maxTavernValue:
			return bad("%s %d is outside the range 0 to %d", topic, r.Topic, maxTavernValue)
		case r.Kind != OfferTalk && r.Kind != OfferMission:
			return bad("kind %d is neither a talk (%d) nor a mission talk (%d)", r.Kind, OfferTalk, OfferMission)
		case tavern && r.Kind != MissionKind(r.Topic):
			return bad("kind %d does not follow mission %d; a tavern row is a mission talk exactly when it gives a mission", r.Kind, r.Topic)
		case tavern && (r.After != 0 || slices.ContainsFunc(r.Gates(), func(l []int) bool { return len(l) > 0 })):
			return bad("a tavern row states no stage floor or bank gate")
		case r.After < 0:
			return bad("after %d is negative", r.After)
		case !tavern && c.HeroSlots == nil && slices.ContainsFunc(r.When, func(h OfferCondition) bool { return h.Hero != "" }):
			return bad("a hero condition is stated, but the catalog names no hero-slots")
		case (!tavern || !talk) && seen[k]:
			return bad("the row is named twice")
		}
		won := r.Stated(FormWon)
		for i, w := range won {
			if slices.ContainsFunc(won[:i], func(o OfferCondition) bool { return o.Won == w.Won }) {
				return bad("won names mission %d twice", w.Won)
			}
		}
		switch {
		case r.Lasts < LastsUntilWon:
			return bad("lasts %d is negative", r.Lasts)
		case r.Lasts != 0 && len(r.Stages) != 1 && !tavern:
			return bad("lasts is stated on a row that does not name one stage; write one number in stages, and the row lasts from it")
		case r.Lasts != 0 && len(r.Stages) != 1:
			return bad("lasts is stated on a row without one chapter; a tavern row with a chapter lasts from it")
		case r.Talk != (TalkDialogue{}) && (!talk || r.Talk.Name == ""):
			return bad("talk %q is stated on a row that is not a talk", r.Talk.Name)
		case r.Once && r.Kind == OfferMission:
			return bad("once is stated on a row that gives mission %d; a once row is a talk with nothing to give", r.Topic)
		case r.Once && r.Talk.Name == "":
			return bad("once is stated on a row without a talk; a once row plays its talk once")
		case r.Speaker != 0 && !talk:
			return bad("speaker %d is stated on a row that is not a talk", r.Speaker)
		}
		for _, c := range r.When {
			names := "when names won mission"
			if c.Form != FormWhen {
				names = c.Form + " names mission"
			}
			switch {
			case c.Won < 0 || c.Won > maxTavernValue:
				return bad("%s %d, outside the range 1 to %d", names, c.Won, maxTavernValue)
			case c.Won != 0 && r.Kind == OfferMission && c.Won == r.Topic:
				return bad("%s %d, the mission the row itself gives", names, c.Won)
			case c.Chapter < 0 || c.Chapter > maxTavernValue:
				return bad("when names chapter %d, outside the range 1 to %d", c.Chapter, maxTavernValue)
			case c.Hero != "" && !slices.Contains(HeroWords, c.Hero):
				return bad("when names hero %q; a hero is one of %v", c.Hero, HeroWords)
			case c.Companion != "" && c.In != CompanionInParty && c.In != CompanionMet:
				return bad("when names companion %q in %q; in is %q or %q", c.Companion, c.In, CompanionInParty, CompanionMet)
			}
		}
		for _, s := range r.Stages {
			if s <= 0 {
				return bad("stage %d is not positive", s)
			}
		}
		for _, slots := range r.Gates() {
			for _, s := range slots {
				if s < 0 {
					return bad("bank slot %d is negative", s)
				}
			}
		}
		switch {
		case r.Order < -MaxOfferOrder || r.Order > MaxOfferOrder:
			return bad("order %d is outside the range %d to %d", r.Order, -MaxOfferOrder, MaxOfferOrder)
		case r.Order != 0 && !talk:
			return bad("order %d is stated on a row that is not a talk", r.Order)
		}
		if talk {
			for _, prior := range speaks[r.NPC] {
				if !r.meets(prior) {
					continue
				}
				if !tavern && r.Order != 0 && prior.Order == r.Order && (r.Town == 0 || prior.Town == 0 || prior.Town == r.Town) {
					return bad("order %d is taken by the row %v; the jobs of npc %d in one inn and stage take turns, each with its own order",
						r.Order, t.Key(prior), r.NPC)
				}
				if tavern && (prior.Town != r.Town || prior.Order == r.Order) {
					return bad("npc %d already speaks in chapter %d, in the row %v; an NPC record speaks in one town in a chapter, each further row with its own order",
						r.NPC, max(r.Chapter(), prior.Chapter()), t.Key(prior))
				}
			}
			speaks[r.NPC] = append(speaks[r.NPC], r)
		}
		if tavern && !talk {
			for _, prior := range hands[r.Place] {
				if prior.Town == r.Town && prior.Topic == r.Topic && r.meets(prior) {
					return bad("the %s of town %d already hands out mission %d in chapter %d, in the row %v; a place hands out a mission once in a chapter",
						k.Table, r.Town, r.Topic, max(r.Chapter(), prior.Chapter()), t.Key(prior))
				}
			}
			hands[r.Place] = append(hands[r.Place], r)
		}
		seen[k] = true
	}
	return nil
}

// MercenaryRule is a tavern's mercenary stock walk and squad price rule as
// data. The roster walks the stock units of types 1 to StockTypes; with no
// unit ids from a LOAD, type t's unit id is StockIDPhase + t - 1. A squad's
// unit price factor at mission m is PriceLadder[(m-PriceFrom)/PriceStep],
// 0 below PriceFrom and past the ladder; its level is the Level of the last
// of Levels whose From m reaches, 1 below them all.
type MercenaryRule struct {
	StockTypes   int              `json:"stock-types"`
	StockIDPhase int              `json:"stock-id-phase"`
	PriceFrom    int              `json:"price-from"`
	PriceStep    int              `json:"price-step"`
	PriceLadder  []int            `json:"price-ladder"`
	Levels       []MercenaryLevel `json:"levels"`
}

// MercenaryLevel is the squad level from mission From.
type MercenaryLevel struct {
	From  int `json:"from"`
	Level int `json:"level"`
}

// validate checks the rule's own bounds: positive stock types, price step
// and levels, no negative phase, start or factor, and levels in rising
// order of From. A nil rule states none.
func (r *MercenaryRule) validate(catalog string) error {
	if r == nil {
		return nil
	}
	bad := func(format string, args ...any) error {
		return fmt.Errorf("town catalog %s: mercenaries: "+format, append([]any{catalog}, args...)...)
	}
	switch {
	case r.StockTypes <= 0:
		return bad("stock-types %d is not positive", r.StockTypes)
	case r.StockIDPhase < 0 || r.PriceFrom < 0:
		return bad("stock-id-phase %d or price-from %d is negative", r.StockIDPhase, r.PriceFrom)
	case r.PriceStep <= 0:
		return bad("price-step %d is not positive", r.PriceStep)
	}
	for _, f := range r.PriceLadder {
		if f < 0 {
			return bad("price factor %d is negative", f)
		}
	}
	for i, l := range r.Levels {
		if l.Level <= 0 || i > 0 && l.From <= r.Levels[i-1].From {
			return bad("level %+v is not positive or does not rise above the one before", l)
		}
	}
	return nil
}

// UnitPrice is the squad unit price factor at mission.
func (r *MercenaryRule) UnitPrice(mission int) int {
	if r == nil || mission < r.PriceFrom {
		return 0
	}
	if i := (mission - r.PriceFrom) / r.PriceStep; i < len(r.PriceLadder) {
		return r.PriceLadder[i]
	}
	return 0
}

// Level is the squad level at mission.
func (r *MercenaryRule) Level(mission int) int {
	level := 1
	if r != nil {
		for _, l := range r.Levels {
			if mission >= l.From {
				level = l.Level
			}
		}
	}
	return level
}
