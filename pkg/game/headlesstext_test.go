package game

import (
	"encoding/json"
	"testing"
	"unicode/utf8"
)

// Every text of a member in the headless output is UTF-8, under each text
// selector an install may state.
func TestHeadlessMemberTextsAreUTF8(t *testing.T) {
	const word = "Железный меч"
	for _, selector := range []int{0, 1} {
		raw, err := fontTextCodec{selector}.Encode(word)
		if err != nil {
			t.Fatal(err)
		}
		if utf8.Valid(raw) {
			t.Fatalf("selector %d: the font's bytes are UTF-8 already", selector)
		}
		s := string(raw)
		m := HeadlessMemberSnapshot{Name: s, Weapon: &HeadlessWeaponSnapshot{Name: s},
			Worn: []HeadlessWornSnapshot{{Name: s, Info: []string{s, "Iron\n" + s}}}}
		m.decodeText(headlessText(selector))
		out, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		var got HeadlessMemberSnapshot
		if err := json.Unmarshal(out, &got); err != nil {
			t.Fatal(err)
		}
		w := got.Worn[0]
		for _, text := range []string{got.Name, got.Weapon.Name, w.Name, w.Info[0]} {
			if text != word {
				t.Errorf("selector %d: the output holds %q, want %q", selector, text, word)
			}
		}
		if w.Info[1] != "Iron\n"+word {
			t.Errorf("selector %d: a line of two rows reads %q", selector, w.Info[1])
		}
	}
}
