package game

import (
	"fmt"
	"image"
	"os"
	"strings"
	"testing"
	"time"

	"againrom/internal/synth"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/render/text"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// speakerBindMap is the speaker pick map with a second man fighter at
// pickSecondCell that every record fits too, carrying script number id. The
// first man is placed last, so the records answer him (R2-ENGINE-5254).
func speakerBindMap(id uint16) []byte {
	acts := []scriptNode{{label: "Talk", opcode: 2, id: 1, tags: []uint32{1}, values: []uint32{1}}}
	checks := []scriptNode{{label: "One", opcode: 0x10002, id: 1, tags: []uint32{1}, values: []uint32{1}}}
	triggers := []goalTrigger{{name: "Talk here", left: 1, right: 1, actions: []uint32{1}}}
	return synth.ALM(synth.ALMOptions{Width: 64, Height: 64, Type7Payload: goalScript(acts, checks, triggers), Units: []synth.ALMUnit{
		pickUnit(pickPaladinCell, 1, 25, 1, 1),
		pickUnit(pickSecondCell, 3, 0, 0, id),
		pickUnit(pickLadyCell, 4, 0, 0, 3),
		pickUnit(pickGoblinCell, pickGoblinClass, 2, 0, 4),
		pickUnit(pickFighterCell, 3, 0, 0, 2),
	}})
}

// pickSecondCell is where the second man fighter stands.
var pickSecondCell = image.Pt(40, 16)

// speakerBindSecond and speakerBindFirst are the placement indices of the
// second man fighter and the first.
const speakerBindSecond, speakerBindFirst = 1, 4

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
// none and one sharing its number are each bound, when the card is applied,
// to a row of the map's speakers record and a number of their own. The line
// names that record, one undo takes the row, the number and the line back,
// and the map the mod saves keeps the row.
func TestSpeakerPickBindsTheClickedUnit(t *testing.T) {
	for _, tc := range []struct {
		name string
		id   uint16
	}{{"own number", 5}, {"no number", 0}, {"shared number", 2}} {
		t.Run(tc.name, func(t *testing.T) {
			e, s, _ := modSpeakerEditorOn(t, t.TempDir(), "ambush", speakerBindMap(tc.id))
			clickSecondFighter(t, e)
			lines := strings.Join(e.PopupLines(), "\n")
			if strings.Contains(lines, "first unit that fits") || strings.Contains(lines, "script number") {
				t.Fatalf("the pick is refused:\n%s", lines)
			}
			if _, bound := s.boundSpeaker(speakerBindSecond); bound {
				t.Fatal("the click wrote the record before the card's Apply")
			}
			messageButton(t, e, 0)
			id, bound := s.boundSpeaker(speakerBindSecond)
			if !bound {
				t.Fatalf("no record is bound to the clicked unit:\n%s", strings.Join(e.PopupLines(), "\n"))
			}
			if got, miss := s.UnitSpeaker(speakerBindSecond); got != id || miss.Cause != ui.SpeakerShown {
				t.Fatalf("the clicked unit answers %d %+v, want %d", got, miss, id)
			}
			if got, _ := s.UnitSpeaker(speakerBindFirst); got == id {
				t.Fatal("the first fighter answers the clicked unit's record")
			}
			if _, first := s.boundSpeaker(speakerBindFirst); first {
				t.Fatal("the pick bound the first fighter")
			}
			written := func() bool {
				for _, page := range s.workspace.Pages {
					if strings.Contains(string(page), fmt.Sprintf("npc=%d", id)) {
						return true
					}
				}
				return false
			}
			if !written() {
				t.Fatalf("Apply wrote no page with speaker %d: %q", id, s.workspace.Pages)
			}
			if _, err := s.Undo(); err != nil {
				t.Fatal(err)
			}
			if _, bound := s.boundSpeaker(speakerBindSecond); bound || written() {
				t.Fatalf("one undo left the record (%v) or the line (%v)", bound, written())
			}
			if _, err := s.Redo(); err != nil {
				t.Fatal(err)
			}
			if _, err := s.SaveIntoMod(); err != nil {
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
			rows, err := view.Speakers()
			if n == 0 || held != 1 || err != nil || len(rows) != 1 || rows[0].Unit != n || int64(rows[0].Number) != id {
				t.Fatalf("the reopened map numbers the unit %d (held by %d); its speakers record holds %v (%v)", n, held, rows, err)
			}
		})
	}
}

// A map outside any mod, with no mods folder, holds the speaker a pick makes:
// one click on the second fighter makes him the line's speaker, Apply writes
// the row into the map's speakers record with no mod made, and a mission on
// the saved map shows him in that line.
func TestSpeakerPickOutsideAModLivesInTheMap(t *testing.T) {
	e, s := speakerPickEditorOn(t, speakerBindMap(5))
	if s.inspector.mod != nil || s.inspector.modsFolder() != "" {
		t.Fatal("the fixture opens a mod or knows a mods folder")
	}
	clickSecondFighter(t, e)
	messageButton(t, e, 0)
	id, bound := s.boundSpeaker(speakerBindSecond)
	rows, err := s.model.MapSpeakers()
	if !bound || err != nil || len(rows) != 1 || rows[0].Unit != 5 || int64(rows[0].Number) != id {
		t.Fatalf("the map holds %v (%v), the unit's record %d %v", rows, err, id, bound)
	}
	if s.inspector.mod != nil {
		t.Fatal("the pick made a mod")
	}
	page := ""
	for _, b := range s.workspace.Pages {
		if strings.Contains(string(b), fmt.Sprintf("npc=%d", id)) {
			page = string(b)
		}
	}
	if page == "" {
		t.Fatalf("Apply wrote no line with speaker %d", id)
	}
	saved, err := s.model.SaveBytes()
	if err != nil {
		t.Fatal(err)
	}
	m, err := alm.Open(saved)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := m.Speakers(); err != nil || len(got) != 1 || got[0] != rows[0] {
		t.Fatalf("the saved map holds %v (%v)", got, err)
	}
	_, _, view, err := s.UnitSettings(speakerBindSecond, nil)
	if err != nil || view == nil || view.Doll == nil {
		t.Fatalf("the unit window shows no figure: %v", err)
	}
	face := missionStartFace(t, s, int(id))
	if want := ui.SpeakerPortrait(view.Doll, image.Rectangle{}); !picturesEqual(paneColumns(face), paneColumns(want)) {
		t.Fatal("the mission's line does not show the picked unit")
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

// On the Russian install a unit made a speaker is named in the engine's text:
// the words of its label are Russian letters, the undrawable check passes, and
// the choice that offers it draws them in the install's bytes once.
func TestUnitSpeakerNameOnRussianInstallIsText(t *testing.T) {
	_, s := speakerPickEditorOn(t, speakerBindMap(5))
	x := s.inspector
	x.archives.Base.Profile.Language = "russian"
	x.font = &text.Font{Selector: 1}
	x.archives.Containers.Overlay("main/id", func() ([]byte, error) { return []byte("1"), nil })
	id, err := s.AddUnitSpeaker(speakerBindSecond, "")
	if err != nil {
		t.Fatalf("the unit is refused as a speaker: %v", err)
	}
	rows, err := s.model.MapSpeakers()
	if err != nil || len(rows) != 1 || int64(rows[0].Number) != id {
		t.Fatalf("the map holds %v (%v) for speaker %d", rows, err, id)
	}
	if !strings.Contains(rows[0].Name, "Человек") || !strings.Contains(rows[0].Name, "отряд") {
		t.Fatalf("the speaker is named %q", rows[0].Name)
	}
}
