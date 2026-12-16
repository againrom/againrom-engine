package mapedit

import "againrom/pkg/formats/alm"

// MapSpeakers are the rows of the map's speakers record; none when the map
// carries no record.
func (e *Editor) MapSpeakers() ([]alm.MapSpeaker, error) {
	sp, ok := e.locate().at(alm.SpeakersRecordTypeID)
	if !ok {
		return nil, nil
	}
	return alm.DecodeSpeakersRecord(e.data[sp.payloadOff : sp.payloadOff+sp.payloadSize])
}

// SetMapSpeakers writes rows as the map's speakers record, as one edit: it
// replaces the record the map carries, adds one after the last record, or
// takes the record out for no rows. Rows the record cannot hold are refused
// with nothing written.
func (e *Editor) SetMapSpeakers(rows []alm.MapSpeaker) error {
	framed, err := alm.FrameSpeakersRecord(rows)
	if err != nil {
		return err
	}
	f := e.locate()
	sp, ok := f.at(alm.SpeakersRecordTypeID)
	switch {
	case ok && len(rows) == 0:
		e.apply(edit{replace(sp.headerOff, e.data[sp.headerOff:sp.payloadOff+sp.payloadSize], nil), e.wordPart(alm.FileRecordCount, -1)})
	case ok:
		e.apply(edit{replace(sp.headerOff, e.data[sp.headerOff:sp.payloadOff+sp.payloadSize], framed)})
	case len(rows) > 0:
		last := f.physical[len(f.physical)-1]
		e.apply(edit{replace(last.payloadOff+last.payloadSize, nil, framed), e.wordPart(alm.FileRecordCount, 1)})
	}
	return nil
}
