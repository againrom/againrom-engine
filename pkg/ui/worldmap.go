package ui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"reflect"
	"strings"

	rendertext "againrom/pkg/render/text"
)

// WorldMapMission is one live campaign offer as the Client can present it.
// The mission number and opener remain on the Town & Economy side of the
// TownWorldMapScreen seam. This value carries only pixels, text and geometry.
type WorldMapMission struct {
	Number   int
	Title    string
	Briefing string
	Payment  int
	Anchor   image.Point
	Region   image.Rectangle
	Object   int
	// Kind is the record's kind as its campaign numbers it; a map's text
	// keys are chosen by it.
	Kind   int
	Marker image.Image
	// MarkerAt places Marker. Its zero value keeps drawMarker's own rule: a
	// whole-map overlay at its own coordinates, a smaller picture centred.
	MarkerAt WorldMapPlace
	Enabled  bool
	Problem  string
	// Road is the colour of the road to the record and of its Cross: zero
	// draws the install's own Ball and Cross, any other tints both
	// (DIV-6098).
	Road color.RGBA
}

// WorldMapPlace places a sprite at a point. Its zero value centres the
// sprite on the point; TopLeft puts the sprite's top-left corner at the point
// plus Offset. A map's description supplies every placement.
type WorldMapPlace struct {
	Offset  image.Point
	TopLeft bool
}

// WorldMapTextBlock is a text block a map draws over its records: one name
// line centred on NameAt, and Body wrapped to Width in lines centred on
// LinesAt.X from LinesAt.Y, LineStep apart, past the bottom when they run on.
// The name draws in NameInk, the lines in LineRamp.
type WorldMapTextBlock struct {
	Name     string
	Body     string
	NameAt   image.Point
	LinesAt  image.Point
	LineStep int
	Width    int
	NameFont *rendertext.Font
	LineFont *rendertext.Font
	NameInk  color.RGBA
	LineRamp rendertext.Ramp
}

// WorldMapTextLines are the lines a text block draws its body in.
func WorldMapTextLines(t *WorldMapTextBlock) []string {
	if t == nil || t.LineFont == nil {
		return nil
	}
	return mapTextRule.plain(lineBox{Measure: advanceOf(t.LineFont), Width: t.Width}, t.Body)
}

// WorldMapMarker is one cached mission marker picture. It is drawn whether or
// not its mission still has a scroll, because a marker outlives the mission's
// offer (`TOWN-123`: nothing removes a marker in play).
type WorldMapMarker struct {
	// At is where the picture's corner stands on the map.
	At      image.Point
	Picture image.Image
}

// WorldMapView is the complete 640x480 presentation snapshot for the campaign
// map. RouteShown is a prefix length so animation state stays on the screen
// owner while composition remains a pure function. Flag and Cross already
// carry the current animation frame (`TOWN-120`, High); the owner picks which
// frame outside this package, once per WorldMapTick call.
type WorldMapView struct {
	Background image.Image
	Ball       image.Image
	// Flag is the party's own current-position marker (`TOWN-120`, High),
	// drawn at Position. Available is the task Flag1, drawn while AtHome at
	// the hovered mission's anchor, or the selected mission's from the choice
	// until arrival (`TOWN-528`). Cross is the destination marker.
	Flag        image.Image
	Available   image.Image
	Cross       image.Image
	FlagAt      WorldMapPlace
	AvailableAt WorldMapPlace
	CrossAt     WorldMapPlace
	// MarkersOverRoute draws the mission markers after the route dots
	// instead of before them.
	MarkersOverRoute bool
	// Brief shows Missions[0]'s title and text centred on a black screen in
	// place of the map: a passage's text, which any press or Enter ends.
	Brief bool
	// CardLine is the first text line shown of the open card's text where
	// that is longer than the map is high.
	CardLine int
	// NoTownCard leaves the town card's corner empty beside the missions'
	// cards.
	NoTownCard bool
	// BriefingCard is the mission index plus one while its scroll holds travel.
	BriefingCard int
	// HideParty omits both the shield and its fallback dot.
	HideParty bool
	// Text is drawn last, over every sprite, when present.
	Text *WorldMapTextBlock
	// Cursor names the pointer's cursor while the map is up; empty keeps the
	// current one.
	Cursor string
	// PointerPicks reports that the pointer targets the nearest record and a
	// press travels to it, rather than the scroll cards choosing.
	PointerPicks bool
	// AnyKeySkips reports that every key acts as Enter does on the map.
	AnyKeySkips   bool
	Scroll        [3]image.Image
	Pressed       [3]image.Image
	Font          *rendertext.Font
	DetailFont    *rendertext.Font
	ScrollHovered bool
	Words         Words

	Missions []WorldMapMission
	// Sites are the map's places in the registry's order.
	Sites []WorldMapSite
	// Markers holds the cached markers of missions that have no scroll in
	// Missions, such as a completed mission.
	Markers  []WorldMapMarker
	CardBase int
	Hovered  int
	Selected int
	// Task is where the task flag stands while no record is hovered or
	// selected, nil for nowhere.
	Task *image.Point

	Route      []image.Point
	RouteShown int
	// Roads are the extra routes of a travel with several origins: each one
	// draws to the selected mission's Anchor with the same shown prefix.
	Roads [][]image.Point
	// Position is the party's own current-position field (`TOWN-120`/
	// `TOWN-121`, High): it changes only at travel completion, never as the
	// route reveals. AtHome reports whether Position equals the first
	// MapObject's own point — the Flag1 hover gate (`TOWN-122`, High).
	Position image.Point
	AtHome   bool
	// HideScrolls applies TOWN-122's home-only list gate to painting and hits.
	// Returning carries the destination-zero route, which has no mission row.
	HideScrolls bool
	Returning   bool
	// CrossOnly plays the selected mission's Cross with no route.
	CrossOnly   bool
	Destination image.Point

	Problem string
	Message string
}

