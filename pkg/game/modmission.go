package game

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/herokind"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
	"againrom/pkg/town"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
)

// A mod mission is played by a guest party while the party waits. When the
// declared win is recorded and the town would open, the campaign is written
// as the town SAV the one producer writes at that point (the stash) and the
// guest party opens the mod's mission alone. A guest mission may follow a
// guest mission's win with no town between, as the original's AutoGetMission
// opens the next mission (REG-SCN-063); the links make one chain. When the
// last link is won, the stash comes back through the one town LOAD, with the
// guest who joins recorded beside it as she ended her mission, and the town's
// own grant of that companion takes her in that state (DIV-3023, DIV-4001).

// guestMission is the session's record of a chain of mod missions and its
// guest party.
type guestMission struct {
	// mission is the link under way, or the link of the guest who joins once
	// the chain is won.
	mission mod.Mission
	// stash is the town SAV of the waiting party; nil once the chain is won.
	stash []byte
	// start is the party's first member as the link began; rest the others.
	start mapload.PartyMember
	rest  []mapload.PartyMember
	// member is the companion this won link landed, as he ended it, waiting
	// for a town's grant or a map's handover; nil on the link under way. The
	// won links of a running chain are its previous records.
	member *mapload.PartyMember
	// chain is the links from the first to mission; empty is mission alone.
	chain []mod.Mission
	// hero is the waiting party's starting hero, which chooses a later link
	// and which its npc records resolve against; nil when no link follows the
	// first for any hero.
	hero *guestHero
	// fallen are the keys of the characters who fell in a link before this
	// one: the stash still holds them, the party and the registry do not.
	fallen []string
	// placed are the keys of the companions whom the running link's map
	// placed from the records of the waiting party and its registry: the win
	// gives each what he ended with. A won link's record names its own member
	// here when the link landed another companion.
	placed   []string
	previous *guestMission
	// direct marks a mod's own mission started by its number: no win opened
	// it, so its win brings the waiting party to the town with no link after.
	direct bool
}

// assigned reports that the party was given to the mission at its start
// instead of by the win before it: a campaign mission, or a direct start.
func (g *guestMission) assigned() bool { return g.mission.Campaign() || g.direct }

func directGuest(assigned *mod.Mission) bool {
	return assigned != nil && !assigned.Campaign()
}

// guestHero is the class and figure of the waiting party's starting hero.
type guestHero struct {
	Mage      bool
	FigureDir string
}

func guestHeroOf(party []mapload.PartyMember) *guestHero {
	return heroOfKind(campaignHero(nil, party))
}

func heroOfKind(k herokind.Kind) *guestHero {
	return &guestHero{Mage: k.Mage(), FigureDir: string(data.FigureDirFor(k.Mage(), k.Female()))}
}

// maxWaitingGuests is how many may wait when a mission starts. The missions
// won on the way add their members to them without asking, so a LOAD reads
// lists up to maxReadGuests, and a save the game wrote opens.
const (
	maxWaitingGuests = 64
	maxReadGuests    = 4096
)

// links are the chain's links from the first through the current one.
func (g *guestMission) links() []mod.Mission {
	if len(g.chain) == 0 {
		return []mod.Mission{g.mission}
	}
	return g.chain
}

// party is the guest party the current link began with.
func (g *guestMission) party() []mapload.PartyMember {
	return mapload.CloneParty(append([]mapload.PartyMember{g.start}, g.rest...))
}

// A met character stands in the party or waits under the same key until
// a town grant, map handover or return takes the record.

// Companions keep their NPC key even when their party ID changes.
func registryKey(p mapload.PartyMember) string {
	if npc := p.CompanionID(); npc != 0 {
		return companionKey(npc)
	}
	return p.ID
}

// companionKey is the registry key of companion npc.
func companionKey(npc int) string {
	return mapload.Membership{Kind: mapload.CompanionMember, Identity: npc}.ID(0)
}

// holds reports that this record holds key's record, won and waiting to
// join.
func (g *guestMission) holds(key string) bool {
	return g.member != nil && registryKey(*g.member) == key
}

// The link adds its members in play order, above the older records.
func (g *guestMission) withWaiting(link mod.Mission, start mapload.PartyMember, members ...mapload.PartyMember) *guestMission {
	if len(members) == 0 {
		return g.previous
	}
	var out *guestMission
	tail := &out
	for h := range (campaignHeroes{party: members}).walk() {
		r := &guestMission{mission: link, start: start, member: h.member()}
		if npc := link.Companion(); npc != 0 && h.key != companionKey(npc) {
			r.placed = []string{h.key}
		}
		*tail, tail = r, &r.previous
	}
	return out.over(g.previous)
}

