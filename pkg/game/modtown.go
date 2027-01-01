package game

import (
	"fmt"
	"maps"
	"math"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modui"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func (t *townScreen) ModTurnWaiting() bool {
	if t == nil || t.visit == nil || t.visit.live == nil {
		return false
	}
	s := t.visit.live.lockstep
	return s != nil && s.waitingForTurn
}

func (t *townScreen) ModPlace() string {
	if t == nil || t.sess == nil || t.sess.Town == nil || t.in == nil {
		return ""
	}
	if v := t.visit; v != nil {
		mw := v.live
		if mw == nil || mw.world == nil || v.owner != mw.localSlot ||
			t.ModTurnWaiting() || mw.lockstep != nil && mw.lockstep.end != SessionPlaying {
			return ""
		}
		return modui.TownPlace(v.room)
	}
	if !t.campaignTown().ready() || t.campaignTown().talking() {
		return ""
	}
	if t.AtWorldMap() {
		return modui.TownPlace("world")
	}
	return modui.TownPlace(t.roomName())
}

func (t *townScreen) modMember() (int, string) {
	if i, ok := startingHeroIndex(t.sess.Carried); ok {
		return i, t.sess.Carried[i].ID
	}
	return -1, ""
}

func (t *townScreen) campaignValues(member mapload.PartyMember) []int32 {
	r := mapload.TableRules(t.in.Table)
	values := make([]int32, len(r.LiveFields()))
	for i, f := range r.LiveFields() {
		values[i] = campaignValue(r, t.sess.Town.liveEntry, t.sess.Town.globals, member, f)
	}
	return values
}

func campaignValue(r rules.Rules, entry modStore[partySetting], globals modGlobalStore, member mapload.PartyMember, f rules.LiveField) int32 {
	if f.Global != 0 {
		return globalOf(globals, f.Mod, mod.Global{ID: f.Global, Initial: f.Default})
	}
	key := partySetting{state: f.State}
	key.Key = f.Key
	if f.Hero {
		key.Member = liveMember(member, f.State)
		if key.Member == "" {
			return f.Default
		}
	}
	rows := entry[f.Mod]
	if i, ok := slices.BinarySearchFunc(rows, key, compareEntry); ok {
		if _, n, ok := entryField(r, f.Mod, rows[i]); ok {
			return n
		}
	}
	return f.Default
}

func (t *townScreen) TownModSnapshot(hero bool) (uint64, modui.Snapshot) {
	if v := t.visit; v != nil {
		var id uint32
		if hero {
			if ids := mapload.MainHeroIDs(v.live.localParty()); len(ids) != 0 {
				id = uint32(ids[0])
			} else {
				hero = false
			}
		}
		return v.live.modSnapshot(id, hero)
	}
	i, _ := t.modMember()
	if !hero || i < 0 {
		snap := modui.Snapshot{Gold: int64(t.sess.Town.Gold()), Live: t.campaignValues(mapload.PartyMember{}), Units: t.memberUnits()}
		snap.Stage, snap.Next = t.sess.Town.pageCampaign()
		return 0, snap
	}
	snap, _ := t.memberSnapshot(i)
	return 0, snap
}

func (t *townScreen) memberSnapshot(i int) (modui.Snapshot, ui.InventorySubject) {
	m := t.sess.Carried[i]
	in := t.in
	values := t.memberValues(m, i)
	snap, units := values.Snapshot, values.units
	unit := snap.Hero
	shop := t.shopController
	shop.shopMember = i
	start := func() (data.ItemCode, bool) { return shop.shopWeaponFallbackCode(i) }
	subject := in.composeMemberFace(&m, unit.ID, start, 0, 0)
	subject.SlotInfo = in.wornItemLines(m, start)
	subject.Extra = in.positionCells(m, shop.shopItemIcon)
	stacks := t.modStacks(&shop, m)
	units.packs = map[int][]sim.ItemStack{i: stacks}
	var src entrySource
	if in.Archives != nil {
		src = in.Archives.Containers
	}
	fillInventoryPack(&subject, src, in.Table, stacks, shop.shopIcons(), func(data.ItemCode) bool { return false })
	subject.PackInfo = packInfoLines(stacks, in.Table, in.Words)
	gold := snap.Gold
	appendInventoryGold(&subject, gold, loadInventoryGoldIcon(src), purseInfo(nil, in.Words, gold))
	book, _ := shop.shownBook().entries()
	g := modGear{text: headlessText(in.textSelector())}
	gear := &modui.Gear{Figure: subject.Figure, Items: g.gearItems(subject), Book: g.bookCells(book)}
	snap.Gear, snap.Live = gear, t.campaignValues(m)
	return snap, subject
}

