package game

import (
	"fmt"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// Inventory popups describe decoded item statistics and live or stored weapon
// spell characteristics. Item instances also state their ordered effects.
// These helpers return plain text for pkg/ui to draw.

// itemInfoLines describes a code's name and decoded equipment statistics.
func itemInfoLines(code data.ItemCode, table *mapload.Table) []string {
	return itemInfoLinesWithWeaponDamage(code, table, nil)
}

// itemInstanceInfoLines is the instance-aware popup boundary. The legacy
// code-only helper above remains useful for callers that genuinely hold only
// a projection; every inventory and shop caller that owns an ItemInstance
// comes through here so ordered effects cannot disappear in UI.
func itemInstanceInfoLines(item sim.ItemInstance, table *mapload.Table, installed ...ui.Words) []string {
	return itemInstanceInfoLinesWithWeaponDamage(item, table, nil, installed...)
}

// weaponCastResolver answers the castSpell Effect a weapon code carries when
// the caller holds the code without its Effects: the spell id and the stored
// power. It names the item's own Effect, never the wearer's state, so a worn,
// a carried and a shelved weapon describe one text (ITEM-211).
type weaponCastResolver func(data.ItemCode) (spell uint16, power int32, ok bool)

// liveWeaponCast answers the castSpell Effect of the weapon entity id wears
// when code is that weapon. A worn item kept without its Effects falls back to
// the entity's item-borne spell pair; an innate spell has no Weapon to describe.
func liveWeaponCast(w *sim.World, id sim.EntityID, code data.ItemCode) (uint16, int32, bool) {
	if w == nil {
		return 0, 0, false
	}
	worn, ok := w.EquippedItems(id)
	if !ok || mapload.CodeOf(worn[0]) != code {
		return 0, 0, false
	}
	if spell, power, ok := worn[0].CastSpell(); ok {
		return spell, power, true
	}
	for _, entity := range w.Entities() {
		if entity.ID == id && entity.WeaponSpell != 0 && entity.WeaponSpellSource != sim.WeaponSpellInnate {
			return uint16(entity.WeaponSpell), entity.WeaponSpellLevel, true
		}
	}
	return 0, 0, false
}

// storedWeaponCast answers a party member's stored weapon identity, its
// castSpell name and power, for a code the pack or a town snapshot holds
// without its Effects.
func storedWeaponCast(code data.ItemCode, weapon *data.Weapon, table *mapload.Table) (uint16, int32, bool) {
	if weapon == nil || weapon.Code != code {
		return 0, 0, false
	}
	spellID, ok := mapload.SpellIDByToken(table, weapon.SpellName)
	if !ok {
		return 0, 0, false
	}
	return uint16(spellID), weapon.SpellPower, true
}

func weaponSpellName(spell uint16, table *mapload.Table) string {
	name := fmt.Sprintf("spell %d", spell)
	if table != nil && table.Spells != nil {
		id := int(spell)
		if id > 0 && id < table.Spells.Len() && table.Spells.EntryName(id) != "" {
			name = table.Spells.EntryName(id)
		}
	}
	return name
}

func itemInfoLinesWithWeaponDamage(code data.ItemCode, table *mapload.Table, resolve weaponCastResolver, installed ...ui.Words) []string {
	words := itemWords(installed)
	if resolve != nil {
		if spell, power, ok := resolve(code); ok {
			item := sim.ItemInstance{Code: code.Word(), Own: code.Own(), Effects: []sim.ItemEffect{castSpellEffect(spell, power)}}
			if lines, ok := castWeaponInfoLines(item, table, words); ok {
				return lines
			}
		}
	}
	return itemBaseInfoLines(code, table, &words)
}

func castSpellEffect(spell uint16, power int32) sim.ItemEffect {
	return sim.ItemEffect{Kind: 41, Operand: shopstock.PackCast(spell, power)}
}

// itemBaseInfoLines is the name and the base characteristics of an item
// without a castSpell Effect.
func itemBaseInfoLines(code data.ItemCode, table *mapload.Table, words *ui.Words) []string {
	lines := []string{itemName(code, table)}
	if table == nil {
		return lines
	}
	if w, err := data.WeaponFromCode(code, table.Shapes, table.Materials, table.Weapons); err == nil {
		if base := weaponBasePairs(code, w, table); len(base) > 0 {
			return append(lines, basePairLines(base, *words)...)
		}
		// A ranged row no character may wield (sutableFor 0) has no base pair
		// in the original. The owner's direction to state a ranged weapon's
		// range keeps that one line for it (DIV-1757).
		if (w.Ranged() || w.AttackType == data.SkillShoot) && uint8(w.Range) > 1 {
			lines = append(lines, fmt.Sprintf("#%s %d", words.ItemStats[38], uint8(w.Range)))
		}
		return lines
	}
	return append(lines, basePairLines(itemBasePairs(code, table), *words)...)
}

// basePair is one base pair of an item's stream: its tag and its number.
type basePair struct {
	tag   byte
	value int64
}

// itemBasePairs are the base pairs the item of word code has ahead of its
// Effect pairs: a Weapon's, or an Armor's or Shield's defence always and
// absorption only above zero (ITEM-155).
func itemBasePairs(code data.ItemCode, table *mapload.Table) []basePair {
	if table == nil {
		return nil
	}
	if w, err := data.WeaponFromCode(code, table.Shapes, table.Materials, table.Weapons); err == nil {
		return weaponBasePairs(code, w, table)
	}
	worn := func(defence, absorption int32) []basePair {
		pairs := []basePair{{15, int64(uint8(defence))}}
		if absorption > 0 {
			pairs = append(pairs, basePair{16, int64(uint8(absorption))})
		}
		return pairs
	}
	if a, err := data.ArmorFromCode(code, table.Shapes, table.Materials, table.Armors); err == nil {
		return worn(a.Defence, a.Absorption)
	}
	if table.Shields != nil {
		if s, err := data.ShieldFromCode(code, table.Shapes, table.Materials, table.Shields); err == nil {
			return worn(s.Defence, s.Absorption)
		}
	}
	return nil
}

// weaponBasePairs are the pairs a Weapon writes after its name, in the
// stream's order (ITEM-211): only when sutableFor has bit 0 (a Staff and a
// Shaman Staff have 2 and get none), the damage base and spread, then to-hit
// and defence when positive and the range when it exceeds 1, for any attack
// type. The elemental pair needs the Weapon's +0x66 byte, which the
// constructors zero (ITEM-157) and no item here carries.
func weaponBasePairs(code data.ItemCode, w data.Weapon, table *mapload.Table) []basePair {
	suitable, known := data.SuitabilityFromCode(code, table.Weapons, table.Shields, table.Armors)
	if !known || !suitable.Fighter {
		return nil
	}
	pairs := []basePair{{13, int64(w.DamageBase)}, {14, int64(w.DamageSpread)}}
	if w.ToHit > 0 {
		pairs = append(pairs, basePair{12, int64(w.ToHit)})
	}
	if w.Defence > 0 {
		pairs = append(pairs, basePair{15, int64(w.Defence)})
	}
	if uint8(w.Range) > 1 {
		pairs = append(pairs, basePair{38, int64(uint8(w.Range))})
	}
	return pairs
}

// basePairLines are the lines of base pairs: the damage pair as `[base,
// base+spread]` (ITEM-PANEL-022), the range bare and every other pair as
// `#label +value`. The formatter prints one line per pair and merges none, so
// a Defence Effect on an item with base defence gives two Defence lines
// (ITEM-154).
func basePairLines(pairs []basePair, words ui.Words) []string {
	var lines []string
	for i := 0; i < len(pairs); i++ {
		switch p := pairs[i]; p.tag {
		case 13:
			i++
			lines = append(lines, fmt.Sprintf("#%s: %d-%d", words.ItemStats[43], p.value, p.value+pairs[i].value))
		case 38:
			lines = append(lines, fmt.Sprintf("#%s %d", words.ItemStats[38], p.value))
		default:
			lines = append(lines, fmt.Sprintf("#%s %+d", words.ItemStats[p.tag], p.value))
		}
	}
	return lines
}

// storedBasePairs are itemBasePairs as the bytes a stream holds.
func storedBasePairs(code data.ItemCode, table *mapload.Table) [][2]byte {
	var out [][2]byte
	for _, p := range itemBasePairs(code, table) {
		out = append(out, [2]byte{p.tag, byte(p.value)})
	}
	return out
}

// castWeaponInfoLines is both games' information text of a Weapon with a
// castSpell Effect, in the stream order of ITEM-211 and R2-ENGINE-5318: the
// name; the damage, to-hit,
// defence and range pairs only when sutableFor has bit 0 (a Staff and a
// Shaman Staff have 2 and get none); the magic heading; then each Effect in
// list order. A castSpell Effect gives its casts line and the lines of a Spell
// filled from its own spell id and power bytes (TEXT-127): damage when the
// spread is nonzero, the Weapon's range, duration when nonzero and one caption.
// Nothing here reads the wearer or the Weapon's built Spell.
func castWeaponInfoLines(item sim.ItemInstance, table *mapload.Table, words ui.Words) ([]string, bool) {
	if _, _, ok := item.CastSpell(); !ok || table == nil {
		return nil, false
	}
	code := mapload.CodeOf(item)
	w, err := data.WeaponFromCode(code, table.Shapes, table.Materials, table.Weapons)
	if err != nil {
		return nil, false
	}
	labels := castWeaponWords(words)
	lines := []string{itemName(mapload.ItemFace(table, item), table)}
	lines = append(lines, basePairLines(weaponBasePairs(code, w, table), words)...)
	lines = append(lines, labels.Hover[189])
	rules := mapload.SpellRules(table)
	for _, effect := range item.Effects {
		switch effect.Kind {
		case 41:
			spell, onStruck := shopstock.CastSpell(shopstock.OperandLow(effect.Operand))
			spell = uint16(uint8(spell))
			power, context := shopstock.OperandPower(effect.Operand), weaponDetails
			name := weaponSpellName(spell, table)
			if int(spell) < len(words.ItemSpellNames) && words.ItemSpellNames[spell] != "" {
				name = words.ItemSpellNames[spell]
			}
			lines = append(lines, "#"+labels.Hover[92]+" "+name+labels.Hover[93])
			knower := spellKnower{rule: sim.SpellRule{ID: spell}}
			for _, rule := range rules {
				if rule.ID == spell {
					knower = spellKnower{rule: rule, c: sim.SpellCharacteristicsAtPower(mapload.SpellGameOf(table), mapload.TableRules(table), rule, power)}
					break
				}
			}
			onStruck = onStruck && sim.SpellStrikesAlone(knower.rule)
			if onStruck {
				loss, ticks := sim.StruckEffect(mapload.SpellGameOf(table), mapload.TableRules(table), knower.rule, power)
				knower.c, context = sim.SpellCharacteristics{DamageMin: loss, DamageMax: loss, Duration: ticks}, struckDetails
			}
			knower.c.Range = int64(uint8(w.Range))
			lines = spellDetailsLines([]spellKnower{knower}, lines, &labels, context, nil)
			switch {
			case onStruck:
				lines = append(lines, "#"+labels.ItemOnStruck)
			case sim.WeaponSpellUseOf(knower.rule) == sim.WeaponSpellOnKill:
				lines = append(lines, "#"+labels.ItemOnKill)
			}
			if n := shopstock.CastChance(shopstock.OperandLow(effect.Operand)); n != 0 && labels.ItemChance != "" {
				lines = append(lines, "#"+fmt.Sprintf(labels.ItemChance, n))
			}
		case 42:
			lines[len(lines)-1] += itemSpellFragment(shopstock.OperandLow(effect.Operand), table, words)
		default:
			lines = append(lines, itemEffectInfoLine(effect, table, words))
		}
	}
	return lines, true
}

// castWeaponWords fills the install's main.txt captions a castSpell Weapon's
// text uses with this build's authored words where no install states them.
func castWeaponWords(words ui.Words) ui.Words {
	for _, f := range []struct {
		index    int
		fallback string
	}{{189, words.ItemMagic}, {92, words.ItemCasts}, {spellLabelDamage, words.ItemDamage}, {spellLabelRange, words.ItemRange}} {
		if words.Hover[f.index] == "" {
			words.Hover[f.index] = f.fallback
		}
	}
	return words
}

func itemInstanceInfoLinesWithWeaponDamage(item sim.ItemInstance, table *mapload.Table,
	resolve weaponCastResolver, installed ...ui.Words) []string {
	words := itemWords(installed)
	if _, _, ok := item.CastSpell(); !ok && resolve != nil {
		if spell, power, ok := resolve(mapload.CodeOf(item)); ok {
			item = item.Clone()
			item.Effects = append(item.Effects, castSpellEffect(spell, power))
		}
	}
	if lines, ok := castWeaponInfoLines(item, table, words); ok {
		return lines
	}
	lines := itemBaseInfoLines(itemTemplateCode(table, mapload.CodeOf(item)), table, &words)
	if face := mapload.ItemFace(table, item); face != mapload.CodeOf(item) {
		lines[0] = itemName(face, table)
	}
	// Class-14 spell effects continue the name line (TEXT-090, TEXT-092,
	// R2-ENGINE-712).
	book := data.ItemCode(item.Code).Family() == data.ItemCarried
	magic := false
	for index, effect := range item.Effects {
		if !book && !magic {
			lines = append(lines, words.ItemMagic)
			magic = true
		}
		if effect.Kind == 42 || book && effect.Kind == 41 {
			id := shopstock.OperandLow(effect.Operand)
			if effect.Kind == 41 {
				id, _ = shopstock.CastSpell(id)
			}
			scrollID, scrollPower, scroll := sim.ScrollSpell(item)
			power := scrollPower
			if index == 0 && scroll {
				id = scrollID
			}
			lines[len(lines)-1] += itemSpellFragment(id, table, words)
			if index == 0 && scroll {
				for _, rule := range mapload.SpellRules(table) {
					if rule.ID == id {
						c := sim.ScrollCharacteristics(mapload.SpellGameOf(table), mapload.TableRules(table), rule, power)
						lines = spellDetailsLines([]spellKnower{{rule: rule, c: c}}, lines, &words, scrollDetails, nil)
						break
					}
				}
			}
			continue
		}
		lines = append(lines, itemEffectInfoLine(effect, table, words))
	}
	// The stored price has no line: the original composes none (ITEM-PRICETAG-144).
	return lines
}

// itemSpellFragment is what the item formatter appends for a teach-spell or, on
// a book, a cast-spell effect: the install's connective, the spell's own name
// from spell.txt and the install's closing word, continuing the line before it.
func itemSpellFragment(spell uint16, table *mapload.Table, words ui.Words) string {
	name := weaponSpellName(spell, table)
	if int(spell) < len(words.ItemSpellNames) && words.ItemSpellNames[spell] != "" {
		name = words.ItemSpellNames[spell]
	}
	return " " + words.ItemSpellOf + " " + name + words.ItemSpellOfSuffix
}

func itemWords(installed []ui.Words) ui.Words {
	words := ui.AuthoredWords()
	if len(installed) > 0 {
		words = installed[0]
	}
	authored := ui.AuthoredWords()
	if words.ItemMagic == "" {
		words.ItemMagic = authored.ItemMagic
	}
	if words.ItemSpellOf == "" {
		words.ItemSpellOf = authored.ItemSpellOf
	}
	if words.DurationUnit == "" {
		words.DurationUnit = authored.DurationUnit
	}
	for i, note := range authored.ItemModes {
		if words.ItemModes[i] == "" {
			words.ItemModes[i] = note
		}
	}
	for _, f := range []struct{ dst, src *string }{
		{&words.ItemCasts, &authored.ItemCasts}, {&words.ItemDamage, &authored.ItemDamage},
		{&words.ItemRange, &authored.ItemRange}, {&words.ItemRays, &authored.ItemRays},
		{&words.ItemOnKill, &authored.ItemOnKill}, {&words.ItemOnStruck, &authored.ItemOnStruck},
		{&words.ItemChance, &authored.ItemChance},
	} {
		if *f.dst == "" {
			*f.dst = *f.src
		}
	}
	for i := range words.ItemStats {
		if words.ItemStats[i] == "" {
			words.ItemStats[i] = authored.ItemStats[i]
		}
	}
	return words
}

func itemEffectInfoLine(effect sim.ItemEffect, table *mapload.Table, installed ...ui.Words) string {
	words := itemWords(installed)
	name := fmt.Sprintf("Effect %d", effect.Kind)
	if int(effect.Kind) < len(words.ItemStats) && words.ItemStats[effect.Kind] != "" {
		name = words.ItemStats[effect.Kind]
	}
	suffix := itemEffectModeInfo(effect, &words)
	switch {
	case effect.Kind == 41:
		spell, _ := shopstock.CastSpell(shopstock.OperandLow(effect.Operand))
		name := weaponSpellName(spell, table)
		if int(spell) < len(words.ItemSpellNames) && words.ItemSpellNames[spell] != "" {
			name = words.ItemSpellNames[spell]
		}
		return "#" + words.ItemCasts + " " + name
	case effect.Kind == 42:
		return itemSpellFragment(shopstock.OperandLow(effect.Operand), table, words)
	case effect.Kind == 43: // the base alone (ITEM-154, R2-ENGINE-712)
		return fmt.Sprintf("#%s %+d", name, shopstock.OperandBase(effect.Operand)) + suffix
	case effect.Kind >= 44 && effect.Kind <= 48:
		base := shopstock.OperandBase(effect.Operand)
		spread := shopstock.OperandSpread(effect.Operand)
		return fmt.Sprintf("#%s %d-%d", name, base, uint16(base)+uint16(spread)) + suffix
	default:
		value := int32(effect.Operand)
		if effect.Mode != 0 && effect.Mode != 8 {
			value = int32(int16(shopstock.OperandLow(effect.Operand)))
		}
		switch effect.Mode {
		case 1:
			return fmt.Sprintf("#%s: +%d", name, value) + suffix
		case 2:
			return fmt.Sprintf("#%s: +%d%%", name, value) + suffix
		case 4:
			return fmt.Sprintf("#%s: %5.1f", name, float64(value)) + suffix
		case 8:
			return fmt.Sprintf("#%s %d", name, value) + suffix
		default:
			// The default arm appends the literal `%` for tags 8 and 11
			// (ITEM-154, R2-ENGINE-712); no claim places it against a mode
			// suffix, so it follows the number.
			percent := ""
			if effect.Kind == 8 || effect.Kind == 11 {
				percent = "%"
			}
			if value < 0 {
				return fmt.Sprintf("#%s ", name) + fmt.Sprintf("-%d", -value) + percent + suffix
			}
			return fmt.Sprintf("#%s %+d", name, value) + percent + suffix
		}
	}
}

// itemEffectModeInfo is the note of an effect that does not last, which the
// original's formatter does not have (ITEM-154), in the player's language.
func itemEffectModeInfo(effect sim.ItemEffect, words *ui.Words) string {
	if int(effect.Mode) >= len(words.ItemModes) || words.ItemModes[effect.Mode] == "" {
		return ""
	}
	note := words.ItemModes[effect.Mode]
	if effect.Mode != 8 {
		note = fmt.Sprintf(note, shopstock.OperandHigh(effect.Operand)>>4)
	}
	return " (" + note + ")"
}

// slotInfoLines is itemInfoLines run over every OCCUPIED slot of eq, in
// slot order — the worn box's own popup text, one entry per slot index and
// a nil entry for a slot nothing is worn in.
func slotInfoLines(eq data.Equipment, table *mapload.Table) [12][]string {
	return slotInfoLinesWithWeaponDamage(eq, table, nil)
}

func slotInfoLinesWithWeaponDamage(eq data.Equipment, table *mapload.Table, resolve weaponCastResolver) [12][]string {
	var out [12][]string
	for n := 1; n <= data.EquipSlots; n++ {
		occupied, _ := eq.Occupied(n)
		if !occupied {
			continue
		}
		code, _ := eq.Code(n)
		out[n-1] = itemInfoLinesWithWeaponDamage(code, table, resolve)
	}
	return out
}

func slotItemInfoLinesWithWeaponDamage(eq [sim.EquipSlots]sim.ItemInstance, table *mapload.Table,
	resolve weaponCastResolver, installed ...ui.Words) [sim.EquipSlots][]string {
	var out [sim.EquipSlots][]string
	for i, item := range eq {
		if item.Empty() {
			continue
		}
		out[i] = itemInstanceInfoLinesWithWeaponDamage(item, table, resolve, installed...)
	}
	return out
}

// packInfoLines is itemInfoLines run over every carried ELEMENT of stacks,
// in the same order buildInventoryPack already reads that slice in — the
// pack grid's own popup text, one entry per element and PARALLEL TO Pack
// the same way PackCount already is (pkg/ui's own InventorySubject doc).
func packInfoLines(stacks []sim.ItemStack, table *mapload.Table) [][]string {
	return packInfoLinesWithWeaponDamage(stacks, table, nil)
}

func packInfoLinesWithWeaponDamage(stacks []sim.ItemStack, table *mapload.Table, resolve weaponCastResolver, installed ...ui.Words) [][]string {
	if len(stacks) == 0 {
		return nil
	}
	out := make([][]string, len(stacks))
	for i, s := range stacks {
		out[i] = itemInstanceInfoLinesWithWeaponDamage(s.Instance(), table, resolve, installed...)
	}
	return out
}
