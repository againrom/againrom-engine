package ui

// armedCast is the one home of the armed Cast state: a book spell armed by
// spellArmed and a scroll armed by itemCast. Both may stand at once, as a
// quick-slot arm leaves them. These methods are the only writers of the two
// fields outside tests.
type armedCast struct {
	spellArmed bool
	itemCast   *itemCastSelection
}

// armSpellCast raises the spell's armed state.
func (a *armedCast) armSpellCast() { a.spellArmed = true }

// armScrollCast arms a scroll and drops the spell's armed state.
func (a *armedCast) armScrollCast(sel *itemCastSelection) {
	a.spellArmed = false
	a.itemCast = sel
}

// clearSpellCast drops the spell and leaves a scroll armed.
func (a *armedCast) clearSpellCast() { a.spellArmed = false }

// clearScrollCast drops the scroll and leaves a spell armed.
func (a *armedCast) clearScrollCast() { a.itemCast = nil }

// clearArmedCast drops the spell and the scroll together.
func (a *armedCast) clearArmedCast() {
	a.spellArmed = false
	a.itemCast = nil
}

// clearForBookPick keeps a scroll of the pack (AI-1918, R2-ENGINE-7947).
func (a *armedCast) clearForBookPick() {
	a.spellArmed = false
	if a.itemCast != nil && a.itemCast.fromBook {
		a.itemCast = nil
	}
}

func (a *armedCast) packScrollArmed() bool { return a.itemCast != nil && !a.itemCast.fromBook }

// scrollOutlasts: a scroll from the pack stays chosen through a change of the
// selection, as a digit or E makes one (MAGIC-886).
func (v *Viewer) scrollOutlasts() bool {
	return v.itemCast != nil && !v.itemCast.fromBook && !v.missionScreen.MultiUnitItemCast
}

// scrollDropped is the one scroll keep test. A scroll the book did not arm is
// dropped at a release, and when its owner leaves the selection (DIV-7563). A
// scroll the book armed is dropped when the book stops listing it, and at a
// release also when the book is closed.
func (v *Viewer) scrollDropped(release bool) bool {
	c := v.itemCast
	if c == nil {
		return false
	}
	if !c.fromBook {
		return release || v.scrollOutlasts() && !v.itemCasterSelected(presentSelected(v.sel, v.entities), c.owner)
	}
	return !v.itemCastListed() || release && (c.shortcut || !v.hudShown(hudPanelBook))
}