// memberValues is member i of the party when he is m.
type memberValues struct {
	modui.Snapshot
	rules.Ratings
	MaxMana int32
	units   *memberUnits
}

func (t *townScreen) memberValues(m mapload.PartyMember, i int) memberValues {
	units := t.memberUnits()
	units.party = slices.Clone(units.party)
	units.party[i] = m
	id := uint32(i + 1)
	unit, _ := units.Unit(id)
	stage, next := t.sess.Town.pageCampaign()
	return memberValues{Ratings: units.Ratings(id), MaxMana: int32(units.Number(id, rules.UnitMaxMana)), units: units,
		Snapshot: modui.Snapshot{Member: m.ID, Gold: int64(t.sess.Town.Gold()), Hero: unit, HasHero: true, Mage: m.Mage, Units: units,
			Stage: stage, Next: next}}
}

func (t *townScreen) TownModOptions(hero bool, actor uint32) []ui.LiveOption {
	place := t.ModPlace()
	if place == "" {
		return nil
	}
	if v := t.visit; v != nil {
		return v.live.liveOptions(hero, actor, func() bool { return t.visit == v && t.ModPlace() == place })
	}
	var member mapload.PartyMember
	if hero {
		i := int(actor) - 1
		if i < 0 || i >= len(t.sess.Carried) || t.sess.Carried[i].Hired() || t.sess.Carried[i].ID == "" {
			return nil
		}
		member = t.sess.Carried[i]
	}
	town := t.sess.Town
	values := t.campaignValues(member)
	var out []ui.LiveOption
	for i, s := range mapload.TableRules(t.in.Table).LiveFields() {
		if s.State || s.Hero != hero {
			continue
		}
		row := liveOption(s, values[i])
		if !s.RuleOnly {
			row.Set = func(n int) {
				if n < int(s.Min) || n > int(s.Max) || t.ModPlace() != place || t.sess.Town != town || t.visit != nil {
					return
				}
				if hero && (int(actor) > len(t.sess.Carried) || t.sess.Carried[actor-1].ID != member.ID) {
					return
				}
				town.setCampaignValue(member, s, int32(n))
			}
		}
		out = append(out, row)
	}
	return out
}

func (t *Town) setCampaignValue(p mapload.PartyMember, s rules.LiveField, n int32) bool {
	member := liveMember(p, s.State)
	if s.Mission || s.Hero != (member != "") || n < s.Min || n > s.Max {
		return false
	}
	if s.Global != 0 {
		t.setGlobal(s.Mod, s.Global, n)
		return true
	}
	row := partySetting{state: s.State, Member: member, SettingRecord: liveRecord(s, n)}
	rows := slices.Clone(t.liveEntry[s.Mod])
	i, found := slices.BinarySearchFunc(rows, row, compareEntry)
	switch {
	case n == s.Default && !found:
		return true
	case n == s.Default:
		rows = slices.Delete(rows, i, i+1)
	case found:
		rows[i] = row
	default:
		rows = slices.Insert(rows, i, row)
	}
	if len(rows) != 0 {
		t.liveEntry = liveKind.with(t.liveEntry, s.Mod, rows)
	} else {
		t.liveEntry = maps.Clone(t.liveEntry)
		delete(t.liveEntry, s.Mod)
		if len(t.liveEntry) == 0 {
			t.liveEntry = nil
		}
	}
	return true
}

func (t *townScreen) modStacks(shop *shopController, m mapload.PartyMember) []sim.ItemStack {
	in := t.in
	home := t.sess.partyItems(in.Table)
	stacks := cityMemberStacks(m, in.Table)
	if c := home.departure(); c != nil && !home.departedTown() && len(c.party) != 0 {
		stacks = shop.shopPackStacks()
	}
	return stacks
}

type townAct struct {
	screen *townScreen
}

// betweenAct is townAct for on_between_missions, which gives the party
// experience as an event of a mission does.
type betweenAct struct{ townAct }

func (t *townScreen) ModAct() rules.Act {
	if t == nil || t.visit != nil || t.sess == nil || t.sess.Town == nil || t.in == nil {
		return nil
	}
	return townAct{screen: t}
}

