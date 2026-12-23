package game

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/rules"
	"againrom/pkg/ui"
)

// The keys of a spell's formula tables on W's spells page: a table opens by
// its file key after spellTableKey, spellTableBack leaves it, spellTableStep
// chooses a row of it, also as "table.step.N", and spellEntryField is the
// chosen row's entry among the spell's fields.
const (
	spellTableKey   = "table."
	spellTableBack  = spellTableKey + "back"
	spellTableStep  = spellTableKey + "step"
	spellEntryField = "entry"
)

// spellTableOf is the table of tables named name in the mod file.
func spellTableOf(tables []mapload.ModSpellTable, name string) (mapload.ModSpellTable, bool) {
	i := slices.IndexFunc(tables, func(t mapload.ModSpellTable) bool { return t.Formula.String() == name })
	if i < 0 {
		return mapload.ModSpellTable{}, false
	}
	return tables[i], true
}

// spellTableWord is table f's own word, or with a tail the word of that part.
func (x *MapInspector) spellTableWord(f rules.SpellFormula, tail string) string {
	return x.word("editor.spells.table." + f.String() + tail)
}

// spellTableStepWord names what the rows of table f stand for.
func (x *MapInspector) spellTableStepWord(f rules.SpellFormula) string {
	if f == rules.FormulaPower {
		return x.word("editor.spells.table.sum")
	}
	return x.word("editor.spells.table.step")
}

// spellTableButtons are the chosen spell's tables in the right column: a
// button each, saying whose numbers stand.
func (s *mapInspectionEdits) spellTableButtons(tables []mapload.ModSpellTable) []ui.InspectionField {
	x := s.inspector
	var out []ui.InspectionField
	if len(tables) > 0 {
		out = append(out, s.headingLine(spellTableKey+"head", x.word("editor.spells.tables")))
	}
	for _, t := range tables {
		state := "editor.spells.asgame"
		switch {
		case t.Own.Set:
			state = "editor.spells.table.own"
		case t.Global.Set:
			state = "editor.spells.table.all"
		}
		out = append(out, ui.InspectionField{Key: spellTableKey + t.Formula.String(), Label: x.spellTableWord(t.Formula, "") + ": " + x.word(state),
			Meaning: x.spellTableWord(t.Formula, ".help"), Action: true})
	}
	for i := range out {
		out[i].Column = 1
	}
	return out
}

// spellTableText is table t as one field, its entries in order; empty leaves
// the spell without a table of its own.
func (s *mapInspectionEdits) spellTableText(t mapload.ModSpellTable, prefix string) ui.InspectionField {
	x := s.inspector
	f := workspaceText(prefix+t.Formula.String(), x.spellTableWord(t.Formula, ""), spellEntriesText(t.Own.Vals))
	base := t.Law
	if t.Global.Set {
		base = t.Global.Vals
	}
	f.Inherit, f.Inherited, f.TextLines = true, spellEntriesShort(base), 4
	f.Meaning = x.spellTableWord(t.Formula, ".help") + " " + x.word("editor.spells.table.text.help")
	return f
}

