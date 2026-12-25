package game

import (
	"image"
	"reflect"
	"strings"
	"testing"
	"time"

	"againrom/pkg/data"
	"againrom/pkg/ui"
)

const secondSpeakerText = "#event5\r\n<part=1>\r\nThe gate opens.\r\n"

var secondSpeakerCells = [2]image.Point{image.Pt(10, 10), image.Pt(8, 10)}

func secondSpeakerHost(t *testing.T) (*mapInspectionEdits, *ui.InspectionDocument) {
	t.Helper()
	x := secondTestInspector(t)
	faces := map[int32]data.NPCFace{
		12: {Kind: data.NPCFigure, Dir: data.FigureDirManFighter, Face: 1,
			Tokens: npcTokenSet(data.NPCTokenHuman, data.NPCTokenFace, data.NPCTokenNotFemale, data.NPCTokenNotMage)},
	}
	x.table.NPCCatalog = &data.NPCCatalog{Defs: x.table.NPC, Faces: faces, Entries: []data.NPCEntry{{ID: 12, Name: "speaker"}}}
	host, d := secondEventTextHostOn(t, x, secondSpeakerText)
	x.archives.Containers.Overlay(graphicsPrefix+data.ItemFigureBasePath(data.FigureDirManFighter, 1),
		func() ([]byte, error) { return pickFigureSheet(pickFighterInk), nil })
	d, err := host.Move(ui.KindUnit, 1, secondSpeakerCells[1])
	if err != nil || d == nil {
		t.Fatalf("move the man: %v", err)
	}
	return host, d
}

func TestSecondUnitSpeakerIsPickedWithItsLookAndWritten(t *testing.T) {
	host, _ := secondSpeakerHost(t)
	if !host.Offers(reflect.TypeFor[ui.InspectionMessages]()) {
		t.Fatal("the second-game host offers no message window to pick a speaker in")
	}
	got, why := host.UnitSpeaker(1)
	if why.Cause != ui.SpeakerShown || got != 12 {
		t.Fatalf("unit 1 takes speaker %d (cause %d), want 12", got, why.Cause)
	}
	fields := host.MessageFields(5)
	if len(fields) != 2 || fields[1].Key != "speaker" {
		t.Fatalf("page 5 has fields %+v", fields)
	}
	look := fields[1].Icons[got]
	if look == nil || !strings.Contains(string(look.Pix), string([]byte{pickFighterInk.R, pickFighterInk.G, pickFighterInk.B, pickFighterInk.A})) {
		t.Fatal("the picked speaker's look is not the man's figure")
	}
	if _, err := host.SetMessage(5, "The gate opens.", got); err != nil {
		t.Fatal(err)
	}
	if page, _ := host.messagePage(5); !strings.Contains(page, "npc=12") {
		t.Fatalf("the picked speaker is not written: %q", page)
	}
}

func TestSecondUnitNoSpeakerShowsIsRefusedWithItsReason(t *testing.T) {
	host, _ := secondSpeakerHost(t)
	if !host.Offers(reflect.TypeFor[ui.InspectionMessages]()) {
		t.Fatal("the second-game host offers no message window to pick a speaker in")
	}
	_, why := host.UnitSpeaker(0)
	if why.Cause != ui.SpeakerNoPicture {
		t.Fatalf("the creature's cause is %d, want %d", why.Cause, ui.SpeakerNoPicture)
	}
	words := func(id string) string { return host.inspector.word(id) }
	if text := ui.SpeakerMissText(words, &why, ""); text == "" || strings.HasPrefix(text, "editor.") {
		t.Fatalf("the refusal has no words: %q", text)
	}
}

// A click on the creature no record shows and no picture can show is refused
// in those words; a click on the man takes his record.
func TestSecondMapClickPicksTheSpeaker(t *testing.T) {
	host, doc := secondSpeakerHost(t)
	for i, tc := range []struct {
		cell image.Point
		want string
	}{{secondSpeakerCells[0], ""}, {secondSpeakerCells[1], "npc=12"}} {
		e := ui.NewMapEditor(nil, nil, func(string) (*ui.InspectionDocument, error) { return doc, nil })
		e.SetCardFont(viewsCardFont())
		e.Layout(2400, 1200) // the list at the left leaves both cells free
		e.SetPanelProfile([]byte(`{"right":{"minimized":true,"view":"plain","width":520}}`), nil, nil)
		if err := e.Open("second.alm"); err != nil {
			t.Fatal(err)
		}
		e.Document().Viewer.SetFlat(true)
		// The cell's upper part: the floating windows reach the cells' centre row.
		click := func(cell image.Point) {
			p := e.CellPoint(cell)
			p.Y -= (e.CellPoint(cell.Add(image.Pt(0, 1))).Y - p.Y) / 3
			e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y}, time.Time{})
			messageClick(t, e, image.Rectangle{Min: p, Max: p.Add(image.Pt(1, 1))}, true)
		}
		openPageOne(t, e)
		r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlRowButton, N: 1, K: 0})
		messageClick(t, e, r, ok)
		click(tc.cell)
		why := plainText(host.inspector.word("editor.speaker.err.nopicture"))
		if refused := strings.Contains(strings.Join(e.PopupLines(), "\n"), why); refused != (tc.want == "") {
			t.Fatalf("click %d: the refusal is shown %v:\n%s", i, refused, trigLines(e))
		}
		messageButton(t, e, 0)
		page, _ := host.messagePage(5)
		if has := strings.Contains(page, "npc="); has != (tc.want != "") || !strings.Contains(page, tc.want) {
			t.Fatalf("click %d wrote %q, want %q", i, page, tc.want)
		}
	}
}
