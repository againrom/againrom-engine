package ui

// InspectionSpeakerRecords is a map host that can make a unit of the map its
// own speaker: a record bound to the unit, which the map holds.
type InspectionSpeakerRecords interface {
	// CanAddSpeaker reports whether a record can be added for placement
	// unit, which no record shows for the reason miss gives.
	CanAddSpeaker(unit int, miss SpeakerMiss) bool
	// SpeakerBindRefusal says why a record cannot be bound to placement unit,
	// nil when it can.
	SpeakerBindRefusal(unit int) error
}

// InspectionUnitSpeakers is a host that writes make speaker's record: a
// record bound to a unit that shows the unit itself and holds no picture.
type InspectionUnitSpeakers interface {
	// UnitSpeakerChoice is the speaker list's choice of the record that
	// shows placement unit: the record bound to it, or the one
	// UnitSpeakerRecord writes for it, whose number is none of held, the
	// numbers earlier picks of the card promised. Nothing is written.
	UnitSpeakerChoice(unit int, held []int64) (InspectionChoice, error)
	// UnitSpeakerRecord is the record bound to placement unit, written by
	// make speaker when the unit has none; wrote says it was written.
	UnitSpeakerRecord(unit int) (id int64, wrote bool, err error)
	// OneStep runs write and leaves the steps of the edit history it makes
	// one step; a write that fails leaves none.
	OneStep(write func() error) error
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
	return ok && adder.CanAddSpeaker(unit, why) && adder.SpeakerBindRefusal(unit) == nil
}

// inOneStep runs write, the unit speakers' records and the write that names
// them, as one step of the host's edit history where the host offers it.
func (e *MapEditor) inOneStep(write func() error) error {
	if host, ok := Seam[InspectionUnitSpeakers](e.doc.Edits); ok {
		return host.OneStep(write)
	}
	return write()
}
