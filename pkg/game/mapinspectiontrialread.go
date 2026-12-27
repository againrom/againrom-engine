package game

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// trialChangesShown bounds one list of a trial's changes.
const trialChangesShown = 100

// noTrialUnit marks a value that is no unit's.
const noTrialUnit = -1

// trialMark names one value of a World: what it is, whose unit's or
// noTrialUnit, its number and its cell.
type trialMark struct {
	what string
	unit int64
	id   int64
	cell [2]int32
}

// trialState is a World's values a trial compares, in a fixed order. Every
// value is comparable.
type trialState struct {
	order []trialMark
	held  map[trialMark]any
}

func (s *trialState) set(m trialMark, v any) {
	if _, twice := s.held[m]; !twice {
		s.order = append(s.order, m)
	}
	s.held[m] = v
}

func (s *trialState) world(what string, id int64, v any) {
	s.set(trialMark{what: what, unit: noTrialUnit, id: id}, v)
}

// trialOrder is what a unit is ordered to do; a zero field is not set.
type trialOrder struct {
	do    string
	state uint8
	to    [2]int32
	unit  sim.EntityID
	span  uint8 // how far behind unit a follower stays
}

func orderOf(e sim.Entity) trialOrder {
	o := trialOrder{do: "stand", state: e.ActorState}
	switch {
	case e.HasAttackTarget:
		o.do, o.unit = "attack", e.AttackTarget
	case e.HasEscortTarget:
		o.do, o.unit, o.span = "follow", e.EscortTarget, e.EscortRange
	case e.HasTarget:
		o.do, o.to = "move", [2]int32{e.TargetX, e.TargetY}
	}
	return o
}

func lifeWord(e sim.Entity) string {
	switch {
	case e.Alive():
		return "alive"
	case e.Dying():
		return "dying"
	}
	return "dead"
}

// readTrialState names the values of w's one reading (sim.ObserveScriptWorld):
// every unit through the reader of the unit sheet (valuesOf) with its place,
// side, order, items, worn places and effects, and what the script writes beside units. A
// register a check of an original program computes is left out: the checks
// write it, not the actions.
func readTrialState(w *sim.World) trialState {
	state := sim.ObserveScriptWorld(w)
	s := trialState{held: map[trialMark]any{}}
	for _, id := range state.EntityOrder {
		e := state.Entities[id]
		put := func(what string, id int64, v any) {
			s.set(trialMark{what: what, unit: int64(e.ID), id: id}, v)
		}
		put("life", 0, lifeWord(e))
		put("on_map", 0, !e.OffMap)
		put("cell", 0, [2]int32{e.X, e.Y})
		put("side", 0, e.Owner)
		put("group", 0, e.Group)
		put("order", 0, orderOf(e))
		put("undying", 0, e.Undying)
		put("doll", 0, state.MissionDolls[e.ID])
		values := reflect.ValueOf(valuesOf(e))
		for i := range values.NumField() {
			v := values.Field(i).Interface()
			if !values.Field(i).Comparable() || values.Field(i).Kind() == reflect.Slice || values.Field(i).Kind() == reflect.Array {
				v = strings.Trim(fmt.Sprint(v), "[]")
			}
			put(values.Type().Field(i).Name, 0, v)
		}
		for _, code := range state.CarriedOrder[e.ID] {
			put("item", int64(code), state.Carried[e.ID][code])
		}
		worn, _ := w.Equipped(e.ID)
		for slot, code := range sim.Worn(&worn) {
			if code != 0 {
				put("worn", int64(slot+1), data.ItemCode(code))
			}
		}
		for _, p := range w.Positions(e.ID) {
			put("worn", int64(p.Slot), data.ItemCode(p.Item.Code))
		}
	}
	for _, f := range state.Attached {
		s.set(trialMark{what: "spell_effect", unit: int64(f.Target), id: int64(f.Spell)}, f.Remaining)
	}
	s.readScript(w.Script(), state)
	ids := make([]uint32, 0, len(state.Groups))
	for g := range state.Groups {
		ids = append(ids, g)
	}
	slices.Sort(ids)
	for _, id := range ids {
		for _, g := range state.Groups[id] {
			s.set(trialMark{what: "group_order", unit: noTrialUnit, id: int64(id), cell: [2]int32{int32(g.Owner)}}, g)
		}
	}
	for _, b := range state.Structures {
		s.world("structure_side", int64(b.ID), b.Owner)
		s.world("structure_value", int64(b.ID), b.Field42)
	}
	for _, b := range state.Sacks {
		s.set(trialMark{what: "sack", unit: noTrialUnit, cell: [2]int32{b.X, b.Y}}, fmt.Sprintf("%d gold, %d items", b.Gold, len(b.Items)))
	}
	for _, f := range state.Cell {
		s.set(trialMark{what: "cell_effect", unit: noTrialUnit, id: int64(f.Spell), cell: [2]int32{f.X, f.Y}}, f.Remaining)
	}
	for _, c := range state.Tails {
		s.set(trialMark{what: "cell_event", unit: noTrialUnit, cell: [2]int32{c.X, c.Y}}, fmt.Sprintf("%x", c.Bytes))
	}
	return s
}