// TownWorldMapScreen is the optional graphical replacement for the gates'
// legacy mission list. It keeps campaign and opener decisions outside pkg/ui.
type TownWorldMapScreen interface {
	AtWorldMap() bool
	WorldMapView() WorldMapView
	// WorldMapHover is the pointer of a frame and whether it moved since the
	// frame before.
	WorldMapHover(p image.Point, moved bool)
	WorldMapMove(int)
	WorldMapChoose() TownAction
	WorldMapClick(image.Point) TownAction
	// WorldMapTick advances one paint's worth of animation and route reveal,
	// and reports the arrival action once travel completes — with no second
	// click (`TOWN-121`, High).
	WorldMapTick() TownAction
}

func townWorldMapScreen(t TownScreen) (TownWorldMapScreen, bool) {
	w, ok := t.(TownWorldMapScreen)
	return w, ok && w.AtWorldMap()
}

const (
	worldMapCardW = 164
	worldMapCardH = 40
	// The scroll's pieces: a middle piece of 16 between two rolls of 12, one
	// behind the title and the rest behind the text (TEXT-328).
	worldMapRollH  = 12
	worldMapPieceH = 16
	// worldMapTextDrop lowers the title from the middle of the first middle
	// piece (TOWN-607).
	worldMapTextDrop   = 2
	worldMapCardPage   = 3
	worldMapCardStep   = 3
	worldMapBallStride = 8
)

// The town scroll stays on the right; mission scrolls fill the row from left.
func WorldMapCardRect(slot int) image.Rectangle {
	if slot < 0 {
		return image.Rect(520, 0, 640, worldMapCardH)
	}
	x := 4 + slot*(worldMapCardW+2)
	return image.Rect(x, 0, x+worldMapCardW, worldMapCardH)
}

// worldMapCardText is the wrap width of a card's lines and the rectangle that
// holds them on an unrolled card r: 150 wide from 4 right of a mission card's
// edge, 107 on the town card, from the first middle piece's end to the lower
// roll (TEXT-338).
func worldMapCardText(r image.Rectangle, index int) (wrap int, box image.Rectangle) {
	wrap = 150
	w := wrap
	if index < 0 {
		wrap, w = r.Dx(), 107
	}
	return wrap, image.Rect(r.Min.X+4, r.Min.Y+worldMapRollH+worldMapPieceH, r.Min.X+4+w, r.Max.Y-worldMapRollH)
}

