package game

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/rules"
	"againrom/pkg/ui"
)

// otherArms is what a creature of the other game fights with, as a row of this
// game's mod states it: the weapon, the book, the magic skills and the Units
// row with its spell cells in this game's numbers. nearest is the other game's
// weapon when weapon stands in for it, brings the spells the mod brings with
// it from the other game, lacks the arms this game has not.
type otherArms struct {
	weapon  string
	spells  []string
	skills  []int32
	stats   []int32
	nearest string
	brings  []string
	lacks   []string
}

// firstSpellCell is the first of the three spell and chance cell pairs of a
// Units row, spellCellsEnd the cell after them.
const firstSpellCell, spellCellsEnd = 48, 54

// otherCreature is the other game's creature of Units row n.
func (s *mapInspectionEdits) otherCreature(n int) (otherCreature, bool) {
	art, _ := s.otherGameArt()
	return otherCreatureOf(art, n)
}

// otherCreatureArms are the arms of the second game's creature c in the first
// game, each spell by its name: the games number the spells apart.
func (s *mapInspectionEdits) otherCreatureArms(c otherCreature) otherArms {
	base, art := s.inspector.contextBase().table, otherGameArt{}
	art, _ = s.otherGameArt()
	base = base.BringSpells(s.otherSpells())
	var a otherArms
	brings := func(name string) {
		if name = rules.SpellKey(name); !slices.Contains(a.brings, name) {
			a.brings = append(a.brings, name)
		}
	}
	lack := func(name string) {
		if name = strings.ReplaceAll(name, "_", " "); !slices.Contains(a.lacks, name) {
			a.lacks = append(a.lacks, name)
		}
	}
	// named is this game's number of the other game's spell id.
	named := func(id int) (rules.GameSpell, int, bool) {
		sp, known := rules.GameSpellOf(rules.SpellGameSecond, id)
		n, ok := rules.SpellNumber(rules.SpellGameFirst, sp.Name)
		if known && !ok {
			if v, held := mapload.ModSpellNumber(base, sp.Name); held {
				brings(sp.Name)
				return sp, int(v), true
			}
			lack(sp.Name)
		}
		return sp, n, known && ok
	}
	for _, w := range art.table.Units.EntryStrings(c.row) {
		if w == "" || a.weapon != "" {
			continue
		}
		var lost []string
		if a.weapon, lost = s.nearestWeapon(w, base, art.table); a.weapon != "" && weaponHead(a.weapon) != weaponHead(w) {
			a.nearest = weaponHead(w)
		}
		for _, name := range lost {
			lack(name)
		}
		for _, name := range rules.SpellCatalog() {
			if _, ok := rules.BroughtSpellNumber(rules.SpellGameFirst, name); ok && strings.Contains(strings.ReplaceAll(a.weapon, " ", "_"), "castSpell="+rules.SpellKey(name)+":") {
				brings(name)
			}
		}
	}
	a.stats = slices.Clone(c.params)
	if len(a.stats) >= spellCellsEnd {
		// The first cell decides whether the row has a book, so the pairs kept
		// close up.
		to := firstSpellCell
		for cell := firstSpellCell; cell < spellCellsEnd; cell += 2 {
			if _, n, ok := named(int(c.params[cell])); ok {
				a.stats[to], a.stats[to+1] = int32(n), c.params[cell+1]
				to += 2
			}
		}
		for ; to < spellCellsEnd; to++ {
			a.stats[to] = creatureUnset
		}
	}
	books := mapload.ClassCellBooks
	skills := make([]int32, mod.CreatureSkills)
	if len(c.params) > books.PowerCell {
		for i := range skills {
			skills[i] = c.params[books.PowerCell]
		}
	}
	if k := books.KnownCell; len(c.params) > k+len(skills) && c.params[k] != 0 && c.params[k] != creatureUnset {
		for id := range rules.SpellProfile(rules.SpellGameSecond) {
			if uint32(c.params[k])&(1<<uint(id+1)) == 0 {
				continue
			}
			if sp, _, ok := named(id + 1); ok {
				a.spells = append(a.spells, sp.Name)
			}
		}
		copy(skills, c.params[k+1:])
	}
	for i := range skills {
		skills[i] = min(max(skills[i], 0), mod.MaxCreatureSkill)
	}
	if slices.Max(skills) > 0 {
		a.skills = skills
	}
	return a
}

