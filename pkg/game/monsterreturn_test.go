package game

import (
	"encoding/binary"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/base"
	"againrom/pkg/formats/alm"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

const monsterReturnTicks = 60 * 16

func monsterCases() []sessionCase {
	cases := sessionEndCases()
	cases[0].front = func(t *testing.T) *FrontEnd {
		f := firstDeathRollFront(t)
		profile, _ := base.Find(base.ROM1EN)
		f.Archives.Base = base.Match{Profile: profile}
		f.Font = resolved(missionFont(), nil)
		return f
	}
	cases[0].mapB = func(t *testing.T) []byte {
		units := []synth.ALMUnit{
			{X: 12<<8 | 0x80, Y: 16<<8 | 0x80, ClassID: 0x50, ClassSubID: 1, UnitID: 31, Owner: 2},
			{X: 15<<8 | 0x80, Y: 16<<8 | 0x80, ClassID: 0x42, ClassSubID: 1, UnitID: 32, Owner: 2},
		}
		b := synth.ALM(synth.ALMOptions{Width: 128, Height: 128, Name: "Arena", Units: units})
		binary.LittleEndian.PutUint32(b[alm.FileHeaderSize+alm.RecordHeaderSize+alm.MetaWord70:], 2)
		return b
	}
	cases[1].front = func(t *testing.T) *FrontEnd {
		f := secondMissionFrontOf(t, secondGuardMission())
		f.Font = resolved(missionFont(), nil)
		return f
	}
	cases[1].mapB = func(t *testing.T) []byte {
		c := secondGuardMission()
		c.gate, c.level = 2, 1
		return secondMissionMapOf(128, 128, c)
	}
	return cases
}

type monster struct {
	id   sim.EntityID
	x, y int32
}

func monsterSession(t *testing.T, c sessionCase) (*FrontEnd, []monster) {
	t.Helper()
	f, app, _ := sessionApp(t, c)
	sessionKey(t, app, "enter", "enter", "enter", "enter", "enter")
	if app.Screen() != ui.ScreenMap || f.live == nil || f.live.mission.fall != fallReturns {
		t.Fatalf("no session map entered: %s", app.HeadlessMessage())
	}
	var out []monster
	for _, e := range f.live.world.Entities() {
		if e.Owner != sim.SelfSlot && e.Alive() {
			out = append(out, monster{e.ID, e.X, e.Y})
		}
	}
	if len(out) < 2 {
		t.Fatalf("the map holds %d monsters, want at least 2", len(out))
	}
	return f, out
}

func monstersDown(t *testing.T, f *FrontEnd, ms []monster) {
	t.Helper()
	for _, m := range ms {
		e, _ := f.live.world.Entity(m.id)
		if err := f.live.world.HeadlessDamage(m.id, e.HP+20); err != nil {
			t.Fatal(err)
		}
	}
}

// monstersStruck fells by blows: a script write never falls an idle group's unit.
func monstersStruck(t *testing.T, f *FrontEnd, ms []monster) {
	t.Helper()
	var hero sim.EntityID
	found := false
	for _, e := range f.live.world.Entities() {
		if e.Owner == sim.SelfSlot && e.Alive() {
			hero, found = e.ID, true
			break
		}
	}
	if !found {
		t.Fatal("no party member to strike with")
	}
	h, _ := f.live.world.Entity(hero)
	blow := sim.CombatBlock{DamageBase: 200, ToHit: h.ToHit, Defence: h.Defence, AttackCharge: h.AttackCharge,
		AttackRelax: h.AttackRelax, AlwaysHits: true, Reach: h.Reach, XPSlot: h.XPSlot,
		Protection: h.Protection, Resistance: h.Resistance}
	if !f.live.world.SetCombat(hero, blow) {
		t.Fatal("the party member takes no damage block")
	}
	for _, m := range ms {
		if err := f.live.world.HeadlessPlace(hero, m.x+1, m.y); err != nil {
			t.Fatal(err)
		}
		f.live.pending = append(f.live.pending, sim.Attack(hero, m.id))
		for n := 0; n < 6000; n++ {
			if e, ok := f.live.world.Entity(m.id); ok && !e.Alive() {
				break
			}
			f.live.tick()
		}
		if e, ok := f.live.world.Entity(m.id); ok && e.Alive() {
			t.Fatalf("monster %d still stands after the strike", m.id)
		}
	}
}

func monstersStanding(f *FrontEnd, ms []monster) int {
	n := 0
	for _, m := range ms {
		if e, ok := f.live.world.Entity(m.id); ok && e.Alive() {
			n++
		}
	}
	return n
}

// monstersLiving counts the computer-owned units standing, whatever their ids.
func monstersLiving(f *FrontEnd) []sim.Entity {
	var out []sim.Entity
	for _, e := range f.live.world.Entities() {
		if e.Owner != sim.SelfSlot && e.Alive() {
			out = append(out, e)
		}
	}
	return out
}

// The second game returns each member under its own id on its own cell; the
// first game builds new units around the group's mean cell at its larger
// extent (MISSION-112, MISSION-113), so its members are matched by the area.
func TestSessionMonsterGroupReturnsAfterTheDelay(t *testing.T) {
	for k, c := range monsterCases() {
		t.Run(c.name, func(t *testing.T) {
			first := k == 0
			f, ms := monsterSession(t, c)
			full := map[sim.EntityID][2]int32{}
			var sx, sy int32
			for _, m := range ms {
				e, _ := f.live.world.Entity(m.id)
				full[m.id] = [2]int32{e.MaxHP, e.MaxMana}
				sx, sy = sx+m.x, sy+m.y
			}
			monstersStruck(t, f, ms)
			ticks := 0
			for ; len(monstersLiving(f)) == len(ms) && ticks < 200; ticks++ {
				f.live.tick()
			}
			for ; len(monstersLiving(f)) < len(ms) && ticks < 4*monsterReturnTicks; ticks++ {
				f.live.tick()
			}
			back := monstersLiving(f)
			if len(back) != len(ms) || ticks < monsterReturnTicks {
				t.Fatalf("%d of %d monsters stand after %d ticks, want all after at least %d", len(back), len(ms), ticks, monsterReturnTicks)
			}
			if first {
				cx, cy := sx/int32(len(ms)), sy/int32(len(ms))
				for _, e := range back {
					if _, old := full[e.ID]; old || e.X < cx-3 || e.X > cx+3 || e.Y < cy-3 || e.Y > cy+3 {
						t.Fatalf("unit %d at %d,%d, want a new unit within 3 of %d,%d", e.ID, e.X, e.Y, cx, cy)
					}
					if e.HP != e.MaxHP || e.Mana != e.MaxMana {
						t.Fatalf("unit %d health %d of %d mana %d of %d", e.ID, e.HP, e.MaxHP, e.Mana, e.MaxMana)
					}
				}
				return
			}
			for _, m := range ms {
				e, _ := f.live.world.Entity(m.id)
				if !e.Alive() || e.X != m.x || e.Y != m.y || e.HP != full[m.id][0] || e.Mana != full[m.id][1] {
					t.Fatalf("monster %d at %d,%d health %d mana %d, want cell %d,%d health %d mana %d",
						m.id, e.X, e.Y, e.HP, e.Mana, m.x, m.y, full[m.id][0], full[m.id][1])
				}
			}
		})
	}
}

func TestSessionMonsterGroupStaysDownWhileAMemberStands(t *testing.T) {
	for _, c := range monsterCases() {
		t.Run(c.name, func(t *testing.T) {
			f, ms := monsterSession(t, c)
			monstersDown(t, f, ms[1:])
			for range 3 * monsterReturnTicks {
				f.live.tick()
			}
			if n := monstersStanding(f, ms); n != 1 {
				t.Fatalf("%d monsters stand, want the one that was never hit", n)
			}
		})
	}
}

func TestCampaignMonstersStayDown(t *testing.T) {
	f := firstDeathRollFront(t)
	if err := f.App("campaign monsters").OpenMission(f.MissionOpener(10)); err != nil || f.live == nil {
		t.Fatal("mission 10", err)
	}
	var ms []monster
	for _, e := range f.live.world.Entities() {
		if e.Owner != sim.SelfSlot && e.Alive() {
			ms = append(ms, monster{id: e.ID})
		}
	}
	if len(ms) < 2 {
		t.Fatalf("%d monsters, want at least 2", len(ms))
	}
	monstersDown(t, f, ms)
	for range 3 * monsterReturnTicks {
		f.live.tick()
	}
	if n := monstersStanding(f, ms); n != 0 {
		t.Fatalf("%d campaign monsters stand again", n)
	}
}
