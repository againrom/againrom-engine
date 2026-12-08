package game

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"againrom/internal/synth"
	"againrom/pkg/mapedit"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// speakerBindMap is the speaker pick map with a second man fighter at
// pickSecondCell that every record fighter answers too, carrying script
// number id.
func speakerBindMap(id uint16) []byte {
	acts := []scriptNode{{label: "Talk", opcode: 2, id: 1, tags: []uint32{1}, values: []uint32{1}}}
	checks := []scriptNode{{label: "One", opcode: 0x10002, id: 1, tags: []uint32{1}, values: []uint32{1}}}
	triggers := []goalTrigger{{name: "Talk here", left: 1, right: 1, actions: []uint32{1}}}
	return synth.ALM(synth.ALMOptions{Width: 64, Height: 64, Type7Payload: goalScript(acts, checks, triggers), Units: []synth.ALMUnit{
		pickUnit(pickPaladinCell, 1, 25, 1, 1),
		pickUnit(pickFighterCell, 3, 0, 0, 2),
		pickUnit(pickLadyCell, 4, 0, 0, 3),
		pickUnit(pickGoblinCell, pickGoblinClass, 2, 0, 4),
		pickUnit(pickSecondCell, 3, 0, 0, id),
	}})
}

// pickSecondCell is where the second man fighter stands.
var pickSecondCell = image.Pt(40, 16)

// speakerBindSecond is the placement index of the second man fighter.
const speakerBindSecond = 4

// clickSecondFighter opens the dialogue of page 1 from the action, arms the
// speaker pick of card 1 and clicks the unit at pickSecondCell.
func clickSecondFighter(t *testing.T, e *ui.MapEditor) {
	t.Helper()
	e.Select(recordIndex(t, e, "Action", 0), false)
	openMessageLink(t, e, words.For(""))
	r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlRowButton, N: 1, K: 0, Flag: false})
	messageClick(t, e, r, ok)
	p := e.CellPoint(pickSecondCell)
	e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y}, time.Time{})
	messageClick(t, e, image.Rectangle{Min: p, Max: p.Add(image.Pt(1, 1))}, true)
}

// Picking a unit on the map makes it the speaker, though a trait record
// shows another unit first: a unit with a script number of its own, one with
// none and one sharing its number are each bound, by the name typed at the
// prompt, to a record of their own and a number of their own. The line
// names that record, one undo takes both the record and the number back, and
// the saved mod keeps both.
func TestSpeakerPickBindsTheClickedUnit(t *testing.T) {
	for _, tc := range []struct {
		name string
		id   uint16
	}{{"own number", 5}, {"no number", 0}, {"shared number", 2}} {
		t.Run(tc.name, func(t *testing.T) {
			e, s, dir := modSpeakerEditorOn(t, t.TempDir(), "ambush", speakerBindMap(tc.id))
			clickSecondFighter(t, e)
			lines := strings.Join(e.PopupLines(), "\n")
			if strings.Contains(lines, "first unit that fits") || strings.Contains(lines, "script number") {
				t.Fatalf("the pick is refused:\n%s", lines)
			}
			e.TextInput("Second")
			if err := e.Key("enter"); err != nil {
				t.Fatal(err)
			}
			id, bound := s.boundSpeaker(speakerBindSecond)
			if !bound {
				t.Fatalf("no record is bound to the clicked unit:\n%s", strings.Join(e.PopupLines(), "\n"))
			}
			if got, miss := s.UnitSpeaker(speakerBindSecond); got != id || miss.Cause != ui.SpeakerShown {
				t.Fatalf("the clicked unit answers %d %+v, want %d", got, miss, id)
			}
			if got, _ := s.UnitSpeaker(1); got == id {
				t.Fatal("the first fighter answers the clicked unit's record")
			}
			if _, first := s.boundSpeaker(1); first {
				t.Fatal("the pick bound the first fighter")
			}
			messageButton(t, e, 0)
			written := ""
			for _, page := range s.workspace.Pages {
				if strings.Contains(string(page), fmt.Sprintf("npc=%d", id)) {
					written = string(page)
				}
			}
			if written == "" {
				t.Fatalf("Apply wrote no page with speaker %d: %q", id, s.workspace.Pages)
			}
			if _, err := s.SaveIntoMod(); err != nil {
				t.Fatal(err)
			}
			speakers, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(mod.SpeakersFile)))
			if err != nil {
				t.Fatal(err)
			}
			saved, err := os.ReadFile(s.source)
			if err != nil {
				t.Fatal(err)
			}
			reopened, err := mapedit.New(saved)
			if err != nil {
				t.Fatal(err)
			}
			view, err := reopened.Map()
			if err != nil {
				t.Fatal(err)
			}
			n := view.Units[speakerBindSecond].UnitID
			held := 0
			for _, u := range view.Units {
				if u.UnitID == n {
					held++
				}
			}
			if n == 0 || held != 1 || !strings.Contains(string(speakers), fmt.Sprintf("unit = %d", n)) {
				t.Fatalf("the reopened map numbers the unit %d (held by %d); the speakers file holds %q", n, held, speakers)
			}
		})
	}
}

// A map outside a mod cannot hold the record: the pick on the second fighter
// says to create or open a mod, not that another unit is shown first.
func TestSpeakerPickOutsideAModSaysWhatBlocksTheBinding(t *testing.T) {
	for _, lang := range []string{"", "russian"} {
		book := words.For(lang)
		e, s := speakerPickEditorOn(t, speakerBindMap(5))
		e.SetWords(book)
		e.Select(recordIndex(t, e, "Action", 0), false)
		openMessageLink(t, e, book)
		r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlRowButton, N: 1, K: 0, Flag: false})
		messageClick(t, e, r, ok)
		p := e.CellPoint(pickSecondCell)
		e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y}, time.Time{})
		messageClick(t, e, image.Rectangle{Min: p, Max: p.Add(image.Pt(1, 1))}, true)
		got := strings.Join(strings.Fields(strings.Join(e.PopupLines(), " ")), " ")
		want := strings.Join(strings.Fields(s.inspector.inspectionUTF8(book.Text("editor.speaker.why.nomod"))), " ")
		if !strings.Contains(got, want) {
			t.Fatalf("%q: the pick does not say %q:\n%s", lang, want, got)
		}
	}
}

// One undo takes the record and the number a pick gave a unit back together.
func TestSpeakerPickNumberAndRecordUndoTogether(t *testing.T) {
	_, s, _ := modSpeakerEditorOn(t, t.TempDir(), "ambush", speakerBindMap(0))
	if _, err := s.AddUnitSpeaker(speakerBindSecond, "Second"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.boundSpeaker(speakerBindSecond); !ok {
		t.Fatal("the write bound no record")
	}
	if _, err := s.Undo(); err != nil {
		t.Fatal(err)
	}
	view, err := s.model.Map()
	if err != nil {
		t.Fatal(err)
	}
	if view.Units[speakerBindSecond].UnitID != 0 || speakerWrote(s) != "" {
		t.Fatalf("one undo left number %d and draft %q", view.Units[speakerBindSecond].UnitID, speakerWrote(s))
	}
}
