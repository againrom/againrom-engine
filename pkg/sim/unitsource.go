package sim

import (
	"encoding/binary"
	"math"
	"slices"

	"againrom/pkg/rules"
)

type unitName = rules.UnitName

const unitHired = rules.UnitHired

// ScriptWords are the words the mod files have for the units and the items of
// a World, the same in every language. The loader makes them from its tables.
type ScriptWords interface {
	rules.ItemCatalogue
	Enchant(ItemInstance, rules.Enchantment) (ItemInstance, []rules.EnchantChoice)
	ItemDetails(*ItemInstance, *rules.ItemFacts)
	// Family is the kind, type and tier of the creature of a Units row, or of
	// the person of a Humans row; 0 is no row.
	Family(row int, person bool) (kind, typ string, tier int32)
	ItemWord(item *ItemInstance) string
	ItemKind(item *ItemInstance) (kind string, twoHanded bool)
	// Named is the item word names, and false for a word that names none.
	Named(word string) (ItemInstance, bool)
	// Same reports that the word of named is the word of item.
	Same(item, named *ItemInstance) bool
	// Creature is the unit name names, as the mission's difficulty makes it.
	Creature(name unitName) (SpellCreature, error)
	// StructureSight is how far a building of kind sees, in cells.
	StructureSight(kind uint16) uint8
}

// scriptInputs is what the scripts of a World read beside its state. The words
// and the mission are installed; the pictures stand while a function runs.
type scriptInputs struct {
	words    ScriptWords
	mission  int32
	campaign campaignGlobals
	pictures unitPictures
	inStep   bool
	// acted tells that the last function asked has changed a unit.
	acted bool
	// listens tells in a step that some event has a function; spawned counts the
	// units scripts made in it, cast the spells, and felled the calls that left
	// a unit without health.
	listens bool
	spawned int
	cast    int
	felled  int
	// quiet tells that a spell of a script lands or acts now.
	quiet bool
	// leaving lists the units scripts took off the map in the running step.
	leaving []EntityID
	// Orders run in call order after all units have acted.
	orders []pendingUnitOrder
	// chances counts the calls of chance in the step that began at began. Both
	// stand only inside a step.
	chances uint32
	began   uint64
	// entered lists the players who took a seat since the last step.
	entered []uint32
	// facts stands only inside a step.
	facts stepFacts
}

var nothingWorn [EquipSlots]ItemInstance

type unitPictures interface{ keep(w *World, i int) }

// SetScriptWords installs the words scripts read.
func (w *World) SetScriptWords(words ScriptWords) { w.scripted.words = words }

// SetScriptMission installs the number of the mission scripts read.
func (w *World) SetScriptMission(n int32) { w.scripted.mission = n }

// scriptMission is the mission number a script reads: a network game has none.
func (w *World) scriptMission() int32 {
	if w.networkSession {
		return 0
	}
	return w.scripted.mission
}

// unitView is one unit with what it wears, carries and stands under.
type unitView struct {
	e       *Entity
	worn    *[EquipSlots]ItemInstance
	places  []Position
	pack    []ItemStack
	effects []ActiveEffect
}

func (w *World) viewOf(i int) unitView {
	v := unitView{e: &w.entities[i], worn: &nothingWorn, places: w.positions[w.entities[i].ID], effects: w.attached}
	if i < len(w.equipment) {
		v.worn = &w.equipment[i]
	}
	if i < len(w.carried) {
		v.pack = w.carried[i]
	}
	return v
}

func (v unitView) clone() unitView {
	e, worn := *v.e, cloneEquipment(*v.worn)
	out := unitView{e: &e, worn: &worn, places: ClonePositions(v.places), pack: cloneStacks(v.pack)}
	for _, r := range v.effects {
		if r.Target == e.ID {
			out.effects = append(out.effects, r)
		}
	}
	return out
}

// ScriptUnits is the UnitSource of w: the units as they are now, or the
// picture of one run, which holds the old view of each unit changed since it
// was opened. outer is the picture of the function this run stands inside.
type ScriptUnits struct {
	w       *World
	picture bool
	outer   *ScriptUnits
	old     []unitView
	live    []LiveSetting
	globals []ScriptGlobal
	start   func(EntityID) *ItemInstance
	// viewer is the player a window or a press answers, zero in an event.
	viewer uint32
	cells  *cellPicture
	places *unitPlaces
	// player is who pressed a button of a page, zero outside a press: his
	// hired people show him what his heroes do.
	player uint32
}

func (u *ScriptUnits) pressed(e *Entity) bool {
	return u.player != 0 && e.Owner == u.player && InPersistBand(e.TypeID)
}

