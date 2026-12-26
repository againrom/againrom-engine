package sim

import (
	"cmp"
	"fmt"
	"slices"
	"sort"
)

// Sack is one ground sack: a cell, a purse and the item codes it carries.
//
// It is not an entity: it does not tick, holds no timer, takes no order and
// is in no actor list, so it is a value the world holds in a list of its own
// rather than a shape that would hand every entity invariant — health,
// movement domain, facing, decay — to something none of them describes.
//
// Gold and Items are CARRIED and interpreted nowhere in this tier: an item
// code's class and index are the format leaf's business (alm.ItemClass,
// alm.ItemIndex), and this package reads neither.
type Sack struct {
	ObjectID SavedObjectID
	X, Y     int32
	Gold     uint32
	// Items is the code projection retained for callers that only draw item
	// classes. ItemInstances is the canonical payload; constructors accept
	// either, but reject conflicting double representations.
	Items         []uint16
	ItemInstances []ItemInstance
	// Index is the insert index of a sack with no object row; the row's
	// container holds it after (ITEM-256).
	Index PackIndex
	// runtimeID is the Sack's runtime id while it has no object row; the row's
	// Token carries it after.
	runtimeID uint32
	// kept: the session pass leaves the sack, the original's +0x44 (keepSack).
	kept bool
	// laid is the sack's place in the order the session pass walks, later
	// sacks higher; the map's own stand first, in the order of the map file
	// (R2-ENGINE-5773). 0 is a sack of a map without the pass.
	laid uint32
}

// SackTokenValue is Sack's own `+0x1c` rule (ITEM-SACK-010): gold plus the
// sum of each contained item record's own `+0x1c`, its unit price
// (SHOP-PRICE-011; SHOP-SELL-010 multiplies a count only when selling). items
// holds one entry per written record. The sum is the field's own dword
// arithmetic, so an item priced -1 subtracts one and the result wraps; no
// claim establishes a clamp.
func SackTokenValue(gold uint32, items []ItemInstance) uint32 {
	value := gold
	for _, item := range items {
		value += uint32(item.Price)
	}
	return value
}

// sackRecordSum is gold plus the unit price of each record a sack's
// container writes: a stack contributes its unit price once, whatever its
// count, and units with no stored record are folded as the container folds
// them. SackTokenValue's dword is its low 32 bits. Gold is a signed dword
// (ITEM-137, R2-ENGINE-7490).
func (w *World) sackRecordSum(s Sack, indexed map[SavedObjectID]*SavedObjectContainer) int64 {
	folded := func() int64 {
		value := int64(int32(s.Gold))
		for _, stack := range FoldItems(s.ItemInstances) {
			value += int64(stack.Price)
		}
		return value
	}
	if s.ObjectID == 0 {
		return folded()
	}
	c := indexed[s.ObjectID]
	if indexed == nil {
		c = w.savedObjects.container(SavedObjectOwner{Kind: SavedOwnerSack, Object: s.ObjectID})
	}
	if c == nil {
		return folded()
	}
	value := int64(int32(s.Gold))
	next := 0
	for _, id := range c.Items {
		if id == 0 {
			if next < len(s.ItemInstances) {
				value += int64(s.ItemInstances[next].Price)
			}
			next++
			continue
		}
		row := w.savedObjects.item(id)
		if row == nil {
			return folded()
		}
		value += int64(row.Value.Price)
		next += int(row.Value.Count)
	}
	return value
}

func (w *World) sackRecordValue(s Sack) uint32 { return uint32(w.sackRecordSum(s, nil)) }

// SackValue is the value of the sack at a cell, gold plus its records' unit
// prices, the input of the sack's frame (ITEM-137).
func (w *World) SackValue(x, y int32) (int64, bool) {
	if i := w.savedGroundIndex(x, y); i >= 0 {
		return w.sackRecordSum(w.sacks[i], nil), true
	}
	return 0, false
}

func (w *World) SackCount() int { return len(w.sacks) }

