package game

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func (x *MapInspector) scriptTargets(d *ui.InspectionDocument, m *alm.Map, sc alm.Script, vars *variableNumbers, w *editorWorkspaceState, row *editRow, heroes ui.HeroLabels) map[uint32][]ui.InspectionScriptTarget {
	limits := vars.limits
	out := map[uint32][]ui.InspectionScriptTarget{}
	add := func(kind, value uint32, record int, name, choice string, members int) {
		out[kind] = append(out[kind], ui.InspectionScriptTarget{Value: value, Record: record, Name: name, Choice: choice, Members: members})
	}
	counts := map[ui.RecordKind]map[uint32]int{ui.KindUnit: {}, ui.KindStructure: {}}
	for _, u := range m.Units {
		counts[ui.KindUnit][uint32(u.UnitID)]++
	}
	for _, o := range m.Objects {
		counts[ui.KindStructure][uint32(o.Field12)]++
	}
	// A number names the Group the game resolves it to (mapload.NamedMapGroup).
	holder, shared := map[uint32]uint32{}, map[uint32]bool{}
	var order []uint32
	for _, u := range m.Units {
		if _, seen := holder[u.GroupID]; !seen {
			order = append(order, u.GroupID)
			holder[u.GroupID], _ = mapload.NamedMapGroup(m.Units, u.GroupID)
		}
		shared[u.GroupID] = shared[u.GroupID] || u.Owner != holder[u.GroupID]
	}
	named := func(u alm.Unit) bool { return u.Owner == holder[u.GroupID] }
	groups := map[uint32]int{}
	for _, u := range m.Units {
		if named(u) {
			groups[u.GroupID]++
		}
	}
	add(mapload.ScriptGroup, scriptprofile.PartyHeroesGroup, -1, x.word("editor.param.heroesgroup"), "", 0)
	for _, r := range d.Records {
		if n := uint32(r.Index + 1); r.Kind == ui.KindPlayer && n < limits.Players {
			add(mapload.ScriptGroup, scriptprofile.PlayerGroupValue(n), -1, fmt.Sprintf(x.word("editor.param.playergroup"), r.Label), "", 0)
		}
	}
	held := map[uint32][]int{}
	for i, r := range d.Records {
		if r.Kind == ui.KindUnit && named(m.Units[r.Index]) {
			g := m.Units[r.Index].GroupID
			held[g] = append(held[g], i)
		}
	}
	for _, g := range order {
		name := fmt.Sprintf(x.word("editor.param.groupchoice"), g, groups[g])
		if shared[g] {
			name += x.word("editor.param.groupshared")
		}
		add(mapload.ScriptGroup, g, -1, name, "", groups[g])
		out[mapload.ScriptGroup][len(out[mapload.ScriptGroup])-1].Held = held[g]
	}
	for i, r := range d.Records {
		switch r.Kind {
		case ui.KindUnit:
			id := uint32(m.Units[r.Index].UnitID)
			if id > 0 && id < 10001 && counts[r.Kind][id] == 1 {
				choice := r.Name
				if r.Definition != "" {
					choice += "; " + r.Definition
				}
				add(mapload.ScriptUnit, id, i, r.Name, choice, 0)
			}
		case ui.KindStructure:
			id := uint32(m.Objects[r.Index].Field12)
			if id > 0 && counts[r.Kind][id] == 1 {
				add(mapload.ScriptStructure, id, i, r.Label, fmt.Sprintf(x.word("editor.param.structurechoice"), id, r.Label), 0)
			}
		case ui.KindPlayer:
			add(mapload.ScriptPlayer, uint32(r.Index+1), i, r.Label, fmt.Sprintf(x.word("editor.param.playerchoice"), r.Label), 0)
		}
	}
	for id := uint32(10001); id <= 11000; id++ {
		add(mapload.ScriptUnit, id, -1, heroes.Label(int64(id)-10000, int64(id)-10000), "", 0)
	}
	seen := map[uint32]bool{}
	for _, nodes := range [][]alm.ScriptNode{sc.Actions, sc.Conditions} {
		for _, n := range nodes {
			for p, tag := range n.Type {
				v := n.Value[p]
				if tag == mapload.ScriptUnit && v > 11000 && !seen[v] {
					seen[v] = true
					add(tag, v, -1, heroes.Label(int64(v)-10000, int64(v)-10000), "", 0)
				}
			}
		}
	}
	for _, item := range x.recordCatalog("item") {
		value := uint32(uint16(item.Value - 0xe18))
		name := strings.TrimPrefix(item.Label, fmt.Sprintf("%d: ", item.Value))
		add(mapload.ScriptItem, value, -1, name, fmt.Sprintf("%d: %s", value, name), 0)
	}
	for _, spell := range x.recordCatalog("spell") {
		value := uint32(spell.Value)
		if value < 1 || value > uint32(sim.BookIDs) {
			continue
		}
		add(ui.ScriptSpellParameter, value, -1, spell.Label, spell.Label, 0)
		if value != 26 {
			add(ui.ScriptEntrySpellParameter, value, -1, spell.Label, spell.Label, 0)
		}
		switch value {
		case 3, 7, 8, 12, 17, 19:
			add(ui.ScriptAreaSpellParameter, value, -1, spell.Label, spell.Label, 0)
		}
	}
	for _, p := range []struct {
		selector uint32
		word     string
	}{{selector: 6, word: "editor.param.property.health"}, {selector: 15, word: "editor.param.property.defence"}, {selector: 16, word: "editor.param.property.absorption"}} { // TRIG-PROPERTY-036
		add(ui.ScriptPropertyParameter, p.selector, -1, x.word(p.word), "", 0)
	}
	if x.mod != nil {
		for _, g := range x.modGlobalList(w) {
			add(ui.ScriptGlobalParameter, uint32(g.ID), -1, g.Name, "", 0)
		}
		out[ui.ScriptGlobalParameter] = append(out[ui.ScriptGlobalParameter], ui.InspectionScriptTarget{Record: -1, Name: x.word("editor.param.newglobal"), NewChoice: ui.NewGlobalChoice})
	}
	// The document operations offer the open mod's registers and entries.
	for _, r := range x.modRegisterList(w) {
		id := uint32(r.ID)
		add(ui.ScriptRegisterParameter, id, -1, r.Name, fmt.Sprintf("%d: %s", id, r.Name), 0)
		for _, e := range r.Entries {
			name, _, _ := strings.Cut(e.Text, "\n")
			if e.Picture != "" {
				name = e.Picture
			}
			if runes := []rune(name); len(runes) > 48 {
				name = string(runes[:48]) + "..."
			}
			add(ui.ScriptEntryParameter, uint32(e.ID), -1, name, fmt.Sprintf("%d: %s", e.ID, name), 0)
			out[ui.ScriptEntryParameter][len(out[ui.ScriptEntryParameter])-1].Of = id
		}
	}
	// The change-doll action offers the mod's dolls, then the unit's own doll.
	for _, r := range x.modDollList(w) {
		add(ui.ScriptDollParameter, uint32(mod.DollValue(r.Figure, r.Face)), -1, dollName(r), "", 0)
	}
	add(ui.ScriptDollParameter, 0, -1, x.word("editor.param.dollreset"), "", 0)
	for i, n := range slices.Sorted(maps.Keys(d.Script.Cells)) {
		name, choice := d.Script.Labels[n], ""
		if cell := d.Script.Cells[n]; name == "" && !sc.Extended && uint64(cell) < uint64(len(sc.Conditions)) {
			name = presetVariableLabel(sc.Conditions[cell])
		}
		if name == "" {
			name = fmt.Sprintf(x.word("editor.scripts.variable"), n)
		} else {
			choice = fmt.Sprintf("%d: %s", n, name)
		}
		add(ui.ScriptVariableParameter, n, -2-i, name, choice, 0)
	}
	// The number a new variable has unless the mapmaker types another.
	number, _ := vars.fresh(nil)
	out[ui.ScriptVariableParameter] = append(out[ui.ScriptVariableParameter], ui.InspectionScriptTarget{Value: number, Record: -1,
		Name: x.word("editor.param.newvariable"), NewChoice: ui.NewVariableChoice})
	x.messageTargets(out, w, row.messages)
	return out
}

