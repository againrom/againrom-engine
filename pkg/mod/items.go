package mod

import (
	"againrom/pkg/itemvalue"
	"againrom/pkg/locale"
	"againrom/pkg/namefold"
	"errors"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
)

var itemKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

// ValidRecordKey reports that key can key a record of a mod, or name one, a
// mission row and a global among them: 1 to 32 of a-z, 0-9 and _, starting with
// a letter.
func ValidRecordKey(key string) bool { return itemKeyPattern.MatchString(key) }

// ItemSlots names the equipment slots a mod item can occupy and the slot
// number each carries in an item code. The shield slot is the class of the
// shields; every other slot is a place an armour is worn. Slot 1 is the weapon
// class, which a mod cannot add to yet, and slots 3 and 11 hold no armour.
var ItemSlots = equipmentSlotNames(true)

// ItemSlotNames lists the slot names in slot-number order.
func ItemSlotNames() []string {
	names := make([]string, 0, len(ItemSlots))
	for n := range ItemSlots {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool { return ItemSlots[names[i]] < ItemSlots[names[j]] })
	return names
}

// AnchorSlots names the equipment slots a layer can be placed against and the
// slot number each has in the twelve-slot record. A layer is drawn just before
// (under) or just after (over) the item worn in its anchor slot, whether or not
// that slot is occupied.
var AnchorSlots = equipmentSlotNames(false)

func equipmentSlotNames(items bool) map[string]int {
	out := map[string]int{}
	for _, slot := range EquipmentSlots() {
		if items && slot.ModItem || !items && slot.Anchor {
			out[slot.Name] = slot.Number
		}
	}
	return out
}

// AnchorSlotNames lists the anchor names in slot-number order.
func AnchorSlotNames() []string {
	names := make([]string, 0, len(AnchorSlots))
	for n := range AnchorSlots {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool { return AnchorSlots[names[i]] < AnchorSlots[names[j]] })
	return names
}

// Layer placements, as the "layer" key spells them. LayerMain is the ordinary
// item that occupies its slot; the other two make the item a clothing layer.
const (
	LayerMain  = "main"
	LayerUnder = "under"
	LayerOver  = "over"
)

// Item suitability, as the "for" key spells it: who may use the item.
const (
	SuitFighter = 1
	SuitMage    = 2
	SuitAny     = SuitFighter | SuitMage
)

// Bounds of the numbers an item row carries.
const (
	maxItemNumber    = 1_000_000_000
	maxItemWeight    = itemvalue.MaxMeasure
	maxItemPrice     = 100_000_000
	maxItemNameRunes = 40
)