// spellTableView is the page while table t of the chosen spell, number id,
// is open: the chosen row's entry and the whole table to type, and beside
// them every row, the game's own entry and numbers next to the mod's.
func (s *mapInspectionEdits) spellTableView(t mapload.ModSpellTable, id int) []ui.InspectionField {
	x := s.inspector
	lo, hi, entries := rules.FormulaBounds(t.Formula)
	step, stock := s.spellStep, spreadEntries(mod.SpellTable{Set: true, Vals: t.Stock}, entries)
	vals, base := tableEntries(t, entries)
	entry := workspaceText(spellFieldPrefix+spellEntryField, x.word("editor.spells.table.entry"), "")
	if vals[step] != base[step] {
		entry.TextValue = entryText(vals[step].val)
	}
	hint := base[step].val
	if hint == rules.OwnEntry {
		hint = t.Law[step]
	}
	entry.Inherit, entry.Inherited, entry.Meaning = true, entryText(hint), x.word("editor.spells.table.entry.help")
	at := workspaceText(spellTableStep, x.spellTableStepWord(t.Formula), strconv.Itoa(step))
	at.Meaning = x.word("editor.spells.table.step.help")
	out := []ui.InspectionField{
		{Key: spellTableBack, Label: x.word("editor.spells.table.back"), Action: true},
		s.headingLine("chosen", x.spellHead(s.spell, id)),
		x.pageLine(ui.NoteInfo, spellTableKey+"limits", "", fmt.Sprintf(x.word("editor.spells.table.limits"), entries, lo, hi)),
		at, entry, s.spellTableText(t, spellFieldPrefix),
	}
	if t.Global.Set {
		out = append(out, x.pageLine(ui.NoteInfo, spellTableKey+"global", "", x.word("editor.spells.table.global")))
	}
	heads := []string{x.spellTableStepWord(t.Formula), x.word("editor.spells.table.entry"), x.word("editor.spells.table.stock")}
	// The entries of the other tables are factors: the number a cast takes
	// stands beside them.
	plays := t.Formula != rules.FormulaPower && t.Formula != rules.FormulaMagnitude
	if plays {
		heads = append(heads, x.word("editor.spells.table.play"), x.word("editor.spells.table.stockplay"))
	}
	list := ui.InspectionField{Key: spellTableKey + "rows", ReadOnly: true, Text: true, Column: 1,
		Table: &ui.InspectionTable{Heads: heads, Shares: []int{100 / len(heads)}, Chosen: step + 1}}
	for i := range vals {
		cells := []string{strconv.Itoa(i), vals[i].cell(), stock[i].cell()}
		if plays {
			mine, game := t.Cast(int32(i))
			cells = append(cells, spanText(mine), spanText(game))
		}
		list.Table.Rows = append(list.Table.Rows, ui.InspectionTableRow{Cells: cells, Key: spellTableStep + "." + strconv.Itoa(i)})
		list.Lines = append(list.Lines, ui.InspectionLine{Text: strings.Join(cells, ", ")})
	}
	head := s.headingLine(spellTableKey+"head", x.spellTableWord(t.Formula, ""))
	head.Column = 1
	return append(out, head, list)
}

// spanText is an interval of a cast, one number where both ends are one.
func spanText(v [2]int64) string {
	if v[0] == v[1] {
		return strconv.FormatInt(v[0], 10)
	}
	return fmt.Sprintf("%d-%d", v[0], v[1])
}

// spellEntry is one entry of a table: its number, rules.OwnEntry for the
// spell's own law, and the setting the file writes it as, "" for none.
type spellEntry struct {
	val     int32
	setting string
}

// cell is the entry as the page's list shows it.
func (e spellEntry) cell() string {
	if e.setting != "" {
		return fmt.Sprintf("%d (@%s)", e.val, e.setting)
	}
	return entryText(e.val)
}

// entryText is an entry as the file spells it, without its quotes.
func entryText(v int32) string {
	if v == rules.OwnEntry {
		return rules.OwnEntryWord
	}
	return strconv.Itoa(int(v))
}

// spreadEntries is table t with an entry for each of n indexes, as the game
// reads it: an index past the last entry reads the last, and no table is the
// spell's own law throughout.
func spreadEntries(t mod.SpellTable, n int) []spellEntry {
	out := make([]spellEntry, n)
	for i := range out {
		out[i].val = rules.OwnEntry
		if t.Set && len(t.Vals) > 0 {
			at := min(i, len(t.Vals)-1)
			out[i].val = t.Vals[at]
			if at < len(t.Settings) {
				out[i].setting = t.Settings[at]
			}
		}
	}
	return out
}

// tableEntries are the entries in force of table t and those that stand
// without the spell's own table.
func tableEntries(t mapload.ModSpellTable, n int) (now, without []spellEntry) {
	without = spreadEntries(t.Global, n)
	if t.Own.Set {
		return spreadEntries(t.Own, n), without
	}
	return without, without
}

// entriesTable is the table of entries, the ones that repeat its last left
// out: the game reads the last entry past the end.
func entriesTable(entries []spellEntry, line int) mod.SpellTable {
	for len(entries) > 1 && entries[len(entries)-1] == entries[len(entries)-2] {
		entries = entries[:len(entries)-1]
	}
	return tableOf(entries, line)
}

// tableOf is the table that holds entries as they stand.
func tableOf(entries []spellEntry, line int) mod.SpellTable {
	t := mod.SpellTable{Set: len(entries) > 0, Line: line}
	for i, e := range entries {
		t.Vals = append(t.Vals, e.val)
		if e.setting != "" && t.Settings == nil {
			t.Settings = make([]string, len(entries))
		}
		if e.setting != "" {
			t.Settings[i] = e.setting
		}
	}
	return t
}

func spellEntriesText(t []int32) string {
	words := make([]string, len(t))
	for i, v := range t {
		words[i] = entryText(v)
	}
	return strings.Join(words, ", ")
}

