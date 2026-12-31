package game

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"time"

	"againrom/pkg/data"
	"againrom/pkg/formats/a2c"
	"againrom/pkg/formats/alch"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// storedCharacter is what a map entry takes from a character file: the
// generator answers the record fixes, its purse and its per-skill experience,
// and the file's bytes as read.
type storedCharacter struct {
	result  ui.ChargenResult
	purse   int64
	skillXP [data.SkillSlots]int32
	// hasXP is a record that states experience; a record of zeros keeps the
	// generator's start skills.
	hasXP bool
	// spells are the spells the hero knows, a bit by its number. A record of
	// none keeps the generator's start book.
	spells uint32
	// items are the hero's items a file holds for the join, or nil where the
	// join takes the generator's stock; a write with items stores them.
	items *storedItems
	// filed are items as the original's file states them, before its load
	// lowers one past its capacity.
	filed *storedItems
	// positions are his additional worn items in the extended form.
	positions []sim.Position
	// archived is the party member a first-game archive holds, or nil.
	archived *mapload.PartyMember
	// hero is the party member a session's write stores.
	hero *mapload.PartyMember
	// noWorn is a second-game file without section D that no version of this
	// engine wrote.
	noWorn bool
	// doc is the loaded document a rewrite keeps; nil is a new file.
	doc []byte
	// number, when set, replaces A +0x30 in a second-game file's rewrite: the
	// player number the character asks for.
	number *uint8
	// asked is the number a second-game file asks for in a join, 0 for none
	// (A +0x30, R2-ENGINE-5860).
	asked uint8
	// tally is the file's counts, and those a session's write stores (HERO-247;
	// section E +0, +4 and +0xc, R2-ENGINE-5858).
	tally sim.PlayerTally
	// filePoints is the score the file holds (section E +8, R2-SESSION-517);
	// points is what a session that keeps one writes there, nil keeps the
	// file's.
	filePoints int32
	points     *int32
	// grades are the file's kill counts by Units row, which the player's Diary
	// begins a map with; kills is what a session's write makes of the file's
	// block, nil keeps it.
	grades []sim.SavedDiaryEntry
	kills  func(block []byte) []byte
	// cells is a second-game file's section C, the keys F4..F12; keys, when
	// set, are what a session's write puts there (R2-SESSION-515).
	cells []byte
	keys  []byte
}

// maxStoredStat bounds a statistic read from a file to the byte the
// generator's pages hold.
const maxStoredStat = 255

// storedFaceBits are the bits of a stored face that name one (SESS-HERO-014).
const storedFaceBits = 0x3f

// firstStoredCharacter reads an AlCh file: its name, class and sex bits 7
// and 6, four statistics, skill slot and face, 0 the preset's (HERO-241). A
// short form joins with the purse 100 and its statistics, all four 25 past
// the budget (HERO-244); a long form gives its payload's money and archived
// hero, or, without an archive, the worn entries (HERO-246, HERO-247,
// ITEM-281). An archive no reader takes
// refuses the file, which keeps its bytes (DIV-6999).
func firstStoredCharacter(f *FrontEnd, b []byte) (storedCharacter, error) {
	c, err := alch.Read(b)
	if err != nil {
		return storedCharacter{}, err
	}
	stats := c.Stats
	long := c.Flags&alch.FlagShort == 0 && len(c.Long) > 0
	spread := data.Spread{Body: int32(stats[0]), Reaction: int32(stats[1]), Mind: int32(stats[2]), Spirit: int32(stats[3])}
	if !long && stats[0]|stats[1]|stats[2]|stats[3] <= maxStoredStat && spread.Remaining() < 0 {
		v := uint32(data.ChargenStat)
		stats = [4]uint32{v, v, v, v}
	}
	choices := make([]int, chargenChoiceCount)
	choices[chargenChoiceSex], choices[chargenChoiceClass] = int(c.Store74>>7&1), int(c.Store74>>6&1)
	choices[chargenChoiceSkill] = skillChoice(binary.LittleEndian.Uint32(c.Store90[:]))
	s, err := storedFrom(string(c.Name), choices, stats)
	if err != nil {
		return storedCharacter{}, err
	}
	s.purse = initialPlayerPurse
	s.result.Face = int(c.Store90[4] & storedFaceBits)
	if long {
		l, err := alch.ReadLong(c.Long)
		if err != nil {
			return storedCharacter{}, err
		}
		if s.items, err = firstItems(l, f.Table); err != nil {
			return storedCharacter{}, err
		}
		s.purse = sim.GoldFromWord(l.Purse())
		counts := l.Counts()
		s.tally = sim.PlayerTally{Monsters: killCount(counts[0]), Players: counts[1], Deaths: counts[2]}
		if archive := l.Archive(); len(archive) > 0 {
			if err := s.readArchive(archive, f.Table); err != nil {
				return storedCharacter{}, fmt.Errorf("the archived hero: %w", err)
			}
		}
	}
	s.filed = s.items
	return s, nil
}

