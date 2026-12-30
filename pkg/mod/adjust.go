package mod

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/herokind"
	"againrom/pkg/rules"
)

// Adjustment is one character a mission's fresh start changes: Character
// is a catalog key or PartyHero; Stats are body, reaction, mind and spirit
// (AdjustStats); Skills the five skill slots, each named by the fighter's
// or the mage's word (AdjustSkills); he wears the RowGear's cells over what
// he wears, an empty cell giving nothing, then its Wear, the piece he wore
// in a slot going to the pack. Documents are the start gifts of the mod's
// document registers (DocumentGift): a register's folder into his pack, an
// entry into its register. Mod is the mod whose row the game reads it from;
// a file does not write it.
type Adjustment struct {
	MainClass  string `json:",omitempty"`
	MainSex    string `json:",omitempty"`
	Character  string
	Stats      [4]AdjustValue `json:",omitempty"`
	Skills     [5]AdjustValue `json:",omitempty"`
	Experience [5]AdjustValue `json:",omitzero"`
	RowGear
	Documents []string `json:",omitempty"`
	Mod       string   `json:"-"`
}

// DocumentGift reads one start gift of an adjustment: "R" gives the folder of
// register R, "R.E" adds entry E to register R (entry 0 for a folder). Ids
// run 1 to 64; false for any other text.
func DocumentGift(s string) (register, entry int32, ok bool) {
	reg, ent, two := strings.Cut(s, ".")
	r, err := strconv.Atoi(reg)
	if err != nil || r < 1 || r > MaxDocumentRegisters || reg != strconv.Itoa(r) {
		return 0, 0, false
	}
	if !two {
		return int32(r), 0, true
	}
	e, err := strconv.Atoi(ent)
	if err != nil || e < 1 || e > MaxDocumentEntries || ent != strconv.Itoa(e) {
		return 0, 0, false
	}
	return int32(r), int32(e), true
}

// AdjustValue sets N, adds N with Add or sets a minimum with AtLeast.
type AdjustValue struct {
	On, Add, AtLeast bool `json:",omitempty"`
	N                int  `json:",omitempty"`
}

// AdjustStats are the keys of the four statistics, in the hero's order.
var AdjustStats = rules.StatWords

// AdjustSkills are the keys of skill slots 1 to 5: the fighter's word and
// the mage's word name the same slot.
var AdjustSkills = rules.SkillWords

const (
	AdjustExperienceSuffix = "_experience"
	// AdjustMost bounds the written statistic or skill number.
	AdjustMost = 100
	// maxAdjustItems bounds the items one adjustment puts in the pack, and
	// those it wears.
	maxAdjustItems = 16
)

// parseAdjust reads adjust, an array of inline tables, each naming one
// character with character or hero and any of the numbers, pack and wear.
func parseAdjust(file string, p tomlPair) ([]Adjustment, error) {
	bad := func(id, format string, args ...any) error {
		return badAt(file, p.line, id, format, args...)
	}
	if p.val.kind != tomlArray || len(p.val.list) == 0 {
		return nil, bad("adj.adjustmustbean", "adjust must be an array of { character = ... } tables")
	}
	var out []Adjustment
	for i, v := range p.val.list {
		if v.kind != tomlInline {
			return nil, bad("adj.adjustentryiswrite", "adjust entry %d is %s; write { character = \"...\", ... }", i+1, v.kind)
		}
		var a Adjustment
		has := map[string]bool{}
		for _, f := range v.tbl {
			if has[f.key] {
				return nil, bad("adj.adjustentrysetstwice", "adjust entry %d sets %s twice", i+1, f.key)
			}
			has[f.key] = true
			var err error
			switch f.key {
			case "main_class", "main_sex", "class", "sex":
				err = readMainHero(file, p.line, f, &a.MainClass, &a.MainSex)
			case "character":
				if f.val.kind != tomlString || f.val.str == "" {
					err = bad("adj.adjustentrycharactermust", "adjust entry %d: character must be a catalog key", i+1)
				}
				a.Character = f.val.str
			case "hero":
				if f.val.kind != tomlBool || !f.val.flag {
					err = bad("adj.adjustentryheromust", "adjust entry %d: hero must be true", i+1)
				}
				a.Character = PartyHero
			case "documents":
				gifts, gerr := adjustItems(f.val)
				for _, g := range gifts {
					if _, _, ok := DocumentGift(g); !ok && gerr == nil {
						gerr = Refuse("editor.mod.why.adj.register", fmt.Errorf("%q is no register id or register.entry of 1 to %d", g, MaxDocumentRegisters), g, MaxDocumentRegisters)
					}
				}
				if gerr != nil {
					err = badIn(file, p.line, "adj.adjustentrydocuments", gerr, "adjust entry %d: documents %v", i+1)
				}
				a.Documents = gifts
			default:
				if gear, gerr := readGear(&a.RowGear, f.key, f.val); gear {
					if gerr != nil {
						err = badIn(file, p.line, "adj.adjustentry", gerr, "adjust entry %d: %v", i+1)
					}
					break
				}
				at, other := a.Number(f.key)
				switch {
				case at == nil:
					words := slices.Clone(AdjustStats[:])
					for _, w := range AdjustSkills {
						words = append(words, w[:]...)
						for _, key := range w {
							words = append(words, key+AdjustExperienceSuffix)
						}
					}
					err = bad("adj.adjustentryunknownkey", "adjust entry %d: unknown key %q (character, hero, main_class, main_sex, %s, %s)", i+1, f.key, strings.Join(words, ", "), strings.Join(GearKeys, ", "))
				case has[other]:
					err = bad("adj.adjustentryandname", "adjust entry %d: %s and %s name one skill slot", i+1, other, f.key)
				default:
					if *at, err = adjustNumber(f.key, f.val); err != nil {
						err = badIn(file, p.line, "adj.adjustentry2", err, "adjust entry %d: %s %v", i+1, f.key)
					}
				}
			}
			if err != nil {
				return nil, err
			}
		}
		if has["character"] == has["hero"] {
			return nil, bad("adj.adjustentrynamesone", "adjust entry %d names one character: character = \"...\" or hero = true", i+1)
		}
		if slices.ContainsFunc(out, func(o Adjustment) bool {
			return o.Character == a.Character && o.MainClass == a.MainClass && o.MainSex == a.MainSex
		}) {
			return nil, bad("adj.adjustnamestwice", "adjust names %q twice%s", a.Character, mainHeroLabel(a.MainClass, a.MainSex))
		}
		out = append(out, a)
	}
	return out, nil
}

