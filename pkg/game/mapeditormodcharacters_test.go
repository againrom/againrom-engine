package game

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/internal/witness"
	"againrom/pkg/data"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/render/text"
	"againrom/pkg/ui"
)

func charactersPage(t *testing.T, lang string) (*MapInspector, *mapInspectionEdits, string) {
	t.Helper()
	x, s := contextEditor(t)
	charactersInstall(t, x, lang)
	folder := filepath.Join(t.TempDir(), "authored-map")
	doc, err := s.SetWorkspaceField("package", "folder", folder)
	if err != nil || doc == nil {
		t.Fatalf("new mod: %v", err)
	}
	return x, doc.Edits.(*mapInspectionEdits), folder
}

// charactersInstall makes x's install the fixture of the character pages in
// language lang: its base, item table, four guards and two faces.
func charactersInstall(t *testing.T, x *MapInspector, lang string) {
	t.Helper()
	x.setEditorMod(nil)
	x.archives.Base.Profile.Language = map[string]string{"en": "english", "ru": "russian"}[lang]
	entry := map[string]string{"en": "english 0", "ru": "russian 1"}[lang]
	writeTestPlayInput(t, filepath.Join(x.archives.Root, MainArchive), synth.Archive([]synth.File{{Path: "id", Data: []byte(entry)}}))
	for _, name := range []string{GraphicsArchive, WorldArchive, MoviesArchive} {
		writeTestPlayInput(t, filepath.Join(x.archives.Root, name), synth.Archive(nil))
	}
	if got := BaseID(InspectInstall(x.archives.Root)); got != "rom1-"+lang {
		t.Fatalf("fixture base %q", got)
	}
	if lang == "ru" {
		x.font = &text.Font{Selector: text.SelectorConverting}
	}
	table := fixtureItemTable(10, 5, 5)
	rows := dbCollection{{}}
	for i := 1; i <= 4; i++ {
		p := humansParams(int32(30+i), 0, 2)
		p[0], p[1], p[2], p[3] = int32(30+i), 15, 10, 12
		p[data.HumanSlotTypeID], p[data.HumanSlotGender], p[0x18] = 20, 0, int32(100+i)
		rows = append(rows, dbEntry{name: fmt.Sprintf("Guard_%d", i), params: p})
	}
	table.Humans = rows
	x.table = table
	dir, _ := data.FigureFor(20, 2, 0)
	for _, face := range []int{2, 7} {
		pic := invSparseSheet(color.RGBA{R: byte(face * 20), G: 0x40, A: 255}, 0)
		x.archives.Containers.Overlay(graphicsPrefix+data.ItemFigureBasePath(dir, face), func() ([]byte, error) { return pic, nil })
	}
}

func characterField(t *testing.T, s *mapInspectionEdits, key string) ui.InspectionField {
	t.Helper()
	for _, f := range s.WorkspaceFields(ui.ModCharactersScope) {
		if f.Key == key {
			return f
		}
	}
	t.Fatalf("no character field %s", key)
	return ui.InspectionField{}
}

func setCharacter(t *testing.T, s *mapInspectionEdits, key, value string) {
	t.Helper()
	steps := len(s.undoWorkspace)
	if _, err := s.SetWorkspaceField(ui.ModCharactersScope, key, value); err != nil {
		t.Fatalf("%s = %q: %v", key, value, err)
	}
	if len(s.undoWorkspace) != steps+1 {
		t.Fatalf("%s made %d undo steps", key, len(s.undoWorkspace)-steps)
	}
}

func addCharacter(t *testing.T, s *mapInspectionEdits, action string) {
	t.Helper()
	if fields := s.WorkspaceFields(ui.ModCharactersScope); len(fields) > 0 && fields[0].Key == "begin" {
		before := workspaceBytes(s.workspace)
		if _, err := s.SetWorkspaceField(ui.ModCharactersScope, "begin", ""); err != nil || !bytes.Equal(before, workspaceBytes(s.workspace)) {
			t.Fatalf("open character choices: %v", err)
		}
	}
	f := characterField(t, s, action)
	if len(f.Choices) < 2 {
		t.Fatal("no game characters offered")
	}
	setCharacter(t, s, action, strconv.FormatInt(f.Choices[1].Value, 10))
}

