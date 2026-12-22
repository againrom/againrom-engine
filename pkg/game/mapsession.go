package game

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"againrom/pkg/data"
	"againrom/pkg/formats/a2c"
	"againrom/pkg/formats/alch"
	"againrom/pkg/ini"
	"againrom/pkg/mapload"
	"againrom/pkg/namefold"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// storedCharacter is what a map entry takes from a character file: the
// generator answers the record fixes, its purse and its per-skill experience
// (DIV-5247), and the file's bytes as read.
type storedCharacter struct {
	result  ui.ChargenResult
	purse   uint32
	skillXP [data.SkillSlots]int32
	// hasXP is a record that states experience; a record of zeros keeps the
	// generator's start skills.
	hasXP bool
	// items are the hero's items a file holds for the join, or nil where the
	// join takes the generator's stock; a write with items stores them.
	items *storedItems
	// noWorn is a second-game file without section D that no version of this
	// engine wrote.
	noWorn bool
	// doc is the loaded document a rewrite keeps; nil is a new file.
	doc []byte
	// tally is monsters killed, players killed and died as the file holds
	// them (section E +0, +8 and +0xc; DIV-6198).
	tally [3]uint32
}

// maxStoredStat bounds a statistic read from a file to the byte the
// generator's pages hold.
const maxStoredStat = 255

// firstStoredCharacter reads an AlCh file: its name, class and sex bits 7
// and 6, four statistics and skill slot (HERO-241). A short form joins with
// the purse 100 and its statistics, all four 25 past the budget (HERO-244);
// a long form gives its money and worn entries (HERO-247, ITEM-281).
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
	if long {
		l, err := alch.ReadLong(c.Long)
		if err != nil {
			return storedCharacter{}, err
		}
		if s.items, err = firstItems(l, f.Table); err != nil {
			return storedCharacter{}, err
		}
		s.purse = l.Money
	}
	return s, nil
}

// secondStoredCharacter reads an .a2c file: the start unit row of A picks the
// sex and class, A +0x2e the skill, E gives the statistics, the money and
// the experience of skills one to five (R2-SESSION-514, R2-SESSION-517).
// With A +0x2f bit 0 clear, D and F are the hero's items (R2-ENGINE-2630).
func secondStoredCharacter(f *FrontEnd, b []byte) (storedCharacter, error) {
	c, err := a2c.Read(b)
	if err != nil {
		return storedCharacter{}, err
	}
	start := a2c.StartRows[c.A.Unit>>6]
	choices, found := f.generatorChoices(start)
	if !found {
		return storedCharacter{}, fmt.Errorf("no generator row names the start unit row %s", start)
	}
	choices[chargenChoiceSkill] = skillChoice(uint32(c.A.Rest[1]))
	var items *storedItems
	if c.A.Rest[2]&joinsFromChoices == 0 && c.Worn != nil {
		if items, err = secondFileItems(c.Worn, c.Bag, f.Table); err != nil {
			return storedCharacter{}, err
		}
	}
	var stats [4]uint32
	for i, v := range c.E.Base {
		stats[i] = uint32(v)
	}
	s, err := storedFrom(string(c.A.Name), choices, stats)
	if err != nil {
		return storedCharacter{}, err
	}
	s.purse, s.items = c.E.Money, items
	// The engine's first files had no D and zeros at A +0x2d..+0x2f, where the
	// original stores the face, the skill and 5 or 4 (R2-SESSION-514).
	s.noWorn = c.Worn == nil && [3]byte(c.A.Rest[:3]) != [3]byte{}
	s.tally = [3]uint32{c.E.Player[0], c.E.Player[2], c.E.Player[3]}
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
	locks characterLocks
}

// characterLocks is the set of character files the running sessions hold.
type characterLocks map[string]bool

// sessionCarry is what a session's end leaves for the next entry of its file
// in this process: the bytes it wrote, and the party and purse they were
// written from, which also hold what the file cannot (DIV-5259).
type sessionCarry struct {
	doc   []byte
	party []mapload.PartyMember
	purse uint32
}

// sessionCarries are the carries by listed file name.
type sessionCarries map[string]sessionCarry

// mapSession holds one in-process multiplayer game.
type mapSession struct {
	gameType  sim.GameType
	character storedCharacter
	party     []mapload.PartyMember
	purse     uint32
	entry     MapEntry
	file      sessionFile
	// end writes the gains of the map's party back to the file (DIV-5258)
	// and answers the line the character list shows.
	end     func(ms *Mission) string
	write   func(ms *Mission) string
	wrote   bool
	wroteAt time.Time
	bank    bool
	// heroLabels: each human player's hero carries its name label.
	heroLabels bool
	// lockKey is the character file this session holds in the lock set.
	lockKey string
	// net is a network session's seat; nil plays alone.
	net *netSeat
}

