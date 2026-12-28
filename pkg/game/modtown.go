package game

import (
	"maps"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/modui"
	"againrom/pkg/rules"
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

func (t *townScreen) campaignValues(member string) []int32 {
	r := mapload.TableRules(t.in.Table)
	fields := r.LiveFields()
	values := make([]int32, len(fields))
	for i, field := range fields {
		values[i] = field.Default
	}
	for mod, rows := range t.sess.Town.liveEntry {
		for _, row := range rows {
			if row.Member != "" && row.Member != member {
				continue
			}
			if i, n, ok := entryField(r, mod, row); ok {
				values[i] = n
			}
		}
	}
	return values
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
	i, member := t.modMember()
	if !hero || i < 0 {
		return 0, modui.Snapshot{Live: t.campaignValues("")}
	}
	m := t.sess.Carried[i]
	in := t.in
	card := partyPanelSubject(m, in.Table, in.Words)
	unit := rules.Unit{ID: uint32(i + 1), HP: int32(card.HP), MaxHP: int32(card.MaxHP), Mana: int32(card.Mana)}
	shop := t.shopController
	shop.shopMember = i
	start := func() (data.ItemCode, bool) { return shop.shopWeaponFallbackCode(i) }
	subject := in.composeMemberFace(&m, unit.ID, start, 0, 0)
	subject.SlotInfo = in.wornItemLines(m, start)
	subject.Extra = in.positionCells(m, shop.shopItemIcon)
	home := t.sess.partyItems(in.Table)
	stacks := cityMemberStacks(m, in.Table)
	if c := home.departure(); c != nil && !home.departedTown() && len(c.party) != 0 {
		stacks = shop.shopPackStacks()
	}
	var src entrySource
	if in.Archives != nil {
		src = in.Archives.Containers
	}
	fillInventoryPack(&subject, src, in.Table, stacks, shop.shopIcons(), func(data.ItemCode) bool { return false })
	subject.PackInfo = packInfoLines(stacks, in.Table, in.Words)
	gold := int64(t.sess.Town.Gold())
	appendInventoryGold(&subject, gold, loadInventoryGoldIcon(src), purseInfo(nil, in.Words, gold))
	book, _ := shop.townBookEntries(t.sess.Carried)
	g := modGear{text: headlessText(in.textSelector())}
	gear := &modui.Gear{Figure: subject.Figure, Items: g.gearItems(subject), Book: g.bookCells(book)}
	return 0, modui.Snapshot{Hero: unit, HasHero: true, Mage: m.Mage, Gear: gear, Live: t.campaignValues(member)}
}

func (t *townScreen) TownModOptions(hero bool, actor uint32) []ui.LiveOption {
	place := t.ModPlace()
	if place == "" {
		return nil
	}
	if v := t.visit; v != nil {
		return v.live.liveOptions(hero, actor, func() bool { return t.visit == v && t.ModPlace() == place })
	}
	var member string
	if hero {
		i, id := t.modMember()
		if i < 0 || id == "" || uint32(i+1) != actor {
			return nil
		}
		member = id
	}
	town := t.sess.Town
	values := t.campaignValues(member)
	var out []ui.LiveOption
	for i, s := range mapload.TableRules(t.in.Table).LiveFields() {
		if s.Hero != hero {
			continue
		}
		row := liveOption(s, values[i])
		if !s.RuleOnly {
			row.Set = func(n int) {
				if n < int(s.Min) || n > int(s.Max) || t.ModPlace() != place || t.sess.Town != town || t.visit != nil {
					return
				}
				if _, id := t.modMember(); hero && id != member {
					return
				}
				town.setCampaignValue(member, s, int32(n))
			}
		}
		out = append(out, row)
	}
	return out
}

func (t *Town) setCampaignValue(member string, s rules.LiveField, n int32) {
	row := partySetting{Member: member, SettingRecord: liveRecord(s, n)}
	rows := slices.Clone(t.liveEntry[s.Mod])
	i, found := slices.BinarySearchFunc(rows, row, compareEntry)
	switch {
	case n == s.Default && !found:
		return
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
}