func TestModCharactersPageWritesNamesFacesAndGameEdits(t *testing.T) {
	for _, lang := range []string{"en", "ru"} {
		t.Run(lang, func(t *testing.T) {
			x, s, folder := charactersPage(t, lang)
			before := tree(t, folder)
			addCharacter(t, s, "new")
			setCharacter(t, s, "character.0.name.en", "Visitor")
			setCharacter(t, s, "character.0.name.ru", "Гостья")
			doll := image.NewRGBA(image.Rect(0, 0, dollPictureSize().X, dollPictureSize().Y))
			draw.Draw(doll, image.Rect(10, 10, 60, 90), image.NewUniform(color.RGBA{R: 200, G: 40, A: 255}), image.Point{}, draw.Src)
			dollFile := filepath.Join(t.TempDir(), "doll.png")
			if err := os.WriteFile(dollFile, witness.Bytes(t, doll), 0o644); err != nil {
				t.Fatal(err)
			}
			pageStep(t, s, ui.ModDollsScope, dollsAddKey, dollFile)
			figure, _ := data.FigureFor(20, 0, 0)
			if held, err := s.heldRows(s.workspace.Project, nil, mod.DollsFile); err != nil || held.Dolls.Dolls[0].Figure != string(figure) {
				pageStep(t, s, ui.ModDollsScope, "doll.0.figure", strconv.Itoa(slices.Index(mod.DollFigures, string(figure))+1))
			}
			face := characterField(t, s, "character.0.face")
			if len(face.Choices) != 4 || face.Icons[0] == nil || face.Icons[7] == nil || face.Icons[mod.MinDollFace] == nil {
				t.Fatalf("face choices: %+v, icons %v", face.Choices, face.Icons)
			}
			setCharacter(t, s, "character.0.face", "7")
			rows, err := heldCharacters(s)
			if err != nil || len(rows.Rows) != 1 || rows.Rows[0].Key == "" || rows.Rows[0].Row != "Guard_1" || rows.Rows[0].Face != 7 {
				t.Fatalf("new character: %+v, %v", rows, err)
			}
			for _, l := range []string{"en", "ru"} {
				look, err := s.workspace.Project.textLookup(l)
				if err != nil {
					t.Fatal(err)
				}
				back, err := mod.ParseCharacters("m", mod.CharactersFile, s.workspace.Project.Files[mod.CharactersFile], look, l)
				want := map[string]string{"en": "Visitor", "ru": "Гостья"}[l]
				if err != nil || back.Rows[0].Name != want {
					t.Fatalf("%s name: %+v, %v", l, back, err)
				}
			}
			if len(s.modCharacters()) != 1 || s.modCharacters()[0].Name == "" {
				t.Fatal("mission party has no new character")
			}
			addCharacter(t, s, "change")
			setCharacter(t, s, "character.1.name.en", "Game guard")
			setCharacter(t, s, "character.1.face", "7")
			rows, err = heldCharacters(s)
			if err != nil || rows.Rows[1].Target != "Guard_1" || rows.Rows[1].Key != "" || x.table.Humans.EntryParams(1)[data.HumanSlotFace] != 7 {
				t.Fatalf("game edit: %+v, %v", rows, err)
			}
			if !reflect.DeepEqual(before, tree(t, folder)) {
				t.Fatal("editing wrote the folder before Ctrl+S")
			}
			if _, err := s.SaveIntoMod(); err != nil {
				t.Fatal(err)
			}
			if tree(t, folder)[mod.CharactersFile] != string(s.workspace.Project.Files[mod.CharactersFile]) {
				t.Fatal("project save lost characters")
			}
		})
	}
}

func TestModCharactersPageNameKeepsOtherTextUses(t *testing.T) {
	_, s, _ := charactersPage(t, "en")
	addCharacter(t, s, "new")
	rows, err := heldCharacters(s)
	if err != nil {
		t.Fatal(err)
	}
	key := rows.Rows[0].NameKey
	setCharacter(t, s, "character.0.name.en", "Visitor")
	rows, err = heldCharacters(s)
	if err != nil || rows.Rows[0].NameKey != key {
		t.Fatalf("unshared name changed its text key: %+v, %v", rows, err)
	}
	s.workspace.Project.Missions = append(s.workspace.Project.Missions, mod.Mission{Key: "escort", Number: 77, Title: "Visitor", TitleKey: key})
	setCharacter(t, s, "character.0.name.en", "Guard")
	rows, err = heldCharacters(s)
	if err != nil || rows.Rows[0].NameKey == key {
		t.Fatalf("shared name kept its text key: %+v, %v", rows, err)
	}
	sets, err := heldTexts(s, s.workspace.Project)
	if err != nil || sets["en"][key] != "Visitor" || sets["en"][rows.Rows[0].NameKey] != "Guard" {
		t.Fatalf("character edit changed another use of its text: %+v, %v", sets, err)
	}
	if r := s.workspace.Project.Missions[len(s.workspace.Project.Missions)-1]; r.TitleKey != key || r.Title != "Visitor" {
		t.Fatalf("character edit changed the mission's title: %+v", r)
	}
}

