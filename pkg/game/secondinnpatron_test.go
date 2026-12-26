package game

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/screenart"
	"againrom/pkg/sim"
	"againrom/pkg/town"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
)

// A carried member's inn doll is composed from his current equipment each
// time it is shown, and a controlled person's seat draws his own animated
// unit sprite; with no unit sheet in the fixture the seat falls back to the
// class sheet, never the single static doll.
func TestSecondInnDollFollowsCarriedEquipment(t *testing.T) {
	const (
		npc  = 22
		slot = 11 // equipment slot 12 (the boots)
		face = 1
	)
	dir := data.FigureDirManFighter
	startCode, liveCode, laterCode := invWornCode(1), invWornCode(2), invWornCode(3)
	files := []synth.File{
		{Path: data.ItemFigureBasePath(dir, face), Data: invBaseSheet()},
		{Path: data.ItemFigureLayerPath(dir, liveCode), Data: invLayerSheetColored(0, 0xff, 0)},
		{Path: data.ItemFigureLayerPath(dir, laterCode), Data: invLayerSheetColored(0, 0, 0xff)},
	}
	archive := filepath.Join(t.TempDir(), GraphicsArchive)
	if err := os.WriteFile(archive, synth.Archive(files), 0o600); err != nil {
		t.Fatal(err)
	}
	fs, err := vfs.Open([]string{archive}, nil)
	if err != nil {
		t.Fatal(err)
	}
	f, _, s := secondCampaignFixtureFiles(t, false)
	f.Archives.Containers = fs
	edition := f.Archives.Base.Profile.Edition()
	f.Table = &mapload.Table{Edition: &edition}
	var start, live [sim.EquipSlots]uint16
	start[slot], live[slot] = uint16(startCode), uint16(liveCode)
	f.Carried = []mapload.PartyMember{{
		ID: "npc:22", Name: "Iglez", CompanionNPC: npc, PlayerCharacter: true,
		Class: 1, FigureDir: string(dir), FigureFace: face, Hero: data.NewCampaignHero(1),
		Worn: start, Carry: &mapload.Carry{Equipped: live},
	}}
	c := innAt(1, 10, nil)
	c.party = f.Carried
	c.current, c.available, c.room = partyPlace{2, 1}, []partyPlace{{2, 1}}, secondTownInn
	f.Town.second = c
	s.composed = newTownSceneState(nil)

	classFrames := []image.Image{
		image.NewRGBA(image.Rect(0, 0, 2, 2)),
		image.NewRGBA(image.Rect(0, 0, 2, 2)),
	}
	classFrames[0].(*image.RGBA).SetRGBA(0, 0, color.RGBA{R: 0x10, A: 0xff})
	classFrames[1].(*image.RGBA).SetRGBA(0, 0, color.RGBA{G: 0x10, A: 0xff})
	page := &screenart.Set{Frames: map[string][]image.Image{"actor": classFrames}}
	r := &town.RoomSpec{Name: "inn", Seats: &town.SeatSpec{Actor: "actor"}}
	check := func(when string, p *secondInnPatron, want color.RGBA) *image.RGBA {
		t.Helper()
		if !p.known || p.figure == nil {
			t.Fatalf("%s: known %v, figure nil %v", when, p.known, p.figure == nil)
		}
		if got := p.figure.RGBAAt(0, 0); got != want {
			t.Errorf("%s: figure pixel %+v, want %+v", when, got, want)
		}
		if len(p.frames) != len(classFrames) {
			t.Fatalf("%s: seat frames %d, want the class sheet's %d", when, len(p.frames), len(classFrames))
		}
		for i, frame := range p.frames {
			if frame == nil || !sameImage(frame, classFrames[i]) {
				t.Errorf("%s: seat frame %d does not fall back to the class frame", when, i)
			}
			if sameImage(frame, p.figure) {
				t.Errorf("%s: seat frame %d still draws the single static doll", when, i)
			}
		}
		return p.figure
	}
	first := check("first show", s.innPatron(r, page, npc), color.RGBA{G: 0xff, A: 0xff})
	f.Carried[0].Carry.Equipped[slot] = uint16(laterCode)
	s.shopFaces(nil, f.Carried, nil, nil)
	second := check("after re-dress", s.innPatron(r, page, npc), color.RGBA{B: 0xff, A: 0xff})
	if sameImage(first, second) {
		t.Error("the re-dressed doll kept the cached picture")
	}
}

