package mapload

import (
	"errors"
	"fmt"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/mod"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

const (
	fieldMana = 1 << iota
	fieldRange
	fieldRadius
	fieldDuration
	fieldAreaLife
	fieldDamage
	fieldEffectDuration
)

func modSpellIndex(spells []data.Spell, target string) int {
	for i, sp := range spells {
		if data.SameName(sp.Name, target) {
			return i
		}
	}
	return -1
}

// ModSpellNumber is the number t's spell table gives the spell a mod's row
// names, false for a name the table lacks.
func ModSpellNumber(t *Table, target string) (uint16, bool) {
	if t == nil {
		return 0, false
	}
	spells, err := data.LoadSpells(t.spells())
	if err != nil {
		return 0, false
	}
	i := modSpellIndex(spells, target)
	return uint16(i + 1), i >= 0
}

func ModSpellRefusal(t *Table, r mod.SpellRow) (line int, msg string) {
	line, err := CheckModSpell(t, r)
	if err != nil {
		return line, err.Error()
	}
	return line, ""
}

var errNoSpellTable = mod.Refuse("editor.mod.why.spells", fmt.Errorf("the game has no spell table"))

func CheckModSpell(t *Table, r mod.SpellRow) (int, error) {
	if t == nil {
		return r.Line, errNoSpellTable
	}
	spells, err := data.LoadSpells(t.spells())
	if err != nil || len(spells) == 0 {
		return r.Line, errNoSpellTable
	}
	i := modSpellIndex(spells, r.Target)
	if _, ok := rules.BroughtSpellNumber(SpellGameOf(t), r.Target); r.Brings() && !ok {
		return r.TableLine, fmt.Errorf("%s is no spell of the other game a mod can bring, so table does not apply to it", r.Target)
	}
	if i < 0 {
		return r.Line, fmt.Errorf("spell %q is not a row of the spell table", r.Target)
	}
	sp := spells[i]
	if t.SpellArms != nil && r.DamageMax.Set && r.DamageMax.Val > 255 {
		return r.DamageMax.Line, fmt.Errorf("%s damage.max is %d, outside the second game's 0..255", sp.Name, r.DamageMax.Val)
	}
	if r.DamageMax.Set && sp.DamageMin <= 0 && sp.DamageMax <= 0 {
		return r.DamageMax.Line, fmt.Errorf("%s has no damage or healing pair to edit", sp.Name)
	}
	if e := r.Effect; e != nil {
		kind, mode := effectKindName(sp.Effect.Kind), effectModeName(sp.Effect.Mode)
		if e.Kind != "" {
			kind = e.Kind
		}
		if e.Mode != "" {
			mode = e.Mode
		}
		if kind != "none" && mode == "" {
			return e.Line, fmt.Errorf("%s has no effect mode to keep; give effect.mode with effect.kind", sp.Name)
		}
	}
	rule := modSpellRule(t, i+1)
	if r.HealHostile.Set {
		if _, restorative := data.ClassifySpell(int(rule.ArmID()), sp.DamageMin, sp.DamageMax); !restorative {
			return r.HealHostile.Line, fmt.Errorf("%s does not heal, so heal_hostile does not apply to it", sp.Name)
		}
	}
	if r.SelfCast.Set {
		if damaging, _ := data.ClassifySpell(int(rule.ArmID()), sp.DamageMin, sp.DamageMax); !damaging {
			return r.SelfCast.Line, fmt.Errorf("%s does not damage, so self_cast does not apply to it", sp.Name)
		}
	}
	if r.AreaHits.Set && !sp.Area {
		return r.AreaHits.Line, fmt.Errorf("%s is not an area spell, so area_hits does not apply to it", sp.Name)
	}
	if r.Rays.Set && !sim.SpellArmFiresRays(rule.ArmID()) {
		return r.Rays.Line, fmt.Errorf("%s does not fire rays, so rays does not apply to it", sp.Name)
	}
	line, msg := modSpellFormulaRefusal(SpellGameOf(t), sp, rule, r)
	if msg != "" {
		return line, fmt.Errorf("%s", msg)
	}
	return line, nil
}

// modSpellRule is spell number id as t's game runs it: its arm and format.
func modSpellRule(t *Table, id int) sim.SpellRule {
	rows := []sim.SpellRule{{ID: uint16(id)}}
	if t.SpellArms != nil {
		t.SpellArms(rows)
	}
	if game := SpellGameOf(t); rules.SpellBrought(game, id) {
		rows[0].Arm = rules.SpellArm(game, id)
	}
	return rows[0]
}

func modSpellFormulaRefusal(game rules.SpellGame, sp data.Spell, rule sim.SpellRule, r mod.SpellRow) (int, string) {
	if t := r.DamageFactor; t.Set && sp.DamageMin <= 0 && sp.DamageMax <= 0 {
		return t.Line, fmt.Sprintf("%s has no damage or healing pair, so damage_factor does not apply to it", sp.Name)
	}
	if t := r.RangeBonus; t.Set && sp.MaxRange == 0 && (!r.Range.Set || r.Range.Val == 0) {
		return t.Line, fmt.Sprintf("%s has range 0, so range_bonus does not apply to it", sp.Name)
	}
	if t := r.DurationFactor; t.Set && !sim.DurationTableRule(game, rule) {
		if sim.DurationArm(rule.ArmID()) {
			return t.Line, fmt.Sprintf("%s draws its duration from 0 up to a ceiling of power in this game, so duration_factor does not apply to it", sp.Name)
		}
		return t.Line, fmt.Sprintf("%s has no power-scaled duration, so duration_factor does not apply to it", sp.Name)
	}
	if t := r.Magnitude; t.Set && !sim.MagnitudeArm(rule.ArmID()) {
		return t.Line, fmt.Sprintf("%s has no power-scaled magnitude, so magnitude does not apply to it", sp.Name)
	}
	return 0, ""
}

func SpellFormulas(t *Table, d mod.SpellData) (rules.SpellFormulaSet, error) {
	var set rules.SpellFormulaSet
	for f, g := range d.Global.Formulas() {
		if g.Set {
			set.Global[f] = g.Vals
		}
	}
	rows := false
	for _, r := range d.Rows {
		for _, tab := range r.Formulas() {
			rows = rows || tab.Set
		}
	}
	if !rows {
		return set, nil
	}
	spells, err := data.LoadSpells(t.spells())
	if err != nil || len(spells) == 0 {
		return set, errNoSpellTable
	}
	for _, r := range d.Rows {
		i := modSpellIndex(spells, r.Target)
		if i < 0 || i+1 > rules.SpellFormulaIDs {
			continue
		}
		for f, tab := range r.Formulas() {
			if tab.Set {
				set.Spell[f][i+1] = tab.Vals
			}
		}
	}
	return set, nil
}

func applyModSpellTargets(rules []sim.SpellRule, spells []data.Spell, d mod.SpellData) {
	for _, r := range d.Rows {
		i := modSpellIndex(spells, r.Target)
		if i < 0 || i >= len(rules) {
			continue
		}
		rule := &rules[i]
		rule.HealHostile = r.HealHostile.Set && r.HealHostile.Val && rule.Restorative
		rule.SelfCast = r.SelfCast.Set && r.SelfCast.Val && rule.Damaging
		if r.Rays.Set && sim.SpellArmFiresRays(rule.ArmID()) {
			rule.Rays, rule.Radius = uint8(r.Rays.Val), 0
		}
		if r.AreaHits.Set && rule.Area {
			switch r.AreaHits.Val {
			case "not_own":
				rule.AreaHits = sim.AreaHitsNotOwn
			case "hostile":
				rule.AreaHits = sim.AreaHitsHostile
			default:
				rule.AreaHits = sim.AreaHitsAll
			}
		}
	}
}

func applyModSpells(t *Table, spells []data.Spell, d mod.SpellData, maxDamage int64) {
	if d.Empty() {
		return
	}
	set := make([]uint8, len(spells))
	for _, r := range d.Rows {
		i := modSpellIndex(spells, r.Target)
		if i < 0 {
			continue
		}
		sp := &spells[i]
		if r.Mana.Set {
			sp.ManaCost, set[i] = r.Mana.Val, set[i]|fieldMana
		}
		if r.Range.Set {
			sp.MaxRange, set[i] = r.Range.Val, set[i]|fieldRange
		}
		if r.Radius.Set {
			sp.Radius, set[i] = uint8(r.Radius.Val), set[i]|fieldRadius
		}
		if r.Duration.Set {
			sp.SpellDuration, set[i] = r.Duration.Val, set[i]|fieldDuration
		}
		if r.AreaLife.Set {
			sp.AreaDuration, set[i] = r.AreaLife.Val, set[i]|fieldAreaLife
		}
		if r.DamageMax.Set {
			sp.DamageMin, sp.DamageMax, set[i] = r.DamageMin.Val, r.DamageMax.Val, set[i]|fieldDamage
		}
		if e := r.Effect; e != nil {
			if e.Kind != "" {
				sp.Effect.Kind = effectKindFor(e.Kind)
			}
			if e.Mode != "" {
				sp.Effect.Mode = effectModeFor(e.Mode)
			}
			if e.Magnitude.Set {
				sp.Effect.Magnitude = e.Magnitude.Val
			}
			if e.Duration.Set {
				sp.Effect.Duration, set[i] = uint16(e.Duration.Val), set[i]|fieldEffectDuration
			}
		}
	}
	g := d.Global
	for i := range spells {
		sp := &spells[i]
		arm := int(modSpellRule(t, i+1).ArmID())
		_, sp.Restorative = data.ClassifySpell(arm, sp.DamageMin, sp.DamageMax)
		if g.Mana.Set && set[i]&fieldMana == 0 {
			sp.ManaCost = scaleSpell(int64(sp.ManaCost), g.Mana, mod.SpellMaxMana)
		}
		if g.Range.Set && set[i]&fieldRange == 0 {
			sp.MaxRange = scaleSpell(int64(sp.MaxRange), g.Range, mod.SpellMaxRange)
		}
		if g.Radius.Set && set[i]&fieldRadius == 0 {
			sp.Radius = uint8(scaleSpell(int64(sp.Radius), g.Radius, mod.SpellMaxRadius))
		}
		if g.Duration.Set {
			if set[i]&fieldDuration == 0 {
				sp.SpellDuration = scaleSpell(int64(sp.SpellDuration), g.Duration, mod.SpellMaxDuration)
			}
			if set[i]&fieldAreaLife == 0 {
				sp.AreaDuration = scaleSpell(int64(sp.AreaDuration), g.Duration, mod.SpellMaxAreaLife)
			}
			if set[i]&fieldEffectDuration == 0 {
				sp.Effect.Duration = uint16(scaleSpell(int64(sp.Effect.Duration), g.Duration, mod.SpellMaxDuration))
			}
		}
		if set[i]&fieldDamage == 0 && (sp.DamageMin > 0 || sp.DamageMax > 0) {
			ratio := g.Damage
			if sp.Restorative {
				ratio = g.Heal
			}
			if ratio.Set {
				sp.DamageMin = scaleSpell(int64(sp.DamageMin), ratio, maxDamage)
				sp.DamageMax = scaleSpell(int64(sp.DamageMax), ratio, maxDamage)
			}
		}
		sp.Damaging, sp.Restorative = data.ClassifySpell(arm, sp.DamageMin, sp.DamageMax)
	}
}

func scaleSpell(v int64, r mod.SpellRatio, max int64) int32 {
	n := v * r.Num / r.Den
	if n > max {
		n = max
	}
	if n < 0 {
		n = 0
	}
	return int32(n)
}

func effectKindFor(name string) data.SpellEffectKind {
	v, _ := rules.SpellEffectKinds.Value(name)
	return data.SpellEffectKind(v)
}

func effectModeFor(name string) data.SpellEffectMode {
	v, _ := rules.SpellEffectModes.Value(name)
	return data.SpellEffectMode(v)
}

func effectKindName(k data.SpellEffectKind) string {
	if n, ok := rules.SpellEffectKinds.NameOf(uint8(k)); ok {
		return n
	}
	return "none"
}

func effectModeName(m data.SpellEffectMode) string {
	n, _ := rules.SpellEffectModes.NameOf(uint8(m))
	return n
}

// ModSpellProfile is t's game profile under d's switches, book positions and
// book size. A refusal names the row, or the book size, that breaks it.
func ModSpellProfile(t *Table, d mod.SpellData) (p rules.SpellGameProfile, at mod.SpellRow, msg string) {
	p = rules.GameProfile(SpellGameOf(t))
	own := len(p.Spells)
	var edits []rules.SpellEdit
	var rows []mod.SpellRow
	var brought []string
	for _, r := range d.Rows {
		if r.Brings() && !slices.Contains(brought, r.Target) {
			brought = append(brought, r.Target)
		}
		if r.Off.Set || r.BookPosition.Set {
			edits, rows = append(edits, r.SpellEdit()), append(rows, r)
		}
	}
	size := int(d.Global.BookSize.Val)
	if len(brought) > 0 {
		p = p.WithBrought(SpellGameOf(t), brought)
		// Each brought spell has a cell to stand in, past the game's own ones.
		if !d.Global.BookSize.Set {
			size = min(p.BookSize+len(brought), rules.SpellBookPositions())
		}
	}
	if len(edits) == 0 && size == 0 {
		return p, mod.SpellRow{}, ""
	}
	q, err := p.Edited(size, edits)
	var e *rules.SpellEditError
	switch {
	case err == nil:
		return q.PlaceBrought(own), mod.SpellRow{}, ""
	case !errors.As(err, &e) || e.Edit < 0:
		g := d.Global
		return p, mod.SpellRow{Mod: g.BookSizeMod, File: g.BookSizeFile, Line: g.BookSize.Line}, err.Error()
	}
	at = rows[e.Edit]
	if at.BookPosition.Set {
		at.Line = at.BookPosition.Line
	} else if at.Off.Set {
		at.Line = at.Off.Line
	}
	return p, at, e.Msg
}

// SpellGameProfileOf is t's game profile under its mods; the mod check has
// refused a mod that breaks it, so a refusal here keeps the game's own.
func SpellGameProfileOf(t *Table) rules.SpellGameProfile {
	var d mod.SpellData
	if t != nil {
		d = t.Mods.Spells
	}
	p, _, _ := ModSpellProfile(t, d)
	return p
}

// ModSpellDamage is the damage interval the spell target rolls under the
// mod rows d at each school skill level plus Mind in sums: the rows'
// columns, the global damage ratio and the row's or the global power and
// damage_factor tables, read as a cast reads them. It reports false for a
// spell the game lacks or one with no damage pair.
func ModSpellDamage(t *Table, d mod.SpellData, target string, sums []int32) (pairs [][2]int64, ok bool) {
	rule, r, ok := modSpellCast(t, d, target)
	if !ok || !rule.Damaging {
		return nil, false
	}
	for _, sum := range sums {
		lo, hi := sim.SpellDamagePair(SpellGameOf(t), r, rule, sim.SpellPowerOf(r, rule, sum, 0))
		pairs = append(pairs, [2]int64{lo, hi})
	}
	return pairs, true
}

// modSpellCast is the spell target as a cast under the mod rows d reads it:
// its rule row and the rule set of the formula tables.
func modSpellCast(t *Table, d mod.SpellData, target string) (rule sim.SpellRule, r sim.Rules, ok bool) {
	spells, err := data.LoadSpells(t.spells())
	if err != nil {
		return rule, r, false
	}
	i := modSpellIndex(spells, target)
	if i < 0 {
		return rule, r, false
	}
	maxDamage := int64(mod.SpellMaxDamage)
	if t.SpellArms != nil {
		maxDamage = 255
	}
	applyModSpells(t, spells, d, maxDamage)
	rows := spellRules(spells)
	t.giveSpellArms(rows)
	set, err := SpellFormulas(t, d)
	if err != nil {
		return rule, r, false
	}
	r, err = sim.Rules{}.WithSpellFormulas(set)
	return rows[i], r, err == nil
}

// ModSpellTable is one formula table of a spell under a mod's rows. Own is
// the spell row's table and Global the table for all spells, which stands
// without it. Law is the spell's own law under the mod's columns as entries,
// Stock the one of the game's spell (sim.OwnSpellFormula).
type ModSpellTable struct {
	Formula     rules.SpellFormula
	Own, Global mod.SpellTable
	Law, Stock  []int32

	game        rules.SpellGame
	rule, stock sim.SpellRule
	rules       sim.Rules
}

// Cast is the number a cast takes at index: the interval under the mod and
// the one of the game's own spell.
func (s ModSpellTable) Cast(index int32) (played, stock [2]int64) {
	played[0], played[1] = sim.SpellFormulaCast(s.game, s.rules, s.rule, s.Formula, index)
	stock[0], stock[1] = sim.SpellFormulaCast(s.game, sim.Rules{}, s.stock, s.Formula, index)
	return played, stock
}

// ModSpellTables are the formula tables the spell target takes under the mod
// rows d, by the mod check's own rule, in the formulas' order; none for a
// spell the game lacks.
func ModSpellTables(t *Table, d mod.SpellData, target string) []ModSpellTable {
	spells, err := data.LoadSpells(t.spells())
	if err != nil {
		return nil
	}
	i := modSpellIndex(spells, target)
	rule, r, ok := modSpellCast(t, d, target)
	stock, _, has := modSpellCast(t, mod.SpellData{}, target)
	if !ok || !has {
		return nil
	}
	var row mod.SpellRow
	for _, held := range d.Rows {
		if modSpellIndex(spells, held.Target) == i {
			row = held
		}
	}
	game, global := SpellGameOf(t), d.Global.Formulas()
	var out []ModSpellTable
	for n := range global {
		f := rules.SpellFormula(n)
		probe := mod.SpellRow{Range: row.Range}
		probe.Formula(f).Set = true
		own := row.Formula(f)
		if _, msg := modSpellFormulaRefusal(game, spells[i], modSpellRule(t, i+1), probe); msg != "" && !own.Set {
			continue
		}
		out = append(out, ModSpellTable{Formula: f, Own: *own, Global: global[n], Law: sim.OwnSpellFormula(game, rule, f),
			Stock: sim.OwnSpellFormula(game, stock, f), game: game, rule: rule, stock: stock, rules: r})
	}
	return out
}
