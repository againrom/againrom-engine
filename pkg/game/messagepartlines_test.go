package game

import (
	"slices"
	"strings"
	"testing"

	"againrom/pkg/formats/alm"
)

// A body edit of a part another header follows keeps the line break before
// that header, and every byte it did not change.
func TestMessagePartBodyEditKeepsTheNextHeadersLine(t *testing.T) {
	for _, nl := range []string{"\r\n", "\n"} {
		raw := "<part=1>" + nl + "One." + nl + "<part=2>" + nl + "Two." + nl + "<part=3>" + nl + "Three."
		d := decodeMessageMarkup(raw)
		var edits []messagePageEdit
		for _, i := range d.pages() {
			_, body, _ := d.Tags[i].text()
			if i == 1 {
				body = "Two b."
			}
			edits = append(edits, messagePageEdit{Source: i, Number: d.Tags[i].Number, Body: body, Speaker: -1})
		}
		want := strings.Replace(raw, "Two.", "Two b.", 1)
		if got, err := d.write(edits, false); err != nil || got != want {
			t.Errorf("line break %q: wrote %q, %v; want %q", nl, got, err, want)
		}
	}
}

// The same edit through the second game's mission text section, with one undo.
func TestSecondMapMessagePartEditKeepsTheNextHeadersLine(t *testing.T) {
	const file = "main/text/mission10.txt"
	text := "#event5\r\n<part=1>\r\nOne.\r\n<part=2>\r\nTwo.\r\n<part=3>\r\nThree.\r\n#event7\r\nNobody.\r\n"
	host, _ := secondEventTextHost(t, text)
	parts := host.MessageParts(5)
	if len(parts) != 3 {
		t.Fatalf("event 5 has %d parts", len(parts))
	}
	parts[1].Body = "Two b."
	if _, err := host.SetMessageParts(5, parts); err != nil {
		t.Fatal(err)
	}
	if got, want := string(host.workspace.Pages[file]), strings.Replace(text, "Two.", "Two b.", 1); got != want {
		t.Fatalf("the file after the edit %q, want %q", got, want)
	}
	if _, err := host.Undo(); err != nil || string(host.workspace.Pages[file]) != text {
		t.Fatalf("one undo gave %q, %v", host.workspace.Pages[file], err)
	}
}

// The hero-role speakers are the row's list: the first game's row holds 21 to
// 24, and a second-game map labels and notes the speakers its own row names.
func TestHeroRoleSpeakersComeFromTheFormatRow(t *testing.T) {
	var ids []int64
	for _, r := range editRows[alm.FirstFormat].heroRoles {
		ids = append(ids, r.ID)
	}
	if !slices.Equal(ids, []int64{21, 22, 23, 24}) {
		t.Fatalf("the first game's hero roles %v", ids)
	}
	host, _ := secondEventTextHost(t, eventTextFixture)
	notes := host.MessageFields(5)[1].IconNotes
	for _, id := range ids {
		if notes[id] == "" {
			t.Errorf("speaker %d has no note", id)
		}
	}
	row := editRows[alm.SecondFormat]
	saved := row.heroRoles
	t.Cleanup(func() { row.heroRoles = saved })
	row.heroRoles = []heroRole{{ID: 30, Word: "editor.message.role.21"}}
	notes = host.MessageFields(5)[1].IconNotes
	if notes[30] == "" || notes[21] != "" {
		t.Errorf("the second game's notes %v do not follow its row", notes)
	}
	if rank := speakerRank(row.heroRoles, 30); rank != 0 || speakerRank(row.heroRoles, 21) != 1 {
		t.Errorf("speaker ranks follow the row: %d", rank)
	}
}
