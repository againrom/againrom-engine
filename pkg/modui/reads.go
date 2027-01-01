package modui

import (
	"slices"

	"againrom/pkg/rules"
)

// Units is what the scripts of a window ask: the units of a map, or the party
// in a town. It answers as things are when it is asked.
type Units interface {
	rules.UnitSource
	Seconds() uint64
	// Party is the player's permanent heroes, the leader first.
	Party() []uint32
	// Member is what the party of a town calls unit id, empty on a map.
	Member(id uint32) string
	// ItemName is a thing's shown name in UTF-8.
	ItemName(ref rules.ItemRef) string
	// PlayerName is a player's shown name in UTF-8.
	PlayerName(id uint32) string
	ChoiceName(rules.ItemChoice) string
	ItemCell(rules.ItemRef) Cell
	ItemLines(rules.ItemRef, *Cell) []string
	Spell(id uint32, spell int) rules.BookSpell
}

type readKind uint8

const (
	readUnit readKind = iota
	readNumber
	readFamily
	readRatings
	readEffects
	readItems
	readItem
	readItemWord
	readItemKind
	readItemEffects
	readEnchant
	readItemLines
	readItemName
	readCount
	readRoom
	readParty
	readSpell
	readTime
	readLive
	readCell
	readPlayers
	readPlayerName
	readRelation
	readUnitsNear
)

// readKey is one question to a Units.
type readKey struct {
	kind readKind
	ref  rules.ItemRef
	n    int
	word string
	cell rules.CellAsk
	near rules.UnitsAsk
	pair [2]int64
}

type (
	unitAnswer struct {
		unit rules.Unit
		ok   bool
	}
	wordAnswer struct {
		word, more string
		ok         bool
	}
	roomAnswer  struct{ fits, known bool }
	countAnswer struct {
		n  int64
		ok bool
	}
	cellAnswer struct {
		state rules.CellState
		err   error
	}
	playersAnswer struct {
		rows []rules.Player
		err  error
	}
	nearAnswer struct {
		ids []uint32
		err error
	}
	relationAnswer struct {
		relation rules.Relation
		err      error
	}
)

func (k readKey) ask(u Units) any {
	id := k.ref.Unit
	switch k.kind {
	case readTime:
		return u.Seconds()
	case readLive:
		n, ok := u.Live(id, int32(k.n))
		return countAnswer{int64(n), ok}
	case readUnit:
		unit, ok := u.Unit(id)
		return unitAnswer{unit, ok}
	case readNumber:
		return u.Number(id, rules.UnitField(k.n))
	case readFamily:
		kind, typ := u.Family(id)
		return wordAnswer{word: kind, more: typ}
	case readRatings:
		return u.Ratings(id)
	case readEffects:
		return u.Effects(id)
	case readItems:
		return u.Items(id, k.ref.Worn)
	case readItem:
		return u.Item(k.ref)
	case readItemWord:
		return u.ItemWord(k.ref)
	case readItemKind:
		kind, both := u.ItemKind(k.ref)
		return wordAnswer{word: kind, ok: both}
	case readEnchant:
		return u.EnchantChoices(k.ref, uint8(k.n))
	case readItemEffects:
		return u.ItemEffects(k.ref)
	case readItemLines:
		return u.ItemLines(k.ref, nil)
	case readItemName:
		return u.ItemName(k.ref)
	case readCount:
		n, ok := u.CountItem(id, k.word)
		return countAnswer{n, ok}
	case readRoom:
		fits, known := u.HasRoom(id, k.word)
		return roomAnswer{fits, known}
	case readParty:
		return u.Party()
	case readCell:
		state, err := u.Cell(k.cell)
		return cellAnswer{state, err}
	case readPlayers:
		rows, err := u.Players()
		return playersAnswer{rows, err}
	case readUnitsNear:
		ids, err := u.UnitsNear(k.near)
		return nearAnswer{ids, err}
	case readPlayerName:
		return u.PlayerName(id)
	case readRelation:
		relation, err := u.Relation(k.pair[0], k.pair[1])
		return relationAnswer{relation, err}
	}
	return u.Spell(id, k.n)
}