// readScript reads what the script holds beside units and places.
func (s *trialState) readScript(program *sim.Script, state sim.ScriptWorldState) {
	if program.Extended() {
		for r := range program.Variables() {
			s.world("register", int64(r), state.Register(r))
		}
	} else {
		for r := range int32(len(state.Registers)) {
			// A constant's register is preset once, so an action's write stays.
			if c, _, owned := program.RegisterOwner(r); !owned || c.Op == sim.ScriptCheckConstant {
				s.world("register", int64(r), state.Register(r))
			}
		}
	}
	for _, g := range state.Globals {
		s.world("global", int64(g.ID), g.Value)
	}
	if state.ScenarioHeld {
		for n, v := range state.Scenario {
			if n < sim.ObjectiveSlotBase || n >= sim.ObjectiveSlotBase+sim.ObjectiveSlots {
				s.world("campaign_variable", int64(n), v)
			}
		}
	}
	s.world("win_count", 0, state.Won)
	s.world("loss_count", 0, state.Lost)
	for n := range sim.ObjectiveSlots {
		s.world("objective", int64(n), state.Objectives[n])
	}
	for _, d := range state.Documents {
		s.world("document", int64(d.ID), fmt.Sprintf("held %v, read %v, opened %d", d.Held, d.Read, d.Opened))
	}
	relations := state.Relations
	width := relations.Width()
	for from := range width {
		s.world("money", int64(from), state.Purse(from))
		s.world("formation", int64(from), state.Formation(from))
		for to := range width {
			s.set(trialMark{what: "relation", unit: noTrialUnit, cell: [2]int32{int32(from), int32(to)}}, state.Relation(from, to))
		}
	}
	for i, c := range state.Casts {
		s.world("cast", int64(i), c)
	}
}

// changes lists what differs from before to after. A unit that appeared or
// went is one change, its life.
func (t *triggerTrial) changes(before, after trialState) ui.TrialChanges {
	out := ui.TrialChanges{List: []ui.TrialChange{}}
	add := func(m trialMark, from, to any) {
		if m.unit != noTrialUnit && m.what != "life" {
			life := trialMark{what: "life", unit: m.unit}
			if before.held[life] == nil || after.held[life] == nil {
				return
			}
		}
		out.Total++
		if len(out.List) < trialChangesShown {
			out.List = append(out.List, t.change(m, from, to))
		}
	}
	for _, m := range after.order {
		if from, to := before.held[m], after.held[m]; from != to {
			add(m, from, to)
		}
	}
	for _, m := range before.order {
		if _, still := after.held[m]; !still {
			add(m, before.held[m], nil)
		}
	}
	return out
}