// ItemRow is one row a mod adds to the item tables, of the kind its table
// names. The header up to Price is every kind's; the fields after it are
// those of one kind and zero in the others.
type ItemRow struct {
	Mod  string
	File string
	Line int
	// Dir is the mod's folder or RES file, set by the loader that read the file.
	Dir  string
	Kind ItemKind

	// Key is empty for a material, which names a row in Item.
	Key     string
	NameKey string
	// Name is the text of NameKey in the language the game runs in.
	Name     string
	NameLine int
	// Sprite is the PNG of the inventory picture, relative to the mod folder.
	Sprite     string
	SpriteLine int
	// Doll holds, by DollFigures place, the PNG of the figure layer the item
	// or pair is worn with on that figure; empty keeps the borrowed layer.
	Doll     [4]string
	DollLine [4]int
	// Price of a treasure is one unit's; a shop buys it for half.
	Price int32

	// An armour or shield row's numbers are those of the item made of iron
	// and of common quality, which every other material and quality scales;
	// the engine writes them into the item table row it allocates.
	Slot       string
	SlotNo     int
	Defence    int32
	Absorption int32
	Weight     int32
	// StandIn names the original item a save holds in this item's place;
	// StandInLine is the line that gives it.
	StandIn     string
	StandInLine int
	Suit        int32
	// Stock puts one unit on the shelf of every town shop.
	Stock bool

	// Layer is LayerUnder or LayerOver for a clothing layer and empty for an
	// ordinary item. A layer is worn beside the item in its anchor slot, never
	// in a slot of its own. Anchor is the anchor slot's name and AnchorNo its
	// number; both are set for a layer, defaulting to the item's own slot.
	Layer     string
	LayerLine int
	Anchor    string
	AnchorNo  int
	// Figure names the original armour item whose worn picture the item is
	// drawn with; empty draws the stand-in's. FigureLine is the line that
	// gives it.
	Figure     string
	FigureLine int

	// A weapon row copies the shipped row Base names, with the parameters it
	// sets.
	Base     string
	BaseLine int
	Params   []WeaponParamValue

	// A material allows or forbids one material for one tier of an armour,
	// shield or weapon row: one bit of the row's five material masks
	// (DAT-MATMASK-020). Item names the row as the item tables spell it, or
	// the key of a weapon row a mod adds.
	Item      string
	Tier      string
	Material  string
	Allow     bool
	AllowLine int
	// Numbers are the numbers the pair states itself, each overriding that
	// pair alone (PairNumberKeys); NoShop, from shop = false, keeps an allowed
	// pair out of the shops' candidates, and every pair of a weapon row.
	Numbers  []PairNumber
	NoShop   bool
	ShopLine int

	// A thing is one tier and material of the row Base names, a shipped one
	// or one a mod adds, with the effects Bonus lists as an item name's braces
	// do, a spell of a power and the per cent chance a blow casts it, 0 for
	// always. Its Price is 0 where the game counts it.
	Bonus     string
	BonusLine int
	Spell     string
	SpellLine int
	Power     int32
	Chance    int32
	// Place is the thing's number among the things of its base, 1 to
	// ThingNumbers, 0 for the one its key gives.
	Place int32
}

// ThingNumbers is how many numbers the things of one base row have.
const ThingNumbers = 48

// PairNumber is one number a [[material]] states for its pair, with its line.
type PairNumber struct {
	Key   string
	Value int32
	Line  int
}

// PairNumberKey is a number a pair may state and the most it may be. Price,
// weight, defence and absorption share the [[change]] keys' bounds; the
// weapon numbers are those of a weapon row's columns.
type PairNumberKey struct {
	Key    string
	Max    int64
	Weapon bool
	Armour bool
}

// PairNumberKeys are the numbers a [[material]] may state: Weapon keys apply
// to a weapon row's pair alone and Armour keys to an armour or shield row's.
var PairNumberKeys = []PairNumberKey{
	{Key: "price", Max: maxItemPrice},
	{Key: "weight", Max: maxItemWeight},
	{Key: "defence", Max: maxItemNumber},
	{Key: "absorption", Max: maxItemNumber, Armour: true},
	{Key: "mana", Max: maxItemWeight},
	{Key: "damage-min", Max: maxItemNumber, Weapon: true},
	{Key: "damage-max", Max: maxItemNumber, Weapon: true},
	{Key: "to-hit", Max: maxItemNumber, Weapon: true},
}

// Number is the number the row states for key.
func (r ItemRow) Number(key string) (int32, bool) {
	for _, n := range r.Numbers {
		if n.Key == key {
			return n.Value, true
		}
	}
	return 0, false
}

// ItemChange edits fields of an item the game already has. A nil field is left
// as it is.
type ItemChange struct {
	Mod  string
	File string
	Line int

	// Item is the name of the row in the armour, shield or weapon table.
	Item       string
	Defence    *int32
	Absorption *int32
	Weight     *int32
	Price      *int32
	// Params are the parameters of ChangeParams it sets, in file order: a
	// weapon row's, and for of any row.
	Params []WeaponParamValue
	// Off, when set, switches the row off (true) or back on: an item or
	// weapon row a mod adds then takes no code, and a shipped row no shop
	// place. It is the one field a change of an added row may set.
	Off *bool
}

// Empty reports that the change sets no field, which the reader refuses.
func (c ItemChange) Empty() bool {
	return c.Defence == nil && c.Absorption == nil && c.Weight == nil && c.Price == nil && c.Off == nil && len(c.Params) == 0
}

