package sim

import (
	"maps"
	"math"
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
	// First is the first Units row sharing the placement row's type and face
	// when that is an earlier row; zero when the row is its own first. One
	// look is one count, so the Diary reads and writes First, not Row.
	First uint16
	// NoServerKey is set when the look's counted row has no server id in
	// 1..0x9ff. A game that keys its Diary by server id neither counts nor
	// grades such a unit.
	NoServerKey bool
}

// countRow is the Units row the Diary counts the unit's look under.
func (u DiaryUnit) countRow() int {
	if u.First != 0 {
		return int(u.First)
	}
	return int(u.Row)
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
	// first maps each Units row that repeats an earlier row's type and face
	// to that look's first row.
	first map[uint16]uint16
}

// SetDiaryUnits installs the Units collection length and the placement rows.
// A world with no rows records no kill.
func (w *World) SetDiaryUnits(rows int, units map[uint16]DiaryUnit) {
	w.diary = diaryRuntime{rows: rows, units: maps.Clone(units), types: w.diary.types, first: w.diary.first}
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
	slices.SortStableFunc(rows, func(a, b SavedDiary) int { return CompareSavedDiaryOwners(a.Owner, b.Owner) })
	w.savedDiaries = rows
}

// StartDiary gives player his own empty Diary; in a session every player's
// kills go to his own (R2-ENGINE-772).
func (w *World) StartDiary(player uint32) {
	if player != 0 {
		w.constructDiary(SavedDiaryOwner{PlayerID: player})
	}
}

// DiaryOver is start with the counts of player's Diary added, look by look.
func (w *World) DiaryOver(start []SavedDiaryEntry, player uint32) []SavedDiaryEntry {
	out := w.DiaryCounts(start)
	for _, e := range w.PlayerDiaryEntries(player) {
		if i := slices.IndexFunc(out, func(o SavedDiaryEntry) bool { return o.Index == e.Index }); i >= 0 {
			out[i].Count = min(out[i].Count+e.Count, w.game.diaryCap())
		} else {
			out = append(out, e)
		}
	}
	return out
}