func TestModCharactersPageDeleteRefusalUndoAndInvalidEdits(t *testing.T) {
	_, s, _ := charactersPage(t, "en")
	initial := workspaceBytes(s.workspace)
	addCharacter(t, s, "new")
	if _, err := s.Undo(); err != nil || !bytes.Equal(initial, workspaceBytes(s.workspace)) {
		t.Fatalf("add undo: %v", err)
	}
	if _, err := s.Redo(); err != nil {
		t.Fatal(err)
	}
	setCharacter(t, s, "character.0.name.en", "Visitor")
	if _, err := s.Undo(); err != nil || characterField(t, s, "character.0.name.en").TextValue != "Character 1" {
		t.Fatalf("name undo: %v", err)
	}
	if _, err := s.Redo(); err != nil {
		t.Fatal(err)
	}
	for key, value := range map[string]string{"character.0.face": "99", "character.0.name.en": "", "character.0.name.ru": strings.Repeat("я", 41), "character.99.remove": ""} {
		before := workspaceBytes(s.workspace)
		if _, err := s.SetWorkspaceField(ui.ModCharactersScope, key, value); err == nil || !bytes.Equal(before, workspaceBytes(s.workspace)) {
			t.Fatalf("invalid %s accepted or changed draft: %v", key, err)
		}
	}
	rows, _ := heldCharacters(s)
	key := rows.Rows[0].Key
	s.workspace.Project.Missions = append(s.workspace.Project.Missions, mod.Mission{Key: "escort", Number: 77, Title: "Escort", Party: []mod.GuestMember{{Character: key}}})
	before := workspaceBytes(s.workspace)
	if _, err := s.SetWorkspaceField(ui.ModCharactersScope, "character.0.remove", ""); err == nil || !strings.Contains(err.Error(), "Escort (77)") || !bytes.Equal(before, workspaceBytes(s.workspace)) {
		t.Fatalf("guest delete: %v", err)
	}
	s.workspace.Project.Missions = s.workspace.Project.Missions[:len(s.workspace.Project.Missions)-1]
	setCharacter(t, s, "character.0.remove", "")
	if rows, err := heldCharacters(s); err != nil || !rows.Empty() || len(s.modCharacters()) != 0 {
		t.Fatalf("delete left character: %+v, %v", rows, err)
	}
	if _, err := s.Undo(); err != nil || len(s.modCharacters()) != 1 {
		t.Fatalf("delete undo: %v", err)
	}
}

func TestModCharactersPageFieldsHavePlainLabelsAndHints(t *testing.T) {
	for _, lang := range []string{"en", "ru"} {
		_, s, _ := charactersPage(t, lang)
		fields := s.WorkspaceFields(ui.ModCharactersScope)
		if len(fields) < 1 || fields[0].Key != "begin" || !fields[0].Action || fields[0].Meaning == "" {
			t.Fatalf("%s empty page: %+v", lang, fields)
		}
		if _, err := s.SetWorkspaceField(ui.ModCharactersScope, "begin", ""); err != nil {
			t.Fatal(err)
		}
		fields = append(fields, s.WorkspaceFields(ui.ModCharactersScope)...)
		addCharacter(t, s, "new")
		addCharacter(t, s, "change")
		fields = append(fields, s.WorkspaceFields(ui.ModCharactersScope)...)
		for _, key := range []string{"begin", "new", "change", "cancel", "character.0.name." + lang, "character.0.face", "character.0.remove", "character.1.name." + lang, "character.1.face", "character.1.remove"} {
			if !slices.ContainsFunc(fields, func(f ui.InspectionField) bool { return f.Key == key }) {
				t.Errorf("%s: no field %s checked", lang, key)
			}
		}
		for _, f := range fields {
			if f.Key == "companions.head" {
				continue
			}
			if strings.TrimSpace(f.Meaning) == "" || strings.HasPrefix(f.Meaning, "editor.") || len(f.Lines) != 0 || f.ReadOnly {
				t.Errorf("%s field %s has no hint or stands as description", lang, f.Key)
			}
			if strings.ContainsRune(strings.ToLower(f.Meaning+f.Label), 'ё') {
				t.Errorf("%s field %s uses a forbidden letter", lang, f.Key)
			}
			for _, term := range []string{"row", "строк", "key", "ключ", "catalog", "каталог", "target", "npc<", "strip", "лент"} {
				if strings.Contains(strings.ToLower(f.Label), term) {
					t.Errorf("%s label %q contains %s", lang, f.Label, term)
				}
			}
		}
	}
}

