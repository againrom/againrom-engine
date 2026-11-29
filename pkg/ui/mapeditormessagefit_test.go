package ui

import (
	"fmt"
	"testing"
)

// messageFitEdits measures a part as the number its body's length in bytes
// over ten, against a box of seven lines.
type messageFitEdits struct {
	*messageWindowEdits
}

func (m *messageFitEdits) MessageFit(parts []InspectionMessagePart, i int) (int, int) {
	return len(parts[i].Body) / 10, 7
}

// Each part body of the message window says how much of the message box it
// fills, and the count follows the text in the field.
func TestMessageWindowShowsHowMuchOfTheBoxEachPartFills(t *testing.T) {
	e := messageWindowEditor(t, "en", []InspectionMessagePart{
		{Source: 0, Number: 1, Body: "0123456789012345678901234567890123456789", Speaker: -1},
	})
	e.doc.Edits = &messageFitEdits{e.doc.Edits.(*messageWindowEdits)}
	e.openMessage(1)
	find := func() string {
		s, _, _ := e.messageSpec()
		for _, r := range s.Rows {
			if r.Kind == popupText && r.Label == fmt.Sprintf(e.word("editor.message.fit"), len(e.obj.buf[0])/10, 7) {
				return r.Label
			}
		}
		return ""
	}
	if got := find(); got != "Message box: 4 of 7 lines" {
		t.Fatalf("the fit row %q", got)
	}
	e.obj.buf[0] += "0123456789"
	if got := find(); got != "Message box: 5 of 7 lines" {
		t.Fatalf("the fit row after typing %q", got)
	}
}