// worldMapCardDetail is the lines card index shows: none while it is rolled
// up, else as much of its text from CardLine on as the map holds.
func worldMapCardDetail(v WorldMapView, index int) []string {
	font := worldMapCardFont(v)
	if font == nil || !v.Brief && (!v.ScrollHovered || v.Hovered != index) {
		return nil
	}
	return worldMapCardWindow(worldMapCardLines(v, index, font), worldMapCardFit(v, font), v.CardLine)
}

func worldMapCardFont(v WorldMapView) *rendertext.Font {
	if v.DetailFont != nil {
		return v.DetailFont
	}
	return v.Font
}

// worldMapCardLines is the whole text of card index wrapped to its width.
func worldMapCardLines(v WorldMapView, index int, font *rendertext.Font) []string {
	detail, payment := v.Words.WorldHomeDetail, 0
	width, _ := worldMapCardText(WorldMapCardRect(-1), -1)
	if index >= 0 && index < len(v.Missions) {
		m := v.Missions[index]
		detail, payment = m.Briefing, m.Payment
		width, _ = worldMapCardText(WorldMapCardRect(0), index)
		if v.Brief {
			width, payment = 480, 0
		} else if m.Problem != "" {
			detail = m.Problem
		}
	} else if detail == "" {
		detail = AuthoredWords().WorldHomeDetail
	}
	var lines []string
	for _, line := range strings.Split(strings.ReplaceAll(detail, "\r", ""), "\n") {
		if strings.TrimSpace(line) != "" {
			lines = append(lines, tooltipFlowLines(line, font, width)...)
		}
	}
	if payment > 0 {
		lines = append(lines, tooltipFlowLines(PaymentLine(v.Words, payment), font, width)...)
	}
	return lines
}

// worldMapCardFit is how many lines of font a card holds before its whole
// middle pieces pass the map's lower edge.
func worldMapCardFit(v WorldMapView, font *rendertext.Font) int {
	if v.Brief && len(v.Missions) > 0 {
		_, _, head, step := worldMapBriefLayout(v, font)
		return max(1, (480-head)/step)
	}
	return max(1, (480-worldMapCardH)/worldMapPieceH*worldMapPieceH/max(1, font.Height()))
}

// worldMapCardWindow is the fit lines from line from on, with "..." for the
// first or the last of them where more text stands beyond it.
func worldMapCardWindow(lines []string, fit, from int) []string {
	if len(lines) <= fit {
		return lines
	}
	from = min(max(from, 0), len(lines)-fit)
	shown := append([]string(nil), lines[from:from+fit]...)
	if from > 0 {
		shown[0] = "..."
	}
	if from+fit < len(lines) {
		shown[fit-1] = "..."
	}
	return shown
}

// WorldMapCardScroll is the CardLine that delta steps through the open card's
// text lead to, held within the text. False reports that no card stands open
// with a text longer than it holds.
func WorldMapCardScroll(v WorldMapView, delta int) (int, bool) {
	font := worldMapCardFont(v)
	if font == nil || !v.ScrollHovered || v.HideScrolls {
		return 0, false
	}
	last := len(worldMapCardLines(v, v.Hovered, font)) - worldMapCardFit(v, font)
	if last <= 0 {
		return 0, false
	}
	return min(max(v.CardLine+delta*worldMapCardStep, 0), last), true
}

// PaymentLine is the line that shows a mission's reward, the world map's
// card's and a tavern talk's: the reward word of words, else the authored
// one, and the sum.
func PaymentLine(words Words, payment int) string {
	label := words.WorldPayment
	if label == "" {
		label = AuthoredWords().WorldPayment
	}
	return fmt.Sprintf("%s: %d", label, payment)
}

func worldMapCardRect(v WorldMapView, index, slot int) image.Rectangle {
	r := WorldMapCardRect(slot)
	font := v.DetailFont
	if font == nil {
		font = v.Font
	}
	if font != nil {
		if n := len(worldMapCardDetail(v, index)); n > 0 {
			// Whole middle pieces of 16 pixels (TEXT-328).
			r.Max.Y += int(float64(n*font.Height())/worldMapPieceH+0.9) * worldMapPieceH
		}
	}
	return r
}

func WorldMapCardPageBase(index int) int {
	if index < 0 {
		return 0
	}
	return (index / worldMapCardPage) * worldMapCardPage
}