func (t *triggerTrial) change(m trialMark, from, to any) ui.TrialChange {
	c := ui.TrialChange{What: m.what, From: t.shown(from), To: t.shown(to)}
	if m.unit != noTrialUnit {
		c.Unit = t.unit(sim.EntityID(m.unit))
	}
	switch m.what {
	case "register":
		// A cell no variable has keeps its own number unless a variable has it.
		number := int64(t.vars.number(uint32(m.id)))
		if c.ID = &number; !t.vars.holds(uint32(m.id)) && t.vars.has(uint32(m.id)) {
			c.What = "cell"
		}
	case "global", "campaign_variable", "structure_side", "structure_value", "money", "formation", "objective", "document":
		c.ID = &m.id
	case "item":
		c.ID, c.Name = &m.id, t.s.inspector.fontUTF8(itemName(data.ItemCode(m.id), t.s.inspector.table))
	case "spell_effect", "worn":
		c.ID = &m.id
	case "relation":
		c.Cell = nil
		c.Name = fmt.Sprintf("%d -> %d", m.cell[0], m.cell[1])
	case "group_order":
		c.ID = &m.id
	case "cell_effect":
		c.ID, c.Cell = &m.id, m.cell[:]
	case "sack", "cell_event":
		c.Cell = m.cell[:]
	}
	return c
}

// unit names entity id: the record or the member the start placed as it, else
// a unit the map does not hold.
func (t *triggerTrial) unit(id sim.EntityID) *ui.TrialUnit {
	if u, ok := t.units[id]; ok {
		return &u
	}
	return &ui.TrialUnit{Index: -1, Label: fmt.Sprintf("%d", id)}
}

// shown is a value of a trialState as the answer gives it.
func (t *triggerTrial) shown(v any) any {
	switch v := v.(type) {
	case data.ItemCode:
		return t.s.inspector.fontUTF8(itemName(v, t.s.inspector.table))
	case trialOrder:
		o := &ui.TrialOrder{Do: v.do, State: v.state, Range: v.span}
		switch v.do {
		case "move":
			o.To = v.to[:]
		case "attack", "follow":
			o.Unit = t.unit(v.unit)
		}
		return o
	case sim.ScriptGroupState:
		return &ui.TrialGroupOrder{Side: v.Owner, Command: v.Order, Cell: []int32{v.CommandedX, v.CommandedY}}
	case sim.ScriptCast:
		c := &ui.TrialCast{Spell: v.Spell, Power: v.Power, From: []int32{v.FromX, v.FromY}}
		if v.AtUnit {
			c.Unit = t.unit(v.Target)
		} else {
			c.To = []int32{v.ToX, v.ToY}
		}
		return c
	}
	return v
}

// pair is authored pair k as the game compiled it; false for an unused one.
func (t *triggerTrial) pair(k int) (sim.ScriptPair, bool) {
	if t.script.Extended {
		return t.built.Conditions[k], true
	}
	return t.built.Pairs[k], t.built.Pairs[k].Used
}

func (t *triggerTrial) readConditions(w *sim.World) {
	t.out.Conditions = t.out.Conditions[:0]
	for k := range t.row.Pairs() {
		p, used := t.pair(k)
		if !used {
			continue
		}
		left, right, cmp := t.row.Pair(k)
		row := ui.TrialPair{Group: t.row.GroupOf(k), Left: ui.TrialSide{Condition: left}, Right: ui.TrialSide{Condition: right}, Compare: "?"}
		if cmp < uint32(len(mapload.ScriptComparisons)) {
			row.Compare = mapload.ScriptComparisons[cmp]
		}
		row.Left.Value, row.Right.Value, row.Holds = sim.ObserveScriptPair(w, p)
		t.out.Conditions = append(t.out.Conditions, row)
	}
}

// silence is why a check measured nothing, in words; empty for a check that
// has nothing to measure, as a constant.
func (t *triggerTrial) silence(s sim.ScriptSilence) string {
	switch s {
	case sim.ScriptSilenceUnsupported:
		return t.word("editor.trial.why.unrun")
	case sim.ScriptSilenceNoUnit, sim.ScriptSilenceLateReference:
		return t.word("editor.trial.why.nounit")
	case sim.ScriptSilenceNoGroup:
		return t.word("editor.trial.why.nogroup")
	case sim.ScriptSilenceNoPlayer:
		return t.word("editor.trial.why.noplayer")
	case sim.ScriptSilenceNoStructure:
		return t.word("editor.trial.why.nostructure")
	case sim.ScriptSilenceVIPNoValue, sim.ScriptSilenceDeadCheck, sim.ScriptSilenceHealthGate:
		return t.word("editor.trial.why.novalue")
	}
	return ""
}

