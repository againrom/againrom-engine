package mod

import (
	"bytes"
	"strings"
	"testing"
)

const reportDialogue = "[[node]]\nid = 1\nspeaker = 7\nen = \"The raiders are gone.\"\nru = \"Разбойников больше нет.\"\nnext = 2\n\n" +
	"[[node]]\nid = 2\nen = \"Take this purse.\"\nru = \"Возьмите кошель.\"\n"

func reportMission(t *testing.T, row string, files map[string]string) (Mission, error) {
	t.Helper()
	src := "[[mission]]\nkey = \"m\"\nkind = \"replace\"\nnumber = 20\nmap = \"maps/town.almx\"\n" + row
	d, err := ParseMissions("m", MissionsFile, []byte(src), nil, "en")
	if err != nil {
		return Mission{}, err
	}
	_, dir := dialogueMission(t, files)
	got := d.Missions[0]
	return got, got.ReadFiles(dir)
}

func TestMissionReportNamesADialogueOfItsMapFolderAndReadsItsPages(t *testing.T) {
	m, err := reportMission(t, "report = \"debrief\"\nreport-place = \"inn\"\n", map[string]string{
		"maps/town.almx": "map", "maps/town.dialogs/debrief.toml": reportDialogue})
	if err != nil {
		t.Fatal(err)
	}
	if m.Report != "debrief" || m.ReportPlace != "inn" || m.ReportLine != 6 {
		t.Fatalf("report %q place %q line %d", m.Report, m.ReportPlace, m.ReportLine)
	}
	pages, err := m.ReportPages()
	if err != nil || len(pages) != 2 || !pages[0].Speaks || pages[0].Speaker != 7 || pages[1].Text["ru"] != "Возьмите кошель." {
		t.Fatalf("pages %+v: %v", pages, err)
	}
}

func TestMissionReportRefusals(t *testing.T) {
	withReplies := "[[node]]\nid = 1\nen = \"a\"\n[[reply]]\nen = \"b\"\n"
	for _, c := range []struct{ row, file, want string }{
		{"report = \"gone\"\n", reportDialogue, "report names dialogue \"gone\""},
		{"report = \"debrief\"\n", withReplies, "maps/town.dialogs/debrief.toml:4: node 1 offers replies"},
		{"report = \"debrief\"\nreport-place = \"shop\"\n", reportDialogue, "report-place"},
		{"report-place = \"inn\"\n", reportDialogue, "report-place requires report"},
		{"report = \"Bad Name\"\n", reportDialogue, "report"},
	} {
		_, err := reportMission(t, c.row, map[string]string{"maps/town.almx": "map", "maps/town.dialogs/debrief.toml": c.file})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: got %v, want %q", c.row, err, c.want)
		}
	}
	src := "[[mission]]\nkey = \"m\"\nkind = \"guest\"\nnumber = 101\nafter = 1\nguest = 3\nreport = \"debrief\"\n"
	if _, err := ParseMissions("m", MissionsFile, []byte(src), nil, "en"); err == nil || !strings.Contains(err.Error(), "names no map") {
		t.Errorf("a report on a row without a map: %v", err)
	}
}

func TestMissionWriterWritesTheReportByNameAndReadsItBack(t *testing.T) {
	src := []byte("[[mission]]\nkey = \"m\"\nkind = \"replace\"\nnumber = 20\nmap = \"maps/town.almx\"\n")
	before, err := ParseMissions("m", MissionsFile, src, nil, "en")
	if err != nil {
		t.Fatal(err)
	}
	after := []Mission{CloneMission(before.Missions[0])}
	after[0].Report, after[0].ReportPlace = "debrief", "tavern"
	out, err := WriteMissions(src, before.Missions, after)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte("report = \"debrief\"")) || !bytes.Contains(out, []byte("report-place = \"tavern\"")) {
		t.Fatalf("written:\n%s", out)
	}
	back, err := ParseMissions("m", MissionsFile, out, nil, "en")
	if err != nil || back.Missions[0].Report != "debrief" || back.Missions[0].ReportPlace != "tavern" {
		t.Fatalf("read back %+v: %v", back.Missions, err)
	}
	same, err := WriteMissions(src, before.Missions, before.Missions)
	if err != nil || !bytes.Equal(same, src) {
		t.Errorf("a row without a report changed:\n%s", same)
	}
}

func TestTalkPartsWritesOnePartPerPage(t *testing.T) {
	got := string(TalkParts([]TalkPart{{Speaks: true, NPC: 7, Body: "one"}, {Body: "two\nlines"}}))
	want := "<part=1 npc=7>\r\none\r\n<part=2>\r\ntwo\r\nlines\r\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
