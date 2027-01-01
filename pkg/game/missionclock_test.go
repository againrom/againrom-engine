package game

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"againrom/pkg/modrt"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

// ringWords names every thing but the counted one the ring of the example.
type ringWords struct{ unitWordsFake }

func (w ringWords) ItemWord(item *sim.ItemInstance) string {
	if word := w.unitWordsFake.ItemWord(item); word != "other" {
		return word
	}
	return "Uncommon Silver Ring"
}

// Two machines stay equal while scripts act each second, look for the units
// round a hero and give and take things, also when one of them joins from a
// save on a second, before it and after it. No second is lost or told twice,
// and the example ring hurts the enemy beside its bearer each fifth one and spares
// the bearer. The unit the script sends away as another comes is gone on both and
// in the SAVE.
func TestTwoMachinesKeepTheSecondsOfAMission(t *testing.T) {
	ring, err := os.ReadFile(filepath.Join("..", "..", "docs", "mods", "examples", "thorn-ring", "main.star"))
	if err != nil {
		t.Fatal(err)
	}
	const script = `def on_second(e):
    u = e.party[0]
    for foe in get_units(owner=3): modify_hp(foe, 100)
    near = get_units(near=u, reach=4)
    every = get_units(near=u)
    for i in range(len(near)):
        if near[i] != every[i] or near[i] == u: fail("near")
    modify_gold(u, 1000 * len(near) + 1)
    give_item(u, "thing", 3)
    take_item(u, "thing", 2)
    if e.time % 3 == 2: spawn_unit("orc_sword", 14, 14, u.owner)
    if e.time % 3 == 0:
        for guest in get_units(owner=u.owner):
            if guest.type == "orc_sword": remove_unit(guest)
`
	set := unitScripts(t, modrt.Options{Report: func(s string) { t.Error(s) }}, string(ring), script)
	words := func(w *sim.World) {
		w.SetRules(set)
		w.SetMainHeroes([]sim.EntityID{1, 2, 3, 4, 5, 6, 7, 8})
		w.SetScriptWords(ringWords{})
		w.SetScriptMission(7)
	}
	peer := func() *sim.World {
		w, _ := unitBlow(t, 2)
		words(w)
		return w
	}
	things := func(w *sim.World) int64 {
		n, _ := sim.NewScriptUnits(w, nil).CountItem(1, "thing")
		return n
	}
	first, second := peer(), peer()
	had, gold, seconds := things(first), first.Balance(sim.SelfSlot), int64(0)
	for i := range 20 * rules.ScriptSecond {
		tick := first.Tick()
		bearer, _ := first.Entity(2)
		report := sim.StepReported(first, nil)
		sim.Step(second, nil)
		if first.Hash() != second.Hash() {
			t.Fatal("the machines differ at tick", first.Tick())
		}
		if tick%rules.ScriptSecond == 0 {
			seconds++
		}
		// A blow takes 5 or more.
		thorns := slices.ContainsFunc(report.Damages, func(d sim.DamageEvent) bool { return d.Target == 9 && d.BeforeHP-d.AfterHP == 2 })
		if now, _ := first.Entity(2); thorns != (tick%(5*rules.ScriptSecond) == 0) || now.HP != bearer.HP {
			t.Fatal("tick", tick, "the ring hurts the enemy:", thorns, "its bearer stands at", now.HP)
		}
		if n := first.Balance(sim.SelfSlot) - gold; n%1000 != seconds || n < 1000*seconds || things(first) != had+seconds {
			t.Fatal("tick", tick, "seconds", seconds, "gold", n, "things", things(first)-had)
		}
		guest := slices.ContainsFunc(first.Entities(), func(e sim.Entity) bool { return e.Owner == sim.SelfSlot && !e.Humanoid })
		if time := tick / rules.ScriptSecond; guest != (seconds > 0 && time%3 == 2) {
			t.Fatal("second", time, "the guest stands:", guest)
		}
		if i%7 != 3 {
			continue
		}
		raw, err := first.MarshalBinary()
		if err != nil {
			t.Fatal(err)
		}
		joined := peer()
		if err := joined.RestoreSession(raw, first.SessionWords()); err != nil {
			t.Fatal(err)
		}
		words(joined)
		if second = joined; second.Hash() != first.Hash() {
			t.Fatal("a join differs at tick", first.Tick())
		}
	}
}