// ItemData is what the mods of a set add and edit, in load order.
type ItemData struct {
	Rows    []ItemRow
	Changes []ItemChange
	// Pictures are sprite PNGs by their clean path in the mod, read in place
	// of the mod's file: the editor's drafts not written yet.
	Pictures map[string][]byte
	// Mods are the mods that declare items, in load order.
	Mods []string
	// Order is the load order the mods state, which the layer step reads.
	Order Precedence
}

// Empty reports that no mod adds or edits an item.
func (d ItemData) Empty() bool {
	return len(d.Rows) == 0 && len(d.Changes) == 0
}

// ItemFileError is a refusal of a data file, naming the file and the line.
type ItemFileError struct {
	File string
	Line int
	Msg  string
}

func (e *ItemFileError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("%s:%d: %s", e.File, e.Line, e.Msg)
	}
	return fmt.Sprintf("%s: %s", e.File, e.Msg)
}

// Strings is the text of one language: a text key to its string.
type Strings map[string]string

// ParseStrings reads text/<lang>/strings.toml: one `"key" = "text"` pair per
// line, keys written as a string or bare.
func ParseStrings(file string, data []byte) (Strings, error) {
	tables, err := parseTOMLWith(data, tomlOptions{quotedKeys: true})
	if err != nil {
		return nil, fileError(file, err)
	}
	if len(tables) > 1 {
		return nil, badAt(file, tables[1].line, "stringstable", "a strings file holds key = \"text\" lines and no table")
	}
	out := Strings{}
	for _, p := range tables[0].pairs {
		if p.val.kind != tomlString {
			return nil, badAt(file, p.line, "muststr", "%s must be a string, not %s", p.key, p.val.kind)
		}
		out[p.key] = p.val.str
	}
	return out, nil
}

// CheckTextKey refuses a name a strings file cannot hold as a key; the
// parser and the editor ask it.
func CheckTextKey(key string) error {
	if key == "" {
		return refuseWords("emptykey", "the key is empty")
	}
	return nil
}

// readHeldStrings reads the strings file at rel into d's text of rel's
// language, the one writeStrings writes.
func readHeldStrings(rel string, src []byte, d *Data) error {
	if !treeMatch(stringsPattern, rel) {
		return refuseWords("kind.notstrings", "%s is not a strings file", rel)
	}
	s, err := ParseStrings(rel, src)
	if err != nil {
		return err
	}
	if d.Strings == nil {
		d.Strings = map[string]Strings{}
	}
	d.Strings[strings.Split(namefold.ModTree(rel), "/")[1]] = s
	return nil
}

// writeStrings is the strings file at rel with its pairs made those d holds
// for rel's language: a kept pair keeps its line, a changed value is
// rewritten in place, a key d lacks leaves with its line, and new keys in
// sorted order take the lines of leaving ones, then follow at the end.
func writeStrings(rel string, source []byte, d Data) ([]byte, error) {
	parts := strings.Split(namefold.ModTree(rel), "/")
	if !treeMatch(stringsPattern, rel) {
		return nil, refuseWords("kind.notstrings", "%s is not a strings file", rel)
	}
	want := d.Strings[parts[1]]
	return writeRowFile(source, want, rowFile[Strings]{
		parse: func(data []byte) (Strings, error) { return ParseStrings(rel, data) },
		rows:  stringsRows,
		wrap: func(err error) error {
			var held *ItemFileError
			if errors.As(err, &held) {
				return err
			}
			return atRow(rel, 0, err)
		},
		write: func(source []byte, _, _ []sourceRow) ([]byte, error) {
			return layStrings(rel, source, want)
		},
	})
}

// stringsRows is the pairs of a strings file as the row shell sees them: one
// unnamed table per key, in key order.
func stringsRows(s Strings) ([]sourceRow, error) {
	out := make([]sourceRow, 0, len(s))
	for _, k := range slices.Sorted(maps.Keys(s)) {
		out = append(out, sourceRow{identity: k, pairs: []missionPair{{k, s[k]}}})
	}
	return out, nil
}