func TestModCharactersPageGameFaceEditKeepsTheGameName(t *testing.T) {
	x, s, _ := charactersPage(t, "en")
	addCharacter(t, s, "change")
	setCharacter(t, s, "character.0.face", "7")
	rows, err := heldCharacters(s)
	if err != nil || len(rows.Rows) != 1 || rows.Rows[0].Target != "Guard_1" || rows.Rows[0].NameKey != "" || rows.Rows[0].Face != 7 {
		t.Fatalf("face-only game edit: %+v, %v", rows, err)
	}
	if _, ok := x.table.Mods.CharacterName("Guard_1"); ok {
		t.Fatal("changing a game face changed its name")
	}
	if _, err := s.Undo(); err != nil || x.table.Humans.EntryParams(1)[data.HumanSlotFace] != 2 {
		t.Fatalf("face undo: %v", err)
	}
	setCharacter(t, s, "character.0.remove", "")
	if fields := s.WorkspaceFields(ui.ModCharactersScope); len(fields) < 1 || len(fields) > 3 || fields[0].Key != "begin" {
		t.Fatalf("game edit deletion: %+v", fields)
	}
}

func TestModCharactersPageGuestsBuildAtMissionLevelsWithEquipment(t *testing.T) {
	for _, lang := range []string{"en", "ru"} {
		t.Run(lang, func(t *testing.T) {
			x, s, _ := charactersPage(t, lang)
			addCharacter(t, s, "new")
			setCharacter(t, s, "character.0.name.en", "Visitor")
			setCharacter(t, s, "character.0.name.ru", "Гостья")
			setCharacter(t, s, "character.0.face", "7")
			c := s.modCharacters()[0]
			writtenParty(t, s)
			offered := false
			for _, field := range s.WorkspaceFields("package") {
				if field.Key == "party.0.character" {
					offered = slices.ContainsFunc(field.Choices, func(v ui.InspectionChoice) bool { return strings.Contains(v.Label, c.Key) })
				}
			}
			if !offered {
				t.Fatal("the Missions page does not offer the new character")
			}
			weapon, shield := "Dagger", "Buckler"
			for _, level := range []int{1, 4} {
				g := mod.GuestMember{Character: c.Key, Level: level, RowGear: mod.RowGear{Weapon: &weapon, Shield: &shield, Armour: []string{"Cap"}}}
				f := &FrontEnd{InstallResources: InstallResources{Table: x.table, Humans: x.table.Humans, Archives: x.archives, Font: resolved(x.font, nil)}}
				party, err := f.guestParty(mod.Mission{Party: []mod.GuestMember{g}}, 30, nil, nil, true)
				if err != nil || len(party) != 1 {
					t.Fatalf("level %d: %+v, %v", level, party, err)
				}
				p := party[0]
				want := map[string]string{"en": "Visitor", "ru": "Гостья"}[lang]
				name, err := encodeSaveLabel(want, f.textSelector())
				if err != nil || p.Name != name {
					t.Fatalf("name %q, want %q: %v", p.Name, name, err)
				}
				eq := mapload.EquipmentFromParty(p)
				w, _ := eq.Code(1)
				shield, _ := eq.Code(2)
				helm, _ := eq.Code(6)
				if p.FigureFace != 7 || int(p.Hero.Body) != 30+level || p.ID != "char:"+c.Key || p.Weapon == nil || w == 0 || shield == 0 || helm == 0 {
					t.Fatalf("level %d guest: %+v", level, p)
				}
				if !slices.ContainsFunc(s.modCharacters(), func(v mod.Character) bool { return v.Key == c.Key }) {
					t.Fatal("character missing from mission offer")
				}
			}
		})
	}
}

