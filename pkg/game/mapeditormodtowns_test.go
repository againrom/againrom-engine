package game

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/internal/witness"
	"againrom/pkg/mod"
	"againrom/pkg/render/text"
	"againrom/pkg/town"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

func townsField(t *testing.T, s *mapInspectionEdits, key string) ui.InspectionField {
	t.Helper()
	for _, f := range s.WorkspaceFields(ui.ModTownsScope) {
		if f.Key == key {
			return f
		}
	}
	t.Fatalf("no Towns field %s", key)
	return ui.InspectionField{}
}

func setTowns(t *testing.T, s *mapInspectionEdits, key, value string) {
	t.Helper()
	steps, before := len(s.undoWorkspace), workspaceBytes(s.workspace)
	if _, err := s.SetWorkspaceField(ui.ModTownsScope, key, value); err != nil {
		t.Fatalf("%s = %q: %v", key, value, err)
	}
	if len(s.undoWorkspace) != steps+1 || bytes.Equal(before, workspaceBytes(s.workspace)) {
		t.Fatalf("%s = %q made %d undo steps", key, value, len(s.undoWorkspace)-steps)
	}
}

// The Towns page writes one town change, one tavern offer and the talk text
// of that offer in each language (the page shows the editor's own) as draft steps with one undo each; the
// towns file the draft writes reads back as the edits.
func TestModTownsPageWritesATownAnOfferAndItsTalkTexts(t *testing.T) {
	for _, entry := range []string{"english", "russian"} {
		t.Run(entry, func(t *testing.T) {
			_, s, _ := handoutEditFixture(t, entry, "")
			own := map[string]string{"english": "en", "russian": "ru"}[entry]
			name := townsField(t, s, "town.1.name."+own)
			if name.TextValue != "" || name.Tag != languageLabel(own) {
				t.Fatalf("a game town with no name of its own shows %q (%s)", name.TextValue, name.Tag)
			}
			if _, err := s.SetWorkspaceField(ui.ModTownsScope, "town.1.name."+own, "Harbor"); err == nil || !strings.Contains(err.Error(), "glyph") {
				t.Fatalf("a name the install cannot draw: %v", err)
			}
			before := workspaceBytes(s.workspace)
			edit := func(field, value string) {
				t.Helper()
				steps := len(s.undoWorkspace)
				if _, err := s.changeWorkspace(func(w *editorWorkspaceState) error { return townsStep(s, w, "town.1."+field, value) }); err != nil {
					t.Fatalf("%s = %q: %v", field, value, err)
				}
				if len(s.undoWorkspace) != steps+1 {
					t.Fatalf("%s made %d undo steps", field, len(s.undoWorkspace)-steps)
				}
			}
			edit("x", "10")
			edit("y", "20")
			if f := townsField(t, s, "town.1.y"); f.TextValue != "20" || !strings.Contains(f.Group, "changed") && !strings.Contains(f.Group, "изменен") {
				t.Fatalf("the town shows %+v", f)
			}
			if d := s.workspace.Project; len(d.TownRecords) != 1 || !slices.Equal(d.TownRecords[0].Entry.MapPoint.Point, []int{10, 20}) {
				t.Fatalf("records %+v", d.TownRecords)
			}
			if _, err := s.Undo(); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Undo(); err != nil || !bytes.Equal(before, workspaceBytes(s.workspace)) {
				t.Fatalf("undo of the point: %v", err)
			}
			if _, err := s.Redo(); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Redo(); err != nil {
				t.Fatal(err)
			}
			edit("reset", "")
			if len(s.workspace.Project.TownRecords) != 0 {
				t.Fatal("the town change stayed after Undo changes")
			}
			// A quest of the game keeps its own talk in the language not typed.
			game, err := s.townOffers(s.workspace)
			at := slices.IndexFunc(game.shown, func(r town.OfferRow) bool { return r.NPC == 5 && r.Topic == 30 })
			if err != nil || at < 0 {
				t.Fatalf("the game's quest of mission 30 is not listed: %v", err)
			}
			quest := townsOfferName(town.TavernTable.Key(game.shown[at]))
			path, other := "main/text/inn/npc/npc05m30.txt", map[string]string{"en": "ru", "ru": "en"}[own]
			installed, err := s.inspector.installEventText(townDialogueSource.named(path))
			if err != nil || len(installed) == 0 {
				t.Fatalf("quest text: %v", err)
			}
			moved := game.shown[at]
			moved.NPC = 8
			dest, _ := talkPath(moved)
			if installText(s.inspector.archives.Containers, townDialogueSource.named(dest), TextCode{}).present() {
				t.Fatalf("fixture already holds %s", dest)
			}
			prefix := townsOfferName(town.TavernTable.Key(moved))
			warning := func(tab *mapInspectionEdits, row, file string, want int) {
				t.Helper()
				count := 0
				for _, f := range tab.WorkspaceFields(ui.ModTownsScope) {
					if f.Detail == row && f.Note == ui.NoteWarning && strings.Contains(f.TextValue, file) && strings.Contains(f.TextValue, languageLabel(other)) {
						count++
					}
				}
				if count != want {
					t.Fatalf("%s has %d warnings for %s, want %d", row, count, file, want)
				}
			}
			beforeMove := workspaceBytes(s.workspace)
			original, _ := talkFile(s.workspace.Project, other, path)
			setTowns(t, s, quest+"npc", "8")
			ownFile, _ := talkFile(s.workspace.Project, own, dest)
			otherFile, _ := talkFile(s.workspace.Project, other, dest)
			greeting := words.For(other).Text("editor.towns.talk.default")
			if !bytes.Equal(s.workspace.Project.Files[ownFile], installed) || mod.TalkBody(s.workspace.Project.Files[otherFile]) != greeting {
				t.Fatalf("wrong talk at %s or %s", ownFile, otherFile)
			}
			warning(s, prefix, otherFile, 1)
			afterMove := workspaceBytes(s.workspace)
			setTowns(t, s, prefix+"npc", "5")
			for _, lang := range textLanguages() {
				for _, address := range []string{path, dest} {
					if rel, held := talkFile(s.workspace.Project, lang, address); held {
						t.Fatalf("round trip left %s", rel)
					}
				}
			}
			warning(s, quest, original, 0)
			for _, want := range [][]byte{afterMove, beforeMove} {
				if _, err := s.Undo(); err != nil || !bytes.Equal(workspaceBytes(s.workspace), want) {
					t.Fatalf("undo of the move: %v", err)
				}
			}
			_, opened, _ := handoutEditFixture(t, entry, "", [2]string{original, string(mod.TalkText(8, greeting))})
			warning(opened, quest, original, 1)
			setTowns(t, opened, quest+"talk."+own, "New words")
			warning(opened, quest, original, 1)
			setTowns(t, opened, quest+"talk."+other, "Translated words")
			warning(opened, quest, original, 0)
			setTowns(t, opened, quest+"npc", "8")
			if mod.TalkBody(opened.workspace.Project.Files[ownFile]) != "New words" || mod.TalkBody(opened.workspace.Project.Files[otherFile]) != "Translated words" {
				t.Fatal("moving the quest lost a translation")
			}
			setTowns(t, s, quest+"lasts", "1")
			setTowns(t, s, quest+"talk."+own, "Typed words")
			if _, held := talkFile(s.workspace.Project, own, path); !held {
				t.Fatalf("the %s talk of the game's quest was not written", own)
			}
			if rel, held := talkFile(s.workspace.Project, other, path); held {
				t.Fatalf("an edit in %s wrote %s: %q", own, rel, s.workspace.Project.Files[rel])
			}
			for range 2 {
				if _, err := s.Undo(); err != nil {
					t.Fatal(err)
				}
			}
			setTowns(t, s, "add", "5")
			d := s.workspace.Project
			if len(d.Towns) != 1 || d.Towns[0].Row.NPC != 5 || d.Towns[0].Table != town.TavernTable {
				t.Fatalf("the added offer is %+v", d.Towns)
			}
			k := townsOfferName(town.TavernTable.Key(d.Towns[0].Row))
			if talk := townsField(t, s, k+"talk."+own); talk.TextValue == "" {
				t.Fatalf("the new offer has no %s talk", own)
			}
			for _, f := range s.WorkspaceFields(ui.ModTownsScope) {
				if f.Key == k+"talk."+map[string]string{"en": "ru", "ru": "en"}[own] {
					t.Fatalf("the page shows the other language's talk %s", f.Key)
				}
			}
			for _, l := range []string{"en", "ru"} {
				setTowns(t, s, k+"talk."+l, "Words in "+l)
			}
			for _, l := range []string{"en", "ru"} {
				path, _ := talkPath(d.Towns[0].Row)
				rel, held := talkFile(s.workspace.Project, l, path)
				if !held || mod.TalkBody(s.workspace.Project.Files[rel]) != "Words in "+l {
					t.Fatalf("talk file %s: %q", rel, s.workspace.Project.Files[rel])
				}
			}
			src, changed, err := s.workspace.Project.townsDraft()
			if err != nil || !changed {
				t.Fatalf("towns draft: %v", err)
			}
			records, offers, err := mod.ParseTowns("m", mod.TownsFile, src)
			if err != nil || len(records) != 0 || len(offers) != 1 || offers[0].Row.NPC != 5 {
				t.Fatalf("written file reads back %+v %+v: %v\n%s", records, offers, err, src)
			}
			setTowns(t, s, k+"drop", "")
			if len(s.workspace.Project.Towns) != 0 {
				t.Fatal("the mod's offer stayed after Delete offer")
			}
			s.inspector.font = alphabetFont()
			edit("name."+own, "Harbor")
			d = s.workspace.Project
			if len(d.TownRecords) != 1 || d.TownRecords[0].Entry.NameKey == "" {
				t.Fatalf("the per-language name made %+v", d.TownRecords)
			}
			key := d.TownRecords[0].Entry.NameKey
			sets, err := heldTexts(s, d)
			if err != nil || sets[own][key] != "Harbor" {
				t.Fatalf("the %s strings read %+v after Harbor: %v", own, sets, err)
			}
			src, _, err = d.townsDraft()
			if err != nil || !strings.Contains(string(src), `name-key = "`+key+`"`) {
				t.Fatalf("the town after the per-language name:\n%s\n%v", src, err)
			}
		})
	}
}

