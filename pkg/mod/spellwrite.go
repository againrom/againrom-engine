package mod

import (
	"fmt"
	"strconv"
	"strings"

	"againrom/pkg/rules"
)

// writeSpells is the spells kind's writer: source made to hold d.Spells, the
// [global] table and each [[spell]] row kept where it stands with its lines
// but for the fields it changes. A row the source does not hold, its Line
// zero, is appended. The source is read with the settings d was read with,
// so a value a setting gives keeps its text while the edit leaves it.
func writeSpells(_ string, source []byte, d Data) ([]byte, error) {
	setting := settingOf(d.spellSettings)
	return writeRowFile(source, d.Spells, rowFile[SpellData]{
		parse: func(b []byte) (SpellData, error) { return ParseSpells("", SpellsFile, b, setting) },
		rows:  spellSourceRows,
		file:  SpellsFile,
	})
}

// settingOf is the integer setting lookup over values.
func settingOf(values []SettingValue) func(string) (int64, bool) {
	return func(name string) (int64, bool) {
		for _, v := range values {
			if v.Key == name && v.Value.Kind == KindInt {
				return v.Value.Int, true
			}
		}
		return 0, false
	}
}

// spellSourceRows is d's [global] table and rows as the row writer sees
// them, in their file order and a new one after them: the global table
// while the file holds it or it sets a key, each row by its target, a
// repeat numbered.
func spellSourceRows(d SpellData) ([]sourceRow, error) {
	var out []placedRow
	tables := func(w *placedRow, set [5]SpellTable) {
		for f := range set {
			if set[f].Set {
				v, err := tableValue(set[f])
				w.value(rules.SpellFormula(f).String(), v, err)
			}
		}
	}
	g := d.Global
	if g.Line != 0 || len(g.Globals()) > 0 {
		w := placedRow{line: g.Line, row: sourceRow{table: "global", identity: "global", plain: true}}
		for _, r := range []struct {
			key string
			v   SpellRatio
		}{{"damage_mul", g.Damage}, {"heal_mul", g.Heal}, {"mana_mul", g.Mana},
			{"range_mul", g.Range}, {"radius_mul", g.Radius}, {"duration_mul", g.Duration}} {
			if r.v.Set {
				w.raw(r.key, fmt.Sprintf("[%d, %d]", r.v.Num, r.v.Den))
			}
		}
		tables(&w, g.Formulas())
		w.spellInt("book_size", g.BookSize)
		out = append(out, w)
	}
	for _, r := range d.Rows {
		w := placedRow{line: r.Line, row: sourceRow{table: "spell", identity: "spell " + rules.SpellKey(r.Target)}}
		w.text("target", r.Target)
		w.spellInt("mana", r.Mana)
		w.spellInt("range", r.Range)
		w.spellInt("radius", r.Radius)
		w.spellInt("duration", r.Duration)
		w.spellInt("area_duration", r.AreaLife)
		if r.DamageMax.Set {
			w.raw("damage", fmt.Sprintf("{ min = %d, max = %d }", r.DamageMin.Val, r.DamageMax.Val))
		}
		if e := r.Effect; e != nil {
			var in rowPairs
			in.some("kind", e.Kind)
			in.some("mode", e.Mode)
			in.spellInt("magnitude", e.Magnitude)
			in.spellInt("duration", e.Duration)
			w.value("effect", in.inline(), in.err)
		}
		w.spellBool("heal_hostile", r.HealHostile)
		w.spellBool("self_cast", r.SelfCast)
		if r.AreaHits.Set {
			w.text("area_hits", r.AreaHits.Val)
		}
		w.spellInt("rays", r.Rays)
		tables(&w, r.Formulas())
		w.spellBool(OffField, r.Off)
		w.spellInt("book_position", r.BookPosition)
		for _, p := range r.Pictures() {
			w.text(p.Field, p.Picture.Path)
			if p.Row == nil {
				continue
			}
			var in rowPairs
			for i, v := range p.Row.Ints() {
				in.spellInt(SpellSheetKeys()[i], *v)
			}
			if len(in.pairs) > 0 {
				w.raw(p.Field+"_row", in.inline())
			}
		}
		for _, p := range r.Sounds() {
			w.text(p.Field, p.Picture.Path)
		}
		if r.Name.Set {
			w.text("name", r.Name.Val)
		}
		if r.Brings() {
			w.raw("table", fmt.Sprintf("[%s]", strings.Trim(strings.ReplaceAll(fmt.Sprint(r.Table), " ", ", "), "[]")))
		}
		if r.Effects.Set {
			w.text("effects", r.Effects.Val)
		}
		w.spellBool("imported", r.Imported)
		out = append(out, w)
	}
	return placedRows(out)
}

// tableValue is one table of a spell as the file writes it: a number, the
// name of a setting, or the word of the spell's own rule.
func tableValue(t SpellTable) (string, error) {
	parts := make([]string, len(t.Vals))
	for i, v := range t.Vals {
		word := ""
		switch {
		case v == rules.OwnEntry:
			word = rules.OwnEntryWord
		case i < len(t.Settings) && t.Settings[i] != "":
			word = "@" + t.Settings[i]
		default:
			parts[i] = strconv.Itoa(int(v))
			continue
		}
		q, err := writeString(word)
		if err != nil {
			return "", err
		}
		parts[i] = q
	}
	return "[" + strings.Join(parts, ", ") + "]", nil
}

func (p *rowPairs) spellInt(key string, v SpellInt) {
	if v.Set {
		p.number(key, int(v.Val))
	}
}

func (p *rowPairs) spellBool(key string, v SpellBool) {
	if v.Set {
		p.raw(key, strconv.FormatBool(v.Val))
	}
}

// inline is the pairs as one inline table.
func (p *rowPairs) inline() string {
	parts := make([]string, len(p.pairs))
	for i, v := range p.pairs {
		parts[i] = v.key + " = " + v.value
	}
	return "{ " + strings.Join(parts, ", ") + " }"
}