// Number is the number of a that key names, and the other word of the same
// skill slot; nil for a key that names no number.
func (a *Adjustment) Number(key string) (*AdjustValue, string) {
	if i := slices.Index(AdjustStats[:], key); i >= 0 {
		return &a.Stats[i], ""
	}
	key, experience := strings.CutSuffix(key, AdjustExperienceSuffix)
	for i, w := range AdjustSkills {
		if k := slices.Index(w[:], key); k >= 0 {
			if experience {
				return &a.Experience[i], w[1-k] + AdjustExperienceSuffix
			}
			return &a.Skills[i], w[1-k]
		}
	}
	return nil, ""
}

// String is the text of the editor field.
func (v AdjustValue) String() string {
	switch {
	case !v.On:
		return ""
	case v.AtLeast:
		return ">=" + strconv.Itoa(v.N)
	case v.Add:
		return fmt.Sprintf("%+d", v.N)
	}
	return strconv.Itoa(v.N)
}

// ParseAdjustValue reads the editor field. Empty turns it off.
func ParseAdjustValue(s, key string) (AdjustValue, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return AdjustValue{}, nil
	}
	if strings.HasSuffix(key, AdjustExperienceSuffix) || s[0] == '+' || s[0] == '-' || strings.HasPrefix(s, ">=") {
		return adjustNumber(key, tomlValue{kind: tomlString, str: s})
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return AdjustValue{}, badAdjustValue(fmt.Sprintf("%q", s))
	}
	return adjustNumber(key, tomlValue{kind: tomlInt, num: n})
}

func badAdjustValue(value any) error {
	return Refuse("editor.mod.why.adj.value", fmt.Errorf("is %v; set 1 to %d or write \"+N\", \"-N\" or \">=N\"", value, AdjustMost), value, AdjustMost)
}

func adjustNumber(key string, v tomlValue) (AdjustValue, error) {
	if strings.HasSuffix(key, AdjustExperienceSuffix) {
		n, err := strconv.ParseInt(v.str, 10, 32)
		if v.kind != tomlString || err != nil || n <= 0 || !strings.HasPrefix(v.str, "+") {
			return AdjustValue{}, Refuse("editor.mod.why.adj.experience", fmt.Errorf("must be written as \"+N\" with N from 1 to 2147483647"))
		}
		return AdjustValue{On: true, Add: true, N: int(n)}, nil
	}
	switch v.kind {
	case tomlInt:
		if v.num < 1 || v.num > AdjustMost {
			return AdjustValue{}, badAdjustValue(v.num)
		}
		return AdjustValue{On: true, N: int(v.num)}, nil
	case tomlString:
		if s, ok := strings.CutPrefix(v.str, ">="); ok {
			if n, err := strconv.ParseUint(s, 10, 32); err == nil && n >= 1 && n <= AdjustMost {
				return AdjustValue{On: true, AtLeast: true, N: int(n)}, nil
			}
		}
		n, err := strconv.Atoi(v.str)
		if err == nil && (v.str[0] == '+' || v.str[0] == '-') && n != 0 && n >= -AdjustMost && n <= AdjustMost {
			return AdjustValue{On: true, Add: true, N: n}, nil
		}
		return AdjustValue{}, Refuse("editor.mod.why.adj.sign", fmt.Errorf("is %q; write \"+N\", \"-N\" or \">=N\" with N from 1 to %d", v.str, AdjustMost), v.str, AdjustMost)
	}
	return AdjustValue{}, Refuse("editor.mod.why.adj.type", fmt.Errorf("must be an integer or a string \"+N\", \"-N\" or \">=N\" instead of %s", v.kind), v.kind)
}