func sameAnswer(a, b any) bool {
	switch a := a.(type) {
	case []string:
		return slices.Equal(a, b.([]string))
	case []uint32:
		return slices.Equal(a, b.([]uint32))
	case []rules.UnitEffect:
		return slices.Equal(a, b.([]rules.UnitEffect))
	case []rules.EnchantChoice:
		return slices.Equal(a, b.([]rules.EnchantChoice))
	case []rules.ItemEffect:
		return slices.Equal(a, b.([]rules.ItemEffect))
	case cellAnswer:
		now := b.(cellAnswer)
		return a.state == now.state && (a.err == nil) == (now.err == nil)
	case playersAnswer:
		now := b.(playersAnswer)
		return slices.Equal(a.rows, now.rows) && (a.err == nil) == (now.err == nil)
	case nearAnswer:
		now := b.(nearAnswer)
		return slices.Equal(a.ids, now.ids) && (a.err == nil) == (now.err == nil)
	case relationAnswer:
		now := b.(relationAnswer)
		return a.relation == now.relation && (a.err == nil) == (now.err == nil)
	}
	return a == b
}

// Reads is a Units that keeps each question of one page and its answer, so
// that the page is filled anew when an answer changes and for nothing else.
type Reads struct {
	Units
	was   map[readKey]any
	items map[uint32]func(Units) bool
}

// Kept is r, or nil when nothing was asked.
func (r *Reads) Kept() *Reads {
	if r == nil || len(r.was)+len(r.items) == 0 {
		return nil
	}
	// Replace per-cell questions with one comparison per pack on a map.
	if source, ok := r.Units.(interface{ WatchItems(uint32) func(Units) bool }); ok {
		for k := range r.was {
			if k.kind < readItems || k.kind > readItemName || k.ref.Worn && k.ref.Cell == 1 {
				continue
			}
			if r.items == nil {
				r.items = make(map[uint32]func(Units) bool)
			}
			if id := k.ref.Unit; r.items[id] == nil {
				r.items[id] = source.WatchItems(id)
			}
			delete(r.was, k)
		}
		if len(r.items) > 0 {
			rest := make(map[readKey]any, len(r.was))
			for k, answer := range r.was {
				if k.kind != readCount || r.items[k.ref.Unit] == nil {
					rest[k] = answer
				}
			}
			r.was = rest
		}
	}
	r.Units = nil
	return r
}

// Changed asks now every question again until one has another answer.
func (r *Reads) Changed(now Units) bool {
	if r == nil || len(r.was)+len(r.items) == 0 {
		return false
	}
	if now == nil {
		return true
	}
	for _, changed := range r.items {
		if changed(now) {
			return true
		}
	}
	for k, was := range r.was {
		if !sameAnswer(was, k.ask(now)) {
			return true
		}
	}
	return false
}

func readOf[T any](r *Reads, k readKey) T {
	if k.ref.Word != "" {
		return k.ask(r.Units).(T)
	}
	v, ok := r.was[k]
	if !ok {
		v = k.ask(r.Units)
		if r.was == nil {
			r.was = map[readKey]any{}
		}
		r.was[k] = v
	}
	return v.(T)
}

func ofUnit(id uint32) rules.ItemRef { return rules.ItemRef{Unit: id} }

func (r *Reads) Seconds() uint64 { return readOf[uint64](r, readKey{kind: readTime}) }

func (r *Reads) WatchesTime() bool {
	if r == nil {
		return false
	}
	_, ok := r.was[readKey{kind: readTime}]
	return ok
}

func (r *Reads) Live(id uint32, field int32) (int32, bool) {
	a := readOf[countAnswer](r, readKey{kind: readLive, ref: ofUnit(id), n: int(field)})
	return int32(a.n), a.ok
}

func (r *Reads) Unit(id uint32) (rules.Unit, bool) {
	a := readOf[unitAnswer](r, readKey{kind: readUnit, ref: ofUnit(id)})
	return a.unit, a.ok
}