// worldMapCards is the mission cards that stand: missions from up to to, the
// card of mission i in slot i-base.
func worldMapCards(v WorldMapView) (base, from, to int) {
	if v.HideScrolls {
		return 0, 0, 0
	}
	base = max(0, min(v.CardBase, len(v.Missions)))
	to = min(len(v.Missions), base+worldMapCardPage)
	return base, base, to
}

// WorldMapCardAt gives cards priority over map regions. The separate town card
// is reported as -1; false means the pointer belongs to the map below them.
func WorldMapCardAt(v WorldMapView, p image.Point) (int, bool) {
	if v.HideScrolls {
		return 0, false
	}
	if !v.NoTownCard && p.In(worldMapCardRect(v, -1, -1)) {
		return -1, true
	}
	base, from, to := worldMapCards(v)
	for i := from; i < to; i++ {
		if p.In(worldMapCardRect(v, i, i-base)) {
			return i, true
		}
	}
	return 0, false
}

// WorldMapSite is one place of the map: its registry object, its rectangle and
// whether it answers the pointer.
type WorldMapSite struct {
	Object  int
	Region  image.Rectangle
	Answers bool
}

// WorldMapRegionAt is the object of the first site under p, and whether that
// site answers (TOWN-040).
func WorldMapRegionAt(v WorldMapView, p image.Point) (int, bool) {
	for _, s := range v.Sites {
		if p.In(s.Region) {
			return s.Object, s.Answers
		}
	}
	return -1, false
}

var (
	worldMapFallback = color.RGBA{R: 28, G: 38, B: 35, A: 255}
	worldMapInk      = color.RGBA{R: 43, G: 29, B: 18, A: 255}
	worldMapPaper    = color.RGBA{R: 214, G: 188, B: 129, A: 245}
	worldMapPaperHot = color.RGBA{R: 239, G: 218, B: 162, A: 255}
	worldMapBorder   = color.RGBA{R: 82, G: 54, B: 28, A: 255}
	worldMapRoute    = color.RGBA{R: 245, G: 214, B: 76, A: 255}
	worldMapMark     = color.RGBA{R: 190, G: 41, B: 31, A: 255}
)

// worldMapTaskFlag is the mission whose anchor carries the task Flag1, or -1.
// The flag is drawn only while the party stands on the first MapObject
// (`TOWN-528`). A briefing holds its own flag. Otherwise it follows the
// hovered task until a choice. A chosen task
// keeps it from the choice through the route until arrival, whatever the
// pointer does.
func worldMapTaskFlag(v WorldMapView) int {
	if !v.AtHome || v.Returning {
		return -1
	}
	i := v.Hovered
	if v.BriefingCard > 0 {
		i = v.BriefingCard - 1
	} else if v.Selected >= 0 {
		i = v.Selected
	}
	if i < 0 || i >= len(v.Missions) || !v.Missions[i].Enabled {
		return -1
	}
	return i
}

