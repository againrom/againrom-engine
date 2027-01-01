package sim

import (
	"maps"
	"slices"
)

// The Player's Diary counts hero-typed kills per Units row. A creature card
// reads one level from it: min(count>>1, 7) of the victim's own row (UNIT-147).
// This file owns the count and the level; the saved Diary itself is the
// SavedDiary row the rest of the package already carries.

const (
	// DiaryCountCap is the largest count the first game's writer stores; a
	// profile may state its own.
	DiaryCountCap = 17
	// KnowledgeFull is the level at which every card group is drawn.
	KnowledgeFull = 7

	diaryFirstCreatureRow = 64
	diaryFirstCreatureTID = 64
	diaryLastCreatureTID  = 80
	diaryMaxFace          = 4
	diaryHumanRowLimit    = 63
	diaryDefaultRemaining = 1024
)

// DiaryUnit is the definition row and face a placed actor was built from. A
// row up to 255 keys the Diary and the face selects the nibble the card reads.
type DiaryUnit struct {
	Row  uint16
	Face uint8
	// NoServerKey is set when the first row of the unit's look has no server
	// id in 1..0x9ff. A game that keys its Diary by server id neither counts
	// nor grades such a unit.
	NoServerKey bool
}

// diaryRuntime is install-derived input to the Diary rules, carried across a
// decode like the rules and the ghost template: the Units collection length
// and the row each placed creature came from, keyed by the map unit id its
// placement carries (an entity id stops indexing its placement once a load
// has withdrawn some).
type diaryRuntime struct {
	rows  int
	units map[uint16]DiaryUnit
	// types is the row of a creature made in play, by its type (UNIT-363).
	types map[int32]DiaryUnit
	// counted is the row a kill of a row is counted under, where another, and
	// cards the counted rows of a row's look, where not the row alone.
	counted map[uint16]uint16
	cards   map[uint16][]uint16
	// persons is the Humans row of each person whom no placement names: the
	// party at the mission's start, those made in the mission and, after LOAD,
	// whom the file binds to one. It is replaced, never edited.
	persons map[EntityID]uint16
}

// countedRow is the Units row the Diary counts a kill of u under.
func (d *diaryRuntime) countedRow(u DiaryUnit) int {
	if row, ok := d.counted[u.Row]; ok {
		return int(row)
	}
	return int(u.Row)
}

// SetDiaryUnits installs the Units collection length and the placement rows.
// A world with no rows records no kill.
func (w *World) SetDiaryUnits(rows int, units map[uint16]DiaryUnit) {
	w.diary = diaryRuntime{rows: rows, units: maps.Clone(units), types: w.diary.types,
		counted: w.diary.counted, cards: w.diary.cards, persons: w.diary.persons}
	w.constructPlayerDiary()
}

// constructPlayerDiary gives a World without one the local Player's Diary its
// constructor makes: one untouched element per Units row (SAV-667).
func (w *World) constructPlayerDiary() { w.constructDiary(SavedDiaryOwner{Player: true}) }

// TakesDiary reports whether the constructor that made e gave it a Diary. The
// first game makes one in the arm that also writes the player-character type
// word, so a hired or an ordinary placed Human has none (SAV-846, SAV-1785,
// HERO-CLASS-013). The second game's Human holds none (R2-ENGINE-208).
func (w *World) TakesDiary(e Entity) bool {
	return diaryBodies[w.game.diary].takes(e)
}

// ConstructActorDiaries gives each actor of ids that takes a Diary and holds
// none the one it is made with.
func (w *World) ConstructActorDiaries(ids []EntityID) {
	for _, id := range ids {
		if i := indexOfEntity(w.entities, id); i >= 0 && w.TakesDiary(w.entities[i]) {
			w.constructDiary(SavedDiaryOwner{Actor: id})
		}
	}
}

func (w *World) constructDiary(owner SavedDiaryOwner) {
	if w.diary.rows <= 0 || slices.ContainsFunc(w.savedDiaries, func(d SavedDiary) bool { return d.Owner == owner }) {
		return
	}
	rows := append(cloneSavedDiaries(w.savedDiaries), SavedDiary{Owner: owner, Length: w.diary.rows})
	sortSavedDiaries(rows)
	w.savedDiaries = rows
}