// VisitSacks reports cells in order. Rune flags need no record values.
func (w *World) VisitSacks(withValue bool, visit func(x, y int32, runes [2]bool, value int64)) {
	var indexed map[SavedObjectID]*SavedObjectContainer
	for _, s := range w.sacks {
		var value int64
		if withValue {
			if s.ObjectID != 0 && indexed == nil && w.savedObjects != nil {
				indexed = make(map[SavedObjectID]*SavedObjectContainer, len(w.sacks))
				for i := range w.savedObjects.Containers {
					c := &w.savedObjects.Containers[i]
					if c.Owner == (SavedObjectOwner{Kind: SavedOwnerSack, Object: c.Owner.Object}) && indexed[c.Owner.Object] == nil {
						indexed[c.Owner.Object] = c
					}
				}
			}
			value = w.sackRecordSum(s, indexed)
		}
		visit(s.X, s.Y, w.RunesIn(s), value)
	}
}

func sackItems(s Sack) ([]ItemInstance, error) {
	if len(s.Items) != 0 && len(s.ItemInstances) != 0 {
		if len(s.Items) != len(s.ItemInstances) {
			return nil, fmt.Errorf("sack at (%d,%d) has conflicting item representations", s.X, s.Y)
		}
		for i := range s.Items {
			if s.Items[i] != s.ItemInstances[i].Code {
				return nil, fmt.Errorf("sack at (%d,%d) has conflicting item representations", s.X, s.Y)
			}
		}
	}
	if len(s.ItemInstances) != 0 {
		return cloneItems(s.ItemInstances), nil
	}
	return rawPlainItems(s.Items), nil
}

func makeSack(x, y int32, gold uint32, items []ItemInstance) Sack {
	items = cloneItems(items)
	return Sack{X: x, Y: y, Gold: gold, Items: itemCodes(items), ItemInstances: items}
}

func cloneGroundSacks(in []Sack) []Sack {
	out := slices.Clone(in)
	for i := range out {
		out[i].ItemInstances = cloneItems(out[i].ItemInstances)
	}
	return out
}

func publicSack(s Sack) Sack {
	items := cloneItems(s.ItemInstances)
	out := Sack{ObjectID: s.ObjectID, X: s.X, Y: s.Y, Gold: s.Gold, Items: itemCodes(items), Index: s.ownIndex()}
	if itemsHaveMetadata(items) {
		out.ItemInstances = items
	}
	return out
}

// sackFault names what is wrong with s over a world of bounds b, or nil when
// it is a state this package can produce.
//
// It is the ONE per-sack predicate, called by both normaliseSacks — to
// learn which entries to refuse — and the decoder — to refuse the same
// shape on the way in, which is the split patrolFault and decayFault already
// model: a constructor that could build what the decoder will not read back
// would build worlds this package cannot marshal and read again.
//
// The one thing it refuses is a cell outside b: NOT clamped, NOT wrapped and
// NOT dropped, on the rule the entity's own X and Y take — nothing here is
// a state this package repairs on a caller's behalf.
func sackFault(b Bounds, s Sack) error {
	if _, in := cellIndexIn(b, s.X, s.Y); !in {
		return fmt.Errorf("sack at (%d,%d) is outside %dx%d", s.X, s.Y, b.Width, b.Height)
	}
	return nil
}

// normaliseSacks is the constructor's own act: it turns a caller's list into
// the one legal representation a world may hold, which the decoder then only
// ever has to refuse a departure from.
//
// ONE SACK PER CELL: entries naming the same cell are folded into one, in
// the order they were given — the original's own sack maker looks the cell
// up first and pours into what is already there rather than building a
// second, so this fold reproduces exactly that. The purses ADD, wrapping at
// the 32-bit width as the original's own addition does (D-8), and the item
// lists JOIN in argument order — the order the caller named the entries
// in, not any order this function chooses.
//
// THE RESULT IS SORTED ascending by (Y, X), so a world's contents depend on
// the sacks named and not on the order they were named in — and an entry
// whose cell falls outside b is REFUSED, on sackFault's own ground.
//
// The cell index is only queried. Input order decides merges, and the
// final sort alone decides the order of the saved sacks.
func normaliseSacks(b Bounds, in []Sack) ([]Sack, error) {
	var out []Sack
	byCell := make(map[[2]int32]int)
	for _, s := range in {
		if err := sackFault(b, s); err != nil {
			return nil, err
		}
		items, err := sackItems(s)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			if err := itemWeightFault(item.Code, item.WeightPresent, item.Weight); err != nil {
				return nil, err
			}
		}
		key := [2]int32{s.X, s.Y}
		if i, found := byCell[key]; found {
			if out[i].ObjectID != 0 || s.ObjectID != 0 {
				return nil, fmt.Errorf("sack at (%d,%d) has conflicting object identities", s.X, s.Y)
			}
			out[i].Gold += s.Gold // wraps at 32 bits (D-8)
			out[i].ItemInstances = append(out[i].ItemInstances, items...)
			out[i].Items = append(out[i].Items, itemCodes(items)...)
			continue
		}
		entry := makeSack(s.X, s.Y, s.Gold, items)
		entry.ObjectID, entry.Index = s.ObjectID, s.ownIndex()
		byCell[key] = len(out)
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Y < out[j].Y || (out[i].Y == out[j].Y && out[i].X < out[j].X)
	})
	return out, nil
}

