package mod

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/herokind"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/town"
)

// ModArtPrefix starts an art key of a mod's own town description that names
// a file inside the mod folder; every other key names an installed entry.
const ModArtPrefix = "mod:"

type TownArtFile struct {
	Key, Path string
}

// TownArtFiles resolves the literal files read by a town's mod art entries.
func TownArtFiles(d *town.Description) ([]TownArtFile, error) {
	var out []TownArtFile
	seen := map[string]bool{}
	for _, e := range d.ArtEntries() {
		if e.Bound && strings.HasPrefix(e.Key, ModArtPrefix) {
			return nil, refuseWords("artbound", "art %q is bound at run time and cannot name a file of the mod", e.Name)
		}
		for _, key := range e.Keys() {
			name, ok := strings.CutPrefix(key, ModArtPrefix)
			if !ok || seen[key] {
				continue
			}
			rel, err := TownArt.Path(name)
			if err != nil {
				return nil, refuseWords("field", "art %q: %v", key, err)
			}
			out = append(out, TownArtFile{Key: key, Path: rel})
			seen[key] = true
		}
	}
	return out, nil
}

// townKey is one key of a [[town]] table besides id and off: how the
// decoder reads it into an entry, how a record copies it into a catalog
// entry, and how a dump writes an entry's value as TOML text. write answers
// false when the entry holds no value the decoder accepts.
type townKey struct {
	name  string
	read  func(file string, p tomlPair, e *town.Entry) error
	copy  func(dst *town.Entry, src town.Entry)
	write func(e town.Entry) (string, bool, error)
}

func ValidTownKey(s string) bool {
	return len(s) >= 1 && len(s) <= 32 && strings.Trim(s, "abcdefghijklmnopqrstuvwxyz0123456789_") == ""
}

// townKeys are the catalog entry's fields a [[town]] table sets, in the
// order a dump writes them. The decoder, Apply and WriteTowns read only this
// list.
var townKeys = []townKey{
	townStringKey("key", func(e *town.Entry) *string { return &e.Key }),
	townStringKey("description", func(e *town.Entry) *string { return &e.Description }),
	townStringKey("hooks", func(e *town.Entry) *string { return &e.Hooks }),
	townStringKey("offers", func(e *town.Entry) *string { return &e.Offers }),
	{
		name: "map-point",
		read: func(file string, p tomlPair, e *town.Entry) (err error) {
			e.MapPoint, err = townMapPoint(file, p)
			return err
		},
		copy: func(dst *town.Entry, src town.Entry) { dst.MapPoint = src.MapPoint },
		write: func(e town.Entry) (string, bool, error) {
			v, ok := writeTownMapPoint(e.MapPoint)
			return v, ok, nil
		},
	},
	{
		name: "name",
		read: func(file string, p tomlPair, e *town.Entry) (err error) {
			e.Name, err = townString(file, p)
			return err
		},
		copy: func(dst *town.Entry, src town.Entry) {
			dst.Name, dst.NameKey = src.Name, ""
		},
		write: townStringWrite(func(e *town.Entry) *string { return &e.Name }),
	},
	{
		name: "name-key",
		read: func(file string, p tomlPair, e *town.Entry) (err error) {
			e.NameKey, err = townString(file, p)
			return err
		},
		copy: func(dst *town.Entry, src town.Entry) {
			dst.NameKey = src.NameKey
			if src.NameKey != "" && src.Name != "" {
				dst.Name = src.Name
			}
		},
		write: townStringWrite(func(e *town.Entry) *string { return &e.NameKey }),
	},
	{
		name: "brief",
		read: func(file string, p tomlPair, e *town.Entry) (err error) {
			e.Brief, err = townString(file, p)
			return err
		},
		copy: func(dst *town.Entry, src town.Entry) {
			dst.Brief, dst.BriefKey = src.Brief, ""
		},
		write: townStringWrite(func(e *town.Entry) *string { return &e.Brief }),
	},
	{
		name: "brief-key",
		read: func(file string, p tomlPair, e *town.Entry) (err error) {
			e.BriefKey, err = townString(file, p)
			return err
		},
		copy: func(dst *town.Entry, src town.Entry) {
			dst.BriefKey = src.BriefKey
			if src.BriefKey != "" && src.Brief != "" {
				dst.Brief = src.Brief
			}
		},
		write: townStringWrite(func(e *town.Entry) *string { return &e.BriefKey }),
	},
	townStringKey("picture", func(e *town.Entry) *string { return &e.Picture }),
	{
		name: "opens-after",
		read: func(file string, p tomlPair, e *town.Entry) (err error) {
			e.OpensAfter, err = townInt(file, p, 0)
			return err
		},
		copy:  func(dst *town.Entry, src town.Entry) { dst.OpensAfter = src.OpensAfter },
		write: func(e town.Entry) (string, bool, error) { return strconv.Itoa(e.OpensAfter), e.OpensAfter >= 0, nil },
	},
	{
		name: "closes-after",
		read: func(file string, p tomlPair, e *town.Entry) (err error) {
			e.ClosesAfter, err = townInt(file, p, 0)
			return err
		},
		copy:  func(dst *town.Entry, src town.Entry) { dst.ClosesAfter = src.ClosesAfter },
		write: func(e town.Entry) (string, bool, error) { return strconv.Itoa(e.ClosesAfter), e.ClosesAfter > 0, nil },
	},
	{
		name: "stock",
		read: func(file string, p tomlPair, e *town.Entry) error {
			n, err := townInt(file, p, 0)
			e.Stock = &n
			return err
		},
		copy: func(dst *town.Entry, src town.Entry) { dst.Stock = src.Stock },
		write: func(e town.Entry) (string, bool, error) {
			if e.Stock == nil {
				return "", false, nil
			}
			return strconv.Itoa(*e.Stock), true, nil
		},
	},
	{
		name: "missions",
		read: func(file string, p tomlPair, e *town.Entry) (err error) {
			e.Missions, err = intList(file, p, 1)
			return err
		},
		copy: func(dst *town.Entry, src town.Entry) { dst.Missions = src.Missions },
		write: func(e town.Entry) (string, bool, error) {
			return writeIntList(e.Missions), !slices.ContainsFunc(e.Missions, func(n int) bool { return n < 1 }), nil
		},
	},
	{
		name: "cite",
		read: func(file string, p tomlPair, e *town.Entry) (err error) {
			e.Cite, err = stringList(file, p)
			return err
		},
		copy: func(dst *town.Entry, src town.Entry) { dst.Cite = src.Cite },
		write: func(e town.Entry) (string, bool, error) {
			v, err := writeStringList(e.Cite)
			return v, err == nil, err
		},
	},
}

// townFields are the keys of a [[town]] table: id, townKeys and OffField.
var townFields = func() []string {
	out := []string{"id"}
	for _, k := range townKeys {
		out = append(out, k.name)
	}
	return append(out, OffField)
}()

// townKeyNamed is the key of townKeys named name.
func townKeyNamed(name string) (townKey, bool) {
	i := slices.IndexFunc(townKeys, func(k townKey) bool { return k.name == name })
	if i < 0 {
		return townKey{}, false
	}
	return townKeys[i], true
}

// townStringKey is a key holding a non-empty string field of the entry.
func townStringKey(name string, field func(*town.Entry) *string) townKey {
	return townKey{
		name: name,
		read: func(file string, p tomlPair, e *town.Entry) (err error) {
			*field(e), err = townString(file, p)
			if err == nil && name == "key" && !ValidTownKey(*field(e)) {
				return badAt(file, p.line, "townkey", "expected a town key of 1 to 32 lower-case letters, digits or underscores")
			}
			return err
		},
		copy:  func(dst *town.Entry, src town.Entry) { *field(dst) = *field(&src) },
		write: townStringWrite(field),
	}
}

// townStringWrite writes field of e as the value of its key; false when it
// holds text the file leaves out.
func townStringWrite(field func(*town.Entry) *string) func(town.Entry) (string, bool, error) {
	return func(e town.Entry) (string, bool, error) {
		s := *field(&e)
		if strings.TrimSpace(s) == "" {
			return "", false, nil
		}
		v, err := writeString(s)
		return v, err == nil, err
	}
}

// ResolveTownNames sets each record's title and description to the text of
// its name key and brief key when text answers one, and keeps the text the
// record states otherwise.
func ResolveTownNames(records []TownRecord, text func(key string) (string, bool)) {
	if text == nil {
		return
	}
	for i := range records {
		r := &records[i]
		if v, ok := text(r.Entry.NameKey); r.Entry.NameKey != "" && ok && v != "" {
			r.Entry.Name = v
		}
		if v, ok := text(r.Entry.BriefKey); r.Entry.BriefKey != "" && ok && v != "" {
			r.Entry.Brief = v
		}
	}
}

