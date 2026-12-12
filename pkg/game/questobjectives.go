package game

import (
	"fmt"

	"againrom/pkg/base"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// MissionObjectives reads the installed briefing for this mission. The owner
// identified m110's briefing on the original objectives panel. MISSION-TEXT-005
// establishes the mission text family; ALM.Description is a map label.
func MissionObjectives(src entrySource, mission int) string {
	text, _ := missionTextPages{}.page(src, TextCode{}, mission, briefingKey)
	return text
}

// MissionObjectivesFor is the objectives text of the mission as game g's files
// lay it out.
func MissionObjectivesFor(src entrySource, game base.Game, mission int) string {
	task := filesOf(game).task
	text, _ := task.page(src, task.textCode(src, game.Edition()), mission, briefingKey)
	return text
}

// textCode is the text code the task texts take: the install's for the
// sections of a mission text file; page files take none and read no id.
func (p missionTextPages) textCode(src entrySource, e base.Edition) TextCode {
	if !p.sections {
		return TextCode{}
	}
	return InstallTextCode(src, e)
}

// The keys of a mission's task texts: the briefing, and sub-objective n
// under the key the form gives n.
const (
	briefingKey      = "briefing"
	objectiveKeyForm = "subobjective%d"
)

// missionTextPages is where a game keeps a mission's task texts: the #key
// sections of its mission text file (R2-ENGINE-037), or the page files
// <key>.txt of its text folder, the first game's briefing.txt and its
// sub-objective pages in the second game's shape (DIV-6220).
type missionTextPages struct{ sections bool }

// page is the one reader of a task text: key's text, trimmed of white space,
// and whether the mission holds it with at least one byte.
func (p missionTextPages) page(src entrySource, code TextCode, mission int, key string) (string, bool) {
	if p.sections {
		return installText(src, missionTextSource.at(mission), code).sectionText(key)
	}
	dir := missionPageDirSource.at(mission)
	if !dir.ok {
		return "", false
	}
	t := installText(src, briefingSource.named(dir.within(key+".txt").path), TextCode{})
	return t.text(), len(t.bytes()) > 0
}

// objectiveLabels are the mission's sub-objective texts, row i the text of
// key i from 0 to the first absent or empty one, so row i pairs with
// objective state i (R2-ENGINE-890).
func (p missionTextPages) objectiveLabels(src entrySource, code TextCode, mission int) []string {
	var labels []string
	for i := 0; i < 1024-sim.ObjectiveSlotBase; i++ {
		label, ok := p.page(src, code, mission, fmt.Sprintf(objectiveKeyForm, i))
		if !ok {
			break
		}
		labels = append(labels, label)
	}
	return labels
}

// objectivesProfile is a game's row of the objectives panel and outcome text:
// subobjectives reads the mission text's sub-objective labels and shows each
// opened one below the briefing, lossEntries shows the failure entry of a
// lost mission's latched reason in place of the generic body, and npcKeys
// reads the placed speakers' keys. The empty row is the briefing and the
// body as given.
type objectivesProfile struct {
	subobjectives bool
	lossEntries   bool
	npcKeys       bool
}

// loadMissionText reads the per-mission text the game's objectives row names.
func loadMissionText(mw *mapWorld, src entrySource, ms *Mission, t *mapload.Table) {
	code := InstallTextCode(src, tableEdition(t))
	mw.authoredNames = missionUnitNames(src, code, ms.Number)
	row := mw.mission.files().objectives
	if row == (objectivesProfile{}) {
		return
	}
	if row.subobjectives {
		mw.mission.objectiveLabels = mw.mission.files().task.objectiveLabels(src, code, ms.Number)
	}
	if row.npcKeys {
		mw.mission.npcKeys = secondGameNPCKeys(ms, t)
	}
	if row.lossEntries {
		mw.mission.failureText = secondGameFailureText(src, code, ms.Number)
	}
}

// outcomeText is the outcome notice's text: the body as given, or for a lost
// mission the failure entry of the latched loss reason - 2 (R2-ENGINE-629);
// a reason outside the entries keeps the generic body (DIV-4223).
func outcomeText(mw *mapWorld, body string) string {
	m := mw.mission
	if !m.files().objectives.lossEntries {
		return body
	}
	if r := int64(m.lossReason) - 2; m.outcome == sim.OutcomeLost && r >= 0 && r < int64(len(m.failureText)) && m.failureText[r] != "" {
		body = m.failureText[r]
	}
	return body
}

// missionObjectives is the one producer of the objectives window's rows:
// for each cached text i, in cache order, whose objective state i is
// nonzero, the text and the mark its state selects (R2-ENGINE-888). A game
// whose row reads no sub-objectives shows none.
func (mw *mapWorld) missionObjectives() []ui.QuestObjective {
	if mw.mission == nil || !mw.mission.files().objectives.subobjectives {
		return nil
	}
	var rows []ui.QuestObjective
	for i, label := range mw.mission.objectiveLabels {
		value := mw.world.ObjectiveState(i)
		if value == 0 {
			continue
		}
		rows = append(rows, ui.QuestObjective{Text: label, Mark: objectiveMark(value)})
	}
	return rows
}

// objectiveMark is the subobj.256 frame an objective state draws: bit 2
// frame 1, else bit 4 frame 2, else bit 1 frame 0, else none (R2-ENGINE-888,
// R2-ENGINE-889).
func objectiveMark(state int32) int {
	switch {
	case state&2 != 0:
		return 1
	case state&4 != 0:
		return 2
	case state&1 != 0:
		return 0
	}
	return ui.NoObjectiveMark
}