// spellEntriesShort is a table cut to its first entries and its last.
func spellEntriesShort(t []int32) string {
	const shown = 6
	if len(t) <= shown {
		return spellEntriesText(t)
	}
	return spellEntriesText(t[:shown]) + ", ... " + entryText(t[len(t)-1])
}

// spellTableTurn opens, leaves or moves along a table of the chosen spell;
// it writes nothing.
func (s *mapInspectionEdits) spellTableTurn(base *mapload.Table, d mod.SpellData, key, value string) error {
	tables := mapload.ModSpellTables(base, d, s.spell)
	if key == spellTableBack {
		s.spellTable = ""
		return nil
	}
	if at, ok := strings.CutPrefix(key, spellTableStep); ok {
		t, open := spellTableOf(tables, s.spellTable)
		if !open {
			return wordErr("editor.spells.err.gone", key)
		}
		if at != "" {
			value = strings.TrimPrefix(at, ".")
		}
		_, _, entries := rules.FormulaBounds(t.Formula)
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 || n >= entries {
			return wordErr("editor.spells.err.step", value, entries-1)
		}
		s.spellStep = n
		return nil
	}
	name := strings.TrimPrefix(key, spellTableKey)
	t, ok := spellTableOf(tables, name)
	if !ok {
		return wordErr("editor.spells.err.gone", name)
	}
	// The tables differ in length: the row chosen in the last one can lie
	// past this one's end.
	_, _, entries := rules.FormulaBounds(t.Formula)
	s.spellTable, s.spellStep = name, min(s.spellStep, entries-1)
	return nil
}

// spellTableField reads field as a table of a spell row, whole (step -1) or
// one entry of it, "<table>.<step>".
func spellTableField(field string) (f rules.SpellFormula, step int, ok bool) {
	name, at, one := strings.Cut(field, ".")
	step = -1
	if one {
		n, err := strconv.Atoi(at)
		if err != nil || n < 0 {
			return 0, 0, false
		}
		step = n
	}
	for i := range mod.SpellGlobal.Formulas(mod.SpellGlobal{}) {
		if f = rules.SpellFormula(i); f.String() == name {
			return f, step, true
		}
	}
	return 0, 0, false
}

// setSpellTable sets table f of spell name in d to the typed value: the
// whole table (step -1), empty for none, or the entry at step, empty for the
// entry that stands without the table. A first entry leaves every other index
// to what it was, the spell's own law or the table for all spells, and a table
// that says no more than that leaves the row. An entry written as a setting
// stays one while its number does. The bounds are the file reader's.
func setSpellTable(base *mapload.Table, d *mod.SpellData, name string, f rules.SpellFormula, step int, value string) error {
	own := spellRow(d, name).Formula(f)
	vals, err := spellEntries(f, value)
	if err != nil {
		return err
	}
	if step < 0 {
		held := spreadEntries(*own, len(vals))
		now := make([]spellEntry, len(vals))
		for i, v := range vals {
			now[i].val = v
			if i < len(own.Vals) && held[i].val == v {
				now[i] = held[i]
			}
		}
		*own = tableOf(now, own.Line)
		return nil
	}
	t, ok := spellTableOf(mapload.ModSpellTables(base, *d, name), f.String())
	_, _, entries := rules.FormulaBounds(f)
	switch {
	case !ok:
		return wordErr("editor.err.spell.nofield", f.String())
	case step >= entries:
		return wordErr("editor.spells.err.step", strconv.Itoa(step), entries-1)
	case len(vals) > 1:
		return wordErr("editor.err.spell.number", f.String(), value)
	}
	now, without := tableEntries(t, entries)
	now = slices.Clone(now)
	switch {
	case len(vals) == 0:
		now[step] = without[step]
	case now[step].val != vals[0]:
		now[step] = spellEntry{val: vals[0]}
	}
	if slices.Equal(now, without) {
		*own = mod.SpellTable{}
		return nil
	}
	*own = entriesTable(now, own.Line)
	return nil
}

// spellEntries are the entries value lists for table f, whole numbers or the
// word of the spell's own law, parted by commas, spaces or lines.
func spellEntries(f rules.SpellFormula, value string) ([]int32, error) {
	var out []int32
	for _, word := range strings.FieldsFunc(value, func(r rune) bool { return strings.ContainsRune(", \t\r\n", r) }) {
		if word == rules.OwnEntryWord {
			out = append(out, rules.OwnEntry)
			continue
		}
		v, err := strconv.ParseInt(word, 10, 32)
		if err != nil {
			return nil, wordErr("editor.err.spell.number", f.String(), word)
		}
		out = append(out, int32(v))
	}
	return out, nil
}