// presetVariableLabel is the name a map author gave the variable whose
// register is a constant preset node: the node's label, or "" when the node is
// no preset, has no label, or still holds the name the editor writes into a
// new node.
func presetVariableLabel(n alm.ScriptNode) string {
	if n.Opcode != 0x10002 || n.Label == mapload.ScriptOperationName(true, n.Opcode) ||
		n.Label == mapload.ScriptOperationNameIn(scriptprofile.OpsSecond, true, n.Opcode) {
		return ""
	}
	return n.Label
}

func scriptParameterChoices(s *mapInspectionEdits, a fieldChoiceAsk) []ui.InspectionChoice {
	k, _ := editKind(a.kind)
	if k != mapedit.KindAction && k != mapedit.KindCondition {
		return nil
	}
	slot, err := strconv.Atoi(strings.TrimPrefix(a.key, "value"))
	if err != nil || slot < 0 || slot >= 10 {
		return nil
	}
	n := scriptNodes(*a.script, k)[a.index]
	var out []ui.InspectionChoice
	kind := scriptKindIn(s.model.Profile(), k == mapedit.KindCondition, n.Opcode, n.Type, slot)
	current, found := int64(int32(n.Value[slot])), false
	order := s.model != nil && scriptGroupOrderSlot(s.model.Profile(), k == mapedit.KindCondition, n.Opcode, n.Type, slot)
	for _, target := range s.scriptTargets[kind] {
		if order && !s.model.Profile().OrderGroup(target.Value) {
			continue
		}
		out = append(out, encodedChoice(target.ChoiceValue(), target.ChoiceText()))
		found = found || target.ChoiceValue() == current
	}
	if kind == ui.ScriptMessageParameter && !found {
		out = append(out, s.inspector.textChoice(current, strconv.FormatInt(current, 10)))
	}
	return out
}