// silences gives each side whose check measured nothing its reason.
func (t *triggerTrial) silences(tr *sim.ScriptTrace) {
	row := 0
	for k := range t.row.Pairs() {
		p, used := t.pair(k)
		if !used {
			continue
		}
		pair := &t.out.Conditions[row]
		row++
		for _, s := range []struct {
			side     *ui.TrialSide
			register int32
		}{{&pair.Left, p.Left}, {&pair.Right, p.Right}} {
			if slices.Contains(t.ms.OmittedChecks, s.side.Condition) {
				s.side.Why = t.word("editor.trial.why.omittedcheck")
				continue
			}
			i := slices.IndexFunc(tr.Checks, func(c sim.ScriptCheckRun) bool { return c.Register == s.register })
			if i >= 0 && tr.Checks[i].HasSilence {
				s.side.Why = t.silence(tr.Checks[i].Silence)
			}
		}
	}
}

func (t *triggerTrial) word(id string) string { return t.s.inspector.word(id) }

// readAction adds authored action k, which has just run on w and changed did.
func (t *triggerTrial) readAction(w *sim.World, k int, did ui.TrialChanges, dropped bool) {
	in := t.ms.World.Script().Instants()[t.instant(k)]
	a := ui.TrialAction{Action: t.row.Acts[k], Did: did}
	if in.Op == sim.ScriptInstantMessage {
		a.Message, a.Why = t.message(in.Args[0])
		if dropped && a.Message != nil {
			a.Why = t.word("editor.trial.why.pagedropped")
		}
	} else if did.Total == 0 {
		a.Why = t.refusal(w, a.Action, in)
	}
	a.Nothing = did.Total == 0 && a.Message == nil
	t.out.Actions = append(t.out.Actions, a)
}

// instant is the compiled action of authored action k's slot.
func (t *triggerTrial) instant(k int) int32 { return t.compiled(t.built, t.slots[k]) }

// message is what raising event shows, or why it shows nothing.
func (t *triggerTrial) message(event int32) (*ui.TrialMessage, string) {
	if i, ok := mapload.InteractiveIndex(event); ok && i < len(t.ms.Dialogues) {
		return &ui.TrialMessage{Dialogue: t.ms.Dialogues[i]}, ""
	}
	if slices.Contains(t.s.row().messages.reserved, uint32(event)) {
		return &ui.TrialMessage{Page: event}, t.word("editor.trial.why.notice")
	}
	text, ok := t.s.messagePage(uint32(event))
	if !ok && tableFiles(t.s.inspector.table).missingEventDialogue {
		return &ui.TrialMessage{Page: event, Text: dialogueDefaultText}, fmt.Sprintf(t.word("editor.trial.why.defaultpage"), event)
	}
	if !ok {
		return nil, fmt.Sprintf(t.word("editor.trial.why.nopage"), event)
	}
	return &ui.TrialMessage{Page: event, Text: text}, ""
}

// action is the authored action id, false when the map holds none.
func (t *triggerTrial) action(id uint32) (alm.ScriptNode, bool) {
	i := slices.IndexFunc(t.script.Actions, func(n alm.ScriptNode) bool { return n.ID == id })
	if i < 0 {
		return alm.ScriptNode{}, false
	}
	return t.script.Actions[i], true
}

