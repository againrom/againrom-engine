package game

import (
	"testing"

	"againrom/pkg/formats/sav"
)

func orderWordsRecord(raw map[string][]byte, values map[string]uint32) *sav.DocumentRecordData {
	r := &sav.DocumentRecordData{}
	for _, name := range loadedOrderRaw {
		r.Raw = append(r.Raw, sav.DocumentRawData{Name: name, Bytes: raw[name]})
	}
	r.Raw = append(r.Raw, sav.DocumentRawData{Name: "U158", Bytes: raw["U158"]})
	for _, name := range loadedOrderValues {
		r.Values = append(r.Values, sav.DocumentValueData{Name: name, Value: values[name]})
	}
	return r
}

func TestSameLoadedOrderWordsReadsTheFirstFieldOfAName(t *testing.T) {
	words := map[string][]byte{"U50": {1, 2}, "U54": {3}, "U58": {4, 5, 6}, "U158": {0, 0, 0, 0, 0, 0, 0, 0, 7, 8, 9}}
	values := map[string]uint32{"U6C": 1, "U136": 2}
	a := orderWordsRecord(words, values)
	if !sameLoadedOrderWords(a, orderWordsRecord(words, values)) {
		t.Fatal("equal records differ")
	}
	b := orderWordsRecord(words, values)
	b.Raw = append(b.Raw, sav.DocumentRawData{Name: "U50", Bytes: []byte{9}})
	if !sameLoadedOrderWords(a, b) {
		t.Error("a later field of the same name was read")
	}
	changed := map[string][]byte{"U50": {1, 2}, "U54": {3}, "U58": {4, 5, 7}, "U158": words["U158"]}
	if sameLoadedOrderWords(a, orderWordsRecord(changed, values)) {
		t.Error("different bytes match")
	}
	short := map[string][]byte{"U50": {1, 2}, "U54": {3}, "U58": {4, 5, 6}, "U158": {1}}
	if sameLoadedOrderWords(orderWordsRecord(short, values), orderWordsRecord(short, values)) {
		t.Error("a U158 field of 9 bytes or fewer matches")
	}
	empty := map[string][]byte{"U50": nil, "U54": {3}, "U58": {4, 5, 6}, "U158": words["U158"]}
	if sameLoadedOrderWords(orderWordsRecord(empty, values), orderWordsRecord(empty, values)) {
		t.Error("an empty field matches")
	}
	if sameLoadedOrderWords(a, orderWordsRecord(words, map[string]uint32{"U6C": 1, "U136": 3})) {
		t.Error("different values match")
	}
}
