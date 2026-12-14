package words

import (
	"strings"
	"testing"
)

// TestRussianWordsAreNotUTF8ReadAsLatin1 rejects a Russian word whose Cyrillic
// was written as UTF-8 bytes read back as Latin-1: such a word holds no
// Cyrillic, so the editor's font draws it as question marks.
func TestRussianWordsAreNotUTF8ReadAsLatin1(t *testing.T) {
	table, err := readTable(Engine(), "ru")
	if err != nil {
		t.Fatal(err)
	}
	for id, v := range table {
		if strings.ContainsAny(v, "ÐÑ") && !strings.ContainsAny(v, "абвгдеёжзийклмнопрстуфхцчшщъыьэюя") {
			t.Errorf("word %s is mis-decoded text: %q", id, v)
		}
	}
}
