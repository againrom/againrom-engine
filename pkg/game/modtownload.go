package game

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// modTownLoss is what a town LOAD under changed mods takes away once the town
// is restored: each item to take out of the party, and the rows that list all
// it took or lowered.
type modTownLoss struct {
	items []modLostItem
	rows  []ui.ModMismatchRow
	mods  modPresence
	kept  keptPart
}

// modLostItem is one item a member holds that the active mods no longer
// define: its city object, and the worn slot (1-based) or 0 for the pack with
// its place there.
type modLostItem struct {
	member   string
	id       sim.SavedObjectID
	slot, at int
}

// modSkillWords name the five trainable skill slots under load.mods.skill, a
// fighter's and a mage's.
var modSkillWords = [2][6]string{
	{"", "blade", "axe", "bludgeon", "pike", "shooting"},
	{"", "fire", "water", "air", "earth", "astral"},
}

// townLoss finds the holder of each lowered skill and gone item among the
// restored party, which chars bind to the document's actors in order, and the
// city object of each gone item in graph. A gone item outside the party's
// packs and worn slots refuses the load: nothing could take it away.
func (l modMarkLoad) townLoss(saved []byte, party []mapload.PartyMember, chars []sav.Character, graph *cityObjectTopology, off []modMarkPosition, table *mapload.Table) (modTownLoss, error) {
	loss := l.loss.modTownLoss
	if !l.changed {
		return loss, nil
	}
	holder := func(object int) int {
		if len(chars) != len(party) {
			return -1
		}
		return slices.IndexFunc(chars, func(c sav.Character) bool { return int(c.ArchiveIndex) == object+1 })
	}
	for _, s := range l.lowered {
		i := holder(s.Object)
		if i < 0 {
			continue
		}
		loss.skill(&party[i], s)
	}
	for h := range (campaignHeroes{party: party}).walk() {
		if err := loss.capMember(h.member(), table); err != nil {
			return loss, err
		}
	}
	var things []keptThing
	if len(l.gone)+len(l.loss.bare) != 0 {
		doc, err := sav.DecodeDocumentData(saved)
		if err != nil {
			return loss, err
		}
		type held struct {
			modMarkItem
			lost modLostItem
			i    int
		}
		var gone []held
		for _, g := range l.gone {
			lost, ok := goneModItem(&doc, g.Object, party, chars, graph)
			if !ok {
				return loss, fmt.Errorf("item object %d, which the active mods no longer define, is in no pack or worn slot of the party", g.Object)
			}
			gone = append(gone, held{g, lost, slices.IndexFunc(party, func(p mapload.PartyMember) bool { return p.ID == lost.member })})
		}
		// The document's objects follow no pack: worn things come first here.
		slices.SortStableFunc(gone, func(a, b held) int {
			slot := func(v held) int { return cmp.Or(v.lost.slot, sim.EquipSlots+1) }
			return cmp.Or(cmp.Compare(a.i, b.i), cmp.Compare(slot(a), slot(b)), cmp.Compare(a.lost.at, b.lost.at))
		})
		for _, v := range gone {
			g, lost, i := v.modMarkItem, v.lost, v.i
			loss.items = append(loss.items, lost)
			kind := ui.ModMismatchItemPack
			if lost.slot != 0 {
				kind = ui.ModMismatchItemWorn
			}
			row := ui.ModMismatchRow{Kind: kind, Who: party[i].Name, Mod: g.Mod, What: g.label()}
			if st := l.loss.things[g.Object]; loss.mods.off(g.Mod) {
				row.Fate = ui.ModFateKept
				thing := newKeptThing(keptHolder{Member: lost.member, who: party[i].Name}, g, st.ItemInstance, st.Count, lost.slot, "")
				thing.at = lost.at
				things = append(things, thing)
			}
			loss.add(row)
		}
		for _, v := range l.loss.bare {
			// What no pack or slot of the party holds is no hero's.
			if held, ok := goneModItem(&doc, v.Object, party, chars, graph); ok {
				i := slices.IndexFunc(party, func(p mapload.PartyMember) bool { return p.ID == held.member })
				v.Object, v.Member, v.who, v.Slot, v.at = 0, held.member, party[i].Name, held.slot, held.at
				things = append(things, v)
			}
		}
	}
	for _, p := range l.layers {
		if v, ok := p.bare(loss.mods); ok {
			if i := slices.IndexFunc(party, func(m mapload.PartyMember) bool { return m.ID == p.Member }); i >= 0 {
				v.Member, v.who = p.Member, party[i].Name
				things = append(things, v)
			}
		}
	}
	for _, layer := range off {
		if i := slices.IndexFunc(party, func(p mapload.PartyMember) bool { return p.ID == layer.Member }); i >= 0 {
			row, thing := layer.lost(loss.mods)
			row.Who = party[i].Name
			loss.add(row)
			if thing != nil {
				thing.Member, thing.who = layer.Member, party[i].Name
				things = append(things, *thing)
			}
		}
	}
	loss.kept.Things = keptUnion(things, loss.kept.Things)
	for _, row := range slices.Concat(l.records, l.dropped) {
		loss.add(row)
	}
	return loss, nil
}