// secondStoredCharacter reads an .a2c file: the start unit row of A picks the
// sex and class, A +0x2e the skill, E gives the statistics, the money, the
// spells and the experience of skills one to five (R2-SESSION-514,
// R2-SESSION-517).
// With A +0x2f bit 0 clear, D and F are the hero's items (R2-ENGINE-2630).
func secondStoredCharacter(f *FrontEnd, b []byte) (storedCharacter, error) {
	c, err := a2c.Read(b)
	if err != nil {
		return storedCharacter{}, err
	}
	start := data.StartRows()[c.A.Unit>>6]
	choices, found := f.generatorChoices(start)
	if !found {
		return storedCharacter{}, fmt.Errorf("no generator row names the start unit row %s", start)
	}
	choices[chargenChoiceSkill] = skillChoice(uint32(c.A.Rest[1]))
	var filed, items *storedItems
	if c.A.Rest[2]&joinsFromChoices == 0 && c.Worn != nil {
		if filed, err = secondFileItems(c.Worn, c.Bag, f.Table); err != nil {
			return storedCharacter{}, err
		}
		items = filed.lowered(f.Table)
	}
	var stats [4]uint32
	for i, v := range c.E.Base {
		stats[i] = uint32(v)
	}
	s, err := storedFrom(string(c.A.Name), choices, stats)
	if err != nil {
		return storedCharacter{}, err
	}
	s.result.Face = int(c.A.Rest[0])
	s.purse, s.items, s.filed = sim.GoldFromWord(c.E.Money), items, filed
	// The engine's first files had no D and zeros at A +0x2d..+0x2f, where the
	// original stores the face, the skill and 5 or 4 (R2-SESSION-514).
	s.noWorn = c.Worn == nil && [3]byte(c.A.Rest[:3]) != [3]byte{}
	s.asked = c.A.Rest[3]
	s.tally = sim.PlayerTally{Monsters: killCount(c.E.Player[0]), Players: c.E.Player[1], Deaths: c.E.Player[3]}
	s.filePoints = int32(c.E.Player[2])
	s.spells = c.E.Spells & storedSpells(f.Table)
	s.grades = killGradeEntries(c.Kills, f.Table)
	s.cells = c.Hotkeys
	for i, xp := range c.E.SkillXP {
		if xp > math.MaxInt32 {
			return storedCharacter{}, fmt.Errorf("skill %d experience %d is out of range", i+1, xp)
		}
		s.skillXP[data.SkillBlade+int32(i)] = int32(xp)
		s.hasXP = s.hasXP || xp != 0
	}
	return s, nil
}

// storedFrom is the generator result of a name, choices and the four
// statistics in characterStats order, refusing a statistic past the byte.
func storedFrom(name string, choices []int, stats [4]uint32) (storedCharacter, error) {
	res := ui.ChargenResult{Name: name, Choices: choices, Stats: make([]int, chargenStatCount)}
	for i, row := range characterStats {
		if stats[i] > maxStoredStat {
			return storedCharacter{}, fmt.Errorf("statistic %d is %d, past %d", i, stats[i], maxStoredStat)
		}
		res.Stats[row] = int(stats[i])
	}
	return storedCharacter{result: res}, nil
}

