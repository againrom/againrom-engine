package ui

// shopArrowHold is the shop's scroll arrow a held button began on.
type shopArrowHold struct {
	c      ShopControl
	repeat chargenRepeat
}

// isArrow reports a scroll arrow of the shelf or of the strip.
func (c ShopControl) isArrow() bool {
	switch c.Kind {
	case ShopControlArrowUp, ShopControlArrowDown, ShopControlPackLeft, ShopControlPackRight:
		return true
	}
	return false
}

// pressShopArrow scrolls on the press of arrow c and starts its repeat. The
// second press of a double click does nothing (SHOP-356, R2-ENGINE-6081).
func (a *App) pressShopArrow(c ShopControl, in appInput) {
	if !in.buttonPress() {
		return
	}
	a.shopArrow = shopArrowHold{c: c}
	a.shopArrow.repeat.tick(in)
	a.scrollShopArrow(c)
}

// holdShopArrow scrolls again while the button stays down on the arrow.
func (a *App) holdShopArrow(v ShopScreenView, in appInput) {
	h := &a.shopArrow
	if h.c.Kind == ShopControlNone {
		return
	}
	if !in.Viewer.PrimaryDown {
		*h = shopArrowHold{}
		return
	}
	if !h.repeat.tick(in) {
		return
	}
	if p, ok := a.windowToNativeFrame(in.CursorX, in.CursorY); ok {
		if c, hit := shopScreenControlAt(v, p); hit && c == h.c {
			a.scrollShopArrow(c)
		}
	}
}

// scrollShopArrow is one step of arrow c with its one sound.
func (a *App) scrollShopArrow(c ShopControl) {
	if presser, ok := a.flow.town.(ShopPresser); ok {
		presser.ShopPress(c)
	}
	a.clickShop(c)
	a.syncViewerLayout()
}
