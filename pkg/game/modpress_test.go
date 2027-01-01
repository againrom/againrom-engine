package game

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/modui"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// pressScript is a page of a map whose presses act; LONG stands for a word of
// one language that is too long.
const pressScript = `def shop(v):
    return ui.window("Shop", ui.button("one", "One"), ui.button("poor", "Poor"), ui.value("Gold", v.gold))
def other(v):
    return ui.window("Other")
def helper(sum):
    pay(sum)
def on_press(p):
    me = p.hero
    if p.id == "one":
        helper(1)
        ui.message(tr("Done", "Готово"))
    if p.id == "all":
        pay(10)
        if modify_gold(me, 3) != 493: fail("purse")
        modify_hp(me, -20)
        modify_skill(me, "blade", 1)
        modify_stat(me, "mind", -1)
        give_item(me, p.view.local["word"])
        give_experience(me, 1, "pike")
        if modify_state("sold", p.index) != 2: fail("state")
        set_setting("credit", 7, hero=me)
        ui.open(other)
        ui.close()
    if p.id == "poor":
        ui.message("first")
        pay(999999)
    if p.id == "luck":
        if chance(100) and not chance(0): ui.message("luck")
        for i in range(12): ui.message("1" if chance(50) else "0")
    if p.id == "share": set_setting("show", True)
    if p.id == "purse": pay(p.view.gold)
    if p.id == "refuse": refuse(tr("No", "Нет"))
    if p.id == "settle": set_relation(1, 3, "ally")
    if p.id == "call":
        orc = spawn_unit("orc_sword", 10, 10, 3)
        ui.float_text(orc, "orc", orc.hp)
        set_relation(3, 2, "ally")
        enchant_item(me, me.worn[0], "body", 2)
        ui.message(get_relation(3, 2))
    if p.id == "wait":
        pay(1)
        spawn_unit("orc_sword", 30, 30, 3)
        enchant_item(me, me.worn[0], "body", 2)
        for bit in [1, 2, 4, 8, 16, 32, 64, 128]:
            if chance(50): modify_gold(me, bit)
    if p.id == "party":
        pay(1)
        if len(p.party) == 3 and p.party[0].id == 1 and p.party[1].id == 4 and p.party[2].id == 3: ui.message("party")
        if len(p.view.items) == 2: ui.message("two cells")
        if len(p.view.items) == 0: ui.message("no cells")
    if p.id == "name":
        pay(1)
        ui.message(me.skills[0].name)
    if p.id == "rival":
        pay(0)
        ui.message(get_players()[0].name)
    if p.id == "ask":
        pay(0)
        rows = get_players()
        if len(rows) == 3 and not rows[2].human and rows[0].human and rows[0].units == None and rows[1].units == 1: ui.message("players")
        if get_relation(1, 2) == "neutral" and cell(-1, 0).free == False: ui.message("map")
        for x in [5, 7]:
            at = cell(x, 5)
            if at.passable == None and at.free == None: ui.message("hidden")
            if at.passable and at.free: ui.message("free")
    if p.id == "long":
        pay(1)
        refuse(tr("No", "LONG"))
ui.entry("panel", "Shop", shop, hero="any")
ui.entry("panel", "Other", other, hero="any")
`

func pressMod(t *testing.T, base, script string) modrt.Result {
	t.Helper()
	mods := liveMod(t, "[credit]\nscope='hero'\ntype='int'\nmin=0\nmax=10\ndefault=3\n[show]\nscope='mod'\ntype='bool'\ndefault=false\n",
		strings.Replace(script, "LONG", strings.Repeat("я", 257), 1))
	plantFile(t, filepath.Join(mods[0].Dir, mod.StateName), "[sold]\nscope='campaign'\ntype='int'\nmin=0\nmax=9\ndefault=0\n")
	r, err := modrt.Load(mods, base, nil, modrt.Options{})
	if err != nil || len(r.PageErrors) != 0 {
		t.Fatal(err, r.PageErrors)
	}
	return r
}

func pageOf(t *testing.T, r modrt.Result, name string) modui.Entry {
	t.Helper()
	i := slices.IndexFunc(r.Views, func(e modui.Entry) bool { return e.Name == name })
	if i < 0 {
		t.Fatal("no page", name)
	}
	return r.Views[i]
}