// sessionFile is one listed character file of the game's row in store, and
// what this process's sessions carried for the row's files.
type sessionFile struct {
	store   CharacterStore
	row     characterStoreRow
	name    string
	carried sessionCarries
	// locks are the character files the running sessions hold, by resolved
	// path. They live in memory and end with the session, so a stop never
	// leaves a character blocked (R2-SESSION-776).
	locks      characterLocks
	identities map[string]string
	// A running map decides the level at admission, once the host knows who returns.
	skipLevel bool
	// lent is the host's map as this player was sent it; a session of that
	// name opens it in place of his own. A host has the map he sends here.
	lent *MapEntry
}

// characterLocks is the set of character files the running sessions hold.
type characterLocks map[string]bool

// sessionCarry holds the party and seat behind a character write.
// For a former guest the host keeps it on this map without writing the file.
type sessionCarry struct {
	doc    []byte
	party  []mapload.PartyMember
	scored bool
	seatRecord
}

// sessionCarries are the carries by listed file name.
type sessionCarries map[string]sessionCarry

// mapSession holds one in-process multiplayer game.
type mapSession struct {
	// rules are the map's; a network session takes the host's.
	rules     startRules
	character storedCharacter
	party     []mapload.PartyMember
	purse     int64
	entry     MapEntry
	file      sessionFile
	// end writes the gains of the map's party back to the file (DIV-5258);
	// write is every write's body and answers why it fell short, if it did.
	end     func(ms *Mission) string
	write   func(ms *Mission) string
	wrote   bool
	wroteAt time.Time
	// unheld: a write of this session replaced the file's archived hero with
	// a record that holds his money and worn things alone.
	unheld bool
	bank   bool
	// mark is what the last step left of the values written at once.
	mark writeMark
	// savedLine: the game's rule of that name (gameFiles).
	savedLine bool
	// heroLabels: each human player's hero carries its name label.
	heroLabels bool
	// numbered: a player's colour follows his number (playerNumbers).
	numbered bool
	// out is set as the world takes the local player off the map.
	out bool
	// lockKey is the character file this session holds in the lock set.
	lockKey string
	// net is a network session's seat; nil plays alone.
	net *netSeat
}

// errNoSessionMap is a map the game's multiplayer list does not hold.
var errNoSessionMap = errors.New("is not a multiplayer map")

// newMapSession pairs the character with a map in its level bounds (R2-ENGINE-2633).
// An unchanged file keeps the previous session's party and purse.
func (f *FrontEnd) newMapSession(file sessionFile, source string) (*mapSession, error) {
	files := f.files()
	var entry MapEntry
	switch {
	case file.lent != nil && file.lent.Source == source:
		entry = *file.lent
	case f.addedMap(source):
		b, received, err := f.looseMap(source)
		if err != nil {
			return nil, fmt.Errorf("%s %w: %w", source, errNoSessionMap, err)
		}
		if received == nil {
			received = &receivedMap{files: netMapFiles{data: b}, local: f.Archives.Loose}
		}
		entry = received.entry(source, b)
	default:
		entry = f.listedLooseMap(source)
	}
	if ok, _ := admitsMultiplayerMap(entry); !ok {
		return nil, fmt.Errorf("%s %w", source, errNoSessionMap)
	}
	lockKey := ""
	if file.row.lock && file.locks != nil {
		path, err := characterFilePath(file.store.path(file.row), file.name, file.row, f.characterFences(), file.store.profile)
		if err != nil {
			return nil, err
		}
		if file.locks[path] {
			return nil, fmt.Errorf("character %q is already in a running session", file.name)
		}
		lockKey = path
	}
	c, err := f.enteringCharacter(file)
	if err != nil {
		return nil, err
	}
	if !file.skipLevel {
		if err := f.refuseLevel(f.levelBounds(c), files.multiplayerMaps.mapLevel(entry.Word74)); err != nil {
			return nil, err
		}
	}
	party, purse := f.storedParty(c), c.purse
	if k, ok := file.carried[file.name]; ok && bytes.Equal(k.doc, c.doc) {
		party, purse = mapload.CloneParty(k.party), k.purse
	}
	if len(party) == 0 {
		return nil, fmt.Errorf("no party for the stored character")
	}
	if m := entry.received; m != nil && m.path != "" {
		useKeptMap(m.path)
	}
	s := &mapSession{character: c, party: party, purse: purse, entry: entry, file: file, lockKey: lockKey}
	if lockKey != "" {
		file.locks[lockKey] = true
	}
	s.end = func(ms *Mission) string { return f.endSession(s, ms) }
	s.write = func(ms *Mission) string { return f.tellUnstored(f.writeSession(s, ms)) }
	s.bank = townBookOf(f.Base().Profile).hasBank()
	s.heroLabels, s.numbered = files.sessionHeroLabels, files.numberedPlayers
	s.savedLine = files.savedLine
	s.rules = f.Archives.sessionRules(files.sessionConfig).each
	return s, nil
}