// TownRecord is one [[town]] table: the town ID it names and the catalog
// entry fields it sets, in the catalog's entry format. Entry holds the
// values of the fields named in Fields; the others are zero.
type TownRecord struct {
	Source
	Dir    string
	Entry  town.Entry
	Fields []PatchField
	Off    bool
	// Description is set when the record's description is a file of the
	// mod: its path inside the mod folder and its bytes. Entry.Description
	// is then the mod's ID and that path, the description's name in the
	// merged catalog.
	Description *TownDescriptionFile
	// PictureFile is set when the record names a picture: its path inside the
	// mod folder and its PNG bytes. Entry.Picture is then the mod's ID and
	// that path.
	PictureFile *TownDescriptionFile
}

// TownDescriptionFile is a town description a mod carries.
type TownDescriptionFile struct {
	Path string
	Data []byte
	// Dir is the mod's folder or RES file its "mod:" art keys read from.
	Dir string
	// Drafts are the art files the editor holds unsaved, by path in the mod.
	Drafts map[string][]byte
}

// OfferRecord is one [[tavern]], [[shop]], [[school]], [[inn]] or [[hire]]
// table: the
// offer table it is written in, the row key it names and the row fields it
// sets. Row holds the key and the values of the fields named in Fields.
type OfferRecord struct {
	Source
	Table  town.OfferTable
	Row    town.OfferRow
	Fields []PatchField
	Off    bool
	// TownDefault says a tavern row named no town and stands in
	// TavernTownDefault.
	TownDefault bool
}

// Goods reports a [[shop]] table that states goods, not a mission.
func (r OfferRecord) Goods() bool { return len(r.Row.Things) > 0 }

// Key is the record's row key.
func (r OfferRecord) Key() town.OfferKey { return r.Table.Key(r.Row) }

// offerKey is one key of an offer table: its name, whether it names the
// row, how the decoder reads it into a row, how a record copies it into a
// row and how a dump writes a row's value. stands names the row key this
// key is written instead of; has, when set, answers whether a row holds a
// value the key writes. optional names a key part a row may leave out,
// which then holds zero. names says the key names the row through the one it
// stands for, so off may stand beside it.
type offerKey struct {
	name     string
	key      bool
	optional bool
	names    bool
	stands   string
	read     func(file string, p tomlPair, r *town.OfferRow) error
	copy     func(dst *town.OfferRow, src town.OfferRow)
	write    func(r town.OfferRow) string
	has      func(r town.OfferRow) bool
}

// offerInt is a key holding an integer field of the row, from min.
func offerInt(name string, key bool, min int64, field func(*town.OfferRow) *int) offerKey {
	return offerKey{name: name, key: key,
		read: func(file string, p tomlPair, r *town.OfferRow) (err error) {
			*field(r), err = townInt(file, p, min)
			return err
		},
		copy:  func(dst *town.OfferRow, src town.OfferRow) { *field(dst) = *field(&src) },
		write: func(r town.OfferRow) string { return strconv.Itoa(*field(&r)) },
	}
}

// offerList is a key holding a list field of the row, each value from min.
func offerList(name string, min int64, field func(*town.OfferRow) *[]int) offerKey {
	return offerKey{name: name,
		read: func(file string, p tomlPair, r *town.OfferRow) (err error) {
			*field(r), err = townInts(file, p, min)
			return err
		},
		copy:  func(dst *town.OfferRow, src town.OfferRow) { *field(dst) = slices.Clone(*field(&src)) },
		write: func(r town.OfferRow) string { return writeIntList(*field(&r)) },
		has:   func(r town.OfferRow) bool { return len(*field(&r)) > 0 },
	}
}

// copyOfferChapters copies when a chapter row stands: its one chapter or
// its floor.
func copyOfferChapters(dst *town.OfferRow, src town.OfferRow) {
	dst.Stages, dst.From = slices.Clone(src.Stages), src.From
}

// offerChapter is a chapter row's one chapter, part of its key.
var offerChapter = offerKey{name: "chapter", key: true,
	read: func(file string, p tomlPair, r *town.OfferRow) error {
		n, err := townInt(file, p, 1)
		r.Stages = []int{n}
		return err
	},
	copy:  copyOfferChapters,
	write: func(r town.OfferRow) string { return strconv.Itoa(r.Chapter()) },
	has:   func(r town.OfferRow) bool { return len(r.Stages) > 0 }}

// offerFloor replaces the stage field named by the table.
func offerFloor(instead string) offerKey {
	return offerKey{name: "from", stands: instead,
		read: func(file string, p tomlPair, r *town.OfferRow) (err error) {
			r.From, err = townInt(file, p, 1)
			return err
		},
		copy:  copyOfferChapters,
		write: func(r town.OfferRow) string { return strconv.Itoa(r.From) },
		has:   func(r town.OfferRow) bool { return len(r.Stages) == 0 && r.From > 0 }}
}

// TavernTownDefault is the town of a tavern row that names none: Plagat,
// town 1 of the first game's town catalog.
const TavernTownDefault = 1

// offerNamedMission is a talk row's mission: a number from min, 0 for a talk
// with nothing to give, or the key of a mission row of the row's mod, which
// NumberOffers resolves to that row's number.
func offerNamedMission(min int64) offerKey {
	k := offerMission(false, min)
	number := k.read
	k.read = func(file string, p tomlPair, r *town.OfferRow) error {
		r.MissionKey = ""
		if p.val.kind != tomlString {
			return number(file, p, r)
		}
		if !itemKeyPattern.MatchString(p.val.str) {
			return badAt(file, p.line, "badkey", "mission %q is not a mission row key (1 to 32 of a-z, 0-9 and _, starting with a letter)", p.val.str)
		}
		r.MissionKey, r.Topic, r.Kind = p.val.str, 0, town.OfferMission
		return nil
	}
	k.copy = func(dst *town.OfferRow, src town.OfferRow) {
		dst.Topic, dst.Kind, dst.MissionKey = src.Topic, src.Kind, src.MissionKey
	}
	k.write = func(r town.OfferRow) string {
		if r.MissionKey != "" {
			return quoteText(r.MissionKey)
		}
		return strconv.Itoa(r.Topic)
	}
	return k
}

// offerInnMission is an inn row's mission: it names the row by the mission's
// number in place of topic and makes it kind 3.
var offerInnMission = func() offerKey {
	k := offerNamedMission(1)
	k.stands, k.names = "topic", true
	k.has = func(r town.OfferRow) bool { return r.MissionKey != "" }
	return k
}()

// offerInnKind is an inn row's kind; a row that names its mission by key
// writes none.
var offerInnKind = func() offerKey {
	k := offerInt("kind", false, 0, func(r *town.OfferRow) *int { return &r.Kind })
	k.has = func(r town.OfferRow) bool { return r.MissionKey == "" }
	return k
}()

// offerTalk is a tavern or inn row's dialogue, played in place of the
// install's talk text, or what a mod's own hire tells of himself.
var offerTalk = offerDialogue("talk", func(r *town.OfferRow) *town.TalkDialogue { return &r.Talk })

// offerDialogue is a key that names a dialogue of the mod's own dialogue folder
// (ModDialogs).
func offerDialogue(name string, field func(*town.OfferRow) *town.TalkDialogue) offerKey {
	return offerKey{name: name,
		read: func(file string, p tomlPair, r *town.OfferRow) error {
			if p.val.kind != tomlString || !ValidDialogueName(p.val.str) {
				return badAt(file, p.line, "talkname", "%s must name a dialogue of %s/ by its file name without .toml", name, ModDialogs)
			}
			*field(r) = town.TalkDialogue{Name: p.val.str}
			return nil
		},
		copy:  func(dst *town.OfferRow, src town.OfferRow) { *field(dst) = *field(&src) },
		write: func(r town.OfferRow) string { return quoteText(field(&r).Name) },
		has:   func(r town.OfferRow) bool { return field(&r).Name != "" }}
}

// offerLasts is a talk row's lifetime in main missions; 0 lasts until
// the row's mission is won.
var offerLasts = offerKey{name: "lasts",
	read: func(file string, p tomlPair, r *town.OfferRow) error {
		n, err := townInt(file, p, 0)
		if r.Lasts = n; n == 0 {
			r.Lasts = town.LastsUntilWon
		}
		return err
	},
	copy: func(dst *town.OfferRow, src town.OfferRow) { dst.Lasts = src.Lasts },
	write: func(r town.OfferRow) string {
		if r.Lasts == town.LastsUntilWon {
			return "0"
		}
		return strconv.Itoa(r.Lasts)
	},
	has: func(r town.OfferRow) bool { return r.Lasts != 0 }}

// offerOnce makes a tavern or inn talk row play its talk once (OfferRow.Once).
var offerOnce = offerKey{name: "once",
	read: func(file string, p tomlPair, r *town.OfferRow) error {
		if p.val.kind != tomlBool {
			return badAt(file, p.line, "mustbool", "%s must be true or false, not %s", "once", p.val.kind)
		}
		r.Once = p.val.flag
		return nil
	},
	copy:  func(dst *town.OfferRow, src town.OfferRow) { dst.Once = src.Once },
	write: func(r town.OfferRow) string { return strconv.FormatBool(r.Once) },
	has:   func(r town.OfferRow) bool { return r.Once }}

