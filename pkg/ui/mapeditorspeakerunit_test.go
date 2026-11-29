package ui

import (
	"errors"
	"testing"
)

// speakerUnitEdits is the add host that can also make a speaker of the unit's
// own look.
type speakerUnitEdits struct {
	*speakerAddEdits
	made []int
}

func (h *speakerUnitEdits) AddUnitSpeaker(unit int, name string) (int64, error) {
	h.made = append(h.made, unit)
	return 20000, h.addErr
}

// An empty name at the add-a-speaker prompt asks no picture window when the
// host makes speakers of the unit's look: the record is written and picked.
// A host that cannot keeps the refusal of the empty name.
func TestNewSpeakerEmptyNameTakesTheUnitsLook(t *testing.T) {
	e, h, requests := speakerAddEditor(t, "en")
	own := &speakerUnitEdits{speakerAddEdits: h}
	e.doc.Edits = own
	armSpeakerPrompt(t, e)
	if err := e.Key("enter"); err != nil {
		t.Fatal(err)
	}
	noRequest(t, requests)
	if len(own.made) != 1 || own.made[0] != 1 || len(h.added) != 0 || e.prompt.open() || e.obj.buf[1] != "20000" {
		t.Fatalf("made %v, added %v, prompt %v, speaker %q", own.made, h.added, e.prompt.kind, e.obj.buf[1])
	}
}

// A refusal of the unit's look brings the name prompt back with the refusal.
func TestNewSpeakerEmptyNameRefusedKeepsThePrompt(t *testing.T) {
	e, h, requests := speakerAddEditor(t, "en")
	h.addErr = errors.New("no picture")
	e.doc.Edits = &speakerUnitEdits{speakerAddEdits: h}
	armSpeakerPrompt(t, e)
	if err := e.Key("enter"); err != nil {
		t.Fatal(err)
	}
	noRequest(t, requests)
	if e.prompt.kind != promptSpeaker || e.message != "no picture" || e.pick != pickParamUnit || e.obj.buf[1] != "-1" {
		t.Fatalf("prompt %v, message %q, pick %q, speaker %q", e.prompt.kind, e.message, e.pick, e.obj.buf[1])
	}
}
