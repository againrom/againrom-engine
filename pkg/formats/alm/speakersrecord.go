package alm

// The Againrom speakers record: the map's own speakers, each bound to one
// unit of the map by the unit's script number, with the number a message
// names it by and the name a dialogue shows. It rides in any map of either
// format; the original steps over its id as over every id past its records.
//
// Every word is a little-endian uint32. The payload is the head, then the
// rows back to back in unit order, and it ends exactly after the last one:
//
//	head  +0x00 version (1), +0x04 row count
//	row   +0x00 speaker number, FirstMapSpeaker to LastMapSpeaker
//	      +0x04 unit script number, 1 to 65535
//	      +0x08 name length L, then L bytes of name, UTF-8

import (
	"encoding/binary"
	"fmt"
	"strings"
	"unicode/utf8"
)

// The speakers record's numbers.
const (
	SpeakersRecordTypeID   = 102
	SpeakersRecordVersion  = 1
	SpeakersRecordHeadSize = 8
	// SpeakersRecordName bounds a name's bytes.
	SpeakersRecordName = 255
	// FirstMapSpeaker and LastMapSpeaker bound a row's speaker number: five
	// digits, as the second game's message tag reads, below the mods' band
	// and above the game's own records. A message resolves a number of the
	// band against the open map's record alone.
	FirstMapSpeaker = 10000
	LastMapSpeaker  = 19999
)

// MapSpeaker is one row of the speakers record: the speaker number, the
// unit's script number and the speaker's name.
type MapSpeaker struct {
	Number int32
	Unit   uint16
	Name   string
}

// InMapSpeakerBand reports whether speaker number n is of the map's band.
func InMapSpeakerBand(n int64) bool { return n >= FirstMapSpeaker && n <= LastMapSpeaker }

// FreeMapSpeaker is the lowest number of the band no row of rows holds,
// false when every number is held.
func FreeMapSpeaker(rows []MapSpeaker) (int32, bool) {
	held := make(map[int32]bool, len(rows))
	for _, r := range rows {
		held[r.Number] = true
	}
	for n := int32(FirstMapSpeaker); n <= LastMapSpeaker; n++ {
		if !held[n] {
			return n, true
		}
	}
	return 0, false
}

func speakersRefusal(format string, args ...any) error {
	return fmt.Errorf("alm: the speakers record: "+format, args...)
}

// checkSpeakers refuses rows the record cannot hold: a number outside the
// band or held twice, unit 0, units out of order or named twice, or a name
// that is empty, over SpeakersRecordName bytes, not UTF-8 or holds a
// control character.
func checkSpeakers(rows []MapSpeaker) error {
	numbers := make(map[int32]bool, len(rows))
	for i, s := range rows {
		switch {
		case !InMapSpeakerBand(int64(s.Number)) || numbers[s.Number]:
			return speakersRefusal("unit %d's number %d is outside %d to %d or held twice", s.Unit, s.Number, FirstMapSpeaker, LastMapSpeaker)
		case s.Unit == 0:
			return speakersRefusal("a row names unit 0")
		case i > 0 && s.Unit <= rows[i-1].Unit:
			return speakersRefusal("unit %d is out of order or named twice", s.Unit)
		case s.Name == "" || len(s.Name) > SpeakersRecordName || !utf8.ValidString(s.Name) ||
			strings.ContainsFunc(s.Name, func(r rune) bool { return r < 0x20 || r == 0x7f }):
			return speakersRefusal("unit %d's name %q is not a speaker name", s.Unit, s.Name)
		}
		numbers[s.Number] = true
	}
	return nil
}

// EncodeSpeakersRecord is the one encoder of the speakers record's payload.
// It refuses what DecodeSpeakersRecord refuses.
func EncodeSpeakersRecord(rows []MapSpeaker) ([]byte, error) {
	if err := checkSpeakers(rows); err != nil {
		return nil, err
	}
	le := binary.LittleEndian
	out := make([]byte, SpeakersRecordHeadSize)
	le.PutUint32(out, SpeakersRecordVersion)
	le.PutUint32(out[4:], uint32(len(rows)))
	for _, s := range rows {
		out = le.AppendUint32(out, uint32(s.Number))
		out = le.AppendUint32(out, uint32(s.Unit))
		out = le.AppendUint32(out, uint32(len(s.Name)))
		out = append(out, s.Name...)
	}
	return out, nil
}

// DecodeSpeakersRecord is the one decoder of the speakers record's payload.
// Every length is compared with the bytes left before anything is
// allocated; rows checkSpeakers refuses, a payload cut short and a byte
// after the last row are refused.
func DecodeSpeakersRecord(payload []byte) ([]MapSpeaker, error) {
	le := binary.LittleEndian
	total := len(payload)
	if total < SpeakersRecordHeadSize {
		return nil, speakersRefusal("%d bytes, under its %d-byte head", total, SpeakersRecordHeadSize)
	}
	if v := le.Uint32(payload); v != SpeakersRecordVersion {
		return nil, speakersRefusal("version %d, want %d", v, SpeakersRecordVersion)
	}
	n := int64(le.Uint32(payload[4:]))
	at := SpeakersRecordHeadSize
	if need := n * 12; need > int64(total-at) {
		return nil, speakersRefusal("%d rows need %d bytes, %d remain", n, need, total-at)
	}
	rows := make([]MapSpeaker, 0, n)
	for i := range n {
		if total-at < 12 {
			return nil, speakersRefusal("row %d needs 12 bytes, %d remain", i, total-at)
		}
		number, unit, l := le.Uint32(payload[at:]), le.Uint32(payload[at+4:]), int64(le.Uint32(payload[at+8:]))
		at += 12
		if number > LastMapSpeaker || unit > 0xffff || l > int64(total-at) {
			return nil, speakersRefusal("row %d is number %d of unit %d with a %d-byte name; %d bytes remain", i, number, unit, l, total-at)
		}
		rows = append(rows, MapSpeaker{Number: int32(number), Unit: uint16(unit), Name: string(payload[at : at+int(l)])})
		at += int(l)
	}
	if at != total {
		return nil, speakersRefusal("%d byte(s) follow the last row", total-at)
	}
	if err := checkSpeakers(rows); err != nil {
		return nil, err
	}
	return rows, nil
}

// FrameSpeakersRecord is rows as one record of the stream: the record
// header, then the payload EncodeSpeakersRecord writes.
func FrameSpeakersRecord(rows []MapSpeaker) ([]byte, error) {
	payload, err := EncodeSpeakersRecord(rows)
	if err != nil {
		return nil, err
	}
	return frameRecord(SpeakersRecordTypeID, payload), nil
}

// Speakers is the rows the map's speakers record holds; none when it
// carries no record. Two records, or one DecodeSpeakersRecord refuses, is an
// error.
func (m *Map) Speakers() ([]MapSpeaker, error) {
	switch {
	case m == nil || m.speakersRecords == 0:
		return nil, nil
	case m.speakersRecords > 1:
		return nil, speakersRefusal("the map carries %d of them", m.speakersRecords)
	}
	return DecodeSpeakersRecord(m.speakersRecord)
}