func TestGraphMovesAChapterTalkWithItsTags(t *testing.T) {
	_, s, _ := handoutEditFixture(t, "english", "")
	row := town.ChapterOffer(1, 30, 6, 0)
	old, _ := talkPath(row)
	text := []byte("<part=1 npc=6>\r\nFirst.\r\n<part=2 npc=5>\r\nSecond.\r\n")
	s.inspector.archives.Containers.Overlay(old, func() ([]byte, error) { return text, nil })
	if _, err := s.SetWorkspaceField("handout", "select", rowPick(town.TavernTable.Key(row))); err != nil {
		t.Fatal(err)
	}
	before := workspaceBytes(s.workspace)
	if _, err := s.SetWorkspaceField("handout", "chapter", "40"); err != nil {
		t.Fatal(err)
	}
	dest, _ := talkPath(town.ChapterOffer(1, 40, 6, 0))
	en, _ := talkFile(s.workspace.Project, "en", dest)
	ru, _ := talkFile(s.workspace.Project, "ru", dest)
	if !bytes.Equal(s.workspace.Project.Files[en], text) || mod.TalkBody(s.workspace.Project.Files[ru]) != words.For("ru").Text("editor.towns.talk.default") {
		t.Fatal("the chapter change lost the talk or its translation file")
	}
	if _, err := s.Undo(); err != nil || !bytes.Equal(before, workspaceBytes(s.workspace)) {
		t.Fatalf("undo of the chapter change: %v", err)
	}
}