// A mission row's gear is one model for its two tables: a party member given
// cells and an adjust entry given the same items by name wear the same; the
// Missions page offers both tables the same gear fields; and the tables' one
// Up and Down move a row of either in one undo step.
func TestMissionRowTablesShareGearFieldsAndMoves(t *testing.T) {
	x, s, _ := charactersPage(t, "en")
	addCharacter(t, s, "new")
	key := s.modCharacters()[0].Key
	f := &FrontEnd{InstallResources: InstallResources{Table: x.table, Humans: x.table.Humans, Archives: x.archives, Font: resolved(x.font, nil)}}
	weapon, shield := "Dagger", "Buckler"
	cells := mod.GuestMember{Character: key}
	cells.Weapon, cells.Shield, cells.Armour = &weapon, &shield, []string{"Cap"}
	party, err := f.guestParty(mod.Mission{Party: []mod.GuestMember{cells}}, 30, nil, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := f.guestParty(mod.Mission{Party: []mod.GuestMember{{Character: key}}}, 30, nil, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	names := mod.Adjustment{Character: key}
	names.Wear = []string{"Cap", "Buckler", "Dagger"}
	if spill, err := adjustMember(&plain[0], names, x.table); err != nil || len(spill) != 0 {
		t.Fatalf("adjust wear: spill %v, %v", spill, err)
	}
	worn := mapload.EquipmentFromParty(party[0])
	w, _ := worn.Code(1)
	helm, _ := worn.Code(6)
	if w == 0 || helm == 0 || worn != mapload.EquipmentFromParty(plain[0]) {
		t.Fatalf("party cells wear %+v, adjust names %+v", worn, mapload.EquipmentFromParty(plain[0]))
	}

	writtenParty(t, s)
	for _, edit := range []string{"party.0.add", "adjust.0.add", "adjust.0.add"} {
		if _, err := s.SetWorkspaceField("package", edit, ""); err != nil {
			t.Fatal(edit, err)
		}
	}
	gear := map[string][]string{}
	for _, field := range s.WorkspaceFields("package") {
		for _, table := range []string{"party", "adjust"} {
			prefix := table + ".1."
			if field.Parent == prefix && !field.Action && field.Key != prefix+"level" && field.Key != prefix+"documents" && !slices.Contains(adjustNumberKeys(), strings.TrimPrefix(field.Key, prefix)) {
				gear[table] = append(gear[table], strings.TrimPrefix(field.Key, prefix))
			}
		}
	}
	if len(gear["party"]) == 0 || !slices.Equal(gear["party"], gear["adjust"]) {
		t.Fatalf("party gear fields %v, adjust gear fields %v", gear["party"], gear["adjust"])
	}
	rows := func() []string {
		var keys []string
		for _, g := range s.workspace.Package.Party {
			keys = append(keys, "party:"+g.Character)
		}
		for _, a := range s.workspace.Package.Adjust {
			keys = append(keys, "adjust:"+a.Character)
		}
		return keys
	}
	for _, table := range []string{"party", "adjust"} {
		before, steps := rows(), len(s.undoWorkspace)
		if _, err := s.SetWorkspaceField("package", table+".1.up", ""); err != nil {
			t.Fatal(table, err)
		}
		moved := rows()
		if len(s.undoWorkspace) != steps+1 || slices.Equal(moved, before) {
			t.Fatalf("%s up: %d undo steps, rows %v from %v", table, len(s.undoWorkspace)-steps, moved, before)
		}
		if _, err := s.SetWorkspaceField("package", table+".0.down", ""); err != nil || !slices.Equal(rows(), before) {
			t.Fatalf("%s down: rows %v, want %v: %v", table, rows(), before, err)
		}
		if _, err := s.Undo(); err != nil || !slices.Equal(rows(), moved) {
			t.Fatalf("%s undo of down: rows %v, want %v: %v", table, rows(), moved, err)
		}
	}
}

func TestModCharactersPageGameRenameChangesOnlyTheTypedLanguage(t *testing.T) {
	for _, lang := range []string{"en", "ru"} {
		for _, typed := range []string{"en", "ru"} {
			t.Run(lang+"/"+typed, func(t *testing.T) {
				_, s, _ := charactersPage(t, lang)
				addCharacter(t, s, "change")
				setCharacter(t, s, "character.0.name."+typed, "Ivan")
				rows, err := heldCharacters(s)
				if err != nil || len(rows.Rows) != 1 || rows.Rows[0].NameKey == "" {
					t.Fatalf("rename: %+v, %v", rows, err)
				}
				sets, err := heldTexts(s, s.workspace.Project)
				if err != nil {
					t.Fatal(err)
				}
				for _, l := range []string{"en", "ru"} {
					got, held := sets[l][rows.Rows[0].NameKey]
					other := l != typed && l == lang
					if l == typed && got != "Ivan" || l != typed && other && got != "Guard_1" || l != typed && !other && held {
						t.Fatalf("%s text after typing %s: %q held %v", l, typed, got, held)
					}
				}
			})
		}
	}
}

func TestModCharactersPageNewCharactersTakeTheRecordKeyRule(t *testing.T) {
	_, s, _ := charactersPage(t, "en")
	addCharacter(t, s, "new")
	addCharacter(t, s, "new")
	rows, err := heldCharacters(s)
	if err != nil || len(rows.Rows) != 2 || rows.Rows[0].Key == rows.Rows[1].Key {
		t.Fatalf("two new characters: %+v, %v", rows, err)
	}
	if want := mod.RecordKey("character", func(k string) bool { return k == rows.Rows[0].Key }); rows.Rows[1].Key != want {
		t.Fatalf("second key %q, the rule makes %q", rows.Rows[1].Key, want)
	}
}

// A unit template set on the Characters page (a statistic, a weapon, gold) is
// saved to the mod, reads back, and a unit of that definition row placed in the
// editor carries the gold, while the game's row the mod's data edits carries the
// statistic and the weapon.
func TestModCharactersPageUnitTemplateReachesPlacedUnits(t *testing.T) {
	x, s, _ := charactersPage(t, "en")
	addCharacter(t, s, "change")
	setCharacter(t, s, "character.0.body", "40")
	setCharacter(t, s, "character.0.weapon", strconv.FormatInt(characterField(t, s, "character.0.weapon").Choices[2].Value, 10))
	setCharacter(t, s, "character.0.gold", "250")
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	look := func(string) (string, bool) { return "-", true }
	back, err := mod.ParseCharacters("m", mod.CharactersFile, s.workspace.Project.Files[mod.CharactersFile], look, "en")
	if err != nil || len(back.Rows) != 1 {
		t.Fatalf("reload: %+v, %v", back, err)
	}
	r := back.Rows[0]
	if r.Target != "Guard_1" || r.Stats[0] != 40 || r.Weapon == nil || *r.Weapon == "" || r.Gold != 250 {
		t.Fatalf("template read back as %+v", r)
	}
	if _, err := s.AddUnitIdentity(image.Pt(12, 12), identityChoiceValue(mapload.Identity{Kind: mapload.UnitPerson, Row: 1})); err != nil {
		t.Fatalf("place: %v", err)
	}
	m, _ := s.model.Map()
	index := len(m.AuthoredUnits) - 1
	stock, err := s.model.UnitStock(index)
	if err != nil || stock < 0 {
		t.Fatalf("placed unit has no loot record: %d, %v", stock, err)
	}
	if gold, err := s.model.FieldValue(mapedit.KindLoot, stock, "gold"); err != nil || gold != 250 {
		t.Fatalf("placed unit gold %d, %v", gold, err)
	}
	table := *x.contextBase().table
	f := &FrontEnd{InstallResources: InstallResources{Table: &table, Humans: table.Humans}}
	if err := f.SetModCharacters(back); err != nil {
		t.Fatal(err)
	}
	def, err := data.NewHumanDef("Guard_1", f.Humans.EntryParams(1))
	if err != nil || def.Body != 40 || f.Humans.EntryStrings(1)[data.HumanCellWeapon] != *r.Weapon {
		t.Fatalf("game row: body %d, weapon %q, %v", def.Body, f.Humans.EntryStrings(1)[data.HumanCellWeapon], err)
	}
}

// A creature template with an armour piece, a bag item and a weapon the mod
// itself adds is written, reads back whole, and applies: the creature row takes
// the statistic, the weapon resolves through the item tables the mod extends,
// and the creature's definition reads the armour and the bag.
func TestCreatureUnitTemplateSavesReloadsAndApplies(t *testing.T) {
	tab := fixtureItemTable(10, 5, 5)
	front := itemFront(tab)
	if err := front.SetModItems(mod.ItemData{Rows: []mod.ItemRow{testWeapon("m", "spear", "Dagger", nil)}}); err != nil {
		t.Fatal(err)
	}
	spear := tab.Weapons.EntryName(tab.Weapons.Len() - 1)
	tab.Humans = dbCollection{{}, {name: "Guard_1", params: humansParams(30, 0, 2)}}
	params := make([]int32, 30)
	params[0] = 20
	tab.Units = dbCollection{{}, {name: "Wolf_1", params: params}}
	row := mod.CharacterRow{Mod: "m", File: mod.CharactersFile, Target: "Wolf", Stats: [4]int32{45},
		RowGear: mod.RowGear{Weapon: &spear, Armour: []string{"Cap"}, Pack: []string{"Buckler"}}}
	kind, _ := mod.WrittenKind(mod.CharactersFile)
	b, err := kind.Write(mod.CharactersFile, nil, mod.Data{Characters: mod.CharacterData{Rows: []mod.CharacterRow{row}}})
	if err != nil {
		t.Fatal(err)
	}
	var back mod.Data
	if err := kind.ReadHeld(mod.DataReader{Mod: "m", Dir: t.TempDir()}, &back, mod.CharactersFile, b); err != nil || len(back.Characters.Rows) != 1 {
		t.Fatalf("reload: %v, %+v", err, back.Characters)
	}
	r := back.Characters.Rows[0]
	if r.Stats[0] != 45 || r.Weapon == nil || *r.Weapon != spear || len(r.Armour) != 1 || r.Armour[0] != "Cap" || len(r.Pack) != 1 || r.Pack[0] != "Buckler" {
		t.Fatalf("template read back as %+v", r)
	}
	if err := front.SetModCharacters(back.Characters); err != nil {
		t.Fatal(err)
	}
	if got := tab.Units.EntryParams(1)[0]; got != 45 {
		t.Fatalf("creature body %d", got)
	}
	if err := mapload.CheckCharacterCells(tab, map[int]string{data.HumanCellWeapon: spear}); err != nil {
		t.Fatalf("the mod's weapon %q does not resolve: %v", spear, err)
	}
	g := tab.Mods.Gear[mapload.GearTarget{Creature: true, Row: 1}]
	if g.Weapon == nil || *g.Weapon != spear || len(g.Armour) != 1 || len(g.Pack) != 1 {
		t.Fatalf("creature gear %+v", g)
	}
	if bag := mapload.UnitRowCarried(tab, 1); len(bag) != 1 {
		t.Fatalf("creature bag %d items", len(bag))
	}
}

func TestUnitTemplateKeysApplyOnceForHumanAndCreature(t *testing.T) {
	tab := fixtureItemTable(10, 5, 5)
	front := itemFront(tab)
	tab.Humans = dbCollection{{}, {name: "Guard_1", params: humansParams(30, 0, 2)}}
	tab.Units = dbCollection{{}, {name: "Wolf_1", params: make([]int32, 30)}}
	weapon := "Dagger"
	tpl := mod.RowGear{Weapon: &weapon, Armour: []string{"Cap"}, Pack: []string{"Buckler"}}
	chars := mod.CharacterData{Rows: []mod.CharacterRow{
		{Mod: "m", File: mod.CharactersFile, Target: "Guard", Stats: [4]int32{45}, RowGear: tpl},
		{Mod: "m", File: mod.CharactersFile, Target: "Wolf", Stats: [4]int32{45}, RowGear: tpl},
	}}
	if err := front.SetModCharacters(chars); err != nil {
		t.Fatal(err)
	}
	if h, c := tab.Humans.EntryParams(1)[0], tab.Units.EntryParams(1)[0]; h != 45 || c != 45 {
		t.Fatalf("body %d and %d", h, c)
	}
	human := tab.Mods.Gear[mapload.GearTarget{Row: 1}]
	creature := tab.Mods.Gear[mapload.GearTarget{Creature: true, Row: 1}]
	if !slices.Equal(human.Pack, creature.Pack) || len(creature.Pack) != 1 {
		t.Fatalf("packs %v and %v", human.Pack, creature.Pack)
	}
	cells := tab.Humans.EntryStrings(1)
	if cells[data.HumanCellArmour] != "Cap" || cells[data.HumanCellWeapon] != weapon || len(creature.Armour) != 1 || creature.Armour[0] != "Cap" || *creature.Weapon != weapon {
		t.Fatalf("human cells %v, creature gear %+v", cells, creature)
	}
}