func TestMapPressActsAlikeOnEveryMachine(t *testing.T) {
	const credit, show, sold = 0, 1, 2
	sets := [2]modrt.Result{pressMod(t, "rom1-en", pressScript), pressMod(t, "rom1-ru", pressScript)}
	_, warnings := sets[0].CheckPageItems(nil, func(string, string) bool { return true }, func(rules.UnitName) error { return nil }, nil)
	if len(warnings) != 2 || strings.Count(strings.Join(warnings, ""), "use id in a press that acts on a map") != 2 {
		t.Fatal(warnings)
	}
	shop := pageOf(t, sets[0], "shop")
	view := modui.View{Snapshot: modui.Snapshot{HasHero: true, Hero: rules.Unit{ID: 1}, Gold: 500}, Local: map[string]int{"list": 1}, Texts: map[string]string{"word": "thing"}}
	word := func(key string) string { return key }
	atWindow := func(id string, index int) (rules.PressOrder, modui.Row) {
		t.Helper()
		var order rules.PressOrder
		row, err := shop.Press(view, modui.Row{ID: id}, index, modui.Press{Word: word, Order: &order})
		if err != nil {
			t.Fatal(id, err)
		}
		return order, row
	}
	for id, want := range map[string]string{"refuse": "No"} {
		if order, row := atWindow(id, -1); order.Func != "" || strings.Join(row.Messages, "") != want {
			t.Fatal(id, order, row)
		}
	}
	text := func(change func(*rules.PressOrder), id string, index int) string {
		t.Helper()
		order, row := atWindow(id, index)
		if order.Func != "on_press" || order.File != modrt.EntryName || len(row.Messages)+len(row.Children) != 0 {
			t.Fatal("the window answered a press that acts", order, row)
		}
		if change != nil {
			change(&order)
		}
		s, ok := order.Text()
		if !ok {
			t.Fatal("no text", order)
		}
		return s
	}

	for _, second := range []bool{false, true} {
		machine := func(set rules.Rules, others ...sim.Entity) *sim.World {
			script, err := sim.NewExtendedScript(sim.ScriptROM1, 100, nil, nil, nil)
			if second {
				script, err = sim.NewROM2Script(nil, nil, nil)
			}
			if err != nil {
				t.Fatal(err)
			}
			hero := sim.Entity{ID: 1, Owner: sim.SelfSlot, TypeID: sim.HumanTypeID, Humanoid: true, GainsXP: true, HP: 100, MaxHP: 100, X: 4, Y: 4,
				XPSlot: 1, Mind: 24, AttackCharge: 3, AttackRelax: 1, DamageBase: 5, Reach: 1}
			hero.Skill[1], hero.SkillXP[1] = 10, sim.Rules{}.SkillXP(10)
			guest := hero
			guest.ID, guest.Owner, guest.X = 2, 2, 6
			stock := []sim.Stock{{ID: 1}, {ID: 2}}
			for i := range stock {
				stock[i].EquippedItems[0] = sim.ItemInstance{Code: 0x0101, Kind: 2}
			}
			main, units := []sim.EntityID{1, 2}, []sim.Entity{hero, guest}
			for i, e := range others {
				unit := hero
				unit.ID, unit.X, unit.HP = e.ID, 8+int32(i)*2, e.HP
				main, units, stock = append([]sim.EntityID{e.ID}, main...), append(units, unit), append(stock, sim.Stock{ID: e.ID})
			}
			w, err := sim.NewStockedWorld(33, sim.Bounds{Width: 16, Height: 16}, sim.ModeCanonical, sim.Terrain{}, units, script, sim.Relations{}, nil, stock)
			if err != nil {
				t.Fatal(err)
			}
			if err := w.RestoreCurrentPlayers([]sim.SavedGroupPlayer{{ID: 1, Slot: sim.SelfSlot}, {ID: 2, Slot: 2}, {ID: 3, Slot: 3}},
				[]sim.PlayerParticipant{{PlayerID: 1}, {PlayerID: 2}, {PlayerID: 3, Value: 1}}, true); err != nil {
				t.Fatal(err)
			}
			w.SetNetworkSession(true)
			w.SetMainHeroes(main, 1, 2)
			w.SetScriptWords(unitWordsFake{})
			w.SetBalance(sim.SelfSlot, 500)
			w.SetBalance(2, 40)
			w.SetRules(set)
			return w
		}
		first, other := machine(sets[0].Rules), machine(sets[1].Rules)
		step := func(what string, cmds ...sim.Command) (en, ru []rules.PressAnswer) {
			t.Helper()
			en, ru = sim.StepReported(first, cmds).Presses, sim.StepReported(other, cmds).Presses
			if first.Hash() != other.Hash() || len(en) != len(ru) {
				t.Fatal(what, "parted the machines")
			}
			return en, ru
		}
		press := func(what, order string, player uint32, hero sim.EntityID) (en, ru rules.PressAnswer) {
			t.Helper()
			a, b := step(what, sim.PressPage(player, hero, order))
			if len(a) != 1 || a[0].Player != player || a[0].Hero != uint32(hero) {
				t.Fatal(what, a)
			}
			return a[0], b[0]
		}
		purses := func(what string, host, guest int64) {
			t.Helper()
			if first.Balance(sim.SelfSlot) != host || first.Balance(2) != guest {
				t.Fatal(what, "second game", second, first.Balance(sim.SelfSlot), first.Balance(2))
			}
		}

		// Companions before the starting hero in the party, one down, one dead.
		party := machine(sets[0].Rules, sim.Entity{ID: 3, HP: 100}, sim.Entity{ID: 4, HP: 0}, sim.Entity{ID: 5, HP: -5})
		if got := sim.NewScriptUnits(party, nil).PartyOf(sim.SelfSlot); !slices.Equal(got, []uint32{1, 4, 3}) {
			t.Fatal("the party of a window", got)
		}
		order := text(nil, "party", -1)
		listed := sim.StepReported(party, []sim.Command{sim.PressPage(sim.SelfSlot, 1, order), sim.PressPage(sim.SelfSlot, 3, order)}).Presses
		for i, want := range []string{"two cells", "no cells"} {
			if !slices.Equal(listed[i].Messages, []string{"party", want}) {
				t.Fatal("the party of a press and the purse of its first hero", listed)
			}
		}

		all := text(func(o *rules.PressOrder) { o.Texts, o.Local = nil, nil }, "all", 2)
		if en, _ := press("no choice on the page", all, sim.SelfSlot, 1); en.Fault == "" {
			t.Fatal("a missing key of the page", en)
		}
		purses("what stood above the fault stays", 493, 40)
		if !first.SetBalance(sim.SelfSlot, 500) || !other.SetBalance(sim.SelfSlot, 500) {
			t.Fatal("purse")
		}
		en, _ := press("every call", text(nil, "all", 2), sim.SelfSlot, 1)
		hero, _ := first.Entity(1)
		things, _ := sim.NewScriptUnits(first, nil).CountItem(1, "thing")
		if en.Fault != "" || en.Refused.Word != "" || !slices.Equal(en.Calls, []rules.PressCall{{Kind: "open", ID: "other"}, {Kind: "close"}}) ||
			hero.HP > 70 || hero.Skill[1] != 12 || hero.Mind != 22 || hero.SkillXP[4] == 0 || things != 1 ||
			first.LiveValue(1, credit) != 7 || first.LiveValue(2, credit) != 3 || first.LiveValue(0, sold) != 2 {
			t.Fatalf("second game %v: %+v, hero %+v, %d things, %+v", second, en, hero, things, first.LiveSettings())
		}
		purses("every call", 493, 40)

		if en, _ := press("poor", text(nil, "poor", -1), sim.SelfSlot, 1); en.Refused.Word != "mods.act.pay" || en.Refused.Sum != 999999 || !slices.Equal(en.Messages, []string{"first"}) {
			t.Fatal(en)
		}
		one := text(nil, "one", -1)
		if en, ru := press("languages", one, 2, 2); !slices.Equal(en.Messages, []string{"Done"}) || !slices.Equal(ru.Messages, []string{"Готово"}) {
			t.Fatal(en, ru)
		}
		purses("the guest pays", 493, 39)
		for _, id := range []string{"name", "rival", "long"} {
			if en, ru := press(id, text(nil, id, -1), 2, 2); en.Fault == "" || en.Fault != ru.Fault {
				t.Fatal(id, en, ru)
			}
		}
		purses("a fault keeps what stood above it", 493, 37)
		// The step hides from the player who pressed what his window does. Near
		// the edge a hero sees four cells: the host's hold (5, 5), the guest's (7, 5).
		ask := text(nil, "ask", -1)
		if en, _ := press("the map of the guest", ask, 2, 2); en.Fault != "" || !slices.Equal(en.Messages, []string{"players", "map", "hidden", "free"}) {
			t.Fatal(en)
		}
		if en, _ := press("the map of the host", ask, sim.SelfSlot, 1); en.Fault != "" || !slices.Equal(en.Messages, []string{"map", "free", "hidden"}) {
			t.Fatal(en)
		}

		luck := text(nil, "luck", -1)
		host, same := press("a chance", luck, sim.SelfSlot, 1)
		if host.Fault != "" || len(host.Messages) != 13 || host.Messages[0] != "luck" || !slices.Equal(host.Messages, same.Messages) {
			t.Fatal("a chance of a press", host, same)
		}
		share := text(nil, "share", -1)
		if en, _ := press("the setting of all", share, 2, 2); en.Refused.Word != "mods.act.setting" || first.LiveValue(0, show) != 0 {
			t.Fatal("a guest changed the setting of all", en)
		}
		if en, _ := press("the host", share, sim.SelfSlot, 1); en.Refused.Word != "" || first.LiveValue(0, show) != 1 {
			t.Fatal(en)
		}

		purse := sim.PressPage(2, 2, text(nil, "purse", -1))
		if a, _ := step("two presses of a step", purse, purse); len(a) != 2 || a[1].Refused.Word != "" || a[1].Fault != "" {
			t.Fatal("the second press reads what the first left", a)
		}
		purses("the whole purse", 493, 0)
		many := slices.Repeat([]sim.Command{sim.PressPage(sim.SelfSlot, 1, one)}, 5)
		if a, _ := step("five presses", many...); len(a) != 5 || a[3].Refused.Word != "" || a[4].Refused.Word != "mods.act.gone" {
			t.Fatal("five presses", a)
		}
		purses("four presses of five", 489, 0)

		for name, c := range map[string]sim.Command{
			"another player's hero": sim.PressPage(2, 1, one),
			"no unit":               sim.PressPage(sim.SelfSlot, 77, one),
			"no hero":               sim.PressPage(sim.SelfSlot, sim.PressNoHero, one),
			"no person's slot":      sim.PressPage(3, 1, one),
			"unknown mod":           sim.PressPage(sim.SelfSlot, 1, text(func(o *rules.PressOrder) { o.Mod = "lost" }, "one", -1)),
			"unknown page":          sim.PressPage(sim.SelfSlot, 1, text(func(o *rules.PressOrder) { o.Page = "lost" }, "one", -1)),
			"unknown function":      sim.PressPage(sim.SelfSlot, 1, text(func(o *rules.PressOrder) { o.Func = "lost" }, "one", -1)),
			"no function of a page": sim.PressPage(sim.SelfSlot, 1, text(func(o *rules.PressOrder) { o.Func = "helper" }, "one", -1)),
			"no text":               sim.PressPage(sim.SelfSlot, 1, ""),
			"broken text":           sim.PressPage(sim.SelfSlot, 1, one[:len(one)-1]),
			"text after the order":  sim.PressPage(sim.SelfSlot, 1, one+" "),
			"unknown key":           sim.PressPage(sim.SelfSlot, 1, strings.Replace(one, "{", `{"sum":1,`, 1)),
			"number out of range":   sim.PressPage(sim.SelfSlot, 1, strings.Replace(one, `"index":-1`, `"index":4294967296`, 1)),
			"long text":             sim.PressPage(sim.SelfSlot, 1, strings.Replace(one, `"thing"`, `"`+strings.Repeat("x", rules.PressTextLimit)+`"`, 1)),
		} {
			a, _ := step(name, c)
			if len(a) != 1 || a[0].Refused.Word != "mods.act.gone" || len(a[0].Messages)+len(a[0].Calls) != 0 {
				t.Fatal(name, a)
			}
			purses(name, 489, 0)
		}
		step("the guest leaves with a press waiting", sim.LeaveSession(2, 0), sim.PressPage(2, 2, one))
		for i := 0; i < 512 && !first.PlayerLeft(2); i++ {
			step("the guest leaves")
		}
		if en, _ := press("a player who left", one, 2, 2); !first.PlayerLeft(2) || en.Refused.Word != "mods.act.gone" {
			t.Fatal("a player who left", en)
		}

		// A button calls the same unit on both machines, once for a cell.
		first, other = machine(sets[0].Rules), machine(sets[1].Rules)
		order = text(nil, "call", -1)
		call := []sim.Command{sim.PressPage(2, 2, order), sim.PressPage(sim.SelfSlot, 1, order), sim.PressPage(sim.SelfSlot, 1, text(nil, "settle", -1))}
		told, also := sim.StepReported(first, call), sim.StepReported(other, call)
		orcs := [2][]sim.Entity{first.Entities(), other.Entities()}
		if first.Hash() != other.Hash() || len(orcs[0]) != 3 || len(orcs[1]) != 3 || orcs[0][2].ID != orcs[1][2].ID || orcs[0][2].Owner != 3 {
			t.Fatal("a called unit parted the machines", orcs)
		}
		if a := told.Presses; len(a) != 3 || a[0].Fault != "" || !slices.Equal(a[0].Messages, []string{"ally"}) || a[1].Refused.Word != "mods.act.cell" || a[2].Refused.Word != "mods.act.diplomacy" {
			t.Fatal("the answers of the calls", a)
		}
		for _, r := range []sim.Report{told, also} {
			if len(r.Texts) != 1 || r.Texts[0].Target != orcs[0][2].ID || r.Texts[0].Text.Words != "orc20" {
				t.Fatal("the line above the called unit", r.Texts)
			}
		}
		if worn, _ := first.EquippedItems(2); len(worn[0].Effects) != 1 || worn[0].Effects[0].Operand != 2 {
			t.Fatal("the enchanted piece", worn[0])
		}
	}
}