// releaseLock frees the session's character file for the next entry; the
// lock lives only while the session runs (R2-SESSION-776).
func (s *mapSession) releaseLock() {
	if s == nil || s.lockKey == "" || s.file.locks == nil {
		return
	}
	delete(s.file.locks, s.lockKey)
	s.lockKey = ""
}

// storedParty is the generator's party for the stored character. Where the
// record holds items, they replace the generator's worn set and pack and the
// figure follows them; where it states experience, skills one to five hold
// it and the levels it gives, and the carry keeps both whole into the map.
// A mage's recorded spells are his book.
// An archived hero is the member his archive holds (archivedOver).
func (f *FrontEnd) storedParty(c storedCharacter) []mapload.PartyMember {
	party := f.generatorParty(c.result)
	if len(party) == 0 {
		return party
	}
	if c.spells != 0 && party[0].Mage {
		party[0].KnownSpells = c.spells
	}
	if !c.hasXP && c.items == nil {
		return party
	}
	p := party[0]
	if c.archived != nil {
		p = archivedOver(p, *c.archived)
	}
	if c.items != nil {
		p.WornItems, p.Carried, p.CarriedItems, p.PackIndex = c.items.worn, nil, nil, c.items.at
		for i, item := range sim.Worn(&c.items.worn) {
			p.Worn[i] = item.Code
		}
		for _, s := range c.items.carried {
			for range s.Count {
				p.Carried, p.CarriedItems = append(p.Carried, s.Code), append(p.CarriedItems, s.Instance())
			}
		}
		materializeStartingWeapon(&p)
		look := heroAppearance(nil, 0, p, f.Bodies, heroCreated)
		p.Class, p.Body, p.BodyDir = look.Class, string(look.Body), look.Dir
	}
	p.Positions = sim.ClonePositions(c.positions)
	p = mapload.MaterializePartyCarry(p, f.Table)
	if c.hasXP {
		r, dialect := mapload.TableRules(f.Table), tableDialect(f.Table)
		for s := data.SkillBlade; s < data.SkillSlots; s++ {
			p.Carry.SkillXP[s] = c.skillXP[s]
			p.Hero.Skill[s] = sim.HeldSkillLevel(dialect, r, c.skillXP[s])
		}
		if xp := c.skillXP[data.SkillGeneral]; xp != 0 {
			p.Carry.SkillXP[data.SkillGeneral] = xp
		}
	}
	party[0] = p
	return party
}

// localSeat is the local player's roster number.
func (s *mapSession) localSeat() uint32 {
	if s.net != nil {
		return s.net.local
	}
	return sessionSeat
}

// startParty is the party the map starts with, each member under his player's
// seat.
func (s *mapSession) startParty() []mapload.PartyMember {
	if s.net != nil {
		return s.net.startParty()
	}
	return seatedParty(s.party, sessionSeat)
}

// sessionOpener opens s's map through the new-game candidate path: the
// running game is replaced only when the map is adopted. The map start
// places the party at its drop list; the map is no campaign
// mission, so it advances, hires and saves nothing.
func (f *FrontEnd) sessionOpener(s *mapSession) (ui.MapOpener, error) {
	open, err := f.prepareFreshGame(missionRequest{party: s.startParty(), fill: sessionEntry(s)}, 0)
	if err != nil || open == nil {
		s.releaseLock()
		return open, err
	}
	return func() (*ui.Viewer, ui.MapTick, ui.MapOrder, ui.MapCadence, ui.MapAffect, ui.MapAdvance, ui.MapAttack, ui.MapGrab, ui.MapStance, ui.MapMarch, error) {
		v, tick, order, cad, aff, adv, atk, grab, stance, march, err := open()
		if err == nil && s.net != nil {
			// A network session plays its turns over the transport.
			s.net.finishMap = s.finish
			err = s.net.attach(f.live, &f.PersistenceContext)
		}
		if err == nil && s.net != nil {
			s.writeLeaver(f.live)
		}
		if err == nil {
			f.bindCharacterKeys(s)
			s.postSaved(f.live)
		}
		if err != nil {
			s.releaseLock()
			s.net.leave()
		}
		return v, tick, order, cad, aff, adv, atk, grab, stance, march, err
	}, nil
}

