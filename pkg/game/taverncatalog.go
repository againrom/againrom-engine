package game

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/herokind"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/town"
)

// A first-game tavern row's layer 0 is the scenario's InnNPC and InnMission
// pairs, walking the shorter array, and a shop's and a school's row the
// positive elements of ShopMission and TCMission (REG-SCN-064). An unlayered
// book states no rows and each chapter reads its own lists.

// chapter is chapter n's offer data, its tavern pairs and its shop and
// school lists from the catalog's rows through the one offer builder. The
// lists hold every row of the chapter whatever is won; shows asks that.
func (c Campaign) chapter(n int) Chapter {
	return c.chapterFor(n, nil)
}

func (c Campaign) chapterFor(n int, audience *offerAudience) Chapter {
	ch := c.Chapters[n]
	if _, ok := c.Towns.tavernRows(); !ok {
		return ch
	}
	ch.InnNPC, ch.Inn, ch.Shop, ch.School = nil, nil, nil, nil
	for _, o := range c.chapterOffers(n, audience) {
		switch o.place {
		case town.PlaceShop:
			ch.Shop = append(ch.Shop, o.topic)
		case town.PlaceSchool:
			ch.School = append(ch.School, o.topic)
		default:
			ch.InnNPC = append(ch.InnNPC, o.npc)
			ch.Inn = append(ch.Inn, o.topic)
		}
	}
	return ch
}

// chapterOffers are chapter n's offers from the catalog's row book, none
// when the book states no rows.
func (c Campaign) chapterOffers(n int, audience *offerAudience) []innOffer {
	rows, ok := c.Towns.tavernRows()
	if !ok {
		return nil
	}
	at := stageCensus(n)
	at.audience = audience
	return innOffers(rows, at)
}

// offerPlaces are the row places of the three buildings and offerBuildings
// their inverse.
var (
	offerPlaces    = map[TownBuilding]string{TownTavern: "", TownShop: town.PlaceShop, TownSchool: town.PlaceSchool}
	offerBuildings = map[string]TownBuilding{town.PlaceShop: TownShop, town.PlaceSchool: TownSchool}
)

// offerFace is the NPC record that speaks for row r: its own record, else
// the face of the shop or school whose line it is.
func offerFace(r town.OfferRow) int {
	if b, ok := offerBuildings[r.Place]; ok {
		return buildingFace(b)
	}
	return r.NPC
}

// chapterRow is the catalog row behind an element of building b's list in
// chapter n: the tavern's by its NPC record, a shop's or a school's by its
// mission. No layer, or no such row, answers false.
func (t *Town) chapterRow(n int, b TownBuilding, npc, mission int) (town.OfferRow, bool) {
	rows, _ := t.camp.Towns.tavernRows()
	return chapterRowIn(rows, n, b, npc, mission, func(next, held town.OfferRow) bool {
		if b != TownTavern {
			return next.Town == t.townID()
		}
		return t.shows(next) && (next.Order < held.Order || !t.shows(held))
	})
}

// chapterRowIn is chapterRow over the rows given. An NPC record with
// several tavern rows in the chapter answers the row of mission, else its
// first.
func chapterRowIn(rows []town.OfferRow, n int, b TownBuilding, npc, mission int, prefer func(next, held town.OfferRow) bool) (town.OfferRow, bool) {
	at := stageCensus(n)
	var chosen town.OfferRow
	found, exact := false, false
	for _, r := range rows {
		if r.Place != offerPlaces[b] || !at.admits(r) {
			continue
		}
		if b != TownTavern {
			if r.Topic == mission && (!found || prefer(r, chosen)) {
				chosen, found = r, true
			}
			continue
		}
		if r.NPC != npc {
			continue
		}
		if r.Topic == mission && (!exact || prefer(r, chosen)) {
			chosen, found, exact = r, true, true
		} else if !found {
			chosen, found = r, true
		}
	}
	return chosen, found
}

// shows reports whether the chosen row in the live chapter is still on
// offer now: the row's test over what the campaign has won and the mod
// globals it holds; a once row that has played is not.
func (t *Town) shows(r town.OfferRow) bool {
	return t.offerState().admits(r)
}

// offerState is the live chapter as the conditions of its rows read it.
func (t *Town) offerState() innState {
	at := t.stageState()
	at.every = true
	return at
}