// weaponHead is the item of a weapon cell without its braces.
func weaponHead(cell string) string {
	head, _, _ := strings.Cut(cell, "{")
	return strings.TrimSpace(head)
}

// nearestWeapon is a weapon cell of table other in table t: the same item when
// t has it, else the item of the same row and material in the quality of t
// nearest to its own by the factors of the two quality tables, each effect in
// braces t can hold. lost names what t cannot.
func (s *mapInspectionEdits) nearestWeapon(cell string, t, other *mapload.Table) (weapon string, lost []string) {
	fits := func(w string) bool {
		w = mapload.ModItemCell(w, t)
		return checkGear(t, gearCells(mod.RowGear{Weapon: &w}), nil, nil) == nil
	}
	if fits(cell) {
		return cell, nil
	}
	head := weaponHead(cell)
	if !fits(head) {
		found, best := "", math.Inf(1)
		if his, err := data.ResolveWeapon(head, other.Shapes, other.Materials, other.Weapons); err == nil {
			// in is the item in quality k of this game, by its table's words.
			in := func(k int) (string, data.ItemCode) {
				code := data.ComposeItemCode(his.Code.A(), his.Code.B(), k, his.Code.D())
				w, _ := s.partyItemName("weapon", int64(code))
				return w, code
			}
			plain, code := in(0)
			same, err := data.ResolveWeapon(plain, other.Shapes, other.Materials, other.Weapons)
			for k := range t.Shapes.Len() {
				d := scaleDistance(other.Shapes.EntryDoubles(his.Code.C()), t.Shapes.EntryDoubles(k))
				if w, _ := in(k); d < best && err == nil && same.Code == code && fits(w) {
					found, best = w, d
				}
			}
		}
		if found == "" {
			return "", []string{head}
		}
		head = found
	}
	_, tail, _ := strings.Cut(cell, "{")
	tail, _, _ = strings.Cut(tail, "}")
	var kept []string
	for _, e := range strings.Split(tail, ",") {
		switch e = strings.TrimSpace(e); {
		case e == "":
		case fits(head + " {" + e + "}"):
			kept = append(kept, e)
		default:
			e, _, _ = strings.Cut(strings.TrimPrefix(e, "castSpell="), ":")
			lost = append(lost, e)
		}
	}
	if len(kept) > 0 {
		head += " {" + strings.Join(kept, ",") + "}"
	}
	return head, lost
}

// scaleDistance is how far apart two rows of factors are.
func scaleDistance(a, b []float64) (d float64) {
	for i := range min(len(a), len(b)) {
		d += (a[i] - b[i]) * (a[i] - b[i])
	}
	return d
}

// armsNote says what of a creature's arms this game lacks, "" for nothing.
func (x *MapInspector) armsNote(a otherArms) string {
	var out []string
	if a.nearest != "" {
		out = append(out, fmt.Sprintf(x.word("editor.creatures.arms.nearest"), a.nearest, weaponHead(a.weapon)))
	}
	if len(a.brings) > 0 {
		out = append(out, fmt.Sprintf(x.word("editor.creatures.arms.brings"), strings.ReplaceAll(strings.Join(a.brings, ", "), "_", " ")))
	}
	if len(a.lacks) > 0 {
		out = append(out, fmt.Sprintf(x.word("editor.creatures.arms.lacks"), strings.Join(a.lacks, ", ")))
	}
	return strings.Join(out, " ")
}

// armsTold gathers what the arms of the creatures of a set lost: the weapons
// another stands in for, with how many creatures hold one, and the creatures
// each spell comes with from the other game and each arm or spell is missing of.
type armsTold struct {
	nearest       map[string]int
	brings, lacks map[string][]string
}

