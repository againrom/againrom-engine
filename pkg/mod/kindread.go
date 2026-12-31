package mod

import (
	"bytes"
	"errors"
	"fmt"
	"slices"

	"againrom/pkg/rules"
	"againrom/pkg/town"
)

// The readers of the declared kinds. Each parses one file of one mod,
// refusing a value at its file and line, and adds the records to the set's
// data, refusing what a kept kind refuses across mods.

func readItems(r DataReader, d *Data, rel string, src []byte) error {
	look, err := r.text()
	if err != nil {
		return err
	}
	items, err := parseItems(r.Mod, r.Dir, rel, src, look, r.Lang)
	if err != nil {
		return err
	}
	if !slices.Contains(d.Items.Mods, r.Mod) {
		d.Items.Mods = append(d.Items.Mods, r.Mod)
	}
	d.Items.Positions = append(d.Items.Positions, items.Positions...)
	d.Items.Rows = append(d.Items.Rows, items.Rows...)
	d.Items.Changes = append(d.Items.Changes, items.Changes...)
	return nil
}

func readCharacters(r DataReader, d *Data, rel string, src []byte) error {
	look, err := r.text()
	if err != nil {
		return err
	}
	chars, err := ParseCharacters(r.Mod, rel, src, look, r.Lang)
	if err != nil {
		return err
	}
	d.Characters.Rows = append(d.Characters.Rows, chars.Rows...)
	return nil
}

func readScreens(r DataReader, d *Data, rel string, src []byte) error {
	look, err := r.text()
	if err != nil {
		return err
	}
	screens, err := ParseScreens(r.Mod, rel, src, look, r.Lang)
	if err != nil {
		return err
	}
	d.Screens.Screens = append(d.Screens.Screens, screens.Screens...)
	return d.Screens.CheckActions()
}

// openHeldSpeakers holds the speakers file src of the mod id at dir, nil
// when the mod holds none, and each record's picture, refusing a record or
// picture the run would refuse.
func openHeldSpeakers(id, dir, rel string, src []byte, hold func(rel string, b []byte)) error {
	records, err := ReadSpeakers(id, dir, rel, src, nil)
	if err != nil {
		return err
	}
	hold(rel, bytes.Clone(src))
	for _, r := range records.Speakers {
		if r.Picture != "" {
			hold(r.Picture, bytes.Clone(r.PictureBytes))
		}
	}
	return nil
}

func readMissions(r DataReader, d *Data, rel string, src []byte) error {
	look, err := r.text()
	if err != nil {
		return err
	}
	missions, err := ParseMissions(r.Mod, rel, src, look, r.Lang)
	if err != nil {
		return err
	}
	for _, m := range missions.Missions {
		if !m.Off {
			if err := m.ReadFiles(r.Dir); err != nil {
				return err
			}
		}
		d.Missions.Missions = append(d.Missions.Missions, m)
	}
	d.Missions.Points = append(d.Missions.Points, missions.Points...)
	d.Missions.loaded(r.Mod)
	return nil
}

// readTowns reads the mod's layer over the town catalog. A description
// that names a file of the mod is read here, so a missing or unreadable one
// refuses the launch at its line; the catalog decoder judges it when the
// layer is applied.
func readTowns(r DataReader, d *Data, rel string, src []byte) error {
	records, rows, err := ParseTowns(r.Mod, rel, src)
	if err != nil {
		return err
	}
	var look func(string) (string, bool)
	for i := range records {
		if records[i].Entry.NameKey != "" || records[i].Entry.BriefKey != "" {
			if look, err = r.text(); err != nil {
				return err
			}
			break
		}
	}
	ResolveTownNames(records, look)
	if err := ResolveTavernRows(r, d, rel, rows); err != nil {
		return err
	}
	d.Towns.Offers = append(d.Towns.Offers, rows...)
	if err := ResolveTownFiles(r, rel, records); err != nil {
		return err
	}
	d.Towns.Records = append(d.Towns.Records, records...)
	return nil
}

