package ui

import (
	"errors"
	"strings"
)

// InspectionSpeakerRecords is a map host that can write a speaker record into
// the mod that holds the map. A map outside a mod answers CanAddSpeaker false.
type InspectionSpeakerRecords interface {
	// CanAddSpeaker reports whether a record can be added for placement
	// unit, which no record shows for the reason miss gives.
	CanAddSpeaker(unit int, miss SpeakerMiss) bool
	// SpeakerAddRefusal says why a miss that would offer a record does not:
	// the line the click shows, empty when no such reason holds.
	SpeakerAddRefusal(miss SpeakerMiss) string
	// SpeakerBindRefusal says why a record cannot be bound to placement unit,
	// nil when it can.
	SpeakerBindRefusal(unit int) error
}

// InspectionUnitSpeakers is a host that writes make speaker's record: a
// record bound to a unit that shows the unit itself and holds no picture.
type InspectionUnitSpeakers interface {
	// AddUnitSpeaker writes the record bound to placement unit and answers
	// its number; an empty name is the unit's own label.
	AddUnitSpeaker(unit int, name string) (int64, error)
	// UnitSpeakerRecord is the record bound to placement unit, written by
	// AddUnitSpeaker when the unit has none; wrote says it was written.
	UnitSpeakerRecord(unit int) (id int64, wrote bool, err error)
}

// speakerPrompt is what the add-a-speaker prompt holds: the clicked unit and
// the way back to the speaker pick that opened it.
type speakerPrompt struct {
	unit int
	back func()
}

// speakerAddHost is the document's host when it can write speaker records.
func (e *MapEditor) speakerAddHost() (InspectionSpeakerRecords, bool) {
	if e.doc == nil {
		return nil, false
	}
	host, ok := Seam[InspectionSpeakerRecords](e.doc.Edits)
	_, makes := Seam[InspectionUnitSpeakers](e.doc.Edits)
	return host, ok && makes
}

// speakerBinds reports whether make speaker is offered for placement unit,
// which the host's pick answers with why: the host can bind a record to it.
func (e *MapEditor) speakerBinds(unit int, why SpeakerMiss) bool {
	adder, ok := e.speakerAddHost()
	return ok && adder.SpeakerAddRefusal(why) == "" && adder.CanAddSpeaker(unit, why) && adder.SpeakerBindRefusal(unit) == nil
}

// askSpeaker opens the add-a-speaker prompt for placement unit, its text
// already the name when a refused picture brought it back. back returns to
// the armed speaker pick; the popup's own cancel point stays as it was.
func (e *MapEditor) askSpeaker(unit int, name string, back func()) {
	saved := e.cancelRestore
	e.openPrompt(editorPrompt{kind: promptSpeaker, path: name, speaker: &speakerPrompt{unit: unit, back: back}})
	e.cancelRestore = saved
}

// speakerPromptStep is make speaker: the record bound to the unit, named by
// the name typed or, empty, by the unit's own label. No picture is asked: the
// dialogue shows the unit itself.
func (e *MapEditor) speakerPromptStep(value string) error {
	p := e.prompt.speaker
	own, ok := Seam[InspectionUnitSpeakers](e.doc.Edits)
	if _, adds := e.speakerAddHost(); p == nil || !ok || !adds {
		e.dropPrompt()
		return errors.New(e.plainWord("editor.speaker.add.noroom"))
	}
	name := strings.TrimSpace(value)
	unit, back := p.unit, p.back
	e.dropPrompt()
	e.speakerAddedAs(unit, name, back)(own.AddUnitSpeaker(unit, name))
	return nil
}

// speakerAddedAs takes the answer of the record's writer for the record named
// name; a refusal brings the name prompt back with its text and the refusal.
func (e *MapEditor) speakerAddedAs(unit int, name string, back func()) func(int64, error) {
	return func(id int64, err error) {
		if err != nil {
			e.askSpeaker(unit, name, back)
			e.message = err.Error()
			return
		}
		e.leave(leavePick)
		e.refreshSpeakerChoices()
		e.paramPicked(targetSpeaker, pickedValue{number: id})
	}
}

// refreshSpeakerChoices asks the host again for the speaker lists of the open
// message's cards, so a record just added is listed by name as an installed
// record is. Each card keeps the value it holds.
func (e *MapEditor) refreshSpeakerChoices() {
	host, ok := Seam[InspectionMessages](e.doc.Edits)
	if !ok {
		return
	}
	o := &e.obj
	for i, part := range o.messageParts {
		f := 2*i + 1
		if f >= len(o.fields) {
			break
		}
		fresh := host.MessageFields(e.messagePage, part.Source, int(part.Heroes))
		if len(fresh) != 2 {
			continue
		}
		fresh[1].Value = o.fields[f].Value
		o.fields[f] = fresh[1]
	}
}
