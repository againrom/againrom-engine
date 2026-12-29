package game

import (
	"slices"
	"strings"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/render/text"
	"againrom/pkg/ui"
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
	host, _ := secondEventTextHost(t, "#event5\r\nHello.\r\n#event7\r\n<part=1 npc=21>\r\nHello.\r\n")
	x := host.inspector
	x.table.NPCCatalog = &data.NPCCatalog{Entries: []data.NPCEntry{{ID: 22, Name: "Other"}, {ID: 24, Name: "Visitor"}}}
	for _, tc := range []struct {
		language string
		selector int
		names    [2]string
	}{
		{"english", 0, [2]string{"Igles", "Dina"}},
		{"russian", text.SelectorConverting, [2]string{"Иглез", "Дайна"}},
	} {
		x.archives.Base.Profile.Language = tc.language
		x.font = &text.Font{Selector: tc.selector}
		x.table.NPCNames = make([]string, 23)
		for i, name := range tc.names {
			line, err := encodeSaveLabel(name, tc.selector)
			if err != nil {
				t.Fatal(err)
			}
			x.table.NPCNames[21+i] = line
		}
		for _, page := range []uint32{5, 7} {
			field := host.MessageFields(page)[1]
			if (field.Value == 21) != (page == 7) {
				t.Fatalf("event %d speaker %d", page, field.Value)
			}
			if len(field.Choices) < 4 || field.Choices[0].Value != -1 || field.Choices[1].Value != 21 ||
				field.Choices[2].Value != 22 || field.Choices[3].Value != 23 {
				t.Fatalf("%s event %d speaker order %+v", tc.language, page, field.Choices)
			}
			for i, want := range []string{x.word("editor.message.role.21"), tc.names[0], tc.names[1], "Visitor"} {
				id := int64(21 + i)
				if field.Captions[id] != want || (field.IconNotes[id] != "") != (id == 21) {
					t.Errorf("%s speaker %d caption %q, note %q", tc.language, id, field.Captions[id], field.IconNotes[id])
				}
				if i < 3 && speakerChoiceName(field.Choices[i+1].Label) != want {
					t.Errorf("%s event %d speaker %d label %q, want %q", tc.language, page, id, field.Choices[i+1].Label, want)
				}
				node := ui.CampaignGraphNode{Kind: ui.GraphHandout, Place: ui.GraphInn, Number: int(id)}
				if got := host.graphName(node); !strings.HasSuffix(got, " ("+want+")") {
					t.Errorf("speaker %d graph name %q, want %q", id, got, want)
				}
			}
		}
	}
	row := editRows[alm.SecondFormat]
	saved := row.heroRoles
	t.Cleanup(func() { row.heroRoles = saved })
	row.heroRoles = []heroRole{{ID: 30, Word: "editor.message.role.21"}}
	notes := host.MessageFields(5)[1].IconNotes
	if notes[30] == "" || notes[21] != "" {
		t.Errorf("the second game's notes %v do not follow its row", notes)
	}
	if rank := speakerRank(row.heroRoles, 30); rank != 0 || speakerRank(row.heroRoles, 21) != 1 {
		t.Errorf("speaker ranks follow the row: %d", rank)
	}
}
