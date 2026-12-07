package game

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/herokind"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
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
	// member is the guest who joins, as she ended her link, waiting for the
	// town's grant; nil while her link runs.
	member *mapload.PartyMember
	// chain is the links from the first to mission; empty is mission alone.
	chain []mod.Mission
	// hero is the waiting party's starting hero, which chooses a later link
	// and which its npc records resolve against; nil when no link follows the
	// first for any hero.
	hero     *guestHero
	previous *guestMission
	// direct marks a mod's own mission started by its number: no win opened
	// it, so its win brings the waiting party to the town with no link after.
	direct bool
}

// assigned reports that the party was given to the mission at its start
// instead of by the win before it: a campaign mission, or a direct start.
func (g *guestMission) assigned() bool { return g.mission.Campaign() || g.direct }

// guestHero is the class and figure of the waiting party's starting hero.
type guestHero struct {
	Mage      bool
	FigureDir string
}

const maxWaitingGuests = 64

// links are the chain's links from the first through the current one.
func (g *guestMission) links() []mod.Mission {
	if len(g.chain) == 0 {
		return []mod.Mission{g.mission}
	}
	return g.chain
}

// joiner is the link of the chain whose guest joins the town: the one link
// in the guest form.
func (g *guestMission) joiner() (mod.Mission, bool) {
	for _, m := range g.links() {
		if m.Guest != 0 {
			return m, true
		}
	}
	return mod.Mission{}, false
}

// party is the guest party the current link began with.
func (g *guestMission) party() []mapload.PartyMember {
	return mapload.CloneParty(append([]mapload.PartyMember{g.start}, g.rest...))
}

