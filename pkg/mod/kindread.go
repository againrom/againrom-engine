package mod

import (
	"bytes"
	"fmt"
	"image/png"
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
	return d.Screens.CheckSlots()
}

// readSpeakers reads the mod's speaker records. A picture the record names is
// read here, so a missing one refuses the launch at its line.
func readSpeakers(r DataReader, d *Data, rel string, src []byte) error {
	speakers, err := ReadSpeakers(r.Mod, r.Dir, rel, src, r.Draft)
	if err != nil {
		return err
	}
	d.Speakers.Speakers = append(d.Speakers.Speakers, speakers.Speakers...)
	return nil
}

// ReadSpeakers parses a speakers file of the mod at dir and reads the picture
// each record names, refusing a missing one at its line. A picture pending
// holds is taken from there and not from the mod, for a file not written yet.
func ReadSpeakers(id, dir, rel string, src []byte, pending func(rel string) ([]byte, bool)) (SpeakerData, error) {
	speakers, err := ParseSpeakers(id, rel, src)
	if err != nil {
		return SpeakerData{}, err
	}
	for i := range speakers.Speakers {
		s := &speakers.Speakers[i]
		s.Dir = dir
		if s.Picture == "" {
			continue
		}
		data, err := readPicture(SpeakerPicture, dir, "picture", s.Picture, pending, pictureFailAt(rel, s.fieldLine("picture")))
		if err != nil {
			return SpeakerData{}, err
		}
		s.PictureBytes = data
	}
	return speakers, nil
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

func readStructures(r DataReader, d *Data, rel string, src []byte) error {
	list, err := ReadStructures(r.Mod, r.Dir, rel, src, r.Draft)
	if err != nil {
		return err
	}
	d.Structures.Structures = append(d.Structures.Structures, list.Structures...)
	return nil
}

func readObjects(r DataReader, d *Data, rel string, src []byte) error {
	list, err := ReadObjects(r.Mod, r.Dir, rel, src, r.Draft)
	if err != nil {
		return err
	}
	d.Objects.Objects = append(d.Objects.Objects, list.Objects...)
	return nil
}

func readCreatures(r DataReader, d *Data, rel string, src []byte) error {
	list, err := ReadCreatures(r.Mod, r.Dir, rel, src, r.Draft)
	if err != nil {
		return err
	}
	d.Creatures.Creatures = append(d.Creatures.Creatures, list.Creatures...)
	return nil
}

func readCompanions(r DataReader, d *Data, rel string, src []byte) error {
	joins, err := ParseCompanions(r.Mod, rel, src)
	if err != nil {
		return err
	}
	d.Companions.Joins = append(d.Companions.Joins, joins.Joins...)
	return nil
}

func readWeaponBodies(r DataReader, d *Data, rel string, src []byte) error {
	weapons, err := ParseWeaponBodies(r.Mod, rel, src)
	if err != nil {
		return err
	}
	d.Bodies.Weapons = append(d.Bodies.Weapons, weapons...)
	return nil
}

func readBodies(r DataReader, d *Data, rel string, src []byte) error {
	bodies, err := ParseBodies(r.Mod, rel, src)
	if err != nil {
		return err
	}
	for i := range bodies {
		bodies[i].Dir = r.Dir
	}
	d.Bodies.Bodies = append(d.Bodies.Bodies, bodies...)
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
	for i := range records {
		t := &records[i]
		t.Dir = r.Dir
		if slices.ContainsFunc(t.Fields, func(f PatchField) bool { return f.Name == "picture" }) {
			data, path, err := TownPicture.ReadIn(r.Dir, t.Entry.Picture)
			if err != nil {
				return WithWords(&ItemFileError{File: rel, Line: t.LineOf("picture"), Msg: fmt.Sprintf("picture %q: %v", t.Entry.Picture, err)}, err)
			}
			if _, err := png.Decode(bytes.NewReader(data)); err != nil {
				return badAt(rel, t.LineOf("picture"), "notpng", "picture %q is not a PNG: %v", t.Entry.Picture, err)
			}
			t.PictureFile = &TownDescriptionFile{Path: path, Data: data, Dir: r.Dir}
			t.Entry.Picture = ModDescriptionName(r.Mod, path)
		}
		if !slices.ContainsFunc(t.Fields, func(f PatchField) bool { return f.Name == "description" }) ||
			!TownDescription.Names(t.Entry.Description) {
			continue
		}
		data, path, err := TownDescription.ReadIn(r.Dir, t.Entry.Description)
		if err != nil {
			return WithWords(&ItemFileError{File: rel, Line: t.LineOf("description"), Msg: fmt.Sprintf("description %q: %v", t.Entry.Description, err)}, err)
		}
		t.Description = &TownDescriptionFile{Path: path, Data: data, Dir: r.Dir}
		t.Entry.Description = ModDescriptionName(r.Mod, path)
	}
	d.Towns.Records = append(d.Towns.Records, records...)
	return nil
}

// ResolveTavernRows gives each tavern row that names its mission by key
// the number of the mod's mission row of that key, and reads the mod's
// dialogue folder for the rows that name a talk, unless d holds it: a key
// no row holds, and a talk the folder does not hold or whose pages offer
// replies, refuse the launch at the row's line.
func ResolveTavernRows(r DataReader, d *Data, rel string, rows []OfferRecord) error {
	for i := range rows {
		row := &rows[i].Row
		line := func(key string) int {
			if j := slices.IndexFunc(rows[i].Fields, func(f PatchField) bool { return f.Name == key }); j >= 0 {
				return rows[i].Fields[j].Line
			}
			return rows[i].Line
		}
		if row.MissionKey != "" {
			m, ok := d.Missions.Find(r.Mod, row.MissionKey)
			if !ok {
				return badAt(rel, line("mission"), "missionrow", "mission %q is not the key of a mission row of mod %q", row.MissionKey, r.Mod)
			}
			row.Topic, row.Kind = m.Number, town.OfferMission
		}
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
		if _, err := DialoguePages(ModDialogs, files, PageRef{Key: "talk", Name: row.Talk.Name, File: rel, Line: line("talk")}); err != nil {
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
			if first, dup := d.spellFields[key]; dup {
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
		for _, p := range []*SpellPicture{&row.Icon, &row.Cast, &row.Burst} {
			if p.Set {
				p.Dir = r.Dir
			}
		}
	}
	d.Spells.Rows = append(d.Spells.Rows, spells.Rows...)
	d.spellSettings = r.Settings
	return nil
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
