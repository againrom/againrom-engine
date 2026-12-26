package game

import (
	"strconv"

	"againrom/pkg/base"
)

// ReadEventTextFor is the text of the mission's event as game g's files lay it
// out.
func ReadEventTextFor(src entrySource, game base.Game, mission, event int) ([]byte, bool) {
	return filesOf(game).eventText(src, game.Edition(), mission, event)
}

func (g *gameFiles) eventText(src entrySource, e base.Edition, mission, event int) ([]byte, bool) {
	page, _, ok := g.eventPage(src, e, mission, event)
	return page, ok
}

// A page at the first game's address is a map's own, which a mod
// serves there; it goes before the mission text's section.
func (g *gameFiles) eventPage(src entrySource, e base.Edition, mission, event int) ([]byte, townTalkText, bool) {
	if page, ok := ReadEventText(src, mission, event); ok {
		address, _ := EventTextPath(mission, event)
		return page, townTalkFile(address), true
	}
	if g.eventSection == nil {
		return nil, townTalkText{}, false
	}
	page, ok := g.eventSection(src, e, mission, event)
	return page, townTalkSection(eventPagePrefix + strconv.Itoa(event)), ok
}

func secondGameFailureText(src entrySource, code TextCode, mission int) []string {
	labels, _ := secondGameFailureEntries(src, code, mission)
	return labels
}

// secondGameFailureEntries is the mission's failure cache, entry n for
// reason n + 2 (R2-ENGINE-629), and the reasons whose entry is the main
// text slot because the mission text has no section for them.
func secondGameFailureEntries(src entrySource, code TextCode, mission int) (labels []string, slots []int32) {
	text := installText(src, missionTextSource.at(mission), code)
	if !text.present() {
		return nil, nil
	}
	words := LoadInstallWords(src, code)
	for reason := 2; reason < 1024; reason++ {
		label := text.numberedSection("failure", reason)
		if label == "" {
			if reason > 4 {
				break
			}
			label, _ = words.Global(0x118 + reason)
			slots = append(slots, int32(reason))
		}
		labels = append(labels, label)
	}
	return labels, slots
}