// innHeroSheet is a .16a sheet of frames 2x2 solid cells: palette entry 5
// carries ink at full coverage, so every decoded frame reads ink exactly.
func innHeroSheet(frames int, ink color.RGBA) []byte {
	pal := make([]byte, 1024)
	pal[5*4+0], pal[5*4+1], pal[5*4+2] = ink.B, ink.G, ink.R
	le16 := func(b []byte, v uint16) []byte { return append(b, byte(v), byte(v>>8)) }
	le32 := func(b []byte, v uint32) []byte { return append(b, byte(v), byte(v>>8), byte(v>>16), byte(v>>24)) }
	block := le16(nil, 0<<14|4)
	for range 4 {
		block = le16(block, uint16(5<<1)|uint16(15<<9))
	}
	out := append([]byte{}, pal...)
	for range frames {
		out = le32(out, 2)
		out = le32(out, 2)
		out = le32(out, uint32(len(block)))
		out = append(out, block...)
	}
	return le32(out, uint32(frames)|0x80000000)
}

// A controlled hero's inn seat draws the shared hero sheet HeroMage or
// HeroFighter by his mage flag (TAVERN-TALKPIC-016), every frame of it,
// not his class's patron sheet nor his live doll.
func TestSecondInnPatronHeroSeatSheets(t *testing.T) {
	const (
		mageNPC, fighterNPC = 22, 23
		slot                = 11
		face                = 1
		mageFrames          = 3
		fighterFrames       = 2
	)
	dir := data.FigureDirManFighter
	startCode, liveCode := invWornCode(1), invWornCode(2)
	mageInk, fighterInk := color.RGBA{G: 0xc0, A: 0xff}, color.RGBA{R: 0xc0, A: 0xff}
	files := []synth.File{
		{Path: data.ItemFigureBasePath(dir, face), Data: invBaseSheet()},
		{Path: data.ItemFigureLayerPath(dir, liveCode), Data: invLayerSheetColored(0, 0xff, 0)},
		{Path: "interface/inn/herofighter/sprites.16a", Data: innHeroSheet(fighterFrames, fighterInk)},
		{Path: "interface/inn/heromage/sprites.16a", Data: innHeroSheet(mageFrames, mageInk)},
	}
	archive := filepath.Join(t.TempDir(), GraphicsArchive)
	if err := os.WriteFile(archive, synth.Archive(files), 0o600); err != nil {
		t.Fatal(err)
	}
	fs, err := vfs.Open([]string{archive}, nil)
	if err != nil {
		t.Fatal(err)
	}
	f, _, s := secondCampaignFixtureFiles(t, false)
	f.Archives.Containers = fs
	edition := f.Archives.Base.Profile.Edition()
	f.Table = &mapload.Table{Edition: &edition}
	var start, live [sim.EquipSlots]uint16
	start[slot], live[slot] = uint16(startCode), uint16(liveCode)
	member := func(npc int, mage bool, id, name string) mapload.PartyMember {
		return mapload.PartyMember{
			ID: id, Name: name, CompanionNPC: npc,
			PlayerCharacter: true, Class: 1, FigureDir: string(dir), FigureFace: face,
			Hero: data.NewCampaignHero(1), Mage: mage, Worn: start, Carry: &mapload.Carry{Equipped: live},
		}
	}
	f.Carried = []mapload.PartyMember{
		member(mageNPC, true, "npc:22", "Mage hero"),
		member(fighterNPC, false, "npc:23", "Fighter hero"),
	}
	c := innAt(1, 10, nil)
	c.party = f.Carried
	c.current, c.available, c.room = partyPlace{2, 1}, []partyPlace{{2, 1}}, secondTownInn
	f.Town.second = c
	s.composed = newTownSceneState(nil)

	classFrames := []image.Image{
		image.NewRGBA(image.Rect(0, 0, 2, 2)),
		image.NewRGBA(image.Rect(0, 0, 2, 2)),
	}
	page := &screenart.Set{Frames: map[string][]image.Image{"actor": classFrames}}
	r := &town.RoomSpec{Name: "inn", Seats: &town.SeatSpec{Actor: "actor"}}
	for _, tc := range []struct {
		npc    int
		ink    color.RGBA
		length int
	}{
		{mageNPC, mageInk, mageFrames},
		{fighterNPC, fighterInk, fighterFrames},
	} {
		p := s.innPatron(r, page, tc.npc)
		if !p.known || p.figure == nil {
			t.Fatalf("npc %d: known %v, figure nil %v", tc.npc, p.known, p.figure == nil)
		}
		if len(p.frames) != tc.length {
			t.Fatalf("npc %d: seat frames %d, want the hero sheet's %d", tc.npc, len(p.frames), tc.length)
		}
		for i, frame := range p.frames {
			pic, ok := frame.(*image.RGBA)
			if !ok || pic == nil {
				t.Fatalf("npc %d: seat frame %d is not an RGBA", tc.npc, i)
			}
			if got := pic.RGBAAt(0, 0); got != tc.ink {
				t.Errorf("npc %d: seat frame %d pixel %+v, want %+v", tc.npc, i, got, tc.ink)
			}
			if sameImage(pic, p.figure) {
				t.Errorf("npc %d: seat frame %d draws the live doll", tc.npc, i)
			}
		}
	}
}