// A town lists its own tavern offers, one row each, none naming the town, and
// Add talk adds an offer to that town whose fields hold the character.
func TestModTownsPageListsATownsOffersWithoutItsNameAndAddsATalkToIt(t *testing.T) {
	_, s, _ := handoutEditFixture(t, "english", "")
	townRows := func() (texts, keys []string, group string) {
		fields := s.WorkspaceFields(ui.ModTownsScope)
		group = townsField(t, s, "town.1.name.en").Group
		for _, f := range fields {
			if f.Table == nil {
				continue
			}
			for _, r := range f.Table.Rows {
				key := strings.TrimPrefix(r.Key, ui.ModDetailKey)
				if f.Group == group {
					texts, keys = append(texts, strings.Join(r.Cells, ", ")), append(keys, key)
				} else if strings.HasPrefix(key, "offer.1.") {
					t.Fatalf("an offer of town 1 stands under %q", f.Group)
				}
			}
		}
		return texts, keys, group
	}
	before, oldKeys, _ := townRows()
	setTowns(t, s, "town.1.addoffer", "")
	after, keys, group := townRows()
	if len(after) != len(before)+1 {
		t.Fatalf("Add talk made %d rows of %d", len(after), len(before))
	}
	for i, text := range after {
		if !strings.HasPrefix(keys[i], "offer.1.") || strings.Contains(text, group) {
			t.Fatalf("row %q of %q names its town or is another town's", text, keys[i])
		}
	}
	added := slices.IndexFunc(keys, func(k string) bool { return !slices.Contains(oldKeys, k) })
	if added < 0 {
		t.Fatalf("no new row among %q", keys)
	}
	prefix := keys[added]
	if f := townsField(t, s, prefix+"npc"); f.Group != group || f.Detail != prefix || len(f.Choices) == 0 {
		t.Fatalf("the new offer's character field is %+v", f)
	}
}