// finish writes the character and frees its file for the next entry.
func (s *mapSession) finish(ms *Mission) string {
	line := s.end(ms)
	if line == "" || s.out {
		s.releaseLock()
	}
	return line
}

// advance is a session map's advance over the driver's. Change Map and a won
// map's notice, which the driver answers with the map list, take a host or a
// lone player to the map choice and a joined player to the session window; the
// menu's exit goes to the main menu (R2-ENGINE-5857).
// Every other answer is the driver's.
func (s *mapSession) advance(ms *Mission, driver ui.MapAdvance) ui.MapAdvance {
	return func(actions ...ui.NoticeAction) (ui.NoticeDest, string, ui.MapOpener) {
		dest, msg, open := s.answer(ms, driver, actions)
		// A network host's map choice keeps the connection (netSeat.changeMap).
		if dest != ui.NoticeStay && (dest != ui.NoticeToMapChoice || s.net == nil) {
			s.releaseLock()
			// The others take the local player off their map, or end with him
			// when he is the host.
			s.net.leave()
		}
		return dest, msg, open
	}
}

// answer is advance's answer before the lock is judged: every answer that
// leaves the map ends the session, whatever screen it goes to.
func (s *mapSession) answer(ms *Mission, driver ui.MapAdvance, actions []ui.NoticeAction) (ui.NoticeDest, string, ui.MapOpener) {
	// A player taken off the map wrote his character before his units went.
	if s.out {
		return ui.NoticeToSession, "", nil
	}
	// The program's close on the retry page still writes once more below.
	if s.net != nil && s.net.retry && !slices.Contains(actions, ui.NoticeLeave) {
		if len(actions) > 0 && actions[0] == ui.NoticeReply2 {
			s.net.live.view.SetUnstored("")
			return ui.NoticeToSession, "", nil
		}
		return ui.NoticeToMapChoice, "", nil
	}
	// A network session that ended answers every notice with the session
	// window (R2-ENGINE-5613) and the line naming why.
	if line := s.net.ended(); line != "" {
		s.end(ms)
		return ui.NoticeToSession, line, nil
	}
	action := ui.NoticeAdvance
	if len(actions) > 0 {
		action = actions[0]
	}
	switch action {
	case ui.NoticeLeave:
		s.end(ms)
		return ui.NoticeToMenu, "", nil
	case ui.NoticeChangeMap:
	default:
		if dest, msg, open := driver(actions...); dest != ui.NoticeToMapList {
			return dest, msg, open
		}
	}
	if s.net != nil && s.net.host {
		return ui.NoticeToMapChoice, "", nil // netSeat.changeMap writes
	}
	s.end(ms)
	if s.net == nil {
		return ui.NoticeToMapChoice, "", nil
	}
	return ui.NoticeToSession, "", nil
}

// tellUnstored hands the map's screen the answer of the character's last
// write: the page after the map shows a line, and an empty one takes it back.
func (f *FrontEnd) tellUnstored(line string) string {
	if f.live != nil {
		f.live.view.SetUnstored(line)
	}
	return line
}

// missionLocalSlot is the local player slot the live map was opened with, or
// the single-player slot when no map is live.
func missionLocalSlot(mw *mapWorld) uint32 {
	if mw != nil && mw.localSlot != 0 {
		return mw.localSlot
	}
	return sim.SelfSlot
}

// endSession writes the gains of ms's party back to s's file through the
// character store: the survivors are normalized and carried as a won
// mission's are, and the carried character's statistics, the purse and its
// skill experience become the record over the loaded document. A character
// that did not survive leaves the file as it was.
func (f *FrontEnd) endSession(s *mapSession, ms *Mission) string {
	if ms == nil || ms.World == nil {
		return ""
	}
	if !heroStands(ms, missionLocalSlot(f.live)) {
		return ""
	}
	if err := ms.World.NormalizeMissionSurvivors(missionLocalSlot(f.live)); err != nil {
		return f.tellUnstored(fmt.Sprintf(f.Words.Engine.Text("characters.unwritten"), err))
	}
	line := s.write(ms)
	if s.unheld && line == f.Words.Engine.Text("characters.unheld") {
		return ""
	}
	return line
}