func (loss *modTownLoss) add(row ui.ModMismatchRow) {
	if !slices.Contains(loss.rows, row) {
		loss.rows = append(loss.rows, row)
	}
}

// townRows gives every holder of rows the name the town's character pane
// shows. A row without one is the starting hero's: only his name may be no part
// of a town save, or of the pack one of the second game has apart from him.
func (in *InstallResources) townRows(rows []ui.ModMismatchRow, party []mapload.PartyMember, selector int) []ui.ModMismatchRow {
	holder := func(row ui.ModMismatchRow) int {
		return slices.IndexFunc(party, func(p mapload.PartyMember) bool {
			return row.Who != "" && p.Name == row.Who || row.Who == "" && p.StartingHero
		})
	}
	rows = rowsByHolder(rows, func(row ui.ModMismatchRow) int {
		if i := holder(row); i >= 0 && row.Kind != ui.ModMismatchGround {
			return i
		}
		return len(party)
	})
	var out []ui.ModMismatchRow
	for _, row := range rows {
		if namesHolder(row.Kind) {
			if i := holder(row); i >= 0 {
				row.Who, _ = ui.DisplayName(ui.InspectionUnit, party[i].Name, int(party[i].Class), &in.Words)
			}
			row.Who = cmp.Or(strings.TrimSpace(asciiLabel([]byte(row.Who), selector)), missionWords(selector).Text("load.mods.unit"))
		}
		if !slices.Contains(out, row) {
			out = append(out, row)
		}
	}
	return out
}

// lost is the row of a worn thing whose position is gone, and the thing where
// its mod is off: the item of a mod that is on goes to the pack.
func (p modMarkPosition) lost(mods modPresence) (ui.ModMismatchRow, *keptThing) {
	row := lostLayer("", p.Mod, p.label())
	if _, held := p.now(mods.items); held || !mods.off(p.Mod) {
		return row, nil
	}
	row.Kind, row.Fate = ui.ModMismatchItemWorn, ui.ModFateKept
	thing := newKeptThing(keptHolder{}, p.modMarkItem, p.Position.Item, 1, 0, p.Position.Key)
	thing.Marked = p.Marked
	return row, &thing
}

func (p modMarkPosition) bare(mods modPresence) (keptThing, bool) {
	return bareThing(keptHolder{}, p.modMarkItem, mods, 1, 0, p.Position.Key)
}

func lostLayer(who, modID, key string) ui.ModMismatchRow {
	return ui.ModMismatchRow{Kind: ui.ModMismatchLayer, Who: who, Mod: modID, What: key}
}

func (loss *modTownLoss) skill(p *mapload.PartyMember, s modLoweredSkill) {
	mage := 0
	if p.Mage {
		mage = 1
	}
	loss.add(ui.ModMismatchRow{Kind: ui.ModMismatchSkill, Who: p.Name, What: modSkillWords[mage][s.Slot],
		Saved: strconv.Itoa(int(s.Saved)), Current: strconv.Itoa(int(s.Now))})
}

// Cap training missing from the mark. Keep equipment bonuses.
func (loss *modTownLoss) capMember(p *mapload.PartyMember, table *mapload.Table) error {
	trained, source := mapload.SourceSkills(*p)
	if !source {
		if mapload.HasSourceActor(*p) {
			return nil
		}
		trained = p.Hero.Skill
	}
	limit := mapload.TableRules(table).SkillCap()
	for slot := 1; slot < len(trained); slot++ {
		level := trained[slot]
		if level <= limit {
			continue
		}
		if err := setMemberSkill(p, slot, p.Hero.Skill[slot]-(level-limit), table); err != nil {
			return fmt.Errorf("member %q, skill %d: %w", p.Name, slot, err)
		}
		loss.skill(p, modLoweredSkill{Slot: slot, Saved: level, Now: limit})
	}
	return nil
}