// adjustItems reads a list of item names.
func adjustItems(v tomlValue) ([]string, error) {
	if v.kind != tomlArray || len(v.list) == 0 || len(v.list) > maxAdjustItems {
		return nil, Refuse("editor.mod.why.adj.items", fmt.Errorf("must be an array of 1 to %d item names", maxAdjustItems), maxAdjustItems)
	}
	var out []string
	for _, s := range v.list {
		if s.kind != tomlString || s.str == "" {
			return nil, Refuse("editor.mod.why.adj.itemstr", fmt.Errorf("holds %s; use item names as strings", s.kind), s.kind)
		}
		out = append(out, s.str)
	}
	return out, nil
}

// adjustText is the adjust value of list as the mission file writes it; str
// quotes a string under the field name it is checked by.
func adjustText(list []Adjustment, str func(field, s string) string) (string, error) {
	var entries []string
	for _, a := range list {
		fields := []string{"character = " + str("adjust.character", a.Character)}
		if a.Character == PartyHero {
			fields = []string{"hero = true"}
		}
		fields = append(fields, mainHeroFields(a.MainClass, a.MainSex)...)
		number := func(key string, v AdjustValue) {
			switch {
			case !v.On:
			case v.Add || v.AtLeast:
				fields = append(fields, key+" = "+quoteText(v.String()))
			default:
				fields = append(fields, key+" = "+v.String())
			}
		}
		for i, v := range a.Stats {
			number(AdjustStats[i], v)
		}
		for i, v := range a.Skills {
			number(AdjustSkills[i][0], v)
		}
		for i, v := range a.Experience {
			number(AdjustSkills[i][0]+AdjustExperienceSuffix, v)
		}
		gear, err := a.RowGear.fields("adjust", str)
		if err != nil {
			return "", err
		}
		fields = append(fields, gear...)
		if len(a.Documents) != 0 {
			q, err := writeStringList(a.Documents)
			if err != nil {
				return "", refuseIn("editor.mod.wrap.field", fmt.Errorf("adjust.documents: %w", err), err, "adjust.documents")
			}
			fields = append(fields, "documents = "+q)
		}
		entries = append(entries, "{ "+strings.Join(fields, ", ")+" }")
	}
	return "[" + strings.Join(entries, ", ") + "]", nil
}

// CloneAdjust is list with its own gear.
func CloneAdjust(list []Adjustment) []Adjustment {
	if list == nil {
		return nil
	}
	out := slices.Clone(list)
	for i := range out {
		out[i].RowGear = out[i].RowGear.Clone()
		out[i].Documents = slices.Clone(out[i].Documents)
	}
	return out
}

func readMainHero(file string, line int, f tomlPair, class, sex *string) error {
	switch f.key {
	case "class", "sex":
		return badAt(file, line, "mainkey", "use main_%s for the starting hero", f.key)
	}
	if f.val.kind != tomlString || f.val.str == "" {
		return badAt(file, line, "mainword", "%s must be a nonempty string", f.key)
	}
	if f.key == "main_class" {
		*class = f.val.str
	} else {
		*sex = f.val.str
	}
	if _, err := herokind.Parse(*class, *sex); err != nil {
		return badAt(file, line, "field", "%s: %v", f.key, err)
	}
	return nil
}

func mainHeroFields(class, sex string) (fields []string) {
	if class != "" {
		fields = append(fields, "main_class = "+quoteText(class))
	}
	if sex != "" {
		fields = append(fields, "main_sex = "+quoteText(sex))
	}
	return fields
}

func mainHeroLabel(class, sex string) string {
	if fields := mainHeroFields(class, sex); len(fields) > 0 {
		return " (" + strings.Join(fields, ", ") + ")"
	}
	return ""
}

func (a Adjustment) Heroes() herokind.Set  { return herokind.Named(a.MainClass, a.MainSex) }
func (g GuestMember) Heroes() herokind.Set { return herokind.Named(g.MainClass, g.MainSex) }

func forMainHero[T interface{ Heroes() herokind.Set }](rows []T, k herokind.Kind) []T {
	for i, r := range rows {
		if !r.Heroes().Holds(k) {
			out := slices.Clone(rows[:i])
			for _, v := range rows[i+1:] {
				if v.Heroes().Holds(k) {
					out = append(out, v)
				}
			}
			return out
		}
	}
	return rows
}

func (m Mission) ForHero(k herokind.Kind) Mission {
	m.Party = forMainHero(m.Party, k)
	m.Adjust = forMainHero(m.Adjust, k)
	return m
}