// fell is the keys fallen once g's link ends: those before, less members who
// played it alive, and fallen in it.
func (g *guestMission) fell(members []mapload.PartyMember, fallen []string) []string {
	out := slices.DeleteFunc(slices.Clone(g.fallen), func(k string) bool {
		_, alive := (campaignHeroes{party: members}).lookup(k)
		return alive
	})
	for _, k := range fallen {
		if !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out
}

// placedKeys are the keys of the companions the running link's map placed from
// their records; none when no link runs.
func (g *guestMission) placedKeys() []string {
	if g == nil || g.member != nil {
		return nil
	}
	return g.placed
}

// placedActors are the actors of roster, in id order, that placedKeys name.
func (g *guestMission) placedActors(roster map[sim.EntityID]mapload.PartyMember) []sim.EntityID {
	keys := g.placedKeys()
	if len(keys) == 0 {
		return nil
	}
	return slices.DeleteFunc(rosterCompanions(roster), func(id sim.EntityID) bool {
		return !slices.Contains(keys, registryKey(roster[id]))
	})
}

// rosterCompanions are the actors of roster that are companions, in id order.
func rosterCompanions(roster map[sim.EntityID]mapload.PartyMember) []sim.EntityID {
	var out []sim.EntityID
	for id, p := range roster {
		if p.CompanionID() != 0 {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

func (g *guestMission) without(keys []string) *guestMission {
	return (campaignHeroes{records: g, fallen: keys}).chain()
}

func (g *guestMission) over(below *guestMission) *guestMission {
	return (campaignHeroes{won: g.clone(), records: below}).chain()
}

// heroParty is the party a link's npc records resolve against: the waiting
// party's starting hero, else fallback.
func (g *guestMission) heroParty(fallback []mapload.PartyMember) []mapload.PartyMember {
	if g == nil || g.hero == nil {
		return fallback
	}
	return []mapload.PartyMember{{StartingHero: true, PlayerCharacter: true, Mage: g.hero.Mage, FigureDir: g.hero.FigureDir}}
}

func (g *guestMission) clone() *guestMission {
	if g == nil {
		return nil
	}
	c := *g
	c.previous = g.previous.clone()
	c.stash = slices.Clone(g.stash)
	c.start = mapload.CloneParty([]mapload.PartyMember{g.start})[0]
	c.rest = mapload.CloneParty(g.rest)
	c.chain = slices.Clone(g.chain)
	c.fallen, c.placed = slices.Clone(g.fallen), slices.Clone(g.placed)
	if g.member != nil {
		m := mapload.CloneParty([]mapload.PartyMember{*g.member})[0]
		c.member = &m
	}
	if g.hero != nil {
		h := *g.hero
		c.hero = &h
	}
	return &c
}

// missionSet is the missions step's answers: the overrides, the warnings of
// the rows the listing did not list, the companions' warnings and the merged
// rows the map rules run over afterwards.
type missionSet struct {
	overrides           []mod.Override
	listing, companions mod.Warnings
	merged              mod.MissionData
}

// setModMissions records the missions the mods declare and serves each one's
// map and texts under its own mission number on this front end's filesystem:
// a guest mission under a number of its own, a replacing mission over the
// install's campaign mission. A declaration the campaign, the install or the
// character catalog does not bear out is refused. The file form's maps are
// admitted first by the counterpart test campaignMap, a file without a
// counterpart coming back as a warning; then the records merge through
// mod.MergeMissions. handed are the mission numbers the mods' town rows hand
// out, which reach an added mission. The map rules (DIV-3256) run later
// (modMapWarnings), once the structures are applied: they read the mod's own
// structure rows.
func (f *FrontEnd) setModMissions(declared mod.MissionData, handed []int) (missionSet, error) {
	declared, unmatched, err := declared.ListedWarnings(f.campaignMap, nil)
	if err != nil {
		return missionSet{}, err
	}
	f.Table.Mods.Set = f.Table.Mods.Set.Settled(declared)
	f.Archives.mapChecks.settle(f.Table.Mods.Set)
	if declared.Empty() {
		return missionSet{listing: unmatched}, nil
	}
	declared.HandedOut = handed
	d, overrides, err := mod.MergeMissions(declared)
	if err != nil {
		return missionSet{}, err
	}
	desc := WorldMapDescriptionFor(f.Archives.Base.Profile)
	lost, err := checkMissionPoints(heldCampaign(f.Archives, f.Campaign.Value()), desc, declared.Points, d)
	if err != nil {
		return missionSet{}, err
	}
	unmatched = append(unmatched, lost...)
	if len(d.Missions) == 0 {
		// Points alone change no campaign.
		f.Table.Mods.Missions = d
		return missionSet{overrides: overrides, listing: unmatched, merged: d}, nil
	}
	c, err := heldCampaign(f.Archives, f.Campaign.Value()).withModMissions(d)
	if err != nil {
		return missionSet{}, err
	}
	src := f.Archives.Containers
	var met mod.Warnings
	if c.BankMissions > 0 {
		met = mainPartyPlays(d.Missions)
	}
	for _, m := range d.Missions {
		bad := func(format string, args ...any) error {
			return itemFileError(m.Mod, m.File, m.Line, format, args...)
		}
		if err := checkAdjust(f.Table, m); err != nil {
			return missionSet{}, itemFileError(m.Mod, m.File, m.AdjustLine, "%v", err)
		}
		if err := checkBankMission(c, desc, m); err != nil {
			return missionSet{}, bad("%v", err)
		}
		seen := map[int]bool{}
		for _, k := range herokind.PictureOrder {
			if !m.Heroes().Holds(k) {
				continue
			}
			row := m.ForHero(k)
			npc := row.Companion()
			if npc == 0 || seen[npc] {
				continue
			}
			seen[npc] = true
			if line, err := f.companionWarning(c, d, row); err != nil {
				return missionSet{}, bad("%v", err)
			} else if line != nil {
				met = append(met, line)
			}
		}
		address, _ := MissionMap(m.Number)
		if m.Campaign() {
			if err := f.checkReplacing(m, address); err != nil {
				return missionSet{}, bad("%v", err)
			}
			if err := checkGuest(c, src, d, m); err != nil {
				return missionSet{}, bad("%v", err)
			}
			if err := f.checkGuestParty(m, m.Number); err != nil {
				return missionSet{}, mod.WithWords(itemFileError(m.Mod, m.File, m.PartyLine, "%v", err), err)
			}
			continue
		}
		if err := checkGuest(c, src, d, m); err != nil {
			return missionSet{}, bad("%v", err)
		}
		town, _ := c.NextMission(d.Chain(m)[0].After)
		if err := f.checkGuestParty(m, town.Mission); err != nil {
			return missionSet{}, mod.WithWords(itemFileError(m.Mod, m.File, m.PartyLine, "%v", err), err)
		}
	}
	files := f.modFileLayer(mod.Precedence{}, nil)
	selector := LanguageSelector(src)
	for _, m := range d.Missions {
		if err := files.checkDialogueVoices(m); err != nil {
			return missionSet{}, err
		}
		serve := func(address string, b []byte) error {
			return files.serveBytes(m.Mod, m.File, address, b)
		}
		address, _ := MissionMap(m.Number)
		if m.Campaign() && m.Heroes() != herokind.Every {
			address = mod.HeroMapAddress(address)
		}
		if m.Map != "" || len(m.MapBytes) != 0 {
			if err := serve(address, m.MapBytes); err != nil {
				return missionSet{}, err
			}
		}
		dir := missionPageDirSource.at(m.Number).path
		// A page of the other language gives way to the install's page.
		held := m.HeldPageLayer()
		installed := mod.PageLayer{Source: mod.PageInstall, Lang: held.Lang, Files: map[string][]byte{}}
		for name := range m.OtherLanguageTexts {
			if installText(src, missionPageSource.named(dir+name), TextCode{}).present() {
				installed.Files[name] = nil
			}
		}
		pages := mod.ResolvePages(nil, installed, held)
		for _, name := range slices.Sorted(maps.Keys(pages)) {
			if pages[name].Source != mod.PageMod {
				continue
			}
			b := EncodeInstallTextFile(modLineEnds(pages[name].Bytes), selector)
			if placedNamePage(name) {
				// The names reader takes the install's file bytes; the
				// other pages are read as the font's.
				b = f.textCode().modNamesPage(pages[name].Bytes, selector)
			}
			if err := serve(dir+name, b); err != nil {
				return missionSet{}, err
			}
		}
		for _, name := range slices.Sorted(maps.Keys(m.DialogueFiles)) {
			if err := serve(dir+"dialogs/"+name+".toml", m.DialogueFiles[name]); err != nil {
				return missionSet{}, err
			}
		}
		if m.Title != "" {
			if err := serve(dir+titlePage, []byte(EncodeModText(m.Title, selector))); err != nil {
				return missionSet{}, err
			}
		}
		if m.Brief != "" {
			if err := serve(dir+briefingPage, []byte(EncodeModLines(m.Brief, selector))); err != nil {
				return missionSet{}, err
			}
		}
	}
	f.Table.Mods.Missions = d
	f.Campaign = resolved(c, nil)
	if f.Town != nil {
		f.Town.camp = c.townData(c.BankMissions > 0)
	}
	return missionSet{overrides: overrides, listing: unmatched, companions: met, merged: d}, nil
}

// heldCampaign is campaign c with the mission numbers the install of a holds,
// the campaign the mods' missions join.
func heldCampaign(a *Archives, c Campaign) Campaign {
	held := missionNumbersOf(campaignOf(a.Game()), c, a.Containers)
	c.Main, c.Side, c.Offered = held.Main, held.Side, held.Offered
	c.BankMissions = bankMissions(campaignOf(a.Game()))
	return c
}

// bankMissions is the last mission rules' scenario bank keeps a win for, 0
// for a campaign without one.
func bankMissions(rules *campaignService) (last int) {
	if holds := rules.recordProfile().heldMapsWhile; holds != nil {
		for holds(last + 1) {
			last++
		}
	}
	return last
}

// mainPartyPlays gives a row with its own party to the main party, on a
// campaign whose map of places has no place for a guest party, and names each
// (DIV-7212). Only a replacing row reaches it: checkBankMission refuses the rest.
func mainPartyPlays(rows []mod.Mission) (warnings mod.Warnings) {
	for i := range rows {
		m := &rows[i]
		if m.Kind != mod.MissionReplace || !m.GuestParty() {
			continue
		}
		log := itemFileError(m.Mod, m.File, m.PartyLine, "mission %d: in this game the main party plays it; party and gold are not used", m.Number)
		n := m.Number
		warnings = append(warnings, mod.Refuse("editor.mod.warn.mainparty", log, n).ReadWith(func(rd mod.Reader) (string, []any) {
			return "editor.mod.warn.mainparty", []any{rd.MissionLabel(n)}
		}))
		m.Party, m.Guest, m.Chapter, m.Gold, m.Carry, m.MainParty = nil, 0, 0, 0, "", true
	}
	return warnings
}

// checkBankMission refuses what a bank campaign cannot play, or place on its
// world map desc.
func checkBankMission(c Campaign, desc *WorldMapDescription, m mod.Mission) error {
	if c.BankMissions == 0 || desc == nil {
		return nil
	}
	switch {
	case m.Number > c.BankMissions:
		return fmt.Errorf("number %d is above %d, the last mission this game keeps a win for", m.Number, c.BankMissions)
	case m.GuestParty() && m.Kind != mod.MissionReplace:
		return errors.New("party and guest: in this game the main party plays the mission; leave the keys out")
	case m.MapPoint != nil:
		return checkBankPoint(c, desc, m.Number, *m.MapPoint)
	}
	return nil
}

// checkBankPoint refuses a map-point of mission n that a bank campaign's world
// map desc cannot resolve.
func checkBankPoint(c Campaign, desc *WorldMapDescription, n int, mp town.MapPoint) error {
	if c.BankMissions == 0 || desc == nil {
		return nil
	}
	if _, listed := desc.point(placeMission, n); mp.Object > 0 || mp.Record && !listed {
		return errors.New("map-point: this game's world map has no such object or record; use { point = [x, y], rect = [x, y, w, h] }")
	}
	return nil
}

// checkMissionPoints refuses a [[mission-point]] table the world map desc
// cannot resolve, and warns of one whose mission neither campaign c nor a mod
// of rows d has, and of one that names an object or record the registry's map
// has not.
func checkMissionPoints(c Campaign, desc *WorldMapDescription, points []mod.MissionPoint, d mod.MissionData) (lost mod.Warnings, err error) {
	for _, p := range points {
		if err := checkBankPoint(c, desc, p.Number, p.MapPoint); err != nil {
			return nil, itemFileError(p.Mod, p.File, p.Line, "%v", err)
		}
		listed := false
		if desc != nil {
			_, listed = desc.point(placeMission, p.Number)
		}
		if listed || c.holds(p.Number) || slices.ContainsFunc(d.Missions, func(m mod.Mission) bool { return m.Number == p.Number }) {
			if !c.resolvesPoint(desc, p) {
				log := itemFileError(p.Mod, p.File, p.Line, "mission-point %d: this game's world map has no such object or record; the table moves nothing", p.Number)
				lost = append(lost, mod.Refuse("editor.mod.warn.pointplace", log, p.Number))
			}
			continue
		}
		log := itemFileError(p.Mod, p.File, p.Line, "mission-point %d: neither this game nor an enabled mod has mission %[1]d; the table moves nothing", p.Number)
		lost = append(lost, mod.Refuse("editor.mod.warn.lostpoint", log, p.Number))
	}
	return lost, nil
}

// resolvesPoint reports that the world map desc, over the registry's objects
// campaign c read, has the place table p names. A campaign without the
// registry says nothing against an object.
func (c Campaign) resolvesPoint(desc *WorldMapDescription, p mod.MissionPoint) bool {
	switch {
	case p.MapPoint.Object > 0 && c.worldMap != nil && c.worldMap.data != nil:
		_, ok := c.worldMap.data.object(p.MapPoint.Object)
		return ok
	case p.MapPoint.Record && desc != nil:
		_, ok := desc.point(placeMission, p.Number)
		return ok
	}
	return true
}

// checkGuest validates the mission and its chain. Where the companion it
// lands joins follows from where the campaign meets him (joinCatalog.meeting).
func checkGuest(c Campaign, src *vfs.FS, d mod.MissionData, m mod.Mission) error {
	if m.Campaign() {
		return nil
	}
	address, _ := MissionMap(m.Number)
	switch {
	case m.Number%mainMissionStride == 0:
		return fmt.Errorf("number %d is a multiple of %d, the numbers of the campaign's main missions", m.Number, mainMissionStride)
	case slices.Contains(c.Side, m.Number) || slices.Contains(c.Offered, m.Number):
		return fmt.Errorf("number %d is a mission of this install's campaign", m.Number)
	}
	if _, err := src.ReadFile(address); err == nil {
		return fmt.Errorf("number %d is a map of this install (%s)", m.Number, address)
	}
	chain := d.Chain(m)
	root := chain[0]
	if !slices.Contains(c.Main, root.After) {
		return fmt.Errorf("after %d is not a main mission of this install's campaign, nor a guest mission of the active mods", root.After)
	}
	// An AutoGetMission list links the win for each starting hero, so the
	// win must open a town for every one of them.
	for _, k := range herokind.PictureOrder {
		hero := ""
		if len(c.Links[root.After]) != 0 {
			hero = " for a " + k.String()
		}
		_, next, ok := c.forHero(k).opensTown(root.After)
		switch {
		case next != -1:
			return fmt.Errorf("mission %d is followed by mission %d%s, not by a town. Set after to a win that opens a town", root.After, next, hero)
		case !ok:
			return fmt.Errorf("the win of mission %d opens no town%s. Set after to a win that opens a town", root.After, hero)
		}
	}
	return nil
}

// landingTown is the town of chapter a won mission m returns the campaign
// to: the town its chain's first win opens, or a campaign mission's own;
// the mission's number when no town follows.
func landingTown(c Campaign, d mod.MissionData, m mod.Mission) int {
	if m.Campaign() {
		if towns := c.missionTowns[m.Number]; len(towns) > 0 {
			return towns[0]
		}
		return m.Number
	}
	if chain := d.Chain(m); len(chain) > 0 {
		if town, ok := c.NextMission(chain[0].After); ok {
			return town.Mission
		}
	}
	return m.Number
}

// checkCompanion answers where the campaign meets the companion mission m
// lands, after its win: a refusal for a guest who is no companion of the
// campaign, and a warning line when the campaign meets him nowhere after it,
// so his record joins nowhere while the mission still plays.
func (f *FrontEnd) checkCompanion(c Campaign, d mod.MissionData, m mod.Mission) (string, error) {
	warning, err := f.companionWarning(c, d, m)
	if warning != nil {
		return warning.Error(), err
	}
	return "", err
}

func (f *FrontEnd) companionWarning(c Campaign, d mod.MissionData, m mod.Mission) (*mod.WordRefusal, error) {
	npc := m.Companion()
	if npc == 0 {
		return nil, nil
	}
	met := newTownInstall(f.Table, data.BodyList{}, c, nil).joins(mapHandovers(c, f.Archives.Containers, f.Table)...)
	if m.Guest != 0 && !met.holds(npc) {
		return nil, fmt.Errorf("companion %d is no companion of this install's campaign: no town grants him and no map hands him over", npc)
	}
	if _, ok := met.meeting(npc, landingTown(c, d, m)); !ok {
		log := itemFileError(m.Mod, m.File, m.Line, "companion %d of mission %d is met nowhere after it; his record joins nowhere", npc, m.Number)
		return mod.Refuse("editor.mod.warn.companion", log, m.Number, npc).ReadWith(func(rd mod.Reader) (string, []any) {
			return "editor.mod.warn.companion", []any{rd.MissionLabel(m.Number), rd.CharacterLabel(npc)}
		}), nil
	}
	return nil, nil
}

// checkGuestParty refuses a party member of guest mission m, whose chain ends
// in the town of chapter town, that the character catalog does not hold or
// that the one builder cannot build: a level the character has no row for,
// an item no cell of its kind holds, a name the install cannot draw.
func (f *FrontEnd) checkGuestParty(m mod.Mission, town int) error {
	for _, k := range herokind.PictureOrder {
		if !m.Heroes().Holds(k) {
			continue
		}
		ref := []mapload.PartyMember{{StartingHero: true, PlayerCharacter: true, Mage: k.Mage(), FigureDir: string(data.FigureDirFor(k.Mage(), k.Female()))}}
		for _, g := range m.ForHero(k).Party {
			if g.Hero {
				continue
			}
			if _, err := f.guestMember(g, town, ref); err != nil {
				return mod.WithWords(fmt.Errorf("%v for %s", err, k), err)
			}
		}
	}
	return nil
}

// guestLevelMissions is the width of one band of the composed npc rows: a
// composed record takes the row of band mission/40 (HERO-JOIN-120), so level
// L is the band of mission (L-1)*40.
const guestLevelMissions = 40

// guestMemberID maps an NPC identity or a mod character key to a party ID.
func guestMemberID(c mod.Character) string {
	if c.NPC != 0 {
		return (mapload.Membership{Kind: mapload.CompanionMember, Identity: int(c.NPC)}).ID(0)
	}
	return "char:" + c.Key
}

// guestMember builds member g of a guest party whose chain ends in the town
// of chapter town, resolved against ref, through the one builder of a
// persistent party member (DIV-4002).
func (f *FrontEnd) guestMember(g mod.GuestMember, town int, ref []mapload.PartyMember) (mapload.PartyMember, error) {
	return f.townInstall().guestMember(g, town, ref, f.textSelector())
}

// guestMember is the member g of the install's definitions; selector is the
// font a mod character's own name is encoded for.
func (in townInstall) guestMember(g mod.GuestMember, town int, ref []mapload.PartyMember, selector int) (mapload.PartyMember, error) {
	t := in.table
	c, ok := catalogCharacter(t, g.Character)
	if !ok {
		return mapload.PartyMember{}, mod.Refuse("editor.mod.why.character", fmt.Errorf(missingCharacter, g.Character), g.Character)
	}
	cells, worn, pack := rowGear(g.RowGear, t)
	s, err := guestSpec(t, c, g, cells, town)
	if err != nil {
		return mapload.PartyMember{}, err
	}
	if guestGearIsKit(g.Gear) {
		kit, ok := guestKit(t, s, ref, g.Gear)
		if !ok {
			return mapload.PartyMember{}, fmt.Errorf("character %q has no %s kit in the Humans rows", g.Character, g.Gear)
		}
		for pos, cell := range kit {
			if _, named := s.Cells[pos]; !named {
				if s.Cells == nil {
					s.Cells = map[int]string{}
				}
				s.Cells[pos] = cell
			}
		}
	}
	name, err := in.guestName(c, s, selector)
	if err != nil {
		return mapload.PartyMember{}, err
	}
	member, ok := in.character(s, name, ref)
	if !ok {
		return mapload.PartyMember{}, fmt.Errorf("character %q has no valid Humans definition with a unique server id and resolvable equipment", g.Character)
	}
	if len(worn) > 0 || len(pack) > 0 {
		if err := mapload.WearPartyCells(&member, worn, pack, t, materializeStartingWeapon); err != nil {
			return mapload.PartyMember{}, fmt.Errorf("character %q: %v", g.Character, err)
		}
	}
	member.ID = guestMemberID(c)
	return member, nil
}

// guestName is the name of character c built by s, empty for that of his row;
// selector is the font a mod character's own name is encoded for.
func (in townInstall) guestName(c mod.Character, s mapload.CharacterSpec, selector int) (string, error) {
	name := ""
	if c.NPC == 0 && c.Name != "" {
		var err error
		if name, err = encodeSaveLabel(c.Name, selector); err != nil {
			return "", fmt.Errorf("character %q: the name %q cannot be drawn by this install: %v", c.Key, c.Name, err)
		}
	}
	// A record that is one definition row is one named person; the town's
	// companion line names only the composed archetypes.
	if _, direct := in.table.NPC.ServerID(c.NPC); c.NPC != 0 && (s.Row > 0 || direct) {
		e, _ := in.table.NPCCatalog.Entry(c.NPC)
		name = e.Name
		if name == "" {
			name = in.localizedNPC(int(c.NPC)-1, c.Key)
		}
	}
	return name, nil
}

// guestSpec is what the builder builds for member g, character c of the
// catalog: an npc record resolved at its level's band, or by default for the
// town's chapter as the town grants it; a mod character's row, or the row of
// its family at the level, by default the band of the town's chapter; with
// the face c sets and the cells of g's gear (rowGear).
func guestSpec(t *mapload.Table, c mod.Character, g mod.GuestMember, cells map[int]string, town int) (mapload.CharacterSpec, error) {
	s := mapload.CharacterSpec{NPC: c.NPC, Face: c.Face, Cells: cells}
	if t == nil || t.Humans == nil {
		return s, fmt.Errorf("character %q has no Humans collection", g.Character)
	}
	if c.NPC != 0 {
		s.Mission = town
		if g.Level > 0 {
			if _, direct := t.NPC.ServerID(c.NPC); direct {
				return s, fmt.Errorf("character %q is one definition row; it takes no level", g.Character)
			}
			s.Mission = (g.Level - 1) * guestLevelMissions
		}
		_, direct := t.NPC.ServerID(c.NPC)
		_, _, composed := t.NPC.ComposedArchetype(c.NPC, false, false)
		if !direct && !composed {
			portrait := CatalogFaces(t)[c.NPC]
			selector := herokind.Of(portrait.Tokens.Has(data.NPCTokenMage), portrait.Tokens.Has(data.NPCTokenFemale)).Index()
			// DIV-4003: a dialogue-only record borrows an archetype's row.
			level := g.Level
			if level == 0 {
				level = min(town/guestLevelMissions+1, mod.MaxGuestLevel)
			}
			name := data.ChargenBaseNames()[selector]
			if level > 1 {
				name = fmt.Sprintf("%s_%d", name, level)
			}
			row, err := levelRow(t.Humans, name, 0, town)
			if err != nil {
				return s, fmt.Errorf("character %q has no DataBinID; default: %v", g.Character, err)
			}
			s.Row = row
			if s.Face == 0 && portrait.Kind == data.NPCFigure {
				s.Face = int32(portrait.Face)
			}
		}
	} else {
		row, err := levelRow(t.Humans, c.Row, g.Level, town)
		if err != nil {
			return s, fmt.Errorf("character %q: %v", g.Character, err)
		}
		s.Row = row
	}
	if err := mapload.CheckAuthoredCells(t, s.Cells); err != nil {
		return s, fmt.Errorf("character %q: no item of its cell is %v", g.Character, err)
	}
	return s, nil
}

// rowGear is the gear g a mission row gives one character, in the cells of a
// person's row, for a party member and an adjustment alike: cells are the
// cells g names (the weapon, the shield and, when Armour is set, all eight
// armour cells, those it does not name emptied); worn are its Wear items
// sorted into cells (mapload.PartyItemCells), which he wears over what the
// cells give him; pack the Wear items no cell takes, then Pack.
func rowGear(g mod.RowGear, t *mapload.Table) (cells, worn map[int]string, pack []string) {
	if len(g.Wear) > 0 && t != nil {
		worn, pack = mapload.PartyItemCells(g.Wear, t)
	}
	return gearCells(modCellNames(g, t)), worn, append(pack, g.Pack...)
}

func modCellNames(g mod.RowGear, t *mapload.Table) mod.RowGear {
	g = g.Clone()
	for _, cell := range []*string{g.Weapon, g.Shield} {
		if cell != nil {
			*cell = mapload.ModItemCell(*cell, t)
		}
	}
	for i, cell := range g.Armour {
		g.Armour[i] = mapload.ModItemCell(cell, t)
	}
	return g
}

// gearCells are the cells g names; nil when it names none.
func gearCells(g mod.RowGear) map[int]string {
	cells := map[int]string{}
	if g.Weapon != nil {
		cells[data.HumanCellWeapon] = *g.Weapon
	}
	if g.Shield != nil {
		cells[data.HumanCellShield] = *g.Shield
	}
	if g.Armour != nil {
		for cell := data.HumanCellArmour; cell < data.HumanCellCount; cell++ {
			cells[cell] = ""
			if i := cell - data.HumanCellArmour; i < len(g.Armour) {
				cells[cell] = g.Armour[i]
			}
		}
	}
	if len(cells) == 0 {
		return nil
	}
	return cells
}

// levelRow is the row name names at level: the row of that name when no level
// is set, else the row of its family named family_level, the family's band
// for the town's chapter when no level is set and name is a family. A family of
// the second game has its rows by the stage (stageFamily).
func levelRow(c data.Collection, name string, level, town int) (int, error) {
	rows := characterRows(c, name)
	if stages := stageFamily(c, name); len(rows) == 0 && stages != nil {
		if level == 0 {
			level = nearestLevel(stages, stageLevels.of(town))
		}
		if level > len(stages) || stages[level-1] == 0 {
			return 0, fmt.Errorf("the family %q has no row of level %d", name, level)
		}
		return stages[level-1], nil
	}
	if len(rows) == 0 {
		return 0, fmt.Errorf("no definition row is named %q, nor is %q a family of tier rows", name, name)
	}
	family := name
	if data.SameName(c.EntryName(rows[0]), name) {
		if level == 0 {
			return rows[0], nil
		}
		at := strings.LastIndexAny(name, "_ ")
		if at <= 0 || !allDigits(name[at+1:]) {
			return 0, fmt.Errorf("the row %q is no tier of a family; it takes no level", name)
		}
		family = name[:at]
	}
	if level == 0 {
		level = min(town/guestLevelMissions+1, mod.MaxGuestLevel)
	}
	want := fmt.Sprintf("%s_%d", family, level)
	if i := data.FindByName(c, want); i != data.NotFound {
		return i, nil
	}
	return 0, fmt.Errorf("no definition row is named %q, the row of level %d of %q", want, level, family)
}

// guestParty builds the party link m opens with in a chain that ends in the
// town of chapter town, against ref, the waiting party. A member m names
// comes from continuing (the previous link's party, a stash's records), else
// from the registry. Only a key never met is built and takes
// the row's grants (at a new game's start, every member). The first member
// leads: the mission's player character is she.
func (f *FrontEnd) guestParty(m mod.Mission, town int, ref, continuing []mapload.PartyMember, newGame bool) ([]mapload.PartyMember, error) {
	return f.townInstall().guestParty(f.Town, m, town, ref, continuing, newGame, f.textSelector())
}

// guestParty is the party over the install's definitions and the registry of
// from; selector is the font a mod character's own name is encoded for.
func (in townInstall) guestParty(from *Town, m mod.Mission, town int, ref, continuing []mapload.PartyMember, newGame bool, selector int) ([]mapload.PartyMember, error) {
	if m.MainParty {
		// The main party plays the link as it stands: ref is the waiting
		// party, which no stash holds while the main party plays.
		if len(ref) == 0 {
			return nil, fmt.Errorf("the party has no member to play mission %d", m.Number)
		}
		return mapload.CloneParty(ref), nil
	}
	again := from.heroes(slices.Concat(continuing, ref)).lookup
	var party []mapload.PartyMember
	if len(m.Party) == 0 {
		member, ok := again(companionKey(m.Guest))
		// The companion comes as the campaign would hand him over at the
		// town the chain ends in; a row of the old form names that chapter.
		chapter := m.Chapter
		if chapter == 0 {
			chapter = town
		}
		if !ok {
			member, ok = townCompanion(in, chapter, m.Guest, ref)
			member.ID = companionKey(m.Guest)
		}
		if !ok {
			return nil, fmt.Errorf("companion %d of chapter %d is not built for this party", m.Guest, chapter)
		}
		party = append(party, member)
	}
	for _, g := range m.Party {
		var member mapload.PartyMember
		built := newGame
		if g.Hero {
			hero := mapload.StartingHero(mapload.OwnParty(ref))
			ok := false
			if member, ok = again(hero.ID); !ok {
				if hero.Hero == (data.Hero{}) {
					return nil, fmt.Errorf("the party has no hero to play mission %d", m.Number)
				}
				member = hero
			}
		} else {
			c, _ := catalogCharacter(in.table, g.Character)
			ok := false
			if member, ok = again(guestMemberID(c)); !ok {
				var err error
				if member, err = in.guestMember(g, town, ref, selector); err != nil {
					return nil, err
				}
				built = true
			}
		}
		if built {
			if err := grantGuestMember(&member, g, in.table); err != nil {
				return nil, fmt.Errorf("party member %s: %v", g.ID(), err)
			}
		}
		party = append(party, member)
	}
	for i := range party {
		party[i].StartingHero = i == 0
		party[i].PlayerCharacter = true
	}
	return party, nil
}

// grantGuestMember gives member p what its row g asks beyond the character:
// each row of mod.GuestRows the member asks for runs its step of
// guestRowSteps, in the order of the rows. The best gear is the last row, so
// what it derives counts the skills and the book.
func grantGuestMember(p *mapload.PartyMember, g mod.GuestMember, table *mapload.Table) error {
	for i, r := range mod.GuestRows {
		if !r.Has(g) {
			continue
		}
		if err := guestRowSteps[i].grant(p, g, table); err != nil {
			return err
		}
	}
	return nil
}

// modMapInspector is the map editor's inspector over this front end's tables,
// the rule table's one reader at the mod load.
func (f *FrontEnd) modMapInspector() (*MapInspector, error) {
	// The structure set is the one the front end holds, with the mods' rows
	// the structures step added; the install's registry alone reaches none
	// of them.
	structures := f.Structures
	if structures == nil {
		var err error
		structures, err = f.Archives.mapChecks.structureSet(f.Archives.Containers)
		if errors.Is(err, fs.ErrNotExist) {
			structures, err = nil, nil // the structure-kind rule has no table to hold the map against
		}
		if err != nil {
			return nil, err
		}
	}
	return &MapInspector{archives: f.Archives, table: f.Table, structures: structures, modTable: f.Table != nil && !f.Table.Mods.Set.Empty()}, nil
}

// playsAnyway reports the rule of an error that does not stop a mod's LOAD.
func playsAnyway(id string) bool {
	return slices.ContainsFunc(mapRules, func(r mapRule) bool { return r.ID == id && r.Plays })
}

// checkModMaps runs the map editor's rule table over the map of every mission
// the mods declare, with the texts that mission ships. An error finding
// refuses the mission; the lines of the warnings come back.
func (f *FrontEnd) checkModMaps(d mod.MissionData) ([]string, error) {
	warnings, err := f.modMapWarnings(d)
	return warnings.Lines(), err
}

func (f *FrontEnd) modMapWarnings(d mod.MissionData) (mod.Warnings, error) {
	var x *MapInspector
	var warnings mod.Warnings
	for _, m := range d.Missions {
		// A world map with mission cards draws a row's title on the card; one
		// without them takes its own text table, and no font is named.
		if m.Title != "" &&
			!ui.WorldMapTitleFits(f.worldMapCardFont(), EncodeModText(m.Title, f.textSelector())) {
			long := itemFileError(m.Mod, m.File, m.Line, "title %q is wider than the world map card, which cuts it; shorten it", m.Title)
			warnings = append(warnings, mod.Refuse("editor.mod.warn.title", long, m.Title))
		}
		if m.Campaign() && m.Map == "" {
			continue
		}
		kept := f.Archives.mapChecks.answer(m)
		if !kept.checked {
			if x == nil {
				var err error
				if x, err = f.modMapInspector(); err != nil {
					return nil, err
				}
			}
			address, _ := MissionMap(m.Number)
			kept.findings, kept.checked = x.CheckModMap(m, address), true
		}
		var refusals []string
		for _, finding := range kept.findings {
			if finding.Error && !playsAnyway(finding.Rule) {
				refusals = append(refusals, finding.Line())
				continue
			}
			// A note that a check does not apply asks nothing of the mod;
			// the editor's report of the map still lists it.
			if finding.Rule == ruleSkipped {
				continue
			}
			warning := itemFileError(m.Mod, m.File, m.Line, "map %s: %s", m.Map, finding.Line())
			if m.Map != "" && !strings.ContainsAny(m.Map, " \t\r\n\f") &&
				(finding.Kind == "" || finding.Index >= 0) &&
				(!finding.HasCell || finding.Cell.X >= 0 && finding.Cell.Y >= 0) {
				file, text := m.Map, finding.Text
				warning = mod.Refuse("editor.mod.warn.mapplain", warning, file, text).ReadWith(func(rd mod.Reader) (string, []any) {
					if name := rd.MissionOf(file); name != "" {
						return "editor.mod.warn.map", []any{name, file, text}
					}
					return "editor.mod.warn.mapplain", []any{file, text}
				})
			}
			warnings = append(warnings, warning)
		}
		if len(refusals) > 0 {
			return nil, itemFileError(m.Mod, m.File, m.Line, "map %s: %s", m.Map, strings.Join(refusals, "; "))
		}
	}
	return warnings, nil
}

// checkReplacing refuses a replacing mission whose number is no mission of
// this install's campaign or whose map the mission build refuses.
func (f *FrontEnd) checkReplacing(m mod.Mission, address string) error {
	c := f.Campaign.Value()
	if m.Kind == mod.MissionReplace || m.Map == "" || containsMission(c.Main, m.Number) || containsMission(c.Side, m.Number) || containsMission(c.Offered, m.Number) {
		if err := f.installedCampaignMap(m.Number, address); err != nil {
			return err
		}
	} else if _, err := f.Archives.Containers.ReadFile(address); err == nil {
		return fmt.Errorf("number %d is a map of this install (%s)", m.Number, address)
	}
	if m.Map == "" {
		return nil
	}
	kept := f.Archives.mapChecks.answer(m)
	if kept.opened {
		return nil
	}
	if _, err := MapOpener(f.Archives.Game())(m.MapBytes); err != nil {
		return fmt.Errorf("map %s: %v", m.Map, err)
	}
	kept.opened = true
	return nil
}

// campaignMap is the counterpart test of a mod's map: nil when mission n is
// a mission of this install's campaign whose map the install holds at
// MissionMap(n), and the reason otherwise.
func (f *FrontEnd) campaignMap(n int) error {
	address, ok := MissionMap(n)
	if !ok {
		return fmt.Errorf("number %d is no mission number", n)
	}
	return f.installedCampaignMap(n, address)
}

// installedCampaignMap refuses a number that is no mission of this install's
// campaign, or whose map at address the install does not hold. A mod's own
// campaign answers for its own missions' maps, which the mod serves.
func (f *FrontEnd) installedCampaignMap(n int, address string) error {
	if f.modCampaign() {
		c := f.Campaign.Value()
		if containsMission(c.Main, n) || containsMission(c.Side, n) || containsMission(c.Offered, n) {
			return nil
		}
		return fmt.Errorf("number %d is no mission of this campaign", n)
	}
	numbers := missionNumbersOf(campaignOf(f.Archives.Game()), f.Campaign.Value(), f.Archives.Containers)
	return numbers.Check(f.Archives.Containers, n, address)
}

// startGuestMission is the guest half of the win of mission n: when a mod
// mission plays after it, the campaign is written as the town SAV of this
// moment and the guest party is built as the town would grant its members.
// It answers the mission to open, or zero and the reason none opens.
func (f *FrontEnd) startGuestMission(n int, w *sim.World, assigned *mod.Mission, waiting []mapload.PartyMember, candidate *restoreCandidate) (int, string) {
	if candidate != nil {
		draft := *f
		draft.CampaignSession = CampaignSession{}
		draft.CampaignSession.adopt(candidate)
		f = &draft
	}
	if f.Table == nil {
		return 0, ""
	}
	missions := f.Table.Mods.Missions
	if assigned == nil {
		waiting = f.Carried
	}
	kind := campaignHero(nil, waiting)
	m, ok := missions.AfterWin(n, kind)
	if assigned != nil {
		m, ok = assigned.ForHero(kind), true
	}
	if !ok {
		return 0, ""
	}
	// A mission started by its number plays for the heroes it names.
	direct := directGuest(assigned)
	if direct && !m.Heroes().Holds(kind) {
		return 0, fmt.Sprintf("mod %q: mission %d plays for %s, and this hero is a %s", m.Mod, m.Number, m.Heroes(), kind)
	}
	for pending, count := f.missionIdentity(n).record, 0; pending != nil; pending, count = pending.previous, count+1 {
		if count >= maxWaitingGuests-1 {
			return 0, fmt.Sprintf("mod %q: the waiting guest limit is %d", m.Mod, maxWaitingGuests)
		}
	}
	in := f.townInstall()
	// The chain ends in the town the win before its first link opens, also
	// when a link the main party played starts this one.
	town := landingTown(in.campaign, missions, m)
	if assigned != nil {
		town = m.Number
	}
	party, err := f.guestParty(m, town, waiting, nil, candidate != nil)
	if err != nil {
		return 0, fmt.Sprintf("mod %q: %v", m.Mod, err)
	}
	g := &guestMission{mission: m, start: party[0], rest: party[1:], chain: missions.ForHero(kind).Chain(m),
		direct: direct}
	if g.main() {
		g.rest = nil
	}
	if missions.Follows(m.Number) {
		p := mapload.StartingHero(waiting)
		g.hero = &guestHero{Mage: p.Mage, FigureDir: p.FigureDir}
	} else if m.GuestParty() {
		g.hero = heroOfKind(kind)
	}
	// Only a campaign mission's party waits where the campaign stands.
	waits := assigned != nil && m.Campaign()
	if assigned == nil {
		f.Town.Arrive()
		f.retainReturnCity(in, n, w)
	}
	if g.main() {
		// No party waits: the campaign goes on in the session, and the
		// records waiting to join stay below the link.
		g.previous = f.Town.guest
		f.Town.guest = g
		if candidate != nil {
			candidate.guest = g
		}
		return m.Number, ""
	}
	draft := *f
	t := *f.Town
	draft.Town, draft.Carried = &t, waiting
	if g.direct {
		// Only the stash arrives: the mission starts over the town as it is.
		t.records.children = slices.Clone(t.records.children)
		t.Arrive()
	}
	t.open = true
	var s Snapshot
	mode := captureTimer
	if candidate != nil {
		mode = captureNewGameGuest
	}
	err = draft.captureSave(mode, false, func(c Snapshot, _ string) error {
		s = c
		if waits {
			s.Open = f.Town.Open()
		}
		s.guestWaiting = waits
		return nil
	})
	if err == nil {
		if g.stash, _, err = draft.playerMissionSave(s, "guest"); err == nil {
			f.Town.guest = g
			if candidate != nil {
				candidate.guest = g
			}
			return m.Number, ""
		}
	}
	return 0, fmt.Sprintf("mod %q: the waiting party could not be written: %v", m.Mod, err)
}

// currentGuest is the supplement's record of a guest party: the mod and the
// link under way, the stash while the chain runs, the party at the link's
// start (Start and Party), the guest who joins as she ended her link once it
// is won, and the waiting party's starting hero when a link follows the
// first for some hero. A save of a chain of one link writes neither Party
// nor Hero.
type currentGuest struct {
	Mod      string
	Key      string
	Number   int
	Stash    []byte               `json:",omitempty"`
	Start    *currentPartyMember  `json:",omitempty"`
	Member   *currentPartyMember  `json:",omitempty"`
	Party    []currentPartyMember `json:",omitempty"`
	Hero     *guestHero           `json:",omitempty"`
	Previous *currentGuest        `json:",omitempty"`
	// Fallen is absent from an older save, which reads as none.
	Fallen []string `json:",omitempty"`
	// Placed is absent from an older save, whose map placed the waiting
	// companions with its own values: none takes them home.
	Placed []string `json:",omitempty"`
	// Direct is absent from a save written before a mission could start by
	// its number with a party, which reads as a mission a win opened.
	Direct bool `json:",omitempty"`
}

func (g *guestMission) record() *currentGuest {
	if g == nil {
		return nil
	}
	start := captureCurrentParty(0, g.start)
	r := &currentGuest{Mod: g.mission.Mod, Key: g.mission.Key, Number: g.mission.Number, Stash: slices.Clone(g.stash), Start: &start}
	r.Previous, r.Direct, r.Fallen, r.Placed = g.previous.record(), g.direct, slices.Clone(g.fallen), slices.Clone(g.placed)
	if g.member != nil {
		m := captureCurrentParty(0, *g.member)
		r.Member = &m
	}
	for _, p := range g.rest {
		r.Party = append(r.Party, captureCurrentParty(0, p))
	}
	if g.hero != nil {
		h := *g.hero
		r.Hero = &h
	}
	return r
}

// restoreGuest is the guest a save records, checked against the missions the
// active mods declare. A save of a mod mission or of a waiting guest loads
// only under the mod that declares that mission; the chain is the declared
// chain that mission ends.
func restoreGuest(s *currentSessionData, mods mapload.ModContext) (*guestMission, error) {
	if s == nil || s.Guest == nil {
		return nil, nil
	}
	r := s.Guest
	for p, depth := r, 0; p != nil; p, depth = p.Previous, depth+1 {
		if depth >= maxReadGuests {
			return nil, fmt.Errorf("too many waiting guests")
		}
	}
	m, ok := mods.Missions.Find(r.Mod, r.Key)
	if !ok {
		return nil, missionLoadError{word: "load.mods.guest_gone", name: r.Key, mod: r.Mod}
	}
	if m.Number != r.Number {
		return nil, missionLoadError{word: "load.mods.guest_moved", name: r.Key, mod: r.Mod}
	}
	g := &guestMission{mission: m, chain: mods.Missions.Chain(m), direct: r.Direct && !m.Campaign()}
	if r.Previous != nil {
		var err error
		g.previous, err = restoreGuest(&currentSessionData{Guest: r.Previous}, mods)
		if err != nil {
			return nil, err
		}
	}
	// A link the main party plays has no stash and lands no one.
	main := r.Stash == nil && r.Member == nil && len(r.Party) == 0 && m.MainParty && !m.Campaign()
	switch {
	case r.Start == nil || r.Stash == nil && r.Member == nil && !main,
		r.Member != nil && r.Stash == nil && !m.GuestParty(),
		r.Stash == nil && !main && (len(r.Party) != 0 || r.Hero != nil),
		len(r.Party) >= mod.MaxGuestParty:
		return nil, fmt.Errorf("invalid current guest record of mod %q", r.Mod)
	}
	g.stash, g.start = slices.Clone(r.Stash), r.Start.restore()
	for _, p := range r.Party {
		g.rest = append(g.rest, p.restore())
	}
	if r.Hero != nil {
		h := *r.Hero
		g.hero = &h
	}
	if r.Stash != nil {
		kind := campaignHero(g, g.party())
		m = m.ForHero(kind)
		g.mission, g.chain = m, mods.Missions.ForHero(kind).Chain(m)
	}
	if r.Stash != nil && len(r.Fallen) < maxReadGuests {
		g.fallen = slices.Clone(r.Fallen)
	}
	if len(r.Placed) < 2*maxReadGuests {
		g.placed = slices.Clone(r.Placed)
	}
	if r.Member != nil {
		member := r.Member.restore()
		if r.Stash != nil {
			// A save of a running link written when a chain kept one record
			// holds the record of the earlier link that landed him.
			i := slices.IndexFunc(g.chain, func(l mod.Mission) bool {
				return l.Number != m.Number && l.Companion() == member.CompanionID()
			})
			if i < 0 {
				return nil, fmt.Errorf("current guest record of mod %q names companion %d, whom no earlier link lands", r.Mod, member.CompanionID())
			}
			g.previous = g.withWaiting(g.chain[i], r.Start.restore(), member)
		} else if npc := m.Companion(); npc != 0 && member.CompanionID() != npc && !slices.Contains(g.placed, registryKey(member)) {
			return nil, fmt.Errorf("current guest record of mod %q names companion %d, not %d", r.Mod, member.CompanionID(), npc)
		} else {
			g.member = &member
		}
	}
	return g, nil
}
