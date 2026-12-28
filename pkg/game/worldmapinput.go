package game

import (
	"image"

	"againrom/pkg/ui"
)

// worldMapCampaign is a campaign's side of the one world-map builder: its
// open map, its view, and what choosing a record, leaving the map and
// arriving do to the campaign. The input rules below are the builder's and
// follow the map description's pick rule.
type worldMapCampaign interface {
	atMap() bool
	tick() ui.TownAction
	worldMapNow() *worldMapState
	WorldMapView() ui.WorldMapView
	chooseWorldRecord(i int)
	leaveWorldMap()
	arriveWorldMap() ui.TownAction
}

// worldMapHover is the pointer. The nearest pick targets the record nearest
// it (R2-ENGINE-431). The scroll pick hovers a card only; a record's region
// gives the site's hint (`TOWN-040`). It tests a pointer that moved only
// (`TOWN-528`).
func worldMapHover(c worldMapCampaign, p image.Point, moved bool) {
	s := c.worldMapNow()
	if s == nil || s.brief {
		return
	}
	if s.pickNearest() {
		s.aim(p)
		return
	}
	if moved {
		s.hover(c.WorldMapView, p)
	}
}

// hover is the scroll pick's pointer over the page view draws: it opens the
// card under p, whose long text starts at its first line.
func (s *worldMapState) hover(view func() ui.WorldMapView, p image.Point) {
	if s.selected < 0 && !s.scroll {
		s.task = nil
	}
	v := view()
	was := s.openCard()
	defer func() {
		s.cardSounds(was)
		if s.openCard() != was {
			s.scrollLine = 0
		}
	}()
	s.scrollHovered = false
	if i, ok := ui.WorldMapCardAt(v, p); ok {
		s.scrollHovered = true
		s.hovered = i
		return
	}
	s.hovered = -1
}

// worldMapMove is Up and Down. Under the nearest pick a key skips a running
// travel (R2-ENGINE-428). Under the scroll pick it chooses the next enabled
// mission before the selected one for delta -1 (Up, the wheel away from the
// user) and after it for +1 (Down, the wheel toward the user). Reaching the
// mission the party is already travelling to chooses nothing, so its route and
// reveal keep running (DIV-1515). While an open card's text is longer than
// the map it moves that text instead; in a briefing it does nothing else.
func worldMapMove(c worldMapCampaign, delta int) {
	s := c.worldMapNow()
	if s == nil || len(s.missions) == 0 || delta == 0 {
		return
	}
	if s.moveCard(c.WorldMapView, delta) || s.scroll || s.brief {
		return
	}
	if s.pickNearest() {
		s.skipTravel()
		return
	}
	if s.hideScrolls() {
		return
	}
	i := s.selected
	if i < 0 && delta < 0 {
		// A backward move from the before-first sentinel begins after the last
		// item, just as a forward move begins before the first.
		i = 0
	}
	for attempts := 0; attempts < len(s.missions); attempts++ {
		i = (i + delta + len(s.missions)) % len(s.missions)
		if s.missions[i].Enabled {
			if !s.travellingTo(i) {
				c.chooseWorldRecord(i)
			}
			return
		}
	}
}

func (s *worldMapState) moveCard(view func() ui.WorldMapView, delta int) bool {
	if !s.brief && s.openCard() == noCard {
		return false
	}
	line, long := ui.WorldMapCardScroll(view(), delta)
	if long {
		s.scrollLine = line
	}
	return long
}

// worldMapChoose is Enter. The original's key-down and character slots call
// the progress helper a missed scroll click calls, without reading the key
// value or the selection (`TOWN-485`, `TOWN-486`, High; `TOWN-487` binds
// Return through the campaign; R2-ENGINE-428). Enter skips travel, accepts
// the briefing scroll or opens the mission from its text page.
func worldMapChoose(c worldMapCampaign) ui.TownAction {
	if s := c.worldMapNow(); s != nil && s.scroll {
		return endWorldMapScroll(c)
	} else if s != nil && s.brief {
		return c.arriveWorldMap()
	} else if s != nil {
		s.skipTravel()
	}
	return ui.TownAction{}
}

// endScroll closes the briefing scroll phase and answers the record it held
// and whether a map passage travels there; ok is false when nothing opens.
func (s *worldMapState) endScroll() (i int, travel, ok bool) {
	if s == nil || !s.scroll {
		return -1, false, false
	}
	i, travel = s.briefed-1, s.scrollMap
	s.scroll, s.scrollMap = false, false
	ok = i >= 0 && i < len(s.missions) && (!travel || s.missions[i].Enabled)
	return i, travel, ok
}

// endWorldMapScroll closes the scroll: a map passage starts its travel as
// beginWorldMapTravel does, else the mission opens at once through arrival.
func endWorldMapScroll(c worldMapCampaign) ui.TownAction {
	s := c.worldMapNow()
	i, travel, ok := s.endScroll()
	switch {
	case !ok:
		return ui.TownAction{}
	case travel:
		c.chooseWorldRecord(i)
		return ui.TownAction{}
	}
	s.selected = i
	return c.arriveWorldMap()
}

func briefingCardAt(v ui.WorldMapView, p image.Point) bool {
	i, ok := ui.WorldMapCardAt(v, p)
	return ok && i >= 0 && i+1 == v.BriefingCard
}

// worldMapClick is a press. During a travel a press anywhere, on a scroll too,
// finishes the travel and chooses nothing (`TOWN-121`, `MOVE-318`,
// R2-ENGINE-432).
//
// Else under the nearest pick it starts the travel to the target
// (R2-ENGINE-431), and under the scroll pick it chooses through the scrolls
// only (`TOWN-118`, High): a mission's scroll starts the travel to it, the
// town scroll leaves the map. Arrival opens the record by itself, with no
// second click.
func worldMapClick(c worldMapCampaign, p image.Point) ui.TownAction {
	s := c.worldMapNow()
	if s == nil {
		return ui.TownAction{}
	}
	if s.scroll {
		if briefingCardAt(c.WorldMapView(), p) {
			return endWorldMapScroll(c)
		}
		return ui.TownAction{}
	}
	if s.brief {
		// A passage's text: any press continues.
		return c.arriveWorldMap()
	}
	if s.travelling() {
		s.skipTravel()
		return ui.TownAction{}
	}
	if s.pickNearest() {
		s.aim(p)
		if s.hovered >= 0 {
			c.chooseWorldRecord(s.hovered)
		}
		return ui.TownAction{}
	}
	v := c.WorldMapView()
	if i, ok := ui.WorldMapCardAt(v, p); ok {
		if i < 0 {
			c.leaveWorldMap()
			return ui.TownAction{}
		}
		if s.missions[i].Enabled {
			at := s.missions[i].Anchor
			s.task = &at
		}
		c.chooseWorldRecord(i)
	}
	return ui.TownAction{}
}

// worldMapTick is one paint (`TOWN-120`, R2-ENGINE-432). It arrives, with no
// second click, the moment the reveal has reached the route's own end and the
// Cross animation has passed its end — from the tick that finishes the later
// of the two or from a skip (`TOWN-121`). The call rate is authored.
func worldMapTick(c worldMapCampaign) ui.TownAction {
	s := c.worldMapNow()
	if s == nil || !s.tick() {
		return ui.TownAction{}
	}
	return c.arriveWorldMap()
}
