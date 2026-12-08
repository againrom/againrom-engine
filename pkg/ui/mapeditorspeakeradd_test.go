package ui

import (
	"errors"
	"strings"
	"testing"

	"againrom/pkg/pathdialog"
)

// speakerAddEdits is the speaker pick host that writes make speaker's
// records. Unit 1, which no record shows, offers one, and so does unit 0,
// which record 5 shows; after a write the lists hold the record.
type speakerAddEdits struct {
	*speakerPickEdits
	refusal  error
	readOnly string
	addErr   error
	added    [][2]any
}

func (h *speakerAddEdits) CanAddSpeaker(int, SpeakerMiss) bool  { return h.readOnly == "" }
func (h *speakerAddEdits) SpeakerAddRefusal(SpeakerMiss) string { return h.readOnly }
func (h *speakerAddEdits) SpeakerBindRefusal(int) error         { return h.refusal }
func (h *speakerAddEdits) AddUnitSpeaker(unit int, name string) (int64, error) {
	if h.addErr != nil {
		return 0, h.addErr
	}
	h.added = append(h.added, [2]any{unit, name})
	return 20000, nil
}
func (h *speakerAddEdits) UnitSpeakerRecord(unit int) (int64, bool, error) {
	id, err := h.AddUnitSpeaker(unit, "")
	return id, err == nil, err
}
func (h *speakerAddEdits) MessageFields(page uint32, source ...int) []InspectionField {
	fields := h.speakerPickEdits.MessageFields(page, source...)
	if len(h.added) > 0 {
		fields[1].Choices = append(fields[1].Choices, InspectionChoice{Value: 20000, Label: "20000: Lady"})
	}
	return fields
}

// speakerAddEditor is the speaker pick editor over speakerAddEdits, with a
// dialog that records each request, so a test sees that no window is asked.
func speakerAddEditor(t *testing.T, lang string) (*MapEditor, *speakerAddEdits, chan pathdialog.Request) {
	t.Helper()
	e, host := speakerPickEditor(t, lang)
	h := &speakerAddEdits{speakerPickEdits: host}
	e.doc.Edits = h
	requests := make(chan pathdialog.Request, 8)
	bindEditorDialog(e, func(r pathdialog.Request) (pathdialog.Result, error) {
		requests <- r
		return pathdialog.Result{}, nil
	}, t.TempDir())
	return e, h, requests
}

// armSpeakerPrompt clicks the pick button and the unit no record shows, and
// the make speaker prompt opens.
func armSpeakerPrompt(t *testing.T, e *MapEditor) {
	t.Helper()
	pressSpeakerPick(t, e, 0)
	clickCell(e, cellUnshownUnit)
	if e.prompt.kind != promptSpeaker || e.pick != pickParamUnit {
		t.Fatalf("the click left prompt %v, pick %q, status %q", e.prompt.kind, e.pick, e.statusText())
	}
}

func popupHolds(e *MapEditor, text string) bool {
	return strings.Contains(strings.Join(e.PopupLines(), "\n"), text)
}

func noRequest(t *testing.T, requests chan pathdialog.Request) {
	t.Helper()
	select {
	case r := <-requests:
		t.Fatalf("a window was asked for: %+v", r)
	default:
	}
}

// The click and the name write the record and ask no picture: no window
// opens, and the speaker field shows the new record's name at once, as it
// does for an installed record, in both the armed card and the choice list
// of the other card.
func TestNewSpeakerClickAndNameWriteTheRecordWithNoPicture(t *testing.T) {
	for _, lang := range []string{"en", "ru"} {
		t.Run(lang, func(t *testing.T) {
			e, h, requests := speakerAddEditor(t, lang)
			armSpeakerPrompt(t, e)
			e.TextInput("Lady")
			if err := e.Key("enter"); err != nil {
				t.Fatal(err)
			}
			noRequest(t, requests)
			if len(h.added) != 1 || h.added[0] != ([2]any{1, "Lady"}) {
				t.Fatalf("added = %v", h.added)
			}
			if e.prompt.open() || e.pick != pickNone || e.obj.buf[1] != "20000" {
				t.Fatalf("after the write: prompt %v, pick %q, speaker %q", e.prompt.kind, e.pick, e.obj.buf[1])
			}
			if !popupHolds(e, "20000: Lady") {
				t.Fatalf("the speaker field does not show the name:\n%s", strings.Join(e.PopupLines(), "\n"))
			}
			other := false
			for _, c := range e.obj.fields[3].Choices {
				other = other || c.Label == "20000: Lady"
			}
			if !other {
				t.Fatal("the other card's list does not hold the new record")
			}
		})
	}
}