// stageState is the state the town's offer rows are admitted over: the
// party's town, the live chapter, the won missions, the mod globals and the
// party.
func (t *Town) stageState() innState {
	if t == nil {
		return innState{}
	}
	at := innState{town: t.townID(), stage: t.ChapterData().Mission, won: t.Done, globals: t.camp.Towns.globalsOver(t.globals),
		heard: t.heardIn(town.TavernTable)}
	if t.audience != nil {
		at.audience = t.audience()
	}
	return at
}

// tavernTalker is the record that speaks for the live chapter's tavern row
// of npc: the mod speaker record the row names, else npc itself.
func (t *Town) tavernTalker(npc, mission int) int {
	if t == nil {
		return npc
	}
	if r, ok := t.chapterRow(t.ChapterData().Mission, TownTavern, npc, mission); ok && r.Speaker != 0 {
		return r.Speaker
	}
	return npc
}

// bindAudience lets the session's town read the party for its rows'
// companion and hero conditions, and the second game's campaign its session.
// A LOAD on a mission shows no town, and the hires settle at its end in the
// Town the campaign finds here.
func (s *CampaignSession) bindAudience() {
	if s.Town != nil {
		s.Town.audience = s.offerAudience
	}
	if c := secondOf(s); c != nil {
		c.campaign = s
	}
}

// heroCampaign is campaign c as the session's starting hero plays it
// (forHero): the hero the town's offer rows are tested on.
func (s *CampaignSession) heroCampaign(c Campaign) Campaign {
	if len(c.Links) == 0 {
		return c
	}
	return c.forHero(s.startingHero())
}

// startingHero is the kind of hero the session's campaign is played with. Until
// the first win brings a party home, only the live mission holds it.
func (s *CampaignSession) startingHero() herokind.Kind {
	party := s.Carried
	if len(party) == 0 {
		party = s.liveParty
	}
	return campaignHero(s.Town.missionIdentity(0, mod.MissionData{}).record, party)
}

// startingHero is the kind of hero the captured campaign is played with.
func (s Snapshot) startingHero() herokind.Kind { return campaignHero(s.guest, s.Party) }

// campaignHero is the kind of party's starting hero, or, while a guest party
// plays, of the hero who waits for it.
func campaignHero(guest *guestMission, party []mapload.PartyMember) herokind.Kind {
	if guest != nil && guest.stash != nil {
		party = guest.heroParty(party)
	}
	return mapload.StartingHeroKind(mapload.HeroHold{Party: party})
}

// campaign is the town's campaign as the starting hero of the party bound to
// it plays it; the campaign itself while no party is bound.
func (t *Town) campaign() Campaign {
	if t.audience == nil || len(t.camp.Links) == 0 {
		return t.camp
	}
	return t.camp.forHero(t.audience().hero)
}

func (s *CampaignSession) offerAudience() *offerAudience {
	return &offerAudience{hero: s.startingHero(), campaign: s}
}

func (b *townBook) offerTable() town.OfferTable {
	if c := b.entries(); c != nil && c.OfferTable != "" {
		return c.OfferTable
	}
	return town.TavernTable
}

// tavernRows are the tavern rows a layer stated, and whether one did.
func (b *townBook) tavernRows() ([]town.OfferRow, bool) {
	if b == nil || b.catalog == nil || b.catalog.OfferTable != town.TavernTable || b.catalog.Offers == nil {
		return nil, false
	}
	return b.catalog.Offers, true
}

// scenarioTavern is layer 0 of the tavern rows in chapter and file order,
// each in the first town offering its mission, else town 1; after a
// chapter's talks come its shop's and its school's rows, one for each
// positive mission of the list, a repeated one once.
func scenarioTavern(c Campaign, towns []town.Entry) []town.OfferRow {
	chapters := make([]int, 0, len(c.Chapters))
	for n := range c.Chapters {
		chapters = append(chapters, n)
	}
	slices.Sort(chapters)
	out := []town.OfferRow{}
	for _, n := range chapters {
		ch := c.Chapters[n]
		home := func(mission int) int {
			if j := slices.IndexFunc(towns, func(e town.Entry) bool { return townOffersMission(e, towns, mission) }); j >= 0 {
				return towns[j].ID
			}
			return chapterTown
		}
		for i := range min(len(ch.InnNPC), len(ch.Inn)) {
			out = append(out, town.ChapterOffer(home(ch.Inn[i]), n, ch.InnNPC[i], ch.Inn[i]))
		}
		for _, list := range []struct {
			place    string
			missions []int
		}{{town.PlaceShop, ch.Shop}, {town.PlaceSchool, ch.School}} {
			for i, m := range list.missions {
				if m > 0 && !slices.Contains(list.missions[:i], m) {
					row := town.ChapterOffer(home(m), n, 0, m)
					row.Place = list.place
					out = append(out, row)
				}
			}
		}
	}
	return out
}