// StartDiary gives player his own Diary holding the counts he brings; his
// kills go to it (R2-ENGINE-772, R2-ENGINE-5225).
func (w *World) StartDiary(player uint32, counts []SavedDiaryEntry) {
	if player == 0 {
		return
	}
	owner := SavedDiaryOwner{PlayerID: player}
	w.constructDiary(owner)
	at := slices.IndexFunc(w.savedDiaries, func(d SavedDiary) bool { return d.Owner == owner })
	if at < 0 {
		return
	}
	rows := cloneSavedDiaries(w.savedDiaries)
	rows[at].Entries = w.DiaryCounts(counts)
	w.savedDiaries = rows
}

// DiaryCounts is entries as this World's Diary holds them: none past the cap
// and none outside the Units rows.
func (w *World) DiaryCounts(entries []SavedDiaryEntry) []SavedDiaryEntry {
	out := slices.DeleteFunc(slices.Clone(entries), func(e SavedDiaryEntry) bool {
		return e.Index < 0 || e.Index >= w.diary.rows || e.Count == 0
	})
	for i := range out {
		out[i].Count = min(out[i].Count, w.game.diaryCap())
	}
	return out
}

// PlayerDiaryEntries are the counts of the Diary player's kills go to, by
// Units row.
func (w *World) PlayerDiaryEntries(player uint32) []SavedDiaryEntry {
	if at := w.diaryOf(player); at >= 0 {
		return w.savedDiaries[at].Entries
	}
	return nil
}

// diaryOf is the index of the Diary player's kills go to, -1 without one.
func (w *World) diaryOf(player uint32) int {
	owner, ok := w.diaryOwner(player)
	if !ok {
		return -1
	}
	return slices.IndexFunc(w.savedDiaries, func(d SavedDiary) bool { return d.Owner == owner })
}

// diaryOwner names player's Diary: his own in a session; else the local
// Player's for a human slot, and a computer's by his Player identity.
func (w *World) diaryOwner(player uint32) (SavedDiaryOwner, bool) {
	switch {
	case w.visits:
		return SavedDiaryOwner{PlayerID: player}, true
	case player == SelfSlot || w.HumanOwner(player):
		return SavedDiaryOwner{Player: true}, true
	}
	players, _ := w.CurrentPlayers()
	at := slices.IndexFunc(players, func(p SavedGroupPlayer) bool { return p.Slot == player })
	if at < 0 {
		return SavedDiaryOwner{}, false
	}
	return SavedDiaryOwner{PlayerID: players[at].ID}, true
}

// SetDiaryTypes installs the row of each creature type for a body no placement
// names.
func (w *World) SetDiaryTypes(types map[int32]DiaryUnit) { w.diary.types = maps.Clone(types) }

// SetDiaryFold installs the first row of each repeated look and the row a kill
// of a row is counted under, where another. The card of a look reads the sum
// over its rows (DIV-4990).
func (w *World) SetDiaryFold(first, counted map[uint16]uint16) {
	looks := map[uint16][]uint16{}
	for row, to := range first {
		if looks[to] == nil {
			looks[to] = []uint16{to}
		}
		looks[to] = append(looks[to], row)
	}
	for row := range counted {
		if _, repeats := first[row]; !repeats && looks[row] == nil {
			looks[row] = []uint16{row}
		}
	}
	w.diary.counted, w.diary.cards = maps.Clone(counted), map[uint16][]uint16{}
	for _, rows := range looks {
		var under []uint16
		for _, row := range rows {
			under = append(under, uint16(w.diary.countedRow(DiaryUnit{Row: row})))
		}
		slices.Sort(under)
		under = slices.Compact(under)
		for _, row := range rows {
			w.diary.cards[row] = under
		}
	}
}

// DiaryRows is the installed Units collection length: a constructed Diary's
// element count.
func (w *World) DiaryRows() int { return w.diary.rows }

// CopyDiaryUnits installs src's Diary input on w.
func (w *World) CopyDiaryUnits(src *World) {
	if src != nil {
		w.diary = diaryRuntime{rows: src.diary.rows, units: maps.Clone(src.diary.units), types: maps.Clone(src.diary.types),
			counted: maps.Clone(src.diary.counted), cards: maps.Clone(src.diary.cards), persons: src.diary.persons}
		w.constructPlayerDiary()
	}
}

func (w *World) playerDiary() (SavedDiary, bool) {
	for _, d := range w.savedDiaries {
		if d.Owner.Player {
			return d, true
		}
	}
	return SavedDiary{}, false
}