func (a townAct) change(i int, apply func(*townScreen, *mapload.PartyMember) bool) (bool, error) {
	parent := a.screen.sess
	c, err := parent.beginCityBookMutation()
	if err == nil {
		err = c.coverCityParty(a.screen.in.Table)
	}
	if err != nil {
		return false, err
	}
	t := *a.screen
	t.sess = c
	if !apply(&t, &c.Carried[i]) {
		return false, nil
	}
	if err := parent.adoptCityBookMutation(c, t.in.Table); err != nil {
		return false, err
	}
	return true, nil
}

// Chance is the chance of a press in the town and of on_between_missions.
func (a townAct) Chance(percent int32) (hit, ok bool) { return a.screen.draws.chance(percent) }

func (a townAct) Units() rules.UnitSource { return a.screen.memberUnits().Open() }

func (a townAct) Spend(sum int) (int64, bool) {
	town := a.screen.sess.Town
	ok := sum == 0 || town.spend(sum)
	return int64(town.Gold()), ok
}

func (a townAct) member(unit rules.Target) (int, *mapload.PartyMember) {
	party := a.screen.sess.Carried
	i, err := shopOwnerMember(party, shopOwnerQuantity{PartyID: unit.Member, Member: int(unit.ID) - 1})
	if err != nil || unit.Party {
		return -1, nil
	}
	return i, &party[i]
}

func (a townAct) Modify(unit rules.Target, field rules.Field, amount int64) (int64, bool) {
	i, m := a.member(unit)
	if m == nil {
		return 0, false
	}
	t := a.screen
	s := t.memberValues(*m, i)
	var value, low, high int64
	var kind uint8
	switch field.Kind {
	case "skill":
		if field.Slot < 1 || field.Slot >= data.SkillSlots || field.Mage != s.Mage || m.UnitMember() {
			return 0, false
		}
		r := s.Skills[field.Slot-1]
		value, low, high = int64(r.Value), 1, int64(r.Limit)
	case "stat":
		if field.Slot < 0 || field.Slot >= len(s.Stats) || m.UnitMember() {
			return 0, false
		}
		r := s.Stats[field.Slot]
		value, low, high = int64(r.Value), 1, int64(r.Limit)
	case "hp":
		value, low, high, kind = int64(s.Hero.HP), 1, int64(s.Hero.MaxHP), 6
	case "mana":
		value, high, kind = int64(s.Hero.Mana), int64(s.MaxMana), 9
	case "gold":
		value, high = s.Gold, math.MaxInt32
	default:
		return 0, false
	}
	if amount == 0 {
		return value, true
	}
	standing := sim.LifeStanding.Holds(int64(s.Hero.HP), 0, false)
	if field.Pool() && standing {
		if amount = rules.PoolGain(value, high, amount); amount == 0 {
			return value, true
		}
	}
	if !standing || amount < math.MinInt32 || amount > math.MaxInt32 || value < low-amount || value > high-amount {
		return 0, false
	}
	want := value + amount
	switch field.Kind {
	case "gold":
		t.sess.Town.credit(amount)
	case "skill", "stat":
		ok, _ := a.change(i, func(t *townScreen, m *mapload.PartyMember) bool {
			if field.Kind == "skill" {
				lesson, _ := t.schoolLesson(field.Slot, m, int32(amount))
				if lesson.learn == nil {
					return false
				}
				lesson.teach(m)
				m.KeepTownPools(t.in.Table, s.Hero.HP, s.Hero.Mana)
				return t.memberValues(*m, i).Skills[field.Slot-1].Value == int32(want)
			}
			next, err := mapload.ChangeTownActor(*m, t.in.Table, true, func(w *sim.World, id sim.EntityID) bool {
				return w.ChangeStat(id, field.Slot, int32(amount))
			})
			if err != nil {
				return false
			}
			next.KeepTownPools(t.in.Table, s.Hero.HP, s.Hero.Mana)
			refreshDerivedPartyBook(&next, t.in.Table)
			*m = next
			return t.memberValues(next, i).Stats[field.Slot].Value == int32(want)
		})
		if !ok {
			return 0, false
		}
	default:
		e := sim.Entity{HP: s.Hero.HP, MaxHP: s.Hero.MaxHP, Mana: s.Hero.Mana, MaxMana: s.MaxMana}
		next := mapload.CloneParty([]mapload.PartyMember{*m})[0]
		if !next.ChangeTownPool(e, kind, int32(amount)) {
			return 0, false
		}
		pools := t.memberValues(next, i).Hero
		if field.Kind == "hp" && pools.HP != int32(want) || field.Kind == "mana" && pools.Mana != int32(want) {
			return 0, false
		}
		*m = next
	}
	return want, true
}