// ComposeWorldMap creates one native-size frame. It is CPU-only and therefore
// testable without an Ebitengine window or a lawful install.
func ComposeWorldMap(v WorldMapView) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, 640, 480))
	if v.Brief && len(v.Missions) > 0 {
		draw.Draw(dst, dst.Bounds(), &image.Uniform{C: color.RGBA{A: 255}}, image.Point{}, draw.Src)
		drawWorldMapBrief(dst, v)
		return dst
	}
	draw.Draw(dst, dst.Bounds(), &image.Uniform{C: worldMapFallback}, image.Point{}, draw.Src)
	if worldMapImagePresent(v.Background) {
		draw.Draw(dst, dst.Bounds(), v.Background, v.Background.Bounds().Min, draw.Src)
	}

	// Paint order follows `TOWN-120` (High): cached mission markers, route
	// stamps, the animated destination cross, the task Flag1 while at home,
	// the animated current-position flag, then scroll cards below. A map whose
	// description draws markers over the route draws them after the stamps.
	// A mission with no cached marker (never selected, or its own
	// Picture is "nothing") paints nothing here — no placeholder dot.
	if !v.MarkersOverRoute {
		drawWorldMapMarkers(dst, v)
	}

	ball, cross, dot, mark := v.Ball, v.Cross, worldMapRoute, worldMapMark
	if road := worldMapRoad(v); road.A != 0 {
		ball, cross, dot, mark = tintWorldMapPicture(v.Ball, road), tintWorldMapPicture(v.Cross, road), road, road
	}
	stampRoute := func(route []image.Point) {
		shown := v.RouteShown
		if shown < 0 {
			shown = 0
		}
		if shown > len(route) {
			shown = len(route)
		}
		for i := 0; i < shown; i += worldMapBallStride {
			stampAt(dst, ball, route[i], dot, 2)
		}
	}
	stampRoute(v.Route)
	for _, route := range v.Roads {
		stampRoute(route)
	}
	if v.MarkersOverRoute {
		drawWorldMapMarkers(dst, v)
	}
	if len(v.Route) > 0 && v.Returning && (v.Destination != v.Position || !v.AtHome) {
		placeSprite(dst, cross, v.Destination, v.CrossAt, mark, 4)
	} else if (len(v.Route) > 0 || v.CrossOnly) && v.Selected >= 0 && v.Selected < len(v.Missions) && v.Missions[v.Selected].Enabled && (v.CrossOnly || v.Missions[v.Selected].Anchor != v.Position || !v.AtHome) {
		placeSprite(dst, cross, v.Missions[v.Selected].Anchor, v.CrossAt, mark, 4)
	}
	if i := worldMapTaskFlag(v); i >= 0 {
		placeSprite(dst, v.Available, v.Missions[i].Anchor, v.AvailableAt, color.RGBA{R: 220, G: 210, B: 175, A: 255}, 3)
	} else if v.Task != nil && v.Hovered < 0 && v.Selected < 0 && v.AtHome && !v.Returning {
		placeSprite(dst, v.Available, *v.Task, v.AvailableAt, color.RGBA{R: 220, G: 210, B: 175, A: 255}, 3)
	}
	if !v.HideParty {
		placeSprite(dst, v.Flag, v.Position, v.FlagAt, color.RGBA{R: 242, G: 235, B: 211, A: 255}, 4)
	}

	words := v.Words
	authored := AuthoredWords()
	if words.WorldHomeTitle == "" {
		words.WorldHomeTitle = authored.WorldHomeTitle
	}
	if words.WorldHomeDetail == "" {
		words.WorldHomeDetail = authored.WorldHomeDetail
	}
	if words.WorldPayment == "" {
		words.WorldPayment = authored.WorldPayment
	}
	if !v.HideScrolls && !v.NoTownCard {
		drawWorldMapCard(dst, v, -1, -1, words.WorldHomeTitle, words.WorldHomeDetail, 0)
	}
	base, from, to := worldMapCards(v)
	for i := from; i < to; i++ {
		m := v.Missions[i]
		detail := m.Briefing
		if m.Problem != "" {
			detail = m.Problem
		}
		drawWorldMapCard(dst, v, i, i-base, m.Title, detail, m.Payment)
	}
	drawWorldMapText(dst, v.Text)
	if v.Problem != "" {
		drawWorldMapLine(dst, v.Font, v.Problem, 12, 454, color.RGBA{R: 255, G: 220, B: 190, A: 255}, 102)
	} else if v.Message != "" {
		drawWorldMapLine(dst, v.Font, v.Message, 12, 454, color.RGBA{R: 255, G: 245, B: 210, A: 255}, 102)
	}
	return dst
}

// WorldMapTitleFits reports whether a mission card shows the whole of title,
// given in the install's alphabet, under font: drawWorldMapCard starts it no
// further left than 8 pixels in and clips it 7 pixels short of the right edge.
func WorldMapTitleFits(font *rendertext.Font, title string) bool {
	if font == nil {
		return true
	}
	w, _ := font.Measure(strings.TrimSpace(title))
	return w <= worldMapCardW-15
}

