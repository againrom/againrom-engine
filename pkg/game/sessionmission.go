package game

import (
	"fmt"
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
)

// missionIdentity is the session's one answer to which mission it plays as
// mission n. played is n. record is the session's guest record, nil for
// none; guest is that n is that record's link under way, a mod's own mission
// and no mission of the waiting campaign. own is the mod mission an active
// mod numbers n, replaced the mod mission whose map replaces n's, each nil
// for none. back is the mission whose return the world map shows after n:
// for a link of the guest's chain, the win that started the chain.
type missionIdentity struct {
	played   int
	record   *guestMission
	guest    bool
	own      *mod.Mission
	replaced *mod.Mission
	campaign *mod.Mission
	back     int
}

// newMissionIdentity is the one builder of the identity of mission n over
// guest record g and the active mods' missions.
func newMissionIdentity(n int, g *guestMission, missions mod.MissionData) missionIdentity {
	id := missionIdentity{played: n, record: g, guest: g.playing(n), back: g.returnMission(n)}
	if m, ok := missions.ByNumber(n); ok {
		id.own = &m
	}
	if m, ok := missions.Replacing(n); ok {
		id.replaced = &m
	}
	if m, ok := missions.CampaignMission(n); ok {
		id.campaign = &m
	}
	return id
}

// declared is the mission whose party a start of the mission builds before
// any win: a campaign mission a mod gives a guest party, or a mod's own
// mission with a party array, which a start by its number opens with no won
// mission before it.
func (id missionIdentity) declared() *mod.Mission {
	if m := id.campaign; m != nil && m.GuestParty() {
		return m
	}
	if m := id.own; m != nil && len(m.Party) != 0 {
		return m
	}
	return nil
}

// tableMissions are the missions the active mods of table add.
func tableMissions(table *mapload.Table) mod.MissionData {
	if table == nil {
		return mod.MissionData{}
	}
	return table.Mods.Missions
}

// missionIdentity is the identity of mission n in this town's session.
func (t *Town) missionIdentity(n int, missions mod.MissionData) missionIdentity {
	return newMissionIdentity(n, t.guestMission(), missions)
}

// missionIdentity is the identity of mission n in this front end's session.
func (f *FrontEnd) missionIdentity(n int) missionIdentity {
	return f.Town.missionIdentity(n, tableMissions(f.Table))
}

// modMap reports that the mission plays a mod's map: a mod's own mission or
// one whose map a mod replaces.
func (id missionIdentity) modMap() bool { return id.own != nil || id.replaced != nil }

// row is the active mods' row of the mission: a mod's own mission, else the
// campaign row of its number; nil for none.
func (id missionIdentity) row() *mod.Mission {
	if id.own != nil {
		return id.own
	}
	return id.campaign
}

// mapMission is the mod mission whose map the mission plays: a mod's own
// mission, else the one whose map replaces n's; nil for an install map.
func (id missionIdentity) mapMission() *mod.Mission {
	if id.own != nil {
		return id.own
	}
	return id.replaced
}

// entry is the party and purse the guest's mission opens with.
func (id missionIdentity) entry() ([]mapload.PartyMember, uint32, bool) {
	if !id.guest {
		return nil, 0, false
	}
	return id.record.guestEntry(id.played)
}

// restoreMissionIdentity is the identity a save of mission n states: the
// guest record its session carries, checked against the missions the active
// mods declare. A save inside a mod's own mission loads only with its guest
// record; a save inside a mission whose map a mod replaces loads only with a
// mod mark.
func restoreMissionIdentity(saved []byte, n int, s *currentSessionData, mods mapload.ModContext) (missionIdentity, error) {
	guest, err := restoreGuest(s, mods)
	if err != nil {
		return missionIdentity{}, err
	}
	id := newMissionIdentity(n, guest, mods.Missions)
	if m := id.campaign; m != nil && m.GuestParty() && (guest == nil || !guest.playing(n)) {
		return missionIdentity{}, fmt.Errorf("this save is guest-played campaign mission %d of mod %q and carries no playing guest record", n, m.Mod)
	}
	if id.own != nil && guest == nil {
		return missionIdentity{}, fmt.Errorf("this save is mission %d of mod %q and carries no guest record; it cannot be loaded", n, id.own.Mod)
	}
	if err := id.refuseUnmarked(saved); err != nil {
		return missionIdentity{}, err
	}
	return id, nil
}

