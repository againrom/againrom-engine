package mapedit_test

import (
	"bytes"
	"slices"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
)

// The map's speakers record rides in a map of either format: one edit adds
// it after the last record, the map's bytes read back the same rows through
// the map's reader and a fresh editor, an edit of the rows replaces it, no
// rows take it out, undo and redo step through each, rows the record cannot
// hold are refused with nothing written, and the next number is the band's
// lowest free one.
func TestMapSpeakersRecordRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
		open func([]byte) (*alm.Map, error)
	}{
		{"first game", richFixture(orderType0First, 2), alm.Open},
		{"second game", secondPlacedMap(), func(b []byte) (*alm.Map, error) { return alm.OpenFormat(b, alm.SecondFormat) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, err := mapedit.New(tc.data)
			if err != nil {
				t.Fatal(err)
			}
			plain := bytes.Clone(e.Bytes())
			before, err := tc.open(plain)
			if err != nil {
				t.Fatal(err)
			}
			rows := []alm.MapSpeaker{{Number: alm.LastMapSpeaker, Unit: 3, Name: "Леди"}, {Number: alm.FirstMapSpeaker, Unit: 7, Name: "Guard"}}
			if err := e.SetMapSpeakers(rows); err != nil {
				t.Fatal(err)
			}
			saved := bytes.Clone(e.Bytes())
			m, err := tc.open(saved)
			if err != nil {
				t.Fatal(err)
			}
			if got, err := m.Speakers(); err != nil || !slices.Equal(got, rows) || m.RecordCount != before.RecordCount+1 {
				t.Fatalf("the saved map reads %v (%v) in %d records, want %v in %d", got, err, m.RecordCount, rows, before.RecordCount+1)
			}
			if n, ok := alm.FreeMapSpeaker(rows); !ok || n != alm.FirstMapSpeaker+1 {
				t.Fatalf("the next row's number is %d %v", n, ok)
			}
			back, err := mapedit.New(saved)
			if err != nil {
				t.Fatal(err)
			}
			if got, err := back.MapSpeakers(); err != nil || !slices.Equal(got, rows) {
				t.Fatalf("a fresh editor reads %v (%v)", got, err)
			}
			if err := e.SetMapSpeakers(rows[1:]); err != nil {
				t.Fatal(err)
			}
			if got, _ := e.MapSpeakers(); !slices.Equal(got, rows[1:]) {
				t.Fatalf("the edited record holds %v", got)
			}
			held := bytes.Clone(e.Bytes())
			for _, bad := range [][]alm.MapSpeaker{
				{{Number: 10001, Unit: 7, Name: "b"}, {Number: 10002, Unit: 3, Name: "a"}},
				{{Number: 10001, Unit: 3, Name: "a"}, {Number: 10002, Unit: 3, Name: "b"}},
				{{Number: 10001, Unit: 3, Name: "a"}, {Number: 10001, Unit: 4, Name: "b"}},
				{{Number: alm.FirstMapSpeaker - 1, Unit: 3, Name: "a"}},
				{{Number: alm.LastMapSpeaker + 1, Unit: 3, Name: "a"}},
				{{Number: 10001, Unit: 0, Name: "a"}},
				{{Number: 10001, Unit: 3, Name: ""}},
				{{Number: 10001, Unit: 3, Name: "a\nb"}},
			} {
				if err := e.SetMapSpeakers(bad); err == nil || !bytes.Equal(e.Bytes(), held) {
					t.Fatalf("rows %v were written (%v)", bad, err)
				}
			}
			if err := e.SetMapSpeakers(nil); err != nil {
				t.Fatal(err)
			}
			if got, _ := e.MapSpeakers(); got != nil || !bytes.Equal(e.Bytes(), plain) {
				t.Fatalf("no rows left %v", got)
			}
			if !e.Undo() || !bytes.Equal(e.Bytes(), held) || !e.Undo() || !e.Undo() || !bytes.Equal(e.Bytes(), plain) || e.Undo() {
				t.Fatal("undo does not step back through the three edits")
			}
			if !e.Redo() {
				t.Fatal("no redo")
			}
			if got, _ := e.MapSpeakers(); !slices.Equal(got, rows) {
				t.Fatalf("redo holds %v", got)
			}
			payload, _ := alm.EncodeSpeakersRecord(rows)
			for _, cut := range [][]byte{payload[:len(payload)-1], append(bytes.Clone(payload), 0), payload[:4]} {
				if _, err := alm.DecodeSpeakersRecord(cut); err == nil {
					t.Fatalf("the reader took a %d-byte payload", len(cut))
				}
			}
		})
	}
}