// sackAt reports whether a ground sack occupies (x, y).
//
// It is a BINARY SEARCH over the world's own ordered list: the list is
// ascending by (Y, X), which is the same key the search steps on, so no
// index, no map and no plane is needed to answer it. The original keeps a
// per-cell flag beside a hash bucket; this is a different mechanism for the
// same answer, and the difference is not observable through the sack query
// (D-2) — this build's only reader of a sack's presence, not of anything
// it carries.
func (w *World) sackAt(x, y int32) bool {
	return w.savedGroundIndex(x, y) >= 0
}

func (w *World) savedGroundIndex(x, y int32) int {
	i := sort.Search(len(w.sacks), func(i int) bool {
		s := w.sacks[i]
		return s.Y > y || (s.Y == y && s.X >= x)
	})
	if i < len(w.sacks) && w.sacks[i].X == x && w.sacks[i].Y == y {
		return i
	}
	return -1
}

// pourSack merges gold and items onto the ground sack at (x, y), or plants a
// fresh one there when the cell holds none — every ground-placing caller's
// shared primitive (the death drop, dropAll, and the player's own ground
// drop; see the doc below for all three).
//
// IT IS sackAt's OWN SEARCH, restated here rather than reused because this
// call needs the INDEX to either merge at or insert at, exactly as
// TakeSack (carry.go) restates it for the index it needs to remove.
// MERGING ADDS items ONE BY ONE AT THE FOUND SACK'S INSERT INDEX (ITEM-256)
// and adds gold with uint32 wrapping, the same one-sack-per-cell rule
// normaliseSacks applies at load.
// PLANTING A FRESH
// SACK INSERTS AT THE SEARCH'S OWN INDEX, which preserves the (Y, X) order
// by construction: nothing here re-sorts and nothing re-scans, and a
// sort.Slice in its place would be a second place deciding what the
// list's order is, free to disagree with this one.
//
// ITEMS IS DEEP-COPIED at the boundary. Every caller supplies complete item
// instances now, and their Effects slices are mutable values; the sack must
// not alias the corpse, container or caller after ownership moves.
func (w *World) pourSack(x, y int32, gold uint32, items []ItemInstance) {
	j := sort.Search(len(w.sacks), func(j int) bool {
		s := w.sacks[j]
		return s.Y > y || (s.Y == y && s.X >= x)
	})
	if j < len(w.sacks) && w.sacks[j].X == x && w.sacks[j].Y == y {
		w.sacks[j].Gold += gold
		w.sacks[j].ItemInstances = w.addToSack(w.sacks[j], items)
		w.sacks[j].Items = itemCodes(w.sacks[j].ItemInstances)
		w.noteSavedSackAddition(w.sacks[j], len(items) != 0)
		return
	}
	w.sacks = append(w.sacks, Sack{})
	copy(w.sacks[j+1:], w.sacks[j:])
	w.sacks[j] = makeSack(x, y, gold, items)
	// A Sack constructor takes the lowest clear runtime-id bit (SAV-1368).
	w.sacks[j].runtimeID = w.allocateRuntimeID()
	if w.runsSackPass() {
		w.sacks[j].laid = w.lastSackLaid() + 1
	}
	w.registerPlacedSackCell(x, y)
}

// sessionSackRule is a game's rule of the random ground sacks of a session map.
type sessionSackRule struct {
	// The pass lays sacks below a limit: the map's width over perWidth, or its
	// area over perArea.
	perWidth, perArea int
	// chance is how many of 21 passes lay one.
	chance int32
	// culls: the pass removes sacks above the limit.
	culls bool
	// startLeast is the least a fresh map gets, else half the limit; zero lays
	// none at the start.
	startLeast int
	// leastPrice is the lowest price of a random item.
	leastPrice int32
}