// DiaryCounts is entries as this World's Diary holds them: one count a look,
// none past the cap and none outside the Units rows.
func (w *World) DiaryCounts(entries []SavedDiaryEntry) []SavedDiaryEntry {
	out := slices.DeleteFunc(slices.Clone(entries), func(e SavedDiaryEntry) bool {
		return e.Index < 0 || e.Index >= w.diary.rows || e.Count == 0
	})
	out = w.foldDiaryEntries(out)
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

// diaryOf is the index of the Diary player's kills go to, -1 without one: his
// own in a session, else the local Player's.
func (w *World) diaryOf(player uint32) int {
	owner := SavedDiaryOwner{Player: true}
	if w.visits {
		owner = SavedDiaryOwner{PlayerID: player}
	}
	return slices.IndexFunc(w.savedDiaries, func(d SavedDiary) bool { return d.Owner == owner })
}

// SetDiaryTypes installs the row of each creature type for a body no placement
// names.
func (w *World) SetDiaryTypes(types map[int32]DiaryUnit) { w.diary.types = maps.Clone(types) }

// SetDiaryFold installs the first row of each repeated look.
func (w *World) SetDiaryFold(first map[uint16]uint16) {
	w.diary.first = maps.Clone(first)
}

// FoldDiaryLooks moves every count held on a repeated row of a look onto that
// look's first row, so a Diary written before one look was one count reads and
// records as one. Counts add to the cap and the spent remainders add. A table
// with no repeated row, the first game's, answers diaries unchanged.
func (w *World) FoldDiaryLooks(diaries []SavedDiary) []SavedDiary {
	if len(w.diary.first) == 0 {
		return diaries
	}
	out := cloneSavedDiaries(diaries)
	for i := range out {
		out[i].Entries = w.foldDiaryEntries(out[i].Entries)
	}
	return out
}

func (w *World) foldDiaryEntries(entries []SavedDiaryEntry) []SavedDiaryEntry {
	type tally struct{ count, spent int }
	targets := map[int]bool{}
	for _, e := range entries {
		if first, ok := w.diary.first[uint16(e.Index)]; ok && e.Index >= 0 && e.Index <= 0xffff {
			targets[int(first)] = true
		}
	}
	if len(targets) == 0 {
		return entries
	}
	var kept []SavedDiaryEntry
	sums := map[int]tally{}
	for _, e := range entries {
		to := e.Index
		if first, ok := w.diary.first[uint16(e.Index)]; ok && e.Index >= 0 && e.Index <= 0xffff {
			to = int(first)
		}
		if !targets[to] {
			kept = append(kept, e)
			continue
		}
		t := sums[to]
		t.count += int(e.Count)
		t.spent += max(0, diaryDefaultRemaining-int(e.Remaining))
		sums[to] = t
	}
	for to, t := range sums {
		kept = append(kept, SavedDiaryEntry{
			Index:     to,
			Count:     uint32(min(uint32(t.count), w.game.diaryCap())),
			Remaining: uint16(max(0, diaryDefaultRemaining-t.spent)),
		})
	}
	slices.SortFunc(kept, func(a, b SavedDiaryEntry) int { return a.Index - b.Index })
	return kept
}

// DiaryRows is the installed Units collection length: a constructed Diary's
// element count.
func (w *World) DiaryRows() int { return w.diary.rows }

// CopyDiaryUnits installs src's Diary input on w.
func (w *World) CopyDiaryUnits(src *World) {
	if src != nil {
		w.diary = diaryRuntime{rows: src.diary.rows, units: maps.Clone(src.diary.units), types: maps.Clone(src.diary.types), first: maps.Clone(src.diary.first)}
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
// player's units, otherwise the Diary nibble of a creature's row and face, and
// zero for every other unit (UNIT-146).
func (w *World) KnowledgeLevelFor(player uint32, e Entity) int {
	if w.HumanOwner(e.Owner) {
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
	return min(int(diaryCount(w.savedDiaries[at], u.countRow())>>1), KnowledgeFull)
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
// A victim whose credited killer is a living hero-typed unit of a human player
// adds one to that player's count for its row. A Humanoid victim is
// admitted only for rows up to 63 (UNIT-147). It takes no victim-owner gate.
func (w *World) recordDiaryKill(ti int, torn bool) {
	victim := w.entities[ti]
	if !victim.HasKillCredit {
		return
	}
	ci := indexOfEntity(w.entities, victim.KillCreditSource)
	if ci < 0 {
		return
	}
	killer := w.entities[ci]
	if diaryBodies[w.game.diary].tallied(torn) {
		w.tallyKill(victim, killer)
	}
	if w.diary.rows <= 0 || !InPersistBand(killer.TypeID) || killer.Dead() || !w.HumanOwner(killer.Owner) {
		return
	}
	u, ok := w.diaryUnitOf(victim)
	row := u.countRow()
	if !ok || row >= w.diary.rows {
		return
	}
	if !diaryBodies[w.game.diary].counts(victim, u, row, torn) {
		return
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
// The first game counts at the death teardown (UNIT-147, MISSION-185).
type diaryRuleBody struct {
	graded func(w *World, e Entity) (DiaryUnit, bool)
	counts func(victim Entity, u DiaryUnit, row int, torn bool) bool
	takes  func(e Entity) bool
	// tallied reports which of a victim's two calls, the one at its teardown
	// (torn) or the earlier one, counts the kill in the Player tally.
	tallied func(torn bool) bool
	// monstersMost is the largest monster count of the Player tally: 0 where
	// the Diary states it.
	monstersMost uint32
}

// diaryBodies holds the body each diaryRule runs.
var diaryBodies = [...]diaryRuleBody{
	diaryWindowed: {
		tallied:      func(torn bool) bool { return torn },
		monstersMost: math.MaxUint32,
		graded: func(w *World, e Entity) (DiaryUnit, bool) {
			if e.TypeID < diaryFirstCreatureTID || e.TypeID > diaryLastCreatureTID {
				return DiaryUnit{}, false
			}
			u, ok := w.diaryUnitOf(e)
			if !ok || u.Face < 1 || int32(u.Face) > diaryMaxFace || u.countRow() < diaryFirstCreatureRow {
				return DiaryUnit{}, false
			}
			return u, true
		},
		counts: func(victim Entity, _ DiaryUnit, row int, torn bool) bool {
			return torn && !(victim.Humanoid && row > diaryHumanRowLimit)
		},
		takes: func(e Entity) bool {
			return e.Humanoid && e.TypeID >= HeroTypeID(false, false) && e.TypeID <= HeroTypeID(true, true)
		},
	},
	diaryServerKeyed: {
		takes:   func(Entity) bool { return false },
		tallied: func(torn bool) bool { return !torn },
		graded: func(w *World, e Entity) (DiaryUnit, bool) {
			u, ok := w.diaryUnitOf(e)
			return u, ok && !u.NoServerKey
		},
		counts: func(_ Entity, u DiaryUnit, _ int, torn bool) bool { return !torn && !u.NoServerKey },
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