// refusal is why action id, compiled as in, changed nothing on w.
func (t *triggerTrial) refusal(w *sim.World, id uint32, in sim.ScriptInstant) string {
	n, _ := t.action(id)
	units, groups, players, structures := mapload.NodeReferences(n)
	for i, unit := range []struct {
		id  sim.EntityID
		has bool
	}{{in.Unit, in.HasUnit}, {in.Unit2, in.HasUnit2}} {
		if units <= i {
			break
		}
		if !unit.has {
			return t.word("editor.trial.why.nounit")
		}
		switch e, ok := w.Entity(unit.id); {
		case !ok:
			return t.word("editor.trial.why.gone")
		case !e.Alive():
			return t.word("editor.trial.why.deadunit")
		case e.OffMap && in.Op == sim.ScriptInstantReturnToMap:
			return t.word("editor.trial.why.noroom")
		case e.OffMap:
			return t.word("editor.trial.why.offmap")
		}
	}
	switch {
	case groups > 0 && !in.HasGroup:
		return t.word("editor.trial.why.nogroup")
	case groups > 0 && !slices.ContainsFunc(w.Entities(), func(e sim.Entity) bool { return e.Group == in.Group && e.Alive() }):
		return t.word("editor.trial.why.emptygroup")
	case players > 0 && !in.HasPlayer:
		return t.word("editor.trial.why.noplayer")
	case structures > 0 && !in.HasStructure:
		return t.word("editor.trial.why.nostructure")
	}
	switch in.Op {
	case sim.ScriptInstantCellEffectAge:
		return t.word("editor.trial.why.noeffect")
	case sim.ScriptInstantTakeItem:
		return t.word("editor.trial.why.noitem")
	case sim.ScriptInstantReturnToMap, sim.ScriptInstantGroupOnMap:
		if in.HasGroup && slices.ContainsFunc(w.Entities(), func(e sim.Entity) bool { return e.Group == in.Group && e.Alive() && e.OffMap }) {
			return t.word("editor.trial.why.noroom")
		}
		return t.word("editor.trial.why.onmap")
	}
	return t.word("editor.trial.why.nothing")
}

// settle closes the pass tr on which the trigger was evaluated: whether it
// fired, why not, and the actions the game never built.
func (t *triggerTrial) settle(tr *sim.ScriptTrace) {
	t.out.Tick = tr.Tick
	t.silences(tr)
	i := slices.IndexFunc(tr.Triggers, func(r sim.ScriptTriggerRun) bool { return r.Trigger == t.at })
	if i < 0 {
		return
	}
	switch tr.Triggers[i].Decision {
	case sim.ScriptTriggerFired, sim.ScriptTriggerHeld:
		t.fired, t.out.Fires, t.out.Why = true, true, ""
	case sim.ScriptTriggerInert:
		t.out.Why = t.word("editor.trial.why.inert")
		return
	default:
		t.out.Why = t.word("editor.trial.why.failed")
		return
	}
	outcomes := map[int32]sim.ScriptInstantOutcome{}
	for _, f := range tr.Firings {
		if f.Trigger == t.at {
			for _, r := range f.Instants {
				outcomes[r.Slot] = r.Outcome
			}
		}
	}
	ran, out := t.out.Actions, []ui.TrialAction{}
	for k, id := range t.row.Acts {
		if id == 0 {
			continue
		}
		if t.slots[k] == sim.ScriptNone {
			out = append(out, ui.TrialAction{Action: id, Did: ui.TrialChanges{List: []ui.TrialChange{}}, Nothing: true, Why: t.unbuilt(id)})
			continue
		}
		a := ran[0]
		ran = ran[1:]
		if other := t.standIn(k); other != 0 {
			a.Why = fmt.Sprintf(t.word("editor.trial.why.instead"), other)
		} else if a.Nothing && a.Message == nil && outcomes[t.slots[k]] == sim.ScriptInstantUnsupported {
			a.Why = t.word("editor.trial.why.unrun")
		} else if a.Nothing && outcomes[t.slots[k]] == sim.ScriptInstantStateChanged {
			a.Nothing, a.Why = false, t.word("editor.trial.why.other")
		}
		out = append(out, a)
	}
	t.out.Actions = out
}

// unbuilt is why the game built nothing of action id.
func (t *triggerTrial) unbuilt(id uint32) string {
	n, ok := t.action(id)
	switch {
	case !ok:
		return t.word("editor.trial.why.norecord")
	case !mapload.RuntimeAction(n):
		return t.word("editor.trial.why.build")
	}
	return t.word("editor.trial.why.omitted")
}

// standIn is the action an original program runs in the slot of authored
// action k when it left that action out: its first built one. 0 for an
// action that runs itself.
func (t *triggerTrial) standIn(k int) uint32 {
	id := t.row.Acts[k]
	if n, ok := t.action(id); t.script.Extended || ok && mapload.RuntimeAction(n) && !slices.Contains(t.ms.OmittedActions, id) {
		return 0
	}
	for _, n := range t.script.Actions {
		if mapload.RuntimeAction(n) && !slices.Contains(t.ms.OmittedActions, n.ID) {
			return n.ID
		}
	}
	return 0
}
