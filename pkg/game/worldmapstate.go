package game

import (
	"cmp"
	"fmt"
	"image"

	rendertext "againrom/pkg/render/text"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// worldMapState is the one world-map builder's live state. A campaign fills
// its records and opens it in one of its description's modes; the rules it
// picks, travels and draws by are the description's (WorldMapDescription).
// Assets without a description follow the scroll rules with no preview.
type worldMapState struct {
	assets *worldMapAssets
	// mode is the description mode the map opened in.
	mode          int
	missions      []ui.WorldMapMission
	selected      int
	hovered       int
	scrollHovered bool
	noTownCard    bool
	// task is the map point of the scroll clicked last. It outlives the map,
	// and Flag1 stands there until the pointer moves (TOWN-528).
	task  *image.Point
	route []image.Point
	shown int
	// anchors are the extra origin anchors of a multi-origin travel, and
	// roads the extra routes from each anchor to the destination.
	anchors []image.Point
	roads   [][]image.Point
	// returnMission identifies a completed mission's pending homeward trip.
	// It is separate from selected: home is the party's town, not a mission
	// scroll.
	returnMission int
	// brief shows the record's text alone until a press.
	brief bool
	// scroll is a passage's briefing phase: the map shows the mission's point
	// with its flag and waits for a press on the mission's card.
	scroll bool
	// scrollLine is the first line shown of a text longer than the map.
	scrollLine int
	// briefed is one more than the record of a passage that began with its
	// briefing, up through the scroll phase and the road after it; 0 for none.
	briefed int
	// scrollMap starts travel after the briefing. Otherwise the mission opens.
	scrollMap bool
	// crossOnly is a travel with no road: the destination Cross plays at the
	// record's point, the party stays where it stands (passage.crossOnly).
	crossOnly bool
	// homeTown is the catalog entry of the party's town, whose point is
	// home: where a homeward trip ends and the map's at-home rules hold. The
	// zero entry is the starting town's.
	homeTown town.Entry
	// current is the party's own current-position field (`TOWN-120`/
	// `TOWN-121`, High), copied in from the campaign on entry and written
	// back only at arrival.
	current image.Point
	// frame is the party flag's animation counter and marks the record
	// markers', each advanced once per paint — once per WorldMapTick call
	// (`TOWN-120`, R2-ENGINE-430).
	frame int
	marks int
	// cross advances on drawn paints; the description chooses whether it
	// starts at enter or at each route (`TOWN-530`).
	// The animation has passed its end once the counter reaches the sheet's
	// frame count plus the description's hold, and arrival waits for that as
	// well as for the reveal (`TOWN-121`, R2-ENGINE-432).
	cross int
	// slot is the route sound last started, voices the two route and the two
	// card sounds, play the host's request path (nil plays nothing).
	slot   int
	voices [4]town.Voice
	play   func(key string) town.Voice
}

// home is the party's town's point on the map.
func (s *worldMapState) home() image.Point {
	if s == nil {
		return worldMapNoPoint
	}
	return worldMapHome(s.homeTown, s.assets)
}

// desc is the description the state follows, or nil.
func (s *worldMapState) desc() *WorldMapDescription {
	if s == nil || s.assets == nil {
		return nil
	}
	return s.assets.desc
}

// modeSpec is the description mode the map opened in.
func (s *worldMapState) modeSpec() WorldMapMode {
	if d := s.desc(); d != nil {
		if s.mode >= 0 && s.mode < len(d.Modes) {
			return d.Modes[s.mode]
		}
	}
	return WorldMapMode{}
}

func (s *worldMapState) pickNearest() bool {
	d := s.desc()
	return d != nil && d.Pick == "nearest"
}

func (s *worldMapState) graph() *worldMapNodeGraph { return s.assets.mode(s.mode).graph }

// travelling reports whether a travel runs: a chosen record or the homeward
// trip with its route held. A map not open yet runs none.
func (s *worldMapState) travelling() bool {
	return s != nil && (s.selected >= 0 || s.returnMission != 0) && (len(s.route) > 0 || s.crossOnly)
}

// routePoints is the length of the travel's longest road.
func (s *worldMapState) routePoints() int {
	n := len(s.route)
	for _, road := range s.roads {
		n = max(n, len(road))
	}
	return n
}

func (s *worldMapState) routeEnd() int {
	if d := s.desc(); d != nil && d.RoutePastEnd {
		return s.routePoints() + 1
	}
	return s.routePoints()
}

func (s *worldMapState) crossPassedEnd() bool {
	if s.assets == nil || len(s.assets.cross) == 0 {
		return true
	}
	hold := 0
	if d := s.desc(); d != nil {
		hold = d.CrossHold
	}
	return s.cross >= len(s.assets.cross)+hold
}

// finishCross assigns the Cross counter the sheet's frame count plus one, as
// the original's progress helper does to its Cross counter whatever the counter
// held (`TOWN-486`, R2-ENGINE-432). The frame drawn until the next tick follows
// that counter.
func (s *worldMapState) finishCross() {
	if s.assets != nil {
		s.cross = len(s.assets.cross) + 1
	}
}

// skipTravel is the skip a click that misses every scroll, a press during a
// travel or a key makes (`TOWN-121`, R2-ENGINE-432): it sets the reveal to the
// route's own end and the Cross counter past its end, so that the next tick
// arrives. While the progress is still 0 it does nothing.
func (s *worldMapState) skipTravel() {
	if !s.travelling() {
		return
	}
	if d := s.desc(); s.shown > 0 || s.crossOnly || d != nil && d.RevealLead > 0 {
		s.shown = s.routeEnd()
		s.finishCross()
	}
}

func (s *worldMapState) hideScrolls() bool {
	if d := s.desc(); d != nil && d.Cards == nil {
		return true
	}
	return s.returnMission != 0 || s.current != s.home()
}

// passageTo is the mission the open map leads into: a passage's text, or
// the record a travel runs to; zero for none.
func (s *worldMapState) passageTo() int {
	switch {
	case s.brief && len(s.missions) > 0:
		return s.missions[0].Number
	case s.scroll && s.briefed > 0 && s.briefed <= len(s.missions):
		return s.missions[s.briefed-1].Number
	case s.returnMission == 0 && s.travelling() && s.selected < len(s.missions) && s.missions[s.selected].Kind != placeTown:
		return s.missions[s.selected].Number
	}
	return 0
}

// travellingTo reports whether the party is on its way to mission i: the
// mission is selected and its route is held. Arrival, an immediate open and
// the town scroll clear both, so a held route is travel not yet arrived.
func (s *worldMapState) travellingTo(i int) bool {
	return s.selected == i && (len(s.route) > 0 || s.crossOnly)
}

// holdPassage readies the open map for passage p into record i: the Cross
// alone, or the points of its further origins. True reports that p's briefing
// scroll holds the passage until endWorldMapScroll.
func (s *worldMapState) holdPassage(b worldMapEntryBuilder, p passage, i int) bool {
	s.crossOnly = p.crossOnly
	if p.kind == passageMap && !p.crossOnly && len(p.origins) > 0 {
		for _, o := range p.origins[1:] {
			if m := b.placePoint(o); m.Enabled {
				s.anchors = append(s.anchors, m.Anchor)
			}
		}
	}
	if p.scroll {
		s.scroll, s.briefed, s.scrollMap, s.scrollLine = true, i+1, p.kind == passageMap, 0
		if i >= 0 && i < len(s.missions) && s.missions[i].Enabled {
			at := s.missions[i].Anchor
			s.task = &at
		}
	}
	return p.scroll
}

// startTravel (re)starts travel to record i from the party's own current
// position and reports whether the record can be travelled to.
func (s *worldMapState) startTravel(i int) bool {
	if s == nil || i < 0 || i >= len(s.missions) {
		return false
	}
	m := s.missions[i]
	s.selected = i
	s.route, s.shown = nil, 0
	s.roads = nil
	if !m.Enabled {
		return false
	}
	if !s.crossOnly {
		s.route = worldMapRoute(s.graph(), s.current, m.Anchor, worldMapFallbackStep)
		for _, at := range s.anchors {
			s.roads = append(s.roads, worldMapRoute(s.graph(), at, m.Anchor, worldMapFallbackStep))
		}
	}
	return true
}

// aim is the nearest pick (R2-ENGINE-431): while no travel runs, the pointer
// targets the enabled record nearest to it by squared distance, a tie keeping
// the earlier record, with no distance limit. A target at a new point
// recomputes the route from the party's point. A pointer outside the map
// keeps the target.
func (s *worldMapState) aim(p image.Point) {
	if s == nil || s.travelling() || !p.In(image.Rect(0, 0, 640, 480)) {
		return
	}
	best, dist := -1, 0
	for i, m := range s.missions {
		if !m.Enabled {
			continue
		}
		dx, dy := m.Anchor.X-p.X, m.Anchor.Y-p.Y
		if d := dx*dx + dy*dy; best < 0 || d < dist {
			best, dist = i, d
		}
	}
	if best < 0 {
		s.hovered, s.route, s.roads = -1, nil, nil
		return
	}
	if s.hovered >= 0 && s.hovered < len(s.missions) && s.missions[s.hovered].Anchor == s.missions[best].Anchor && s.route != nil {
		s.hovered = best
		return
	}
	s.hovered = best
	s.route = worldMapRoute(s.graph(), s.current, s.missions[best].Anchor, worldMapFallbackStep)
	s.roads = nil
}

// tick advances one paint: the party and marker counters, and while a travel
// runs the Cross counter by one and the route reveal by 8 coordinates,
// clamped to the longest road's length (`TOWN-120`, R2-ENGINE-432). It
// reports that the travel has ended: the reveal has reached the route's end
// and the Cross animation, where one is drawn, has passed its end.
func (s *worldMapState) tick() bool {
	s.frame++
	s.marks++
	if s.scroll {
		// The briefing holds travel and route reveal while flags keep ticking.
		return false
	}
	if !s.travelling() {
		s.openTravel()
		return false
	}
	if s.crossDrawn() {
		s.cross++
	}
	s.routeSound()
	s.shown = min(s.shown+worldMapRouteReveal, s.routeEnd())
	lead := 0
	if d := s.desc(); d != nil {
		lead = d.RevealLead
	}
	return s.shown+lead >= s.routeEnd() && (s.crossPassedEnd() || !s.crossDrawn())
}

// routeSound alternates the description's two route sounds while the reveal
// is short of the route's end less RouteShort: when the current slot's sound
// has no channel the slot toggles and the other sound starts (R2-ENGINE-463).
func (s *worldMapState) routeSound() {
	d := s.desc()
	if d == nil || d.Sounds == nil || s.play == nil || s.shown >= s.routePoints()-d.Sounds.RouteShort {
		return
	}
	if v := s.voices[s.slot]; v != nil && v.Playing() {
		return
	}
	s.slot = 1 - s.slot
	s.voices[s.slot] = s.play(d.Sounds.Route[s.slot])
}

// noCard is openCard's answer with every scroll card closed.
const noCard = -2

// openCard is the card under the pointer: a mission's index or -1, the town.
func (s *worldMapState) openCard() int {
	if s.scrollHovered {
		return s.hovered
	}
	return noCard
}

// cardSounds sounds the card the pointer opened and the card it left since
// was, each unless it plays; a chosen card ends both (TOWN-815).
func (s *worldMapState) cardSounds(was int) {
	d, now := s.desc(), s.openCard()
	if d == nil || d.Sounds == nil || len(d.Sounds.Cards) != 2 || s.play == nil || now == was || s.travelling() {
		return
	}
	for i, due := range [2]bool{now != noCard, was != noCard} {
		if v := s.voices[2+i]; due && (v == nil || !v.Playing()) {
			s.voices[2+i] = s.play(d.Sounds.Cards[i])
		}
	}
}

// stopSounds silences every sound through stop and forgets it.
func (s *worldMapState) stopSounds(stop func(town.Voice)) {
	for i, v := range s.voices {
		if v != nil && stop != nil {
			stop(v)
		}
		s.voices[i] = nil
	}
}

func (s *worldMapState) crossDrawn() bool {
	if !s.travelling() {
		return false
	}
	destination := s.home()
	if s.returnMission == 0 && s.selected < len(s.missions) {
		destination = s.missions[s.selected].Anchor
	}
	return s.crossOnly || destination != s.current || s.current != s.home()
}

// openTravel starts the travel to the first record when the mode says so
// and none runs: the map opens travelling, and a paint with no travel starts
// it again (R2-ENGINE-272, R2-ENGINE-432).
func (s *worldMapState) openTravel() {
	if s.modeSpec().Travel == "first" && len(s.missions) > 0 && !s.brief {
		s.startTravel(0)
	}
}

// cloneWorldMapRoads copies each extra route so the view keeps its own slice.
func cloneWorldMapRoads(roads [][]image.Point) [][]image.Point {
	if len(roads) == 0 {
		return nil
	}
	out := make([][]image.Point, len(roads))
	for i, r := range roads {
		out[i] = append([]image.Point(nil), r...)
	}
	return out
}

// worldMapViewInput is what a campaign lends the view: the fonts and words
// its scroll cards draw with, the text block's name font and the task flag's
// counter.
type worldMapViewInput struct {
	towns              *townBook
	font, detail, name *rendertext.Font
	words              ui.Words
	task               int
	preview            bool
	text               func(kind string, id int) (name, body string)
}

// view is the state's presentation snapshot by its description.
func (s *worldMapState) view(in worldMapViewInput) ui.WorldMapView {
	a, d, mode := s.assets, s.desc(), s.modeSpec()
	art := a.mode(s.mode)
	v := ui.WorldMapView{
		Background: worldMapOptionalImage(art.background), Ball: worldMapOptionalImage(a.ball),
		Available: worldMapOptionalImage(a.availableFrame(in.task)),
		Cross:     worldMapOptionalImage(a.crossFrame(s.cross)),
		Scroll: [3]image.Image{
			worldMapOptionalImage(a.scroll[0]), worldMapOptionalImage(a.scroll[1]), worldMapOptionalImage(a.scroll[2]),
		},
		Pressed: [3]image.Image{
			worldMapOptionalImage(a.pressed[0]), worldMapOptionalImage(a.pressed[1]), worldMapOptionalImage(a.pressed[2]),
		},
		Font: in.font, DetailFont: in.detail, ScrollHovered: s.openCard() != noCard, CardLine: s.scrollLine, Words: in.words,
		Missions: append([]ui.WorldMapMission(nil), s.missions...), CardBase: ui.WorldMapCardPageBase(s.selected),
		Sites:     missionSites(s.missions),
		CrossOnly: s.crossOnly,
		Hovered:   s.hovered, Selected: s.selected, Route: append([]image.Point(nil), s.route...),
		RouteShown: min(s.shown, s.routePoints()), Roads: cloneWorldMapRoads(s.roads), Position: s.current, AtHome: s.current == s.home(),
		HideScrolls: s.hideScrolls(),
		HideParty:   s.scroll || s.brief || s.crossOnly || in.preview && len(s.route) == 0,
		Returning:   s.returnMission != 0, Destination: s.home(),
		Task:    s.task,
		Problem: a.problem,
	}
	if d != nil {
		v.Cursor = d.Cursor
	}
	if !v.HideParty {
		v.Flag = worldMapOptionalImage(a.flagFrame(s.mode, s.frame))
	}
	v.NoTownCard = s.noTownCard || s.briefed > 0
	if i := s.briefed - 1; s.brief && len(v.Missions) > 0 {
		v.Brief, v.HideScrolls, v.ScrollHovered, v.Hovered, v.CardBase = true, false, true, 0, 0
		v.Missions[0].Problem = ""
	} else if i >= 0 && i < len(v.Missions) {
		v.HideScrolls, v.AtHome, v.CardBase = false, true, ui.WorldMapCardPageBase(i)
		v.Missions[i].Problem = ""
		if s.scroll {
			v.Selected, v.BriefingCard = -1, s.briefed
		}
	}
	if d == nil {
		return v
	}
	v.FlagAt, v.CrossAt, v.AvailableAt = mode.Party.place(), d.Cross.place(), d.Task.place()
	v.PointerPicks, v.AnyKeySkips = d.Pick == "nearest", d.AnyKeySkips && !s.scroll
	// Rule markers stand over the route dots (R2-ENGINE-429); registry
	// pictures are whole-map overlays beneath them.
	v.MarkersOverRoute = len(d.Markers) > 0
	if d.Preview && !s.travelling() {
		v.RouteShown = len(v.Route)
	}
	if mode.Markers && !s.travelling() {
		for i := range v.Missions {
			v.Missions[i].Marker, v.Missions[i].MarkerAt = s.marker(i, in.towns)
		}
	}
	if d.Text != nil && mode.Text && in.text != nil && s.hovered >= 0 && s.hovered < len(s.missions) {
		m := s.missions[s.hovered]
		if name, body := in.text(worldMapKind(m), m.Number); name != "" {
			t := d.Text
			v.Text = &ui.WorldMapTextBlock{Name: name, Body: body,
				NameAt: image.Pt(t.NameAt[0], t.NameAt[1]), LinesAt: image.Pt(t.LinesAt[0], t.LinesAt[1]),
				LineStep: t.LineStep, Width: t.Width, NameFont: in.name, LineFont: in.detail,
				NameInk: t.NameInk.rgba(), LineRamp: rendertext.RampOf(t.LineRamp[0].rgba(), t.LineRamp[1].rgba())}
		}
	}
	return v
}

// marker is record i's marker by the description's rules (R2-ENGINE-430):
// the target's rule at the target, the other rule at every other record not
// at the party's point. A disabled record draws no marker.
func (s *worldMapState) marker(i int, towns *townBook) (image.Image, ui.WorldMapPlace) {
	d := s.desc()
	m := s.missions[i]
	if !m.Enabled {
		return nil, ui.WorldMapPlace{}
	}
	for k, r := range d.Markers {
		target := s.hovered >= 0 && s.hovered < len(s.missions) && s.missions[s.hovered].Anchor == m.Anchor
		switch {
		case r.Who == "target" && target, r.Who == "other" && !target && m.Anchor != s.current:
			if m.Kind == placeTown && towns != nil {
				e, _ := towns.catalog.Town(m.Number)
				if pic := towns.pictures[e.Picture]; pic != nil {
					if m.Anchor == s.current {
						return nil, ui.WorldMapPlace{}
					}
					return pic, ui.WorldMapPlace{}
				}
			}
			place := WorldMapPlace{At: &r.At}
			return worldMapOptionalImage(worldMapPickFrame(s.assets.rules[k], worldMapWrap(s.marks, s.assets.markCycle))), place.place()
		}
	}
	return nil, ui.WorldMapPlace{}
}

// worldMapKind is the text kind of a record: its campaign kind number.
func worldMapKind(m ui.WorldMapMission) string { return fmt.Sprint(m.Kind) }

// worldMapRecordText is a record's name and description from the
// description's text source, by the key formats of its kind; a key that
// finds nothing gives empty text (R2-ENGINE-434). A mission a mod's row names
// takes the row's words and pages first, as on the first game's map.
func (a *worldMapAssets) worldMapRecordText(in *InstallResources, kind string, id int) (string, string) {
	if a == nil || a.desc == nil || a.desc.Text == nil {
		return "", ""
	}
	t := a.desc.Text
	if !a.recordTextTried {
		a.recordTextTried = true
		if in != nil && in.Archives != nil && in.Archives.Containers != nil {
			counted := countedSource{src: in.Archives.Containers, reads: a.reads}
			if records := installText(counted, worldMapRecordSource.named(t.Source), in.textCode()); records.present() {
				a.recordText = string(records.bytes())
			}
		}
	}
	find := func(formats map[string]string) string {
		format, ok := formats[kind]
		if !ok {
			return ""
		}
		return installText(nil, heldSectionSource.holding([]byte(a.recordText)), TextCode{}).sectionCut(fmt.Sprintf(format, id), t.Trim)
	}
	if in != nil && kind == fmt.Sprint(placeTown) {
		if e, ok := in.Campaign.Value().Towns.entries().Town(id); ok {
			name, brief := e.Name, e.Brief
			if name == "" {
				name = find(t.Name)
			}
			if brief == "" {
				brief = find(t.Description)
			} else {
				brief = EncodeModLines(brief, in.textSelector())
			}
			return name, brief
		}
	}
	b := worldMapEntryBuilder{assets: a, in: in}
	if kind != fmt.Sprint(placeMission) || b.missionRow(id) == nil || in.Archives == nil || in.Archives.Containers == nil {
		return find(t.Name), find(t.Description)
	}
	pages := a.missionText(in.Archives.Containers, id, b.missionRow(id))
	name, body := pages.title, pages.brief
	if !pages.titled {
		name = cmp.Or(b.section(find(t.Name), t.Name[kind], id), name)
	}
	if !pages.briefed {
		body = b.section(find(t.Description), t.Description[kind], id)
	}
	return b.rowWords(id, name, body)
}

// section is found, the text the lookup of format's key gives mission id. The
// lookup takes the first key that begins with the asked one (R2-ENGINE-462):
// a mission a mod adds, which the catalog does not hold, must not take the
// text of a longer number.
func (b worldMapEntryBuilder) section(found, format string, id int) string {
	if _, listed := b.assets.desc.point(placeMission, id); listed {
		return found
	}
	if longerNumberSection(b.assets.recordText, fmt.Sprintf(format, id)) {
		return ""
	}
	return found
}