func TestMapPressWaitsThroughSaveAndAnswers(t *testing.T) {
	r := pressMod(t, "rom1-en", pressScript)
	front := func(r modrt.Result) *FrontEnd {
		f, things := livePracticeFront(t, r), shieldWearTable(t)
		f.Table.Shapes, f.Table.Materials, f.Table.Weapons = things.Shapes, things.Materials, things.Weapons
		f.Table.Shields, f.Table.Armors = things.Shields, things.Armors
		return f
	}
	f := front(r)
	party := f.ChargenParty(ui.ChargenResult{Name: "Practice", Choices: []int{0, 0, 0}, Stats: []int{31, 27, 24, 29}})
	party[0].Weapon = nil
	party[0].WornItems = [sim.EquipSlots]sim.ItemInstance{shieldWearWeapon(eqSwordCode)}
	party[0].Worn = [sim.EquipSlots]uint16{eqSwordCode}
	if err := f.App("Practice").OpenMission(f.MissionOpenerWith(10, party)); err != nil {
		t.Fatal(err)
	}
	mw, id := f.live, f.live.mission.ids[0]
	w := mw.world
	w.SetScriptWords(unitWordsFake{})
	if !w.SetBalance(mw.localSlot, 500) {
		t.Fatal("purse")
	}
	send := func(name string) {
		t.Helper()
		shop := pageOf(t, r, "shop")
		var order rules.PressOrder
		_, snap := mw.modSnapshot(uint32(id), true)
		if _, err := shop.Press(modui.View{Snapshot: snap}, modui.Row{ID: name}, -1, modui.Press{Word: func(s string) string { return s }, Order: &order}); err != nil {
			t.Fatal(err)
		}
		text, ok := order.Text()
		if !ok {
			t.Fatal(order)
		}
		f.pressPage(uint32(id), true, text)
	}
	send("wait")
	if waits := f.pressedPages(); len(waits) != 1 || waits[0].ID != "wait" || w.Balance(mw.localSlot) != 500 {
		t.Fatal("the press does not wait", waits, w.Balance(mw.localSlot))
	}
	raw, _, _ := saveCurrentEffect(t, f)
	if !exceedsSAV(raw) {
		t.Fatal("the waiting press is not in the save")
	}
	open := func(next modrt.Result, want ...ui.ModMismatchRow) *mapWorld {
		t.Helper()
		g := front(next)
		mission, town, err := g.RestoreOriginal(raw)
		if town || (err == nil) != (len(want) == 0) {
			t.Fatal("LOAD", town, err)
		}
		if err != nil {
			if got := modLoadRows(t, err); !slices.Equal(got, want) {
				t.Fatalf("got %+v, want %+v", got, want)
			}
		}
		if err := g.App("Load").OpenMission(mission); err != nil {
			t.Fatal(err)
		}
		g.live.world.SetScriptWords(unitWordsFake{})
		return g.live
	}
	loaded := open(r)
	if len(loaded.pending) != 1 || loaded.world.Hash() != w.Hash() {
		t.Fatal("LOAD", loaded.pending)
	}
	had := map[sim.EntityID]bool{}
	for _, e := range w.Entities() {
		had[e.ID] = true
	}
	for range 3 {
		sim.Step(w, mw.drainLocalPending())
		sim.Step(loaded.world, loaded.drainLocalPending())
		if w.Hash() != loaded.world.Hash() {
			t.Fatal("the press after LOAD parted the Worlds")
		}
	}
	// The answers of the chance stand in the purse, one bit each.
	if got, want := loaded.world.Balance(loaded.localSlot), w.Balance(mw.localSlot); got != want || got <= 499 || got > 499+255 {
		t.Fatal("the chance after LOAD", got, want)
	}
	called := func(w *sim.World) (out []sim.Entity) {
		for _, e := range w.Entities() {
			if !had[e.ID] {
				out = append(out, e)
			}
		}
		return out
	}
	if a, b := called(w), called(loaded.world); len(a) != 1 || len(b) != 1 || a[0].ID != b[0].ID || b[0].Owner != 3 || a[0].X != b[0].X || a[0].Y != b[0].Y || b[0].X != 30 || b[0].Y != 30 {
		t.Fatal("the unit called after LOAD", a, b)
	}
	for _, w := range []*sim.World{w, loaded.world} {
		if worn, _ := w.EquippedItems(id); worn[0].Code != eqSwordCode || len(worn[0].Effects) != 1 || worn[0].Effects[0].Operand != 2 {
			t.Fatal("the piece enchanted after LOAD", worn[0])
		}
	}
	gone := open(pressMod(t, "rom1-en", strings.ReplaceAll(pressScript, "shop", "stall")),
		ui.ModMismatchRow{Kind: ui.ModMismatchPress, Mod: "practice", Setting: "shop"})
	if len(gone.pending) != 0 || gone.world.Balance(gone.localSlot) != 500 {
		t.Fatal("a press of a page that is gone", gone.pending)
	}

	// The window of the one who pressed shows what the step answered.
	g := livePracticeFront(t, r)
	a := g.App("Window")
	a.Layout(1024, 768)
	if err := a.SetModScreens(nil, pageOf(t, r, "shop")); err != nil {
		t.Fatal(err)
	}
	party = g.ChargenParty(ui.ChargenResult{Name: "Practice", Choices: []int{0, 0, 0}, Stats: []int{31, 27, 24, 29}})
	if err := a.OpenMission(g.MissionOpenerWith(10, party)); err != nil {
		t.Fatal(err)
	}
	g.live.world.SetBalance(g.live.localSlot, 500)
	if err := a.HeadlessSelectEntity(uint32(g.live.mission.ids[0])); err != nil {
		t.Fatal(err)
	}
	modPointer(t, a, 1024-276, 146)
	key := func(names ...string) {
		t.Helper()
		for _, name := range names {
			if err := a.HeadlessKey(name); err != nil {
				t.Fatal(err)
			}
		}
		// The clock of the machine may give a frame no tick.
		g.live.tick()
		if err := a.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	key("enter")
	if got := g.live.world.Balance(g.live.localSlot); got != 499 || a.Screen() != ui.ScreenMod || !strings.Contains(a.HeadlessMessageText(), "Done") || len(g.pressedPages()) != 0 {
		t.Fatal("the answer", got, a.Screen(), a.HeadlessMessageText())
	}
	key("tab", "enter")
	if !strings.Contains(a.HeadlessMessageText(), "999999") || g.live.world.Balance(g.live.localSlot) != 499 {
		t.Fatal("the refusal", a.HeadlessMessageText())
	}
}
