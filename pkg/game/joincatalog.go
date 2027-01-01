package game

import (
	"cmp"
	"slices"
	"sort"

	"againrom/pkg/base"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/town"
	"againrom/pkg/vfs"
)

// joinCatalog is the one companion catalog: who the campaign hands to the
// party and where (joins).
type joinCatalog []base.PartyIdentity

// mapHandovers are the catalog rows of every companion placement a map of
// campaign c's missions hands to the party (mapload.MapHandovers), each map
// read in its game's format, each row at its mission's number. Only a
// reader of where a companion is met passes them to joins: the game joins
// these companions through the map's own script.
func mapHandovers(c Campaign, src *vfs.FS, t *mapload.Table) []base.PartyIdentity {
	if src == nil {
		return nil
	}
	var out []base.PartyIdentity
	for _, n := range slices.Compact(slices.Sorted(slices.Values(slices.Concat(c.Main, c.Side, c.Offered)))) {
		address, ok := MissionMap(n)
		if !ok {
			continue
		}
		b, err := src.ReadFile(address)
		if err != nil {
			continue
		}
		m, err := tableFiles(t).openMap(b)
		if err != nil {
			continue
		}
		for _, id := range mapHandoversAt(m, t, n) {
			out = append(out, base.PartyIdentity{Identity: id, Chapter: n, Trigger: base.JoinMap})
		}
	}
	return out
}

// mapHandoversAt are the companions map m of mission n hands over, each
// reference resolved as the game's script compiler resolves it before a
// party is known (campaignScriptRefs with no party).
func mapHandoversAt(m *alm.Map, t *mapload.Table, n int) []int {
	return mapload.MapHandovers(m, t, campaignScriptRefs(m, t, nil, n), tableDialect(t).Profile().Ops)
}

// meeting is the row of c where the campaign first meets companion npc from
// the town of chapter from on: that town or a later one that grants him, as
// the game's join holds that grant, or a map from mission from on that hands
// him over; a town before the map of its own number. A profile row, which
// names no chapter, meets him wherever the campaign stands, and so does a
// mod's inn talk, whose stage no added mission's number compares with. A
// cancelled coming meets him nowhere.
func (c joinCatalog) meeting(npc, from int) (joinMeeting, bool) {
	var best base.PartyIdentity
	found, bestAt := false, 0
	for _, r := range c {
		at := r.Chapter
		if at == 0 || r.Building == mod.BuildingInn {
			at = max(at, from)
		}
		if r.Identity != npc || at < from || r.Trigger == base.JoinCancelled {
			continue
		}
		if !found || at < bestAt || at == bestAt && best.Trigger == base.JoinMap && r.Trigger != base.JoinMap {
			best, bestAt, found = r, at, true
		}
	}
	return joinMeeting{Trigger: best.Trigger, Chapter: best.Chapter, Talker: best.TalkNPC}, found
}

// joinMeeting is where a catalog row meets a companion: its trigger, its
// chapter or map number (0 for a profile row) and, for a talk, the speaker.
type joinMeeting struct {
	Trigger         base.JoinTrigger
	Chapter, Talker int
}

// heroCompanions are the starting hero's identity and the identities that
// join him by a talk, a leave or an inn entry, in the catalog's order; 0 and
// none where the edition's party has no hero row (the first game's).
func (c joinCatalog) heroCompanions() (hero int, companions []int) {
	for _, r := range c {
		if r.Trigger == base.JoinNone && !r.TownGrant {
			hero = r.Identity
		}
	}
	if hero == 0 {
		return 0, nil
	}
	for _, r := range c {
		if r.Trigger != base.JoinNone && r.Identity != hero && !r.TownGrant && !slices.Contains(companions, r.Identity) {
			companions = append(companions, r.Identity)
		}
	}
	return hero, companions
}