// ResolveTownFiles reads the picture and the description file each record
// names, the editor's draft before the mod's file, and refuses a bad one at
// its line.
func ResolveTownFiles(r DataReader, rel string, records []TownRecord) error {
	for i := range records {
		t := &records[i]
		t.Dir = r.Dir
		if slices.ContainsFunc(t.Fields, func(f PatchField) bool { return f.Name == "picture" }) {
			data, path, err := r.named(TownPicture, "picture", t.Entry.Picture, pictureFailAt(rel, t.LineOf("picture")))
			if err != nil {
				return err
			}
			if _, err := DecodePNG(data); err != nil {
				if large := (*WordRefusal)(nil); errors.As(err, &large) {
					return atRow(rel, t.LineOf("picture"), err)
				}
				return badAt(rel, t.LineOf("picture"), "notpng", "picture %q is not a PNG: %v", t.Entry.Picture, err)
			}
			t.PictureFile = &TownDescriptionFile{Path: path, Data: data, Dir: r.Dir}
			t.Entry.Picture = ModDescriptionName(r.Mod, path)
		}
		if !slices.ContainsFunc(t.Fields, func(f PatchField) bool { return f.Name == "description" }) ||
			!TownDescription.Names(t.Entry.Description) {
			continue
		}
		data, path, err := r.named(TownDescription, "description", t.Entry.Description, pictureFailAt(rel, t.LineOf("description")))
		if err != nil {
			return err
		}
		t.Description = &TownDescriptionFile{Path: path, Data: data, Dir: r.Dir, Drafts: r.townArtDrafts(data)}
		t.Entry.Description = ModDescriptionName(r.Mod, path)
	}
	return nil
}

// named is readPicture over r's drafts for the file a town's field names,
// with its clean path; a draft that takes the file out is a missing file.
func (r DataReader) named(ref Reference, field, value string, fail func(string) error) ([]byte, string, error) {
	var pending func(string) ([]byte, bool)
	rel, err := ref.Path(value)
	if err == nil && r.Draft != nil {
		b, drafted := r.Draft(rel)
		if drafted && b == nil {
			gone := noModFile(rel)
			return nil, "", WithWords(fail(fmt.Sprintf("%s %q: %v", field, value, gone)), gone)
		}
		pending = func(string) ([]byte, bool) { return b, drafted }
	}
	b, err := readPicture(ref, r.Dir, field, value, pending, fail)
	return b, rel, err
}

// townArtDrafts are the drafts of the art files the description data names.
func (r DataReader) townArtDrafts(data []byte) map[string][]byte {
	if r.Draft == nil {
		return nil
	}
	d, err := town.Parse(data)
	if err != nil {
		return nil // the catalog check refuses it
	}
	files, _ := TownArtFiles(d)
	var out map[string][]byte
	for _, f := range files {
		if b, _ := r.Draft(f.Path); b != nil {
			if out == nil {
				out = map[string][]byte{}
			}
			out[f.Path] = b
		}
	}
	return out
}

// lineOf is the line of key in r's table, the table's own without the key.
func (r OfferRecord) lineOf(key string) int {
	if i := slices.IndexFunc(r.Fields, func(f PatchField) bool { return f.Name == key }); i >= 0 {
		return r.Fields[i].Line
	}
	return r.Line
}

// NumberOffers gives each offer row of mod id that names its mission by key
// the number of the mod's mission row of that key. It numbers every row it
// can, then refuses at its line a key no row holds, or a row that two tables
// name once the numbers stand.
func NumberOffers(id, rel string, missions MissionData, rows []OfferRecord) (err error) {
	var own []OfferRecord
	for i := range rows {
		if rows[i].Mod != id {
			continue
		}
		row := &rows[i].Row
		if row.MissionKey == "" {
			own = append(own, rows[i])
			continue
		}
		if m, ok := missions.Find(id, row.MissionKey); ok {
			row.Topic, row.Kind = m.Number, town.OfferMission
		} else if err == nil {
			err = badAt(rel, rows[i].lineOf("mission"), "missionrow", "mission %q is not the key of a mission row of mod %q", row.MissionKey, id)
		}
		own = append(own, rows[i])
	}
	if err != nil {
		return err
	}
	return offerNamedTwice(rel, own)
}