func drawWorldMapCard(dst *image.RGBA, v WorldMapView, index, slot int, title, _ string, _ int) {
	r := worldMapCardRect(v, index, slot)
	top, paper, bottom := v.Scroll[0], v.Scroll[1], v.Scroll[2]
	if index < 0 {
		top, paper, bottom = v.Pressed[0], v.Pressed[2], v.Pressed[1]
	}
	if worldMapImagePresent(top) && worldMapImagePresent(paper) && worldMapImagePresent(bottom) {
		drawFrame(dst, frameSpec{Kind: frameScroll, Rect: r, Scroll: [3]image.Image{top, paper, bottom}})
	} else {
		s := panelFrame(r, worldMapPaper, worldMapBorder)
		s.Width = 2
		drawFrame(dst, s)
	}
	clipped := dst.SubImage(r).(*image.RGBA)
	if v.Font != nil {
		// The mission title files end in a line break; measuring it would put
		// the visible ink left of the scroll's centre.
		title = strings.TrimSpace(title)
		w, _ := v.Font.Measure(title)
		v.Font.Draw(clipped, title, max(r.Min.X+8, r.Min.X+(r.Dx()-w)/2), r.Min.Y+worldMapRollH+worldMapPieceH/2+worldMapTextDrop-v.Font.Height()/2, worldMapInk)
	}
	font := v.DetailFont
	if font == nil {
		font = v.Font
	}
	if font != nil {
		lines := worldMapCardDetail(v, index)
		_, box := worldMapCardText(r, index)
		y := box.Min.Y + (box.Dy()-len(lines)*font.Height())/2 - 1
		for i, line := range lines {
			w, _ := font.Measure(line)
			font.Draw(clipped, line, box.Min.X+box.Dx()/2-w/2, y+i*font.Height(), worldMapInk)
		}
	}
}

func drawWorldMapLine(dst *image.RGBA, font *rendertext.Font, s string, x, y int, c color.RGBA, maxBytes int) {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", " "), "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	if maxBytes > 0 && len(s) > maxBytes {
		s = s[:maxBytes]
	}
	if font != nil {
		font.Draw(dst, s, x, y, c)
	}
}

func stampAt(dst *image.RGBA, pic image.Image, p image.Point, fallback color.RGBA, radius int) {
	if worldMapImagePresent(pic) {
		copyCentred(dst, pic, p)
		return
	}
	for y := -radius; y <= radius; y++ {
		for x := -radius; x <= radius; x++ {
			if x*x+y*y <= radius*radius {
				dst.SetRGBA(p.X+x, p.Y+y, fallback)
			}
		}
	}
}

// worldMapRoad is the colour of the road the view draws: the selected
// record's Road; the homeward road is the main party's, zero.
func worldMapRoad(v WorldMapView) color.RGBA {
	if v.Returning || v.Selected < 0 || v.Selected >= len(v.Missions) {
		return color.RGBA{}
	}
	return v.Missions[v.Selected].Road
}

// tintWorldMapPicture is pic drawn in c: each pixel keeps its alpha and
// takes c scaled by its luminance over the picture's brightest, so the
// brightest pixel draws c itself. An absent picture stays absent and its
// fallback dot draws c.
func tintWorldMapPicture(pic image.Image, c color.RGBA) image.Image {
	if !worldMapImagePresent(pic) {
		return pic
	}
	b := pic.Bounds()
	out := image.NewNRGBA(b)
	lum := make([]uint32, b.Dx()*b.Dy())
	top := uint32(0)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			n := color.NRGBAModel.Convert(pic.At(x, y)).(color.NRGBA)
			if n.A == 0 {
				continue
			}
			l := (299*uint32(n.R) + 587*uint32(n.G) + 114*uint32(n.B)) / 1000
			lum[(y-b.Min.Y)*b.Dx()+x-b.Min.X] = l
			top = max(top, l)
			out.SetNRGBA(x, y, color.NRGBA{A: n.A})
		}
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			n := out.NRGBAAt(x, y)
			if n.A == 0 {
				continue
			}
			l, t := lum[(y-b.Min.Y)*b.Dx()+x-b.Min.X], top
			if t == 0 {
				// A wholly black picture draws c.
				l, t = 1, 1
			}
			out.SetNRGBA(x, y, color.NRGBA{R: uint8(uint32(c.R) * l / t), G: uint8(uint32(c.G) * l / t), B: uint8(uint32(c.B) * l / t), A: n.A})
		}
	}
	return out
}

// placeSprite draws pic at p by place. With no picture the fallback dot stays
// centred on p.
func placeSprite(dst *image.RGBA, pic image.Image, p image.Point, place WorldMapPlace, fallback color.RGBA, radius int) {
	if !worldMapImagePresent(pic) || !place.TopLeft {
		stampAt(dst, pic, p, fallback, radius)
		return
	}
	b := pic.Bounds()
	at := p.Add(place.Offset)
	draw.Draw(dst, b.Add(at.Sub(b.Min)), pic, b.Min, draw.Over)
}