func TestRoomPersonCardUsesTheGeneratorRow(t *testing.T) {
	for _, tc := range []struct {
		id         string
		statistics bool
	}{
		{base.ROM1EN, false},
		{base.ROM2EN, true},
	} {
		t.Run(tc.id, func(t *testing.T) {
			profile, ok := base.Find(tc.id)
			if !ok {
				t.Fatal("missing profile")
			}
			f := shellFrontEnd()
			f.Archives = &Archives{Base: base.Match{Profile: profile}}
			font, generatorFont := missionFont(), missionFont()
			f.Font = resolved(font, nil)
			f.ChargenAssets = &ChargenAssets{Presentation: &ui.ChargenPresentation{Font: generatorFont}}
			figure := image.NewRGBA(image.Rect(0, 0, 2, 3))
			subject := ui.PanelSubject{Name: "Seated person"}
			card := f.townUI.roomPersonCard(subject, figure, true)
			if !card.HasSubject || card.Subject.Name != subject.Name || card.Statistics != tc.statistics {
				t.Fatalf("room card subject/presentation: %+v", card)
			}
			wantFont, wantFigure := font, figure
			if tc.statistics {
				wantFont, wantFigure = generatorFont, nil
			}
			if card.Font != wantFont || card.Figure != wantFigure {
				t.Fatal("room card changed its font or figure placement")
			}
		})
	}
}

func TestInnActorFindsATalkPatronInTheUnits(t *testing.T) {
	input := innTalkPatronInput()
	got := innActor(secondInnProfile(), 681, input)
	if !got.known || got.member.Name != "Druid_Preacher" || got.member.Class != 100 || got.member.FigureFace != 7 {
		t.Fatalf("NPC 681: known %v, %q class %d face %d", got.known, got.member.Name, got.member.Class, got.member.FigureFace)
	}
	if m := got.member; !m.UnitMember() || m.DefinitionRow != 1 {
		t.Fatalf("NPC 681 reads no Units row for its card: units %v row %d", m.UnitMember(), m.DefinitionRow)
	}
	if got := innActor(secondInnProfile(), 682, input); got.known {
		t.Fatalf("a key no row holds resolved to %q", got.member.Name)
	}
}

func TestInnActorPrefersStageBeforeRawNumber(t *testing.T) {
	input := innTalkPatronInput()
	input.campaign.bank[secondHireStage] = 70
	rows := input.install.Table.Units.(dbCollection)
	add := func(name string, key int32) {
		params := append([]int32(nil), rows[1].params...)
		params[55] = key
		rows = append(rows, dbEntry{name: name, params: params})
		input.install.Table.Units = rows
	}
	add("raw neighbour", 686)
	add("orphan variant", 16815)
	if got := innActor(secondInnProfile(), 681, input); !got.known || got.member.DefinitionRow != 1 {
		t.Fatalf("raw fallback took a variant: %+v", got.member)
	}
	add("base", 16810)
	add("stage", 16815)
	add("", 16815)
	if got := innActor(secondInnProfile(), 681, input); !got.known || got.member.DefinitionRow != 5 {
		t.Fatalf("wanted last named stage row, got %+v", got.member)
	}
}

func innTalkPatronInput() innActorInput {
	row := make([]int32, 56)
	for i := range row {
		row[i] = -1
	}
	row[0], row[4], row[29], row[30], row[31], row[32], row[55] = 40, 200, 100, 7, 1, 1, 681
	tbl := &mapload.Table{Humans: dbCollection{{}}, Units: dbCollection{{}, {name: "Druid_Preacher", params: row}}}
	return innActorInput{campaign: innAt(3, 100, nil), install: &InstallResources{Table: tbl}}
}