// pruneUndeclaredMissions drops from a town save's campaign projection each
// mission the active campaign no longer declares: a retained child, and an
// inn, school or shop candidate. A selection of a dropped child falls to the
// main mission. Only a mod mission can vanish, as the base is the same; a
// main mission that vanished still refuses the load. It answers the dropped
// numbers in order, each once.
func pruneUndeclaredMissions(c Campaign, in *sav.CampaignProjection) []int {
	declared := func(n int) bool {
		return containsMission(c.Main, n) || containsMission(c.Side, n) || containsMission(c.Offered, n)
	}
	var dropped []int
	drop := func(n int) {
		if !slices.Contains(dropped, n) {
			dropped = append(dropped, n)
		}
	}
	in.Children = slices.DeleteFunc(slices.Clone(in.Children), func(r sav.CampaignRecord) bool {
		n := int(r.Mission)
		if n <= 0 || declared(n) {
			return false
		}
		drop(n)
		return true
	})
	if n := int(in.SelectedMission); n > 0 && n != int(in.Main.Mission) && slices.Contains(dropped, n) {
		in.SelectedMission = in.Main.Mission
	}
	dropCandidates(in, func(n int) bool {
		if declared(n) {
			return false
		}
		drop(n)
		return true
	})
	return dropped
}

// standInMain puts a campaign whose main mission no mod declares now at the
// next declared one, else at the last before it, and names the change.
func standInMain(c Campaign, in *sav.CampaignProjection) []ui.ModMismatchRow {
	was := int(in.Main.Mission)
	if was == 0 || len(c.Main) == 0 || containsMission(c.Main, was) {
		return nil
	}
	now := 0
	for _, n := range c.Main {
		if n > was && (now < was || n < now) || n < was && now < was && n > now {
			now = n
		}
	}
	if int(in.SelectedMission) == was {
		in.SelectedMission = uint32(now)
	}
	in.Main.Mission = uint32(now)
	return []ui.ModMismatchRow{{Kind: ui.ModMismatchMain, What: strconv.Itoa(was), Current: strconv.Itoa(now)}}
}

// dropCandidates drops from the inn, school and shop lists of in each
// mission gone reports, an inn row together with its NPC.
func dropCandidates(in *sav.CampaignProjection, gone func(n int) bool) {
	candidates := func(values []uint16) []uint16 {
		return slices.DeleteFunc(slices.Clone(values), func(v uint16) bool { return v != 0 && gone(int(v)) })
	}
	var npcs, missions []uint16
	for i := range max(len(in.InnNPC), len(in.InnMission)) {
		if i < len(in.InnMission) {
			v := in.InnMission[i]
			if v != 0 && gone(int(v)) {
				continue
			}
			missions = append(missions, v)
		}
		if i < len(in.InnNPC) {
			npcs = append(npcs, in.InnNPC[i])
		}
	}
	in.InnNPC, in.InnMission = npcs, missions
	in.TCMission, in.ShopMission = candidates(in.TCMission), candidates(in.ShopMission)
}

// spentOffer reports that no building can hand out mission n of the campaign
// any more while it stands on main mission main: n is won or aged out, so it
// has no live record, and it is no later main mission. A mod's second place
// for a mission still names it after its win. The town's shelves, the writer
// and the loader share this one rule.
func (c Campaign) spentOffer(n, main int, live bool) bool {
	later := n > main && n%mainMissionStride == 0 && containsMission(c.Main, n)
	return c.holds(n) && n != main && !later && !live
}

// dropSpentOffers drops each spent offer from the building lists of in, so a
// save written with one opens.
func dropSpentOffers(c Campaign, in *sav.CampaignProjection) {
	dropCandidates(in, func(n int) bool {
		return c.spentOffer(n, int(in.Main.Mission),
			slices.ContainsFunc(in.Children, func(r sav.CampaignRecord) bool { return int(r.Mission) == n }))
	})
}

// pruneUndeclaredPlaces is pruneUndeclaredMissions for a bank campaign's
// places: it drops each mission that neither the catalogue nor a row of the
// active mods holds, so the next save fits SAV again.
func (c *secondCampaign) pruneUndeclaredPlaces(missions mod.MissionData) (dropped []int) {
	if c == nil {
		return nil
	}
	c.available = slices.DeleteFunc(c.available, func(l partyPlace) bool {
		gone := l.kind == placeMission && secondCatalogAt(currentSecondLocation{l.kind, l.id}) < 0 && newMissionIdentity(l.id, nil, missions).row() == nil
		if gone {
			dropped = append(dropped, l.id)
		}
		return gone
	})
	return dropped
}