// offerRules judge a row a mod adds or changes; a nil answer skips its
// check. missions names where mission looks; talk answers where the row's
// talk text stands and whether it is held; stages are the stages a row
// that stands from n on is offered at.
type offerRules struct {
	stage    func(n int) bool
	stages   func(n int) []int
	mission  func(n int) bool
	missions string
	offers   func(id, n int) bool
	npc      func(n int) bool
	talk     func(r town.OfferRow) (string, bool)
	declares func(modID string, id int32) bool
	// member is the registry key of a character key of the catalog.
	member func(key string) (string, bool)
	// dialogues are the mods' dialogue folders the rows' talks name.
	dialogues map[string]map[string][]byte
	// joins are the companion joins that wait for a row's talk.
	joins []mod.CompanionJoin
}

// pages are the pages the dialogue talk can show; none where a row names none
// and plays the install's text.
func (rules offerRules) pages(talk town.TalkDialogue) ([]mod.DialogueNode, error) {
	if talk.Name == "" {
		return nil, nil
	}
	d, err := mod.NamedDialogue(mod.ModDialogs, rules.dialogues[talk.Mod], mod.PageRef{Key: "talk", Name: talk.Name})
	if err != nil {
		return nil, err
	}
	return d.Shown(), nil
}

// checkReplies refuses by bad a reply of the pages of talk that takes a mission
// where gives is false, or names what rules do not hold.
func (rules offerRules) checkReplies(pages []mod.DialogueNode, talk town.TalkDialogue, gives bool, bad func(format string, args ...any) error) error {
	var when []town.OfferCondition
	for _, page := range pages {
		for _, reply := range page.Replies {
			if reply.Take && !gives {
				return bad("a reply of talk %q takes a mission, and the row gives none", talk.Name)
			}
			for _, g := range reply.Set {
				if rules.declares != nil && !rules.declares(talk.Mod, g.ID) {
					return bad("global %d is not a global mod %q declares", g.ID, talk.Mod)
				}
			}
			for _, c := range reply.When {
				when = append(when, replyCondition(c, talk.Mod, rules.member))
			}
		}
	}
	return rules.checkConditions(when, bad)
}

// conditionMember is the registry key of a companion condition's character
// key: member's answer, else an install character's ("npc<N>").
func conditionMember(key string, member func(string) (string, bool)) (string, bool) {
	if member != nil {
		return member(key)
	}
	if n, err := strconv.Atoi(strings.TrimPrefix(key, "npc")); err == nil && n > 0 && strings.HasPrefix(key, "npc") {
		return companionKey(n), true
	}
	return "", false
}

// offerRulesFor are table's rules: a tavern row's by the scenario and its
// inn talk file, an inn row's by the world map and the town text.
func offerRulesFor(table town.OfferTable, c Campaign, towns []town.Entry, in modTownInstall) offerRules {
	r := offerRules{npc: in.NPC, member: in.Character}
	if in.Globals != nil {
		r.declares = in.Globals.Declares
	}
	switch table {
	case town.TavernTable:
		r.stage = func(n int) bool { return containsMission(c.Main, n) }
		r.stages = func(n int) []int {
			return slices.DeleteFunc(slices.Sorted(slices.Values(c.Main)), func(m int) bool { return m < n })
		}
		r.mission = func(n int) bool { return containsMission(c.Main, n) || containsMission(c.Side, n) }
		r.missions = "a mission section of the campaign"
		r.offers = func(id, n int) bool {
			e := slices.IndexFunc(towns, func(e town.Entry) bool { return e.ID == id })
			return e >= 0 && townOffersMission(towns[e], towns, n)
		}
		if in.Text != nil {
			r.talk = func(o town.OfferRow) (string, bool) {
				if o.Place != "" || o.Talk.Name != "" {
					return "", true
				}
				at := []int{o.Chapter()}
				if o.Topic == 0 && len(o.Stages) == 0 {
					at = r.stages(o.From)
				}
				for _, n := range at {
					if path, _ := tavernTalkTextPath(o.NPC, o.Topic, n); !in.Text(path) {
						return path, false
					}
				}
				return "", true
			}
		}
	case town.InnTable:
		r.mission, r.missions = in.Mission, "a mission record of the world map"
		if in.Talk != nil {
			r.talk = func(o town.OfferRow) (string, bool) {
				key := secondTalkKey(o.NPC, o.Topic)
				return "section " + key + " of " + secondTownText, o.Talk.Name != "" || in.Talk(key)
			}
		}
	}
	return r
}