// joining is the guest the town of chapter grants as companion npc, as she
// ended her mission, when one is waiting.
func (g *guestMission) joining(chapter, npc int) (mapload.PartyMember, bool) {
	if g == nil {
		return mapload.PartyMember{}, false
	}
	if j, ok := g.joiner(); g.member == nil || !ok || j.Chapter != chapter || j.Guest != npc {
		return g.previous.joining(chapter, npc)
	}
	m := mapload.CloneParty([]mapload.PartyMember{*g.member})[0]
	m.StartingHero = false
	return m, true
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

// SetModMissions records the missions the mods declare and serves each one's
// map and texts under its own mission number on this front end's filesystem:
// a guest mission under a number of its own, a replacing mission over the
// install's campaign mission. A declaration the campaign, the install or the
// character catalog does not bear out, or whose map the map editor's rule
// table reports an error for, is refused with the mod, the file and the line
// (DIV-3256). The warnings of the same rules refuse nothing and come back as
// lines naming the same mod, file and line. It runs once, after SetMods and
// the other mod tables and before any game is opened.
func (f *FrontEnd) SetModMissions(d mod.MissionData) (warnings []string, err error) {
	_, warnings, err = f.setModMissions(d, nil)
	return warnings, err
}

// setModMissions is SetModMissions answering the missions a later mod
// replaced. The file form's maps are admitted first by the counterpart test
// campaignMap, a file without a counterpart coming back as a warning; then
// the records merge through mod.MergeMissions. handed are the mission
// numbers the mods' town rows hand out, which reach an added mission.
func (f *FrontEnd) setModMissions(declared mod.MissionData, handed []int) ([]mod.Override, []string, error) {
	if declared.Empty() {
		return nil, nil, nil
	}
	if f == nil || f.Table == nil || f.Archives == nil || f.Archives.Containers == nil {
		return nil, nil, errors.New("the front end has no definition table or archives to carry the mods' missions")
	}
	declared, unmatched, err := declared.Listed(f.campaignMap)
	if err != nil {
		return nil, nil, err
	}
	f.Table.Mods.Set = f.Table.Mods.Set.Settled(declared)
	f.Archives.mapChecks.settle(f.Table.Mods.Set)
	if declared.Empty() {
		return nil, unmatched, nil
	}
	declared.HandedOut = handed
	d, overrides, err := mod.MergeMissions(declared)
	if err != nil {
		return nil, nil, err
	}
	spine := f.Campaign.Value()
	held := campaignOf(f.Archives.Game()).missionNumbers(spine, f.Archives.Containers)
	spine.Main, spine.Side, spine.Offered = held.Main, held.Side, held.Offered
	c, err := spine.withModMissions(d)
	if err != nil {
		return nil, nil, err
	}
	src := f.Archives.Containers
	for _, m := range d.Missions {
		bad := func(format string, args ...any) error {
			return itemFileError(m.Mod, m.File, m.Line, format, args...)
		}
		address, _ := MissionMap(m.Number)
		if m.Campaign() {
			if err := f.checkReplacing(m, address); err != nil {
				return nil, nil, bad("%v", err)
			}
			if err := checkGuest(c, src, d, m); err != nil {
				return nil, nil, bad("%v", err)
			}
			if err := f.checkGuestParty(m, m.Number); err != nil {
				return nil, nil, bad("%v", err)
			}
			continue
		}
		if err := checkGuest(c, src, d, m); err != nil {
			return nil, nil, bad("%v", err)
		}
		town, _ := c.NextMission(d.Chain(m)[0].After)
		if err := f.checkGuestParty(m, town.Mission); err != nil {
			return nil, nil, itemFileError(m.Mod, m.File, m.PartyLine, "%v", err)
		}
	}
	warnings, err := f.checkModMaps(d)
	if err != nil {
		return nil, nil, err
	}
	warnings = append(unmatched, warnings...)
	files := f.modFileLayer(mod.Precedence{}, nil)
	selector := LanguageSelector(src)
	for _, m := range d.Missions {
		if err := files.checkDialogueVoices(m); err != nil {
			return nil, nil, err
		}
		serve := func(address string, b []byte) error {
			return files.serveBytes(m.Mod, m.File, address, b)
		}
		address, _ := MissionMap(m.Number)
		if m.Map != "" || len(m.MapBytes) != 0 {
			if err := serve(address, m.MapBytes); err != nil {
				return nil, nil, err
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
			if err := serve(dir+name, EncodeInstallTextFile(pages[name].Bytes, selector)); err != nil {
				return nil, nil, err
			}
		}
		for _, name := range slices.Sorted(maps.Keys(m.DialogueFiles)) {
			if err := serve(dir+"dialogs/"+name+".toml", m.DialogueFiles[name]); err != nil {
				return nil, nil, err
			}
		}
		if m.Title != "" {
			if err := serve(dir+titlePage, []byte(EncodeModText(m.Title, selector))); err != nil {
				return nil, nil, err
			}
		}
		if m.Brief != "" {
			if err := serve(dir+briefingPage, []byte(EncodeModText(m.Brief, selector))); err != nil {
				return nil, nil, err
			}
		}
	}
	f.Table.Mods.Missions = d
	f.Campaign = resolved(c, nil)
	if f.Town != nil {
		f.Town.camp = c
	}
	return overrides, warnings, nil
}

// checkGuest validates the mission and chain, then checks the joining guest
// against the campaign's town and companion grant.
func checkGuest(c Campaign, src *vfs.FS, d mod.MissionData, m mod.Mission) error {
	if m.Campaign() {
		if m.Guest == 0 {
			return nil
		}
		towns := c.missionTowns[m.Number]
		if len(towns) == 0 {
			return fmt.Errorf("the win of mission %d opens no town for companion %d", m.Number, m.Guest)
		}
		for _, town := range towns {
			if err := checkGuestTown(c, m, m.Number, town); err != nil {
				return err
			}
		}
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
	offer, next, ok := c.opensTown(root.After)
	switch {
	case next != -1:
		return fmt.Errorf("mission %d is followed by mission %d, not by a town", root.After, next)
	case !ok:
		return fmt.Errorf("the win of mission %d opens no town", root.After)
	}
	joiners := 0
	for _, link := range chain {
		if link.Guest != 0 {
			joiners++
		}
	}
	if joiners > 1 {
		return fmt.Errorf("the chain of missions %s holds %d guests who join; one guest of a chain joins the town", chainText(chain), joiners)
	}
	return checkGuestTown(c, m, root.After, offer.Mission)
}

func checkGuestTown(c Campaign, m mod.Mission, won, town int) error {
	if m.Guest == 0 {
		return nil
	}
	if town != m.Chapter {
		return fmt.Errorf("the win of mission %d opens the town of chapter %d, not chapter %d", won, town, m.Chapter)
	}
	if !slices.Contains(c.Chapters[m.Chapter].AddHero, m.Guest) {
		return fmt.Errorf("the town of chapter %d does not grant companion %d", m.Chapter, m.Guest)
	}
	return nil
}

// chainText names the links of a chain in order.
func chainText(chain []mod.Mission) string {
	parts := make([]string, len(chain))
	for i, m := range chain {
		parts[i] = strconv.Itoa(m.Number)
	}
	return strings.Join(parts, ", ")
}

// checkGuestParty refuses a party member of guest mission m, whose chain ends
// in the town of chapter town, that the character catalog does not hold or
// that the one builder cannot build: a level the character has no row for,
// an item no cell of its kind holds, a name the install cannot draw.
func (f *FrontEnd) checkGuestParty(m mod.Mission, town int) error {
	ref := []mapload.PartyMember{{StartingHero: true, PlayerCharacter: true}}
	for _, g := range m.Party {
		if g.Hero {
			continue
		}
		if _, err := f.guestMember(g, town, ref); err != nil {
			return err
		}
	}
	return nil
}

// guestLevelMissions is the width of one band of the composed npc rows: a
// composed record takes the row of band mission/40 (HERO-JOIN-120), so level
// L is the band of mission (L-1)*40.
const guestLevelMissions = 40

// guestMemberID is the party identity of a guest member: the npc record's
// own for a record of npc.reg, else the mod character's key.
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
		return mapload.PartyMember{}, fmt.Errorf("character %q is not in the character catalog (npc<n> of npc.reg, or the key of a mod's [[character]])", g.Character)
	}
	s, err := guestSpec(t, c, g, town)
	if err != nil {
		return mapload.PartyMember{}, err
	}
	name := ""
	if c.NPC == 0 && c.Name != "" {
		if name, err = encodeSaveLabel(c.Name, selector); err != nil {
			return mapload.PartyMember{}, fmt.Errorf("character %q: the name %q cannot be drawn by this install: %v", g.Character, c.Name, err)
		}
	}
	// A record that is one definition row is one named person; the town's
	// companion line names only the composed archetypes.
	if _, direct := t.NPC.ServerID(c.NPC); c.NPC != 0 && (s.Row > 0 || direct) {
		e, _ := t.NPCCatalog.Entry(c.NPC)
		name = e.Name
		if name == "" {
			name = in.localizedNPC(int(c.NPC)-1, c.Key)
		}
	}
	member, ok := in.character(s, name, ref)
	if !ok {
		return mapload.PartyMember{}, fmt.Errorf("character %q has no valid Humans definition with a unique server id and resolvable equipment", g.Character)
	}
	member.ID = guestMemberID(c)
	return member, nil
}

// guestSpec is what the builder builds for member g, character c of the
// catalog: an npc record resolved at its level's band, or by default for the
// town's chapter as the town grants it; a mod character's row, or the row of
// its family at the level, by default the band of the town's chapter; with
// the face c sets and the cells g sets.
func guestSpec(t *mapload.Table, c mod.Character, g mod.GuestMember, town int) (mapload.CharacterSpec, error) {
	s := mapload.CharacterSpec{NPC: c.NPC, Face: c.Face, Cells: guestCells(g)}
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
	if err := mapload.CheckCharacterCells(t, s.Cells); err != nil {
		return s, fmt.Errorf("character %q: no item of its cell is %v", g.Character, err)
	}
	return s, nil
}

// guestCells are the equipment cells g sets: the weapon, the shield and, when
// armour is set, all eight armour cells, those it does not name emptied.
func guestCells(g mod.GuestMember) map[int]string {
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
// for the town's chapter when no level is set and name is a family.
func levelRow(c data.Collection, name string, level, town int) (int, error) {
	rows := characterRows(c, name)
	if len(rows) == 0 {
		return 0, fmt.Errorf("no definition row is named %q, nor is %q a family of tier rows", name, name)
	}
	family := name
	if c.EntryName(rows[0]) == name {
		if level == 0 {
			return rows[0], nil
		}
		at := strings.LastIndexByte(name, '_')
		if at <= 0 || !allDigits(name[at+1:]) {
			return 0, fmt.Errorf("the row %q is no tier of a family; it takes no level", name)
		}
		family = name[:at]
	}
	if level == 0 {
		level = min(town/guestLevelMissions+1, mod.MaxGuestLevel)
	}
	want := fmt.Sprintf("%s_%d", family, level)
	for _, i := range characterRows(c, want) {
		if c.EntryName(i) == want {
			return i, nil
		}
	}
	return 0, fmt.Errorf("no definition row is named %q, the row of level %d of %q", want, level, family)
}

// guestParty builds the party link m opens with in a chain that ends in the
// town of chapter town, resolved against ref. A member of continuing, the
// party the previous link ended with, whom m names again comes as she ended
// that link. The first member leads: the mission's player character is she.
func (f *FrontEnd) guestParty(m mod.Mission, town int, ref, continuing []mapload.PartyMember) ([]mapload.PartyMember, error) {
	again := func(id string) (mapload.PartyMember, bool) {
		for _, p := range continuing {
			if p.ID == id {
				return mapload.CloneParty([]mapload.PartyMember{p})[0], true
			}
		}
		return mapload.PartyMember{}, false
	}
	var party []mapload.PartyMember
	if len(m.Party) == 0 {
		member, ok := again((mapload.Membership{Kind: mapload.CompanionMember, Identity: m.Guest}).ID(0))
		if !ok {
			member, ok = townCompanion(f.townInstall(), m.Chapter, m.Guest, ref)
		}
		if !ok {
			return nil, fmt.Errorf("companion %d of chapter %d is not built for this party", m.Guest, m.Chapter)
		}
		party = append(party, member)
	}
	for _, g := range m.Party {
		var member mapload.PartyMember
		if g.Hero {
			// The waiting party of a later link is only its hero's kind,
			// which has no body: the hero then comes from the link before.
			hero := mapload.StartingHero(mapload.OwnParty(ref))
			ok := false
			if member, ok = again(hero.ID); !ok {
				if hero.Hero == (data.Hero{}) {
					return nil, fmt.Errorf("the party has no hero to play mission %d", m.Number)
				}
				member = hero
			}
		} else {
			c, _ := catalogCharacter(f.Table, g.Character)
			ok := false
			if member, ok = again(guestMemberID(c)); !ok {
				var err error
				if member, err = f.guestMember(g, town, ref); err != nil {
					return nil, err
				}
			}
		}
		if err := grantGuestMember(&member, g, f.Table); err != nil {
			return nil, fmt.Errorf("party member %s: %v", g.ID(), err)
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
// every skill at the rules' cap through the school's own writes, and every
// spell through the one read of a book, which admits only a spell a living
// mage does not know and a book of the game teaches. A member who cannot
// learn a spell keeps the book he has; a skill the school refuses to train
// stays where the school left it. The best gear comes last, so what it
// derives counts the skills and the book.
func grantGuestMember(p *mapload.PartyMember, g mod.GuestMember, table *mapload.Table) error {
	if g.Skills != 0 {
		r := mapload.TableRules(table)
		level := min(int32(g.Skills), r.SkillCap())
		for slot := 1; slot < data.SkillSlots; slot++ {
			// A member who keeps the state of an original save trains as
			// the school trains him, a level at a time.
			for mapload.HasSourceActor(*p) && p.Hero.Skill[slot] < level {
				next, _, err := mapload.TrainSourceParty(*p, slot, r)
				if err != nil || next.Hero.Skill[slot] <= p.Hero.Skill[slot] {
					break
				}
				*p = next
			}
			if mapload.HasSourceActor(*p) {
				refreshDerivedPartyBook(p, table)
			} else if p.Hero.Skill[slot] < level {
				setPartySkill(p, slot, level, r.SkillXP(level), table)
			}
		}
	}
	if g.Spells != "" {
		for _, s := range mapload.SpellRules(table) {
			readPartyBook(p, s.ID, table, func() bool { return true })
		}
	}
	if g.Gear == mod.GuestGearBest {
		return grantBestGear(p, table)
	}
	return nil
}

// modMapInspector is the map editor's inspector over this front end's tables,
// the rule table's one reader at the mod load.
func (f *FrontEnd) modMapInspector() (*MapInspector, error) {
	structures, err := f.Archives.mapChecks.structureSet(f.Archives.Containers)
	if errors.Is(err, fs.ErrNotExist) {
		structures, err = nil, nil // the structure-kind rule has no table to hold the map against
	}
	if err != nil {
		return nil, err
	}
	return &MapInspector{archives: f.Archives, table: f.Table, structures: structures}, nil
}

// checkModMaps runs the map editor's rule table over the map of every mission
// the mods declare, with the texts that mission ships. An error finding
// refuses the mission; the lines of the warnings come back.
func (f *FrontEnd) checkModMaps(d mod.MissionData) ([]string, error) {
	var x *MapInspector
	var warnings []string
	for _, m := range d.Missions {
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
			if finding.Error {
				refusals = append(refusals, finding.Line())
				continue
			}
			warnings = append(warnings, itemFileError(m.Mod, m.File, m.Line, "map %s: %s", m.Map, finding.Line()).Error())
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
// campaign, or whose map at address the install does not hold.
func (f *FrontEnd) installedCampaignMap(n int, address string) error {
	numbers := campaignOf(f.Archives.Game()).missionNumbers(f.Campaign.Value(), f.Archives.Containers)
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
	m, ok := missions.AfterWin(n, mapload.StartingHeroKind(mapload.HeroHold{Party: f.Carried}))
	if assigned != nil {
		m, ok = *assigned, true
	}
	if !ok {
		return 0, ""
	}
	// A mission started by its number plays for the heroes it names.
	if hero := mapload.StartingHeroKind(mapload.HeroHold{Party: waiting}); assigned != nil && !m.Campaign() && !m.Heroes().Holds(hero) {
		return 0, fmt.Sprintf("mod %q: mission %d plays for %s, and this hero is a %s", m.Mod, m.Number, m.Heroes(), hero)
	}
	for pending, count := f.missionIdentity(n).record, 0; pending != nil; pending, count = pending.previous, count+1 {
		if count >= maxWaitingGuests-1 {
			return 0, fmt.Sprintf("mod %q: the waiting guest limit is %d", m.Mod, maxWaitingGuests)
		}
	}
	in := f.townInstall()
	town, _ := in.campaign.NextMission(n)
	if assigned == nil {
		waiting = f.Carried
	} else {
		town.Mission = m.Number
	}
	party, err := f.guestParty(m, town.Mission, waiting, nil)
	if err != nil {
		return 0, fmt.Sprintf("mod %q: %v", m.Mod, err)
	}
	g := &guestMission{mission: m, start: party[0], rest: party[1:], chain: missions.Chain(m),
		direct: assigned != nil && !m.Campaign()}
	if missions.Follows(m.Number) {
		p := mapload.StartingHero(f.Carried)
		g.hero = &guestHero{Mage: p.Mage, FigureDir: p.FigureDir}
	} else if g.leavesHeroOut() {
		// The hero is in no member of the party, and the waiting party keeps
		// his kind for the speakers whose face depends on it.
		k := mapload.StartingHeroKind(mapload.HeroHold{Party: waiting})
		g.hero = &guestHero{Mage: k.Mage(), FigureDir: string(data.FigureDirFor(k.Mage(), k.Female()))}
	}
	// Only a campaign mission's party waits where the campaign stands.
	waits := assigned != nil && m.Campaign()
	if assigned == nil {
		f.Town.Arrive()
		f.retainReturnCity(in, n, w)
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
		if g.stash, err = draft.ExportCurrentSave(s, "guest"); err == nil {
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
	r.Previous, r.Direct = g.previous.record(), g.direct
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
		if depth >= maxWaitingGuests {
			return nil, fmt.Errorf("too many waiting guests")
		}
	}
	m, ok := mods.Missions.Find(r.Mod, r.Key)
	if !ok {
		return nil, modMarkRefusal("this save plays mission %q of mod %q, which no active mod declares; start with that mod to load it", r.Key, r.Mod)
	}
	if m.Number != r.Number {
		return nil, modMarkRefusal("this save plays mission %q of mod %q as mission %d; the active mod declares mission %d", r.Key, r.Mod, r.Number, m.Number)
	}
	g := &guestMission{mission: m, chain: mods.Missions.Chain(m), direct: r.Direct && !m.Campaign()}
	if r.Previous != nil {
		var err error
		g.previous, err = restoreGuest(&currentSessionData{Guest: r.Previous}, mods)
		if err != nil {
			return nil, err
		}
	}
	joiner, joins := g.joiner()
	switch {
	case r.Start == nil || r.Stash == nil && r.Member == nil,
		r.Member != nil && (!joins || (r.Stash == nil) != (joiner.Number == m.Number)),
		r.Stash == nil && (len(r.Party) != 0 || r.Hero != nil),
		len(r.Party) >= mod.MaxGuestParty:
		return nil, fmt.Errorf("invalid current guest record of mod %q", r.Mod)
	}
	if len(r.Stash) > sav.MaxNativeActions {
		return nil, fmt.Errorf("current guest record of mod %q is too large", r.Mod)
	}
	g.stash, g.start = slices.Clone(r.Stash), r.Start.restore()
	for _, p := range r.Party {
		g.rest = append(g.rest, p.restore())
	}
	if r.Hero != nil {
		h := *r.Hero
		g.hero = &h
	}
	if r.Member != nil {
		member := r.Member.restore()
		if !member.Membership().Matches(mapload.CompanionMember, joiner.Guest) {
			return nil, fmt.Errorf("current guest record of mod %q names companion %d, not %d", r.Mod, member.CompanionID(), joiner.Guest)
		}
		g.member = &member
	}
	return g, nil
}
