package sim

import "againrom/pkg/shopstock"

const (
	ItemEffectEmpty       = 0
	ItemEffectCast        = shopstock.CastKind
	ItemEffectTeach       = 42
	ItemEffectDamage      = 43
	ItemEffectDamageBonus = 49
)

// WornField names a destination, independent of its carrier.
type WornField uint8

const (
	WornInert WornField = iota + 1
	WornStat
	WornHealth
	WornHealthMax
	WornHealthRegen
	WornMana
	WornManaMax
	WornManaRegen
	WornToHit
	WornBase
	WornSpread
	WornDefence
	WornAbsorption
	WornSpeed
	WornRotation
	WornSight
	WornProtection
	WornSkill
	WornCast
	WornTeach // Source actors have a book flag. Native wear checks maximum mana.
	WornElement
)

type wornWidth uint8

const (
	noStore wornWidth = iota
	statByte
	damageByte
	wholeWord
	rawWord
	elementBytes
)

type wornClass uint8

const (
	eitherClass wornClass = iota
	fighterOnly
	mageOnly
)

type wornPool uint8

const (
	noPool wornPool = iota
	capHealth
	liftHealth
	capMana
	liftMana
)

// WornEffect is one dispatch row. Offset and Scale refer to the modifier
// block. A creature uses a live field instead where humanBlock is set.
// Slot is zero-based except for protection, where zero is physical.
type WornEffect struct {
	Word          string
	Field         WornField
	Slot          int
	Element       uint8
	BonusLimit    int64
	Spell         EffectKind
	TimedPotion   bool
	BaseOnly      bool
	Floor         bool
	class         wornClass
	humanBlock    bool
	creatureFloor bool
	pool          wornPool
	width         wornWidth
	offset        int
	scale         int32
	number        SourceNumber
	rearm         rearmField
}

func (r WornEffect) Allows(fighter bool) bool {
	return r.class == eitherClass || (r.class == fighterOnly) == fighter
}

func (r WornEffect) Scalar() bool {
	return r.Field != 0 && r.Field != WornCast && r.Field != WornTeach && r.Field != WornElement && !r.BaseOnly
}

func (r WornEffect) LiveStatOnly(mode uint8) bool {
	return r.Field == WornStat && mode&uint8(EffectSingleUse) != 0
}

func (r WornEffect) DirectPool() bool { return r.pool == capHealth || r.pool == capMana }

func (r WornEffect) ElementalDamage(operand uint32) SecondaryDamage {
	return SecondaryDamage{Base: shopstock.OperandBase(operand), Spread: shopstock.OperandSpread(operand), Selector: r.Element - 1}
}

// LastElement is the final assignment on either attach or removal.
func (item ItemInstance) LastElement() (SecondaryDamage, bool) {
	var damage SecondaryDamage
	found := false
	for _, effect := range item.Effects {
		if row := WornEffectOf(effect.Kind); row.Element != 0 {
			damage, found = row.ElementalDamage(effect.Operand), true
		}
	}
	return damage, found
}

func (r WornEffect) Add(value, amount int32) int32 {
	value += amount
	if r.Floor {
		return max(0, value)
	}
	return value
}

func statRow(word string, slot int, spell EffectKind) WornEffect {
	return WornEffect{Word: word, Field: WornStat, Slot: slot, Spell: spell, BonusLimit: 100,
		width: statByte, offset: slot, scale: 1, number: NumberModBody + SourceNumber(slot)}
}

func protectionRow(word string, slot int, spell EffectKind) WornEffect {
	r := WornEffect{Word: word, Field: WornProtection, Slot: slot, Spell: spell,
		Floor: true, width: rawWord, offset: 46 + 2*slot, scale: 1}
	if slot != 0 {
		r.BonusLimit = 100
	}
	if spell != EffectNone {
		r.rearm = protectionField + rearmField(slot-1)
	}
	return r
}

func skillRow(word string, class wornClass, slot int) WornEffect {
	r := WornEffect{Word: word, Field: WornSkill, class: class, Slot: slot,
		width: rawWord, offset: 20 + 2*slot, scale: 1}
	if slot != 0 {
		r.BonusLimit = 100
	}
	return r
}

func elementRow(word string, element uint8) WornEffect {
	return WornEffect{Word: word, Field: WornElement, Element: element, BonusLimit: 255, width: elementBytes, offset: 37}
}

