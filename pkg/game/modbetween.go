package game

import (
	"againrom/pkg/mapload"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

// partyBetween is the party as each script of on_between_missions finds it: a
// change by the script before may have replaced the list.
type partyBetween struct {
	*memberUnits
	screen *townScreen
}

func (u partyBetween) Open() rules.UnitSource { return u.screen.memberUnits().Open() }

// tellBetween tells the scripts of a won mission before the next map or town
// opens, once for a win. next is the mission that opens now, 0 for none. After
// the last mission of the campaign nothing follows and nothing is told.
func (f *FrontEnd) tellBetween(in winInput, s *winState, next int) {
	if !in.played || s.told || f.Table == nil || f.Town == nil || in.before == nil {
		return
	}
	r := mapload.TableRules(f.Table)
	d := r.Decision(rules.BetweenMissions)
	if d.Decide == nil {
		return
	}
	if f.CampaignSession.heroCampaign(f.Campaign.Value()).TerminalMission(in.n, f.Town.campaignStage()) {
		return
	}
	shown, ok := f.TownScreen().(*townScreen)
	if !ok || shown.ModAct() == nil {
		return
	}
	s.told = true
	screen := *shown
	screen.won = in.before
	units := screen.memberUnits()
	e := rules.Event{Tick: in.before.Tick(), Mission: int32(in.n), Next: int32(next), NoHero: true, NoEnemy: true,
		Units: partyBetween{units, &screen}, Party: []rules.Unit{}}
	for _, id := range units.Party() {
		if u, ok := units.Unit(id); ok {
			e.Party = append(e.Party, u)
		}
	}
	if len(e.Party) != 0 {
		e.Hero, e.NoHero = e.Party[0], false
	}
	act := betweenAct{townAct{screen: &screen}}
	e.Act, e.Store, e.Chance = act, act, act.Chance
	fields := r.LiveFields()
	e.Read = func(field int32) int32 {
		var id uint32
		if fields[field].Hero {
			id = e.Hero.ID
		}
		if n, ok := act.Live(id, field); ok {
			return n
		}
		return fields[field].Default
	}
	d.Decide(e, false)
}

// GiveExperience divides what the party gets among its living heroes, the
// remainder to the first ones.
func (a betweenAct) GiveExperience(to rules.Target, amount int64, slot int32) ([]rules.Gain, error) {
	if !to.Party {
		return a.townAct.GiveExperience(to, amount, slot)
	}
	units := a.screen.memberUnits()
	var living []uint32
	for _, id := range units.Party() {
		if u, ok := units.Unit(id); ok && sim.LifeStanding.Holds(int64(u.HP), 0, false) {
			living = append(living, id)
		}
	}
	var gains []rules.Gain
	for i, id := range living {
		share := amount / int64(len(living))
		if int64(i) < amount%int64(len(living)) {
			share++
		}
		paid, err := a.townAct.GiveExperience(rules.Target{Recipient: rules.Recipient{ID: id}, Member: units.Member(id)}, share, slot)
		if err != nil {
			return gains, err
		}
		gains = append(gains, paid...)
	}
	return gains, nil
}

func (a betweenAct) hires() (*hireProfile, hireState) {
	t := a.screen.sess.Town
	return t.hires(), (*campaignService)(nil).hires(t, a.screen.in.Table)
}

func (a betweenAct) Hires() []rules.Hire {
	p, s := a.hires()
	return p.told(s)
}

func (a betweenAct) SetHire(id int32, open *bool, level int32) (ok, known bool) {
	p, s := a.hires()
	if level != 0 && !p.takesLevel(s, int(id), int(level)) {
		return false, false
	}
	if open != nil && !p.setOpen(s, int(id), *open) {
		return false, true
	}
	return level == 0 || p.setLevel(s, int(id), int(level)), true
}

func (a betweenAct) ModifyHire(id int32, amount int64) (int32, bool) {
	p, s := a.hires()
	n, ok := p.modify(s, int(id), amount)
	return int32(n), ok
}

func (a betweenAct) RemoveHire(id int32) bool {
	p, s := a.hires()
	return p.remove(s, int(id))
}
