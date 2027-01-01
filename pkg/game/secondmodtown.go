package game

import (
	"cmp"
	"image"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// kaargTown is the town a party stands in where no other answer is known.
const kaargTown = 2

// currentModTown is the town of a mod a saved party stands in or entered its
// mission from. Its number belongs to the mods of that day, so the mod and the
// key say which town it is.
type currentModTown struct {
	Mod, Key string
	// Near is the game's own town nearest to it when the game was saved: the
	// party's place without the mod.
	Near int
}

// offCatalogTown reports a town the game's catalogue does not hold, a mod's.
func offCatalogTown(l currentSecondLocation) bool {
	return l.Kind == placeTown && secondCatalogAt(l) < 0
}

// standIn is the town of the game that stands for m: Near, and Kaarg where
// nothing names a town of the game.
func (m *currentModTown) standIn() currentSecondLocation {
	if m != nil && secondCatalogAt(currentSecondLocation{placeTown, m.Near}) >= 0 {
		return currentSecondLocation{placeTown, m.Near}
	}
	return currentSecondLocation{placeTown, kaargTown}
}

// tailPlaces are the places the campaign tail of a file holds, those of the
// game's catalogue alone, and the ordinal of the current one in that list. A
// mod's town has its stand-in there, and a mod's mission the first place, as
// any place without a match (R2-SESSION-032). An original walks to the ordinal
// without a bound (R2-SESSION-576), so the list of a campaign with places is
// never empty.
func (c *currentSecondCampaign) tailPlaces() (places []currentSecondLocation, current int) {
	for _, l := range c.Available {
		if secondCatalogAt(l) >= 0 {
			places = append(places, l)
		}
	}
	at := c.Current
	if offCatalogTown(at) {
		at = c.ModTown.standIn()
	}
	if at != c.Current || len(places) == 0 && len(c.Available) != 0 {
		if stand := c.ModTown.standIn(); !slices.Contains(places, stand) {
			places = append(places, stand)
		}
	}
	return places, max(0, slices.Index(places, at))
}

// modTown is what a SAVE states of the mod's town the party stands in or
// entered its mission from, nil for a town of the game. A campaign no book is
// bound to states it as it was loaded.
func (c *secondCampaign) modTown() *currentModTown {
	at := c.current
	if at.kind != placeTown {
		at = c.entryTown
	}
	if !offCatalogTown(currentSecondLocation{at.kind, at.id}) {
		return nil
	}
	e, ok := c.towns.entries().Town(at.id)
	if !ok || c.towns.added[at.id] == "" {
		return c.savedTown
	}
	return &currentModTown{Mod: c.towns.added[at.id], Key: e.Key, Near: c.nearestTown(e)}
}

// nearestTown is the open town of the game whose point on the world map is
// nearest to that of e, the lower number of two as near, and Kaarg where none
// is open.
func (c *secondCampaign) nearestTown(e town.Entry) int {
	b := worldMapEntryBuilder{assets: &worldMapAssets{desc: secondWorldMap()}, in: &InstallResources{Campaign: resolved(Campaign{Towns: c.towns}, nil)}}
	from := b.placePoint(secondTown(e.ID))
	for _, places := range [][]partyPlace{c.destinations(), c.available} {
		near, least := 0, 0
		for _, l := range places {
			if l.kind != placeTown || offCatalogTown(currentSecondLocation{l.kind, l.id}) {
				continue
			}
			at := b.placePoint(l)
			if !at.Enabled || !from.Enabled {
				continue
			}
			if d := squaredDistance(at.Anchor, from.Anchor); near == 0 || d < least || d == least && l.id < near {
				near, least = l.id, d
			}
		}
		if near != 0 {
			return near
		}
	}
	return kaargTown
}

func squaredDistance(a, b image.Point) int {
	d := a.Sub(b)
	return d.X*d.X + d.Y*d.Y
}

// settlePlaces is the one step of a LOAD that settles the places of a bank
// campaign over the book and the missions of the active mods. The list keeps
// the game's places and the missions of mods: under changed mods it loses each
// mission no row declares, so the next save fits SAV again. A current or entry
// town of a mod takes the number it has now; one that is gone becomes its
// stand-in, which the rows name. The list takes the stand-in the party stands
// in; the entry town enters it when the mission is left (returnFrom). The
// places l of the characters follow by the same answer, and who stood in
// another town that is gone stands in the stand-in.
func (c *secondCampaign) settlePlaces(b *townBook, missions mod.MissionData, changed bool, l characterLocations) (dropped []int, moved []ui.ModMismatchRow, settled characterLocations) {
	if c == nil {
		return nil, nil, l
	}
	c.bindRows(b)
	c.available = slices.DeleteFunc(c.available, func(l partyPlace) bool {
		switch {
		case secondCatalogAt(currentSecondLocation{l.kind, l.id}) >= 0:
			return false
		case l.kind != placeMission:
			return true
		}
		gone := changed && newMissionIdentity(l.id, nil, missions).row() == nil
		if gone {
			dropped = append(dropped, l.id)
		}
		return gone
	})
	from, to := 0, 0
	for _, at := range []*partyPlace{&c.current, &c.entryTown} {
		if !offCatalogTown(currentSecondLocation{at.kind, at.id}) {
			continue
		}
		from = at.id
		if id, held := c.towns.addedTown(c.savedTown); held {
			at.id, to = id, id
			continue
		}
		what := strconv.Itoa(at.id)
		if c.savedTown != nil {
			what = cmp.Or(c.savedTown.Key, what)
		}
		to = c.savedTown.standIn().ID
		at.id = to
		moved = append(moved, ui.ModMismatchRow{Kind: ui.ModMismatchTownMoved, What: what, Current: strconv.Itoa(at.id)})
		if at == &c.current {
			c.room = secondTownSquare
			if !c.has(*at) {
				c.available = append(c.available, *at)
			}
		}
	}
	settled = l.inTown(func(id int) bool {
		return !offCatalogTown(currentSecondLocation{placeTown, id}) || c.towns.addsTown(id)
	}, from, to, c.savedTown.standIn().ID)
	c.savedTown = nil
	return dropped, moved, settled
}

// nameStandIn gives the rows of a mod's town that is gone the world map's name
// of the town the party stands in now, in place of its number. A town whose
// name the install does not hold keeps the number.
func (src *originalSource) nameStandIn(in originalInstall) {
	if src.campaign.town.bankCampaign() == nil || in.archives == nil {
		return
	}
	install := &InstallResources{Archives: in.archives, Campaign: resolved(src.campaign.town.camp, nil)}
	for i, row := range src.mods.dropped {
		id, err := strconv.Atoi(row.Current)
		if row.Kind != ui.ModMismatchTownMoved || err != nil {
			continue
		}
		a := &worldMapAssets{desc: WorldMapDescriptionFor(install.profile()), reads: map[string]int{}}
		name, _ := a.worldMapRecordText(install, strconv.Itoa(placeTown), id)
		src.mods.dropped[i].Current = cmp.Or(strings.TrimSpace(asciiLabel([]byte(name), in.selector)), row.Current)
	}
}