// NewScriptUnits is w as a window reads it, always as it is now. start is
// Holdings.Start of a hero.
func NewScriptUnits(w *World, start func(EntityID) *ItemInstance) *ScriptUnits {
	return &ScriptUnits{w: w, start: start}
}

// Mission is the number of the mission scripts read.
func (u *ScriptUnits) Mission() int32 { return u.w.scriptMission() }

func (u *ScriptUnits) Open() rules.UnitSource {
	outer, _ := u.w.scripted.pictures.(*ScriptUnits)
	p := &ScriptUnits{w: u.w, picture: true, live: u.w.liveSettings, globals: u.w.globals, outer: outer, start: u.start, viewer: u.viewer, player: u.player}
	u.w.scripted.pictures = p
	return p
}

func (u *ScriptUnits) Close() {
	if !u.picture {
		return
	}
	u.w.scripted.pictures = nil
	if u.outer != nil {
		u.w.scripted.pictures = u.outer
	}
}

// keepUnitView is the note every writer makes before it changes unit i while a
// script function runs: the open pictures keep the unit as it is.
func (w *World) keepUnitView(i int) {
	if w.scripted.pictures != nil {
		w.scripted.pictures.keep(w, i)
	}
}

func (u *ScriptUnits) keep(w *World, i int) {
	var kept unitView
	for p := u; p != nil; p = p.outer {
		if p.kept(w.entities[i].ID) != nil {
			continue
		}
		if kept.e == nil {
			kept = w.viewOf(i).clone()
		}
		p.old = append(p.old, kept)
	}
}

func (u *ScriptUnits) kept(id EntityID) *unitView {
	for i := range u.old {
		if u.old[i].e.ID == id {
			return &u.old[i]
		}
	}
	return nil
}

func (u *ScriptUnits) view(id uint32) (unitView, bool) {
	if v := u.kept(EntityID(id)); v != nil {
		return *v, true
	}
	i := indexOfEntity(u.w.entities, EntityID(id))
	if i < 0 {
		return unitView{}, false
	}
	return u.w.viewOf(i), true
}

func (u *ScriptUnits) Unit(id uint32) (rules.Unit, bool) {
	v, ok := u.view(id)
	if !ok {
		return rules.Unit{}, false
	}
	return ruleUnit(v.e), true
}

// permanentHero reports a permanent hero of a human player, fallen or not.
func (w *World) permanentHero(e *Entity) bool {
	return w.HumanOwner(e.Owner) && w.IsMainHero(e.ID)
}

// hero is the view of a permanent hero; other units show neither their things
// nor their skills.
func (u *ScriptUnits) hero(id uint32) (unitView, bool) {
	v, ok := u.view(id)
	return v, ok && u.w.permanentHero(v.e)
}

func (u *ScriptUnits) Number(id uint32, field rules.UnitField) int64 {
	v, ok := u.view(id)
	if !ok {
		return 0
	}
	e := v.e
	flag := func(b bool) int64 {
		if b {
			return 1
		}
		return 0
	}
	switch field {
	case rules.UnitMaxMana:
		return int64(e.MaxMana)
	case rules.UnitTier:
		_, _, tier := u.family(e)
		return int64(tier)
	case rules.UnitOwner:
		return int64(e.Owner)
	case unitHired:
		return flag(u.w.HumanOwner(e.Owner) && !u.w.permanentHero(e) && e.summonKey == 0)
	case rules.UnitSummoned:
		return flag(e.summonKey != 0)
	case rules.UnitFlying:
		return flag(e.Domain == DomainAir)
	case rules.UnitX:
		return int64(e.X)
	case rules.UnitY:
		return int64(e.Y)
	case rules.UnitDefence:
		return int64(e.Defence)
	case rules.UnitArmor:
		return int64(e.Absorption)
	case rules.UnitSpeed:
		return int64(e.SpeedWord())
	case rules.UnitSight:
		return int64(e.ScanRange)
	case rules.UnitMage:
		return flag((u.w.permanentHero(e) || u.pressed(e)) && skillMage(*e))
	case rules.UnitExperience:
		if u.w.permanentHero(e) {
			return int64(e.SkillExperienceTotal())
		}
	}
	return 0
}

func (u *ScriptUnits) family(e *Entity) (kind, typ string, tier int32) {
	if u.w.scripted.words == nil {
		return "", "", 0
	}
	class := e.SourceBinding.ActorClass()
	person := e.Humanoid || class == 2 || class == 3
	row := 0
	if person {
		row = u.w.personRow(e)
	} else {
		row = u.w.UnitsRow(*e)
	}
	return u.w.scripted.words.Family(row, person)
}

func (u *ScriptUnits) Family(id uint32) (kind, typ string) {
	if v, ok := u.view(id); ok {
		kind, typ, _ = u.family(v.e)
	}
	return kind, typ
}