// joinsAt reports that a companion waits for the talk of row r of table, to
// come at its take reply: at a tavern the talker names the talk, at an inn the
// talker and the topic.
func (rules offerRules) joinsAt(r town.OfferRow, table town.OfferTable) bool {
	return r.Place == "" && slices.ContainsFunc(rules.joins, func(j mod.CompanionJoin) bool {
		if j.Talk != r.NPC {
			return false
		}
		if table == town.TavernTable {
			return j.Building == mod.BuildingTavern && stageCensus(j.Chapter).admits(r)
		}
		return j.Building == mod.BuildingInn && j.Topic == r.Topic
	})
}

// check judges row r of table.
func (rules offerRules) check(r town.OfferRow, table town.OfferTable) error {
	k := table.Key(r)
	bad := func(format string, args ...any) error {
		return town.OfferErrorf(k, "%s row %v: "+format, append([]any{k.Table, k}, args...)...)
	}
	if rules.stage != nil && !rules.stage(r.Chapter()) {
		return bad("chapter %d is not a main mission of the campaign", r.Chapter())
	}
	if r.Kind == town.OfferMission {
		if table == town.InnTable && r.Lasts > 0 && r.Topic%mainMissionStride == 0 {
			return bad("lasts %d is stated on mission %d, whose win moves the campaign on; without it the player could never go on. Write lasts = 0 or leave lasts out", r.Lasts, r.Topic)
		}
		if rules.mission != nil && !rules.mission(r.Topic) {
			return bad("mission %d is not %s", r.Topic, rules.missions)
		}
		if rules.offers != nil && !rules.offers(r.Town, r.Topic) {
			return bad("town %d does not offer mission %d", r.Town, r.Topic)
		}
	}
	// A shop or school row names no NPC record: its building's own face
	// speaks there.
	if rules.npc != nil && r.Place == "" && !rules.npc(r.NPC) {
		return bad("npc %d is not a record of the install's NPC table", r.NPC)
	}
	// A dialogue that does not read is refused where the rows are read.
	pages, _ := rules.pages(r.Talk)
	if err := rules.checkReplies(pages, r.Talk, r.Kind == town.OfferMission || rules.joinsAt(r, table), bad); err != nil {
		return err
	}
	if err := rules.checkConditions(r.When, bad); err != nil {
		return err
	}
	if rules.talk != nil {
		if where, ok := rules.talk(r); !ok {
			return bad("its talk text %s is neither in the install nor served by a loaded mod", where)
		}
	}
	return nil
}

// checkConditions refuses by bad a condition on what rules do not hold.
func (rules offerRules) checkConditions(when []town.OfferCondition, bad func(format string, args ...any) error) error {
	for _, c := range when {
		names := "when names won mission"
		if c.Form == town.FormWon {
			names = "won names mission"
		}
		switch g := c.Global; {
		case g.Set() && rules.declares != nil && !rules.declares(g.Mod, g.ID):
			return bad("global %d is not a global mod %q declares", g.ID, g.Mod)
		case c.Won != 0 && rules.mission != nil && !rules.mission(c.Won):
			return bad("%s %d, which is not %s", names, c.Won, rules.missions)
		case c.Chapter != 0 && rules.stage != nil && !rules.stage(c.Chapter):
			return bad("when names chapter %d, which is not a main mission of the campaign", c.Chapter)
		}
		if _, ok := conditionMember(c.Companion, rules.member); c.Companion != "" && !ok {
			return bad("when names companion %q, which is not a character of the catalog", c.Companion)
		}
	}
	return nil
}