// ITEM-EFFKEY-147, ITEM-EFFSYM-148, R2-ENGINE-1166.
// The key is the wire number. A zero bonus limit excludes the editor bonus grammar.
var wornEffects = [...]WornEffect{
	ItemEffectEmpty: {Field: WornInert},
	1:               {Word: "price", Field: WornInert},
	2:               statRow("body", 0, EffectBody),
	3:               statRow("mind", 2, EffectMind),
	4:               statRow("reaction", 1, EffectReaction),
	5:               statRow("spirit", 3, EffectSpirit),
	6:               {Word: "health", Field: WornHealth, pool: capHealth, Spell: EffectHealth},
	7:               {Word: "healthmax", Field: WornHealthMax, pool: liftHealth, width: wholeWord, offset: 8, scale: 1, number: NumberModHealthMax, BonusLimit: 32767},
	8: {Word: "healthregeneration", Field: WornHealthRegen, width: wholeWord, offset: 10, scale: 1, number: NumberModHealthRegeneration,
		Spell: EffectHealthRegeneration, rearm: healthRegenField, TimedPotion: true, BonusLimit: 32767},
	9:  {Word: "mana", Field: WornMana, pool: capMana},
	10: {Word: "manamax", Field: WornManaMax, pool: liftMana, class: mageOnly, width: wholeWord, offset: 12, scale: 1, number: NumberModManaMax, BonusLimit: 32767},
	11: {Word: "manaregeneration", Field: WornManaRegen, class: mageOnly, width: wholeWord, offset: 14, scale: 1, number: NumberModManaRegeneration,
		Spell: EffectManaRegeneration, rearm: manaRegenField, TimedPotion: true, BonusLimit: 32767},
	12: {Word: "tohit", Field: WornToHit, width: wholeWord, offset: 18, scale: 1, number: NumberModToHit, BonusLimit: 32767},
	13: {Word: "damagemin", Field: WornBase, width: damageByte, offset: 32, scale: 1, number: NumberModDamageBase, BonusLimit: 32767},
	14: {Word: "damagemax", Field: WornSpread, width: damageByte, offset: 33, scale: 1, number: NumberModDamageSpread, BonusLimit: 32767},
	15: {Word: "defence", Field: WornDefence, humanBlock: true, creatureFloor: true, width: wholeWord, offset: 42, scale: 1, number: NumberModDefence, BonusLimit: 32767},
	16: {Word: "absorbtion", Field: WornAbsorption, humanBlock: true, Floor: true, width: wholeWord, offset: 44, scale: 1, number: NumberModAbsorption,
		Spell: EffectAbsorption, rearm: absorptionField, TimedPotion: true, BonusLimit: 32767},
	17:                    {Word: "speed", Field: WornSpeed, humanBlock: true, width: rawWord, offset: 4, scale: 1, Spell: EffectSpeed, rearm: speedField, BonusLimit: 32767},
	18:                    {Word: "rotationspeed", Field: WornRotation, BonusLimit: 32767},
	19:                    {Word: "scanrange", Field: WornSight, humanBlock: true, width: rawWord, offset: 16, scale: 256, Spell: EffectScanRange, rearm: sightField, BonusLimit: 32767},
	20:                    protectionRow("protection0", 0, EffectNone),
	21:                    protectionRow("protectionfire", 1, EffectProtectionFire),
	22:                    protectionRow("protectionwater", 2, EffectProtectionWater),
	23:                    protectionRow("protectionair", 3, EffectProtectionAir),
	24:                    protectionRow("protectionearth", 4, EffectProtectionEarth),
	25:                    protectionRow("protectionastral", 5, EffectNone),
	26:                    skillRow("fighterskill0", fighterOnly, 0),
	27:                    skillRow("skillblade", fighterOnly, 1),
	28:                    skillRow("skillaxe", fighterOnly, 2),
	29:                    skillRow("skillbludgeon", fighterOnly, 3),
	30:                    skillRow("skillpike", fighterOnly, 4),
	31:                    skillRow("skillshooting", fighterOnly, 5),
	32:                    skillRow("mageskill0", mageOnly, 0),
	33:                    skillRow("skillfire", mageOnly, 1),
	34:                    skillRow("skillwater", mageOnly, 2),
	35:                    skillRow("skillair", mageOnly, 3),
	36:                    skillRow("skillearth", mageOnly, 4),
	37:                    skillRow("skillastral", mageOnly, 5),
	38:                    {Word: "itemlore", Field: WornInert, Spell: EffectInvisible},
	39:                    {Word: "magiclore", Field: WornInert, Spell: EffectBless},
	40:                    {Word: "creaturelore", Field: WornInert, Spell: EffectCurse},
	ItemEffectCast:        {Word: "castspell", Field: WornCast},
	ItemEffectTeach:       {Word: "teachspell", Field: WornTeach},
	ItemEffectDamage:      {Word: "damage", BaseOnly: true, Field: WornBase, width: damageByte, offset: 32, scale: 1, number: NumberModDamageBase},
	44:                    elementRow("damagefire", 1),
	45:                    elementRow("damagewater", 2),
	46:                    elementRow("damageair", 3),
	47:                    elementRow("damageearth", 4),
	48:                    elementRow("damageastral", 5),
	ItemEffectDamageBonus: {Word: "damagebonus", Field: WornBase, width: damageByte, offset: 32, scale: 1, number: NumberModDamageBase, BonusLimit: 32767},
}

const ItemEffectCount = len(wornEffects)

func WornEffectOf(kind uint8) WornEffect {
	if int(kind) >= len(wornEffects) {
		return WornEffect{}
	}
	return wornEffects[kind]
}

// ItemEffectScalar reads a range base alone for damage. Only timed and
// charged operands share the high word with a count.
func ItemEffectScalar(effect ItemEffect) int32 {
	if WornEffectOf(effect.Kind).BaseOnly {
		return int32(shopstock.OperandBase(effect.Operand))
	}
	if effect.Mode == 0 || effect.Mode == uint8(EffectSingleUse) {
		return int32(effect.Operand)
	}
	return int32(int16(shopstock.OperandLow(effect.Operand)))
}