// heroStands is whether the session's hero is on the map and alive: a hero
// whose fall already wrote the file, or whose body was torn down, is not
// written again by the session's other writers. The hero is the first
// member the local slot owns.
func heroStands(ms *Mission, slot uint32) bool {
	_, ids := partyOf(ms, slot)
	if len(ids) == 0 {
		return false
	}
	hero, ok := ms.World.Entity(ids[0])
	return ok && hero.Alive()
}

// fell writes the character at the hero's death, after his things went into the
// sack and before the return penalty (R2-ENGINE-1868, R2-ENGINE-5559), and
// says that he is saved.
func (s *mapSession) fell(mw *mapWorld) {
	if s.write != nil && mw != nil && mw.mission != nil && mw.mission.state != nil {
		if line := s.writeOnMap(mw); line == "" {
			s.postSaved(mw)
		}
	}
}

// writeOnMap writes the character of a map that goes on, and posts on it that
// the file holds his archive no more. It returns what the write says.
func (s *mapSession) writeOnMap(mw *mapWorld) string {
	was := s.unheld
	line := s.write(mw.mission.state)
	if s.unheld && !was && mw.view != nil {
		mw.postSessionNotice(line)
	}
	return line
}

// savedNoticeLife is how long the saved line stands (MENU-564).
const savedNoticeLife = 30 * time.Second

// postSaved posts on mw that the character is saved, in grey, where the game
// says so.
func (s *mapSession) postSaved(mw *mapWorld) {
	if !s.savedLine || mw == nil || mw.view == nil {
		return
	}
	if line := mw.view.Words().SaveAcknowledgement; line != "" {
		mw.view.PostMessage(line, ui.MessageGrey, savedNoticeLife)
	}
}

func sessionState(ms *Mission, slot uint32) sessionCarry {
	members, ids := partyOf(ms, slot)
	var party []mapload.PartyMember
	if heroStands(ms, slot) {
		party = carriedParty(members, ms.World, ids, ms.Start.Roster)
	} else {
		party = mapload.DropObjectIDs(mapload.DropHired(mapload.CarryPartyOf(members, ms.World, ids, func(sim.Entity) bool { return true })))
	}
	if len(party) == 0 || party[0].Carry == nil || len(ids) == 0 {
		return sessionCarry{}
	}
	// A hero goes to the next map of a session through his character file,
	// which holds no set: the sets end on every machine alike.
	c := sessionCarry{party: mapload.ForgetHandSets(party)}
	c.purse, c.tally = ms.World.Balance(slot), ms.World.PlayerTally(slot)
	c.grades = slices.Clone(ms.World.PlayerDiaryEntries(slot))
	for _, score := range ms.World.PlayerScores() {
		if score.Player == slot {
			c.points, c.scored = score.Points, true
		}
	}
	return c
}

func (f *FrontEnd) writeSession(s *mapSession, ms *Mission) string {
	c := sessionState(ms, missionLocalSlot(f.live))
	party := c.party
	if len(party) == 0 {
		return ""
	}
	gains := s.character
	gains.result.Stats = slices.Clone(gains.result.Stats)
	h := party[0].Hero
	for i, v := range [4]int32{h.Body, h.Reaction, h.Mind, h.Spirit} {
		gains.result.Stats[characterStats[i]] = int(v)
	}
	gains.purse, gains.tally = c.purse, c.tally
	gains.skillXP = party[0].Carry.SkillXP
	if c.scored {
		gains.points = &c.points
	}
	gains.kills = func(block []byte) []byte {
		return raisedKillGrades(c.grades, block, f.Table)
	}
	gains.items, gains.hero = partyItems(party[0], f.Table), &party[0]
	if bank := f.secondState(); f.campaign().shortcutCells && f.live != nil && bank != nil {
		gains.keys = characterCells(gains.cells, boundCells(bank.kept.cells(), f.quickSpells, f.shortcutPack(true, f.Table), cellCodecOf(f.Table)))
	}
	// Every character write sets the time of the last write first, and a write
	// that fails leaves it set (R2-ENGINE-2171).
	s.wrote, s.wroteAt = true, s.file.store.now()
	name, doc, err := f.writeCharacter(s.file.row, s.file.store, gains, s.file.name)
	if err != nil {
		return fmt.Sprintf(f.Words.Engine.Text("characters.unwritten"), err)
	}
	s.renamed(name)
	s.unheld = s.file.row.graph && !holdsGraph(doc) && (s.unheld || holdsGraph(s.character.doc))
	s.character.doc = doc
	if s.net != nil && !s.net.host && s.net.self.Identity != 0 {
		f.netIdentity(s.file, doc, s.net.self.Identity, s.net.hostID)
	}
	if s.file.carried != nil {
		c.doc, c.party = doc, mapload.CloneParty(party)
		s.file.carried[s.file.name] = c
	}
	if s.unheld {
		return f.Words.Engine.Text("characters.unheld")
	}
	return ""
}

