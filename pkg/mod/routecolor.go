package mod

import (
	"image/color"
	"slices"
)

// RouteColor is one colour of the world map's road palette: the name a
// mission row's route_color gives and the colour the road takes.
type RouteColor struct {
	Name  string
	Color color.RGBA
}

// RouteColorRoad names the install's own road: its Ball picture as drawn.
const RouteColorRoad = "road"

// RouteColors is the palette a row's route_color names, in the order the
// docs and the mod window list it. The road's zero colour draws the install's
// own Ball; every other colour tints it. A companion's party takes one of the
// tinting colours by its key (CompanionRouteColor).
var RouteColors = []RouteColor{
	{RouteColorRoad, color.RGBA{}},
	{"red", color.RGBA{R: 232, G: 48, B: 40, A: 255}},
	{"blue", color.RGBA{R: 48, G: 104, B: 240, A: 255}},
	{"green", color.RGBA{R: 40, G: 184, B: 64, A: 255}},
	{"cyan", color.RGBA{R: 40, G: 204, B: 224, A: 255}},
	{"violet", color.RGBA{R: 152, G: 72, B: 232, A: 255}},
	{"orange", color.RGBA{R: 248, G: 140, B: 24, A: 255}},
	{"white", color.RGBA{R: 250, G: 250, B: 250, A: 255}},
	{"magenta", color.RGBA{R: 232, G: 56, B: 192, A: 255}},
}

// RouteColorNames are the palette's names in order.
func RouteColorNames() []string {
	out := make([]string, len(RouteColors))
	for i, c := range RouteColors {
		out[i] = c.Name
	}
	return out
}

// RouteColorNamed is the palette colour name gives.
func RouteColorNamed(name string) (color.RGBA, bool) {
	i := slices.IndexFunc(RouteColors, func(c RouteColor) bool { return c.Name == name })
	if i < 0 {
		return color.RGBA{}, false
	}
	return RouteColors[i].Color, true
}

// CompanionRouteColor is the road colour of the party walker names (Walker):
// zero for the main party, else the tinting colour its key's 32-bit FNV-1a
// hash selects, so one party keeps one colour in every mission and save.
func CompanionRouteColor(walker string) color.RGBA {
	if walker == PartyMain || walker == "" {
		return color.RGBA{}
	}
	h := uint32(2166136261)
	for i := 0; i < len(walker); i++ {
		h ^= uint32(walker[i])
		h *= 16777619
	}
	tints := RouteColors[1:]
	return tints[h%uint32(len(tints))].Color
}

// RoadColor is the colour of the road to the mission m declares: its
// route_color, else its party's (CompanionRouteColor).
func (m Mission) RoadColor() color.RGBA {
	if c, ok := RouteColorNamed(m.RouteColor); ok && m.RouteColor != "" {
		return c
	}
	return CompanionRouteColor(m.Walker())
}
