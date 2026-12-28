package game

import (
	"bytes"
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/ui"
)

// actionOpcodes is the opcode each action id runs: an id names the first
// action that carries it, as the script panel reads them. With reasoned, an
// instant 5 whose first parameter is not above 0 stores no failure reason and
// no defeat is sent for it (R2-ENGINE-1729), so it runs as no arm.
func actionOpcodes(sc alm.Script, reasoned bool) map[uint32]uint32 {
	action := map[uint32]uint32{}
	for _, n := range sc.Actions {
		if _, ok := action[n.ID]; ok {
			continue
		}
		op := n.Opcode
		if reasoned && op == scriptOpLose && int32(n.Value[0]) <= 0 {
			op = 0
		}
		action[n.ID] = op
	}
	return action
}

// armTriggers are the triggers that run an action of opcode, in file order.
func armTriggers(sc alm.Script, opcode uint32, reasoned bool) []int {
	action := actionOpcodes(sc, reasoned)
	var out []int
	for i, t := range sc.Triggers {
		if mapload.DropsTrigger(t, sc.Extended) {
			continue
		}
		for _, id := range t.Acts {
			if id != 0 && action[id] == opcode {
				out = append(out, i)
				break
			}
		}
	}
	return out
}

// winNodes counts the action nodes that run instant 4.
func (r *editRow) winNodes(sc alm.Script) int {
	n := 0
	for _, a := range sc.Actions {
		if slices.Contains(r.winOpcodes, a.Opcode) {
			n++
		}
	}
	return n
}

// victory is the rule for a map nothing wins: a map is won only by instant 4
// (TRIG-END-009, MISSION-WIN-003). The first game runs it from a trigger; a
// row that counts nodes holds the map won when any action 4 node is there,
// whoever runs it (R2-ENGINE-2133).
func (c *mapCheck) victory() []mapHit {
	if c.scriptErr != nil {
		return nil
	}
	if rowFor(c.model).winNodes(c.script) > 0 || len(armTriggers(c.script, scriptOpWin, false)) > 0 {
		return nil
	}
	return []mapHit{{Text: c.say("editor.check.victory", c.tail(ui.RuleVictory, "editor.check.note.victory.default"))}}
}