func TestTalkPatronCardReadsAsACreature(t *testing.T) {
	input := innTalkPatronInput()
	got := innActor(secondInnProfile(), 681, input)
	if !got.known {
		t.Fatal("NPC 681 did not resolve")
	}
	f := shellFrontEnd()
	f.Table = input.install.Table
	c := f.townUI.buildRoomPatron(got.member, 681, roomPersonProfiles["campaign"], nil).subject.Char
	if c.Sight256 != 0 || c.Band != ui.CharacterBandCreature {
		t.Fatalf("talk patron card: sight word %d, band %v", c.Sight256, c.Band)
	}
}

// An inn patron's own name is the npcnames line of its key; an empty line
// leaves the card Mercenary over the type (R2-ENGINE-581, R2-ENGINE-5168).
func TestSecondInnPersonName(t *testing.T) {
	lines := make([]string, 2200)
	lines[6], lines[16] = "Mercenary", "Mercenary"
	lines[2107], lines[2108], lines[2109] = "Peasant", "Neighbour", "Guard"
	fsys, err := vfs.Open(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	fsys.Overlay(npcNamesPath, func() ([]byte, error) { return []byte(strings.Join(lines, "\r\n")), nil })
	in := &InstallResources{Archives: &Archives{Containers: fsys}}
	for npc, want := range map[int]string{
		207: "", 517: "", 7: "Mercenary", 17: "Mercenary", 2108: "Peasant", 2109: "Neighbour", 2110: "Guard", 3000: "", 5000: "",
	} {
		if got := secondInnPersonName(in, npc); got != want {
			t.Errorf("key %d: %q, want %q", npc, got, want)
		}
	}
}

func TestReleaseSecondInnPatronNamesInstalled(t *testing.T) {
	archives := secondGameRoot(t)
	in := &InstallResources{Archives: archives}
	payload, err := archives.Containers.ReadFile(npcNamesPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.ReplaceAll(string(in.textCode().Bytes(payload)), "\r\n", "\n"), "\n")
	for _, npc := range []int{2108, 2110} {
		want := lines[npc-1]
		if want == "" {
			t.Fatalf("NPC %d has an empty installed line", npc)
		}
		got := secondInnPersonName(in, npc)
		t.Logf("NPC %d reads %q (line %d of %d; neighbours %q, %q)", npc, got, npc, len(lines), lines[npc-2], lines[npc])
		if got != want {
			t.Errorf("NPC %d reads %q, want its own line %q", npc, got, want)
		}
	}
}

// The SPELLCASTER caption's actor value is the book mask in both games, behind
// a positive mana maximum for a person (TAVERN-035, R2-ENGINE-580); the second
// game's creature needs the mana too.
func TestSpellcasterValue(t *testing.T) {
	for _, c := range []struct {
		files  *gameFiles
		mana   int32
		spells uint32
		person bool
		want   int32
		what   string
	}{
		{&firstGameFiles, 0, 0, false, 0, "first game creature, no mana"},
		{&firstGameFiles, 30, 0, false, 0, "first game creature, mana"},
		{&firstGameFiles, 0, 1<<28 | 1<<29 | 1, false, 1 << 28, "first game creature, spell slots"},
		{&firstGameFiles, 30, 0, true, 0, "first game person, no spell"},
		{&firstGameFiles, 0, 1 << 3, true, 0, "first game person, spell, no mana"},
		{&firstGameFiles, 120, 1<<3 | 1, true, 1 << 3, "first game person, spells"},
		{&firstGameFiles, 120, 1, true, 0, "first game person, id 0 only"},
		{&secondGameFiles, 0, 1 << 3, true, 0, "second game, no mana"},
		{&secondGameFiles, 604, 0, true, 0, "second game, mana, no spell"},
		{&secondGameFiles, 604, 1 << 3, false, 1 << 3, "second game creature, mana"},
		{&secondGameFiles, 0, 1 << 3, false, 0, "second game creature, no mana"},
	} {
		if got := c.files.spellcasterValue(c.mana, c.spells, c.person); got != c.want {
			t.Errorf("%s: %d, want %d", c.what, got, c.want)
		}
	}
}
