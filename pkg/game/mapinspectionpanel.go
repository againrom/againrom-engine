package game

import (
	"bytes"
	"image"
	"strconv"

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
func winNodes(sc alm.Script) int {
	n := 0
	for _, a := range sc.Actions {
		if a.Opcode == scriptOpWin {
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
	if count := rowFor(c.model).winCount; count != nil {
		if count(c.script) > 0 {
			return nil
		}
	} else if len(armTriggers(c.script, scriptOpWin, false)) > 0 {
		return nil
	}
	return []mapHit{{Text: "nothing wins this map: " + c.tail(ui.RuleVictory,
		"it is endless; no trigger runs instant 4, the one action that wins a map")}}
}

// mapSides counts the roster's sides: two players are on one side when each
// names the other an ally, and a side holds every player such pairs join.
func mapSides(groups []alm.Group) int {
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
			if i < len(groups[j].Relation) && groups[i].Relation[j] == alliedRelation && groups[j].Relation[i] == alliedRelation {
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
		return *s.facts
	}
	r := s.row()
	m, err := s.model.Map()
	f := mapFacts(m, err, r)
	f.NoMode, f.NoStart, f.NoMetadata, f.NoSides = r.panelOff["mode"], r.panelOff["start"], r.panelOff["metadata"], r.panelOff["sides"]
	f.VictoryNone, f.DefeatNone, f.DefeatSome = r.panelWords["victory.none"], r.panelWords["defeat.none"], r.panelWords["defeat.some"]
	if f.NoSides {
		f.Sides = 0
	}
	if r.panelReads != "" {
		f.Reads = s.inspector.word(r.panelReads)
	}
	s.facts, s.factsFor = &f, b
	return f
}

func mapFacts(m *alm.Map, err error, r *editRow) ui.InspectionMapFacts {
	if err != nil {
		return ui.InspectionMapFacts{}
	}
	f := ui.InspectionMapFacts{Name: alm.MapNameText.Decode([]byte(m.Name)), Description: m.Description, Mode: m.Meta.Word70,
		Players: len(m.Groups), Sides: mapSides(m.Groups)}
	if r.description != nil {
		f.Description = r.description(m)
	}
	for _, d := range mapload.DropCells(m) {
		f.Drops = append(f.Drops, image.Pt(int(d.X), int(d.Y)))
	}
	sc, err := m.Script()
	if err != nil {
		return f
	}
	if r.winCount != nil {
		f.WinNodes = r.winCount(sc)
	}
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

// modeField is the metadata field of the map's mode, type-0 +0x70: the two
// values a new map is given by name and, when the map holds another, that
// value as itself so it is kept until the author picks another
// (ALM-MODE-070).
func (x *MapInspector) modeField(v uint32) ui.InspectionField {
	f := ui.InspectionField{Key: ui.ModeFieldKey, Label: x.inspectionUTF8(x.word("editor.panel.mode")), Value: int64(v)}
	f.Choices = []ui.InspectionChoice{
		{Value: int64(ui.MapModeSingle), Label: x.inspectionUTF8(x.word("editor.mode.single"))},
		{Value: int64(ui.MapModeMultiplayer), Label: x.inspectionUTF8(x.word("editor.mode.multi"))},
	}
	if v != ui.MapModeSingle && v != ui.MapModeMultiplayer {
		f.Choices = append(f.Choices, ui.InspectionChoice{Value: int64(v), Label: strconv.FormatUint(uint64(v), 10)})
	}
	return f
}
