package game

import (
	"cmp"
	"fmt"
	"image"
	"slices"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/random"
	"againrom/pkg/render/text"
	"againrom/pkg/sim"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// The second game's campaign is a world-map campaign: the map opens whenever
// the party stands at no location, after leaving a town or after a victory
// (R2-ENGINE-272, R2-ENGINE-422, R2-ENGINE-428), and leaves through the
// record the travel ends at.

// secondMapOpening is one opening of the map: the record the party left,
// whose point is the party's point on the map (R2-SESSION-177), and
// the route mode leaving town 1 selects (R2-ENGINE-272).
type secondMapOpening struct {
	from  partyPlace
	route bool
}

func (c *secondCampaign) openMap(from partyPlace) {
	c.mapOpen = &secondMapOpening{from: from, route: from == (partyPlace{kind: placeTown, id: 1})}
}

// enteredWithoutMap is the mission a victory enters without the map: the
// first available record when no town is available and the stage is below
// the credits (R2-ENGINE-422 step 5); zero when the map opens.
func (c *secondCampaign) enteredWithoutMap() int {
	if c.ended() || len(c.available) == 0 || c.available[0].kind != placeMission {
		return 0
	}
	for _, l := range c.available {
		if l.kind == placeTown {
			return 0
		}
	}
	return c.available[0].id
}

// creditsStage is the stage after the last main mission (R2-ENGINE-422 step 4).
const creditsStage = 120

// ended reports the credits stage.
func (c *secondCampaign) ended() bool { return c != nil && c.bank[768] >= creditsStage }

// missionBefore is where the campaign stands when mission n plays: n itself
// for one the catalogue holds; for an added one the catalogue's mission won
// before it, through the rows' after and the links, or the first stage an
// offer hands it out at. An added number says nothing of its place.
func (f *FrontEnd) missionBefore(n int) int {
	return f.CampaignSession.heroCampaign(f.Campaign.Value()).missionBefore(n, tableMissions(f.Table))
}

func (camp Campaign) missionBefore(n int, missions mod.MissionData) int {
	for range len(missions.Missions) + 1 {
		if secondCatalogAt(currentSecondLocation{placeMission, n}) >= 0 {
			return n
		}
		if m := newMissionIdentity(n, nil, missions).own; m != nil {
			n = missions.Chain(*m)[0].After
			continue
		}
		source := 0
		for from, next := range camp.Auto {
			if next == n && (source == 0 || from < source) {
				source = from
			}
		}
		if source == 0 {
			break
		}
		n = source
	}
	stage := 0
	if camp.Towns != nil {
		for _, r := range camp.Towns.catalog.Offers {
			for _, at := range append(slices.Clone(r.Stages), r.From, r.After) {
				if r.Kind == town.OfferMission && r.Topic == n && at > 0 && (stage == 0 || at < stage) {
					stage = at
				}
			}
		}
	}
	return cmp.Or(stage, n)
}

// secondCampaignAt is a new campaign that stands on mission n, for the check's
// report: at the stage of before (missionBefore), with the towns and the later
// missions the wins up to it open whatever the bank holds.
func secondCampaignAt(n, before int) *secondCampaign {
	c := newSecondCampaign()
	sim.SetScenario(&c.bank, 768, int32(before-before%mainMissionStride))
	c.current, c.available = secondMission(n), []partyPlace{secondMission(n)}
	for _, d := range secondDepartures {
		if d.from > before || d.from == n {
			continue
		}
		for _, e := range d.exits {
			if len(e.gates) == 0 && (e.target.kind == placeTown || e.target.id > before) {
				c.available = append(c.available, e.target)
			}
		}
	}
	return c
}

// bankCampaign is the town's bank campaign, nil for none.
func (t *Town) bankCampaign() *secondCampaign {
	if t == nil {
		return nil
	}
	return t.second
}

// placesLine is the check's report of a win of mission n that opens the world
// map or ends the campaign; empty without a bank campaign.
func (c *secondCampaign) placesLine(n int) string {
	switch {
	case c == nil:
		return ""
	case c.ended():
		return fmt.Sprintf("againrom: winning mission %d ends the campaign", n)
	}
	places := make([]string, len(c.available))
	for i, l := range c.available {
		places[i] = secondLocationName(l)
	}
	return fmt.Sprintf("againrom: winning mission %d opens the world map: %s", n, strings.Join(places, ", "))
}

// secondMapModes are the description modes the campaign opens its map in.
const (
	secondMapSelect = "select"
	secondMapRoute  = "route"
)

// enterLocation is EnterLocation and the 0x468 arm: a town becomes current on
// its square; a mission opens (R2-ENGINE-272).
func (t *townScreen) enterLocation(l partyPlace) ui.TownAction {
	c := t.state()
	if l.kind == placeTown {
		c.current, c.room, c.mapOpen = l, secondTownSquare, nil
		// Every location entry clears its slots; a mission's entry clears
		// them as it seats.
		enterLocation(&c.bank)
		if tables, ok := secondShopTables(t.in.Table); ok && t.draws != nil {
			c.refillShop(shopArrival{tables: tables, table: t.in.Table, multiplier: t.switches.townInstall(t.in).stockMultiplier, draw: newShopDraw(arrivedFromWorldMap, nil, func() *random.Stream { return t.draws.stream(random.ShopStock) })})
		}
		if err := t.sess.partyItems(t.in.Table).arriveTown(); err != nil {
			return ui.TownAction{Msg: err.Error()}
		}
		return ui.TownAction{}
	}
	// A bag the map still holds, as after a LOAD at the map, goes with the
	// hero (DIV-4191).
	t.sess.partyItems(t.in.Table).leaveLocation()
	return ui.TownAction{Open: t.openMission(l.id)}
}

type worldMapPage struct{ host *townScreen }

func (p *worldMapPage) policy() WorldMapPagePolicy {
	return WorldMapDescriptionFor(p.host.in.profile()).Page
}

func (p *worldMapPage) atMap() bool {
	if p == nil {
		return false
	}
	switch p.policy().Open {
	case "gates":
		return p.host.room == roomGates
	case "unlocated":
		c := p.host.state()
		return c != nil && c.current == (partyPlace{}) && p.host.talkPage().payload == nil
	}
	return false
}

func (p *worldMapPage) worldMapNow() *worldMapState {
	if p == nil {
		return nil
	}
	t := p.host
	if p.policy().Build == "entry" {
		return t.worldMap
	}
	if !p.atMap() || t.mapArt == nil {
		return nil
	}
	c := t.state()
	if c.mapOpen == nil {
		// A LOAD at the map keeps no opening: the map opens in select mode
		// with the party at the first available record.
		from := partyPlace{}
		if len(c.available) > 0 {
			from = c.available[0]
		}
		c.mapOpen = &secondMapOpening{from: from}
	}
	if t.worldMap != nil && t.worldMapOf == c && t.worldMapAt == c.mapOpen {
		return t.worldMap
	}
	if p.openWorldMap(p.opening(), p.records()) == nil {
		return nil
	}
	t.worldMapOf, t.worldMapAt = c, c.mapOpen
	return t.worldMap
}

func (p *worldMapPage) entry(l partyPlace) worldMapEntry {
	e := worldMapEntry{place: l, point: "catalog"}
	if l.kind == placeTown {
		e.town, _ = p.host.in.townEntry(l.id)
	}
	return e
}

func (p *worldMapPage) opening() worldMapEntry {
	if p.policy().Point == "from-record" {
		return p.entry(p.host.state().mapOpen.from)
	}
	return worldMapEntry{}
}

func (p *worldMapPage) records() []worldMapEntry {
	t := p.host
	var records []worldMapEntry
	for _, source := range p.policy().Records {
		switch source {
		case "available-missions":
			for _, id := range t.sess.Town.Available() {
				records = append(records, p.missionEntry(id))
			}
		case "travel-towns":
			for _, e := range t.sess.Town.travelTowns() {
				records = append(records, worldMapEntry{place: partyPlace{placeTown, e.ID}, label: e.Name, town: e, region: true, text: "town-label", admission: "town"})
			}
		case "destinations":
			for _, l := range t.state().available {
				records = append(records, p.entry(l))
			}
		}
	}
	return records
}

// missionEntry is campaign mission id's record entry: its registry point,
// its title and world-map text, and its payment.
func (p *worldMapPage) missionEntry(id int) worldMapEntry {
	return worldMapEntry{place: partyPlace{id: id}, point: "registry", region: true, text: "mission-files",
		payment: p.host.sess.Town.campaignPayment(id), admission: "mission"}
}

func (p *worldMapPage) openWorldMap(from worldMapEntry, records []worldMapEntry) *worldMapState {
	t, row := p.host, p.policy()
	var a *worldMapAssets
	if row.Build == "opening" {
		a = t.mapArt()
		if a == nil || a.desc == nil {
			return nil
		}
	} else {
		a = t.art.worldMap()
	}
	missions := tableMissions(t.in.Table).ForHero(t.sess.startingHero())
	builder := worldMapEntryBuilder{assets: a, in: t.in, party: t.partyTown(), rows: &missions}
	s := builder.open(from, records)
	name := row.Mode
	if row.RouteMode != "" && t.state().mapOpen.route {
		name = row.RouteMode
	}
	if a.desc != nil && name != "first" {
		for i, m := range a.desc.Modes {
			if m.Name == name {
				s.mode = i
			}
		}
	}
	if row.Point == "retained" {
		home := worldMapHome(t.partyTown(), a)
		if !t.worldPositionSet {
			t.worldPosition, t.worldPositionSet = t.restoredWorldPosition(a, home), true
		}
		s.current, s.homeTown = t.worldPosition, t.partyTown()
		if s.current != home && t.sess.Town.restoredCampaign() {
			s.returnMission = t.sess.Town.selectedMission()
			s.roads, s.anchors = nil, nil
			s.route = worldMapRoute(a.mode(s.mode).graph, s.current, home, worldMapFallbackStep)
		}
	}
	if row.History && t.worldSelectedOnce == nil {
		for _, mission := range worldMapMarkerMissions(t.sess.Town) {
			t.addWorldMarker(mission)
		}
	}
	if row.TravelOnOpen {
		s.openTravel()
	}
	s.play = func(key string) town.Voice {
		return t.scenePlay("map", town.SoundRequest{Source: "world-map", Key: key})
	}
	s.task = t.worldTask
	t.worldMap = s
	return s
}

// stopMapSounds silences the open map's route sounds; the map's own leave
// and a reset of the screen both pass here.
func (t *townScreen) stopMapSounds() {
	if t.worldMap != nil {
		t.worldMap.stopSounds(townSceneHost{t: t, room: "map"}.StopSound)
	}
}

// worldMapFontPicks maps a font word to its font source row; any other word
// is the install's font.
var worldMapFontPicks = map[string]fontPick{"document": documentFontPick, "install": installFontPick}

// worldMapFont is the font a description's font word names: font4 for
// "document", the install's main font for "install".
func (t *townScreen) worldMapFont(word string) *text.Font {
	return t.in.worldMapFont(word, t.art)
}

func (in *InstallResources) worldMapFont(word string, doc documentFonts) *text.Font {
	pick, ok := worldMapFontPicks[word]
	if !ok {
		pick = installFontPick
	}
	return in.pickFont(pick, doc)
}

// worldMapCardFont is the font a mission card of this game's world map draws
// its title in; nil where the map draws no mission card.
func (f *FrontEnd) worldMapCardFont() *text.Font {
	d := WorldMapDescriptionFor(f.profile())
	if d == nil || d.Pick != "scroll" {
		return nil
	}
	return f.worldMapFont(d.Page.Font, f)
}

func (p *worldMapPage) WorldMapView() ui.WorldMapView {
	s := p.worldMapNow()
	if s == nil {
		return ui.WorldMapView{Hovered: -1, Selected: -1, Problem: "world map is unavailable"}
	}
	t, row := p.host, p.policy()
	words, task := t.in.Words, 0
	if row.HomeTitle && s.homeTown.Name != "" {
		words.WorldHomeTitle = s.homeTown.Name
	}
	if row.Task {
		task = t.worldFlag1Frame
	}
	in := worldMapViewInput{font: t.worldMapFont(row.Font), detail: t.in.tipFont(), words: words, task: task}
	if d := s.desc(); d != nil && d.Text != nil {
		in.name = t.worldMapFont(d.Text.NameFont)
	}
	if row.RecordText {
		in.towns = t.townBook()
		in.text = func(kind string, id int) (string, string) { return s.assets.worldMapRecordText(t.in, kind, id) }
	}
	v := s.view(in)
	if !v.MarkersOverRoute {
		t.townPictures(&v)
	}
	if row.History && t.in.Archives != nil && t.in.Archives.Containers != nil {
		a := s.assets
		for i := range v.Missions {
			if v.Missions[i].Enabled && v.Missions[i].Kind != placeTown && v.Missions[i].Object >= 0 && t.worldSelectedOnce[v.Missions[i].Number] {
				obj := a.data.Objects[v.Missions[i].Object]
				path, saved := t.worldMarker(v.Missions[i].Number, obj.Picture)
				picture, at := t.worldMarkerPicture(a, v.Background, v.Missions[i].Number, path, saved)
				v.Missions[i].Marker = picture
				v.Missions[i].MarkerAt = ui.WorldMapPlace{TopLeft: true, Offset: at.Sub(v.Missions[i].Anchor)}
			}
		}
		if a.data != nil {
			v.Sites = a.data.sites(t.worldSelectedOnce, func(n int) bool { return t.missionPoints(a).movedBy(n) != (image.Point{}) })
			shown := make(map[int]bool, len(v.Missions))
			for _, m := range v.Missions {
				if m.Kind != placeTown {
					shown[m.Number] = true
				}
			}
			for _, mission := range sortedSelectedMissions(t.worldSelectedOnce) {
				_, row, _ := a.data.missionObject(mission, -1)
				if shown[mission] {
					continue
				}
				name := ""
				if row != nil {
					name = row.Picture
				}
				path, saved := t.worldMarker(mission, name)
				if picture, at := t.worldMarkerPicture(a, v.Background, mission, path, saved); picture != nil {
					v.Markers = append(v.Markers, ui.WorldMapMarker{At: at, Picture: picture})
				}
			}
			if t.sess != nil {
				for _, m := range t.sess.Town.repeatedMarkers() {
					if !t.worldSelectedOnce[m.value] {
						continue
					}
					path, saved := m.placed()
					if picture, at := t.worldMarkerPicture(a, v.Background, m.value, path, saved); picture != nil {
						v.Markers = append(v.Markers, ui.WorldMapMarker{At: at, Picture: picture})
					}
				}
			}
		}
	}
	return v
}

func (p *worldMapPage) chooseWorldRecord(i int) {
	s := p.worldMapNow()
	if s == nil || i < 0 || i >= len(s.missions) || !s.startTravel(i) {
		return
	}
	m := s.missions[i]
	if p.policy().History && m.Kind != placeTown {
		if p.host.sess != nil {
			p.host.sess.Town.selectMission(m.Number)
		}
		p.host.markWorldSelected(m.Number)
	}
}

func (p *worldMapPage) leaveWorldMap() {
	p.host.stopMapSounds()
	if p.policy().Leave == "square" {
		s := p.worldMapNow()
		s.route, s.shown, s.cross, s.selected, s.crossOnly = nil, 0, 0, -1, false
		s.roads, s.anchors = nil, nil
		p.host.atSquare()
	}
}

var worldMapLocationEntries = map[string]func(*townScreen, ui.WorldMapMission) ui.TownAction{
	"town-state":     (*townScreen).arriveInTown,
	"mission-action": func(t *townScreen, m ui.WorldMapMission) ui.TownAction { return t.worldMapMissionAction(m.Number) },
	"location": func(t *townScreen, m ui.WorldMapMission) ui.TownAction {
		return t.enterLocation(partyPlace{m.Kind, m.Number})
	},
}

func (p *worldMapPage) arriveWorldMap() ui.TownAction {
	s, t, row := p.worldMapNow(), p.host, p.policy().Arrival
	t.stopMapSounds()
	if s.brief {
		// A passage's text continues into its one record, the party where
		// it stands.
		s.brief = false
		return worldMapLocationEntries[row.Mission](t, s.missions[0])
	}
	i := s.selected
	s.route, s.shown, s.selected, s.crossOnly = nil, 0, -1, false
	s.roads, s.anchors = nil, nil
	if row.ClearCross {
		s.cross = 0
	}
	if row.ReturnHome && s.returnMission != 0 {
		s.returnMission = 0
		s.current = s.home()
		t.worldPosition, t.worldPositionSet = s.current, true
		if t.sess.Town.progress != nil {
			t.sess.Town.progress.firstMapPoint = true
		}
		t.atSquare()
		return ui.TownAction{}
	}
	if i < 0 || i >= len(s.missions) {
		return ui.TownAction{}
	}
	if row.Snap {
		if i >= len(t.state().available) {
			return ui.TownAction{}
		}
		s.current = s.missions[i].Anchor
		for k, m := range s.missions {
			if m.Enabled && m.Anchor == s.current {
				i = k
				break
			}
		}
	}
	m := s.missions[i]
	entry := row.Mission
	if m.Kind == placeTown {
		entry = row.Town
	} else if row.KeepPosition {
		s.current, t.worldPosition = m.Anchor, m.Anchor
	}
	if !m.Enabled {
		return ui.TownAction{Msg: m.Problem}
	}
	if row.Snap {
		l := t.state().available[i]
		m.Kind, m.Number = l.kind, l.id
	}
	return worldMapLocationEntries[entry](t, m)
}

func (p *worldMapPage) tick() ui.TownAction {
	if p == nil {
		return ui.TownAction{}
	}
	if p.policy().Task {
		if p.worldMapNow() == nil {
			return ui.TownAction{}
		}
		p.host.worldFlag1Frame++
	}
	return worldMapTick(p)
}

// townPictures gives each town record of v the description text and the
// picture its catalog entry holds, a mod's own town: the text in the
// install's alphabet and the picture as the record's marker.
func (t *townScreen) townPictures(v *ui.WorldMapView) {
	if t.sess == nil || t.sess.Town == nil || t.sess.Town.camp.Towns == nil {
		return
	}
	book := t.sess.Town.camp.Towns
	for i := range v.Missions {
		m := &v.Missions[i]
		if m.Kind != placeTown {
			continue
		}
		e, ok := book.catalog.Town(m.Number)
		if !ok {
			continue
		}
		if e.Brief != "" {
			m.Briefing = EncodeModLines(e.Brief, t.in.textSelector())
		}
		if pic := book.pictures[e.Picture]; pic != nil {
			m.Marker = pic
		}
	}
}