// layStrings is the text of the strings file at rel over source with the
// pairs of want laid as writeStrings states.
func layStrings(rel string, source []byte, want Strings) ([]byte, error) {
	before, err := ParseStrings(rel, source)
	if err != nil {
		return nil, err
	}
	tables, err := parseTOMLWith(source, tomlOptions{quotedKeys: true})
	if err != nil {
		return nil, fileError(rel, err)
	}
	pair := func(key, value, eol string) (string, error) {
		qk, err := writeString(key)
		if err != nil {
			return "", err
		}
		qv, err := writeString(value)
		if err != nil {
			return "", err
		}
		return qk + " = " + qv + eol, nil
	}
	var added []string
	for k := range want {
		if err := CheckTextKey(k); err != nil {
			return nil, atRow(rel, 0, err)
		}
		if _, ok := before[k]; !ok {
			added = append(added, k)
		}
	}
	sort.Strings(added)
	lines := strings.SplitAfter(string(source), "\n")
	for _, p := range tables[0].pairs {
		line, bom := lines[p.line-1], ""
		if p.line == 1 && strings.HasPrefix(line, string(utf8BOM)) {
			bom, line = string(utf8BOM), line[len(utf8BOM):]
		}
		eol := line[len(strings.TrimRight(line, "\r\n")):]
		v, kept := want[p.key]
		switch {
		case kept && v == p.val.str:
		case kept:
			end := strings.IndexByte(line, '=')
			if t := strings.TrimLeft(line, " \t"); t[0] == '"' || t[0] == '\'' {
				_, rest, _ := readString(t)
				end = len(line) - len(rest)
			}
			q, err := writeString(v)
			if err != nil {
				return nil, fileError(rel, fmt.Errorf("line %d: %w", p.line, err))
			}
			if _, err := rewritePair(lines, p.line-1, len(bom)+end, q); err != nil {
				return nil, fileError(rel, fmt.Errorf("line %d: %w", p.line, err))
			}
		case len(added) > 0:
			row, err := pair(added[0], want[added[0]], eol)
			if err != nil {
				return nil, atRow(rel, 0, err)
			}
			lines[p.line-1], added = bom+row, added[1:]
		default:
			lines[p.line-1] = bom
		}
	}
	out := strings.Join(lines, "")
	for _, k := range added {
		if out != "" && !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
		row, err := pair(k, want[k], "\n")
		if err != nil {
			return nil, atRow(rel, 0, err)
		}
		out += row
	}
	return []byte(out), nil
}

// fileError turns a parser error of the form "line N: message" into one that
// names the file.
func fileError(file string, err error) error {
	msg := err.Error()
	var line int
	if n, _ := fmt.Sscanf(msg, "line %d:", &line); n == 1 {
		msg = strings.TrimSpace(msg[strings.Index(msg, ":")+1:])
	}
	held := &ItemFileError{File: file, Line: line, Msg: msg}
	var r *WordRefusal
	if errors.As(err, &r) {
		return Refuse("editor.mod.why.infile", held, file, r)
	}
	return held
}

// LoadStrings reads the strings of lang from the mod at dir, its folder or
// its RES file. A mod without the file has no text in that language.
func LoadStrings(dir, lang string) (Strings, error) {
	file := StringsFile(lang)
	t, err := OpenTree(dir)
	if err != nil {
		return nil, atRow(file, 0, err)
	}
	if _, err := t.Lstat(file); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	data, _, err := t.ReadInside(file)
	if err != nil {
		return nil, atRow(file, 0, err)
	}
	return ParseStrings(file, data)
}

// TextLookup reads the strings a game running in lang uses from the mod folder
// dir and returns the lookup ParseItems takes: the language's own string, else
// the English one.
func TextLookup(dir, lang string) (func(key string) (string, bool), error) {
	return lookupMod(lang, func(l string) (Strings, error) { return LoadStrings(dir, l) })
}