// mapSides counts the roster's sides: two players are on one side when each
// names the other an ally, and a side holds every player such pairs join. A
// word names an ally when the word masked by keep is is.
func mapSides(groups []alm.Group, keep, is uint16) int {
	side := make([]int, len(groups))
	for i := range side {
		side[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for side[i] != i {
			i = side[i]
		}
		return i
	}
	for i := range groups {
		for j := i + 1; j < len(groups) && j < len(groups[i].Relation); j++ {
			if i < len(groups[j].Relation) && groups[i].Relation[j]&keep == is && groups[j].Relation[i]&keep == is {
				side[find(j)] = find(i)
			}
		}
	}
	n := 0
	for i := range side {
		if find(i) == i {
			n++
		}
	}
	return n
}

// alliedRelation is the roster relation word of an ally.
const alliedRelation = 2

// MapFacts states the map as the Map panel shows it. The answer is kept while
// the map bytes stay the same; nothing here writes the map.
func (s *mapInspectionEdits) MapFacts() ui.InspectionMapFacts {
	b := s.model.Bytes()
	if s.facts != nil && bytes.Equal(s.factsFor, b) {
		return s.withBriefing(*s.facts)
	}
	r := s.row()
	m, err := s.model.Map()
	f := mapFacts(m, err, r, s.model.TextField(alm.MapNameText))
	f.NoMode, f.NoStart, f.NoMetadata, f.NoSides = r.panelOff[panelMode], r.panelOff[panelStart], r.panelOff[panelMetadata], r.panelOff[panelSides]
	f.VictoryNone, f.DefeatNone, f.DefeatSome = r.panelWords["victory.none"], r.panelWords["defeat.none"], r.panelWords["defeat.some"]
	if f.NoSides {
		f.Sides = 0
	}
	if r.panelReads != "" {
		f.Reads = s.inspector.word(r.panelReads)
	}
	for line, dst := range map[panelLine]*string{panelMode: &f.ModeNote, panelStart: &f.StartNote, panelSides: &f.SidesNote} {
		if word := r.panelNotes[line]; word != "" {
			*dst = s.inspector.word(word)
		}
	}
	s.facts, s.factsFor = &f, b
	return s.withBriefing(f)
}

const (
	shortDescription = iota
	blockDescription
)

func mapDescription(m *alm.Map, r *editRow) string {
	return [...]string{shortDescription: m.Description, blockDescription: m.DescriptionBlock}[r.descriptionField]
}

func mapFacts(m *alm.Map, err error, r *editRow, name alm.TextField) ui.InspectionMapFacts {
	if err != nil {
		return ui.InspectionMapFacts{}
	}
	f := ui.InspectionMapFacts{Name: name.Decode([]byte(m.Name)), Description: mapDescription(m, r), Mode: m.Meta.Word70,
		Players: len(m.Groups), Sides: mapSides(m.Groups, r.allyKeep, r.allyIs)}
	for _, d := range mapload.DropCells(m) {
		f.Drops = append(f.Drops, image.Pt(int(d.X), int(d.Y)))
	}
	sc, err := m.Script()
	if err != nil {
		return f
	}
	f.WinNodes = r.winNodes(sc)
	for _, i := range armTriggers(sc, scriptOpWin, false) {
		f.Wins = append(f.Wins, sc.Triggers[i].Name)
	}
	for _, i := range armTriggers(sc, scriptOpLose, r.loseReasonMin > 0) {
		f.Losses = append(f.Losses, sc.Triggers[i].Name)
	}
	for _, n := range sc.Conditions {
		if n.Opcode == scriptCheckVIP {
			f.Protects++
		}
	}
	return f
}

// metaRange is one word of the map properties with its label and the range
// its field takes. A value the map holds outside the range stays until it is
// edited.
type metaRange struct {
	label    wordRef
	min, max uint32
}

// firstMetaRanges are the first game's map words with the ranges of the
// original editor's dialog (ALM-DLGINFO-290).
var firstMetaRanges = map[string]metaRange{
	ui.ModeFieldKey: {"editor.meta.players", 1, 50},
	"74":            {"editor.meta.level", 1, 9999},
}

func (x *MapInspector) metaRangeField(key string, r metaRange, v uint32) ui.InspectionField {
	return ui.InspectionField{
		Key: key, Label: x.word(string(r.label)), Meaning: x.word(string(r.label) + ".help"),
		Value: int64(v), ValueWidth: len(strconv.FormatUint(uint64(max(v, r.max)), 10)),
	}
}

// admits refuses v outside the range unless it is held, the value the map has.
func (r metaRange) admits(v uint64, held uint32) error {
	if v == uint64(held) || v >= uint64(r.min) && v <= uint64(r.max) {
		return nil
	}
	return wordErr("editor.err.castrange", r.label, v, r.min, r.max)
}

// modeField is the metadata field of the map's mode, type-0 +0x70: the two
// values a new map is given by name and, when the map holds another, that
// value as itself so it is kept until the author picks another
// (ALM-MODE-070).
func (x *MapInspector) modeField(v uint32) ui.InspectionField {
	f := ui.InspectionField{Key: ui.ModeFieldKey, Label: x.word("editor.panel.mode"), Value: int64(v)}
	f.Choices = []ui.InspectionChoice{
		x.wordChoice(int64(ui.MapModeSingle), "editor.mode.single"),
		x.wordChoice(int64(ui.MapModeMultiplayer), "editor.mode.multi"),
	}
	if v != ui.MapModeSingle && v != ui.MapModeMultiplayer {
		f.Choices = append(f.Choices, x.textChoice(int64(v), strconv.FormatUint(uint64(v), 10)))
	}
	return f
}

// startTimeField is the map's starting time: the word's minutes written as
// hours and minutes (ALM-EDITTIME-205). The game does not read the word
// (ALM-META-092).
func (x *MapInspector) startTimeField(v uint32) ui.InspectionField {
	f := workspaceText("0c", x.word("editor.meta.starttime"), fmt.Sprintf("%02d:%02d", v/60, v%60))
	f.Meaning = x.word("editor.meta.starttime.help")
	return f
}

// startTimeMinutes is a typed starting time as the number of its minutes;
// text that is not hours and minutes is returned unchanged.
func startTimeMinutes(value string) string {
	hours, minutes, ok := strings.Cut(strings.TrimSpace(value), ":")
	h, errH := strconv.ParseUint(hours, 10, 32)
	m, errM := strconv.ParseUint(minutes, 10, 32)
	if !ok || errH != nil || errM != nil || m > 59 {
		return value
	}
	return strconv.FormatUint(h*60+m, 10)
}