func (t *armsTold) add(name string, a otherArms) {
	if t.nearest == nil {
		t.nearest, t.brings, t.lacks = map[string]int{}, map[string][]string{}, map[string][]string{}
	}
	if a.nearest != "" {
		t.nearest[a.nearest+" - "+weaponHead(a.weapon)]++
	}
	for _, l := range a.brings {
		l = strings.ReplaceAll(l, "_", " ")
		t.brings[l] = append(t.brings[l], name)
	}
	for _, l := range a.lacks {
		t.lacks[l] = append(t.lacks[l], name)
	}
}

func (t armsTold) text(x *MapInspector) (out string) {
	for _, w := range slices.Sorted(maps.Keys(t.nearest)) {
		out += " " + fmt.Sprintf(x.word("editor.creatures.set.nearest"), w, t.nearest[w])
	}
	for _, l := range slices.Sorted(maps.Keys(t.brings)) {
		out += " " + fmt.Sprintf(x.word("editor.creatures.set.brings"), l, strings.Join(t.brings[l], ", "))
	}
	for _, l := range slices.Sorted(maps.Keys(t.lacks)) {
		out += " " + fmt.Sprintf(x.word("editor.creatures.set.lacks"), l, strings.Join(t.lacks[l], ", "))
	}
	return out
}

// creatureArmsRows are the weapon, the spells and the magic skills of a
// creature, and what of its arms this game lacks while the other game's
// install stands.
func creatureArmsRows() []fieldRow[mod.Creature] {
	// holds puts r into the row when the game has its weapon and its spells.
	holds := func(at *creatureRowAt, r mod.Creature, field string) error {
		d, err := at.s.heldRows(at.project, nil, mod.SpellsFile)
		if err != nil {
			return err
		}
		if _, _, err := creatureArms(at.x.contextBase().table.BringSpells(d.Spells), r, 0); err != nil {
			return wordErr("editor.creatures.err."+field, at.value)
		}
		*at.r = r
		at.r.SetField(field)
		return nil
	}
	out := []fieldRow[mod.Creature]{
		{key: "weapon", show: func(at *creatureRowAt) shown { return at.typed(at.r.Weapon) }, set: func(at *creatureRowAt) error {
			r := *at.r
			r.Weapon = strings.TrimSpace(at.value)
			return holds(at, r, "weapon")
		}},
		{key: "spells", show: func(at *creatureRowAt) shown {
			return at.typed(strings.ReplaceAll(strings.Join(at.r.Spells, ", "), "_", " "))
		}, set: func(at *creatureRowAt) error {
			r := *at.r
			r.Spells = nil
			for _, name := range strings.Split(at.value, ",") {
				if name = rules.SpellKey(strings.TrimSpace(name)); name != "" && !slices.Contains(r.Spells, name) {
					r.Spells = append(r.Spells, name)
				}
			}
			return holds(at, r, "spells")
		}},
	}
	for i, school := range []string{"fire", "water", "air", "earth", "astral"} {
		out = append(out, fieldRow[mod.Creature]{key: "skill" + school, help: "editor.creatures.skill.help", show: func(at *creatureRowAt) shown {
			if i >= len(at.r.Skills) {
				return withBounds(at.typed(""), 0, mod.MaxCreatureSkill)
			}
			return withBounds(at.number(int64(at.r.Skills[i])), 0, mod.MaxCreatureSkill)
		}, set: func(at *creatureRowAt) error {
			v := 0
			if at.value != "" {
				var err error
				if v, err = at.whole(0, mod.MaxCreatureSkill, wordErr("editor.structures.err.number", at.value, 0, mod.MaxCreatureSkill)); err != nil {
					return err
				}
			}
			skills := make([]int32, mod.CreatureSkills)
			copy(skills, at.r.Skills)
			skills[i] = int32(v)
			at.r.Skills = skills
			at.r.SetField("skills")
			return nil
		}})
	}
	return append(out, fieldRow[mod.Creature]{key: "arms", off: true, word: "weapon", show: func(at *creatureRowAt) shown {
		n, ok := strings.CutPrefix(at.r.Origin, otherOriginPrefix)
		row, err := strconv.Atoi(n)
		if !ok || err != nil {
			return nil
		}
		if c, ok := at.s.otherCreature(row); ok {
			if note := at.x.armsNote(at.s.otherCreatureArms(c)); note != "" {
				return at.line(ui.NoteInfo, note)
			}
		}
		return nil
	}})
}