func (r *Reads) Number(id uint32, field rules.UnitField) int64 {
	return readOf[int64](r, readKey{kind: readNumber, ref: ofUnit(id), n: int(field)})
}

func (r *Reads) Family(id uint32) (kind, typ string) {
	a := readOf[wordAnswer](r, readKey{kind: readFamily, ref: ofUnit(id)})
	return a.word, a.more
}

func (r *Reads) Ratings(id uint32) rules.Ratings {
	return readOf[rules.Ratings](r, readKey{kind: readRatings, ref: ofUnit(id)})
}

func (r *Reads) Effects(id uint32) []rules.UnitEffect {
	return readOf[[]rules.UnitEffect](r, readKey{kind: readEffects, ref: ofUnit(id)})
}

func (r *Reads) Items(id uint32, worn bool) int {
	return readOf[int](r, readKey{kind: readItems, ref: rules.ItemRef{Unit: id, Worn: worn}})
}

func (r *Reads) Item(ref rules.ItemRef) rules.ItemFacts {
	return readOf[rules.ItemFacts](r, readKey{kind: readItem, ref: ref})
}

func (r *Reads) ItemWord(ref rules.ItemRef) string {
	return readOf[string](r, readKey{kind: readItemWord, ref: ref})
}

func (r *Reads) ItemKind(ref rules.ItemRef) (string, bool) {
	a := readOf[wordAnswer](r, readKey{kind: readItemKind, ref: ref})
	return a.word, a.ok
}

func (r *Reads) EnchantChoices(ref rules.ItemRef, replace uint8) []rules.EnchantChoice {
	return readOf[[]rules.EnchantChoice](r, readKey{kind: readEnchant, ref: ref, n: int(replace)})
}

func (r *Reads) ItemEffects(ref rules.ItemRef) []rules.ItemEffect {
	return readOf[[]rules.ItemEffect](r, readKey{kind: readItemEffects, ref: ref})
}

func (r *Reads) ItemLines(ref rules.ItemRef, c *Cell) []string {
	if c != nil {
		return r.Units.ItemLines(ref, c)
	}
	return readOf[[]string](r, readKey{kind: readItemLines, ref: ref})
}

func (r *Reads) ItemName(ref rules.ItemRef) string {
	return readOf[string](r, readKey{kind: readItemName, ref: ref})
}

func (r *Reads) CountItem(id uint32, word string) (int64, bool) {
	a := readOf[countAnswer](r, readKey{kind: readCount, ref: ofUnit(id), word: word})
	return a.n, a.ok
}

func (r *Reads) HasRoom(id uint32, word string) (fits, known bool) {
	a := readOf[roomAnswer](r, readKey{kind: readRoom, ref: ofUnit(id), word: word})
	return a.fits, a.known
}

func (r *Reads) Cell(ask rules.CellAsk) (rules.CellState, error) {
	a := readOf[cellAnswer](r, readKey{kind: readCell, cell: ask})
	return a.state, a.err
}

func (r *Reads) UnitsNear(ask rules.UnitsAsk) ([]uint32, error) {
	a := readOf[nearAnswer](r, readKey{kind: readUnitsNear, near: ask})
	return a.ids, a.err
}

func (r *Reads) Players() ([]rules.Player, error) {
	a := readOf[playersAnswer](r, readKey{kind: readPlayers})
	return a.rows, a.err
}

func (r *Reads) PlayerName(id uint32) string {
	return readOf[string](r, readKey{kind: readPlayerName, ref: ofUnit(id)})
}

func (r *Reads) Relation(from, to int64) (rules.Relation, error) {
	a := readOf[relationAnswer](r, readKey{kind: readRelation, pair: [2]int64{from, to}})
	return a.relation, a.err
}

func (r *Reads) Party() []uint32 { return readOf[[]uint32](r, readKey{kind: readParty}) }

func (r *Reads) Spell(id uint32, spell int) rules.BookSpell {
	return readOf[rules.BookSpell](r, readKey{kind: readSpell, ref: ofUnit(id), n: spell})
}