func (t *townScreen) memberShop(i int) shopController {
	shop := t.shopController
	if shop.row.goods == nil {
		shop.row = t.hostShopRow()
	}
	shop.shopMember, shop.detachedHolder = i, true
	return shop
}

func (a townAct) EnchantItem(unit rules.Target, ref rules.ItemRef, seen rules.UnitSource) bool {
	i, m := a.member(unit)
	snapshot, ok := seen.(*memberUnits)
	if !ok || m == nil || !m.MainHero() || ref.Unit != unit.ID || snapshot.Member(unit.ID) != m.ID || !ref.Worn || ref.Cell != 0 {
		return false
	}
	t := a.screen
	before := t.memberValues(*m, i)
	if !sim.LifeStanding.Holds(int64(before.Hero.HP), 0, false) {
		return false
	}
	wish := ref.Change
	ref.Change = rules.Enchantment{}
	held := snapshot.holdings(ref)
	slot := int(held.Item(ref).Place)
	if slot <= 0 || wish.Effect == 0 {
		return false
	}
	was := held.Thing(ref)
	shop := t.memberShop(i)
	done := shop.goods().act(func(n *shopController) (ui.TownAction, error) {
		now, ok := n.shopEquippedItem(i, slot)
		if !ok || mapload.CodeOf(now) != mapload.CodeOf(was) || !slices.Equal(now.Effects, was.Effects) {
			return ui.TownAction{}, shopRefusal("equipment changed")
		}
		made, _ := held.Words.Enchant(now, wish)
		if made.Empty() {
			return ui.TownAction{}, shopRefusal("cannot enchant this item")
		}
		g := n.goods()
		item, err := n.takeOffOver(g, slot, false)
		if err != nil {
			return ui.TownAction{}, err
		}
		if item.Count != 1 {
			return ui.TownAction{}, shopRefusal("cannot enchant a stack")
		}
		item.Effects, item.Price, item.LoadedWord = made.Effects, made.Price, made.LoadedWord
		if err := n.wearOver(g, slot, -1, func() (ShopItem, error) { return item, nil }); err != nil {
			return ui.TownAction{}, err
		}
		n.shopPartyMember(i).KeepTownPools(n.in.Table, before.Hero.HP, before.Hero.Mana)
		return ui.TownAction{Info: true}, nil
	})
	return done.Info
}

func (a townAct) GiveItem(unit rules.Target, name string, count uint32) (bool, error) {
	return a.changePack(unit, name, func(n *shopController, item sim.ItemInstance) error {
		if home := n.sess.partyItems(n.in.Table); home.profile.kept != nil {
			var ok bool
			if item, ok = home.profile.keptForm(item, n.in.Table); !ok {
				return shopRefusal("the town cannot keep the item")
			}
		}
		for _, stack := range sim.NewStacks(item, count, mapload.SpellGameOf(n.in.Table)) {
			if err := n.goods().putPack(shopItemFromInstance(stack.Instance(), int32(stack.Count)), true); err != nil {
				return err
			}
		}
		return n.checkPackSize()
	})
}

// TakeItem takes the lowest stack first, as a mission does.
func (a townAct) TakeItem(unit rules.Target, name string, count uint32) (bool, error) {
	words := (&memberUnits{town: a.screen, in: a.screen.in}).itemWords()
	return a.changePack(unit, name, func(n *shopController, item sim.ItemInstance) error {
		for k := 0; count != 0; {
			stacks := n.shopPackStacks()
			if k >= len(stacks) {
				return shopRefusal("the pack holds too few")
			}
			if !words.Same(&stacks[k].ItemInstance, &item) {
				k++
				continue
			}
			whole := stacks[k].Count <= count
			if _, err := n.goods().takePack(k, whole, true); err != nil {
				return err
			}
			if whole {
				count -= stacks[k].Count
			} else {
				count--
			}
		}
		return nil
	})
}