func (u *ScriptUnits) Ratings(id uint32) (out rules.Ratings) {
	v, ok := u.hero(id)
	if !ok && (v.e == nil || !u.pressed(v.e)) {
		return out
	}
	return u.ratings(v, skillMage(*v.e), nil)
}

// MemberStats keeps the native member's entry values and the bonuses on the character sheet.
type MemberStats struct {
	Mage, Female bool
	Own          [4]int32
	Bonus        [skillSlots]int32
}

func (u *ScriptUnits) MemberRatings(id uint32, m MemberStats) rules.Ratings {
	v, ok := u.view(id)
	if !ok {
		return rules.Ratings{}
	}
	return u.ratings(v, m.Mage, &m)
}

func (u *ScriptUnits) ratings(v unitView, mage bool, member *MemberStats) rules.Ratings {
	e, src := v.e, v.e.SourceNow()
	var levels, bonus [skillSlots]int32
	values, limits := [4]int32{}, u.w.rules.StatCapBase(mage, rules.FemaleHeroTypeID(int32(src.TypeID)))
	if member != nil && src.Class != 2 {
		limits = u.w.rules.StatCapBase(mage, member.Female)
		bonus = member.Bonus
	}
	for slot := int32(1); slot < skillSlots; slot++ {
		if src.Class == 2 {
			levels[slot] = int32(int16(binary.LittleEndian.Uint16(src.Base[2+2*slot:])))
		} else if member == nil {
			bonus[slot] = skillBonusOf(v.worn, v.places, !mage, slot)
		}
	}
	if src.Class != 2 {
		levels = e.TrainedSkills(bonus)
	}
	for i := range values {
		if src.Class == 2 {
			values[i] = src.Number(NumberBody + SourceNumber(i))
			limits[i] += src.Number(NumberModBody + SourceNumber(i))
			continue
		}
		values[i] = e.statValue(i)
		if i == 0 && !e.NativeBasis.BodyKnown {
			values[i] = 0
			if member != nil {
				values[i] = member.Own[i]
			}
			continue
		}
		// The limit stands above the own value by the room that is left, so
		// the own value holds what was gained or lost since the entry.
		var own int32
		if member != nil {
			own = member.Own[i] + e.PotionStats[i]
		} else {
			own = v.ownStat(i, limits[i], !mage)
		}
		limits[i] += values[i] - own
	}
	return u.w.rules.HeroRatings(mage, values, limits, levels)
}

// ownStat recovers the member's own value now. Both ends of the room range lose information.
func (v unitView) ownStat(slot int, limit int32, fighter bool) int32 {
	if room := v.e.PotionHeadroom[slot]; room > 0 && room < rules.StatCeiling {
		return limit - room
	}
	own := v.e.statValue(slot)
	// The signed modifier includes charged and running effects, but skips single-use terms.
	basis := &v.e.NativeBasis
	known := basis.ModifierByteKnown(slot)
	if known {
		own -= int32(int8(basis.Modifier[slot]))
	} else {
		for _, a := range v.effects {
			if a.Target == v.e.ID && a.Mode&EffectContinuous == 0 {
				if i, ok := effectStatSlot(a.Kind); ok && i == slot {
					own -= a.Magnitude
				}
			}
		}
	}
	for _, item := range Worn(v.worn, v.places...) {
		for _, effect := range item.Effects {
			if row := WornEffectOf(effect.Kind); row.Field == WornStat && row.Slot == slot && row.Allows(fighter) && (!known || row.LiveStatOnly(effect.Mode)) {
				own -= ItemEffectScalar(effect)
			}
		}
	}
	return own
}

// Effects lists each spell on the unit once, with the longest of its times. A
// potion's effect has no spell.
func (u *ScriptUnits) Effects(id uint32) []rules.UnitEffect {
	v, ok := u.view(id)
	if !ok {
		return nil
	}
	var out []rules.UnitEffect
	for n, r := range v.effects {
		if r.Target != v.e.ID {
			continue
		}
		word, ticks := "Potion", int32(r.Remaining)
		if r.Spell != 0 {
			again := func(o ActiveEffect) bool { return o.Target == r.Target && o.Spell == r.Spell }
			if slices.ContainsFunc(v.effects[:n], again) {
				continue
			}
			for _, o := range v.effects[n:] {
				if again(o) {
					ticks = max(ticks, int32(o.Remaining))
				}
			}
			word = u.w.spellWord(int(r.Spell))
		}
		out = append(out, rules.UnitEffect{Word: word, Seconds: (ticks + rules.ScriptSecond - 1) / rules.ScriptSecond})
	}
	return out
}

// spellWord is the name the mod files have for a spell, empty for none.
func (w *World) spellWord(id int) string { return spellWordOf(w.SpellGame(), id) }