// ResolveTavernRows numbers the rows that name a mission by key (NumberOffers)
// and reads the mod's dialogue folder for the rows that name a talk, unless d
// holds it: a talk the folder does not hold refuses the launch at the row's
// line.
func ResolveTavernRows(r DataReader, d *Data, rel string, rows []OfferRecord) error {
	if err := NumberOffers(r.Mod, rel, d.Missions, rows); err != nil {
		return err
	}
	for i := range rows {
		row, line := &rows[i].Row, rows[i].lineOf
		if row.Talk.Name == "" {
			continue
		}
		files, ok := d.Towns.Dialogues[r.Mod]
		if !ok {
			var err error
			if files, err = readDialogueFolder(r.Dir, ModDialogs, rel, line("talk")); err != nil {
				return err
			}
			if d.Towns.Dialogues == nil {
				d.Towns.Dialogues = map[string]map[string][]byte{}
			}
			d.Towns.Dialogues[r.Mod] = files
		}
		if _, err := NamedDialogue(ModDialogs, files, PageRef{Key: "talk", Name: row.Talk.Name, File: rel, Line: line("talk")}); err != nil {
			return err
		}
	}
	return nil
}

// readSettings validates a settings file; the settings themselves are read
// by LoadSettings before the mod's script runs.
func readSettings(_ DataReader, d *Data, rel string, src []byte) error {
	list, err := ParseSettings(src)
	if err != nil {
		return inFile(rel, err)
	}
	d.Settings.Settings = append(d.Settings.Settings, list...)
	return nil
}

func readSpells(r DataReader, d *Data, rel string, src []byte) error {
	spells, err := ParseSpells(r.Mod, rel, src, settingOf(r.Settings))
	if err != nil {
		return err
	}
	bad := func(line int, id, format string, args ...any) error {
		return badAt(rel, line, id, format, args...)
	}
	if d.spellGlobals == nil {
		d.spellGlobals, d.spellFields = map[string]string{}, map[string]string{}
	}
	for _, k := range spells.Global.Globals() {
		if first, dup := d.spellGlobals[k.Key]; dup {
			return bad(k.Line, "kind.isalreadysetby", "%s is already set by mod %q", k.Key, first)
		}
		d.spellGlobals[k.Key] = r.Mod
	}
	for _, row := range spells.Rows {
		for _, f := range spellFieldsOf(row) {
			key := rules.SpellKey(row.Target) + " " + f.name
			if first, dup := d.spellFields[key]; dup && !(spellCopied[f.name] && d.Spells.bringsAlike(row)) {
				return bad(f.line, "kind.ofisalreadyset", "%s of %q is already set by mod %q", f.name, row.Target, first)
			}
			d.spellFields[key] = r.Mod
		}
	}
	g := &d.Spells.Global
	merge := func(dst *SpellRatio, src SpellRatio) {
		if src.Set {
			*dst = src
		}
	}
	merge(&g.Damage, spells.Global.Damage)
	merge(&g.Heal, spells.Global.Heal)
	merge(&g.Mana, spells.Global.Mana)
	merge(&g.Range, spells.Global.Range)
	merge(&g.Radius, spells.Global.Radius)
	merge(&g.Duration, spells.Global.Duration)
	mergeTable := func(dst *SpellTable, src SpellTable) {
		if src.Set {
			*dst = src
		}
	}
	mergeTable(&g.Power, spells.Global.Power)
	mergeTable(&g.DamageFactor, spells.Global.DamageFactor)
	mergeTable(&g.RangeBonus, spells.Global.RangeBonus)
	mergeTable(&g.DurationFactor, spells.Global.DurationFactor)
	if b := spells.Global; b.BookSize.Set {
		g.BookSize, g.BookSizeMod, g.BookSizeFile = b.BookSize, b.BookSizeMod, b.BookSizeFile
	}
	if spells.Global.Line != 0 {
		g.Line = spells.Global.Line
	}
	for i := range spells.Rows {
		row := &spells.Rows[i]
		row.Dir = r.Dir
		for _, p := range []*SpellPicture{&row.Icon, &row.Cast, &row.Burst, &row.CastSound, &row.BurstSound} {
			if p.Set {
				p.Dir = r.Dir
			}
		}
	}
	if err := takeWords(r, spells.Rows, func(row *SpellRow) (string, *string) { return row.Name.Val, &row.Word }); err != nil {
		return err
	}
	d.Spells.Rows = append(d.Spells.Rows, spells.Rows...)
	d.spellSettings = r.Settings
	return nil
}