var (
	// ITEM-423, ITEM-468, ITEM-SPAWN-027
	firstGameSessionSacks = sessionSackRule{perArea: 400, chance: 2, startLeast: 10}
	// R2-ENGINE-4446
	secondGameSessionSacks = sessionSackRule{perWidth: 2, chance: 1, culls: true, leastPrice: 10}
)

func (r sessionSackRule) limit(b Bounds) int {
	if r.perArea != 0 {
		return int(b.Width) * int(b.Height) / r.perArea
	}
	return int(b.Width) / r.perWidth
}

// runsSackPass reports a map whose world pass culls ground sacks.
func (w *World) runsSackPass() bool { return w.game.sessionSacks.culls && w.build.SessionMap }

// lastSackLaid is the place of the newest sack.
func (w *World) lastSackLaid() uint32 {
	last := uint32(0)
	for _, s := range w.sacks {
		last = max(last, s.laid)
	}
	return last
}

// deathSackRefuses reports a cell whose sack a death bag merges nothing into:
// one of the build's DeathSackCap entries or more (BuildRules.DeathSackCap).
func (w *World) deathSackRefuses(x, y int32) bool {
	if w.build.DeathSackCap <= 0 {
		return false
	}
	j := w.savedGroundIndex(x, y)
	return j >= 0 && len(foldContainer(appendItems(nil, w.sacks[j].ItemInstances), w.SpellGame())) >= w.build.DeathSackCap
}

// deathBagAt is the items a death drop pours at (x, y): none where the
// cell's sack refuses the bag, whose items are then lost.
func (w *World) deathBagAt(x, y int32, items []ItemInstance) []ItemInstance {
	if w.deathSackRefuses(x, y) {
		return nil
	}
	return items
}

// playersOwnHero reports that e is his player's own hero in a multiplayer
// session of either game, whose death follows the second game's rule
// (R2-ENGINE-5075). sessionHeroHeld asks for any hero body.
func (w *World) playersOwnHero(e Entity) bool {
	if !w.visits {
		return false
	}
	hero, ok := w.innHero(e.Owner)
	return ok && hero.ID == e.ID
}

// keepSack marks the sack at (x, y) as one the session pass leaves, on a map
// that has the pass: what a player's hand dropped, what his own hero's death
// left and a rune at its start. Nothing takes the mark off, and what joins a
// marked sack is kept with it (R2-ENGINE-6438, R2-ENGINE-2981).
func (w *World) keepSack(x, y int32) {
	if !w.runsSackPass() {
		return
	}
	if j := w.savedGroundIndex(x, y); j >= 0 {
		w.sacks[j].kept = true
	}
}

// markHeroSack keeps the sack at (x, y), which entity i's death just added to,
// when i is a session hero.
func (w *World) markHeroSack(i int, x, y int32) {
	if w.playersOwnHero(w.entities[i]) {
		w.keepSack(x, y)
	}
}

// sessionSackScroll reports whether the session's sack pass runs the Russian
// server's rule outside cooperative play.
func (w *World) sessionSackScroll() bool {
	return w.build.SessionSackEighth && w.build.GameType != GameCooperative
}

// sackLimit is the count the session pass removes sacks above and adds them
// below: the game's, an eighth of it under sessionSackScroll (R2-ENGINE-4447,
// R2-ENGINE-5621).
func (w *World) sackLimit() int {
	limit := w.game.sessionSacks.limit(w.bounds)
	if w.sessionSackScroll() {
		limit /= 8
	}
	return limit
}

// sessionSackCell draws the cell of a session sack, ten cells inside the map.
func (w *World) sessionSackCell() (x, y int32) {
	x = w.uniform(int32(byte(w.bounds.Width-20))) + 10
	y = w.uniform(int32(byte(w.bounds.Height-20))) + 10
	return x, y
}

// sessionSackPlace reports whether the cell takes a session sack.
func (w *World) sessionSackPlace(x, y int32) bool {
	return sackFault(w.bounds, Sack{X: x, Y: y}) == nil && w.terminalLootGround(x, y)
}