// Lookup is the one text lookup over strings tables in the text/<lang> layout,
// for the engine's own words. load returns the table of one language, nil when
// there is none; a key reads the language's own string, else the English one.
func Lookup(lang string, load func(lang string) (Strings, error)) (func(key string) (string, bool), error) {
	return lookupOrder(languagesFor(lang), load)
}

func languagesFor(lang string) []string {
	if lang == "" || lang == locale.Fallback {
		return []string{locale.Fallback}
	}
	return []string{lang, locale.Fallback}
}

// lookupMod reads a mod's text in the game's language, else English, else any other language.
func lookupMod(lang string, load func(lang string) (Strings, error)) (func(key string) (string, bool), error) {
	order := languagesFor(lang)
	for _, l := range locale.All() {
		if !slices.Contains(order, l.Code) {
			order = append(order, l.Code)
		}
	}
	return lookupOrder(order, load)
}

// lookupOrder reads a key from the first table in order holding a non-empty text.
func lookupOrder(order []string, load func(lang string) (Strings, error)) (func(key string) (string, bool), error) {
	var sets []Strings
	for _, l := range order {
		s, err := load(l)
		if err != nil {
			return nil, err
		}
		sets = append(sets, s)
	}
	return func(key string) (string, bool) {
		held := false
		for _, s := range sets {
			if v, ok := s[key]; ok {
				if v != "" {
					return v, true
				}
				held = true
			}
		}
		return "", held
	}, nil
}

// ParseItems reads data/items.toml of the mod id. text resolves a text key to
// its string in the game's language and reports whether the key exists; lang
// names that language in a refusal. A refusal names the file and the line.
func ParseItems(id, file string, data []byte, text func(key string) (string, bool), lang string) (ItemData, error) {
	return parseItems(id, "", file, data, text, lang)
}

func parseItems(id, dir, file string, data []byte, text func(string) (string, bool), lang string) (ItemData, error) {
	tables, err := rowTables(file, data, "[[item]]", "[[change]]", "[[material]]", "[[weapon]]", "[[treasure]]", "[[thing]]")
	if err != nil {
		return ItemData{}, err
	}
	var out ItemData
	keys := map[string]int{}
	for _, t := range tables {
		if t.array && t.name == "change" {
			c, err := itemChangeFrom(id, file, t)
			if err != nil {
				return ItemData{}, err
			}
			out.Changes = append(out.Changes, c)
			continue
		}
		kind, _ := itemKindOf(t.name)
		row := itemKinds[kind].blank
		row.Mod, row.Dir, row.File, row.Line, row.Kind = id, dir, file, t.line, kind
		r, err := itemRowFrom(row, t, keys, text, lang)
		if err != nil {
			return ItemData{}, err
		}
		out.Rows = append(out.Rows, r)
	}
	return out, nil
}

