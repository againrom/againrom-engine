package sim

import "slices"

// PackLayout is the pack a Shop page leaves its customer: where each element
// it shows stands and the insert index the page's acts left.
type PackLayout struct {
	// Elements is the form (UnitForm) of one unit of each element in the
	// page's order. What the customer offers on the table is not shown.
	Elements []ItemInstance
	// Index counts the page's own elements.
	Index PackIndex
}

// NewPackLayout is the layout of a page's pack, its elements shown and index.
func NewPackLayout(elements []ItemInstance, index PackIndex) *PackLayout {
	l := &PackLayout{Index: index}
	for _, e := range elements {
		l.Elements = append(l.Elements, ItemInstance{Code: e.Code, Own: e.Own, Kind: e.Kind, Price: e.Price, Effects: e.Effects})
	}
	return l
}

// places matches the page's elements to pack's: from is the element of pack
// each matched one is, at the ascending places they stand in together. An
// element is known by the form both keep, else without its price, else by its
// code. One the page does not show keeps its place.
func (l PackLayout) places(pack []ItemStack) (from, at []int) {
	used := make([]bool, len(pack))
	source := make([]int, len(l.Elements))
	for i := range source {
		source[i] = -1
	}
	for _, same := range []func(a, b ItemInstance) bool{
		func(a, b ItemInstance) bool { return SameUnit(a, b, UnitForm) },
		func(a, b ItemInstance) bool {
			return a.Code == b.Code && a.Own == b.Own && itemEffectsEqual(a.Effects, b.Effects)
		},
		func(a, b ItemInstance) bool { return a.Code == b.Code },
	} {
		for i, e := range l.Elements {
			for k := 0; source[i] < 0 && k < len(pack); k++ {
				if !used[k] && same(e, pack[k].Instance()) {
					used[k], source[i] = true, k
				}
			}
		}
	}
	for _, k := range source {
		if k >= 0 {
			from, at = append(from, k), append(at, k)
		}
	}
	slices.Sort(at)
	return from, at
}

// afterShown is the place behind the last shown element.
func afterShown(at []int) int {
	if len(at) == 0 {
		return 0
	}
	return at[len(at)-1] + 1
}

// PageIndex is index, a place of pack, as a place of the page's own pack.
func (l PackLayout) PageIndex(pack []ItemStack, index PackIndex) PackIndex {
	_, at := l.places(pack)
	return pageIndex(at, index)
}

func pageIndex(at []int, index PackIndex) PackIndex {
	if index == 0 {
		return 0
	}
	k := int(index - 1)
	for m := range at {
		if at[m] >= k {
			return PackIndex(m + 1)
		}
	}
	return PackIndex(len(at) + k - afterShown(at) + 1)
}

// Arrange is pack in the page's order, its insert index, now before, after the
// page's acts, and whether either differs.
func (l PackLayout) Arrange(pack []ItemStack, now PackIndex) (out []ItemStack, index PackIndex, moved bool) {
	from, at := l.places(pack)
	out, index = slices.Clone(pack), now
	for m, k := range from {
		out[at[m]] = pack[k]
		moved = moved || at[m] != k
	}
	if l.Index != pageIndex(at, now) {
		moved = true
		switch k := int(l.Index) - 1; {
		case k < 0:
			index = 0
		case k < len(at):
			index = PackIndex(at[k] + 1)
		default:
			index = PackIndex(afterShown(at) + k - len(at) + 1)
		}
	}
	return out, index, moved
}

// layPack puts hero's pack in the order of a settled deal's page and stores
// the insert index its acts left (SHOP-228, UNIT-346, R2-ENGINE-404). It is
// the one place a page's order reaches the world; it refuses nothing.
func (w *World) layPack(hero EntityID, l *PackLayout) bool {
	i := indexOfEntity(w.entities, hero)
	if l == nil || i < 0 || !w.hasActorContainer(i) {
		return true
	}
	pack, index, moved := l.Arrange(w.carried[i], w.packIndex(i))
	if !moved {
		return true
	}
	w.carried = slices.Clone(w.carried)
	w.carried[i] = pack
	if index != w.packIndex(i) {
		w.storeInsertIndex(i, index.Field(NewPackIndex))
	}
	w.syncSavedPack(i)
	return true
}
