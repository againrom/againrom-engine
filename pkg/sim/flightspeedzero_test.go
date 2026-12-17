package sim

import "testing"

func TestFlyingSpellWithZeroEffectSpeedIsRefusedBeforePayment(t *testing.T) {
	assertRefused := func(w *World, how string, pay castPayRule) {
		for tick := 0; tick < 64; tick++ {
			Step(w, nil)
			if w.entities[0].Mana != 100 || len(w.deliveries) != 0 || w.entities[1].HP != 1000 {
				t.Fatal("zero-speed flight paid, queued or landed", how, pay, tick, w.entities[0].Mana, len(w.deliveries), w.entities[1].HP)
			}
		}
	}
	for _, pay := range []castPayRule{castPayAfterRefusal, castPayBeforeRefusal} {
		build := func() *World {
			w := deliveryTestWorld(t, 1)
			if pay == castPayBeforeRefusal {
				w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
			}
			w.game.castPay = pay
			w.spells[0].EffectSpeed = 0
			return w
		}
		direct := build()
		if direct.castSpell(0, 2, 1, nil) {
			t.Fatal("zero-speed flight was cast", pay)
		}
		assertRefused(direct, "direct", pay)
		commanded := build()
		Step(commanded, []Command{spCast(1, 2, 1)})
		assertRefused(commanded, "commanded", pay)
	}
	weapon := deliveryTestWorld(t, 1)
	weapon.spells[0].EffectSpeed = 0
	if weapon.weaponSpellApply(0, 1, weapon.spells[0], 1, nil) || len(weapon.deliveries) != 0 {
		t.Fatal("zero-speed flight was released by a weapon", len(weapon.deliveries))
	}
	useScroll := func(speed int32) *World {
		w := deliveryTestWorld(t, 1)
		w.spells[0].EffectSpeed = speed
		w.carried[0] = []ItemStack{StackItem(scrollItemAt(1, 40), 1)}
		Step(w, []Command{UseScroll(w.entities[0].ID, 0, w.entities[1].ID)})
		return w
	}
	scroll := useScroll(0)
	if len(scroll.carried[0]) != 1 {
		t.Fatal("zero-speed flight consumed its scroll", len(scroll.carried[0]))
	}
	assertRefused(scroll, "scroll", castPayAfterRefusal)
	if live := useScroll(200); len(live.carried[0]) == 1 && len(live.scrollCasts) == 0 && len(live.deliveries) == 0 {
		t.Fatal("shipped-speed scroll was not used", len(live.carried[0]))
	}
	shipped := deliveryTestWorld(t, 1)
	shipped.spells[0].EffectSpeed = 200
	if !shipped.castSpell(0, 2, 1, nil) || shipped.entities[0].Mana != 90 || len(shipped.deliveries) != 1 {
		t.Fatal("shipped-speed flight was not paid and queued", shipped.entities[0].Mana, len(shipped.deliveries))
	}
}
