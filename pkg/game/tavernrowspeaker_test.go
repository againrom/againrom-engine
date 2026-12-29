package game

import (
	"bytes"
	"image"
	"image/color"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/internal/witness"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

func speakerRowFiles(t *testing.T, face color.RGBA) map[string]string {
	t.Helper()
	files := maps.Clone(tavernQuestFiles)
	files["data/towns.toml"] += "speaker = 20000\n"
	files["data/speakers.toml"] = "[[speaker]]\nid = 20000\nname = \"Ann\"\npicture = \"assets/speakers/ann.png\"\nfigure = \"HeroMage\"\n"
	files["assets/speakers/ann.png"] = speakerRowPicture(t, face)
	return files
}

func speakerRowPicture(t *testing.T, face color.RGBA) string {
	t.Helper()
	pic := image.NewRGBA(image.Rectangle{Max: speakerPictureSize()})
	for i := 0; i < len(pic.Pix); i += 4 {
		copy(pic.Pix[i:], []byte{face.R, face.G, face.B, face.A})
	}
	return string(witness.Bytes(t, pic))
}

// speakerRowFront is the quest mod of tavernQuestFiles whose tavern row
// names the mod's speaker record 20000, drawn in HeroMage, with the
// speakers kind applied after the towns, as the game applies them.
func speakerRowFront(t *testing.T, dir string, files map[string]string) *FrontEnd {
	t.Helper()
	for name, s := range files {
		writeFileAll(t, filepath.Join(dir, "quest", filepath.FromSlash(name)), []byte(s))
	}
	f := tavernQuestFront(t, dir)
	var r ModDataReport
	if err := modDataAppliers["speakers"].apply(f, runTownModsFor(t, "rom1-en", dir, "quest").Data, &r); err != nil {
		t.Fatal(err)
	}
	return f
}

// A tavern row that names a mod's speaker record speaks through it: the
// row's cell draws the record's figure, the panel and the pages that name
// no speaker show its face, a report of the row's mission has it as giver;
// a record no mod holds, or a figure the tavern does not draw, refuses the
// launch at its mod, file and line.
func TestATavernRowSpeaksThroughAModSpeaker(t *testing.T) {
	dir := t.TempDir()
	face := color.RGBA{R: 200, G: 40, B: 90, A: 255}
	f := speakerRowFront(t, dir, speakerRowFiles(t, face))
	f.Town.Won(30)
	if got := f.Town.tavernTalker(41, 31); got != 20000 {
		t.Fatalf("the row of npc 41 speaks through %d, want 20000", got)
	}
	s := f.TownScreen().(*townScreen)
	o := s.tavernTalkObject(20000)
	var art ui.TownTavernArt
	art.HeroFrames[1] = []image.Image{image.NewRGBA(image.Rect(0, 0, 1, 1))}
	if frames := tavernTalkFrames(&art, o); !o.hero || !o.mage || o.live != -1 || len(frames) != 1 || frames[0] != art.HeroFrames[1][0] {
		t.Fatalf("the record's cell object %+v draws %v, want the HeroMage sheet", o, frames)
	}
	shows := func(pic *image.RGBA) bool {
		return pic != nil && pic.Bounds().Size() == speakerPictureSize() && pic.RGBAAt(pic.Bounds().Min.X+3, pic.Bounds().Min.Y+3) == face
	}
	if giver := reportGiverOf(chapterTownCampaign{s}.giverRows(), 31); giver != 20000 {
		t.Fatalf("a report of mission 31 has giver %d, want 20000", giver)
	}
	app := f.App("quest")
	app.Layout(640, 480)
	app.SetSaveSeams(nil, func() []ui.SaveEntry { return []ui.SaveEntry{{Name: "town.ags", Label: "Town"}} },
		func(string) (ui.MapOpener, bool, error) { s.resetForNewGame(); return nil, true, nil })
	for _, step := range []func() error{func() error { return app.HeadlessKey("load") }, func() error { return app.HeadlessActivate("@first") }} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	s.CloseTip()
	for _, step := range []string{"TAVERN", "NPC 41"} {
		if err := app.HeadlessActivate(step); err != nil {
			t.Fatal(step, err)
		}
	}
	payload := s.talkPage().payload
	for _, want := range []string{"<part=1 npc=7>", "<part=2 npc=20000>", "Drive them off.\r\nReward: 250"} {
		if !bytes.Contains(payload, []byte(want)) {
			t.Fatalf("the talk lacks %q: %q", want, payload)
		}
	}
	if v, ok := s.tavernTalkDetail(20000); !ok || !shows(v.Figure) {
		t.Fatalf("the panel of the record: shown %v", ok)
	}
	if err := app.HeadlessKey("enter"); err != nil {
		t.Fatal(err)
	}
	if s.dialogue.speaker != 20000 || !shows(s.dialogue.face) {
		t.Fatalf("the second page's speaker %d shows the record's face %v", s.dialogue.speaker, shows(s.dialogue.face))
	}

	data := runTownModsFor(t, "rom1-en", dir, "quest").Data
	for _, c := range []struct {
		figure string
		row    int
		want   string
	}{
		{"Unit20", 20000, `mod "quest": data/speakers.toml:5: figure Unit20 is not a sheet the tavern draws; it draws HeroFighter, HeroMage, Unit1,`},
		{"HeroMage", 20001, `mod "quest": data/towns.toml:14: tavern row town 1 chapter 40 npc 41: speaker 20001 is not a speaker record of a loaded mod`},
	} {
		d := data
		d.Speakers.Speakers = slices.Clone(d.Speakers.Speakers)
		d.Speakers.Speakers[0].Figure = c.figure
		d.Towns.Offers = slices.Clone(d.Towns.Offers)
		for i := range d.Towns.Offers {
			if d.Towns.Offers[i].Row.Speaker != 0 {
				d.Towns.Offers[i].Row.Speaker = c.row
			}
		}
		var r ModDataReport
		if err := modDataAppliers["speakers"].apply(tavernQuestFront(t, dir), d, &r); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Fatalf("figure %s, row speaker %d: %v, want %q", c.figure, c.row, err, c.want)
		}
	}
	if _, ok := mod.ParseTavernFigure("Unit029"); ok {
		t.Fatal("a figure with a leading zero reads")
	}
}