// UnitsRow is the Units row e was built from, 0 when none is held.
func (w *World) UnitsRow(e Entity) int {
	if row := e.SourceBinding.DefinitionRow(); e.SourceBinding.ActorClass() == 1 && row != 0 {
		return int(row)
	}
	u, _ := w.diaryUnitOf(e)
	return int(u.Row)
}

// SetPersonRows adds the Humans rows of persons no placement names.
func (w *World) SetPersonRows(rows map[EntityID]uint16) {
	all := maps.Clone(w.diary.persons)
	if all == nil {
		all = map[EntityID]uint16{}
	}
	maps.Copy(all, rows)
	w.diary.persons = all
}

// boundPersonRow is the Humans row a file or a builder bound e to, 0 for none.
func boundPersonRow(e *Entity) uint16 {
	if class := e.SourceBinding.ActorClass(); class == 2 || class == 3 {
		return e.SourceBinding.TokenRow
	}
	return 0
}

// SettlePersonRows makes the rows those of the persons who stand in w and no
// placement names: the row installed for each, else what he is bound to. So a
// loaded World holds the rows the played one does, whoever is of the party.
func (w *World) SettlePersonRows() {
	rows := map[EntityID]uint16{}
	for i := range w.entities {
		e := &w.entities[i]
		if e.MapUnitID != 0 {
			continue
		}
		row := w.diary.persons[e.ID]
		if row == 0 {
			row = boundPersonRow(e)
		}
		if row != 0 {
			rows[e.ID] = row
		}
	}
	w.diary.persons = rows
}

// personRow is the Humans row e was built from, 0 when none is held. The row of
// a person no placement names is known to the machine that started the mission
// alone, so a network game has none.
func (w *World) personRow(e *Entity) int {
	if row := boundPersonRow(e); row != 0 {
		return int(row)
	}
	if e.MapUnitID != 0 {
		return int(w.diary.units[e.MapUnitID].Row)
	}
	if w.networkSession {
		return 0
	}
	return int(w.diary.persons[e.ID])
}

// diaryUnitOf is the row and face an entity's Diary scope names. A source
// binding states them for a restored actor; a placed creature states them
// through the installed placement rows, and one made in play through its type.
func (w *World) diaryUnitOf(e Entity) (DiaryUnit, bool) {
	if e.SourceBinding.Class != 0 {
		// A Diary row is one byte; the second game's records hold no Diary.
		return DiaryUnit{Row: uint16(uint8(e.SourceBinding.TokenRow)), Face: e.SourceBinding.Face}, true
	}
	u, ok := w.diary.units[e.MapUnitID]
	if e.MapUnitID == 0 && !e.Humanoid {
		u, ok = w.diary.types[e.TypeID]
	}
	return u, ok && u.Row <= 255
}

func diaryCount(d SavedDiary, row int) uint32 {
	i, found := slices.BinarySearchFunc(d.Entries, row, func(e SavedDiaryEntry, r int) int { return e.Index - r })
	if !found {
		return 0
	}
	return d.Entries[i].Count
}

// KnowledgeLevel is KnowledgeLevelFor the single-player slot.
func (w *World) KnowledgeLevel(e Entity) int { return w.KnowledgeLevelFor(SelfSlot, e) }

// KnowledgeLevelFor is the card level player holds for e: full for a human
// player's units, otherwise half the kills of a creature's look, and zero for
// every other unit (UNIT-146, DIV-4990). OwnGraded units are the exception.
func (w *World) KnowledgeLevelFor(player uint32, e Entity) int {
	if w.HumanOwner(e.Owner) && !w.OwnGraded(player, e) {
		return KnowledgeFull
	}
	u, ok := diaryBodies[w.game.diary].graded(w, e)
	if !ok {
		return 0
	}
	at := w.diaryOf(player)
	if at < 0 {
		return 0
	}
	rows, ok := w.diary.cards[u.Row]
	if !ok {
		rows = []uint16{u.Row}
	}
	kills := 0
	for _, row := range rows {
		kills += int(diaryCount(w.savedDiaries[at], int(row)))
	}
	return min(kills>>1, KnowledgeFull)
}

// OwnGraded reports that e is player's own creature whose card his Diary
// grades as it does a stranger's: the first game's rule for a type its table
// covers (UNIT-591).
func (w *World) OwnGraded(player uint32, e Entity) bool {
	body := diaryBodies[w.game.diary]
	if e.Owner != player || body.own == nil {
		return false
	}
	_, ok := body.own(w, e)
	return ok
}

