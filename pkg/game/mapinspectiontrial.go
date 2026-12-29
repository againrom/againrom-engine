package game

import (
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/herokind"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// trialPassTicks bounds the wait for a script pass: a pass runs once in
// sixteen ticks.
const trialPassTicks = 32

// trialInstall is the install a trial's mission starts over: the game's own,
// with no body art loaded.
type trialInstall struct{ installMission }

func (trialInstall) loadPartyBodies(*Mission, *terrain.UnitSet) {}

// trialMission is the mission test play starts map b as, with nothing
// written: the open map's own, else the hero alone on the install's test
// mission.
func (s *mapInspectionEdits) trialMission(b []byte) (mod.Mission, error) {
	var party []mod.GuestMember
	if guestKind(s.row().testMission) && !s.TestPlayDeclaresParty() {
		party = []mod.GuestMember{{Hero: true}}
	}
	if s.workspace == nil || s.workspace.Project == nil {
		return s.testPlayAlone(b, party, herokind.MaleFighter)
	}
	c, err := s.newTestPlayCopy(b, party, herokind.MaleFighter)
	if err != nil {
		return mod.Mission{}, err
	}
	m, _, err := c.settled()
	return m, err
}

// trialStart starts mission m on map b in memory through the game's own
// mission start and answers it with the placed units of the map as authored.
func (s *mapInspectionEdits) trialStart(m mod.Mission, b []byte) (*Mission, []alm.Unit, error) {
	x := s.inspector
	am, err := tableFiles(x.table).openMap(b)
	if err != nil {
		return nil, nil, err
	}
	units := slices.Clone(am.Units)
	table := *x.table
	// Test play's loader names its copy as the mission's mod. Here the open
	// mod itself plays: its globals and document registers are seated by it.
	if x.mod != nil {
		m.Mod = x.mod.id
	}
	rows := slices.DeleteFunc(slices.Clone(table.Mods.Missions.Missions), func(o mod.Mission) bool { return o.Number == m.Number })
	table.Mods.Missions.Missions = append(rows, m)
	if declared, ok := x.declaredGlobals(m.Mod, s.workspace, false); ok {
		table.Mods.Globals = declared
	}
	camp, err := x.installCampaign()
	if err != nil {
		return nil, nil, err
	}
	town, in := NewTown(camp), x.townInstall()
	kind := herokind.MaleFighter
	for _, k := range []herokind.Kind{herokind.MaleFighter, herokind.MaleMage, herokind.FemaleFighter, herokind.FemaleMage} {
		if m.Heroes().Holds(k) {
			kind = k
			break
		}
	}
	shapes, materials, weapons := missionTableWeapons(x.table)
	weapon, _ := resolveWeaponForSlot(false, false, shapes, materials, weapons, PartySkillSlot())
	party := MissionPartyOf(kind, weapon, in.bodies, x.table)
	if m.GuestParty() || m.MainParty {
		waiting := party
		if party, err = in.guestParty(town, m, x.testPlayNumber(s.testPlayOfferWorkspace()), waiting, nil, true, x.textSelector()); err != nil {
			return nil, nil, err
		}
		g := &guestMission{mission: m, stash: []byte{}, start: party[0], rest: party[1:], direct: true}
		if g.leavesHeroOut() {
			g.hero = &guestHero{Mage: kind.Mage(), FigureDir: string(data.FigureDirFor(kind.Mage(), kind.Female()))}
		}
		town.guest, town.gold = g, m.Gold
	}
	session := &CampaignSession{Carried: party, Town: town}
	r := missionRequest{n: m.Number, party: party, town: town, fill: campaignEntry(noGuests{})}
	ms, _, err := startSeated(&r, &MapView{Map: am}, s.source, openDifficulty, missionPorts{
		install:  trialInstall{installMission{in: &InstallResources{Table: &table, Archives: x.archives}}},
		session:  session,
		campaign: campaignOf(x.archives.Game()),
		files:    tableFiles(x.table),
	})
	if err == nil {
		// Play says these words as its driver opens.
		setPartyWords(partyOpened, ms.World, ms.Party, ms.Start.IDs, false)
	}
	return ms, units, err
}

// triggerTrial is one trigger tried on a started map.
type triggerTrial struct {
	s      *mapInspectionEdits
	ms     *Mission
	script alm.Script
	row    alm.ScriptTrigger // the trigger as the map holds it
	built  sim.ScriptTrigger // as the game compiled it
	at     int32             // its place in the compiled program
	units  map[sim.EntityID]ui.TrialUnit
	vars   *variableNumbers

	out   ui.TriggerTrial
	fired bool
	state trialState // the World before the next action
	slots []int32    // the compiled action slot of each authored one, or ScriptNone

	triggers []sim.ScriptTrigger // the compiled program's
	lost     bool                // a message of the run lost the mission
	screen   bool                // a message of this step holds the screen
}

// TryTrigger runs trigger index of the open map in a World of its own, ticks
// ticks from the first script pass on. Actions are compared before and after
// each one ran; After compares the end of the run with a second run of the
// same start whose trigger has no action.
func (s *mapInspectionEdits) TryTrigger(index, ticks int, hold bool) (_ *ui.TriggerTrial, said error) {
	defer s.worded(&said)
	x := s.inspector
	if x.archives == nil || x.table == nil {
		return nil, wordErr("editor.err.tp.noinstall")
	}
	if err := s.prepareWorkspace(); err != nil {
		return nil, wordErr("editor.trial.err.start", err)
	}
	b, err := s.mapBytes(mapSaveBare)
	if err != nil {
		return nil, wordErr("editor.trial.err.start", err)
	}
	m, err := s.trialMission(b)
	if err != nil {
		return nil, wordErr("editor.trial.err.start", err)
	}
	ms, units, err := s.trialStart(m, b)
	if err != nil {
		return nil, wordErr("editor.trial.err.start", err)
	}
	if ms.RaiseErr != nil {
		return nil, wordErr("editor.trial.err.start", ms.RaiseErr)
	}
	t := &triggerTrial{s: s, ms: ms, vars: numbersOf(s.model, s.workspace), out: ui.TriggerTrial{Ticks: ticks, Held: hold, Outcome: "undecided"}}
	if t.script, err = ms.Map.Script(); err != nil {
		return nil, wordErr("editor.trial.err.start", err)
	}
	if index < 0 || index >= len(t.script.Triggers) {
		return nil, wordErr("editor.refusal.map_has_no_trigger", index)
	}
	t.row = t.script.Triggers[index]
	t.out.Conditions, t.out.Actions = []ui.TrialPair{}, []ui.TrialAction{}
	t.out.After.List = []ui.TrialChange{}
	program := ms.World.Script()
	triggers := program.Triggers()
	t.at = int32(slices.IndexFunc(triggers, func(c sim.ScriptTrigger) bool { return c.Latch == int32(index) }))
	if t.at < 0 {
		t.out.Why = t.word("editor.trial.why.unbound")
		if mapload.DropsTrigger(t.row, t.script.Extended) {
			t.out.Why = t.word("editor.trial.why.dropped")
		}
		return &t.out, nil
	}
	t.built, t.triggers = triggers[t.at], triggers
	t.nameUnits(units)
	t.placeSlots()
	if hold {
		held := &triggers[t.at]
		held.Pairs, held.Conditions, held.Inert = [len(held.Pairs)]sim.ScriptPair{}, nil, false
		if err := restoreTriggers(ms.World, triggers); err != nil {
			return nil, wordErr("editor.trial.err.start", err)
		}
	}
	ran := t.run(ticks)
	if !t.fired {
		return &t.out, nil
	}
	idle, _, err := s.trialStart(m, b)
	if err != nil {
		return nil, wordErr("editor.trial.err.start", err)
	}
	quiet := &triggers[t.at]
	quiet.Actions = nil
	for k := range quiet.Instants {
		quiet.Instants[k] = sim.ScriptNone
	}
	if err := restoreTriggers(idle.World, triggers); err != nil {
		return nil, wordErr("editor.trial.err.start", err)
	}
	bind := idle.ScriptEquipmentBinder(x.table, x.townInstall().bodies)
	for range ran {
		unbind := bind(idle.World)
		sim.Step(idle.World, nil)
		unbind()
	}
	t.out.After = t.changes(readTrialState(idle.World), readTrialState(ms.World))
	return &t.out, nil
}

// restoreTriggers gives w its own program with triggers in place of its own.
func restoreTriggers(w *sim.World, triggers []sim.ScriptTrigger) error {
	held := w.Script()
	program, err := held.Recompile(held.Checks(), held.Instants(), triggers)
	if err != nil {
		return err
	}
	return w.RestoreScriptProgram(program)
}

// Withdrawals keep record order. Compare placements at their start cells.
func (t *triggerTrial) nameUnits(units []alm.Unit) {
	t.units = map[sim.EntityID]ui.TrialUnit{}
	next := 0
	for i, k := range mapload.PlacementEntities(t.ms.Map) {
		for next < len(units) && mapload.SeatedPlacement(t.ms.Map, units[next]) != t.ms.Map.Units[i] {
			next++
		}
		if k >= 0 && next < len(units) {
			t.units[sim.EntityID(k)] = ui.TrialUnit{Index: next}
		}
		next++
	}
	for i, id := range t.ms.Start.IDs {
		t.units[id] = ui.TrialUnit{Index: -1, Label: t.s.inspector.fontUTF8(t.ms.Party[i].Name)}
	}
}

// placeSlots pairs the trigger's authored actions with the compiled ones: an
// original trigger keeps its slots, an extended one closes over the actions
// the game left out.
func (t *triggerTrial) placeSlots() {
	next := int32(0)
	for k, id := range t.row.Acts {
		slot := sim.ScriptNone
		if t.script.Extended {
			if _, built := t.ms.ActionOf[id]; built {
				slot, next = next, next+1
			}
		} else if k < len(t.built.Instants) && t.built.Instants[k] != sim.ScriptNone {
			slot = int32(k)
		}
		t.slots = append(t.slots, slot)
	}
}

// run steps the World to the end of the trial and answers how many ticks it
// took. The conditions are those of the pass the trigger fired on, else of
// the last pass.
func (t *triggerTrial) run(ticks int) int {
	x := t.s.inspector
	bind := t.ms.ScriptEquipmentBinder(x.table, x.townInstall().bodies)
	ran, counted := 0, 0
	for counted < ticks && ran < ticks+trialPassTicks {
		t.screen = false
		unbind := bind(t.ms.World)
		tr := sim.StepTracedAt(t.ms.World, nil, t.see)
		unbind()
		ran++
		if counted > 0 || tr.Pass {
			counted++
		}
		if tr.Pass && !t.fired {
			t.settle(&tr)
		}
	}
	outcome := t.ms.World.Outcome()
	if t.lost {
		outcome = sim.OutcomeLost
	}
	switch outcome {
	case sim.OutcomeUndecided:
		t.out.Outcome = "undecided"
	case sim.OutcomeWon:
		t.out.Outcome = "won"
	default:
		t.out.Outcome = "lost"
	}
	return ran
}

// see reads the World at each point of a script pass the trial's trigger
// reaches, until it has fired.
func (t *triggerTrial) see(w *sim.World, p sim.ScriptPoint) {
	dropped := p.Slot != sim.ScriptNone && t.deliver(w, p)
	if p.Trigger != t.at || t.fired {
		return
	}
	if p.Slot == sim.ScriptNone {
		t.readConditions(w)
		t.out.Actions = t.out.Actions[:0]
		t.state = readTrialState(w)
		return
	}
	k := slices.Index(t.slots, p.Slot)
	after := readTrialState(w)
	if k >= 0 {
		t.readAction(w, k, t.changes(t.state, after), dropped)
	}
	t.state = after
}

// deliver does with the message of the action at p, of any trigger, what the
// game's delivery row does: a lost-mission number loses, and a row that keeps
// no message waiting drops a page behind another one. It reports a drop.
func (t *triggerTrial) deliver(w *sim.World, p sim.ScriptPoint) bool {
	i := t.compiled(t.triggers[p.Trigger], p.Slot)
	if i == sim.ScriptNone {
		return false
	}
	in := w.Script().Instants()[i]
	if in.Op != sim.ScriptInstantMessage {
		return false
	}
	policy := tableFiles(t.s.inspector.table).messagePolicy
	switch policy.effect(in.Args[0]) {
	case messageLoss:
		t.lost = true
	case messageDialogue:
		dropped := t.screen && !policy.retain
		t.screen = true
		return dropped
	}
	return false
}

// compiled is the instant in the action slot of a compiled trigger.
func (t *triggerTrial) compiled(c sim.ScriptTrigger, slot int32) int32 {
	if t.script.Extended {
		return c.Actions[slot]
	}
	return c.Instants[slot]
}