// refuseUnmarkedReplaced refuses a save inside mission n, written without a
// mod mark, while an active mod replaces that mission's map: its world was
// built from another map. A marked save passed the mod mark, so the mod that
// replaces the map now replaced it when the save was written.
func refuseUnmarkedReplaced(saved []byte, n int, mods mapload.ModContext) error {
	return newMissionIdentity(n, nil, mods.Missions).refuseUnmarked(saved)
}

func (id missionIdentity) refuseUnmarked(saved []byte) error {
	if id.replaced == nil || carriesModMark(saved) {
		return nil
	}
	return modMarkRefusal("this save plays mission %d without a mod mark, and mod %q replaces that mission's map; start without that mod to load it", id.played, id.replaced.Mod)
}

// carriesModMark reports that saved holds a readable mod mark.
func carriesModMark(saved []byte) bool {
	_, ok, err := savedModMark(saved)
	return ok && err == nil
}

// savedModMark reads the mod mark of a save file of either game. A second-game
// file holds it in its engine document, not in its own.
func savedModMark(saved []byte) (modMark, bool, error) {
	saved, err := sav.EngineDocument(saved)
	if err != nil || !sav.MayCarryNativeMods(saved) {
		return modMark{}, false, err
	}
	doc, err := sav.DecodeDocumentData(saved)
	if err != nil {
		return modMark{}, false, err
	}
	return readModMark(doc)
}

// guestMission returns the town's guest; nil for a nil town.
func (t *Town) guestMission() *guestMission {
	if t == nil {
		return nil
	}
	return t.guest
}

// snapshotGuest is a copy of the town's guest record for a save.
func (t *Town) snapshotGuest() *guestMission { return t.guestMission().clone() }

// takeGuestJoining is companion npc's waiting record (takeWaiting).
func (t *Town) takeGuestJoining(npc int) (mapload.PartyMember, bool) {
	return t.takeWaiting(companionKey(npc))
}

// waitingRecord is key's waiting record, read and left waiting: a mission
// that names him plays from it.
func (t *Town) waitingRecord(key string) (mapload.PartyMember, bool) {
	return t.guestMission().waitingRecord(key)
}

// takeWaiting is key's waiting record, as he ended his mission, when one is
// waiting; the town that grants him, the map that hands him over or the
// party he left takes it, whatever its chapter, and taking it ends that
// record.
func (t *Town) takeWaiting(key string) (mapload.PartyMember, bool) {
	member, ok := t.waitingRecord(key)
	if ok {
		link := &t.guest
		for *link != nil {
			g := *link
			if g.holds(key) {
				*link = g.previous
				break
			}
			link = &g.previous
		}
	}
	return member, ok
}

// takeMapJoined ends the waiting record of every companion the won map's
// roster held and the carried party now holds: the map handed him over,
// minted from that record (mapload.Table.Waiting), so it has joined. A
// record waits until the win, so a mission played again mints it again.
func (t *Town) takeMapJoined(roster map[sim.EntityID]mapload.PartyMember, carried []mapload.PartyMember) {
	for _, p := range roster {
		npc := p.CompanionID()
		if npc == 0 || !slices.ContainsFunc(carried, func(c mapload.PartyMember) bool {
			return c.Membership().Matches(mapload.CompanionMember, npc)
		}) {
			continue
		}
		t.takeGuestJoining(npc)
	}
}

// fellForGood reports that w holds actor id no more, or that he lies where
// Heal cannot raise him: the final death of a party member.
func fellForGood(w *sim.World, id sim.EntityID) bool {
	e, held := w.Entity(id)
	return !held || !e.Alive() && !e.Restorable()
}