// drawWorldMapMarkers draws every enabled mission's marker, then the cached
// markers of missions without a scroll.
func drawWorldMapMarkers(dst *image.RGBA, v WorldMapView) {
	for _, m := range v.Missions {
		if !m.Enabled || !worldMapImagePresent(m.Marker) {
			continue
		}
		if m.MarkerAt.TopLeft {
			placeSprite(dst, m.Marker, m.Anchor, m.MarkerAt, worldMapMark, 0)
			continue
		}
		drawMarker(dst, m.Marker, m.Anchor)
	}
	for _, m := range v.Markers {
		placeSprite(dst, m.Picture, m.At, WorldMapPlace{TopLeft: true}, worldMapMark, 0)
	}
}

// drawWorldMapText draws a map's text block: the name, then each line, each
// centred on its x by half its measured width (R2-ENGINE-1653).
func drawWorldMapText(dst *image.RGBA, t *WorldMapTextBlock) {
	if t == nil {
		return
	}
	if t.NameFont != nil && t.Name != "" {
		w, _ := t.NameFont.Measure(t.Name)
		t.NameFont.Draw(dst, t.Name, t.NameAt.X-w/2, t.NameAt.Y, t.NameInk)
	}
	for i, line := range WorldMapTextLines(t) {
		w, _ := t.LineFont.Measure(line)
		t.LineFont.DrawRamp(dst, line, t.LinesAt.X-w/2, t.LinesAt.Y+i*t.LineStep, t.LineRamp)
	}
}

// drawMarker places a marker picture. A picture that covers the whole map is
// an overlay and keeps its own coordinates; the shipped registries carry only
// such pictures and no `PictureOffset` (`TOWN-042`). A smaller picture is
// centred on its mission point.
func drawMarker(dst *image.RGBA, src image.Image, anchor image.Point) {
	if dst == nil || !worldMapImagePresent(src) {
		return
	}
	b := src.Bounds()
	if b.Dx() >= dst.Bounds().Dx() && b.Dy() >= dst.Bounds().Dy() {
		draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Over)
		return
	}
	copyCentred(dst, src, anchor)
}

func copyCentred(dst *image.RGBA, src image.Image, p image.Point) {
	if dst == nil || !worldMapImagePresent(src) {
		return
	}
	b := src.Bounds()
	at := image.Pt(p.X-b.Dx()/2, p.Y-b.Dy()/2)
	draw.Draw(dst, b.Add(at.Sub(b.Min)), src, b.Min, draw.Over)
}

// worldMapImagePresent treats a nil pointer stored in image.Image as absent.
// The adapter normalises its own pointers before producing a view; this guard
// also protects the compositor from optional implementations supplied through
// another TownWorldMapScreen.
func worldMapImagePresent(pic image.Image) bool {
	if pic == nil {
		return false
	}
	v := reflect.ValueOf(pic)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return !v.IsNil()
	default:
		return true
	}
}

func worldMapBriefLayout(v WorldMapView, font *rendertext.Font) (title *rendertext.Font, name string, head, step int) {
	title, name = v.Font, strings.TrimSpace(v.Missions[0].Title)
	if title == nil {
		title = font
	}
	_, th := title.Measure(name)
	return title, name, th + 12, font.Height() + 4
}

func drawWorldMapBrief(dst *image.RGBA, v WorldMapView) {
	font := worldMapCardFont(v)
	if font == nil {
		return
	}
	title, name, head, step := worldMapBriefLayout(v, font)
	lines := worldMapCardDetail(v, 0)
	ink := color.RGBA{R: 255, G: 245, B: 210, A: 255}
	b := dst.Bounds()
	y := b.Min.Y + (b.Dy()-(head+len(lines)*step))/2
	if name != "" {
		w, _ := title.Measure(name)
		title.Draw(dst, name, b.Min.X+(b.Dx()-w)/2, y, ink)
	}
	y += head
	for i, line := range lines {
		w, _ := font.Measure(line)
		font.Draw(dst, line, b.Min.X+(b.Dx()-w)/2, y+i*step, ink)
	}
}