// spellCopied are the fields the editor's copy of a spell of the other game
// writes. Two mods may each bring the spell with the same numbers: the later
// mod's name, pictures and sounds stand. Any other field two mods set is
// refused, and so are two mods whose numbers differ.
var spellCopied = map[string]bool{"name": true, "table": true, "effects": true, "icon": true, "cast": true, "burst": true,
	"cast_sound": true, "burst_sound": true, "imported": true}

// bringsAlike reports that another mod's row of d brings row's spell with the
// numbers row brings it with.
func (d SpellData) bringsAlike(row SpellRow) bool {
	return row.Brings() && slices.ContainsFunc(d.Rows, func(r SpellRow) bool {
		return r.Mod != row.Mod && rules.SpellKey(r.Target) == rules.SpellKey(row.Target) && slices.Equal(r.Table, row.Table) && r.Effects.Val == row.Effects.Val
	})
}

type spellField struct {
	name string
	line int
}

func spellFieldsOf(r SpellRow) []spellField {
	var out []spellField
	add := func(name string, v SpellInt) {
		if v.Set {
			out = append(out, spellField{name, v.Line})
		}
	}
	add("mana", r.Mana)
	add("range", r.Range)
	add("radius", r.Radius)
	add("rays", r.Rays)
	add("duration", r.Duration)
	add("area_duration", r.AreaLife)
	add("damage", r.DamageMax)
	for f, t := range r.Formulas() {
		if t.Set {
			out = append(out, spellField{rules.SpellFormula(f).String(), t.Line})
		}
	}
	if r.HealHostile.Set {
		out = append(out, spellField{"heal_hostile", r.HealHostile.Line})
	}
	if r.SelfCast.Set {
		out = append(out, spellField{"self_cast", r.SelfCast.Line})
	}
	if r.AreaHits.Set {
		out = append(out, spellField{"area_hits", r.AreaHits.Line})
	}
	if r.Off.Set {
		out = append(out, spellField{"off", r.Off.Line})
	}
	add("book_position", r.BookPosition)
	for _, p := range r.Pictures() {
		out = append(out, spellField{p.Field, p.Picture.Line})
	}
	for _, p := range r.Sounds() {
		out = append(out, spellField{p.Field, p.Picture.Line})
	}
	for _, t := range []struct {
		name string
		v    SpellChoice
	}{{"name", r.Name}, {"effects", r.Effects}} {
		if t.v.Set {
			out = append(out, spellField{t.name, t.v.Line})
		}
	}
	if r.Brings() {
		out = append(out, spellField{"table", r.TableLine})
	}
	if r.Imported.Set {
		out = append(out, spellField{"imported", r.Imported.Line})
	}
	if e := r.Effect; e != nil {
		if e.Kind != "" {
			out = append(out, spellField{"effect.kind", e.Line})
		}
		if e.Mode != "" {
			out = append(out, spellField{"effect.mode", e.Line})
		}
		add("effect.magnitude", SpellInt{Set: e.Magnitude.Set, Line: e.Line})
		add("effect.duration", SpellInt{Set: e.Duration.Set, Line: e.Line})
	}
	return out
}