// sessionGameType reads key GameType of the session config (R2-ENGINE-4270,
// R2-SESSION-506, R2-SESSION-507). Missing or unknown values keep cooperative play.
func (a *Archives) sessionGameType(config string) sim.GameType {
	if config == "" || a == nil || a.Loose == nil {
		return sim.GameCooperative
	}
	b, err := a.Loose.ReadFile(config)
	if err != nil {
		return sim.GameCooperative
	}
	settings, _ := ini.Parse(b)
	value, _ := settings.Get("Settings", "GameType")
	value, _, _ = strings.Cut(value, ";")
	switch namefold.Archive(strings.TrimSpace(value)) {
	case "deathmatch":
		return sim.GameDeathmatch
	case "teamplay":
		return sim.GameTeamplay
	case "arena":
		return sim.GameArena
	}
	return sim.GameCooperative
}

// newMapSession pairs the character with a map in its level bounds (R2-ENGINE-2633).
// An unchanged file keeps the previous session's party and purse.
func (f *FrontEnd) newMapSession(file sessionFile, source string) (*mapSession, error) {
	files := f.files()
	kept, _ := MultiplayerMaps(f.Maps, files.multiplayerMaps)
	at := -1
	for i, e := range kept {
		if e.Source == source {
			at = i
		}
	}
	if at < 0 {
		return nil, fmt.Errorf("%s is not a multiplayer map", source)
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
	if err := f.refuseLevel(f.levelBounds(file.row, c), files.multiplayerMaps.mapLevel(kept[at].Word74)); err != nil {
		return nil, err
	}
	party, purse := f.storedParty(c), c.purse
	if k, ok := file.carried[file.name]; ok && bytes.Equal(k.doc, c.doc) {
		party, purse = mapload.CloneParty(k.party), k.purse
	}
	if len(party) == 0 {
		return nil, fmt.Errorf("no party for the stored character")
	}
	s := &mapSession{character: c, party: party, purse: purse, entry: kept[at], file: file, lockKey: lockKey}
	if lockKey != "" {
		file.locks[lockKey] = true
	}
	s.end = func(ms *Mission) string { return f.endSession(s, ms) }
	s.write = func(ms *Mission) string { return f.writeSession(s, ms) }
	s.bank = townBookOf(f.Base().Profile).hasBank()
	s.heroLabels = files.sessionHeroLabels
	s.gameType = f.Archives.sessionGameType(files.sessionConfig)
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
func (f *FrontEnd) storedParty(c storedCharacter) []mapload.PartyMember {
	party := f.generatorParty(c.result)
	if len(party) == 0 || !c.hasXP && c.items == nil {
		return party
	}
	p := party[0]
	if c.items != nil {
		p.WornItems, p.Carried, p.CarriedItems = c.items.worn, nil, nil
		for i, item := range c.items.worn {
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
	p = mapload.MaterializePartyCarry(p, f.Table)
	if c.hasXP {
		r, dialect := mapload.TableRules(f.Table), tableDialect(f.Table)
		for s := data.SkillBlade; s < data.SkillSlots; s++ {
			p.Carry.SkillXP[s] = c.skillXP[s]
			p.Hero.Skill[s] = sim.HeldSkillLevel(dialect, r, c.skillXP[s])
		}
	}
	party[0] = p
	return party
}

// sessionOpener opens s's map through the new-game candidate path: the
// running game is replaced only when the map is adopted. The map start
// places the party at its drop list (DIV-5246); the map is no campaign
// mission, so it advances, hires and saves nothing (DIV-5249).
func (f *FrontEnd) sessionOpener(s *mapSession) (ui.MapOpener, error) {
	party, purse := s.party, s.purse
	if s.net != nil {
		party, purse = s.net.startParty()
	}
	open, err := f.prepareFreshGame(missionRequest{party: party, initialPurse: &purse, fill: sessionEntry(s)}, 0)
	if err != nil || open == nil {
		return open, err
	}
	return func() (*ui.Viewer, ui.MapTick, ui.MapOrder, ui.MapCadence, ui.MapAffect, ui.MapAdvance, ui.MapAttack, ui.MapGrab, ui.MapStance, ui.MapMarch, error) {
		v, tick, order, cad, aff, adv, atk, grab, stance, march, err := open()
		if err == nil && s.net != nil {
			// A network session plays its turns over the transport.
			s.net.finishMap = func(mw *mapWorld) string {
				msg := ""
				if mw != nil && mw.mission != nil && mw.mission.state != nil {
					msg = s.end(mw.mission.state)
				}
				s.releaseLock()
				return msg
			}
			err = s.net.attach(f.live, &f.PersistenceContext)
		}
		if err != nil {
			s.releaseLock()
		}
		return v, tick, order, cad, aff, adv, atk, grab, stance, march, err
	}, nil
}

// advance is a session map's advance over the driver's: a won map's notice,
// which the driver answers with the map list, and a leave through the game
// menu end the session for the player on the character list (DIV-5260).
// Every other answer is the driver's.
func (s *mapSession) advance(ms *Mission, driver ui.MapAdvance) ui.MapAdvance {
	return func(actions ...ui.NoticeAction) (ui.NoticeDest, string, ui.MapOpener) {
		dest, msg, open := s.answer(ms, driver, actions)
		if dest != ui.NoticeStay {
			s.releaseLock()
			// Leaving the map ends a network session for the other player.
			s.net.leave()
		}
		return dest, msg, open
	}
}

// answer is advance's answer before the lock is judged: every answer that
// leaves the map ends the session, whatever screen it goes to.
func (s *mapSession) answer(ms *Mission, driver ui.MapAdvance, actions []ui.NoticeAction) (ui.NoticeDest, string, ui.MapOpener) {
	// A network session that ended answers every notice with the list and
	// the line naming why.
	if line := s.net.ended(); line != "" {
		return ui.NoticeToCharacters, strings.TrimSpace(line + " " + s.end(ms)), nil
	}
	if len(actions) > 0 && actions[0] == ui.NoticeLeave {
		return ui.NoticeToCharacters, s.end(ms), nil
	}
	dest, msg, open := driver(actions...)
	if dest == ui.NoticeToMapList {
		return ui.NoticeToCharacters, s.end(ms), nil
	}
	return dest, msg, open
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
// that did not survive leaves the file as it was. A refusal is the answer.
func (f *FrontEnd) endSession(s *mapSession, ms *Mission) string {
	if ms == nil || ms.World == nil {
		return ""
	}
	if !heroStands(ms, missionLocalSlot(f.live)) {
		return ""
	}
	if err := ms.World.NormalizeMissionSurvivors(missionLocalSlot(f.live)); err != nil {
		return fmt.Sprintf("the character was not written: %v", err)
	}
	return f.writeSession(s, ms)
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

// fell writes the character at the hero's fall, with what he held and earned
// up to that moment (R2-ENGINE-1868); the writer runs before the body is torn
// down and before the return penalty.
func (s *mapSession) fell(mw *mapWorld) {
	if s.write != nil && mw != nil && mw.mission != nil && mw.mission.state != nil {
		s.write(mw.mission.state)
	}
}

func (f *FrontEnd) writeSession(s *mapSession, ms *Mission) string {
	slot := missionLocalSlot(f.live)
	members, ids := partyOf(ms, slot)
	party := carriedParty(members, ms.World, ids, ms.Start.Roster)
	if !heroStands(ms, slot) {
		party = mapload.DropObjectIDs(mapload.DropHired(mapload.CarryPartyOf(members, ms.World, ids, func(sim.Entity) bool { return true })))
	}
	if len(party) == 0 || party[0].Carry == nil || len(ids) == 0 {
		return ""
	}
	gains := s.character
	gains.result.Stats = slices.Clone(gains.result.Stats)
	h := party[0].Hero
	for i, v := range [4]int32{h.Body, h.Reaction, h.Mind, h.Spirit} {
		gains.result.Stats[characterStats[i]] = int(v)
	}
	gains.purse = ms.World.Purse(missionLocalSlot(f.live))
	gains.skillXP = party[0].Carry.SkillXP
	gains.items = partyItems(party[0], f.Table)
	// Every character write sets the time of the last write first, and a write
	// that fails leaves it set (R2-ENGINE-2171).
	s.wrote, s.wroteAt = true, s.file.store.now()
	_, doc, err := f.writeCharacter(s.file.row, s.file.store, gains, s.file.name)
	if err != nil {
		return fmt.Sprintf("the character was not written: %v", err)
	}
	s.character.doc = doc
	if s.file.carried != nil {
		s.file.carried[s.file.name] = sessionCarry{doc: doc, party: mapload.CloneParty(party), purse: gains.purse}
	}
	return ""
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
	s.write(mw.mission.state)
}

// awarded is the autosave an experience award asks for, in both games
// (R2-ENGINE-2170).
func (s *mapSession) awarded(mw *mapWorld) { s.autosave(mw) }
