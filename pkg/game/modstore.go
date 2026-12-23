package game

import (
	"fmt"
	"maps"

	"againrom/pkg/sim"
)

// modStore is one kind of per-campaign mod state: the campaign's values of
// that kind, keyed by the mod that declares them, each list ascending by id.
// It lives on the Town for one campaign run: a won mission's World gives its
// mod's values back, and a mission's entry seats them. The store is replaced
// whole and never edited in place, so a copied Town keeps its own.
type modStore[T any] map[string][]T

// modKind is the data one kind of mod state is built from: how a mod's list
// is kept, written to and read from the mod mark, and where it sits on the
// town, the Snapshot and the World. Every kind goes through its with, mark,
// unmark, restore and carry.
type modKind[T, M any] struct {
	// noun names the kind in a refusal of the mod mark.
	noun string
	// limit is the most entries one mod's list may hold.
	limit int
	// keep is a mod's list as the store keeps it; none leaves the store as it is.
	keep func(list []T) []T
	// toMark is one entry in the mod mark's form.
	toMark func(T) M
	// fromList reads one mod's non-empty marked list back, refusing a bad one.
	fromList func(modID string, marked []M) ([]T, error)
	// town is the store field on a Town, snapshot the one on a Snapshot.
	town     func(*Town) *modStore[T]
	snapshot func(*Snapshot) modStore[T]
	// held is what the won mission's World holds of this kind.
	held func(*sim.World) []T
}

// with is the store with modID's values replaced by the kept form of values.
func (k modKind[T, M]) with(s modStore[T], modID string, values []T) modStore[T] {
	kept := k.keep(values)
	if len(kept) == 0 {
		return s
	}
	out := maps.Clone(s)
	if out == nil {
		out = modStore[T]{}
	}
	out[modID] = kept
	return out
}

// mark is the store in the mod mark's form; nil for an empty store, so a
// mark without this kind keeps its bytes.
func (k modKind[T, M]) mark(s modStore[T]) map[string][]M {
	if len(s) == 0 {
		return nil
	}
	out := make(map[string][]M, len(s))
	for id, list := range s {
		marked := make([]M, len(list))
		for i, v := range list {
			marked[i] = k.toMark(v)
		}
		out[id] = marked
	}
	return out
}

// unmark reads the mod mark back into a store. An empty mod key or list, or
// one longer than a mod may hold, is refused, and so is what fromList refuses.
func (k modKind[T, M]) unmark(m map[string][]M) (modStore[T], error) {
	if len(m) == 0 {
		return nil, nil
	}
	out := make(modStore[T], len(m))
	for id, marked := range m {
		if id == "" || len(marked) == 0 || len(marked) > k.limit {
			return nil, fmt.Errorf("the mod mark holds %d %s under mod %q", len(marked), k.noun, id)
		}
		list, err := k.fromList(id, marked)
		if err != nil {
			return nil, err
		}
		out[id] = list
	}
	return out, nil
}

// storeOf is the town's store; nil for no town.
func (k modKind[T, M]) storeOf(t *Town) modStore[T] {
	if t == nil {
		return nil
	}
	return *k.town(t)
}

// restore puts a Snapshot's store on the town.
func (k modKind[T, M]) restore(c carrierTown) error {
	*k.town(c.t) = k.snapshot(c.s)
	return nil
}

// carry keeps on the town, as its mod's entry in the campaign store, the
// values the won mission's World holds.
func (k modKind[T, M]) carry(c carrierTown) error {
	if c.t != nil && c.w != nil && c.won != nil {
		k.keepOn(c.t, c.won.Mod, k.held(c.w))
	}
	return nil
}

// keepOn puts values on the town as mod modID's entry in the campaign store.
func (k modKind[T, M]) keepOn(t *Town, modID string, values []T) {
	f := k.town(t)
	*f = k.with(*f, modID, values)
}
