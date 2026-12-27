package ui

import (
	"againrom/pkg/words"
	"cmp"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// read_<page> and write_<page> give and take a page of the mod window (W)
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
}

// ModPick gives the value of a choice of a write's row at its edit, over
// the page as the write has it then: Field is the row's field ("" for the
// add field), and the choice is the one naming the row Row, or the write's
// row Of (from 1) after the write, or else the one labelled Label.
type ModPick struct {
	Field, Label, Row string
	Of                int
}

// ModPageRows is the optional host seam of read_<page> and write_<page>.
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

// Name is the page's name, which mod_page and its tools use.
func (p ModRowPage) Name() string {
	for _, s := range modScopePages {
		if s.scope == p.Scope {
			return modPageWords[s.page].name
		}
	}
	return p.Scope
}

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

// modPagesWithoutTools are the scopes of the pages with no read_ and write_
// tool of their own (they would pass the tool list's size bound): mod_page
// and set_mod_field with the scope reach them.
var modPagesWithoutTools = []string{ModAdjustmentsScope, ModObjectsScope, ModCreaturesScope}

// modRowPages are the pages of rows, in tab order.
var modRowPages = []ModRowPage{
	{ModTerrainScope, "ground.GROUP (each ground the mod adds, by its tile group): name, kind (a choice of land kind), state (a line), remove (an action: remove instead); every ground is given, not only the one the page shows pressed",
		[]ModRowAdd{{Key: "newground", Help: "a ground from a png or bmp of the computer: its squares become the ground's strips in the first free tile group"}}, ""},
	{ModCharactersScope, "character.N: name.LANG (every language), face (a choice; 0 keeps the install's), remove (an action: remove instead); join.N: chapter, companion, talk (numbers, or choices when the campaign is built), building and state (lines)",
		[]ModRowAdd{{Key: "new", Help: "a new character from an install one; value is its choice by number or label, as the page's new field lists it (with verbose)"},
			{Key: "change", Help: "a change of an install character; value is its choice by number or label, as the page's change field lists it (with verbose)"},
			{Key: "newjoin", Help: "a join of a free chapter and companion; no value"}}, ""},
	{ModAdjustmentsScope, "adjust.KEY.N (adjustment N of mission KEY): character (-1 main hero), the statistics and skills, the gear",
		nil, ""},
	{ModItemsScope, "item.KEY (an armour row the mod adds): name.LANG (every language), slot, stand-in, for, shop (choices), defence, absorption, weight, price, sprite (a png, imported), off (an action: switches the row off or on); weapon.KEY: name.LANG, base (a choice), its numbers (empty: the game's), sprite, off; change.N (by its place in the file): item (a choice), defence, absorption, weight, price (empty: the game's), off; material.N: item, tier, material, allow (choices), name.LANG while allowed, sprite; treasure.KEY: name.LANG, price, sprite, off; thing.KEY: name.LANG, base, tier, material (choices), bonus, spell, power, chance, price, sprite, off; factor.ENTRY (each material and tier of the game, as material-steel or tier-veryrare): price, weight, damage, to-hit, defence, absorption, mana, the factors its items are counted by, each a number such as 0.5, empty for the game's; a material the mod adds is factor.material-own-KEY with name.LANG (its word, or up to four forms parted by |), base (a choice) and remove (an action) beside them",
		[]ModRowAdd{{Key: "new.treasure", Help: "a treasure from a png"}, {Key: "new.thing", Help: "a finished thing: one item with its own magic; no value"},
			{Key: "new.factor", Help: "a material of the mod's own, started from iron; no value"}}, ""},
	{ModSpellsScope, "spell.NAME (each spell of the game and each the mod brings, by its catalog name, as the page shows it chosen): name (of a brought spell), mana, range, radius, duration, area_duration, damage_min and damage_max, book_position, each empty for the game's; icon (a png), cast and burst (a sheet), cast_sound and burst_sound (a wav, of a brought spell), each a file of the computer imported into the mod; othergame (an action: copies the pictures from the other game's install, and brings a spell this game lacks whole), remove (an action: takes a brought spell out of the mod); off (a choice: 1 in the game, 2 off); global.all: the ratios damage_mul, heal_mul, mana_mul, range_mul, radius_mul, duration_mul (n or n/d) and book_size, each empty for the game's",
		nil, ""},
	{ModTownsScope, "town.ID (each town of the game and the mod): name, opens (a choice: the mission after which it opens), x and y (its point on the map), game (a line: the game's own values), off, on and reset (actions: switch the town off, on again, take the mod's change back); offer.TOWN.CHAPTER.NPC (a tavern offer, among its town's rows; a row naming no town stands in town 1; NPC+ORDER a later row): npc, order, more (value: its next row's mission), mission, chapter (choices; mission also takes the key of a mission row of the mod), missionkey (a choice: the mission row of the mod, by its key, the row names its mission by; 0 by its number), talk (a choice: a dialogue of the mod's dialogs/ folder played in place of the talk text, by its name; 0 none; dialogues, read_dialogue and write_dialogue with folder dialogs read and write them), talkopen (an action: opens the talk), lasts (main missions the talk and its taken mission stand, 0 until won; empty the original's), town (a choice; 0 names none, which stands in Plagat), talk.LANG (every language; a write changes only that one), drop (an action: removes the mod's offer, switches a game offer off, or on again; remove true presses it); its conditions, among its rows: offer.TOWN.CHAPTER.NPC.when.N (from 1, each condition that must hold): kind (a choice: won, global, chapter, companion, hero; a new kind starts from its first value), then by kind won (a mission), global, globalcmp and globalvalue, chapter and cmp (the main mission and the comparison), companion (a character's key) and in (party or met), or hero (warrior, mage, male, female), remove (an action; remove true presses it); inn.TOPIC.NPC (an offer of a game of inns): npc, topic, kind, town, chapter or stages, from, won and the global conditions, when.N rows as an offer's, talk.LANG, drop. A shop's or a school's offer is no row of this page",
		[]ModRowAdd{{Key: "add", Help: "an offer of a character in the first chapter it has none (in a game of inns, an inn offer); value is the character's choice by number or label, as the page's add field lists it (with verbose)"},
			{Key: "addwhen", In: "offer", Help: "a condition at the end of a tavern offer's list: add is the offer's key and addwhen, as offer.1.10.5.addwhen; value is the kind (won, global, chapter, companion, hero) by number from 1 or word, which starts from its first value"},
			{Key: "addwhen", In: "inn", Help: "as an offer's addwhen, for an inn offer"}}, ""},
	{ModBodiesScope, "body.N: name, picture and picturelight (a png or 256 sheet), directions (8 or 5), width, height, originx, originy, moveframes, movetime, attackframes, attacktime, idleframes, idletime (a png); class.<Key> (256 sheet: units.reg key), weaponlast (a choice), remove (an action: remove instead); weapon.N: body (a choice)",
		[]ModRowAdd{{Key: "newbody", Help: "a body from a png or 256 sheet of the computer"},
			{Key: "newweapon", Help: "a body for a weapon the game draws with a body; value is the weapon's choice by number or label"}}, ""},
	{ModCompanionsScope, "join.N: chapter, companion, talk (numbers, or choices when the campaign is built), building and state (lines)",
		[]ModRowAdd{{Key: "newjoin", Help: "a join of a free chapter and companion; no value"}}, ""},
	{ModScreensScope, "screen.N (each screen and menu action, in order): key, kind (info, list, table) and place (a choice of menu), title.LANG and menu.LANG (every language), an action's action (a choice) and confirm.LANG, addline and remove (actions); its body rows, among its rows: screen.N.text.M (a paragraph of an info screen) and screen.N.items.M (a line of a list), each with LANG (every language), screen.N.rows.M (a row of a table) with 0.LANG and 1.LANG (label and value); a body row is removed by remove true, the last one of a screen is refused",
		[]ModRowAdd{{Key: "newscreen", Help: "an information screen in the first menu with a free slot; no value"},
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
	{ModFilesScope, "install.PATH (each install file the page lists by its filter, at most 40, PATH as the install names it): a field for each language folder, common, en and ru, each a file of the computer imported into the mod as the replacement of PATH in that folder (its help names the file the mod holds there); held.FILE (each file the mod holds under files/, FILE its path in the mod): drop (an action that takes the file out of the mod; remove true presses it). A file the mod holds already is replaced only through set_mod_field, which asks first",
		nil, FilesFilterKey},
}

// ModRowCopy is how import_mod_rows makes a row of kind Kind: by add field
// Add ("" for a row every mod shows, written in place) valued by field
// From, named by field Key ("" when the page makes its key); Pictures take
// a file, Texts hold a text in every language. Carried lines are copied,
// Shown lines and actions hold nothing, a row showing Off is copied off
// by OffPress (one in place switched on by OnPress); any other refuses.
type ModRowCopy struct {
	Kind, Add, From, Key   string
	Pictures, Texts        []string
	Carried, Shown         []string
	Off, OffPress, OnPress string
}

// itemShown are the lines and actions of an item row that hold nothing.
var itemShown = []string{"look", "off", "remove", "for"}

// modRowCopies are the kinds import_mod_rows copies by page scope, in the
// order they are written: a kind after the kinds its choices name.
var modRowCopies = map[string][]ModRowCopy{
	ModItemsScope: {{Kind: "treasure", Add: "new.treasure", From: "sprite", Pictures: []string{"sprite"}, Texts: []string{"name"}, Shown: itemShown, Off: "state", OffPress: "off"}},
	ModSpellsScope: {{Kind: "spell", Pictures: []string{"icon", "cast", "burst", "cast_sound", "burst_sound"}, Carried: []string{"cast_row", "burst_row", "imported"}, Shown: []string{"icon.look", "othergame", "remove", "table", "damage_offset", "damage_step", "damage_cap", "damage_tables", "damage_result"}},
		{Kind: "global"}},
	ModTownsScope: {{Kind: "town", Shown: []string{"game", "off", "reset"}, Off: "on", OffPress: "off", OnPress: "on"}},
	ModBodiesScope: {{Kind: "body", Add: "newbody", From: "picture", Key: "name", Pictures: []string{"picture", "picturelight"},
		Carried: []string{"moveticks", "attackticks", "idleticks"}, Shown: []string{"state", "remove"}}},
	ModCompanionsScope: {{Kind: "join", Add: "newjoin", Shown: []string{"building", "state", "remove"}}},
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

// addHelp is the help of the add fields of p.
func (p ModRowPage) addHelp() string {
	if len(p.Adds) == 0 {
		return "the page adds no rows"
	}
	var out []string
	for _, a := range p.Adds {
		out = append(out, a.Name()+": "+a.Help)
	}
	return strings.Join(out, "; ")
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

// modPageReaders are the read_<page> rows of the readers.
func modPageReaders() []editorReader {
	var out []editorReader
	for _, p := range modRowPages {
		if slices.Contains(modPagesWithoutTools, p.Scope) {
			continue
		}
		args := []commandArg{opt("verbose", boolArg("List every field's choices; default false, a field of more than 32 choices is named under choices_omitted"))}
		if p.Filter != "" {
			args = append(args, opt("filter", textArg("Set the page's filter field first, as the page's own filter is set; it stays the page's filter, which write_"+p.Name()+" and set_mod_field "+p.Scope+" then see. Empty lists the page unfiltered; none keeps the filter the page holds")))
		}
		out = append(out, editorReader{name: "read_" + p.Name(),
			help: "The " + p.Name() + " page of the mod window (W) whole: fields are the page's own (its add fields and lines), rows are its rows in order, each with its key, which write_" + p.Name() + " takes, its group (the name over the row), its fields, each with the key after the row's key, label, kind (text, number, choice, line, action), value, choice, enabled, help, pick and choices, and rows: the rows that stand under it, each a row of its own key; a text in one language is given in every language. Rows: " + p.Rows,
			args: args,
			read: func(e *MapEditor, raw json.RawMessage) (any, error) { return e.readModPage(p, raw) }})
	}
	return out
}

// modPageCommands are the write_<page> rows of the command table.
func modPageCommands() []editorCommand {
	var out []editorCommand
	for _, p := range modRowPages {
		if slices.Contains(modPagesWithoutTools, p.Scope) {
			continue
		}
		row := map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
			"key":    textArg("A row's key, as read_" + p.Name() + " lists it; none for a new row"),
			"add":    textArg("For a new row, the page's add field, or for a row under a row that row's add field after its key: " + p.addHelp()),
			"value":  textArg("The add field's value"),
			"fields": modFieldsArg("The row's fields in the order they are set: each key after the row's key, and value; a choice by its number or label, a picture by the path of a file of the computer"),
			"remove": boolArg("Remove the row after its fields, as its remove button does")}}
		out = append(out, windowCommand("write_"+p.Name(), "Write rows of the "+p.Name()+" page of the mod window (W) as one edit and one undo step: rows named by key change their fields and are removed, rows with add are new; edits go the page's own route, new rows first, then the rows from the last up, a row under another by its own key before that row. A picture or file is imported into the mod in the same edit; one over a file the mod holds already writes nothing and reports the file: the same call with confirmed true replaces it. A row or field the page refuses is refused in its words and the call changes nothing. The result's rows are each row's key after the write, empty for a removed row. Rows: "+p.Rows,
			[]commandArg{req("rows", map[string]any{"type": "array", "minItems": 1, "description": "The rows to write", "items": row}),
				opt("confirmed", boolArg("Answer yes to the question the last call of this tool asked about a file the mod holds; the rows are the same"))},
			func(e *MapEditor, raw json.RawMessage) (modPageWrite, error) { return e.decodeWritePage(p, raw) },
			(*MapEditor).commandWritePage))
	}
	return append(out, importModRowsCommand())
}

// readModPage is read_<page> of p; a filter given is set first through the
// command table's set of the page's filter field, which narrows what the
// page lists and writes nothing of the mod.
func (e *MapEditor) readModPage(p ModRowPage, raw json.RawMessage) (any, error) {
	a, err := decodeArgs[struct {
		Verbose bool
		Filter  *string
	}](raw, editorCommandArgs("read_"+p.Name()))
	if err != nil {
		return nil, err
	}
	scope := p.Scope
	if a.Filter != nil {
		if _, err := e.modScope(scope); err != nil {
			return nil, err
		}
		if _, err := e.commandSetMapField(mapField{Scope: scope, Key: p.Filter, Value: *a.Filter}); err != nil {
			return nil, err
		}
	}
	page, rows, err := e.modPageRead(scope)
	if err != nil {
		return nil, err
	}
	omitted := map[string]int{}
	state := func(prefix string, list []modPageField) []windowFieldState {
		out := []windowFieldState{}
		for _, f := range list {
			s := e.fieldState(f.f, f.key, f.value, true)
			s.Group = ""
			if n := cutChoices(&s.Choices, a.Verbose); n > 0 {
				omitted[prefix+f.key] = n
			}
			out = append(out, s)
		}
		return out
	}
	var data func(rows []modPageRow) []map[string]any
	data = func(rows []modPageRow) []map[string]any {
		out := []map[string]any{}
		for _, r := range rows {
			row := map[string]any{"key": r.key, "group": e.mcpDisplay(r.group), "fields": state(r.key+".", r.fields)}
			if len(r.rows) > 0 {
				row["rows"] = data(r.rows)
			}
			out = append(out, row)
		}
		return out
	}
	out := map[string]any{"page": p.Name(), "fields": state("", page), "rows": data(rows)}
	if len(omitted) > 0 {
		out["choices_omitted"] = omitted
	}
	if _, ok := e.modPending(); ok {
		out["asks"] = e.modAsks("")
	}
	return out, nil
}

// modPageWrite is a write of the page of scope; retry is what a refusal
// over a held file says to do ("" for write_<page>'s words).
type modPageWrite struct {
	scope, name string
	rows        []ModPageRow
	confirmed   bool
	retry       string
}

// decodeWritePage checks rows against the page as the read gives it: a row
// key the page shows, once; a field of the row, and a new row's add field,
// through the check set_mod_field makes (admitModField). A new row's fields
// go to the page as given, which refuses them in its words.
func (e *MapEditor) decodeWritePage(p ModRowPage, raw json.RawMessage) (modPageWrite, error) {
	scope, name := p.Scope, p.Name()
	a, err := decodeArgs[struct {
		Rows      []ModPageRow
		Confirmed bool
	}](raw, editorCommandArgs("write_"+name))
	if err != nil {
		return modPageWrite{}, err
	}
	if a.Confirmed && !e.confirmedFor("import_mod_asset", "", "", "") {
		return modPageWrite{}, words.Refuse("editor.mod.noquestion")
	}
	page, tree, err := e.modPageRead(scope)
	if err != nil {
		return modPageWrite{}, err
	}
	rows := everyRow(tree)
	seen := map[string]bool{}
	for i := range a.Rows {
		r := &a.Rows[i]
		switch {
		case (r.Key == "") == (r.Add == ""):
			return modPageWrite{}, words.Refuse("editor.refusal.row_names_key_row", i+1)
		case r.Add != "" && r.Remove:
			return modPageWrite{}, words.Refuse("editor.refusal.new_row_removed_call", i+1, r.Add)
		case r.Key != "" && r.Value != "":
			return modPageWrite{}, words.Refuse("editor.refusal.row_takes_no_value", r.Key)
		case seen[r.Key]:
			return modPageWrite{}, words.Refuse("editor.refusal.row_named_twice", r.Key)
		}
		seen[r.Key] = r.Key != ""
		if r.Add != "" {
			add := slices.IndexFunc(page, func(f modPageField) bool { return f.key == r.Add })
			fields := page
			for _, o := range rows {
				if f, ok := strings.CutPrefix(r.Add, o.key+"."); ok && add < 0 {
					fields = o.fields
					add = slices.IndexFunc(fields, func(g modPageField) bool { return g.key == f })
				}
			}
			if add >= 0 {
				if r.Value, err = e.admitModField(fields[add].f, scope, r.Add, r.Value); err != nil {
					return modPageWrite{}, err
				}
			}
		}
		var row *modPageRow
		if r.Key != "" {
			k := slices.IndexFunc(rows, func(o modPageRow) bool { return o.key == r.Key })
			if k < 0 {
				return modPageWrite{}, words.Refuse("editor.refusal.page_has_no_row_read", name, r.Key, name)
			}
			row = &rows[k]
		}
		for j := range r.Fields {
			f := &r.Fields[j]
			if f.Key == "remove" {
				return modPageWrite{}, words.Refuse("editor.refusal.remove_row_button_remove")
			}
			if row == nil {
				continue
			}
			k := slices.IndexFunc(row.fields, func(o modPageField) bool { return o.key == f.Key })
			if k < 0 {
				return modPageWrite{}, words.Refuse("editor.refusal.row_page_has_no", r.Key, name, f.Key, name)
			}
			if f.Value, err = e.admitModField(row.fields[k].f, scope, r.Key+"."+f.Key, f.Value); err != nil {
				return modPageWrite{}, err
			}
		}
	}
	return modPageWrite{scope: scope, name: name, rows: a.Rows, confirmed: a.Confirmed}, nil
}

// commandWritePage writes the rows through the host's page write as one
// edit of W and shows W again; W opens when it is not shown. A held-file
// question is put to W as set_mod_field puts it; confirmed answers it.
func (e *MapEditor) commandWritePage(a modPageWrite) (editorChange, error) {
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
		retry := cmp.Or(a.retry, "write_"+a.name+" changed nothing; call it again with the same rows and confirmed true to replace")
		return editorChange{}, words.Refuse("editor.refusal.at", e.mcpDisplay(ask.Message), retry)
	}
	if err != nil {
		return editorChange{}, err
	}
	e.modConfirm, e.modStatus = "", ""
	if next != nil && e.doc != nil {
		_ = e.adoptEdit(next, nil)
	}
	e.dropObject()
	e.loadObject()
	e.objectSpec()
	return editorChange{doc: changedDoc(before, e.doc), detail: map[string]any{"page": a.name, "rows": keys}}, nil
}