func (w *World) knowledgeLevelOf(id EntityID) int {
	i := indexOfEntity(w.entities, id)
	if i < 0 {
		return 0
	}
	return w.KnowledgeLevel(w.entities[i])
}

// recordDiaryKill is the Diary writer, run when body ti falls below zero and,
// with torn, when it makes its death teardown; the rule counts one of the two.
// A victim whose credited killer is a living hero-typed unit of any player
// adds one to that player's count for its row. A Humanoid victim is
// admitted only for rows up to 63 (UNIT-147). It takes no victim-owner gate.
func (w *World) recordDiaryKill(ti int) {
	victim := w.entities[ti]
	if !victim.HasKillCredit {
		return
	}
	ci := indexOfEntity(w.entities, victim.KillCreditSource)
	if ci < 0 {
		return
	}
	killer := w.entities[ci]
	w.tallyKill(victim, killer)
	if w.diary.rows <= 0 || !InPersistBand(killer.TypeID) || killer.Dead() {
		return
	}
	u, ok := w.diaryUnitOf(victim)
	row := w.diary.countedRow(u)
	if !ok || row >= w.diary.rows {
		return
	}
	if !diaryBodies[w.game.diary].counts(victim, u, row) {
		return
	}
	if owner, ok := w.diaryOwner(killer.Owner); ok && !w.visits {
		w.constructDiary(owner)
	}
	w.addDiaryKill(killer.Owner, row)
}

// diaryRule selects which kinds a kill is counted and a card graded for.
type diaryRule uint8

const (
	diaryWindowed diaryRule = iota
	diaryServerKeyed
)

// diaryRuleBody holds how a diaryRule grades a card and admits a kill, and
// whether a player character has a Diary of its own.
// Both games count at the death teardown (UNIT-147, R2-ENGINE-772).
type diaryRuleBody struct {
	graded func(w *World, e Entity) (DiaryUnit, bool)
	counts func(victim Entity, u DiaryUnit, row int) bool
	takes  func(e Entity) bool
	// own grades a player's own creature, whose card then shows his Diary's
	// level; nil for none.
	own func(w *World, e Entity) (DiaryUnit, bool)
}

// windowedDiaryUnit is the first game's graded creature (UNIT-591).
func windowedDiaryUnit(w *World, e Entity) (DiaryUnit, bool) {
	if e.TypeID < diaryFirstCreatureTID || e.TypeID > diaryLastCreatureTID {
		return DiaryUnit{}, false
	}
	u, ok := w.diaryUnitOf(e)
	if !ok || u.Face < 1 || int32(u.Face) > diaryMaxFace || w.diary.countedRow(u) < diaryFirstCreatureRow {
		return DiaryUnit{}, false
	}
	return u, true
}

// diaryBodies holds the body each diaryRule runs.
var diaryBodies = [...]diaryRuleBody{
	diaryWindowed: {
		graded: windowedDiaryUnit,
		own:    windowedDiaryUnit,
		counts: func(victim Entity, _ DiaryUnit, row int) bool {
			return !(victim.Humanoid && row > diaryHumanRowLimit)
		},
		takes: func(e Entity) bool {
			return e.Humanoid && e.TypeID >= HeroTypeID(false, false) && e.TypeID <= HeroTypeID(true, true)
		},
	},
	diaryServerKeyed: {
		takes: func(Entity) bool { return false },
		graded: func(w *World, e Entity) (DiaryUnit, bool) {
			u, ok := w.diaryUnitOf(e)
			return u, ok && !u.NoServerKey
		},
		counts: func(_ Entity, u DiaryUnit, _ int) bool { return !u.NoServerKey },
	},
}

// addDiaryKill is the original's mutation on player's Diary: the word
// remainder falls while nonzero and the count rises while it is below the
// profile's cap.
func (w *World) addDiaryKill(player uint32, row int) {
	at := w.diaryOf(player)
	if at < 0 || row >= w.savedDiaries[at].Length {
		return
	}
	d := &w.savedDiaries[at]
	entries := slices.Clone(d.Entries)
	i, found := slices.BinarySearchFunc(entries, row, func(e SavedDiaryEntry, r int) int { return e.Index - r })
	if !found {
		entries = slices.Insert(entries, i, SavedDiaryEntry{Index: row, Remaining: diaryDefaultRemaining})
	}
	e := &entries[i]
	if e.Remaining != 0 {
		e.Remaining--
	}
	if e.Count < w.game.diaryCap() {
		e.Count++
	}
	d.Entries = entries
}