// offerSpeaker is a tavern or inn row's speaker: a mod's speaker record, from
// FirstModSpeaker to LastModSpeaker, that speaks for the row's NPC record.
var offerSpeaker = offerKey{name: "speaker",
	read: func(file string, p tomlPair, r *town.OfferRow) error {
		if p.val.kind != tomlInt || p.val.num < FirstModSpeaker || p.val.num > LastModSpeaker {
			return badAt(file, p.line, "speakerrange", "speaker must be a mod's speaker record, from %d to %d; npc names the install's record", FirstModSpeaker, LastModSpeaker)
		}
		r.Speaker = int(p.val.num)
		return nil
	},
	copy:  func(dst *town.OfferRow, src town.OfferRow) { dst.Speaker = src.Speaker },
	write: func(r town.OfferRow) string { return strconv.Itoa(r.Speaker) },
	has:   func(r town.OfferRow) bool { return r.Speaker != 0 }}

// conditionKeys are the keys of each kind of a when condition, its kind
// first.
var conditionKeys = [][]string{{"won"}, {"global", "cmp", "value"}, {"chapter", "cmp"}, {"companion", "in"}, {"hero"}}

// offerCondition is the key that states a row's conditions of form, read
// into the row's one list by readCondition and written back in the key's
// own shape by writeConditions. A record's key replaces the conditions of
// its form alone.
func offerCondition(form string) offerKey {
	return offerKey{name: conditionKey(form),
		read: func(file string, p tomlPair, r *town.OfferRow) error {
			list, err := readConditions(form, p.val)
			if err != nil {
				return atRow(file, p.line, err)
			}
			r.State(form, list...)
			return nil
		},
		copy:  func(dst *town.OfferRow, src town.OfferRow) { dst.State(form, src.Stated(form)...) },
		write: func(r town.OfferRow) string { return writeConditions(form, r.Stated(form)) },
		has:   func(r town.OfferRow) bool { return len(r.Stated(form)) > 0 }}
}

// conditionKey is the towns-file key of a condition form.
func conditionKey(form string) string {
	if form == town.FormWhen {
		return "when"
	}
	return form
}

// classHero and sexHero are the hero word of a class and a sex key's word.
var (
	classHero = map[string]string{herokind.Fighter: town.HeroWarrior, herokind.Mage: town.HeroMage}
	sexHero   = map[string]string{herokind.Male: town.HeroMale, herokind.Female: town.HeroFemale}
)

// readConditions reads the value of form's key, each condition through
// readCondition as a when list's inline table: when, a list of them; won, a
// list of missions; global, { id = N, cmp = C, value = V }; class and sex,
// a word.
func readConditions(form string, v tomlValue) ([]town.OfferCondition, error) {
	inline := func(key string, val tomlValue) tomlValue {
		return tomlValue{kind: tomlInline, tbl: []tomlPair{{key: key, val: val}}}
	}
	var tables []tomlValue
	switch form {
	case town.FormWhen:
		if v.kind != tomlArray {
			return nil, refuseWords("mustinlinearr", "%s must be an array of inline tables, not %s", "when", v.kind)
		}
		tables = v.list
	case town.FormWon:
		if v.kind != tomlArray {
			return nil, refuseWords("mustintarr", "%s must be an array of integers, not %s", "won", v.kind)
		}
		for _, n := range v.list {
			tables = append(tables, inline("won", n))
		}
	case town.FormGlobal:
		id := slices.IndexFunc(v.tbl, func(q tomlPair) bool { return q.key == "id" })
		switch {
		case v.kind != tomlInline:
			return nil, refuseWords("globalshape", "global must be an inline table { id = N, cmp = C, value = V }, not %s", v.kind)
		case id < 0:
			return nil, refuseWords("globalid", "global has no id")
		}
		t := inline("global", v.tbl[id].val)
		for _, q := range v.tbl {
			if q.key != "id" {
				t.tbl = append(t.tbl, q)
			}
		}
		tables = []tomlValue{t}
	case town.FormClass, town.FormSex:
		words := map[string]map[string]string{town.FormClass: classHero, town.FormSex: sexHero}[form]
		hero, ok := words[v.str]
		if v.kind != tomlString || !ok {
			return nil, refuseWords("oneof", "%s must be one of %s", form, strings.Join(slices.Sorted(maps.Keys(words)), ", "))
		}
		tables = []tomlValue{inline("hero", tomlValue{kind: tomlString, str: hero})}
	}
	var out []town.OfferCondition
	for _, t := range tables {
		c, err := readCondition(t)
		if err != nil {
			return nil, refuseWords("field", "%s: %v", conditionKey(form), err)
		}
		out = append(out, c)
	}
	return out, nil
}

// readCondition reads one inline table of a when list.
func readCondition(v tomlValue) (town.OfferCondition, error) {
	var c town.OfferCondition
	if v.kind != tomlInline || len(v.tbl) == 0 {
		return c, refuseWords("condtable", "a condition is an inline table, not %s", v.kind)
	}
	kind := slices.IndexFunc(conditionKeys, func(keys []string) bool { return keys[0] == v.tbl[0].key })
	if kind < 0 {
		return c, refuseWords("condstart", "a condition starts with won, global, chapter, companion or hero, not %q", v.tbl[0].key)
	}
	for _, q := range v.tbl {
		if !slices.Contains(conditionKeys[kind], q.key) {
			return c, refuseWords("condkey", "unknown key %q in a %s condition (keys: %s)", q.key, conditionKeys[kind][0], strings.Join(conditionKeys[kind], ", "))
		}
		num := func(lo, hi int64) (int64, error) {
			if q.val.kind != tomlInt || q.val.num < lo || q.val.num > hi {
				return 0, refuseWords("intfrom", "%s must be an integer from %d to %d", q.key, lo, hi)
			}
			return q.val.num, nil
		}
		word := func(words ...string) (string, error) {
			if q.val.kind != tomlString || len(words) > 0 && !slices.Contains(words, q.val.str) || q.val.str == "" {
				return "", refuseWords("oneof", "%s must be one of %s", q.key, strings.Join(words, ", "))
			}
			return q.val.str, nil
		}
		var n int64
		var err error
		switch q.key {
		case "won", "chapter":
			if n, err = num(1, maxMissionNumber); q.key == "won" {
				c.Won = int(n)
			} else {
				c.Chapter = int(n)
			}
		case "global":
			n, err = num(FirstGlobal, LastGlobal)
			c.Global.ID = int32(n)
		case "cmp":
			n, err = num(0, scriptprofile.MaxCompare)
			c.Global.Cmp, c.Cmp = int32(n), int32(n)
		case "value":
			n, err = num(math.MinInt32, math.MaxInt32)
			c.Global.Value = int32(n)
		case "companion":
			c.Companion, err = word()
		case "in":
			c.In, err = word(town.CompanionInParty, town.CompanionMet)
		case "hero":
			c.Hero, err = word(town.HeroWords...)
		}
		if err != nil {
			return c, err
		}
	}
	switch {
	case c.Global.Set():
		c.Cmp = 0
	case c.Chapter != 0:
		c.Global = town.OfferGlobal{}
	case c.Companion != "" && c.In == "":
		return c, refuseWords("compin", "a companion condition states in = %q or %q", town.CompanionInParty, town.CompanionMet)
	}
	return c, nil
}

// ConditionKinds are the kinds of a when condition by the key each starts
// with, in the file's order.
func ConditionKinds() []string {
	out := make([]string, len(conditionKeys))
	for i, keys := range conditionKeys {
		out[i] = keys[0]
	}
	return out
}

// ConditionKind is the kind of condition c, its place in ConditionKinds;
// -1 for a condition of no kind.
func ConditionKind(c town.OfferCondition) int {
	switch {
	case c.Won != 0:
		return 0
	case c.Global.Set():
		return 1
	case c.Chapter != 0:
		return 2
	case c.Companion != "":
		return 3
	case c.Hero != "":
		return 4
	}
	return -1
}