// Esc at the prompt goes back to the armed speaker pick with the field
// unchanged and nothing written.
func TestNewSpeakerCancelReturnsToTheSpeakerPick(t *testing.T) {
	e, h, _ := speakerAddEditor(t, "en")
	armSpeakerPrompt(t, e)
	_ = e.Key("escape")
	if e.prompt.open() || e.pick != pickParamUnit || e.obj.buf[1] != "-1" || len(h.added) != 0 {
		t.Fatalf("after cancel: prompt %v, pick %q, speaker %q, added %v", e.prompt.kind, e.pick, e.obj.buf[1], h.added)
	}
}

// A refusal brings the name prompt back with the name kept and the refusal
// on the line; the next Enter writes the record once the host takes it.
func TestNewSpeakerRefusalBringsTheNameBack(t *testing.T) {
	e, h, requests := speakerAddEditor(t, "en")
	h.addErr = errors.New("this unit has no picture to make a speaker of")
	armSpeakerPrompt(t, e)
	e.TextInput("Lady")
	if err := e.Key("enter"); err != nil {
		t.Fatal(err)
	}
	if e.prompt.kind != promptSpeaker || e.prompt.path != "Lady" || e.message != h.addErr.Error() || e.pick != pickParamUnit {
		t.Fatalf("after the refusal: prompt %v %q, message %q, pick %q", e.prompt.kind, e.prompt.path, e.message, e.pick)
	}
	if len(h.added) != 0 || e.obj.buf[1] != "-1" {
		t.Fatalf("a refusal wrote %v, speaker %q", h.added, e.obj.buf[1])
	}
	h.addErr = nil
	if err := e.Key("enter"); err != nil {
		t.Fatal(err)
	}
	noRequest(t, requests)
	if len(h.added) != 1 || e.prompt.open() || e.obj.buf[1] != "20000" {
		t.Fatalf("the second Enter: added %v, prompt %v, speaker %q", h.added, e.prompt.kind, e.obj.buf[1])
	}
}

// While the mod's records did not load the click shows the host's read-only
// line and asks for nothing.
func TestNewSpeakerReadOnlyStaysOnThePick(t *testing.T) {
	e, h, requests := speakerAddEditor(t, "en")
	h.readOnly = "Read-only context: the script failed"
	pressSpeakerPick(t, e, 0)
	clickCell(e, cellUnshownUnit)
	if e.prompt.open() || e.pick != pickParamUnit || e.pickWhy != h.readOnly {
		t.Fatalf("after the click: prompt %v, pick %q, why %q", e.prompt.kind, e.pick, e.pickWhy)
	}
	noRequest(t, requests)
	if len(h.added) != 0 {
		t.Fatalf("added %v", h.added)
	}
}

// A unit the host will not bind a record to is refused at the click, before
// any name is asked, with the host's message on the line.
func TestNewSpeakerBindRefusalStaysOnThePick(t *testing.T) {
	e, h, requests := speakerAddEditor(t, "en")
	h.refusal = errors.New("this unit has no script number")
	pressSpeakerPick(t, e, 0)
	clickCell(e, cellUnshownUnit)
	if e.prompt.open() || e.pick != pickParamUnit || e.pickWhy != h.refusal.Error() {
		t.Fatalf("after the click: prompt %v, pick %q, why %q", e.prompt.kind, e.pick, e.pickWhy)
	}
	noRequest(t, requests)
	if len(h.added) != 0 {
		t.Fatalf("added %v", h.added)
	}
}