// changePack lets change put things called name into the pack of a standing
// member or take them out of it, whole or not at all.
func (a townAct) changePack(unit rules.Target, name string, change func(*shopController, sim.ItemInstance) error) (bool, error) {
	t := a.screen
	item, ok := mapload.ItemByWord(name, t.in.Table)
	if !ok {
		return false, fmt.Errorf("unknown item %q", name)
	}
	i, m := a.member(unit)
	if m == nil {
		return false, nil
	}
	before := t.memberValues(*m, i)
	if !sim.LifeStanding.Holds(int64(before.Hero.HP), 0, false) {
		return false, nil
	}
	shop := t.memberShop(i)
	kept := m.Kept != nil && m.Kept.HealthMax > 0
	done := shop.goods().act(func(n *shopController) (ui.TownAction, error) {
		n.sess.Carried[i].MaterializeHuman()
		if err := change(n, item); err != nil {
			return ui.TownAction{}, err
		}
		return ui.TownAction{Info: true}, nil
	})
	if !done.Info {
		return false, nil
	}
	if kept && (m.Kept == nil || m.Kept.HealthMax == 0) {
		m.KeepTownPools(t.in.Table, before.Hero.HP, before.Hero.Mana)
	}
	return true, nil
}

// SpawnUnit refuses: a town has no map.
func (townAct) SpawnUnit(rules.UnitName, int32, int32, rules.UnitOwnerChoice) (uint32, string, error) {
	return 0, "", rules.ErrNoMap
}

// RemoveUnit refuses: a town has no map.
func (townAct) RemoveUnit(rules.Target) (string, error) { return "", rules.ErrNoMap }

// DealDamage refuses: a town has no map.
func (townAct) DealDamage(rules.Target, rules.Harm) (int64, string, error) {
	return 0, "", rules.ErrNoMap
}

// CastSpell refuses: a town has no map.
func (townAct) CastSpell(rules.SpellCast) (string, error) { return "", rules.ErrNoMap }

func (townAct) OrderUnit(rules.Target, rules.UnitOrder) (string, error) { return "", rules.ErrNoMap }

func (townAct) SetRelation(int64, int64, rules.Relation) (string, error) { return "", rules.ErrNoMap }

func (a townAct) GiveExperience(to rules.Target, amount int64, slot int32) ([]rules.Gain, error) {
	i, m := a.member(to)
	if m == nil || amount == 0 {
		return nil, nil
	}
	t := a.screen
	s := t.memberValues(*m, i)
	if !sim.LifeStanding.Holds(int64(s.Hero.HP), 0, false) {
		return nil, nil
	}
	gains, apply, err := memberExperience(*m, t.in.Table, amount, slot)
	if err != nil || apply == nil {
		return nil, err
	}
	var next mapload.PartyMember
	_, err = a.change(i, func(t *townScreen, m *mapload.PartyMember) bool {
		apply(m)
		m.KeepTownPools(t.in.Table, s.Hero.HP, s.Hero.Mana)
		next = *m
		return true
	})
	if err != nil {
		return nil, err
	}
	u := t.memberValues(next, i).Hero
	u.ID = to.ID
	for k := range gains {
		gains[k].Unit = u
	}
	return gains, nil
}

// Defer the write so a town can apply it inside its city book mutation.
func memberExperience(m mapload.PartyMember, table *mapload.Table, amount int64, slot int32, mission ...mapload.ScriptCompiler) ([]rules.Gain, func(*mapload.PartyMember), error) {
	if m.UnitMember() {
		return nil, nil, nil
	}
	var gains []rules.Gain
	next, err := mapload.ChangeTownActor(m, table, false, func(w *sim.World, id sim.EntityID) bool {
		if len(mission) != 0 {
			e, ok := w.Entity(id)
			r := w.Rules()
			if !ok || slot <= 0 || slot >= data.SkillSlots || e.SkillXP[slot] < 0 {
				return true
			}
			amount = min(amount, int64(r.SkillXP(r.SkillCap())-e.SkillXP[slot]))
		}
		for amount > 0 {
			paid := w.GiveExperience(id, amount, slot)
			if len(paid) == 0 || paid[0].Amount <= 0 {
				break
			}
			gains = paid
			if len(mission) == 0 {
				break
			}
			amount -= paid[0].Amount
		}
		return true
	}, mission...)
	if err != nil || len(gains) == 0 {
		return nil, nil, err
	}
	if !mapload.HasSourceActor(next) && next.Carry == nil {
		return nil, nil, fmt.Errorf("missing experience for %q", m.ID)
	}
	return gains, func(p *mapload.PartyMember) {
		if mapload.HasSourceActor(next) {
			refreshDerivedPartyBook(&next, table)
			*p = next
			return
		}
		k := int(gains[0].Skill)
		setPartySkill(p, k, next.Hero.Skill[k], next.Carry.SkillXP[k], table)
		if p.Carry.NativeHistory != nil {
			p.Carry.NativeHistory = next.Carry.NativeHistory
		}
	}, nil
}