// itemRowFrom is the one reader of an added row of every kind.
func itemRowFrom(r ItemRow, t tomlTable, keys map[string]int, text func(string) (string, bool), lang string) (ItemRow, error) {
	file, k := r.File, itemKinds[r.Kind]
	bad := func(line int, id, format string, args ...any) error {
		return badAt(file, line, id, format, args...)
	}
	have := map[string]int{}
	for _, p := range t.pairs {
		have[p.key] = p.line
		str := func() (string, error) {
			if k.strict && (p.val.kind != tomlString || strings.TrimSpace(p.val.str) == "") {
				return "", bad(p.line, "nonempty", "%s must be a non-empty string", p.key)
			}
			if p.val.kind != tomlString {
				return "", bad(p.line, "muststr", "%s must be a string, not %s", p.key, p.val.kind)
			}
			return p.val.str, nil
		}
		var err error
		switch {
		case p.key == "name":
			r.NameLine = p.line
			r.NameKey, err = str()
		case p.key == "sprite":
			r.SpriteLine = p.line
			if r.Sprite, err = str(); err == nil {
				_, err = ItemSprite.Check(file, p.line, "sprite", r.Sprite)
			}
		case dollKeyFigure(p.key) >= 0 && (k.table == "item" || k.table == "material" || k.table == "thing"):
			i := dollKeyFigure(p.key)
			r.DollLine[i] = p.line
			if r.Doll[i], err = str(); err == nil {
				_, err = ItemSprite.Check(file, p.line, p.key, r.Doll[i])
			}
		case p.key == "key" && k.keyed:
			if r.Key, err = str(); err == nil && !itemKeyPattern.MatchString(r.Key) {
				err = bad(p.line, "badkey", "key %q must be 1 to 32 of a-z, 0-9 and '_', starting with a letter", r.Key)
			}
		default:
			err = k.field(&r, p, str, bad)
		}
		if err != nil {
			return r, err
		}
	}
	for _, need := range k.required {
		if _, ok := have[need]; !ok {
			return r, bad(t.line, "nofield", "[[%s]] has no %s", t.name, need)
		}
	}
	if k.check != nil {
		if err := k.check(r, bad); err != nil {
			return r, err
		}
	}
	if line, ok := have["anchor"]; ok && r.Layer == "" {
		return r, bad(line, "anchorlayer", "anchor needs layer = \"under\" or \"over\"")
	}
	if r.Layer != "" && r.Anchor == "" {
		r.Anchor, r.AnchorNo = r.Slot, ItemSlots[r.Slot]
	}
	if k.keyed || r.NameKey != "" {
		name, err := itemText(file, r.NameLine, r.NameKey, text, lang)
		if err != nil {
			return r, err
		}
		r.Name = name
	}
	if k.keyed {
		if first, dup := keys[r.Key]; dup {
			return r, bad(t.line, "dupkey", "%q is already used at line %d", r.Key, first)
		}
		keys[r.Key] = t.line
	}
	return r, nil
}

func (r *ItemRow) armourField(p tomlPair, str func() (string, error), bad func(int, string, string, ...any) error) error {
	num := func(max int64) (int32, error) {
		if p.val.kind != tomlInt {
			return 0, bad(p.line, "mustint", "%s must be an integer, not %s", p.key, p.val.kind)
		}
		if p.val.num < 0 || p.val.num > max {
			return 0, bad(p.line, "range", "%s is %d; use %d to %d", p.key, p.val.num, 0, max)
		}
		return int32(p.val.num), nil
	}
	var err error
	switch p.key {
	case "slot":
		if r.Slot, err = str(); err == nil {
			n, ok := ItemSlots[r.Slot]
			if !ok {
				if r.Slot == "weapon" {
					err = bad(p.line, "slotweapon", "slot \"weapon\": a mod cannot add a weapon yet (slots: %s)", strings.Join(ItemSlotNames(), ", "))
				} else {
					err = bad(p.line, "unknownslot", "unknown slot %q (slots: %s)", r.Slot, strings.Join(ItemSlotNames(), ", "))
				}
			}
			r.SlotNo = n
		}
	case "defence":
		r.Defence, err = num(maxItemNumber)
	case "absorption":
		r.Absorption, err = num(maxItemNumber)
	case "weight":
		r.Weight, err = num(maxItemWeight)
	case "price":
		r.Price, err = num(maxItemPrice)
	case "stand-in":
		r.StandInLine = p.line
		if r.StandIn, err = str(); err == nil && strings.TrimSpace(r.StandIn) == "" {
			err = bad(p.line, "nonempty", "%s is empty", "stand-in")
		}
	case "for":
		var who string
		if who, err = str(); err == nil {
			switch who {
			case "any":
				r.Suit = SuitAny
			case "fighter":
				r.Suit = SuitFighter
			case "mage":
				r.Suit = SuitMage
			default:
				err = bad(p.line, "choice", "%s is %q; use %s", "for", who, "any, fighter, mage")
			}
		}
	case "layer":
		r.LayerLine = p.line
		var placement string
		if placement, err = str(); err == nil {
			switch placement {
			case LayerMain:
				r.Layer = ""
			case LayerUnder, LayerOver:
				r.Layer = placement
			default:
				err = bad(p.line, "choice", "%s is %q; use %s", "layer", placement, "under, main, over")
			}
		}
	case "anchor":
		if r.Anchor, err = str(); err == nil {
			n, ok := AnchorSlots[r.Anchor]
			if !ok {
				err = bad(p.line, "unknownanchor", "unknown anchor %q (anchors: %s)", r.Anchor, strings.Join(AnchorSlotNames(), ", "))
			}
			r.AnchorNo = n
		}
	case "figure":
		r.FigureLine = p.line
		if r.Figure, err = str(); err == nil && strings.TrimSpace(r.Figure) == "" {
			err = bad(p.line, "nonempty", "%s is empty", "figure")
		}
	case "shop":
		if p.val.kind != tomlBool {
			err = bad(p.line, "mustbool", "%s must be true or false, not %s", "shop", p.val.kind)
		}
		r.Stock = p.val.flag
	default:
		err = bad(p.line, "unknownkey", "unknown key %q in [[%s]]", p.key, "item")
	}
	return err
}