// baseOffers is layer 0 of b's offer rows: the catalog's own, else the
// scenario's of campaign c; nil with no book.
func (b *townBook) baseOffers(c Campaign) []town.OfferRow {
	switch {
	case b == nil || b.catalog == nil:
		return nil
	case b.catalog.Offers != nil:
		return b.catalog.Offers
	}
	return scenarioTavern(c, b.chapterTowns())
}

// innVisits are the inns the campaign over book b can visit, by stage. before
// is where it stands when a mission plays (modTownInstall.Before).
func innVisits(b *townBook, before func(n int) int) []innState {
	var visits []innState
	c := newSecondCampaign()
	c.bindRows(b)
	for !c.ended() {
		stage := int(c.bank[768])
		for _, p := range c.destinations() {
			if p.kind == placeTown {
				visits = append(visits, b.innAt(p.id, stage))
			}
		}
		next := stage + mainMissionStride
		c = secondCampaignAt(next, next)
		c.passTowns(b, next, before)
	}
	return visits
}

// layerOffers merges the mods' offer records over book's rows, or the
// scenario's when it states none, judging each mod's result: the catalog's
// row bounds, the bank and offerRules for each added or changed row.
func layerOffers(book *townBook, d mod.TownData, c Campaign, in modTownInstall) ([]mod.Override, error) {
	table := book.catalog.OfferTable
	if in.Globals != nil {
		book.globals = *in.Globals
	}
	towns := book.chapterTowns()
	rules := offerRulesFor(table, c, towns, in)
	rules.joins = in.Joins.Joins
	offers, err := layerGoods(book, d.Offers, rules, in)
	if err != nil {
		return nil, err
	}
	d.Offers = offers
	offers, priced, err := layerHires(book, d, c, in)
	if err != nil {
		return nil, err
	}
	d.Offers = offers
	for _, r := range d.Offers {
		if r.Table.Catalog() != table {
			return nil, r.Errorf("catalog %s takes [[%s]] offer rows, not [[%s]] ones", book.catalog.Catalog, table, r.Table)
		}
	}
	base := book.baseOffers(c)
	rules.dialogues = d.Dialogues
	if err := rules.checkHireTalks(book); err != nil {
		return nil, err
	}
	key := table.Key
	var same map[string]string
	if table == town.InnTable {
		same = map[string]string{"from": "stages"}
	}
	patches := make([]mod.Patch[town.OfferKey, town.OfferRow], 0, len(d.Offers))
	for _, r := range d.Offers {
		apply := func(row *town.OfferRow) {
			replaceHeroGate(row, r)
			r.Apply(row)
		}
		patches = append(patches, mod.Patch[town.OfferKey, town.OfferRow]{Source: r.Source, Key: r.Key(), Fields: mod.OneName(r.Fields, same), Off: r.Off, Apply: apply})
	}
	layer0 := map[town.OfferKey]town.OfferRow{}
	for _, r := range base {
		layer0[key(r)] = r
	}
	check := func(modID string, l *mod.Layered[town.OfferKey, town.OfferRow]) error {
		cat := *book.catalog
		cat.Offers = l.Records
		err := cat.Validate()
		if err == nil {
			err = checkOfferRows(cat.Offers, table)
		}
		for i := 0; err == nil && i < len(l.Records); i++ {
			r := l.Records[i]
			if prior, ok := layer0[key(r)]; ok && prior.Equal(r) {
				continue
			}
			err = rules.check(r, table)
		}
		for i := 0; err == nil && i < len(in.Joins.Joins); i++ {
			err = checkJoinTalk(in.Joins.Joins[i], d, modID, table, l.Records)
		}
		if err == nil {
			return nil
		}
		src := d.First()
		if i := slices.IndexFunc(d.Offers, func(r mod.OfferRecord) bool { return r.Mod == modID }); i >= 0 {
			src = d.Offers[i].Source
		}
		var oe *town.OfferError
		if errors.As(err, &oe) {
			if named, ok := l.Named[oe.Row]; ok {
				src = named
			}
		}
		return src.Errorf("%v", err)
	}
	l, err := mod.Merge(fmt.Sprintf("%s row", table), base, key, patches, d.Order, check)
	if err != nil {
		return nil, err
	}
	cat := *book.catalog
	cat.Offers = append([]town.OfferRow{}, l.Records...)
	for i := range cat.Offers {
		when := slices.Clone(cat.Offers[i].When)
		for j := range when {
			when[j].Member, _ = conditionMember(when[j].Companion, rules.member)
		}
		cat.Offers[i].When = when
	}
	book.catalog = &cat
	book.dialogues, book.member = d.Dialogues, rules.member
	book.addedOffers = map[town.OfferKey]bool{}
	var visits []innState
	for _, r := range l.Records {
		k := key(r)
		if prior, ok := layer0[k]; !ok {
			book.addedOffers[k] = true
		} else if prior.Equal(r) {
			continue
		}
		shuts := book.closes(r.Town)
		if r.Kind != town.OfferMission && !book.addsTown(r.Town) && !shuts || in.Warn == nil {
			continue
		}
		if table == town.InnTable && (len(r.Stages) != 0 || shuts) {
			if visits == nil {
				visits = innVisits(book, in.Before)
			}
			at, known := book.catalog.Town(r.Town)
			possible := slices.ContainsFunc(visits, func(v innState) bool {
				return (r.Town == 0 || v.town == r.Town) && r.StandsAt(v.stage, mainMissionStride)
			})
			switch {
			case possible || !known && r.Town != 0 || in.customStages():
			case shuts && !slices.ContainsFunc(r.Stages, func(s int) bool { return !at.Closed && s <= at.ClosesAfter }):
				err := l.Named[k].Errorf("inn row, NPC %d, topic %d: nobody sees it, town %d is closed by then", r.NPC, r.Topic, r.Town)
				in.Warn(mod.Refuse("editor.mod.warn.townclosed", err, r.NPC, r.Topic, r.Town))
			case r.Kind != town.OfferMission:
				err := l.Named[k].Errorf("inn talk, NPC %d: the party is never in town %d at stages %v; the town opens after mission %d", r.NPC, r.Town, r.Stages, townOpener(at))
				in.Warn(mod.Refuse("editor.mod.warn.townstages", err, r.NPC, r.Town, r.Stages, townOpener(at)))
			default:
				err := l.Named[k].Errorf("inn mission %d, NPC %d: no visit to the inn at stages %v", r.Topic, r.NPC, r.Stages)
				in.Warn(mod.Refuse("editor.mod.warn.innstages", err, r.Topic, r.NPC, r.Stages))
			}
		}
		b, ok := offerBuildings[r.Place]
		if !ok || in.Text == nil {
			continue
		}
		if path, ok := TownBuildingTextPath(b, r.Topic); ok && !in.Text(path) {
			err := l.Named[k].Errorf("%s mission %d is missing %s. The line is never handed out.", r.Place, r.Topic, path)
			in.Warn(mod.Refuse("editor.mod.warn.handout", err, r.Place, r.Topic, path))
		}
	}
	return append(l.Overrides, priced...), nil
}

