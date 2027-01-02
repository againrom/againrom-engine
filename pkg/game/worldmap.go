package game

import (
	"fmt"
	"image"
	"slices"
	"sort"
	"strconv"

	"againrom/pkg/formats/reg"
	"againrom/pkg/intmath"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/random"
	"againrom/pkg/screenart"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

var globalMapRegistry = scenarioPrefix + "globalmap.reg"

const (
	// worldMapFallbackStep spaces the DIV-129 straight legs of a route whose
	// endpoint is off the graph: one pixel, as the graph route itself is the
	// concatenation of `PathMap.bmp` corridor pixels (`TOWN-119`, High), so
	// the road's dot stride draws the same dots on both.
	worldMapFallbackStep = 1
	// worldMapRouteReveal is how many route coordinates one paint reveals
	// (`TOWN-120`, High).
	worldMapRouteReveal = 8
)

type globalMapObject struct {
	Point   image.Point
	Region  image.Rectangle
	Picture string
	Valid   bool
	Problem string
}

type globalMapData struct {
	Objects  []globalMapObject
	Missions map[int]int
}

// ReadGlobalMap converts the registry's declared object collection and dynamic
// mission mapping. Invalid rows retain their declared indices.
func ReadGlobalMap(r *reg.Reg) (*globalMapData, error) {
	if r == nil || r.Root == nil {
		return nil, fmt.Errorf("global map registry is empty")
	}
	count, ok := r.GetInt("General", "ObjectCount")
	if !ok || count < 0 {
		return nil, fmt.Errorf("global map ObjectCount is absent or negative")
	}
	out := &globalMapData{Objects: make([]globalMapObject, int(count)), Missions: make(map[int]int)}
	for i := range out.Objects {
		section := "MapObject" + strconv.Itoa(i+1)
		point, pok := r.GetIntArray(section, "MapPoint")
		rect, rok := r.GetIntArray(section, "MapRect")
		obj := globalMapObject{}
		if !pok || len(point) != 2 || !rok || len(rect) != 4 {
			obj.Problem = section + ": missing MapPoint[2] or MapRect[4]"
			out.Objects[i] = obj
			continue
		}
		x, y, w, h := int64(rect[0]), int64(rect[1]), int64(rect[2]), int64(rect[3])
		maxInt := int64(^uint(0) >> 1)
		minInt := -maxInt - 1
		if w <= 0 || h <= 0 || x+w > maxInt || y+h > maxInt || x < minInt || y < minInt {
			obj.Problem = section + ": invalid or overflowing MapRect"
			out.Objects[i] = obj
			continue
		}
		obj.Point = image.Pt(int(point[0]), int(point[1]))
		obj.Region = image.Rect(int(x), int(y), int(x+w), int(y+h))
		obj.Picture, _ = r.GetString(section, "Picture")
		obj.Valid = true
		out.Objects[i] = obj
	}

	missionSection := r.Section("MissionObjects")
	if missionSection == nil {
		return out, nil
	}
	for _, n := range missionSection.Children {
		if n.Dir || n.Type != reg.TypeInt || len(n.Name) <= len("Mission") ||
			!namefold.ArchiveEqual(n.Name[:len("Mission")], "Mission") {
			continue
		}
		mission, err := strconv.Atoi(n.Name[len("Mission"):])
		if err != nil || mission <= 0 {
			continue
		}
		object := int(n.Int) - 1
		out.Missions[mission] = object
	}
	return out, nil
}

// object is the registry's map object n, counted from 1 as a map-point states
// it; ok is false for one the map cannot place.
func (d *globalMapData) object(n int) (o globalMapObject, ok bool) {
	if d == nil || n < 1 || n > len(d.Objects) {
		return o, false
	}
	return d.Objects[n-1], d.Objects[n-1].Valid
}

// sites are the registry's places. One with a picture answers once a mission
// chosen there has its marker (TOWN-040, TOWN-123). A mission a mod moved
// takes its marker along and leaves the place without its answer.
func (d *globalMapData) sites(chosen map[int]bool, moved func(mission int) bool) []ui.WorldMapSite {
	marked := map[int]bool{}
	for mission, on := range chosen {
		if object, _, state := d.missionObject(mission, -1); on && state == missionValid && !moved(mission) {
			marked[object] = true
		}
	}
	var out []ui.WorldMapSite
	for i, o := range d.Objects {
		if o.Valid {
			out = append(out, ui.WorldMapSite{Object: i, Region: o.Region, Answers: marked[i] || !markerPictureNamed(o.Picture)})
		}
	}
	return out
}

// missionSites are the places of the enabled missions, for a map without a
// registry history.
func missionSites(missions []ui.WorldMapMission) []ui.WorldMapSite {
	var out []ui.WorldMapSite
	for _, m := range missions {
		if m.Enabled && !m.Region.Empty() {
			out = append(out, ui.WorldMapSite{Object: m.Object, Region: m.Region, Answers: true})
		}
	}
	slices.SortStableFunc(out, func(a, b ui.WorldMapSite) int { return a.Object - b.Object })
	return out
}

type worldMapAssets struct {
	// desc is the map's description; nil only for assets a test builds.
	desc *WorldMapDescription
	data *globalMapData
	// modes holds each description mode's art, by mode index.
	modes []worldMapModeArt
	ball  *image.RGBA
	// available and cross hold every decoded frame of the task Flag1 and the
	// destination Cross, in stream order: each is drawn from a frame counter
	// (`TOWN-529`, `TOWN-530`), so the picker at paint time needs the whole
	// sheet. rules holds each marker rule's sheet, by rule index.
	available []*image.RGBA
	cross     []*image.RGBA
	rules     [][]*image.RGBA
	// markCycle and partyCycle are the frame counts the marker and party
	// counters wrap by; zero wraps by the drawn sheet's own count.
	markCycle, partyCycle int
	scroll                [3]*image.RGBA
	pressed               [3]*image.RGBA
	markers               map[string]*image.RGBA
	markerTried           map[string]bool
	// cutMarkers are the marker sheets without the map's ground, made at the
	// first draw of a moved one.
	cutMarkers map[string]*image.RGBA
	texts      map[int]worldMapText
	// recordText is the decoded text source of a description's text block.
	recordText      string
	recordTextTried bool
	problem         string
	reads           map[string]int
	// art reads the description's art and each record picture it binds.
	art      *screenart.Library
	manifest []screenart.Entry
}

// worldMapModeArt is one mode's art: its background, its route image and
// graph, and the party sheet.
type worldMapModeArt struct {
	background *image.RGBA
	path       *image.Paletted
	graph      *worldMapNodeGraph
	party      []*image.RGBA
}

// mode is mode i's art; an absent mode has none.
func (a *worldMapAssets) mode(i int) worldMapModeArt {
	if a == nil || i < 0 || i >= len(a.modes) {
		return worldMapModeArt{}
	}
	return a.modes[i]
}

// flagFrame and availableFrame pick frame n, wrapping around the sheet's own
// length (`TOWN-529`). crossFrame holds the sheet's last frame once n reaches
// it (`TOWN-530`): the Cross plays once and stays on its last frame, the one
// with the full cross (`TOWN-531`). Each returns nil for an undecoded or
// empty sheet, which worldMapOptionalImage reports as absent.
func (a *worldMapAssets) flagFrame(mode, n int) *image.RGBA {
	return worldMapPickFrame(a.mode(mode).party, worldMapWrap(n, a.partyCycle))
}
func (a *worldMapAssets) availableFrame(n int) *image.RGBA { return worldMapPickFrame(a.available, n) }
func (a *worldMapAssets) crossFrame(n int) *image.RGBA {
	if last := len(a.cross) - 1; n > last {
		n = last
	}
	return worldMapPickFrame(a.cross, n)
}

// worldMapWrap wraps counter n by a cycle's frame count; no count leaves it.
func worldMapWrap(n, cycle int) int {
	if cycle > 0 {
		n %= cycle
	}
	return n
}

func worldMapPickFrame(frames []*image.RGBA, n int) *image.RGBA {
	if len(frames) == 0 {
		return nil
	}
	n %= len(frames)
	if n < 0 {
		n += len(frames)
	}
	return frames[n]
}

type worldMapText struct {
	title string
	brief string
	// titled and briefed are that a file held them.
	titled, briefed bool
}

func (f *FrontEnd) worldMapAssets() *worldMapAssets {
	return f.Presentation.worldMapAssets(&f.InstallResources)
}

// missionPointed is the test of a mission's world-map point that a win and
// an older save's derived places ask; the map's data loads at the first ask.
func (f *FrontEnd) missionPointed() func(int) bool {
	var b *worldMapEntryBuilder
	return func(n int) bool {
		if b == nil {
			b = &worldMapEntryBuilder{assets: f.worldMapAssets(), in: &f.InstallResources}
		}
		return b.missionPoint(n).Enabled
	}
}

func (p *Presentation) worldMapAssets(in *InstallResources) *worldMapAssets {
	if p.worldMapCache.Tried() {
		return p.worldMapCache.Value()
	}
	p.worldMapCache.begin()
	return p.worldMapCache.store(loadWorldMapAssets(in.Archives, in.Campaign.Value().worldMap))
}

// coldWorldMapData is the campaign map's data as the first-use cache holds it,
// or as a first read of the install would produce it when the cache has not
// been tried, with the records of the campaign's catalog when one is given.
// It takes the cache by value, so a first read is neither stored nor visible
// to the owner of the cache.
func coldWorldMapData(cache lazy[*worldMapAssets], archives *Archives, campaign ...*worldMapCatalog) *globalMapData {
	assets := cache.Value()
	if !cache.Tried() {
		var catalog *worldMapCatalog
		if len(campaign) > 0 {
			catalog = campaign[0]
		}
		assets = loadWorldMapAssets(archives, catalog)
	}
	if assets != nil {
		return assets.data
	}
	return nil
}

// worldMapCatalog is the campaign map's registry records, read and parsed
// once: its data, or the problem that kept them.
type worldMapCatalog struct {
	data    *globalMapData
	problem string
}

// readWorldMapCatalog reads and parses the registry out of src.
func readWorldMapCatalog(src entrySource) *worldMapCatalog {
	c := &worldMapCatalog{}
	parsed, err := readRegistry(src, globalMapRegistry, false)
	if err != nil {
		c.problem = err.Error()
		return c
	}
	if c.data, err = ReadGlobalMap(parsed); err != nil {
		c.problem = err.Error()
	}
	return c
}

// loadWorldMapAssets reads the campaign map's art as the install's world-map
// description names it and takes its records from catalog, the campaign's;
// a campaign that carries none has them read here. Every picture is
// optional: one that does not read is absent and drawn as nothing.
func loadWorldMapAssets(archives *Archives, catalog *worldMapCatalog) *worldMapAssets {
	a := &worldMapAssets{
		markers: make(map[string]*image.RGBA), markerTried: make(map[string]bool), cutMarkers: make(map[string]*image.RGBA),
		texts: make(map[int]worldMapText), reads: make(map[string]int),
	}
	if archives == nil || archives.Containers == nil {
		a.problem = "world map assets are unavailable"
		return a
	}
	src := archives.Containers
	a.desc = WorldMapDescriptionFor(archives.Base.Profile)
	if a.desc == nil {
		a.problem = "world map description is unavailable"
		return a
	}
	if a.desc.Records == "registry" {
		if catalog == nil {
			catalog = readWorldMapCatalog(countedSource{src, a.reads})
		}
		a.data, a.problem = catalog.data, catalog.problem
	}
	a.art = screenart.NewLibrary(screenArtSource{countedSource{src, a.reads}})
	a.manifest = a.desc.Art
	set, _ := a.art.Load("world-map", a.manifest)
	pic := func(name string) *image.RGBA {
		if name == "" {
			return nil
		}
		return rgbaOf(set.Picture(name))
	}
	frames := func(name string) []*image.RGBA {
		var out []*image.RGBA
		for _, f := range set.Pictures(name) {
			out = append(out, rgbaOf(f))
		}
		return out
	}
	for _, m := range a.desc.Modes {
		art := worldMapModeArt{background: pic(m.Background), party: frames(m.Party.Art)}
		if m.Path != "" {
			art.path = set.Mask(m.Path)
			art.graph = buildWorldMapNodeGraph(art.path)
		}
		a.modes = append(a.modes, art)
	}
	a.ball = pic(a.desc.Ball)
	a.available, a.cross = frames(a.desc.Task.Art), frames(a.desc.Cross.Art)
	for _, r := range a.desc.Markers {
		a.rules = append(a.rules, frames(r.Art))
	}
	a.markCycle, a.partyCycle = len(frames(a.desc.Cycle.Markers)), len(frames(a.desc.Cycle.Party))
	if c := a.desc.Cards; c != nil {
		for i := 0; i < 3; i++ {
			a.scroll[i] = pic(fmt.Sprintf("%s/%d", c.Scroll, i))
			a.pressed[i] = pic(fmt.Sprintf("%s/%d", c.Pressed, i))
		}
	}
	return a
}

// countedSource counts each address read through it.
type countedSource struct {
	src   entrySource
	reads map[string]int
}

func (c countedSource) ReadFile(path string) ([]byte, error) {
	c.reads[path]++
	return c.src.ReadFile(path)
}

// marker is the marker picture a registry picture name names: frame 0 of its
// sheet, bound into the gates room's marker entry, read once.
func (a *worldMapAssets) marker(name string) *image.RGBA {
	if a.markerTried[name] {
		return a.markers[name]
	}
	a.markerTried[name] = true
	if !markerPictureNamed(name) || a.art == nil {
		return nil
	}
	if a.desc == nil || a.desc.RecordArt == "" {
		return nil
	}
	frames, err := a.art.Bind("world-map", a.manifest, a.desc.RecordArt, name)
	if err != nil || len(frames) == 0 {
		return nil
	}
	pic := rgbaOf(frames[0])
	a.markers[name] = pic
	return pic
}

// worldMarker is the picture name of mission's marker and where its corner
// stands on the map. A restored entry states both, its own path and its two
// saved dwords; a new entry holds its map object's picture and zeros
// (TOWN-123, SAV-1473, SAV-1784).
func (t *townScreen) worldMarker(mission int, picture string) (string, image.Point) {
	if t.sess != nil {
		if m, ok := t.sess.Town.marker(mission); ok {
			return m.placed()
		}
	}
	return picture, image.Point{}
}

// placed is the picture m names and the corner its two saved dwords state.
func (m campaignProgressMarker) placed() (string, image.Point) {
	return markerPictureName(m.picture), image.Pt(int(int32(m.field0)), int(int32(m.field1)))
}

// worldMarkerPicture is mission's marker picture and the corner it draws at.
// A new entry states zero dwords: its picture smaller than the map's, as only
// a mod's can be, is centred on the mission's point (DIV-107). Every other
// marker stands at the map's origin plus its two dwords. The install's art is
// a sheet of the whole map drawn round the registry's point, so the marker of
// a mission a mod moved shifts by as much as the mission, without the ground
// under it where the map's description says that the sheet holds it.
func (t *townScreen) worldMarkerPicture(a *worldMapAssets, frame image.Image, mission int, path string, saved image.Point) (image.Image, image.Point) {
	pic := a.marker(path)
	if pic == nil {
		return nil, saved
	}
	b, points := pic.Bounds(), t.missionPoints(a)
	if saved == (image.Point{}) && frame != nil && (b.Dx() < frame.Bounds().Dx() || b.Dy() < frame.Bounds().Dy()) {
		if at := points.missionPoint(mission); at.Enabled {
			return pic, at.Anchor.Sub(image.Pt(b.Dx()/2, b.Dy()/2))
		}
	}
	by := points.movedBy(mission)
	if by != (image.Point{}) && frame != nil && a.desc != nil && a.desc.RecordArtHoldsGround {
		if a.cutMarkers[path] == nil {
			a.cutMarkers[path] = markerAlone(pic, frame)
		}
		pic = a.cutMarkers[path]
	}
	return pic, saved.Add(by)
}

// missionPoints is the builder of the session's mission points on map a.
func (t *townScreen) missionPoints(a *worldMapAssets) worldMapEntryBuilder {
	return worldMapEntryBuilder{assets: a, in: t.in, party: t.partyTown()}
}

func WorldMapTextPaths(mission int) (title, briefing string, ok bool) {
	t, b := missionTitleSource.at(mission), missionBriefMapSource.at(mission)
	return t.path, b.path, t.ok
}

// missionText is mission's title and briefing as the install stores them; a
// file missing or blank keeps the default (TOWN-044).
func (a *worldMapAssets) missionText(src entrySource, mission int, row *mod.Mission) worldMapText {
	t, ok := a.texts[mission]
	if !ok {
		counted := countedSource{src: src, reads: a.reads}
		t = worldMapText{title: fmt.Sprintf("Mission %d", mission), brief: "Briefing unavailable"}
		if title := installText(counted, missionTitleSource.at(mission), TextCode{}); title.present() {
			t.title, t.titled = string(title.bytes()), true
		}
		if brief := installText(counted, missionBriefMapSource.at(mission), TextCode{}); brief.present() {
			t.brief, t.briefed = string(brief.bytes()), true
		}
		a.texts[mission] = t
	}
	return t
}

// worldMapNoPoint is where a party whose town has no readable point stands:
// the map's centre.
var worldMapNoPoint = image.Pt(320, 240)

// worldMapFallbackOffset is where a mission the registry does not place and
// whose mod row states no point stands on the map: beside the party's home
// town, so the mission stays reachable rather than blocking it.
var worldMapFallbackOffset = image.Pt(28, 0)

// worldMapFallbackSize is the side of the click rectangle around such a
// mission's anchor, the size a mod row's map rectangle takes ([x, y, 20, 20]).
const worldMapFallbackSize = 20

// townMapPoint is where place stands on map a by its map point, a town
// entry's or a mission row's: the point and rectangle mp states, the point
// of the registry object it names, or the point of the description's
// catalog record of the place. region is the stated or the object's region,
// empty for a record.
func townMapPoint(mp town.MapPoint, place partyPlace, a *worldMapAssets) (point image.Point, region image.Rectangle, ok bool) {
	if p, r, ok := mp.Stated(); ok {
		return p, r, true
	}
	switch {
	case a == nil:
	case mp.Object > 0:
		if obj, held := a.data.object(mp.Object); held {
			return obj.Point, obj.Region, true
		}
	case mp.Record:
		if a.desc != nil {
			point, ok = a.desc.point(place.kind, place.id)
			return point, image.Rectangle{}, ok
		}
	}
	return image.Point{}, image.Rectangle{}, false
}

// worldMapHome is the point of the party's town e, the zero entry being the
// starting town: the party's home position, where a homeward trip ends, and
// what AtHome compares the current-position field against for the Flag1
// hover gate (`TOWN-120`/`TOWN-122`, High). The first game's one town stands
// at the first MapObject.
func worldMapHome(e town.Entry, a *worldMapAssets) image.Point {
	if home, ok := a.firstMapPoint(e); ok {
		return home
	}
	return worldMapNoPoint
}

// partyTown is the catalog entry of the party's town.
func (t *townScreen) partyTown() town.Entry {
	if t.sess == nil {
		return chapterTownEntry
	}
	return t.sess.Town.townEntry()
}

// restoredWorldPosition is where the party stands on map a before it has
// travelled since the game began or loaded: on its town's point home, which is
// firstMapPoint, for a set first-MapPoint word or no loaded record, and on the
// selected mission's point for a clear word (relationPoint).
func (t *townScreen) restoredWorldPosition(a *worldMapAssets, home image.Point) image.Point {
	first, restored := t.sess.Town.firstMapPoint()
	if !restored || first || a == nil {
		return home
	}
	if p, ok := t.missionPoints(a).relationPoint(t.sess.Town.selectedMission()); ok {
		return p
	}
	return home
}

func (t *townScreen) enterWorldMap() {
	p := t.mapPage()
	p.openWorldMap(p.opening(), p.records())
}

func (t *townScreen) closeWorldMap() {
	t.atSquare()
	t.stopMapSounds()
	if t.worldMap != nil {
		t.worldTask = t.worldMap.task
	}
	t.worldMap = nil
}

func (t *townScreen) openGatesMap() {
	t.room = roomGates
	t.enterWorldMap()
}

// beginWorldMapReturn is the owner-directed post-Victory trigger (DIV-137).
// TOWN-121 supplies route completion into the party's town: the town it left
// for the mission. Campaign completion has already happened; neither this
// method nor arrival pays again.
func (t *townScreen) beginWorldMapReturn(mission int) {
	t.stockReturn()
	a := t.art.worldMap()
	t.closeWorldMap()
	t.worldPosition, t.worldPositionSet = worldMapHome(t.partyTown(), a), true
	if a.data == nil {
		return // Registry-less diagnostics have no mission location to traverse.
	}
	// A mission the registry does not place returns home at once, also with a
	// mod's point.
	_, _, state := a.data.missionObject(mission, -1)
	m := t.missionPoints(a).missionPoint(mission)
	if state == missionAbsent || !m.Enabled {
		return
	}
	t.worldPosition = m.Anchor
	t.openGatesMap() // Town.Available now excludes the completed mission.
	t.worldMap.returnMission = mission
	t.worldMap.roads, t.worldMap.anchors = nil, nil
	t.worldMap.route = worldMapRoute(a.mode(t.worldMap.mode).graph, t.worldPosition, t.worldMap.home(), worldMapFallbackStep)
}

// stockReturn gives the town a party comes home to a merchant where the session
// holds none: a LOAD drops the stock, and an abandon and a refused travel come
// home with no arrival that draws it. The way home from a win whose declared
// successor leads to the town draws its stock before this runs.
func (t *townScreen) stockReturn() {
	s := t.sess
	if s == nil || s.Town == nil || s.Shop != nil {
		return
	}
	t.stockShop()
}

// stockShop builds the merchant stock from this screen's install and draw,
// unless a departure record keeps the stock the session has.
func (t *townScreen) stockShop() {
	s := t.sess
	if s == nil || s.Town == nil || s.partyItems(t.in.Table).departure() != nil {
		return
	}
	in := t.switches.townInstall(t.in)
	in.draw = newShopDraw(arrivedFromMap, nil, func() *random.Stream { return t.draws.stream(random.ShopStock) })
	s.Shop = s.Town.newShop(in)
}

// missionState: no entry, an entry not Valid, or a Valid one.
type missionState int

const (
	missionAbsent missionState = iota
	missionDeclared
	missionValid
)

// missionObject is the one registry lookup of mission n's object row and
// state. absent is the row an absent entry takes, or -1 for none.
func (d *globalMapData) missionObject(n, absent int) (int, *globalMapObject, missionState) {
	if d == nil {
		return -1, nil, missionAbsent
	}
	object, ok := d.Missions[n]
	if !ok {
		if absent < 0 || absent >= len(d.Objects) {
			return -1, nil, missionAbsent
		}
		return absent, &d.Objects[absent], missionAbsent
	}
	if object < 0 || object >= len(d.Objects) {
		return object, nil, missionDeclared
	}
	row := &d.Objects[object]
	if !row.Valid {
		return object, row, missionDeclared
	}
	return object, row, missionValid
}

// beginWorldMapTravel opens the map for missionPassage's passage from won
// mission n into mission: the road from its origin, whose arrival opens
// mission as a scroll pick does, the destination Cross alone, or mission's
// text alone. False opens
// mission directly.
func (t *townScreen) beginWorldMapTravel(n, mission int) bool {
	a := t.art.worldMap()
	if a.data == nil {
		return false
	}
	p := t.missionPassage(n, mission)
	if p.kind == passageNone && !p.scroll {
		return false
	}
	b := worldMapEntryBuilder{assets: a, in: t.in}
	if p.kind == passageMap && !p.crossOnly && len(p.origins) > 0 {
		if primary := p.origins[0]; primary != (partyPlace{placeMission, n}) || p.walker != mod.PartyMain || !t.worldPositionSet {
			if m := b.placePoint(primary); m.Enabled {
				t.worldPosition, t.worldPositionSet = m.Anchor, true
			}
		}
	}
	t.closeWorldMap()
	t.room = roomGates
	page := t.mapPage()
	// A passage has one destination. Only the gate lists all offers.
	at, set := t.worldPosition, t.worldPositionSet
	s := page.openWorldMap(page.opening(), []worldMapEntry{page.missionEntry(mission)})
	s.noTownCard = true
	s.returnMission, s.brief = 0, p.kind == passageBrief
	if s.brief {
		// The text moves no party: the position stays as the last road left it.
		t.worldPosition, t.worldPositionSet = at, set
		s.route, s.shown = nil, 0
		s.roads, s.anchors = nil, nil
		return true
	}
	m := &s.missions[0]
	if !m.Enabled {
		return false
	}
	if main := t.sess.Town.currentMain(); mission == n && main != n && p.kind == passageMap {
		// A won side mission that opens again is reached at the main
		// mission's object (MISSION-180).
		if end := b.missionPoint(main); end.Enabled {
			m.Object, m.Anchor, m.Region = end.Object, end.Anchor, end.Region
		}
	}
	if s.holdPassage(b, p, 0) {
		return true
	}
	page.chooseWorldRecord(0)
	return s.travellingTo(0)
}

// beginOpening shows the passage of a New Game into mission n over the
// prepared opener open; arrival enters open. False shows no passage and
// leaves open to the caller.
func (t *townScreen) beginOpening(n int, open ui.MapOpener) bool {
	t.opening, t.openingMission = open, n
	if t.beginWorldMapTravel(0, n) {
		return true
	}
	t.opening = nil
	return false
}

func worldMapOptionalImage(pic *image.RGBA) image.Image {
	if pic == nil {
		return nil
	}
	return pic
}

// The first game's town screen is a world-map campaign: its input methods are
// the one builder's, with its own record choice, leave and arrival.

// WorldMapTick also advances the task Flag1's counter, which the town screen
// keeps across entries (`TOWN-529`).

// chooseWorldRecord is the scroll pick's choice of mission i.

// leaveWorldMap is the town scroll: it drops the travel and returns to the
// square.

// arriveWorldMap is `TOWN-121`'s own paint-completion step (High): copy
// destination to current, clear the route and selection, and open the
// destination mission. It is reached only once route reveal has consumed the
// whole route and the Cross animation has passed its end, whether by
// WorldMapTick's own counters or by a skip that set them.

// arriveInTown ends a travel to town record m: the town becomes the party's
// town and its home, with its own state, and the party stands on its square
// as on a return home. A town the party cannot enter leaves the party where
// it stood.
func (t *townScreen) arriveInTown(m ui.WorldMapMission) ui.TownAction {
	if !m.Enabled {
		return ui.TownAction{Msg: m.Problem}
	}
	before := t.townDescription()
	if !t.sess.Town.travelTo(m.Number) {
		return ui.TownAction{Msg: fmt.Sprintf("Town %d is not open", m.Number)}
	}
	s := t.worldMap
	s.current, s.homeTown = m.Anchor, t.sess.Town.townEntry()
	t.worldPosition, t.worldPositionSet = m.Anchor, true
	if t.sess.Town.progress != nil {
		t.sess.Town.progress.firstMapPoint = true
	}
	if t.townDescription() != before && t.composed != nil {
		for _, s := range t.composed.scenes {
			s.SetActive(false, false)
		}
		clear(t.composed.scenes)
	}
	t.atSquare()
	return ui.TownAction{}
}

// selectWorldMission (re)starts travel to mission i from the party's own
// current position (`TOWN-118`, High, for the selection call; `DIV-137` for
// the position it starts from — the position no longer resets to the town's
// own point on every selection, only on a return to town).
func (t *townScreen) selectWorldMission(i int) {
	if t != nil {
		t.mapPage().chooseWorldRecord(i)
	}
}

// markWorldSelected records a registered or selected mission when its MapObject
// carries actual marker art (`TOWN-123`/`TOWN-040`, High). This is the sole
// writer-side population rule for the persisted marker-history set; snapshot
// encode/decode deliberately preserves older superset saves unchanged.
func (t *townScreen) markWorldSelected(mission int) {
	if t == nil {
		return
	}
	var data *globalMapData
	if t.worldMap != nil && t.worldMap.assets != nil {
		data = t.worldMap.assets.data
	}
	if data == nil && t.sess != nil {
		if assets := t.art.worldMap(); assets != nil {
			data = assets.data
		}
	}
	if !worldMapMarkerHasPicture(data, mission) {
		return
	}
	t.addWorldMarker(mission)
}

// addWorldMarker adds mission to the session's marker set once, at the end of
// its order (SAV-1333). A new entry passes markWorldSelected's picture test
// first; a restored entry enters as loaded (worldMapMarkerMissions).
func (t *townScreen) addWorldMarker(mission int) {
	if t.worldSelectedOnce == nil {
		t.worldSelectedOnce = make(map[int]bool)
	}
	if !t.worldSelectedOnce[mission] {
		t.worldSelectedOrder = append(t.worldSelectedOrder, mission)
	}
	t.worldSelectedOnce[mission] = true
}

// markerPictureNamed is the one rule for a registry picture name: empty and
// "nothing" name no picture.
func markerPictureNamed(name string) bool {
	return name != "" && !namefold.ArchiveEqual(name, "nothing")
}

// worldMapMarkerPicture is a Valid row's named Picture for mission
// (markWorldSelected's population rule); it mutates nothing.
func worldMapMarkerPicture(data *globalMapData, mission int) (string, bool) {
	if data == nil {
		return "", false
	}
	_, row, state := data.missionObject(mission, -1)
	if state != missionValid || !markerPictureNamed(row.Picture) {
		return "", false
	}
	return row.Picture, true
}

// worldMapMarkerHasPicture reports whether worldMapMarkerPicture finds one.
func worldMapMarkerHasPicture(data *globalMapData, mission int) bool {
	_, ok := worldMapMarkerPicture(data, mission)
	return ok
}

// frontWorldMapFilteredMarkers computes what enterWorldMap's own lazy
// reconstruction (above) would populate a fresh townScreen's
// worldSelectedOnce with, straight from Town's own persisted
// selectedMarkerMissions(), without requiring a *townScreen or mutating
// anything.
func frontWorldMapFilteredMarkers(front *FrontEnd) []int {
	if front == nil || front.Town == nil {
		return nil
	}
	return worldMapMarkerMissions(front.Town)
}

// worldMapMarkerMissions is the sorted list of the town's restored marker
// missions whose entry's path names a picture. Each paints the picture its
// own entry names (TOWN-123, SAV-1473), whatever the registry's row says.
func worldMapMarkerMissions(town *Town) []int {
	var out []int
	for _, mission := range town.selectedMarkerMissions() {
		if m, _ := town.marker(mission); markerPictureName(m.picture) != "" {
			out = append(out, mission)
		}
	}
	sortInts(out)
	return out
}

// The away point is committed before the opener runs. A refused opener must
// therefore return home too; leaving it idle would hide every retry scroll.
// No completion, payment or party carry occurs on this recovery path.
func (t *townScreen) worldMapMissionAction(mission int) ui.TownAction {
	var open ui.MapOpener
	if t.opening != nil && mission == t.openingMission {
		// The New Game's prepared mission: the chargen party, one build.
		open, t.opening = t.opening, nil
	} else {
		open = t.openMission(mission)
	}
	return ui.TownAction{
		Msg:  fmt.Sprintf("travelling to mission %d", mission),
		Info: true,
		Open: func() (*ui.Viewer, ui.MapTick, ui.MapOrder, ui.MapCadence, ui.MapAffect,
			ui.MapAdvance, ui.MapAttack, ui.MapGrab, ui.MapStance, ui.MapMarch, error) {
			v, tick, order, cadence, affect, advance, attack, grab, stance, march, err := open()
			if err != nil {
				t.beginWorldMapReturn(mission)
			}
			return v, tick, order, cadence, affect, advance, attack, grab, stance, march, err
		},
	}
}

// worldMapRoute builds the travel route the way the original does: the node
// graph's least-accumulated-length chain, expanded to its own corridor
// pixels (`TOWN-119`, High). An endpoint that is not itself a graph node (a
// mod's point) joins the graph at its nearest node by a straight leg, and the
// chain runs between the two joining nodes (DIV-129, DIV-6667, authored: no
// shipped registry `MapPoint` exercises this path). With no graph, no chain,
// or a chain that detours past three times the straight way, the road is the
// straight line.
func worldMapRoute(graph *worldMapNodeGraph, start, end image.Point, step int) []image.Point {
	if step < 1 {
		step = 1
	}
	if route, ok := graph.Route(start, end); ok {
		return route
	}
	straight := sampledLine(start, end, step)
	if graph == nil {
		return straight
	}
	a, b := graph.nearestNode(start), graph.nearestNode(end)
	chain, ok := graph.Route(a, b)
	if !ok {
		return straight
	}
	out := sampledLine(start, a, step)
	for _, leg := range [][]image.Point{chain, sampledLine(b, end, step)} {
		if len(leg) > 0 && leg[0] == out[len(out)-1] {
			leg = leg[1:]
		}
		out = append(out, leg...)
	}
	if len(out) > 3*len(straight)+40 {
		return straight
	}
	return out
}

// nearestNode is the graph node at the least squared distance from p, the
// first in scan order on a tie; p itself when it is a node.
func (g *worldMapNodeGraph) nearestNode(p image.Point) image.Point {
	best, dist := p, -1
	for _, n := range g.nodes {
		if d := n.Sub(p); dist < 0 || d.X*d.X+d.Y*d.Y < dist {
			best, dist = n, d.X*d.X+d.Y*d.Y
		}
	}
	return best
}

func sampledLine(start, end image.Point, step int) []image.Point {
	dx, dy := end.X-start.X, end.Y-start.Y
	n := intmath.Abs(dx)
	if intmath.Abs(dy) > n {
		n = intmath.Abs(dy)
	}
	if n == 0 {
		return []image.Point{start}
	}
	var out []image.Point
	for i := 0; i <= n; i += step {
		out = append(out, image.Pt(start.X+dx*i/n, start.Y+dy*i/n))
	}
	if out[len(out)-1] != end {
		out = append(out, end)
	}
	return out
}

func sortedSelectedMissions(m map[int]bool) []int {
	out := make([]int, 0, len(m))
	for n, ok := range m {
		if ok {
			out = append(out, n)
		}
	}
	sort.Ints(out)
	return out
}

func sortedMissionNumbers(m map[int]int) []int {
	out := make([]int, 0, len(m))
	for n := range m {
		out = append(out, n)
	}
	sort.Ints(out)
	return out
}

// WorldMapWitness drives the production town/building/gates/mission path on a
// newly constructed FrontEnd. It is for the developer check command; tests use
// synthetic fixtures and never call it against an install.
func (f *FrontEnd) WorldMapWitness() (string, error) {
	if f == nil || f.Town == nil {
		return "", fmt.Errorf("world map witness: no town")
	}
	f.Town.Arrive()
	s := f.TownScreen().(*townScreen)
	type candidate struct {
		door    int
		row     int
		mission int
	}
	var chosen candidate
	found := false
	for _, c := range []struct {
		building TownBuilding
		door     int
	}{
		{TownTavern, 0}, {TownShop, 1}, {TownSchool, 2},
	} {
		for row, offer := range f.Town.Offers(c.building) {
			if offer.Mission > 0 {
				chosen = candidate{door: c.door, row: row, mission: offer.Mission}
				found = true
				break
			}
		}
		if found {
			break
		}
	}
	if !found {
		return "", fmt.Errorf("world map witness: chapter %d has no positive building offer", f.Town.Chapter())
	}

	s.Choose(chosen.door)
	if chosen.door == 0 {
		s.Choose(chosen.row)
	} else if s.room != roomTalk {
		// A missing automatic dialogue keeps the building open. Use its visible
		// offer row where the room supplies one.
		s.Choose(chosen.row + 1)
	}
	for presses := 0; presses < 128 && !containsMission(f.Town.Available(), chosen.mission); presses++ {
		if s.room != roomTalk {
			break
		}
		s.AdvanceTownDialogue()
	}
	if !containsMission(f.Town.Available(), chosen.mission) {
		return "", fmt.Errorf("world map witness: building did not accept mission %d", chosen.mission)
	}
	for s.room != roomSquare {
		if !s.Back() {
			return "", fmt.Errorf("world map witness: could not return from room %d", s.room)
		}
	}
	s.Choose(3)
	view := s.WorldMapView()
	i := -1
	for n, mission := range view.Missions {
		if mission.Number == chosen.mission {
			i = n
			break
		}
	}
	if i < 0 {
		return "", fmt.Errorf("world map witness: accepted mission %d has no scroll", chosen.mission)
	}
	m := view.Missions[i]
	if !m.Enabled || m.Title == "" || m.Briefing == "" {
		return "", fmt.Errorf("world map witness: mission %d scroll is incomplete: enabled=%v title=%d briefing=%d problem=%s",
			chosen.mission, m.Enabled, len(m.Title), len(m.Briefing), m.Problem)
	}
	if !view.AtHome {
		return "", fmt.Errorf("world map witness: gates entered away from home: position %v", view.Position)
	}
	card := ui.WorldMapCardRect(i)
	centre := image.Pt((card.Min.X+card.Max.X)/2, (card.Min.Y+card.Max.Y)/2)
	if act := s.WorldMapClick(centre); act.Open != nil {
		return "", fmt.Errorf("world map witness: scroll release opened mission %d before travel completed", chosen.mission)
	}
	view = s.WorldMapView()
	if len(view.Route) < 2 || view.Selected != i {
		return "", fmt.Errorf("world map witness: mission %d produced route length %d and selection %d",
			chosen.mission, len(view.Route), view.Selected)
	}
	routeLen := len(view.Route)
	// One tick short of a full reveal, then a click that misses every scroll:
	// `TOWN-121`'s own skip arm fast-forwards the rest of the reveal
	// (High). No scroll is ever clicked a second time.
	if act := s.WorldMapTick(); act.Open != nil {
		return "", fmt.Errorf("world map witness: mission %d opened on the first tick", chosen.mission)
	}
	miss := image.Pt(2, 2)
	if _, ok := ui.WorldMapCardAt(s.WorldMapView(), miss); ok {
		return "", fmt.Errorf("world map witness: chosen miss point %v hits a card", miss)
	}
	s.WorldMapClick(miss)
	if shown := s.WorldMapView().RouteShown; shown != routeLen {
		return "", fmt.Errorf("world map witness: miss click did not skip to the route's own end: shown %d, want %d", shown, routeLen)
	}
	act := s.WorldMapTick()
	if act.Open == nil {
		return "", fmt.Errorf("world map witness: mission %d did not open on the completing tick", chosen.mission)
	}
	view = s.WorldMapView()
	if view.Selected != -1 || len(view.Route) != 0 {
		return "", fmt.Errorf("world map witness: arrival left selection %d and route length %d, want both cleared", view.Selected, len(view.Route))
	}
	if view.Position != m.Anchor {
		return "", fmt.Errorf("world map witness: arrival position %v, want the destination %v", view.Position, m.Anchor)
	}
	frame := ui.ComposeWorldMap(view)
	if frame == nil || frame.Bounds() != image.Rect(0, 0, 640, 480) {
		return "", fmt.Errorf("world map witness: composed frame has invalid bounds")
	}
	viewer, _, _, _, _, _, _, _, _, _, err := act.Open()
	if err != nil {
		return "", fmt.Errorf("world map witness: open mission %d: %w", chosen.mission, err)
	}
	if viewer == nil {
		return "", fmt.Errorf("world map witness: mission %d opener returned no viewer", chosen.mission)
	}
	return fmt.Sprintf("world map: chapter %d accepted mission %d; %d scroll(s); title %d bytes; briefing %d bytes; payment %d; route %d points; one click, skip completed travel, no second click; arrived at %v; frame composed; mission opened",
		f.Town.Chapter(), chosen.mission, len(view.Missions), len(m.Title), len(m.Briefing), m.Payment, routeLen, view.Position), nil
}

func containsMission(list []int, mission int) bool {
	for _, n := range list {
		if n == mission {
			return true
		}
	}
	return false
}

// WorldMapSweep checks every shipped mapping through the production adapter.
// It is separate from WorldMapWitness because the witness follows one campaign
// chapter while this check expands the live set temporarily to exercise every
// data row and both marker outcomes.
func (f *FrontEnd) WorldMapSweep() (string, error) {
	a, err := f.worldMapWitnessAssets("world map sweep", true)
	if err != nil {
		return "", err
	}
	if a.data == nil {
		return "", fmt.Errorf("world map sweep: %s", a.problem)
	}
	type fixedAsset struct {
		name string
		ok   bool
	}
	fixed := []fixedAsset{
		{"background", a.mode(0).background != nil}, {"path mask", a.mode(0).path != nil},
		{"route stamp", a.ball != nil},
		{"current-position flag", len(a.mode(0).party) > 0}, {"hover flag", len(a.available) > 0},
		{"destination cross", len(a.cross) > 0},
	}
	for i := range a.scroll {
		fixed = append(fixed,
			fixedAsset{fmt.Sprintf("scroll %d", i+1), a.scroll[i] != nil},
			fixedAsset{fmt.Sprintf("pressed scroll %d", i+1), a.pressed[i] != nil},
		)
	}
	for _, asset := range fixed {
		if !asset.ok {
			return "", fmt.Errorf("world map sweep: shipped %s did not decode", asset.name)
		}
	}
	numbers := sortedMissionNumbers(a.data.Missions)
	mainCount, sideCount, mappedOnly, offeredCount := 0, 0, 0, 0
	for _, mission := range numbers {
		object, _, state := a.data.missionObject(mission, -1)
		if state != missionValid {
			return "", fmt.Errorf("world map sweep: mission %d maps to invalid object %d", mission, object+1)
		}
		if containsMission(f.Campaign.Value().Main, mission) {
			mainCount++
		} else if containsMission(f.Campaign.Value().Side, mission) {
			sideCount++
		} else {
			mappedOnly++
		}
		if containsMission(f.Campaign.Value().Offered, mission) {
			offeredCount++
		}
		title, brief, _ := WorldMapTextPaths(mission)
		for _, path := range []string{title, brief} {
			if !installText(f.Archives.Containers, worldMapPageSource.named(path), TextCode{}).present() {
				return "", fmt.Errorf("world map sweep: mission %d missing non-empty %s", mission, path)
			}
		}
	}

	old := f.Town.available
	f.Town.available = make(map[int]bool, len(numbers))
	for _, mission := range numbers {
		f.Town.available[mission] = true
	}
	s := f.TownScreen().(*townScreen)
	// The gate this sweep checks is selection HISTORY, so any
	// prior selection (a real visit, or `WorldMapWitness` run earlier in the
	// same process — `cmd/worldmapcheck`) must not leak in and must not be
	// disturbed by this temporary check.
	savedSelected := s.worldSelectedOnce
	s.worldSelectedOnce = nil
	defer func() { s.worldSelectedOnce = savedSelected }()
	s.enterWorldMap()
	f.Town.available = old
	view := s.WorldMapView()
	if len(view.Missions) != len(numbers) {
		return "", fmt.Errorf("world map sweep: %d mappings produced %d scrolls", len(numbers), len(view.Missions))
	}
	// `TOWN-123`/`TOWN-040` (High): before any selection, no
	// mission's marker paints, picture-bearing or not — across every shipped
	// mapping, not only the one mission `WorldMapWitness` selects.
	for i, m := range view.Missions {
		if m.Marker != nil {
			return "", fmt.Errorf("world map sweep: mission %d painted a marker before ever being selected", numbers[i])
		}
	}
	frame := ui.ComposeWorldMap(view)
	if frame == nil || frame.Bounds() != image.Rect(0, 0, 640, 480) {
		return "", fmt.Errorf("world map sweep: composed frame has invalid bounds")
	}
	for _, mission := range numbers {
		s.markWorldSelected(mission)
	}
	view = s.WorldMapView()
	// pictureCount is missions whose object carries a picture, which paint a
	// marker once selected. noPictureCount is missions whose object's
	// Picture is "nothing" (or empty): no claim gives evidence ROM1 draws
	// anything for one, so this build paints no placeholder for it either —
	// these missions show nothing on the map surface at all, selected or
	// not (`DIV-107`).
	pictureCount, noPictureCount := 0, 0
	for i, m := range view.Missions {
		if !m.Enabled || m.Number != numbers[i] || m.Title == "" || m.Briefing == "" {
			return "", fmt.Errorf("world map sweep: scroll %d is incomplete: %+v", i, m)
		}
		_, row, _ := a.data.missionObject(m.Number, -1)
		obj := *row
		hasPicture := markerPictureNamed(obj.Picture)
		selected, recorded := s.worldSelectedOnce[m.Number]
		if hasPicture && (!recorded || !selected) {
			return "", fmt.Errorf("world map sweep: mission %d picture %q was not retained by the selection writer", m.Number, obj.Picture)
		}
		if !hasPicture && recorded {
			return "", fmt.Errorf("world map sweep: mission %d without marker art entered selection history", m.Number)
		}
		if hasPicture && m.Marker == nil {
			return "", fmt.Errorf("world map sweep: mission %d picture %q did not decode once selected", m.Number, obj.Picture)
		}
		if !hasPicture && m.Marker != nil {
			return "", fmt.Errorf("world map sweep: mission %d has no picture but painted a marker", m.Number)
		}
		if hasPicture {
			pictureCount++
		} else {
			noPictureCount++
		}
	}
	return fmt.Sprintf("world map sweep: %d mappings, %d title/briefing pairs, %d main, %d side and %d mapping-only rows; %d building-offered; marker cache gate held before selection for all; %d picture marker(s) painted and %d with no picture drawing nothing, once selected; frame composed; all consumed",
		len(numbers), len(numbers), mainCount, sideCount, mappedOnly, offeredCount, pictureCount, noPictureCount), nil
}

// WorldMapGraphWitness reports the installed route graph's corpus counts. It
// reads the same assets the world map itself loads and changes no state.
func (f *FrontEnd) WorldMapGraphWitness() (string, error) {
	return f.worldMapPathDigest("world map graph witness", worldMapGraphDigest)
}

// worldMapWitnessAssets is the front end check every world map witness opens
// with, named by the witness's own label, and the assets it then reads. A
// witness that drives the town as well asks for it.
func (f *FrontEnd) worldMapWitnessAssets(label string, needTown bool) (*worldMapAssets, error) {
	if f == nil || (needTown && f.Town == nil) || f.Archives == nil || f.Archives.Containers == nil {
		return nil, fmt.Errorf("%s: incomplete front end", label)
	}
	return f.worldMapAssets(), nil
}

// worldMapPathDigest is the prelude the two graph witnesses share: the path
// mask and the valid object points, handed to the witness's own digest.
func (f *FrontEnd) worldMapPathDigest(label string, digest func(*image.Paletted, []image.Point) string) (string, error) {
	a, err := f.worldMapWitnessAssets(label, false)
	if err != nil {
		return "", err
	}
	if a.mode(0).path == nil {
		return "", fmt.Errorf("%s: path mask did not decode: %s", label, a.problem)
	}
	var points []image.Point
	if a.data != nil {
		for _, o := range a.data.Objects {
			if o.Valid {
				points = append(points, o.Point)
			}
		}
	}
	return digest(a.mode(0).path, points), nil
}

// WorldMapCriterionWitness reports how far apart the two readings of
// `TOWN-119` are on the shipped graph, measured through the same search the
// production route uses. See worldMapCriterionDigest for why it is committed
// rather than measured by a probe when a document needs the number.
func (f *FrontEnd) WorldMapCriterionWitness() (string, error) {
	return f.worldMapPathDigest("world map criterion witness", worldMapCriterionDigest)
}

type worldMapEntry struct {
	place     partyPlace
	label     string
	town      town.Entry
	point     string
	region    bool
	text      string
	payment   int
	admission string
}

// worldMapEntryBuilder resolves every map record, including the party's home.
// open is the only producer of the open state's record list. rows, when
// set, are the mission rows a row's point is read from in place of the
// active mods' (the mod window's draft). party is the party's town, beside
// which an offered mission without a point stands; the zero entry is the
// starting town.
type worldMapEntryBuilder struct {
	assets *worldMapAssets
	in     *InstallResources
	rows   *mod.MissionData
	party  town.Entry
}

// townEntry is the catalog entry of town id as the campaign holds it, with
// the mods' town rows; the edition's own where no campaign holds the town.
func (in *InstallResources) townEntry(id int) (town.Entry, bool) {
	if e, ok := in.Campaign.Value().Towns.entries().Town(id); ok {
		return e, true
	}
	return TownCatalog(in.profile()).Town(id)
}

// travels reports that the map shows a passage into a mission a win opens.
func (b worldMapEntryBuilder) travels() bool {
	return b.assets != nil && b.assets.desc != nil && b.assets.desc.Page.WinTravel
}

// missionPoint is mission n's record as a passage and a return read its
// point: the mods' map-point, else the registry's object.
func (b worldMapEntryBuilder) missionPoint(n int) ui.WorldMapMission {
	return b.record(worldMapEntry{place: partyPlace{id: n}, point: "registry"})
}

// placePoint is any party place's record: a mission answers missionPoint, a
// town answers the campaign catalog entry of its ID.
func (b worldMapEntryBuilder) placePoint(p partyPlace) ui.WorldMapMission {
	if p.kind != placeTown {
		return b.missionPoint(p.id)
	}
	e := chapterTownEntry
	if b.in != nil {
		if t, ok := b.in.townEntry(p.id); ok {
			e = t
		}
	}
	return b.record(worldMapEntry{place: p, town: e})
}

func (b worldMapEntryBuilder) record(e worldMapEntry) ui.WorldMapMission {
	a := b.assets
	var given *town.MapPoint
	if e.place.kind != placeTown {
		given = b.rowPoint(e.place.id)
	}
	// unlisted places a mission neither a mod's point nor the install's map
	// holds: beside home, which it reports. One whose map-point does not
	// resolve stands nowhere.
	unlisted := func(m *ui.WorldMapMission) (beside bool) {
		if given != nil {
			m.Object, m.Enabled = -1, false
			return false
		}
		var home image.Point
		var ok bool
		if e.point != "registry" {
			home, ok = b.pointBefore(m.Number)
		} else if a != nil && e.admission == "mission" {
			home, ok = a.firstMapPoint(b.party)
		}
		if ok {
			placeBeside(m, home)
		}
		return ok
	}
	objectFound, fallback := false, false
	m := ui.WorldMapMission{Number: e.place.id, Kind: e.place.kind, Title: e.label, Payment: e.payment, Enabled: true}
	if e.text == "mission-files" {
		m.Title = fmt.Sprintf("Mission %d", m.Number)
		if b.in != nil && b.in.Archives != nil && b.in.Archives.Containers != nil {
			words := a.missionText(b.in.Archives.Containers, m.Number, b.missionRow(m.Number))
			m.Title, m.Briefing = b.rowWords(m.Number, words.title, words.brief)
		}
	}
	if e.text == "town-label" && m.Title == "" {
		m.Title = b.in.Words.WorldHomeTitle
	}
	if e.place.kind != placeTown {
		if row := b.missionRow(m.Number); row != nil {
			// The road to a mission is its row's colour, else its party's.
			m.Road = row.RoadColor()
		}
	}
	object, row, state := -1, (*globalMapObject)(nil), missionAbsent
	if a != nil && e.place.kind != placeTown {
		object, row, state = a.data.missionObject(m.Number, -1)
	}
	moved := false
	if given != nil {
		if at, region, ok := townMapPoint(*given, partyPlace{placeMission, m.Number}, a); ok {
			// The mission keeps the registry's object, whose picture marks it.
			moved, m.Object, m.Anchor, m.Region = true, -1, at, region
			if state == missionValid {
				m.Object = object
			}
		}
	}
	if e.place.kind == placeTown {
		m.Anchor, m.Region, m.Enabled = townMapPoint(e.town.MapPoint, partyPlace{placeTown, e.town.ID}, a)
	} else if moved {
		// The mods' point wins over the registry and the catalog.
	} else if e.point == "registry" {
		m.Enabled = row != nil
		if m.Enabled {
			objectFound = true
			obj := *row
			m.Object, m.Anchor, m.Region = object, obj.Point, obj.Region
			if !obj.Valid {
				m.Enabled, m.Problem = false, obj.Problem
			}
		} else if state == missionAbsent {
			fallback = unlisted(&m)
		}
	} else if a != nil && a.desc != nil {
		m.Anchor, m.Enabled = a.desc.point(e.place.kind, e.place.id)
		if !m.Enabled && b.missionRow(m.Number) != nil {
			unlisted(&m)
		}
	} else {
		m.Enabled = false
	}
	if !e.region && !fallback {
		m.Region = image.Rectangle{}
	}
	if !m.Enabled && !objectFound {
		switch e.admission {
		case "mission":
			m.Problem = fmt.Sprintf("Mission %d has no valid map location", m.Number)
		case "town":
			m.Problem = fmt.Sprintf("Town %d has no valid map location", m.Number)
		default:
			m.Problem = fmt.Sprintf("Destination %d/%d has no map point", m.Kind, m.Number)
		}
	}
	return m
}

// rowWords are mission n's title and map text: those of its mod row, else
// title and brief, the words of the text files. A row's are UTF-8 in the mod,
// so they take the install alphabet the font draws.
func (b worldMapEntryBuilder) rowWords(n int, title, brief string) (string, string) {
	if row := b.missionRow(n); row != nil {
		sel := b.in.textSelector()
		if row.Title != "" {
			title = EncodeModText(row.Title, sel)
		}
		if row.Brief != "" {
			brief = EncodeModLines(row.Brief, sel)
		}
	}
	return title, brief
}

// placeBeside places mission record m beside home, by owner decision, so that
// it stays reachable. A valid home may be at the map's midpoint.
func placeBeside(m *ui.WorldMapMission, home image.Point) {
	at := home.Add(worldMapFallbackOffset)
	if at.X+worldMapFallbackSize > 640 {
		at = home.Sub(worldMapFallbackOffset)
	}
	at.Y = min(at.Y, 480-worldMapFallbackSize)
	m.Object, m.Enabled, m.Anchor = -1, true, at
	m.Region = image.Rect(at.X, at.Y, at.X+worldMapFallbackSize, at.Y+worldMapFallbackSize)
}

// pointBefore is the world position of the mission that mod mission n follows,
// else the first town's point.
func (b worldMapEntryBuilder) pointBefore(n int) (image.Point, bool) {
	start := b.placePoint(partyPlace{placeTown, 1})
	home, ok := start.Anchor, start.Enabled
	steps := 0
	for row := b.missionRow(n); row != nil && row.After > 0; {
		listed, found := b.assets.desc.point(placeMission, row.After)
		if given := b.rowPoint(row.After); given != nil {
			if at, _, stated := townMapPoint(*given, secondMission(row.After), b.assets); stated || !found {
				home, ok = at, stated
				break
			}
		}
		if found {
			home, ok = listed, true
			break
		}
		if row = b.missionRow(row.After); row != nil {
			steps++
		}
	}
	for ok && steps > 0 {
		var previous ui.WorldMapMission
		placeBeside(&previous, home)
		home = previous.Anchor
		steps--
	}
	return home, ok
}

// rowPoint is the map-point the active mods give mission n, by a
// [[mission-point]] table or by its row; nil for none.
func (b worldMapEntryBuilder) rowPoint(n int) *town.MapPoint {
	if at, _, ok := b.missions().PointOf(n); ok {
		return &at
	}
	return nil
}

// movedBy is how far the mods moved mission n from the registry's point; zero
// for a mission the registry does not place.
func (b worldMapEntryBuilder) movedBy(n int) image.Point {
	if b.assets == nil {
		return image.Point{}
	}
	_, row, state := b.assets.data.missionObject(n, -1)
	if at := b.missionPoint(n); state == missionValid && at.Enabled {
		return at.Anchor.Sub(row.Point)
	}
	return image.Point{}
}

// missionRow is the mod row that names mission n, nil without one.
func (b worldMapEntryBuilder) missionRow(n int) *mod.Mission {
	return newMissionIdentity(n, nil, b.missions()).row()
}

// missions are the mods' missions the builder reads.
func (b worldMapEntryBuilder) missions() mod.MissionData {
	switch {
	case b.rows != nil:
		return *b.rows
	case b.in == nil:
		return mod.MissionData{}
	}
	return tableMissions(b.in.Table)
}

func (b worldMapEntryBuilder) open(from worldMapEntry, records []worldMapEntry) *worldMapState {
	s := &worldMapState{assets: b.assets, selected: -1, hovered: -1, current: b.record(from).Anchor}
	for _, e := range records {
		s.missions = append(s.missions, b.record(e))
	}
	return s
}