// joinedBy are the install companions of the starting hero the campaign has
// joined to the party by the time mission n plays, in the catalog's order: a
// mod's talk-end row joins at its chapter and the edition's at the stage its
// topic names, an entry row at its stage, a leave row after the mission whose
// departure stores his identity in the row's slot, a map row after the map
// that hands him over. None for a game whose party has no starting hero.
func (c joinCatalog) joinedBy(n int) []int {
	_, companions := c.heroCompanions()
	var out []int
	for _, id := range companions {
		for _, r := range c {
			if r.Identity != id {
				continue
			}
			first := 0
			switch r.Trigger {
			case base.JoinTalkEnd:
				first = cmp.Or(r.Chapter, r.TalkTopic)
			case base.JoinInnEntry:
				first = r.Stage
			case base.JoinLeave:
				for _, d := range secondDepartures {
					if slices.ContainsFunc(d.writes, func(w secondDepartureWrite) bool {
						return w.slot == r.BankSlot && int(w.value) == id
					}) {
						first = d.from + 1
					}
				}
			case base.JoinMap:
				first = r.Chapter + 1
			}
			if first > 0 && n >= first && !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
	}
	return out
}

// addJoinedBy joins the companions mission n's party holds in the campaign
// (joinedBy) through the one membership builder, the way a new campaign
// reaches mission n directly.
func (s *CampaignSession) addJoinedBy(in townInstall, n int) {
	for _, id := range in.joins().joinedBy(n) {
		s.addPartyIdentity(in, id)
	}
}

// MissionPartyAt is the party a campaign mission started on its own is played
// with: the default hero, or the caster, and the companions the campaign has
// joined to him by then (joinedBy). The first game's is the hero alone.
func MissionPartyAt(defs *Definitions, mage bool, mission int) []mapload.PartyMember {
	s := &CampaignSession{Carried: MissionPartyAs(mage, defs.StartWeapon, defs.Bodies, defs.Table)}
	s.addJoinedBy(newTownInstall(defs.Table, defs.Bodies, Campaign{}, nil), mission)
	return s.Carried
}

// holds reports that the catalog names companion npc anywhere.
func (c joinCatalog) holds(npc int) bool {
	return slices.ContainsFunc(c, func(r base.PartyIdentity) bool { return r.Identity == npc })
}

// addChapterCompanions grants the companions a chapter's town hands out.
func (f *FrontEnd) addChapterCompanions(chapter int) {
	if f == nil {
		return
	}
	f.CampaignSession.addChapterCompanions(f.townInstall(), chapter)
}

func appendInstallCompanions(npcs []int32, t *mapload.Table) []int32 {
	for _, row := range tableEdition(t).JoinRows() {
		id := int32(row.Identity)
		if _, ok := mapload.CompanionIdentity(row.Identity, t); ok && !slices.Contains(npcs, id) {
			npcs = append(npcs, id)
		}
	}
	return npcs
}

// ownComings are the comings of edition e's campaign a mod names by companion
// and chapter, each pair once in the edition's order: layer 0 of the mods'
// join conditions. None in a campaign whose towns grant the companions.
func ownComings(e base.Edition) []mod.CompanionJoin {
	var out []mod.CompanionJoin
	for _, r := range e.JoinRows() {
		if r.Stage != 0 && joinFree(out, -1, r.Stage, r.Identity) {
			out = append(out, mod.CompanionJoin{Companion: r.Identity, Chapter: r.Stage})
		}
	}
	return out
}

// editionCompanions are the companions edition e's campaign brings itself.
func editionCompanions(e base.Edition) []int {
	_, out := joinCatalog(e.JoinRows()).heroCompanions()
	return out
}

// cancel takes the campaign's own coming of the pair out of play; its rows go
// on naming the companion.
func (c joinCatalog) cancel(companion, chapter int) {
	for i := range c {
		if r := &c[i]; r.Stage != 0 && r.Stage == chapter && r.Identity == companion {
			r.Trigger, r.TalkNPC, r.TalkTopic, r.BankSlot = base.JoinCancelled, 0, 0, 0
		}
	}
}

// joins is the companion catalog's one builder: the edition's profile rows but
// the comings a mod cancels or replaces, every chapter's AddHero grant, the
// mods' talk joins in place of the grant each holds, then handed, the map
// handovers a reader of where a companion is met passes (mapHandovers). The
// game's joins, the mod load check and the editor's join line read it.
func (in townInstall) joins(handed ...base.PartyIdentity) joinCatalog {
	rows := append(joinCatalog(nil), tableEdition(in.table).JoinRows()...)
	chapters := make([]int, 0, len(in.campaign.Chapters))
	for chapter := range in.campaign.Chapters {
		chapters = append(chapters, chapter)
	}
	sort.Ints(chapters)
	for _, chapter := range chapters {
		for _, id := range in.campaign.Chapters[chapter].AddHero {
			rows = append(rows, base.PartyIdentity{Identity: id, Chapter: chapter, Trigger: base.JoinChapter, TownGrant: true})
		}
	}
	if in.table != nil {
		for _, k := range in.table.Mods.Companions.Cancelled {
			rows.cancel(k.Companion, k.Chapter)
		}
		for _, j := range in.table.Mods.Companions.Joins {
			if j.Building == mod.BuildingInn {
				rows.cancel(j.Companion, j.Chapter)
				rows = append(rows, base.PartyIdentity{Identity: j.Companion, Chapter: j.Chapter,
					Trigger: base.JoinTalkEnd, TalkNPC: j.Talk, TalkTopic: j.Topic, Building: j.Building})
				continue
			}
			rows = slices.DeleteFunc(rows, func(r base.PartyIdentity) bool {
				return r.TownGrant && r.Chapter == j.Chapter && r.Identity == j.Companion
			})
			rows = append(rows, base.PartyIdentity{Identity: j.Companion, Chapter: j.Chapter,
				Trigger: base.JoinTalkOpen, TalkNPC: j.Talk, Building: j.Building, TownGrant: true})
		}
	}
	return append(rows, handed...)
}

// byServerID maps the server id of each Humans row a companion is built from
// to the identity that companion carries; the first row of a shared id.
func (c joinCatalog) byServerID() map[int32]int32 {
	out := map[int32]int32{}
	for _, p := range c {
		if _, held := out[p.ServerID]; p.ServerID != 0 && !held {
			out[p.ServerID] = int32(p.Identity)
		}
	}
	return out
}

func (c joinCatalog) townRow(chapter, id int) (base.PartyIdentity, bool) {
	for _, row := range c {
		if row.TownGrant && row.Chapter == chapter && row.Identity == id {
			return row, true
		}
	}
	for _, row := range c {
		if row.TownGrant && row.Identity == id {
			row.Chapter, row.Trigger = chapter, base.JoinChapter
			return row, true
		}
	}
	return base.PartyIdentity{}, false
}

func (in townInstall) holdsCompanion(chapter, npc int) bool {
	row, ok := in.joins().townRow(chapter, npc)
	return ok && row.Trigger == base.JoinTalkOpen && row.Chapter == chapter
}

func (s *CampaignSession) holdsCompanion(key, in string) bool {
	if s == nil {
		return false
	}
	heroes := campaignHeroes{party: s.Carried}
	if in == town.CompanionMet {
		heroes = s.Town.heroes(s.Carried)
	}
	_, ok := heroes.lookup(key)
	return ok
}

func (s *CampaignSession) joinMember(in townInstall, row base.PartyIdentity) bool {
	key := companionKey(row.Identity)
	m, held := (campaignHeroes{party: s.Carried}).lookup(key)
	if len(s.Carried) == 0 || held && m.CompanionID() == row.Identity || s.Town.registryDead(key) {
		return false
	}
	member, ok := s.companionRecord(in, row, s.Town.takeGuestJoining)
	if !ok {
		return false
	}
	s.Carried = mapload.OwnParty(append(s.Carried, member))
	if s.Town != nil {
		// The second game places everybody by town 1, except in a mod's town.
		at := secondTown(s.Town.townID())
		if c := s.Town.second; c != nil && offCatalogTown(currentSecondLocation{c.current.kind, c.current.id}) {
			at = c.current
		}
		s.Town.locations.place([]string{key}, at)
	}
	return true
}

// companionRecord is the member joinMember builds for row: one person per
// key, so the waiting record record answers for his identity when the town
// holds one, else the member in.character builds from his catalog row,
// wearing the spells the catalog joins.
func (s *CampaignSession) companionRecord(in townInstall, row base.PartyIdentity, record func(npc int) (mapload.PartyMember, bool)) (mapload.PartyMember, bool) {
	member, ok := record(row.Identity)
	if ok {
		return member, true
	}
	name := ""
	if !row.TownGrant {
		name = in.localizedNPC(row.Identity-1, "")
	}
	member, ok = in.character(mapload.CharacterSpec{NPC: int32(row.Identity), Mission: row.Chapter}, name, s.Carried)
	if ok {
		joinedWornSpells(&member.WornItems, in.table, false)
	}
	return member, ok
}

// talkJoinDolls are the members a mod's tavern talk joins in the current
// chapter, by the talk's NPC, as their talk doll shows them before the
// join: the town's waiting record for her when it holds one, else the
// start of her catalog row. It reads the waiting record without consuming
// it and changes no session state.
func (s *CampaignSession) talkJoinDolls(in townInstall) map[int]mapload.PartyMember {
	if s == nil || s.Town == nil || in.table == nil {
		return nil
	}
	var out map[int]mapload.PartyMember
	for _, row := range in.joins() {
		if row.Trigger != base.JoinTalkOpen || row.Building != mod.BuildingTavern || row.Chapter != s.Town.Chapter() {
			continue
		}
		key := companionKey(row.Identity)
		m, held := (campaignHeroes{party: s.Carried}).lookup(key)
		if held && m.Membership().Matches(mapload.CompanionMember, row.Identity) || s.Town.registryDead(key) {
			continue
		}
		member, ok := s.companionRecord(in, row, func(n int) (mapload.PartyMember, bool) {
			return s.Town.heroes(nil).lookup(companionKey(n))
		})
		if !ok {
			continue
		}
		if out == nil {
			out = map[int]mapload.PartyMember{}
		}
		out[row.TalkNPC] = member
	}
	return out
}

// Rejoin in home slot order and consume each returned or fallen record.
func (s *CampaignSession) rejoinWaiting(in townInstall, fallen ...string) {
	if s == nil || s.Town == nil {
		return
	}
	heroes := s.Town.heroes(nil)
	heroes.waiting, heroes.fallen = s.Carried, fallen
	party := s.Carried[:0]
	back := false
	for h := range heroes.walk() {
		if h.where != inWaiting {
			break
		}
		m := *h.member()
		if h.link != nil {
			m = mapload.CloneParty([]mapload.PartyMember{m})[0]
			s.Town.endWaiting(h.key)
			back = true
		}
		party = append(party, m)
	}
	for _, key := range fallen {
		s.Town.endWaiting(key)
	}
	back = back || len(party) != len(s.Carried)
	s.Carried = party
	s.settleCompanionArrival(in, back)
}

func (s *CampaignSession) addChapterCompanions(in townInstall, chapter int) {
	if s == nil || in.table == nil {
		return
	}
	catalog := in.joins()
	grants := append([]int(nil), in.campaign.Chapters[chapter].AddHero...)
	if s.Town != nil {
		grants = s.Town.takeAddHeroesExcept(chapter, func(id int) bool {
			row, ok := catalog.townRow(chapter, id)
			return ok && row.Trigger == base.JoinTalkOpen
		})
	}
	added := false
	for _, id := range grants {
		if row, ok := catalog.townRow(chapter, id); ok && s.joinMember(in, row) {
			added = true
		}
	}
	s.settleCompanionArrival(in, added)
}

func (s *CampaignSession) joinChapterMember(in townInstall, chapter, id int) bool {
	row, ok := in.joins().townRow(chapter, id)
	return ok && s.joinMember(in, row)
}

func (s *CampaignSession) addPartyIdentity(in townInstall, id int) bool {
	row, ok := mapload.CompanionIdentity(id, in.table)
	if !ok || in.table == nil || in.table.Humans == nil {
		return false
	}
	added := s.joinMember(in, row)
	s.settleCompanionArrival(in, added)
	return added
}

func (s *CampaignSession) joinAtTalk(in townInstall, talk int) bool {
	if s == nil || in.table == nil || s.Town == nil {
		return false
	}
	added := false
	for _, row := range in.joins() {
		if row.Trigger == base.JoinTalkOpen && row.Chapter == s.Town.Chapter() &&
			row.Building == mod.BuildingTavern && row.TalkNPC == talk && s.Town.takeAddHero(row.Chapter, row.Identity) {
			if s.joinMember(in, row) {
				added = true
			}
		}
	}
	s.settleCompanionArrival(in, added)
	return added
}

func (s *CampaignSession) addTalkIdentities(in townInstall, npc, topic int) {
	s.addTriggerIdentities(in, base.JoinTalkEnd, func(rowNPC, rowTopic int) bool {
		return rowNPC == npc && rowTopic == topic
	})
}

func (s *CampaignSession) addOfferIdentities(in townInstall, trigger base.JoinTrigger, offers []innOffer) {
	s.addTriggerIdentities(in, trigger, func(rowNPC, rowTopic int) bool {
		for _, offer := range offers {
			if rowNPC == offer.npc && rowTopic == offer.topic {
				return true
			}
		}
		return false
	})
}

func (s *CampaignSession) addTriggerIdentities(in townInstall, trigger base.JoinTrigger, match func(npc, topic int) bool) {
	for _, row := range in.joins() {
		if row.Trigger == trigger && row.TalkNPC != 0 && match(row.TalkNPC, row.TalkTopic) {
			s.addPartyIdentity(in, row.Identity)
		}
	}
}

func (s *CampaignSession) addLeaveIdentities(in townInstall, bank *[innBankSlots]int32) {
	for _, row := range in.joins() {
		if row.Trigger == base.JoinLeave && row.BankSlot > 0 && row.BankSlot < len(bank) && bank[row.BankSlot] != 0 {
			s.addPartyIdentity(in, int(bank[row.BankSlot]))
		}
	}
}