// discardSackAt takes the sack at index at off the ground with its contents
// and their saved objects; a refusal leaves the World as it was.
func (w *World) discardSackAt(at int) bool {
	s := w.sacks[at]
	if w.savedCellPlanes == nil && (s.ObjectID == 0 || w.savedObjects == nil) {
		w.sacks = slices.Concat(w.sacks[:at], w.sacks[at+1:])
		return true
	}
	n := w.sourceMutationCopy(0)
	n.sacks = slices.Delete(n.sacks, at, at+1)
	if n.savedCellPlanes != nil {
		if _, issue := n.removeSavedSackCell(uint16(s.X) | uint16(s.Y)<<8); issue != "" {
			return false
		}
	}
	if s.ObjectID != 0 && n.savedObjects != nil {
		if n.savedObjects.DiscardSack(s.ObjectID, s.Gold) != nil || n.validateSavedObjects() != nil {
			return false
		}
	}
	*w = n
	return true
}

// sessionSackPass is the multiplayer ground-sack pass: above sackLimit the
// second game's removes the unmarked sacks, the oldest first (R2-ENGINE-5773),
// and looks at no item: a rune in one is gone until its count sends it home
// (R2-ENGINE-6438). Below it, by the game's chance, it adds one sack: a
// SuperScroll under sessionSackScroll, else a random one.
func (w *World) sessionSackPass() {
	if !w.build.SessionMap || w.game.sessionSacks.chance == 0 {
		return
	}
	if limit := w.sackLimit(); w.game.sessionSacks.culls && len(w.sacks) > limit {
		oldest := slices.Clone(w.sacks)
		slices.SortStableFunc(oldest, func(a, b Sack) int { return cmp.Compare(a.laid, b.laid) })
		for _, s := range oldest {
			if len(w.sacks) <= limit {
				break
			}
			if s.kept {
				continue
			}
			if at := w.savedGroundIndex(s.X, s.Y); at >= 0 {
				w.discardSackAt(at)
			}
		}
	}
	if w.uniform(20) >= w.game.sessionSacks.chance || len(w.sacks) >= w.sackLimit() || w.bounds.Width < 20 || w.bounds.Height < 20 {
		return
	}
	if w.sessionSackScroll() {
		w.sessionScrollSack()
		return
	}
	w.randomSack()
}

// LaySessionSacks lays the random sacks a fresh session map starts with.
func (w *World) LaySessionSacks() {
	least := w.game.sessionSacks.startLeast
	if !w.build.SessionMap || least == 0 || w.bounds.Width < 20 || w.bounds.Height < 20 {
		return
	}
	for range max(least, w.sackLimit()/2) {
		w.randomSack()
	}
}

// randomSack lays one sack of 0..3 items of at most 500, or of 100..500 gold when
// none came. A cell that takes no sack loses it (R2-ENGINE-4446, ITEM-423).
func (w *World) randomSack() {
	count := int(w.uniform(3))
	var items []ItemInstance
	for k := 0; k < count && w.deathItems != nil; k++ {
		for _, it := range w.deathItems(DeathItemRoll{Min: w.game.sessionSacks.leastPrice, Max: 500, Sack: true}, func() int { return int(w.rng.raw()) }) {
			if !it.Empty() {
				items = append(items, it.Clone())
			}
		}
	}
	x, y := w.sessionSackCell()
	// Gold is laid only into a sack without items (R2-ENGINE-5809).
	var gold uint32
	if len(items) == 0 {
		gold = uint32(w.uniform(400) + 100)
	}
	if w.sessionSackPlace(x, y) {
		w.pourSack(x, y, gold, items)
	}
}

// Sacks returns the world's ground sacks, in the world's own ascending
// order, as a fresh copy with each item list copied too: mutating the
// result, or any item list in it, cannot reach the world it came from.
func (w *World) Sacks() []Sack {
	out := make([]Sack, len(w.sacks))
	for i, s := range w.sacks {
		out[i] = publicSack(s)
	}
	return out
}

// ReplaceGroundSacks installs an authoritative saved ground population. Empty
// input clears fresh-map loot. Validation, same-cell merging and deep copying
// finish before the world changes, so a rejected import cannot partly replace it.
func (w *World) ReplaceGroundSacks(sacks []Sack) error {
	if w == nil {
		return fmt.Errorf("replace ground sacks: no world")
	}
	if w.savedObjects != nil {
		return fmt.Errorf("replace ground sacks cannot replace bound object ownership")
	}
	next, err := normaliseSacks(w.bounds, sacks)
	if err != nil {
		return err
	}
	w.sacks = next
	return nil
}