func itemChangeFrom(id, file string, t tomlTable) (ItemChange, error) {
	bad := func(line int, id, format string, args ...any) error {
		return badAt(file, line, id, format, args...)
	}
	c := ItemChange{Mod: id, File: file, Line: t.line}
	for _, p := range t.pairs {
		var dst **int32
		var max int64
		switch p.key {
		case "item":
			if p.val.kind != tomlString || p.val.str == "" {
				return ItemChange{}, bad(p.line, "changeitem", "item must be the name of a row, as a string")
			}
			c.Item = p.val.str
			continue
		case "off":
			if p.val.kind != tomlBool {
				return ItemChange{}, bad(p.line, "mustbool", "%s must be true or false, not %s", "off", p.val.kind)
			}
			off := p.val.flag
			c.Off = &off
			continue
		case "defence":
			dst, max = &c.Defence, maxItemNumber
		case "absorption":
			dst, max = &c.Absorption, maxItemNumber
		case "weight":
			dst, max = &c.Weight, maxItemWeight
		case "price":
			dst, max = &c.Price, maxItemPrice
		default:
			i := slices.IndexFunc(ChangeParams(), func(wp WeaponParam) bool { return wp.Key == p.key })
			if i < 0 {
				return ItemChange{}, bad(p.line, "unknownkey", "unknown key %q in [[%s]]", p.key, "change")
			}
			v, err := weaponParamValue(ChangeParams()[i], p, bad)
			if err != nil {
				return ItemChange{}, err
			}
			c.Params = append(c.Params, v)
			continue
		}
		if p.val.kind != tomlInt {
			return ItemChange{}, bad(p.line, "mustint", "%s must be an integer, not %s", p.key, p.val.kind)
		}
		if p.val.num < 0 || p.val.num > max {
			return ItemChange{}, bad(p.line, "range", "%s is %d; use %d to %d", p.key, p.val.num, 0, max)
		}
		v := int32(p.val.num)
		*dst = &v
	}
	if c.Item == "" {
		return ItemChange{}, bad(t.line, "nofield", "[[%s]] has no %s", "change", "item")
	}
	if c.Empty() {
		return ItemChange{}, bad(t.line, "changesnothing", "[[%s]] %v changes nothing", "change", c.Item)
	}
	return c, nil
}

// dollKeyPrefix starts the key that gives an item or pair the PNG of its
// figure layer on one figure: doll_mfighter, doll_mmage, doll_ffighter or
// doll_fmage.
const dollKeyPrefix = "doll_"

// DollKey is the key that names the layer picture of DollFigures place i.
func DollKey(i int) string { return dollKeyPrefix + DollFigures[i] }

// dollKeyFigure is the DollFigures place key names a layer picture of, or -1.
func dollKeyFigure(key string) int {
	if fig, ok := strings.CutPrefix(key, dollKeyPrefix); ok {
		return slices.Index(DollFigures, fig)
	}
	return -1
}