func spellWordOf(game rules.SpellGame, id int) string {
	row, _ := rules.GameSpellOf(game, id)
	return row.Name
}

// Spell is a spell of the unit's book, empty for one he does not know.
func (u *ScriptUnits) Spell(id uint32, spell int) rules.BookSpell {
	v, ok := u.view(id)
	if !ok {
		return rules.BookSpell{}
	}
	rule, ok := u.w.findSpell(uint32(spell))
	if !ok {
		return rules.BookSpell{}
	}
	return BookSpellFacts(u.w.SpellGame(), u.w.rules, *v.e, rule)
}

// BookSpellFacts is what scripts read of the spell rule names in e's book.
func BookSpellFacts(game rules.SpellGame, r Rules, e Entity, rule SpellRule) rules.BookSpell {
	rule, ok := BookRuleFor(e, rule)
	if !ok {
		return rules.BookSpell{}
	}
	var level int32
	if rule.School < skillSlots {
		level = e.Skill[rule.School]
	}
	facts, _ := bookSpellAt(game, r, rule, level, spellPowerUnder(r, rule, level, e.Mind))
	return facts
}

func bookSpellAt(game rules.SpellGame, r Rules, rule SpellRule, level, power int32) (rules.BookSpell, int64) {
	cells := spellRangeOf(r, rule, power, rangeCast)
	return rules.BookSpell{Word: spellWordOf(game, int(rule.ID)), Cost: rule.ManaCost, School: int32(rule.School), Level: level,
		Range: int32(min(cells, math.MaxInt32))}, cells
}

// A bound person's inventory cells also exist for a hire.
func (u *ScriptUnits) holdings(ref rules.ItemRef) (h Holdings) {
	id, cell := ref.Unit, ref.Cell != 0
	if ref.Word != "" {
		return Holdings{Words: u.w.scripted.words, Spells: u.w.SpellGame()}
	}
	v, ok := u.view(id)
	if !ok || !(cell && (u.start != nil || u.pressed(v.e))) && !u.w.permanentHero(v.e) {
		return h
	}
	h = Holdings{Worn: v.worn, Places: v.places, Pack: v.pack, Words: u.w.scripted.words, Spells: u.w.SpellGame()}
	if objects := u.w.savedObjects; objects != nil {
		h.Single = func(slot int, item ItemInstance) bool {
			if slot > EquipSlots {
				for _, p := range h.Places {
					if p.Slot == slot {
						item.ObjectID = p.Reference
						break
					}
				}
			}
			return objects.stackForItem(item).Count == 1
		}
	}
	if u.start != nil {
		h.Start = func() *ItemInstance { return u.start(v.e.ID) }
	}
	return h
}

func (u *ScriptUnits) Catalogue() rules.ItemCatalogue { return u.w.scripted.words }

func (u *ScriptUnits) Items(id uint32, worn bool) int {
	return u.holdings(rules.ItemRef{Unit: id}).Items(worn)
}

func (u *ScriptUnits) Item(ref rules.ItemRef) rules.ItemFacts {
	return u.holdings(ref).Item(ref)
}

func (u *ScriptUnits) ItemWord(ref rules.ItemRef) string {
	return u.holdings(ref).ItemWord(ref)
}

func (u *ScriptUnits) ItemKind(ref rules.ItemRef) (string, bool) {
	return u.holdings(ref).ItemKind(ref)
}

func (u *ScriptUnits) EnchantChoices(ref rules.ItemRef, replace uint8) []rules.EnchantChoice {
	return u.holdings(ref).EnchantChoices(ref, replace)
}

func (u *ScriptUnits) ItemEffects(ref rules.ItemRef) []rules.ItemEffect {
	return u.holdings(ref).ItemEffects(ref)
}

// Thing is a copy of the thing ref names, empty for none.
func (u *ScriptUnits) Thing(ref rules.ItemRef) ItemInstance {
	return u.holdings(ref).Thing(ref)
}

func (u *ScriptUnits) CountItem(id uint32, word string) (int64, bool) {
	h := u.holdings(rules.ItemRef{Unit: id})
	h.Words = u.w.scripted.words
	return h.CountItem(word)
}

// HasRoom asks the pack as it is now, after what the function itself gave.
func (u *ScriptUnits) HasRoom(id uint32, word string) (fits, known bool) {
	words := u.w.scripted.words
	if words == nil {
		return false, true
	}
	item, known := words.Named(word)
	i := indexOfEntity(u.w.entities, EntityID(id))
	if !known || item.Empty() || i < 0 || !u.w.entities[i].InLife(LifeStanding) {
		return false, known
	}
	return u.w.packTakes(i, StackItem(item, 1)), true
}
