package game

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/mapload"
	"againrom/pkg/ui"
)

// registryReleaseMark is the name the party gives companion 22 before the
// mission that names him; a member built anew does not carry it.
const registryReleaseMark = "Marked"

// registryReleaseNo is the mod's mission that names companion 22.
const registryReleaseNo = 35

// landingModFront is a front end on the install under the mods ids of dir:
// their install files, their rules and set, and every kind of their data
// through the game's one apply step.
func landingModFront(t *testing.T, dir string, ids ...string) *FrontEnd {
	t.Helper()
	root := os.Getenv("AGAINROM_ASSETS")
	res := runTownModsFor(t, BaseID(InspectInstall(root)), dir, ids...)
	f, err := NewModFrontEnd(root, res.Files)
	if err != nil {
		t.Fatal(err)
	}
	cleanupFrontAudio(t, f)
	witnessSeeds(f)
	f.SetDeterministicFrames(true)
	if err := f.SetMods(res.Rules, res.Set, false); err != nil {
		t.Fatal(err)
	}
	if _, err := f.SetModData(res.Data); err != nil {
		t.Fatal(err)
	}
	return f
}

// writeModFile writes body to the file rel of mod id in dir.
func writeModFile(t *testing.T, dir, id, rel, body string) {
	t.Helper()
	p := filepath.Join(dir, id, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// markGrantedCompanion names the party's companion 22 registryReleaseMark
// and answers the party's size.
func markGrantedCompanion(t *testing.T, f *FrontEnd) int {
	t.Helper()
	i := slices.IndexFunc(f.Carried, func(p mapload.PartyMember) bool { return p.CompanionNPC == guestCompanion })
	if i < 0 {
		t.Fatalf("the town of chapter 30 granted %v", modJoinRoster(f))
	}
	f.Carried[i].Name = registryReleaseMark
	return len(f.Carried)
}

// playJoinedCompanion checks that the opened mission is played by the
// party's own companion 22 while the party waits, has him kill, and answers
// his experience then and a SAVE taken on the map.
func playJoinedCompanion(t *testing.T, f *FrontEnd) ([6]int32, []byte) {
	t.Helper()
	party := f.LiveParty()
	if len(party) != 1 || party[0].CompanionNPC != guestCompanion || party[0].Name != registryReleaseMark {
		t.Fatalf("mission %d opened with %v", registryReleaseNo, partyIDs(party))
	}
	if f.Town.guest == nil || len(f.Town.guest.stash) == 0 {
		t.Fatal("the party does not wait while its companion plays")
	}
	gained := mainPartyKill(t, f)
	return gained, guestMissionSave(t, f)
}

// joinedCompanionHome checks the town after the win: companion 22 is the
// party's member again with what he gained, and no record of him waits.
func joinedCompanionHome(t *testing.T, name string, x *FrontEnd, size int, gained [6]int32) {
	t.Helper()
	member, ok := guestMember(x)
	_, waits := x.Town.heroes(nil).lookup(companionKey(guestCompanion))
	switch {
	case !ok || member.Name != registryReleaseMark || len(x.Carried) != size:
		t.Fatalf("%s: the town holds %v", name, modJoinRoster(x))
	case member.Carry == nil || member.Carry.SkillXP != gained:
		t.Fatalf("%s: companion 22 came home with %v, he ended the mission with %v", name, member.Carry, gained)
	case waits:
		t.Fatalf("%s: a record of the party's companion waits beside him", name)
	}
}

// TestReleaseModMissionJoinedCompanionPlaysAsThePartyMember proves, on the
// lawful install, that a mission after a win that names a companion the
// party holds plays him as the party's member: after mission 30's win the
// mod's mission opens with companion 22 as the town of chapter 30 granted
// him and the party gave him, while the party waits; the experience of his
// kill is the party member's in the town after the win, also after a SAVE
// and cold LOAD inside the mission, and no record of him waits.
func TestReleaseModMissionJoinedCompanionPlaysAsThePartyMember(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	dir := guestMods(t, guestModID)
	writeModFile(t, dir, guestModID, "data/missions.toml", "[[mission]]\nkey = \"joined\"\nnumber = 35\n"+
		"map = \"maps/{lang}/m10.alm\"\nafter = 30\nparty = \"npc22\"\n")
	open := func(f *FrontEnd) (*ui.App, int) {
		t.Helper()
		app, next := guestRoute(t, f, []int{0, 0, 0})
		if next != 0 || f.Town.Chapter() != 30 {
			t.Fatalf("mission 20's win answered %d in chapter %d", next, f.Town.Chapter())
		}
		size := markGrantedCompanion(t, f)
		if err := app.OpenMission(f.MissionOpener(30)); err != nil {
			t.Fatal(err)
		}
		if next, _, err := f.LiveCompleteCampaign(); err != nil || next != registryReleaseNo {
			t.Fatalf("mission 30's win answered %d: %v", next, err)
		}
		if err := app.OpenMission(f.MissionOpener(registryReleaseNo)); err != nil {
			t.Fatal(err)
		}
		return app, size
	}
	f := landingModFront(t, dir, guestModID)
	_, size := open(f)
	gained, saved := playJoinedCompanion(t, f)
	if dest, line := guestWin(t, f); dest != ui.NoticeToTown {
		t.Fatalf("the mission's win led to %v: %q", dest, line)
	}
	joinedCompanionHome(t, "played", f, size, gained)

	h := landingModFront(t, dir, guestModID)
	opener, town, err := h.RestoreOriginal(saved)
	if err != nil || town {
		t.Fatalf("cold LOAD inside the mission: town %v %v", town, err)
	}
	if err := h.App("joined companion load").OpenMission(opener); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.LiveCompleteCampaign(); err != nil {
		t.Fatal(err)
	}
	joinedCompanionHome(t, "loaded", h, size, gained)
}

// TestReleaseModMissionTavernHandOutPlaysTheJoinedCompanion proves, on the
// lawful install, that a mission a tavern talk hands out and the world map
// starts lands its players as a mission after a win does: the mod's tavern
// talk in the town of chapter 30 hands out its mission, and started from the
// world map it is played by companion 22 as the party gave him while the
// party waits; his kill's experience is the party member's after the win,
// also after a SAVE and cold LOAD inside the mission.
func TestReleaseModMissionTavernHandOutPlaysTheJoinedCompanion(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	dir := guestMods(t, guestModID)
	writeModFile(t, dir, guestModID, "data/missions.toml", "[[mission]]\nkind = \"campaign\"\nkey = \"handed\"\n"+
		"number = 35\nmap = \"maps/{lang}/m10.alm\"\nparty = \"npc22\"\n")
	writeModFile(t, dir, guestModID, "data/towns.toml", "[[tavern]]\ntown = 1\nchapter = 30\nnpc = 41\nmission = 35\n")
	for _, lang := range []string{"en", "ru"} {
		writeModFile(t, dir, guestModID, "files/"+lang+"/main/text/inn/npc/npc41m35.txt", "<part=1 npc=41>\nYour companion is wanted.\n")
	}
	f := landingModFront(t, dir, guestModID)
	app, next := guestRoute(t, f, []int{0, 0, 0})
	if next != 0 || f.Town.Chapter() != 30 {
		t.Fatalf("mission 20's win answered %d in chapter %d", next, f.Town.Chapter())
	}
	size := markGrantedCompanion(t, f)
	offers := f.Town.Offers(TownTavern)
	i := slices.IndexFunc(offers, func(o TownOffer) bool { return o.Mission == registryReleaseNo })
	if i < 0 {
		t.Fatalf("the tavern offers %+v, want mission %d", offers, registryReleaseNo)
	}
	if m, ok := f.Town.Take(TownTavern, offers[i].Index); !ok || m != registryReleaseNo {
		t.Fatalf("the tavern gave %d %t", m, ok)
	}
	if err := app.OpenMission(f.TownScreen().(*townScreen).worldMapMissionAction(registryReleaseNo).Open); err != nil {
		t.Fatalf("the world map start of mission %d: %v", registryReleaseNo, err)
	}
	gained, saved := playJoinedCompanion(t, f)
	guestWin(t, f)
	joinedCompanionHome(t, "played", f, size, gained)

	h := landingModFront(t, dir, guestModID)
	opener, town, err := h.RestoreOriginal(saved)
	if err != nil || town {
		t.Fatalf("cold LOAD inside the mission: town %v %v", town, err)
	}
	if err := h.App("tavern hand-out load").OpenMission(opener); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.LiveCompleteCampaign(); err != nil {
		t.Fatal(err)
	}
	joinedCompanionHome(t, "loaded", h, size, gained)
}