// Deleting an offer, or changing its character, removes the talk texts the
// page made for it in the same undo step; a text of another format stays.
func TestModTownsPageRemovesTheTalkTextsOfAnOfferItDrops(t *testing.T) {
	for _, entry := range []string{"english", "russian"} {
		t.Run(entry, func(t *testing.T) {
			_, s, _ := handoutEditFixture(t, entry, "")
			talkFiles := func() []string {
				var out []string
				for name := range s.workspace.Project.Files {
					if strings.Contains(name, "/inn/npc/npc") {
						out = append(out, name)
					}
				}
				slices.Sort(out)
				return out
			}
			setTowns(t, s, "add", "5")
			if len(talkFiles()) != 2 {
				t.Fatalf("an added offer makes %v", talkFiles())
			}
			added := talkFiles()
			k := townsOfferName(town.TavernTable.Key(s.workspace.Project.Towns[0].Row))
			setTowns(t, s, k+"drop", "")
			if len(talkFiles()) != 0 {
				t.Fatalf("Delete offer left %v", talkFiles())
			}
			if _, err := s.Undo(); err != nil || !slices.Equal(talkFiles(), added) {
				t.Fatalf("undo of the delete: %v %v", err, talkFiles())
			}
			setTowns(t, s, k+"npc", "6")
			now := talkFiles()
			if len(now) != 2 || slices.Contains(now, added[0]) || slices.Contains(now, added[1]) {
				t.Fatalf("changing the character left %v, was %v", now, added)
			}
			for _, f := range now {
				if !strings.Contains(f, "npc06") {
					t.Fatalf("new text path %s", f)
				}
			}
			k = townsOfferName(town.TavernTable.Key(s.workspace.Project.Towns[0].Row))
			s.workspace.Project.Files[now[0]] = []byte("<part=1 npc=6>\r\nhand\r\n<part=2 npc=6>\r\nmore\r\n")
			setTowns(t, s, k+"drop", "")
			if got := talkFiles(); len(got) != 1 || got[0] != now[0] {
				t.Fatalf("a hand-made text should stay alone, files %v", got)
			}
		})
	}
}

// A town or an offer a mission of the mod needs is refused in plain words.
func TestModTownsPageRefusesATownAndOfferAMissionNeeds(t *testing.T) {
	_, s, _ := handoutEditFixture(t, "english", "")
	d := s.workspace.Project
	d.Missions = append(d.Missions, mod.Mission{Key: "ford", Number: 31, Title: "Ford"})
	book := s.townsBook()
	d.TownRecords = append(d.TownRecords, mod.TownRecord{Entry: town.Entry{ID: 1, Missions: []int{31}}, Fields: []mod.PatchField{{Name: "missions"}}})
	if _, err := s.SetWorkspaceField(ui.ModTownsScope, "town.1.off", ""); err == nil || !strings.Contains(err.Error(), "Ford (31)") {
		t.Fatalf("switching off a town a mission needs: %v", err)
	}
	row := town.ChapterOffer(1, 30, 9, 31)
	rows := []town.OfferRow{row}
	if err := s.offerNeeded(rows, row, s.workspace); err == nil || !strings.Contains(err.Error(), "Ford (31)") {
		t.Fatalf("taking away the only offer of a mission: %v", err)
	}
	if err := s.offerNeeded(append(rows, town.ChapterOffer(1, 40, 10, 31)), row, s.workspace); err != nil {
		t.Fatalf("another offer gives the mission: %v", err)
	}
	if book == nil || !slices.Contains(book.catalog.IDs(), 1) {
		t.Fatal("no first-game town book")
	}
}

