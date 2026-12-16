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
	refusal error
	addErr  error
	added   []int
}

func (h *speakerAddEdits) CanAddSpeaker(int, SpeakerMiss) bool { return true }
func (h *speakerAddEdits) SpeakerBindRefusal(int) error        { return h.refusal }
func (h *speakerAddEdits) UnitSpeakerChoice(unit int, _ []int64) (InspectionChoice, error) {
	if h.addErr != nil {
		return InspectionChoice{}, h.addErr
	}
	return InspectionChoice{Value: 10007, Label: "10007: Lady"}, nil
}
func (h *speakerAddEdits) UnitSpeakerRecord(unit int) (int64, bool, error) {
	h.added = append(h.added, unit)
	return 10007, true, nil
}
func (h *speakerAddEdits) OneStep(write func() error) error { return write() }
func (h *speakerAddEdits) MessageFields(page uint32, source ...int) []InspectionField {
	fields := h.speakerPickEdits.MessageFields(page, source...)
	if len(h.added) > 0 {
		fields[1].Choices = append(fields[1].Choices, InspectionChoice{Value: 10007, Label: "10007: Lady"})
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

// One click on a unit no record shows makes it the card's speaker: no
// prompt and no window open, the field shows the record's name at once, and
// the record is left for the card's write to make.
func TestNewSpeakerClickMakesTheUnitTheSpeaker(t *testing.T) {
	for _, lang := range []string{"en", "ru"} {
		t.Run(lang, func(t *testing.T) {
			e, h, requests := speakerAddEditor(t, lang)
			pressSpeakerPick(t, e, 0)
			clickCell(e, cellUnshownUnit)
			noRequest(t, requests)
			if e.prompt.open() || e.pick != pickNone || e.obj.buf[1] != "10007" || len(h.added) != 0 {
				t.Fatalf("after the click: prompt %v, pick %q, speaker %q, added %v", e.prompt.kind, e.pick, e.obj.buf[1], h.added)
			}
			if !popupHolds(e, "10007: Lady") {
				t.Fatalf("the speaker field does not show the name:\n%s", strings.Join(e.PopupLines(), "\n"))
			}
			if e.obj.madeSpeakers[10007] != 1 {
				t.Fatalf("the card's write would make %v", e.obj.madeSpeakers)
			}
		})
	}
}

// A unit the host cannot make a speaker of is refused at the click with the
// host's words on the line, and the pick stays armed.
func TestNewSpeakerRefusalStaysOnThePick(t *testing.T) {
	for _, refuse := range []func(h *speakerAddEdits) error{
		func(h *speakerAddEdits) error { h.addErr = errors.New("this unit starts dead"); return h.addErr },
		func(h *speakerAddEdits) error { h.refusal = errors.New("no script number"); return h.refusal },
	} {
		e, h, requests := speakerAddEditor(t, "en")
		err := refuse(h)
		pressSpeakerPick(t, e, 0)
		clickCell(e, cellUnshownUnit)
		if e.prompt.open() || e.pick != pickParamUnit || e.pickWhy != err.Error() || e.obj.buf[1] != "-1" {
			t.Fatalf("after the click: prompt %v, pick %q, why %q, speaker %q", e.prompt.kind, e.pick, e.pickWhy, e.obj.buf[1])
		}
		noRequest(t, requests)
	}
}