// renamed is the session's file under name: a write that changed its form
// changed its extension. The lock and the next map follow it.
func (s *mapSession) renamed(name string) {
	was := s.file.name
	if name == was {
		return
	}
	s.file.name = name
	if s.net != nil {
		s.net.file.name = name
	}
	delete(s.file.carried, was)
	if s.lockKey != "" {
		delete(s.file.locks, s.lockKey)
		s.lockKey = filepath.Join(filepath.Dir(s.lockKey), name)
		s.file.locks[s.lockKey] = true
	}
}

// saved writes the character at a saving place, whatever the time since the
// last write, and posts that he is saved or what the write says instead
// (SESS-248, TEXT-UI-042).
func (s *mapSession) saved(mw *mapWorld) {
	if s.write == nil || mw.view == nil || mw.mission.state == nil || !heroStands(mw.mission.state, missionLocalSlot(mw)) {
		return
	}
	if line := s.write(mw.mission.state); line != "" {
		mw.postSessionNotice(line)
		return
	}
	s.postSaved(mw)
}

const dealWriteGap = 15 * time.Second

// autosave writes the character file when the session has not written it, or
// when more than dealWriteGap has passed since its last write. The clock is
// the character store's: the gap is file output and no part of the simulation,
// so it is measured in wall time, as the original's millisecond timer does.
func (s *mapSession) autosave(mw *mapWorld) {
	if s.write == nil || mw == nil || mw.mission == nil || mw.mission.state == nil {
		return
	}
	if !heroStands(mw.mission.state, missionLocalSlot(mw)) || s.wrote && s.file.store.now().Sub(s.wroteAt) <= dealWriteGap {
		return
	}
	s.writeOnMap(mw)
}

// awarded is the autosave an experience award asks for, in both games
// (R2-ENGINE-2170).
func (s *mapSession) awarded(mw *mapWorld) { s.autosave(mw) }

// writeMark is the values of a session's hero whose change is written at once:
// his book, the permanent gains of his four statistics and, for a file that
// holds them, his kill grades.
type writeMark struct {
	// taken tells a mark from none: a hero's id may be 0.
	taken  bool
	hero   sim.EntityID
	spells uint32
	stats  [4]int32
	grades uint32
	purse  int64
}

// stepped writes the character without the wait of autosave after a step that
// moved a value of his mark (R2-ENGINE-4444, R2-SESSION-416).
func (s *mapSession) stepped(mw *mapWorld) {
	if s.write == nil || mw == nil || mw.mission == nil || mw.mission.state == nil {
		return
	}
	ms, slot := mw.mission.state, missionLocalSlot(mw)
	if !heroStands(ms, slot) {
		return
	}
	_, ids := partyOf(ms, slot)
	hero, _ := ms.World.Entity(ids[0])
	mark, was := writeMark{taken: true, hero: hero.ID, spells: hero.KnownSpells, stats: hero.PotionStats}, s.mark
	if s.file.row.grades {
		mark.grades = killGradeSum(ms.World.PlayerDiaryEntries(slot))
	}
	if s.file.row.purse {
		mark.purse = ms.World.Balance(slot)
	}
	if s.mark = mark; was.taken && was.hero == mark.hero && was != mark {
		s.writeOnMap(mw)
	}
}