// writeConditions is the value of form's key that states list, in the
// key's shape readConditions reads.
func writeConditions(form string, list []town.OfferCondition) string {
	word := func(words map[string]string) string {
		for k, hero := range words {
			if len(list) > 0 && list[0].Hero == hero {
				return quoteText(k)
			}
		}
		return `""`
	}
	switch form {
	case town.FormWon:
		var won []int
		for _, c := range list {
			won = append(won, c.Won)
		}
		return writeIntList(won)
	case town.FormGlobal:
		var g town.OfferGlobal
		if len(list) > 0 {
			g = list[0].Global
		}
		return fmt.Sprintf("{ id = %d, cmp = %d, value = %d }", g.ID, g.Cmp, g.Value)
	case town.FormClass:
		return word(classHero)
	case town.FormSex:
		return word(sexHero)
	}
	var parts []string
	for _, c := range list {
		switch ConditionKind(c) {
		case 0:
			parts = append(parts, fmt.Sprintf("{ won = %d }", c.Won))
		case 1:
			parts = append(parts, fmt.Sprintf("{ global = %d, cmp = %d, value = %d }", c.Global.ID, c.Global.Cmp, c.Global.Value))
		case 2:
			parts = append(parts, fmt.Sprintf("{ chapter = %d, cmp = %d }", c.Chapter, c.Cmp))
		case 3:
			parts = append(parts, fmt.Sprintf("{ companion = %q, in = %q }", c.Companion, c.In))
		case 4:
			parts = append(parts, fmt.Sprintf("{ hero = %q }", c.Hero))
		}
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// offerMission is the mission a chapter row gives, from min; key says that
// it names the row.
func offerMission(key bool, min int64) offerKey {
	return offerKey{name: "mission", key: key,
		read: func(file string, p tomlPair, r *town.OfferRow) (err error) {
			r.Topic, err = townInt(file, p, min)
			r.Kind = town.MissionKind(r.Topic)
			return err
		},
		copy:  func(dst *town.OfferRow, src town.OfferRow) { dst.Topic, dst.Kind = src.Topic, src.Kind },
		write: func(r town.OfferRow) string { return strconv.Itoa(r.Topic) }}
}

// offerOrder is a talk row's place among its NPC record's rows of one
// stage, key part of a tavern row's key; absent, 0, the order of the game's
// rows; a negative order stands before them (DIV-6355).
func offerOrder(key bool) offerKey {
	k := offerInt("order", key, -town.MaxOfferOrder, func(r *town.OfferRow) *int { return &r.Order })
	k.optional, k.has = key, func(r town.OfferRow) bool { return r.Order != 0 }
	return k
}

var innStages = func() offerKey {
	k := offerList("stages", 1, func(r *town.OfferRow) *[]int { return &r.Stages })
	k.copy = copyOfferChapters
	return k
}()

// buildingOffers are the keys of a shop's or a school's table: the town,
// the chapter or the floor, the mission it hands out and the conditions.
var buildingOffers = offerTable(
	offerInt("town", true, 1, func(r *town.OfferRow) *int { return &r.Town }),
	offerChapter,
	offerFloor("chapter"),
	offerMission(true, 1),
	offerWon,
	offerGlobal,
)

// offerThings makes a [[shop]] table a goods row: the names of the items the
// shops always have while the row stands (DIV-7157).
var offerThings = offerKey{name: "things",
	read: func(file string, p tomlPair, r *town.OfferRow) error {
		if p.val.kind != tomlArray || len(p.val.list) == 0 {
			return badAt(file, p.line, "shopthings", "%s must be a list of item names, not empty", p.key)
		}
		r.Things = nil
		for _, v := range p.val.list {
			if v.kind != tomlString || v.str == "" || slices.Contains(r.Things, v.str) {
				return badAt(file, p.line, "shopthings", "%s must be a list of item names, each named once", p.key)
			}
			r.Things = append(r.Things, v.str)
		}
		return nil
	},
	copy: func(dst *town.OfferRow, src town.OfferRow) { dst.Things = slices.Clone(src.Things) },
	write: func(r town.OfferRow) string {
		parts := make([]string, len(r.Things))
		for i, name := range r.Things {
			parts[i] = quoteText(name)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	},
	has: func(r town.OfferRow) bool { return len(r.Things) > 0 }}

// offerHireFrom is the first chapter or stage a hire's row holds at, a key
// part the row may leave out to hold from the start.
var offerHireFrom = func() offerKey {
	k := offerInt("from", true, 1, func(r *town.OfferRow) *int { return &r.From })
	k.optional, k.has = true, func(r town.OfferRow) bool { return r.From != 0 }
	return k
}()

// offerHire is a key that states one of a hire's terms.
func offerHire(name string, term func(*town.HireTerms) *town.HireValue, read func(file string, p tomlPair) (town.HireValue, error)) offerKey {
	return offerKey{name: name,
		read: func(file string, p tomlPair, r *town.OfferRow) (err error) {
			*term(&r.Terms), err = read(file, p)
			return err
		},
		copy:  func(dst *town.OfferRow, src town.OfferRow) { *term(&dst.Terms) = *term(&src.Terms) },
		write: func(r town.OfferRow) string { return term(&r.Terms).Text() },
		has:   func(r town.OfferRow) bool { return term(&r.Terms).Form != town.HireUnstated },
	}
}

// hireWho is a key that names the person or the creature a mod's own hire is.
func hireWho(name string, field func(*town.HireWho) *string) offerKey {
	return offerKey{name: name,
		read: func(file string, p tomlPair, r *town.OfferRow) error {
			if p.val.kind != tomlString {
				return badAt(file, p.line, "muststr", "%s must be a string, not %s", p.key, p.val.kind)
			}
			*field(&r.Who) = p.val.str
			return nil
		},
		copy:  func(dst *town.OfferRow, src town.OfferRow) { *field(&dst.Who) = *field(&src.Who) },
		write: func(r town.OfferRow) string { return quoteText(*field(&r.Who)) },
		has:   func(r town.OfferRow) bool { return *field(&r.Who) != "" },
	}
}

// hireFigure is the sheet of a mod's own hire at his seat, as a speaker's
// figure is written.
var hireFigure = func() offerKey {
	k := hireWho("figure", func(w *town.HireWho) *string { return &w.Figure })
	read := k.read
	k.read = func(file string, p tomlPair, r *town.OfferRow) error {
		if err := read(file, p, r); err != nil {
			return err
		}
		if _, ok := ParseTavernFigure(r.Who.Figure); !ok {
			return badAt(file, p.line, "spk.figure", "figure %q is not a tavern figure: HeroFighter, HeroMage or Unit<n>, n from 1 to %d", r.Who.Figure, MaxTavernSheet)
		}
		return nil
	}
	return k
}()

// hireGearKey is the key name of a hire's gear, read and written as the gear of
// a mission's row is.
func hireGearKey(name string) offerKey {
	pair := func(r town.OfferRow) string {
		fields, err := RowGear(r.Who.Gear).fields("hire", func(_, s string) string { return quoteText(s) })
		if err != nil {
			return ""
		}
		for _, f := range fields {
			if value, ok := strings.CutPrefix(f, name+" = "); ok {
				return value
			}
		}
		return ""
	}
	return offerKey{name: name,
		read: func(file string, p tomlPair, r *town.OfferRow) error {
			g := RowGear(r.Who.Gear)
			_, err := readGear(&g, name, p.val)
			if err != nil {
				return atRow(file, p.line, err)
			}
			r.Who.Gear = town.HireGear(g)
			return nil
		},
		copy: func(dst *town.OfferRow, src town.OfferRow) {
			g := RowGear(src.Who.Gear).Clone()
			switch to := &dst.Who.Gear; name {
			case "weapon":
				to.Weapon = g.Weapon
			case "shield":
				to.Shield = g.Shield
			case "armour":
				to.Armour = g.Armour
			case "pack":
				to.Pack = g.Pack
			case "wear":
				to.Wear = g.Wear
			}
		},
		write: pair,
		has:   func(r town.OfferRow) bool { return pair(r) != "" },
	}
}

// hireCount is a key that states a whole number of a mod's own hire, 0 to most.
func hireCount(name string, most int64, field func(*town.HireWho) *town.HireValue) offerKey {
	return offerKey{name: name,
		read: func(file string, p tomlPair, r *town.OfferRow) (err error) {
			*field(&r.Who), err = hireInt(0, most)(file, p)
			return err
		},
		copy:  func(dst *town.OfferRow, src town.OfferRow) { *field(&dst.Who) = *field(&src.Who) },
		write: func(r town.OfferRow) string { return field(&r.Who).Text() },
		has:   func(r town.OfferRow) bool { return field(&r.Who).Form != town.HireUnstated },
	}
}

// hireGearKeys are the keys of a hire's gear, in the order of GearKeys.
func hireGearKeys() (out []offerKey) {
	for _, name := range GearKeys {
		out = append(out, hireGearKey(name))
	}
	return out
}

// hireInt reads a term that is a whole number from min to most.
func hireInt(min, most int64) func(file string, p tomlPair) (town.HireValue, error) {
	return func(file string, p tomlPair) (town.HireValue, error) {
		if p.val.kind == tomlInt && p.val.num > most {
			return town.HireValue{}, badAt(file, p.line, "range", "%s is %d; use %d to %d", p.key, p.val.num, min, most)
		}
		n, err := townInt(file, p, min)
		return town.HireValue{Form: town.HireIs, N: n}, err
	}
}

// hirePrice reads the gold of one man or, as "N%", the part of the game's
// price.
func hirePrice(file string, p tomlPair) (town.HireValue, error) {
	if p.val.kind != tomlString {
		return hireInt(0, MaxHirePrice)(file, p)
	}
	s, percent := strings.CutSuffix(p.val.str, "%")
	n, err := strconv.ParseUint(s, 10, 32)
	if !percent || err != nil || n < 1 || n > maxHirePercent {
		return town.HireValue{}, badAt(file, p.line, "hireprice", "price is %q; write gold for one man, or \"N%%\" of the game's price with N from 1 to %d", p.val.str, maxHirePercent)
	}
	return town.HireValue{Form: town.HirePercent, N: int(n)}, nil
}

// hireLevel reads a level or, as adjust writes it, a step from the game's.
func hireLevel(file string, p tomlPair) (town.HireValue, error) {
	if p.val.kind != tomlString {
		return hireInt(1, MaxHireLevel)(file, p)
	}
	v, err := adjustNumber(p.key, p.val)
	if err != nil || !v.Add || v.N < -MaxHireLevel || v.N > MaxHireLevel {
		return town.HireValue{}, badAt(file, p.line, "hirelevel", "level is %q; write a level, or \"+N\" or \"-N\" with N from 1 to %d", p.val.str, MaxHireLevel)
	}
	return town.HireValue{Form: town.HireStep, N: v.N}, nil
}

func hireFlag(file string, p tomlPair) (town.HireValue, error) {
	if p.val.kind != tomlBool {
		return town.HireValue{}, badAt(file, p.line, "mustbool", "%s must be true or false, not %s", p.key, p.val.kind)
	}
	v := town.HireValue{Form: town.HireFlag}
	if p.val.flag {
		v.N = 1
	}
	return v, nil
}

// The condition keys every offer table reads, in their dump order.
var (
	offerWon      = offerCondition(town.FormWon)
	offerGlobal   = offerCondition(town.FormGlobal)
	offerCondKeys = []offerKey{offerWon, offerGlobal, offerCondition(town.FormClass), offerCondition(town.FormSex), offerCondition(town.FormWhen)}
)

// offerTable is keys, then each condition key keys do not name: every
// table reads the same conditions.
func offerTable(keys ...offerKey) []offerKey {
	for _, c := range offerCondKeys {
		if !slices.ContainsFunc(keys, func(k offerKey) bool { return k.name == c.name }) {
			keys = append(keys, c)
		}
	}
	return keys
}

// offerTables are the keys of each offer table, in the order a dump writes
// them. A tavern table's chapter is the row's one stage and its mission the
// topic, which also gives the kind; a shop and a school table are a tavern
// catalog's rows with no NPC record; an inn table names every other field,
// and its mission stands for topic and kind; a hire table states a hire's terms
// and takes no condition (DIV-8047).
var offerTables = map[town.OfferTable][]offerKey{
	town.TavernTable: append(offerTable(
		offerInt("town", true, 1, func(r *town.OfferRow) *int { return &r.Town }),
		offerChapter,
		offerFloor("chapter"),
		offerInt("npc", true, 0, func(r *town.OfferRow) *int { return &r.NPC }),
		offerOrder(true),
		offerNamedMission(0),
	), offerTalk, offerLasts, offerOnce, offerSpeaker),
	town.ShopTable:   append(slices.Clone(buildingOffers), offerThings),
	town.SchoolTable: buildingOffers,
	town.InnTable: append(offerTable(
		offerInt("topic", true, 0, func(r *town.OfferRow) *int { return &r.Topic }),
		offerInnMission,
		offerInt("npc", true, 1, func(r *town.OfferRow) *int { return &r.NPC }),
		offerInnKind,
		offerOrder(false),
		offerInt("town", false, 0, func(r *town.OfferRow) *int { return &r.Town }),
		innStages,
		offerFloor("stages"),
		offerWon,
		offerInt("after", false, 0, func(r *town.OfferRow) *int { return &r.After }),
		offerList("zero", 0, func(r *town.OfferRow) *[]int { return &r.Zero }),
		offerList("nonzero", 0, func(r *town.OfferRow) *[]int { return &r.Nonzero }),
		offerList("one", 0, func(r *town.OfferRow) *[]int { return &r.One }),
		offerList("any", 0, func(r *town.OfferRow) *[]int { return &r.Any }),
		offerGlobal,
	), offerTalk, offerLasts, offerOnce, offerSpeaker),
	town.HireTable: append(append([]offerKey{
		offerInt("hire", true, 1, func(r *town.OfferRow) *int { return &r.Hire }),
		offerHireFrom,
		hireWho("character", func(w *town.HireWho) *string { return &w.Character }),
		hireWho("unit", func(w *town.HireWho) *string { return &w.Unit }),
	}, hireGearKeys()...),
		hireFigure,
		offerHire("price", func(t *town.HireTerms) *town.HireValue { return &t.Price }, hirePrice),
		offerHire("level", func(t *town.HireTerms) *town.HireValue { return &t.Level }, hireLevel),
		offerHire("full", func(t *town.HireTerms) *town.HireValue { return &t.Full }, hireInt(1, MaxHireMen)),
		offerHire("town", func(t *town.HireTerms) *town.HireValue { return &t.Town }, hireInt(1, 1<<20)),
		offerHire("open", func(t *town.HireTerms) *town.HireValue { return &t.Open }, hireFlag),
		hireCount("recovery", MaxHireMen, func(w *town.HireWho) *town.HireValue { return &w.Recovery }),
		hireCount("rest", MaxHireRest, func(w *town.HireWho) *town.HireValue { return &w.Rest }),
		offerTalk,
		offerDialogue("accept", func(r *town.OfferRow) *town.TalkDialogue { return &r.Accept }),
		offerDialogue("reject", func(r *town.OfferRow) *town.TalkDialogue { return &r.Reject }),
	),
}

// offerKeyNames are the names of table's keys that name the row, or of
// every key and OffField.
func offerKeyNames(table town.OfferTable, keysOnly bool) []string {
	var out []string
	for _, k := range offerTables[table] {
		if k.key && !k.optional || !keysOnly {
			out = append(out, k.name)
		}
	}
	if !keysOnly {
		out = append(out, OffField)
	}
	return out
}

// OfferKeys are the names of table's keys in the order the towns file states
// them, OffField last.
func OfferKeys(table town.OfferTable) []string { return offerKeyNames(table, false) }

// Apply writes the row's key and the fields the record sets into row.
func (r OfferRecord) Apply(row *town.OfferRow) {
	row.Place = r.Table.Place()
	for _, k := range offerTables[r.Table] {
		if k.name == offerChapter.name && (len(row.Stages) > 0 || row.From > 0) {
			continue
		}
		if k.key || slices.ContainsFunc(r.Fields, func(f PatchField) bool { return f.Name == k.name }) {
			k.copy(row, r.Row)
		}
	}
}

// TownData is what the mods of a set layer over the town catalog, in load
// order, with the load order the mods state.
type TownData struct {
	Records []TownRecord
	Offers  []OfferRecord
	Order   Precedence
	// Dialogues are the files of each mod's own dialogue folder
	// (ModDialogs), by mod and name, read when a row of the mod names a talk.
	Dialogues map[string]map[string][]byte
}

// Empty reports that no mod layers the town catalog.
func (d TownData) Empty() bool { return len(d.Records) == 0 && len(d.Offers) == 0 }

// First is the source of the first record, a town's or an offer row's.
func (d TownData) First() Source {
	if len(d.Records) > 0 {
		return d.Records[0].Source
	}
	if len(d.Offers) > 0 {
		return d.Offers[0].Source
	}
	return Source{}
}

// HandedOut are the missions the offer records of a town's buildings hand
// out, lowest first; a record switched off hands out none.
func (d TownData) HandedOut() []int {
	var out []int
	for _, r := range d.Offers {
		if !r.Off && r.Row.Kind == town.OfferMission && r.Row.Topic > 0 && !slices.Contains(out, r.Row.Topic) {
			out = append(out, r.Row.Topic)
		}
	}
	slices.Sort(out)
	return out
}

// OfferRows is the number of the offer records written in table.
func (d TownData) OfferRows(table town.OfferTable) int {
	n := 0
	for _, r := range d.Offers {
		if r.Table == table {
			n++
		}
	}
	return n
}

// ModDescriptionName is the name of a description file of mod id in a
// merged catalog.
func ModDescriptionName(id, path string) string { return id + ":" + path }

// ParseTowns reads data/towns.toml of the mod id: its [[town]] tables and
// its offer rows, [[tavern]], [[inn]] and [[hire]] tables. A refusal names the file
// and the line. A description that names a file is not read here.
func ParseTowns(id, file string, data []byte) ([]TownRecord, []OfferRecord, error) {
	tables, err := rowTables(file, data, "[[town]]", "[[tavern]]", "[[shop]]", "[[school]]", "[[inn]]", "[[hire]]")
	if err != nil {
		return nil, nil, err
	}
	bad := func(line int, id, format string, args ...any) error {
		return badAt(file, line, id, format, args...)
	}
	var out []TownRecord
	var rows []OfferRecord
	seen := map[int]int{}
	for _, t := range tables {
		if _, ok := offerTables[town.OfferTable(t.name)]; ok && t.array {
			r, err := offerRecordFrom(id, file, town.OfferTable(t.name), t)
			if err != nil {
				return nil, nil, err
			}
			rows = append(rows, r)
			if err := offerNamedTwice(file, rows); err != nil {
				return nil, nil, err
			}
			continue
		}
		r, err := townRecordFrom(id, file, t)
		if err != nil {
			return nil, nil, err
		}
		if first, dup := seen[r.Entry.ID]; dup {
			return nil, nil, bad(t.line, "dupnumber", "town %d is named again; its first table is at line %d", r.Entry.ID, first)
		}
		seen[r.Entry.ID] = t.line
		out = append(out, r)
	}
	return out, rows, nil
}

// offerNamedTwice refuses the first of rows whose key an earlier row holds. A
// goods row has no key, and a row named by a mission key has none before
// NumberOffers.
func offerNamedTwice(file string, rows []OfferRecord) error {
	seen := map[town.OfferKey]int{}
	for _, r := range rows {
		waits := r.Row.MissionKey != "" && r.Row.Topic == 0 && slices.ContainsFunc(offerTables[r.Table], func(k offerKey) bool { return k.names })
		if r.Goods() || waits {
			continue
		}
		if first, dup := seen[r.Key()]; dup {
			return badAt(file, r.Line, "dupkey", "%v is named again; its first table is at line %d", r.Key(), first)
		}
		seen[r.Key()] = r.Line
	}
	return nil
}

// offerRecordFrom reads one table of offer table table: the keys that name
// the row, the fields the table sets and off, which switches the row off
// and stands alone.
func offerRecordFrom(id, file string, table town.OfferTable, t tomlTable) (OfferRecord, error) {
	bad := func(line int, id, format string, args ...any) error {
		return badAt(file, line, id, format, args...)
	}
	r := OfferRecord{Source: Source{Mod: id, File: file, Line: t.line}, Table: table}
	r.Row.Place = table.Place()
	keys := offerKeyNames(table, true)
	named := map[string]bool{}
	for _, p := range t.pairs {
		var err error
		i := slices.IndexFunc(offerTables[table], func(k offerKey) bool { return k.name == p.key })
		switch {
		case i >= 0:
			err = offerTables[table][i].read(file, p, &r.Row)
		case p.key == OffField:
			if p.val.kind != tomlBool {
				err = bad(p.line, "mustbool", "%s must be true or false, not %s", "off", p.val.kind)
			}
			r.Off = p.val.flag
		default:
			err = bad(p.line, "unknownkeys", "unknown key %q in [[%s]] (keys: %s)", p.key, table, strings.Join(offerKeyNames(table, false), ", "))
		}
		if err != nil {
			return OfferRecord{}, err
		}
		named[p.key] = true
		if !slices.Contains(keys, p.key) && (i < 0 || !offerTables[table][i].key) {
			r.Fields = append(r.Fields, PatchField{Name: p.key, Line: p.line})
		}
	}
	for i := range r.Row.When {
		if r.Row.When[i].Global.Set() {
			r.Row.When[i].Global.Mod = id
		}
	}
	for _, talk := range r.Row.Talks() {
		talk.Mod = id
	}
	if table == town.TavernTable && !named["town"] {
		r.Row.Town, r.TownDefault = TavernTownDefault, true
		named["town"] = true
	}
	if r.Goods() && (named["mission"] || named[OffField]) {
		return OfferRecord{}, bad(t.line, "shopgoods", "[[%s]] states things with mission or off; a row of things sells them and does nothing else", table)
	}
	fields := len(r.Fields)
	for _, k := range offerTables[table] {
		if k.names && named[k.name] {
			fields--
			for _, p := range t.pairs {
				switch {
				case p.key == k.stands:
					return OfferRecord{}, bad(p.line, "missiontopic", "[[%s]] states both topic and mission; mission gives the topic, leave topic out", table)
				case p.key == "kind" && p.val.num != town.OfferMission:
					return OfferRecord{}, bad(p.line, "missionkind", "[[%s]] states mission with kind %d; write kind = 3 or leave kind out", table, p.val.num)
				}
			}
		}
		switch {
		case k.stands != "" && named[k.name] && named[k.stands]:
			return OfferRecord{}, bad(t.line, "statesboth", "[[%s]] states both %s and %s; a row stands in one chapter or from one on", table, k.stands, k.name)
		case k.key && !k.optional && !r.Goods() && !named[k.name] && !slices.ContainsFunc(offerTables[table], func(alt offerKey) bool { return alt.stands == k.name && named[alt.name] }):
			return OfferRecord{}, bad(t.line, "nofieldrow", "[[%s]] has no %s; %s name the row", table, k.name, proseList(keys))
		}
	}
	switch {
	case len(r.Fields) == 0 && table.Place() == "", table == town.HireTable && !r.Off && r.Row.Terms == (town.HireTerms{}) && r.Row.Who.Equal(town.HireWho{}) && len(r.Row.Talks()) == 0:
		return OfferRecord{}, bad(t.line, "changesnothing", "[[%s]] %v changes nothing", table, r.Key())
	case r.Off && fields > 1:
		return OfferRecord{}, bad(t.line, "offalone", "[[%s]] %v switches the row off and sets other keys; off = true stands alone", table, r.Key())
	}
	return r, nil
}

// proseList is names joined as prose: "a and b", "a, b and c".
func proseList(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// townInts reads an array of integers, each from min to the bound.
func townInts(file string, p tomlPair, min int64) ([]int, error) {
	if p.val.kind != tomlArray {
		return nil, badAt(file, p.line, "mustintarr", "%s must be an array of integers, not %s", p.key, p.val.kind)
	}
	out := []int{}
	for _, v := range p.val.list {
		n, err := townInt(file, tomlPair{key: p.key, val: v, line: p.line}, min)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, nil
}

func townRecordFrom(id, file string, t tomlTable) (TownRecord, error) {
	bad := func(line int, id, format string, args ...any) error {
		return badAt(file, line, id, format, args...)
	}
	r := TownRecord{Source: Source{Mod: id, File: file, Line: t.line}}
	hasID := false
	for _, p := range t.pairs {
		var err error
		switch k, ok := townKeyNamed(p.key); {
		case p.key == "id":
			hasID = true
			r.Entry.ID, err = townInt(file, p, 1)
		case p.key == OffField:
			if p.val.kind != tomlBool {
				err = bad(p.line, "mustbool", "%s must be true or false, not %s", "off", p.val.kind)
			}
			r.Off = p.val.flag
		case ok:
			err = k.read(file, p, &r.Entry)
		default:
			err = bad(p.line, "unknownkeys", "unknown key %q in [[%s]] (keys: %s)", p.key, "town", strings.Join(townFields, ", "))
		}
		if err != nil {
			return TownRecord{}, err
		}
		if p.key != "id" {
			r.Fields = append(r.Fields, PatchField{Name: p.key, Line: p.line})
		}
	}
	switch {
	case !hasID:
		return TownRecord{}, bad(t.line, "nofield", "[[%s]] has no %s", "town", "id")
	case len(r.Fields) == 0:
		return TownRecord{}, bad(t.line, "changesnothing", "[[%s]] %v changes nothing", "town", r.Entry.ID)
	case r.Off && len(r.Fields) > 1:
		return TownRecord{}, bad(t.line, "offalone", "[[%s]] %v switches the row off and sets other keys; off = true stands alone", "town", r.Entry.ID)
	}
	return r, nil
}

// townString reads a non-empty string value.
func townString(file string, p tomlPair) (string, error) {
	switch {
	case p.val.kind != tomlString:
		return "", badAt(file, p.line, "muststr", "%s must be a string, not %s", p.key, p.val.kind)
	case strings.TrimSpace(p.val.str) == "":
		return "", badAt(file, p.line, "nonempty", "%s is empty", p.key)
	}
	return p.val.str, nil
}

const (
	// MaxHirePrice is the highest price of a hire or a squad: a seat of the
	// inn has room for six digits.
	MaxHirePrice = 999_999
	// MaxHireMen is the largest squad a mod states.
	MaxHireMen = 12
	// MaxHireLevel is the last level a definition row of either game can have.
	MaxHireLevel = 9
	// MaxHireRest is the longest rest after a march a mod states.
	MaxHireRest = 9

	maxHirePercent = 10_000
)

// townInt reads an integer value from min to 1<<20.
func townInt(file string, p tomlPair, min int64) (int, error) {
	switch {
	case p.val.kind != tomlInt:
		return 0, badAt(file, p.line, "mustint", "%s must be an integer, not %s", p.key, p.val.kind)
	case p.val.num < min || p.val.num > 1<<20:
		return 0, badAt(file, p.line, "range", "%s is %d; use %d to %d", p.key, p.val.num, min, 1<<20)
	}
	return int(p.val.num), nil
}

// Apply writes the fields the record sets into e.
func (r TownRecord) Apply(e *town.Entry) {
	e.ID = r.Entry.ID
	for _, k := range townKeys {
		if slices.ContainsFunc(r.Fields, func(f PatchField) bool { return f.Name == k.name }) {
			k.copy(e, r.Entry)
		}
	}
}

// LineOf is the line that sets field name, or the table's line.
func (r TownRecord) LineOf(name string) int {
	for _, f := range r.Fields {
		if f.Name == name {
			return f.Line
		}
	}
	return r.Line
}

func intList(file string, p tomlPair, min int64) ([]int, error) {
	bad := func(id, format string, args ...any) error {
		return badAt(file, p.line, id, format, args...)
	}
	if p.val.kind != tomlArray {
		return nil, bad("mustintarr", "%s must be an array of integers, not %s", p.key, p.val.kind)
	}
	out := []int{}
	for _, v := range p.val.list {
		if v.kind != tomlInt {
			return nil, bad("holdsnotint", "%s holds %s; use integers", p.key, v.kind)
		}
		if v.num < min || v.num > 1<<20 {
			return nil, bad("range", "%s is %d; use %d to %d", p.key, v.num, min, 1<<20)
		}
		out = append(out, int(v.num))
	}
	return out, nil
}

func stringList(file string, p tomlPair) ([]string, error) {
	if p.val.kind != tomlArray {
		return nil, badAt(file, p.line, "muststrarr", "%s must be an array of strings, not %s", p.key, p.val.kind)
	}
	out := []string{}
	for _, v := range p.val.list {
		if v.kind != tomlString {
			return nil, badAt(file, p.line, "holdsnotstr", "%s holds %s; use strings", p.key, v.kind)
		}
		out = append(out, v.str)
	}
	return out, nil
}

// townMapPoint reads map-point: an inline table of object, record, or
// point with rect.
func townMapPoint(file string, p tomlPair) (town.MapPoint, error) {
	bad := func(id, format string, args ...any) error {
		return badAt(file, p.line, id, format, args...)
	}
	var mp town.MapPoint
	if p.val.kind != tomlInline {
		return mp, bad("mappointshape", "map-point must be an inline table { object = n }, { record = true } or { point = [x, y], rect = [x, y, w, h] }, not %s", p.val.kind)
	}
	for _, q := range p.val.tbl {
		q.line = p.line
		var err error
		switch q.key {
		case "object":
			if q.val.kind != tomlInt || q.val.num < 1 || q.val.num > 1<<16 {
				err = bad("mappointobject", "map-point object must be an object number from 1")
			}
			mp.Object = int(q.val.num)
		case "record":
			if q.val.kind != tomlBool || !q.val.flag {
				err = bad("mappointrecord", "map-point record must be true")
			}
			mp.Record = true
		case "point":
			mp.Point, err = intList(file, q, 0)
		case "rect":
			mp.Rect, err = intList(file, q, 0)
		default:
			err = bad("mappointkey", "unknown key %q in map-point (keys: object, record, point, rect)", q.key)
		}
		if err != nil {
			return town.MapPoint{}, err
		}
	}
	return mp, nil
}

// WriteTowns writes entries as a towns file ParseTowns reads: the lines of
// head as comments, then one [[town]] table per entry holding its id, every
// key of townKeys the entry has a value for, and off = false. The file is
// read back through ParseTowns, and an entry it does not give back unchanged
// is an error, so the file never holds a value its entry does not. Each of
// rows, rows of a tavern catalog, follows as a table of its building with
// its key and the fields it holds, written by the row file shell.
func WriteTowns(head []string, entries []town.Entry, rows ...town.OfferRow) ([]byte, error) {
	var comments strings.Builder
	for _, l := range head {
		if strings.ContainsAny(l, "\r\n") {
			return nil, refuseWords("towncomment", "a comment line of %s holds a line break", TownsFile)
		}
		comments.WriteString(strings.TrimRight("# "+l, " ") + "\n")
	}
	given := TownData{Records: make([]TownRecord, len(entries))}
	for i, e := range entries {
		rec := TownRecord{Entry: e}
		for _, k := range townKeys {
			_, ok, err := k.write(e)
			if err != nil {
				return nil, refuseIn("editor.mod.wrap.town", fmt.Errorf("town %d: %s: %w", e.ID, k.name, err), err, e.ID, k.name)
			}
			if ok {
				rec.Fields = append(rec.Fields, PatchField{Name: k.name})
				continue
			}
			// A value the file writes no line for is lost when read back.
			var held town.Entry
			k.copy(&held, e)
			if !sameTownEntry(held, town.Entry{}) {
				return nil, fmt.Errorf("town %d of the written %s does not read back as its entry: %s has no line", e.ID, TownsFile, k.name)
			}
		}
		rec.Fields = append(rec.Fields, PatchField{Name: OffField})
		given.Records[i] = rec
	}
	for _, r := range rows {
		given.Offers = append(given.Offers, OfferRecordOf(town.TavernTable.Of(r), r, false))
	}
	return writeRowFile([]byte(comments.String()), given, rowFile[TownData]{
		parse: func(data []byte) (TownData, error) {
			records, offers, err := ParseTowns("", TownsFile, data)
			return TownData{Records: records, Offers: offers}, err
		},
		rows: townDataRows,
		wrap: func(err error) error {
			return fmt.Errorf("the written %s does not read back: %w", TownsFile, err)
		},
		write: func(source []byte, _, _ []sourceRow) ([]byte, error) {
			return layTowns(source, entries, given.Offers)
		},
	})
}

// layTowns is the towns file of comments, the source, with one [[town]]
// table per entry and the offer tables after them, in the layout WriteTowns
// states.
func layTowns(comments []byte, entries []town.Entry, offers []OfferRecord) ([]byte, error) {
	var b strings.Builder
	b.Write(comments)
	for i, e := range entries {
		if i > 0 || len(comments) > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "[[town]]\n%-11s = %d\n", "id", e.ID)
		for _, k := range townKeys {
			v, ok, err := k.write(e)
			if err != nil {
				return nil, refuseIn("editor.mod.wrap.town", fmt.Errorf("town %d: %s: %w", e.ID, k.name, err), err, e.ID, k.name)
			}
			if ok {
				fmt.Fprintf(&b, "%-11s = %s\n", k.name, v)
			}
		}
		fmt.Fprintf(&b, "%-11s = false\n", OffField)
	}
	if len(offers) > 0 && b.Len() > 0 {
		b.WriteString("\n")
	}
	out := []byte(b.String())
	if len(offers) > 0 {
		return WriteOfferRows(out, nil, offers)
	}
	return out, nil
}

// sameTownEntry reports whether a and b hold the same values, an empty list
// the same as none.
func sameTownEntry(a, b town.Entry) bool {
	norm := func(e town.Entry) town.Entry {
		for _, l := range []*[]int{&e.Missions, &e.MapPoint.Point, &e.MapPoint.Rect} {
			if len(*l) == 0 {
				*l = nil
			}
		}
		if len(e.Cite) == 0 {
			e.Cite = nil
		}
		return e
	}
	return reflect.DeepEqual(norm(a), norm(b))
}

// OfferRecordOf is the record of table that states row whole: its key and
// every other key of the table that holds a value. An off record states the
// key in its one chapter and off alone.
func OfferRecordOf(table town.OfferTable, row town.OfferRow, off bool) OfferRecord {
	row.Place = table.Place()
	r := OfferRecord{Table: table, Row: row, Off: off}
	if off {
		r.Row = town.ChapterOffer(row.Town, row.Chapter(), row.NPC, row.Topic)
		r.Row.Place, r.Row.Order = row.Place, table.Key(row).Order
		if table == town.HireTable {
			r.Row = town.OfferRow{}
			r.Row.Hire, r.Row.From = row.Hire, row.From
		}
		r.Fields = []PatchField{{Name: OffField}}
		return r
	}
	for _, k := range offerTables[table] {
		if !k.key && (k.has == nil || k.has(row)) {
			r.Fields = append(r.Fields, PatchField{Name: k.name})
		}
	}
	return r
}

// OfferValue is the value of key in row r of table as the towns file writes
// it, and whether the row holds one.
func OfferValue(table town.OfferTable, key string, r town.OfferRow) (string, bool) {
	i := slices.IndexFunc(offerTables[table], func(k offerKey) bool { return k.name == key })
	if i < 0 {
		return "", false
	}
	k := offerTables[table][i]
	if k.has != nil && !k.has(r) {
		return "", false
	}
	return k.write(r), true
}

// SetOfferValue reads text, a value as the towns file writes it, into key
// of row r of table as the file reader reads it, or none for ""; a refusal
// names the key.
func SetOfferValue(table town.OfferTable, key, text string, r *town.OfferRow) error {
	i := slices.IndexFunc(offerTables[table], func(k offerKey) bool { return k.name == key })
	if i < 0 {
		return refuseWords("offerkey", "[[%s]] has no key %q", table, key)
	}
	if text == "" {
		offerTables[table][i].copy(r, town.OfferRow{})
		return nil
	}
	tables, err := parseTOML([]byte(key + " = " + text))
	if err != nil || len(tables) == 0 || len(tables[0].pairs) != 1 {
		return refuseWords("offervalue", "%s: %q is not one value", key, text)
	}
	return offerTables[table][i].read(TownsFile, tables[0].pairs[0], r)
}

// offerPairs are the pairs record r writes: the keys that name its row and
// hold a value, then each key it sets, or off = true after its key. A key set
// in place of a key part is written without the part. A
// tavern row that named no town names none again while it stands in the
// default town.
func offerPairs(r OfferRecord) []missionPair {
	var out []missionPair
	for _, k := range offerTables[r.Table] {
		named := slices.ContainsFunc(r.Fields, func(f PatchField) bool { return f.Name == k.name })
		if k.name == "town" && r.TownDefault && r.Row.Town == TavernTownDefault {
			continue
		}
		if r.Goods() && k.key && k.write(r.Row) == "0" || k.key && standsNamed(r, k.name) {
			continue
		}
		if k.key && (k.has == nil || k.has(r.Row)) || named && (!r.Off || k.names) {
			out = append(out, missionPair{k.name, k.write(r.Row)})
		}
	}
	if r.Off {
		out = append(out, missionPair{OffField, "true"})
	}
	return out
}

// standsNamed reports that r sets the key that names its row in place of key.
func standsNamed(r OfferRecord, key string) bool {
	return slices.ContainsFunc(offerTables[r.Table], func(k offerKey) bool {
		return k.names && k.stands == key && slices.ContainsFunc(r.Fields, func(f PatchField) bool { return f.Name == k.name })
	})
}

// townPairs are the pairs record r writes: its id, then each key it sets in
// the catalog's key order, or off = true alone.
func townPairs(r TownRecord) ([]missionPair, error) {
	out := []missionPair{{"id", strconv.Itoa(r.Entry.ID)}}
	if r.Off {
		return append(out, missionPair{OffField, "true"}), nil
	}
	for _, k := range townKeys {
		if !slices.ContainsFunc(r.Fields, func(f PatchField) bool { return f.Name == k.name }) {
			continue
		}
		v, ok, err := k.write(r.Entry)
		if err != nil {
			return nil, refuseIn("editor.mod.wrap.town", fmt.Errorf("town %d: %s: %w", r.Entry.ID, k.name, err), err, r.Entry.ID, k.name)
		}
		if !ok {
			return nil, fmt.Errorf("town %d: %s holds no value %s can write", r.Entry.ID, k.name, TownsFile)
		}
		out = append(out, missionPair{k.name, v})
	}
	if slices.ContainsFunc(r.Fields, func(f PatchField) bool { return f.Name == OffField }) {
		out = append(out, missionPair{OffField, "false"})
	}
	return out, nil
}

// WriteOfferRows is WriteTownData over the offer records alone: every
// [[town]] table stays as written.
func WriteOfferRows(source []byte, before, after []OfferRecord) ([]byte, error) {
	return WriteTownData(source, TownData{Offers: before}, TownData{Offers: after})
}

// WriteTownData is the towns file source with the records before, the ones
// it holds, made the records after, by the one row writer: a record keeps its
// table's lines when after holds a record of its line, a record of no line of
// source is appended and a record after lacks leaves. A [[town]] table
// before holds no record of stays as written.
func WriteTownData(source []byte, before, after TownData) ([]byte, error) {
	return writeRowFile(source, after, rowFile[TownData]{
		parse: func(data []byte) (TownData, error) {
			records, offers, err := ParseTowns("", TownsFile, data)
			return TownData{Records: records, Offers: offers}, err
		},
		rows: townDataRows,
		file: TownsFile,
		pad:  offerRowsPad,
		plan: func(source []byte) ([]sourceRow, []sourceRow, error) {
			return townPlan(source, before, after)
		},
	})
}

// townDataRows is the town records and the offer rows as the row writer
// sees them, in the order of their tables in the file; a record of no line
// follows them, towns first.
func townDataRows(d TownData) ([]sourceRow, error) {
	type placed struct {
		line int
		row  sourceRow
	}
	var rows, fresh []placed
	for i, r := range d.Records {
		pairs, err := townPairs(r)
		if err != nil {
			return nil, err
		}
		row := placed{r.Line, sourceRow{table: "town", identity: "town " + strconv.Itoa(i), pairs: pairs}}
		if r.Line > 0 {
			rows = append(rows, row)
		} else {
			fresh = append(fresh, row)
		}
	}
	for i, r := range d.Offers {
		row := placed{r.Line, sourceRow{table: string(r.Table), identity: "offer " + strconv.Itoa(i), pairs: offerPairs(r)}}
		if r.Line > 0 {
			rows = append(rows, row)
		} else {
			fresh = append(fresh, row)
		}
	}
	slices.SortStableFunc(rows, func(a, b placed) int { return cmp.Compare(a.line, b.line) })
	out := make([]sourceRow, 0, len(rows)+len(fresh))
	for _, r := range append(rows, fresh...) {
		out = append(out, r.row)
	}
	return out, nil
}

// townPlan is the rows of the towns file source and the rows it is to hold:
// the records before, the ones the file held, made the records after. A table
// before holds no record of is kept with the pairs the source gives it.
func townPlan(source []byte, before, after TownData) ([]sourceRow, []sourceRow, error) {
	tables, err := parseTOMLWith(source, tomlOptions{arrays: true})
	if err != nil {
		return nil, nil, fileError(TownsFile, err)
	}
	held, _, err := ParseTowns("", TownsFile, source)
	if err != nil {
		return nil, nil, err
	}
	identity := func(line int) string { return "line " + strconv.Itoa(line) }
	offer := func(r OfferRecord, line int) sourceRow {
		return sourceRow{table: string(r.Table), identity: identity(line), pairs: offerPairs(r)}
	}
	var old, next []sourceRow
	lines := map[int]bool{}
	for _, t := range tables[1:] {
		lines[t.line] = true
		if t.name == "town" && t.array {
			i := slices.IndexFunc(before.Records, func(r TownRecord) bool { return r.Line == t.line })
			if i < 0 {
				kept := sourceRow{table: t.name, identity: identity(t.line)}
				if k := slices.IndexFunc(held, func(r TownRecord) bool { return r.Line == t.line }); k >= 0 {
					if kept.pairs, err = townPairs(held[k]); err != nil {
						return nil, nil, err
					}
				}
				old, next = append(old, kept), append(next, kept)
				continue
			}
			was, err := townPairs(before.Records[i])
			if err != nil {
				return nil, nil, err
			}
			old = append(old, sourceRow{table: "town", identity: identity(t.line), pairs: was})
			if j := slices.IndexFunc(after.Records, func(r TownRecord) bool { return r.Line == t.line }); j >= 0 {
				now, err := townPairs(after.Records[j])
				if err != nil {
					return nil, nil, err
				}
				next = append(next, sourceRow{table: "town", identity: identity(t.line), pairs: now})
			}
			continue
		}
		if _, ok := offerTables[town.OfferTable(t.name)]; !ok || !t.array {
			kept := sourceRow{table: t.name, identity: identity(t.line)}
			old, next = append(old, kept), append(next, kept)
			continue
		}
		i := slices.IndexFunc(before.Offers, func(r OfferRecord) bool { return r.Line == t.line })
		if i < 0 {
			return nil, nil, fmt.Errorf("%s: no record of the [[%s]] table at line %d", TownsFile, t.name, t.line)
		}
		old = append(old, offer(before.Offers[i], t.line))
		if j := slices.IndexFunc(after.Offers, func(r OfferRecord) bool { return r.Line == t.line }); j >= 0 {
			next = append(next, offer(after.Offers[j], t.line))
		}
	}
	for i, r := range after.Records {
		if !lines[r.Line] {
			pairs, err := townPairs(r)
			if err != nil {
				return nil, nil, err
			}
			next = append(next, sourceRow{table: "town", identity: "new town " + strconv.Itoa(i), pairs: pairs})
		}
	}
	for i, r := range after.Offers {
		if !lines[r.Line] {
			next = append(next, sourceRow{table: string(r.Table), identity: "new " + strconv.Itoa(i), pairs: offerPairs(r)})
		}
	}
	return old, next, nil
}

// offerRowsPad is the key column of an offer row: each key padded to seven,
// the one column of the offer rows of a towns file.
func offerRowsPad(key string) string { return fmt.Sprintf("%-7s", key) }

func writeIntList(list []int) string {
	parts := make([]string, len(list))
	for i, n := range list {
		parts[i] = strconv.Itoa(n)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// writeTownMapPoint is p as the inline table townMapPoint reads; false when
// p names no source.
func writeTownMapPoint(p town.MapPoint) (string, bool) {
	var parts []string
	if p.Object != 0 {
		parts = append(parts, "object = "+strconv.Itoa(p.Object))
	}
	if p.Record {
		parts = append(parts, "record = true")
	}
	if p.Point != nil {
		parts = append(parts, "point = "+writeIntList(p.Point))
	}
	if p.Rect != nil {
		parts = append(parts, "rect = "+writeIntList(p.Rect))
	}
	if len(parts) == 0 {
		return "", false
	}
	return "{ " + strings.Join(parts, ", ") + " }", true
}
