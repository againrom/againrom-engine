package game

import (
	"strings"
	"testing"
	"unicode/utf8"

	"againrom/pkg/mod"
)

// A mod writes its install texts with either line end, and the reward line
// taken from the Russian install's words joins the text before it is encoded.
func TestModInstallTextTakesEitherLineEndAndAnInstallRewardLine(t *testing.T) {
	const talk = "<npc=44, part=1>\nfirst\n<npc=44, part=2>\nsecond\n"
	const sections = "#event1\n<npc=1, part=1>\nhello\n#\n"
	for _, end := range []string{"\n", "\r\n"} {
		serve := func(s string) []byte {
			b, err := modTextCheck(modFileCheck{selector: 1}, mod.InstallFile{Bytes: []byte(strings.ReplaceAll(s, "\n", end))})
			if err != nil {
				t.Fatal(err)
			}
			return b
		}
		for part, want := range []string{"first", "second"} {
			got, ok := dialoguePart(serve(talk), part+1, EventAudience{})
			if !ok || strings.TrimSpace(got) != want {
				t.Fatalf("line end %q part %d = %q, %v", end, part+1, got, ok)
			}
		}
		if got := secondGameTextSection(serve(sections), "event1"); !strings.HasPrefix(got, "<npc=1") {
			t.Fatalf("line end %q section = %q", end, got)
		}
	}
	label := EncodeInstallText("Плата", 1)
	line := utf8Words(label+": 400", 1)
	if line != "Плата: 400" || !utf8.ValidString(line) {
		t.Fatalf("reward line = %q", line)
	}
}