// droppedMissionRows lists the dropped campaign missions.
func droppedMissionRows(dropped []int) []ui.ModMismatchRow {
	var rows []ui.ModMismatchRow
	for _, n := range dropped {
		rows = append(rows, ui.ModMismatchRow{Kind: ui.ModMismatchMission, What: strconv.Itoa(n)})
	}
	return rows
}

// adoptChangedGuests holds a town save's guest records to the missions the
// changed mods declare: a record whose mission is still declared takes the
// number it has now, and one whose mission is gone is dropped and listed.
// The session no longer waits for a guest when none is left.
func adoptChangedGuests(s *currentSessionData, mods mapload.ModContext) []ui.ModMismatchRow {
	if s == nil {
		return nil
	}
	var rows []ui.ModMismatchRow
	for at, depth := &s.Guest, 0; *at != nil && depth < maxReadGuests; depth++ {
		r := *at
		m, ok := mods.Missions.Find(r.Mod, r.Key)
		if !ok {
			rows = append(rows, ui.ModMismatchRow{Kind: ui.ModMismatchGuest, Mod: r.Mod, What: strconv.Itoa(r.Number)})
			*at = r.Previous
			continue
		}
		r.Number = m.Number
		at = &r.Previous
	}
	if s.Guest == nil {
		s.GuestWaiting = false
	}
	return rows
}

// goneModItem is the party place of a document item object: the member whose
// actor holds it in Inventory or a worn slot, and its city object there.
func goneModItem(doc *sav.DocumentData, object int, party []mapload.PartyMember, chars []sav.Character, graph *cityObjectTopology) (modLostItem, bool) {
	if graph == nil || len(chars) != len(party) {
		return modLostItem{}, false
	}
	ref := archiveIndex(object + 1)
	for i, c := range chars {
		at := int(c.ArchiveIndex) - 1
		if at < 0 || at >= len(doc.Objects) {
			continue
		}
		root, err := cityMutationParty(graph, party[i].ID)
		if err != nil {
			continue
		}
		r := &doc.Objects[at]
		pack, _, err := cityTopologyRefs(r, "Inventory")
		if k := slices.Index(pack, ref); err == nil && k >= 0 && k < len(root.Pack) {
			return modLostItem{member: party[i].ID, id: root.Pack[k], at: k}, true
		}
		equipment, err := readSavEquipment(r, cityTopologyEquipment, func(field string) ([]archiveIndex, bool, error) { return cityTopologyRefs(r, field) })
		if err != nil {
			continue
		}
		for s, held := range sim.Worn(&equipment.Refs) {
			if held == ref {
				return modLostItem{member: party[i].ID, id: root.Worn[s], slot: s + 1}, true
			}
		}
	}
	return modLostItem{}, false
}

// takeModLoss takes each lost item out of the restored session s through the
// town's own item operations, as the shop room runs them for the member who
// holds it: a pack unit leaves as a use takes it, a worn item comes off
// without a pack and its slot stays empty.
func (f *FrontEnd) takeModLoss(s *CampaignSession, loss modTownLoss) error {
	if len(loss.items) == 0 {
		return nil
	}
	in := f.InstallResources
	t := detachedShop(s, &in)
	t.detachedHolder = true
	for _, lost := range loss.items {
		i := slices.IndexFunc(s.Carried, func(p mapload.PartyMember) bool { return p.ID == lost.member })
		t.shopMember = i
		if i < 0 || t.shopMemberIndex() != i {
			return fmt.Errorf("a removed item's holder %q is not a member the town serves", lost.member)
		}
		var err error
		action := t.withCityShopMutation(func(n *shopController) (ui.TownAction, error) {
			err = n.takeModLostItem(lost)
			return ui.TownAction{}, err
		})
		if err != nil {
			return err
		}
		if action.Msg != "" {
			return errors.New(action.Msg)
		}
	}
	return nil
}

// takeModLostItem takes one lost item off its holder, the shown member.
func (t *shopController) takeModLostItem(lost modLostItem) error {
	root, err := cityMutationParty(t.sess.Town.cityObjects, lost.member)
	if err != nil {
		return err
	}
	if lost.slot == 0 {
		k := slices.Index(root.Pack, lost.id)
		if k < 0 {
			return fmt.Errorf("a removed item is no longer in %q's pack", lost.member)
		}
		_, err := t.cityShopTakePack(k, true, true)
		return err
	}
	if root.Worn[lost.slot-1] != lost.id {
		return fmt.Errorf("a removed item is no longer worn by %q", lost.member)
	}
	if !t.shopWears(lost.slot) {
		return fmt.Errorf("a removed item's slot of %q is empty", lost.member)
	}
	_, err = t.takeOffOver(cityGoods{t}, lost.slot, false)
	return err
}