// carryRegistryDead is the registry's death on a won mod map, and on any map
// a guest party plays of a companion placed from his record: a companion its
// roster placed, under any owner, whom the win finds fallen for good. His
// waiting record ends and his key counts dead (registryDead), so no town
// grants him again. A survivor on a guest party's map takes home what he ended
// with (guestJoiner); on the main party's he keeps his record as it stood.
func carryRegistryDead(c carrierTown) error {
	if c.t == nil || c.w == nil {
		return nil
	}
	ids := rosterCompanions(c.roster)
	if c.won == nil {
		ids = c.t.guestMission().placedActors(c.roster)
	}
	for _, id := range ids {
		if !fellForGood(c.w, id) {
			continue
		}
		key := registryKey(c.roster[id])
		c.t.takeWaiting(key)
		if i, found := slices.BinarySearch(c.t.dead, key); !found {
			c.t.dead = slices.Insert(c.t.dead, i, key)
		}
	}
	return nil
}

// restoreRegistryDead puts a Snapshot's registry dead on the town.
func restoreRegistryDead(c carrierTown) error {
	c.t.dead = slices.Clone(c.s.dead)
	return nil
}

// maxRegistryDead bounds the registry dead a save may hold.
const maxRegistryDead = 1024

// markedDead is the registry dead a mod mark holds: at most maxRegistryDead
// keys, each non-empty, strictly ascending.
func markedDead(keys []string) ([]string, error) {
	if len(keys) > maxRegistryDead {
		return nil, fmt.Errorf("the mod mark holds %d registry dead, more than %d", len(keys), maxRegistryDead)
	}
	for i, k := range keys {
		if k == "" || i > 0 && keys[i-1] >= k {
			return nil, fmt.Errorf("the mod mark's registry dead %q is empty or out of order", k)
		}
	}
	return slices.Clone(keys), nil
}

// registryDead reports that key counts dead in the registry.
func (t *Town) registryDead(key string) bool {
	if t == nil {
		return false
	}
	_, found := slices.BinarySearch(t.dead, key)
	return found
}

// waitingCompanions are the companion records won and waiting to join, for
// a mission start: a map that hands one of them over mints him from it.
func (t *Town) waitingCompanions() []mapload.PartyMember { return t.guestMission().waiting() }

// playing reports that mission n is the guest's mission, still under way: a
// link whose party waits in the stash, or a link the main party plays.
func (g *guestMission) playing(n int) bool {
	return g != nil && (g.stash != nil || g.main()) && g.mission.Number == n
}

// main reports that the link under way lands the main party: no party waits,
// and the session's own party plays it and goes on as it ended it.
func (g *guestMission) main() bool {
	return g != nil && g.mission.MainParty && g.member == nil && !g.mission.Campaign()
}

// leavesHeroOut reports that the link under way is a mod mission whose guest
// party, a companion or a declared party, names no main hero, so its first
// member leads in his place while the roles resolve against the waiting hero.
func (g *guestMission) leavesHeroOut() bool {
	m := g.mission
	return m.GuestParty() && !slices.ContainsFunc(m.Party, func(p mod.GuestMember) bool { return p.Hero })
}

// returnMission is the mission whose return the world map shows after mission
// n: for a link of the guest's chain, the win that started the chain.
func (g *guestMission) returnMission(n int) int {
	if g != nil && g.mission.Campaign() {
		return n
	}
	if g != nil && slices.ContainsFunc(g.links(), func(m mod.Mission) bool { return m.Number == n }) {
		return g.links()[0].After
	}
	return n
}

// guestEntry is the party and purse the guest's mission n opens with: the
// guest party alone with the declared purse. A main-party link names none:
// the campaign's own party and purse open it, as they open any mission.
func (g *guestMission) guestEntry(n int) ([]mapload.PartyMember, uint32, bool) {
	if !g.playing(n) || g.main() {
		return nil, 0, false
	}
	return g.party(), uint32(g.mission.Gold), true
}

// heroMissionMap is the map address mission n opens from: the address of the
// install's map, or the one a mod's replacing mission serves for the starting
// hero of party when that mission names the hero's class and sex.
func heroMissionMap(address string, n int, missions mod.MissionData, party []mapload.PartyMember) string {
	if m, ok := missions.HeroReplacing(n); ok && m.Heroes().Holds(mapload.StartingHeroKind(mapload.HeroHold{Party: party})) {
		return mod.HeroMapAddress(address)
	}
	return address
}
