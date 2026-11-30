package game

import (
	"testing"

	"againrom/pkg/ui"
)

// Both fills enter through the one entry body; each answers with its own
// advance.
func TestMapEntryReadsItsFillWhicheverFilledIt(t *testing.T) {
	address, ok := MissionMap(10)
	if !ok {
		t.Fatal("no map for mission 10")
	}
	for _, tc := range []struct {
		name string
		fill func(advanced *int) mapEntry
	}{
		{"campaign", func(*int) mapEntry { return campaignEntry(noGuests{}) }},
		{"session", func(advanced *int) mapEntry {
			s := &mapSession{entry: MapEntry{Source: address}, end: func(*Mission) string { return "" }}
			f := sessionEntry(s)
			f.mapFile = mapInContainer
			own := f.advance
			f.advance = func(p missionPorts, n int, ms *Mission, d ui.MapAdvance) ui.MapAdvance {
				*advanced++
				return own(p, n, ms, d)
			}
			return f
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEntryFixture(t, &recordingAudio{})
			var advanced int
			ports := e.ports
			if tc.name == "campaign" {
				through := ports.advance
				ports.advance = func(n int, ms *Mission, d ui.MapAdvance) ui.MapAdvance {
					advanced++
					return through(n, ms, d)
				}
			}
			r := e.request()
			r.fill = tc.fill(&advanced)
			p, err := enterMission(r, ports)
			if err != nil {
				t.Fatalf("enterMission: %v", err)
			}
			if p.viewer == nil || advanced != 1 || p.advance == nil {
				t.Fatalf("viewer %v advanced %d, want a viewer and one advance", p.viewer, advanced)
			}
		})
	}
}

// A session's leave commits through the session's own end and carries nothing
// to the campaign.
func TestSessionEntryCommitsThroughItsOwnEnd(t *testing.T) {
	ended := 0
	s := &mapSession{end: func(*Mission) string { ended++; return "written" }}
	driver := func(...ui.NoticeAction) (ui.NoticeDest, string, ui.MapOpener) {
		return ui.NoticeToMapList, "", nil
	}
	ports := missionPorts{session: &CampaignSession{}}
	advance := sessionEntry(s).advances(ports, 0, &Mission{}, driver)
	dest, msg, _ := advance(ui.NoticeLeave)
	if dest != ui.NoticeToCharacters || msg != "written" || ended != 1 {
		t.Fatalf("dest %v msg %q ended %d", dest, msg, ended)
	}
	if ports.session.live != nil {
		t.Fatal("the session entry advanced to the campaign successor")
	}
}
