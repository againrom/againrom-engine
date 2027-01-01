package ui

import (
	"againrom/pkg/words"
	"cmp"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// read and set give and take a page of the mod window (W)
// whole, as rows of data. The read is the page's own fields, every row shown
// (ModPageFields), through the one encoder of a page's rows (modPageRows);
// the write goes the host's one page write (WriteModPage), which makes every
// row's edit through the page's own edit as one draft step and one undo step.

// ModPageRow is one row of a write of a page: Key names a row of the page
// as the read gives it ("<kind>.<id>"), or Add the page's add field that
// makes a new row, with Value its value; Fields are set in order, the keys
// after the row key, and Remove removes the row after them.
type ModPageRow struct {
	Key, Add, Value string
	Fields          []ModField
	Remove          bool
	Picks           []ModPick
	Admit           func([]InspectionField, []ModRowKind, string, string, string) (string, error) `json:"-"`
}

// ModPick gives the value of a choice of a write's row at its edit, over
// the page as the write has it then: Field is the row's field ("" for the
// add field), and the choice is the one naming the row Row, or the write's
// row Of (from 1) after the write, or else the one labelled Label.
type ModPick struct {
	Field, Label, Row string
	Of                int
}

// ModPageRows is the optional host seam of read and set.
// ModPageFields is the page of scope as rows read it: its fields, every row
// shown where the page shows one chosen row, and its kinds of row.
// WriteModPage writes the rows of the page of scope as one edit, answering
// each row's key after the write ("" for a row removed). A picture over a
// held file asks and writes nothing unless replace.
type ModPageRows interface {
	ModPageFields(scope string) (fields []InspectionField, kinds []ModRowKind)
	WriteModPage(scope string, rows []ModPageRow, replace bool) ([]string, *InspectionDocument, error)
}

// ModRowKind is a kind of row of a page of W, the shape of its keys: its
// word, the parts of its id (one when 0), the kind of row its key goes on
// from (In: "screen.0.text.1" stands under "screen.0"), and the kind of row
// it stands under by the first part of its id (Of: "offer.3.1.12" under
// "town.3"). Fields, when set, are the fields its keys end in: its id then
// runs to the last part that names one of them, dots and all, as a file's
// path does ("held.files/en/a.txt.drop").
type ModRowKind struct {
	Name, In, Of string
	Parts        int
	Fields       []string
}

// ModRowAt is a key of W split by the kinds of its page: the key of the
// row it is in, that row's kind and id, its family (the row key without
// the id), what follows the row key, and the key of the row it stands
// under ("" for none).
type ModRowAt struct{ Row, Kind, ID, Family, Field, Parent string }

// ModRowOf is the one split of a key of a row of W, "<kind>.<id>.<field>",
// where field may go on with a row of a kind In the row's kind.
func ModRowOf(key string, kinds []ModRowKind) (ModRowAt, bool) {
	var at ModRowAt
	in, rest := "", key
	for rest != "" {
		name, after, _ := strings.Cut(rest, ".")
		k := slices.IndexFunc(kinds, func(k ModRowKind) bool { return k.Name == name && k.In == in })
		if k < 0 {
			break
		}
		n := max(kinds[k].Parts, 1)
		parts := strings.SplitN(after, ".", n+1)
		if fields := kinds[k].Fields; fields != nil {
			n, parts = 1, []string{after}
			if i := strings.LastIndex(after, "."); i >= 0 && slices.Contains(fields, after[i+1:]) {
				parts = []string{after[:i], after[i+1:]}
			}
		}
		if len(parts) < n || slices.Contains(parts[:n], "") {
			break
		}
		next := ModRowAt{Kind: name, ID: strings.Join(parts[:n], "."), Family: name + ".", Parent: at.Row}
		if at.Row != "" {
			next.Family = at.Row + "." + next.Family
		} else if kinds[k].Of != "" {
			next.Parent = kinds[k].Of + "." + parts[0]
		}
		next.Row = next.Family + next.ID
		if len(parts) > n {
			next.Field = parts[n]
		}
		at, in, rest = next, name, next.Field
	}
	return at, at.Row != ""
}

// ModRowKey splits a field key of a row of W, "<kind>.<n>.<field>"; ok is
// whether n is a row number from 0. The caller checks the kind.
func ModRowKey(key string) (kind string, i int, field string, ok bool) {
	kind, id, field, found := ModRowIDs(key, 1)
	i, err := strconv.Atoi(id)
	return kind, i, field, found && err == nil && i >= 0
}

// ModMissionRowTables are the Maps page's tables of rows of a mission,
// each named by the kind its keys begin with ("<table>.<n>.<field>"): the
// party's members, the adjust's entries, then the AutoGetMission variants.
var ModMissionRowTables = [...]string{"party", "adjust", "links"}

// ModMissionRowTable is the table of ModMissionRowTables a field or button
// key of the Maps page belongs to; "" for none.
func ModMissionRowTable(key string) string {
	kind, _, found := strings.Cut(key, ".")
	if found && slices.Contains(ModMissionRowTables[:], kind) {
		return kind
	}
	return ""
}

// ModRowIDs splits a field key of a row of W whose id has parts dotted parts,
// "<kind>.<id>.<field>"; ok is whether the key names a row. The id and the
// field are "" where the key does not reach them, and the caller checks the
// kind and what the id means.
func ModRowIDs(key string, parts int) (kind, id, field string, ok bool) {
	kind, _, _ = strings.Cut(key, ".")
	at, ok := ModRowOf(key, []ModRowKind{{Name: kind, Parts: parts}})
	return kind, at.ID, at.Field, ok
}

// ModRowPage is a page of W read and written whole as rows, its one
// description: its scope, the help of its rows, its add fields, each with
// the help of its value, and the key of its filter field, which its read
// takes as an argument ("" for none). The host writes a page of this table
// through the page's own edits and takes its add fields from here.
type ModRowPage struct {
	Scope, Rows string
	Adds        []ModRowAdd
	Filter      string
}

// Name is the page's name, which addresses use.
func (p ModRowPage) Name() string { return cmp.Or(ModPageName(p.Scope), p.Scope) }

// ModRowAdd is an add field of a page of rows and the help of its value;
// In names the kind of row whose field it is, which adds a row under it
// ("screen.0.addline"), "" for a field of the page.
type ModRowAdd struct{ Key, Help, In string }

// Name is the add field as a write names it.
func (a ModRowAdd) Name() string {
	if a.In == "" {
		return a.Key
	}
	return a.In + ".N." + a.Key
}

const mainHeroHelp = "main_class (0 any, 1 fighter, 2 mage), main_sex (0 any, 1 male, 2 female) of the starting hero"

const adjustNumberHelp = "body, reaction, mind, spirit, blade, axe, bludgeon, pike, shooting (45 sets, >=45 raises to at least 45, +10 adds, -10 subtracts, numbers 1 to 100), " +
	"blade_experience, axe_experience, bludgeon_experience, pike_experience, shooting_experience (+N only, 1 to 2147483647, after the skill, up to the skill limit). " +
	"Mage aliases in order are fire, water, air, earth, astral and fire_experience, water_experience, air_experience, earth_experience, astral_experience. Empty leaves a number unchanged"

// modRowPages are the pages of rows, in tab order.
var modRowPages = []ModRowPage{
	{ModTerrainScope, "ground.GROUP (each ground the mod adds, by its tile group): name, kind (a choice of land kind), state (a line), remove (an action: remove instead); every ground is given, not only the one the page shows pressed",
		[]ModRowAdd{{Key: "newground", Help: "a ground from a png or bmp of the computer: its squares become the ground's strips in the first free tile group"}}, ""},
	{ModCharactersScope, "character.N: name.LANG (every language), face (a choice; 0 keeps the install's), remove (an action: remove instead); join.N: chapter, companion, talk (numbers, or choices when the campaign is built), building and state (lines)",
		[]ModRowAdd{{Key: "new", Help: "a new character from an install one; value is its choice by number or label, as the page's new field lists it (with verbose)"},
			{Key: "change", Help: "a change of an install character; value is its choice by number or label, as the page's change field lists it (with verbose)"},
			{Key: "newjoin", Help: "a join of a free chapter and companion, or of the chapter and companion its value gives, as 40 22"}}, ""},
	{ModAdjustmentsScope, "adjust.KEY.N (adjustment N of mission KEY): character (-1 main hero), " + mainHeroHelp + ", another (add another adjustment for this character), " + adjustNumberHelp + ". Gear fields follow.",
		nil, ""},
	{ModItemsScope, "item.KEY (an armour row the mod adds): name.LANG (every language), slot, stand-in, for, shop (choices), defence, absorption, weight, price, sprite (a png, imported), off (an action: switches the row off or on); weapon.KEY: name.LANG, base (a choice), its numbers (empty: the game's), sprite, off; change.N (by its place in the file): item (a choice), defence, absorption, weight, price (empty: the game's), off; material.N: item, tier, material, allow (choices), name.LANG while allowed, sprite; treasure.KEY: name.LANG, price, sprite, off; thing.KEY: name.LANG, base, tier, material (choices), bonus, spell, power, chance, price, sprite, off; factor.ENTRY (each material and tier of the game, as material-steel or tier-veryrare): price, weight, damage, to-hit, defence, absorption, mana, the factors its items are counted by, each a number such as 0.5, empty for the game's; a material the mod adds is factor.material-own-KEY with name.LANG (its word, or up to four forms parted by |), base (a choice) and remove (an action) beside them",
		[]ModRowAdd{{Key: "new.treasure", Help: "a treasure from a png"}, {Key: "new.thing", Help: "a finished thing: one item with its own magic; no value"},
			{Key: "new.factor", Help: "a material of the mod's own, started from iron; no value"}}, ""},
	{ModPositionsScope, "position.KEY (each position worn things take, the four common ones first): key (of a position the mod adds), name.LANG (both languages), fighter and mage (choices: what the figure draws next, over it), add.item (a choice of a base item: adds an armour row of this position), remove (an action: removes an added position, returns a common one to the game's values)",
		[]ModRowAdd{{Key: "new.position", Help: "a new position; no value"}}, ""},
	{ModSpellsScope, "spell.NAME (each spell of the game and each the mod brings, by its catalog name, as the page shows it chosen): name (of a brought spell), mana, range, radius, duration, area_duration, damage_min and damage_max, book_position, each empty for the game's; icon (a png), cast and burst (a sheet), cast_sound and burst_sound (a wav, of a brought spell), each a file of the computer imported into the mod; othergame (an action: copies the pictures from the other game's install, and brings a spell this game lacks whole), remove (an action: takes a brought spell out of the mod); off (a choice: 1 in the game, 2 off); global.all: the ratios damage_mul, heal_mul, mana_mul, range_mul, radius_mul, duration_mul (n or n/d) and book_size, each empty for the game's",
		nil, ""},
	{ModTownsScope, "town.ID (each town of the game and the mod): name, opens (a choice: the mission after which it opens), x and y (its point on the map), game (a line: the game's own values), off, on and reset (actions: switch the town off, on again, take the mod's change back); offer.TOWN.CHAPTER.NPC (a tavern offer, among its town's rows; a row naming no town stands in town 1; NPC+ORDER a later row): npc, order, more (value: its next row's mission), mission, chapter (choices; mission also takes the key of a mission row of the mod), missionkey (a choice: the mission row of the mod, by its key, the row names its mission by; 0 by its number), talk (a choice: a dialogue of the mod's dialogs/ folder played in place of the talk text, by its name; 0 none; dialogues, read_dialogue and write_dialogue with folder dialogs read and write them), talkopen (window control on the displayed Towns page, excluded from row edits), lasts (main missions the talk and its taken mission stand, 0 until won; empty the original's), town (a choice; 0 names none, which stands in Plagat), talk.LANG (every language; a write changes only that one), drop (an action: removes the mod's offer, switches a game offer off, or on again; remove true presses it); its conditions, among its rows: offer.TOWN.CHAPTER.NPC.when.N (from 1, each condition that must hold): kind (a choice: won, global, chapter, companion, hero; a new kind starts from its first value), then by kind won (a mission), global, globalcmp and globalvalue, chapter and cmp (the main mission and the comparison), companion (a character's key) and in (party or met), or hero (warrior, mage, male, female), remove (an action; remove true presses it); inn.TOPIC.NPC (an offer of a game of inns): npc, topic, kind, town, chapter or stages, from, won and the global conditions, when.N rows as an offer's, talk.LANG, drop; hire.N or hire.N+FROM (a [[hire]] row of the mod, N the hire's number, FROM its first chapter or stage): hire, from, price, level, full, town and open, each as the towns file writes it, empty for not stated; a mod's own hire, 101 to 200, also has character or unit (choices), weapon, shield, armour, wear, pack, figure, recovery, rest, and talk, accept and reject (choices of the mod's dialogues); drop removes the row. A shop's or a school's offer is no row of this page",
		[]ModRowAdd{{Key: "add", Help: "an offer of a character in the first chapter it has none (in a game of inns, an inn offer); value is the character's choice by number or label, as the page's add field lists it (with verbose)"},
			{Key: "add.hire", Help: "a [[hire]] row; value is the hire's number: a free one from 101 to 200 (the field lists it) for a new hire of the mod, one the mod has for a later row, or a hire of the game"},
			{Key: "addwhen", In: "offer", Help: "a condition at the end of a tavern offer's list: add is the offer's key and addwhen, as offer.1.10.5.addwhen; value is the kind (won, global, chapter, companion, hero) by number from 1 or word, which starts from its first value"},
			{Key: "addwhen", In: "inn", Help: "as an offer's addwhen, for an inn offer"}}, ""},
	{ModBodiesScope, "body.N: name, picture and picturelight (a png or 256 sheet), directions (8 or 5), width, height, originx, originy, moveframes, movetime, attackframes, attacktime, idleframes, idletime (a png); class.<Key> (256 sheet: units.reg key), weaponlast (a choice), remove (an action: remove instead); weapon.N: body (a choice)",
		[]ModRowAdd{{Key: "newbody", Help: "a body from a png or 256 sheet of the computer"},
			{Key: "newweapon", Help: "a body for a weapon the game draws with a body; value is the weapon's choice by number or label"}}, ""},
	{ModCompanionsScope, "join.N: chapter, companion, talk (numbers, or choices when the campaign is built), building and state (lines); in a game of inns also topic (as talk), cancel (an action: the campaign's own coming of the pair is taken out; the row keeps chapter and companion) and restore (an action: the cancelled row joins at a talk again)",
		[]ModRowAdd{{Key: "newjoin", Help: "a join of a free chapter and companion, or of the chapter and companion its value gives, as 40 22"}}, ""},
	{ModScreensScope, "screen.N (each screen and menu action, in order): key, kind (info, list, table) and place (a choice of menu), title.LANG and menu.LANG (every language), an action's action (a choice) and confirm.LANG, addline and remove (actions); its body rows, among its rows: screen.N.text.M (a paragraph of an info screen) and screen.N.items.M (a line of a list), each with LANG (every language), screen.N.rows.M (a row of a table) with 0.LANG and 1.LANG (label and value); a body row is removed by remove true, the last one of a screen is refused",
		[]ModRowAdd{{Key: "newscreen", Help: "an information screen in the main menu; no value"},
			{Key: "newaction", Help: "a menu action of the first action no screen holds; no value"},
			{Key: "addline", In: "screen", Help: "a body row at the end of a screen: add is the screen's key and addline, as screen.0.addline; no value"}}, ""},
	{ModSettingsScope, "setting.N: label.LANG (every language), type (0 number, 1 yes or no, 2 choice), default, min and max (a number setting), choices (a choice setting: names by commas)",
		[]ModRowAdd{{Key: "newsetting", Help: "a number setting labelled in each language; no value"}}, ""},
	{ModSpeakersScope, "speaker.N: name, picture (a png of the computer, imported into the mod), file and bound (lines); a speaker that is off shows only state",
		[]ModRowAdd{{Key: "newspeaker", Help: "a speaker named New speaker; value is its png of the computer, imported into the mod"}}, ""},
	{ModGlobalsScope, "global.N: name, initial, note (in the page's language), id and users (lines)",
		[]ModRowAdd{{Key: GlobalNewKey, Help: "a global of the first free number, called global<number>; no value"}}, ""},
	{ModDollsScope, "doll.N: figure (mfighter, mmage, ffighter, fmage or 1 to 4), face (64 to 127), picture (a png of the computer, imported into the mod), file (line), remove",
		[]ModRowAdd{{Key: "newdoll", Help: "a doll of the first figure at its first free face; value is its 160x240 png of the computer, imported into the mod"}}, ""},
	{ModDocumentsScope, "register.N: name, icon (a png path; empty: stock), id, users, addtext, addpicture (a png path), remove; register.N.entry.M: text or picture (a png path), users, remove",
		[]ModRowAdd{{Key: DocumentNewKey, Help: "a register of the first free number; no value"}}, ""},
	{ModStructuresScope, "structure.N: name, height, health, hover (1 or 0), picture, destroyed, info (png paths), key and file lines, remove (a placed class asks)",
		[]ModRowAdd{{Key: "newstructure", Help: "a class made from a png of the computer; value is its path"}}, ""},
	{ModCreaturesScope, "creature.N: name, weapon, spells (names with commas), skillfire, skillwater, skillair, skillearth, skillastral, body, reaction, mind, spirit, health, mana, speed, sight, damagemin, damagemax, tohit, defence and the other figures of a units row (empty: the game's starting value), key line, remove (a placed creature asks); otherset (an action: takes the other game's set of creatures)",
		nil, ""},
	{ModObjectsScope, "object.N: name, tree (1 lists it under Trees, 0 under Objects), picture (a png path), key and file lines, remove (a placed class asks)",
		[]ModRowAdd{{Key: "newobject", Help: "a class made from a png of the computer; value is its path"}}, ""},
	{ModFilesScope, "install.PATH (each install file the page lists by its filter, at most 40, PATH as the install names it): a field for each language folder, common, en and ru, each a file of the computer imported into the mod as the replacement of PATH in that folder (its help names the file the mod holds there); held.FILE (each file the mod holds under files/, FILE its path in the mod): drop (an action that takes the file out of the mod; remove true presses it). A file the mod holds already is replaced only through set, which asks first",
		nil, FilesFilterKey},
}

// ModRowCopy is how a copy of rows makes a row of kind Kind: by add field
// Add ("" for a row every mod shows, written in place) valued by field
// From, or by the values of the fields Named, a space between them, which the
// row then takes at once; named by field Key ("" when the page makes its key); Pictures take
// a file, Texts hold a text in every language. Carried lines are copied,
// Shown lines and actions hold nothing, a row showing Off is copied off
// by OffPress (one in place switched on by OnPress); any other refuses.
type ModRowCopy struct {
	Kind, Add, From, Key   string
	Named                  []string
	Pictures, Texts        []string
	Carried, Shown         []string
	Off, OffPress, OnPress string
}

// itemShown are the lines and actions of an item row that hold nothing.
var itemShown = []string{"look", "off", "remove", "for"}

// modRowCopies are the kinds copy takes by page scope, in the
// order they are written: a kind after the kinds its choices name.
var modRowCopies = map[string][]ModRowCopy{
	ModItemsScope: {{Kind: "treasure", Add: "new.treasure", From: "sprite", Pictures: []string{"sprite"}, Texts: []string{"name"}, Shown: itemShown, Off: "state", OffPress: "off"}},
	ModSpellsScope: {{Kind: "spell", Pictures: []string{"icon", "cast", "burst", "cast_sound", "burst_sound"}, Carried: []string{"cast_row", "burst_row", "imported"}, Shown: []string{"icon.look", "othergame", "remove", "table", "damage_offset", "damage_step", "damage_cap", "damage_tables", "damage_result"}},
		{Kind: "global"}},
	ModTownsScope: {{Kind: "town", Shown: []string{"game", "off", "reset"}, Off: "on", OffPress: "off", OnPress: "on"}},
	ModBodiesScope: {{Kind: "body", Add: "newbody", From: "picture", Key: "name", Pictures: []string{"picture", "picturelight"},
		Carried: []string{"moveticks", "attackticks", "idleticks"}, Shown: []string{"state", "remove"}}},
	ModCompanionsScope: {{Kind: "join", Add: "newjoin", Named: []string{"chapter", "companion"}, Shown: []string{"building", "state", "remove", "cancelled", "cancel"}, Off: "restore", OffPress: "cancel"}},
	ModSettingsScope:   {{Kind: "setting", Add: "newsetting", Texts: []string{"label"}, Shown: []string{"remove"}}},
	ModSpeakersScope:   {{Kind: "speaker", Add: "newspeaker", From: "file", Pictures: []string{"file", "picture"}, Shown: []string{"remove"}}},
	ModDollsScope:      {{Kind: "doll", Add: "newdoll", From: "file", Pictures: []string{"file", "picture"}, Shown: []string{"remove"}}},
	ModGlobalsScope:    {{Kind: "global", Add: GlobalNewKey, Key: "name", Shown: []string{"id", "users", "remove"}}},
}

// FilesFilterKey is the files page's filter field, which narrows the
// install files it lists.
const FilesFilterKey = "filter"

// ModRowPageOf is the page of rows of scope; false when W writes no page
// of scope whole.
func ModRowPageOf(scope string) (ModRowPage, bool) {
	i := slices.IndexFunc(modRowPages, func(p ModRowPage) bool { return p.Scope == scope })
	if i < 0 {
		return ModRowPage{}, false
	}
	return modRowPages[i], true
}

// modPageField is a field of a page as data: the key after its row's key,
// the page's field, and the value the read gives.
type modPageField struct {
	key   string
	f     InspectionField
	value string
}

// modPageRow is one row of a page: its key "<kind>.<id>", its group (the
// name the page shows over the row), its fields in the page's order and the
// rows that stand under it.
type modPageRow struct {
	key, group string
	fields     []modPageField
	rows       []modPageRow
}

// modPageRows is the one encoder of a page's fields as rows: a field whose
// key is a row's key and rest (ModRowOf over the page's kinds) stands in
// that row as rest, any other field is the page's own (its add fields and
// lines); a row stands under the row it names as its parent, when the page
// shows that row. A text in one language that holds every language (Langs)
// stands as one field a language, rest ending ".<lang>".
func modPageRows(fields []InspectionField, kinds []ModRowKind) (page []modPageField, rows []modPageRow) {
	at := map[string]int{}
	var flat []modPageRow
	var parents []string
	for _, f := range fields {
		r, ok := ModRowOf(f.Key, kinds)
		if !ok || r.Field == "" {
			page = append(page, pageFieldsOf(f.Key, f)...)
			continue
		}
		i, seen := at[r.Row]
		if !seen {
			i, at[r.Row] = len(flat), len(flat)
			flat = append(flat, modPageRow{key: r.Row, group: f.Group})
			parents = append(parents, r.Parent)
		}
		flat[i].fields = append(flat[i].fields, pageFieldsOf(r.Field, f)...)
	}
	under := make([][]int, len(flat))
	var top []int
	for i, p := range parents {
		if j, ok := at[p]; ok && j != i {
			under[j] = append(under[j], i)
		} else {
			top = append(top, i)
		}
	}
	var tree func(i int) modPageRow
	tree = func(i int) modPageRow {
		r := flat[i]
		for _, j := range under[i] {
			r.rows = append(r.rows, tree(j))
		}
		return r
	}
	for _, i := range top {
		rows = append(rows, tree(i))
	}
	return page, rows
}

// everyRow is rows and the rows under them, each after its parent.
func everyRow(rows []modPageRow) []modPageRow {
	var out []modPageRow
	for _, r := range rows {
		out = append(append(out, r), everyRow(r.rows)...)
	}
	return out
}

// pageFieldsOf is field f under key, one field a language when f holds a
// text in every language.
func pageFieldsOf(key string, f InspectionField) []modPageField {
	base, own := "", ""
	for l := range f.Langs {
		if b, ok := strings.CutSuffix("."+key, "."+l); ok {
			base, own = b, l
		}
	}
	if own == "" {
		return []modPageField{{key, f, modFieldValue(f)}}
	}
	var out []modPageField
	for _, l := range slices.Sorted(maps.Keys(f.Langs)) {
		out = append(out, modPageField{strings.TrimPrefix(base+"."+l, "."), f, f.Langs[l]})
	}
	return out
}

// modPageRead is the page of scope as rows, from the host's page read.
func (e *MapEditor) modPageRead(scope string) (page []modPageField, rows []modPageRow, err error) {
	if _, err := e.modScope(scope); err != nil {
		return nil, nil, err
	}
	host, ok := Seam[ModPageRows](e.modEdits())
	if !ok {
		return nil, nil, errNoEditHost
	}
	fields, kinds := host.ModPageFields(scope)
	page, rows = modPageRows(fields, kinds)
	return page, rows, nil
}

// modPageWrite is a write of the page of scope; retry is what a refusal
// over a held file says to do ("" for set's words).
type modPageWrite struct {
	scope, name, base string
	rows              []ModPageRow
	confirmed         bool
	retry             string
}

func admitRowKey(seen map[string]bool, key string) error {
	if key != "" {
		if seen[key] {
			return words.Refuse("editor.refusal.row_named_twice", key)
		}
		seen[key] = true
	}
	return nil
}

// decodeWritePage checks rows against the page as the read gives it: a row
// key once. Admit checks the add control and each row field
// against the draft at its edit, after earlier choices have taken effect.
func (e *MapEditor) decodeWritePage(p ModRowPage, a modPageWrite) (modPageWrite, error) {
	scope, name := p.Scope, p.Name()
	_, tree, err := e.modPageRead(scope)
	if err != nil {
		return modPageWrite{}, err
	}
	rows := everyRow(tree)
	seen := map[string]bool{}
	for i := range a.rows {
		r := &a.rows[i]
		switch {
		case (r.Key == "") == (r.Add == ""):
			return modPageWrite{}, words.Refuse("editor.refusal.row_names_key_row", i+1)
		case r.Add != "" && r.Remove:
			return modPageWrite{}, words.Refuse("editor.refusal.new_row_removed_call", i+1, r.Add)
		case r.Key != "" && r.Value != "":
			return modPageWrite{}, words.Refuse("editor.refusal.row_takes_no_value", r.Key)
		}
		if err := admitRowKey(seen, r.Key); err != nil {
			return modPageWrite{}, err
		}
		if r.Key != "" && !slices.ContainsFunc(rows, func(row modPageRow) bool { return row.key == r.Key }) {
			return modPageWrite{}, missingRow(a.base, r.Key, rows)
		}
		if slices.ContainsFunc(r.Fields, func(f ModField) bool { return f.Key == "remove" }) {
			return modPageWrite{}, words.Refuse("editor.refusal.remove_row_button_remove")
		}
		r.Admit = func(fields []InspectionField, kinds []ModRowKind, key, field, value string) (string, error) {
			rowKey := strings.TrimSuffix(key, "."+field)
			for _, f := range fields {
				if field == "" {
					if f.Key == key {
						return e.admitModField(f, scope, key, value)
					}
					continue
				}
				if !strings.HasPrefix(f.Key, rowKey+".") {
					continue
				}
				at, ok := ModRowOf(f.Key, kinds)
				if !ok || at.Row != rowKey {
					continue
				}
				for _, part := range pageFieldsOf(at.Field, f) {
					if part.key == field {
						return e.admitModField(f, scope, key, value)
					}
				}
			}
			if field == "" {
				return value, words.Refuse("editor.refusal.has_no_field_button", scope, key)
			}
			return value, words.Refuse("editor.refusal.row_page_has_no", rowKey, name, field, name)
		}
	}
	a.scope, a.name = scope, name
	if a.confirmed && !e.confirmedFor("set", a.base, ModAssetReplaceKey, "", a.rows...) {
		return modPageWrite{}, words.Refuse("editor.mod.noquestion")
	}
	return a, nil
}

// commandWritePage writes the rows through the host's page write as one
// edit of W and shows W again; W opens when it is not shown. A held-file
// question is put to W as set puts it; confirmed answers it.
func (e *MapEditor) commandWritePage(a modPageWrite) (editorChange, error) {
	if err := e.checkModInput(); err != nil {
		return editorChange{}, err
	}
	if err := e.openModWindow(); err != nil {
		return editorChange{}, err
	}
	host, ok := Seam[ModPageRows](e.modEdits())
	if !ok {
		return editorChange{}, errNoEditHost
	}
	before := e.doc
	keys, next, err := host.WriteModPage(a.scope, a.rows, a.confirmed)
	var ask *WorkspaceConfirmation
	if errors.As(err, &ask) {
		e.askModQuestion(ask, "")
		e.modConfirmRows, e.modConfirmScope = a.rows, a.base
		retry := cmp.Or(a.retry, "set changed nothing; call it again with the same rows and confirmed true to replace")
		return editorChange{}, words.Refuse("editor.refusal.at", e.mcpDisplay(ask.Message), retry)
	}
	if err != nil {
		return editorChange{}, err
	}
	e.modConfirm, e.modStatus = "", ""
	e.modConfirmRows, e.modConfirmScope = nil, ""
	if next != nil && e.doc != nil {
		_ = e.adoptEdit(next, nil)
	}
	e.dropObject()
	e.loadObject()
	e.objectSpec()
	addresses := make([]string, len(keys))
	for i, key := range keys {
		if key != "" {
			addresses[i] = cmp.Or(a.base, "mod/"+a.name) + "/" + escapeSegment(key)
		}
	}
	return editorChange{doc: changedDoc(before, e.doc), detail: map[string]any{"page": a.name, "rows": keys, "addresses": addresses}}, nil
}