// checkJoinTalk refuses mod modID's records when they drop the talk that
// companion join j waits for, naming the last that names it. An inn talk is
// dropped by the row that switches it off alone; checkInnJoins judges the rest.
func checkJoinTalk(j mod.CompanionJoin, d mod.TownData, modID string, table town.OfferTable, rows []town.OfferRow) error {
	talks := func(k town.OfferKey) bool { return k.Table == table && k.Chapter == j.Chapter && k.NPC == j.Talk }
	if j.Building == mod.BuildingInn {
		for _, r := range slices.Backward(d.Offers) {
			if k := r.Key(); r.Mod == modID && r.Off && k.NPC == j.Talk && k.Topic == j.Topic && innTalkRefusal(rows, j) != nil {
				return joinTalkOff(j, r)
			}
		}
		return nil
	}
	at := stageCensus(j.Chapter)
	if j.Building != mod.BuildingTavern || slices.ContainsFunc(rows, func(r town.OfferRow) bool {
		return r.Place == "" && r.NPC == j.Talk && at.admits(r)
	}) {
		return nil
	}
	for _, r := range slices.Backward(d.Offers) {
		if r.Mod == modID && talks(r.Key()) {
			return joinTalkOff(j, r)
		}
	}
	return nil
}

// joinTalkOff is the refusal of record r, which switches off the talk join j
// waits for.
func joinTalkOff(j mod.CompanionJoin, r mod.OfferRecord) error {
	k := r.Key()
	return town.OfferErrorf(k, "%s row %v is switched off, but mod %q (%s line %d) makes companion %d join on this talk in chapter %d",
		r.Table, k, j.Mod, j.File, j.Line, j.Companion, j.Chapter)
}