// A town added on the Towns page with an en and a ru name, a description and
// a picture is written to the mod, read back by the towns reader, and shown
// by the game's town catalogue in the play language.
func TestModTownsPageAddsATownWithNamesDescriptionAndPicture(t *testing.T) {
	_, s, _ := handoutEditFixture(t, "russian", "")
	drawn := alphabetFont()
	for i := range drawn.Glyphs {
		drawn.Glyphs[i].Pixels[0] = text.Pixel{Level: text.MaxLevel, Painted: true}
	}
	s.inspector.font = drawn
	host := filepath.Join(t.TempDir(), "port.png")
	if err := os.WriteFile(host, witness.Bytes(t, image.NewRGBA(image.Rect(0, 0, 8, 8))), 0o644); err != nil {
		t.Fatal(err)
	}
	setTowns(t, s, "addtown", "Гавань")
	setTowns(t, s, "town.2.key", "harbor")
	setTowns(t, s, "town.2.name.en", "Harbor")
	setTowns(t, s, "town.2.brief.en", "A quiet port.")
	setTowns(t, s, "town.2.brief.ru", "Тихий порт.")
	setTowns(t, s, "town.2.picture", host)
	d := s.workspace.Project
	src, _, err := d.townsDraft()
	if err != nil {
		t.Fatal(err)
	}
	records, _, err := mod.ParseTowns("port", mod.TownsFile, src)
	if err != nil || len(records) != 1 || records[0].Entry.ID != 2 || records[0].Entry.Key != "harbor" || records[0].Entry.Picture != "assets/towns/port.png" ||
		records[0].Entry.NameKey == "" || records[0].Entry.BriefKey == "" {
		t.Fatalf("the written town reads back %+v: %v\n%s", records, err, src)
	}
	dir := t.TempDir()
	writeTownMod(t, dir, "port", string(src))
	for rel, data := range d.Files {
		if !mod.ScriptPath(rel) { // the port's own script loads the towns alone
			writeFileAll(t, filepath.Join(dir, "port", filepath.FromSlash(rel)), data)
		}
	}
	for _, c := range []struct{ base, name, brief string }{{"rom1-en", "Harbor", "A quiet port."}, {"rom1-ru", "Гавань", "Тихий порт."}} {
		res := runTownModsFor(t, c.base, dir, "port")
		font := alphabetFont()
		for i := range font.Glyphs {
			font.Glyphs[i].Pixels[0] = text.Pixel{Level: text.MaxLevel, Painted: true}
		}
		if c.base == "rom1-ru" {
			font.Selector = text.SelectorConverting
		}
		f := layerFront(t)
		f.Font = resolved(font, nil)
		if _, err := f.SetModTowns(res.Towns); err != nil {
			t.Fatalf("%s: %v", c.base, err)
		}
		f.Town.Arrive()
		sc := f.TownScreen().(*townScreen)
		sc.enterWorldMap()
		v := sc.WorldMapView()
		if v.Problem != "" {
			t.Fatalf("%s world map: %s", c.base, v.Problem)
		}
		i := slices.IndexFunc(v.Missions, func(m ui.WorldMapMission) bool { return m.Kind == placeTown && m.Number == 2 })
		if i < 0 {
			t.Fatalf("%s: the world map lists no town 2: %+v", c.base, v.Missions)
		}
		m := v.Missions[i]
		name, _ := decodeSaveLabel(m.Title, font.Selector)
		brief, _ := decodeSaveLabel(m.Briefing, font.Selector)
		if name != c.name || brief != c.brief || m.Marker == nil || m.Marker.Bounds().Dx() != 8 {
			t.Fatalf("%s shows %q, %q, picture %v", c.base, name, brief, m.Marker)
		}
	}
}

// Every offer table's town field is the one choice over the game's and the
// mod's towns; a tavern row's field shows its default when none is set.
func TestOfferTablesShareOneTownField(t *testing.T) {
	_, s, _ := handoutEditFixture(t, "english", "")
	d := s.workspace.Project
	d.TownRecords = append(d.TownRecords, mod.TownRecord{Entry: town.Entry{ID: 99, Name: "Newtown"}})
	field := func(table town.OfferTable, r town.OfferRow) (f ui.InspectionField) {
		f.Value, f.Choices = s.offerTowns(table, r)
		return f
	}
	tavern, shop := field(town.TavernTable, town.OfferRow{}), field(town.ShopTable, town.OfferRow{Town: 99})
	rest := func(f ui.InspectionField) []ui.InspectionChoice {
		return slices.DeleteFunc(slices.Clone(f.Choices), func(c ui.InspectionChoice) bool { return c.Value == 0 })
	}
	if !slices.ContainsFunc(shop.Choices, func(c ui.InspectionChoice) bool { return c.Value == 99 }) || !slices.Equal(rest(tavern), rest(shop)) {
		t.Fatal(tavern.Choices, shop.Choices)
	}
	if tavern.Value != 0 || tavern.Choices[0].Value != 0 || shop.Value != 99 {
		t.Fatal(tavern.Value, tavern.Choices, shop.Value)
	}
}
