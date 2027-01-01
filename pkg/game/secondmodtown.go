package game

import (
	"cmp"
	"image"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/modui"
	"againrom/pkg/sim"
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

// passTowns binds c, which stands on mission n, to book b and marks as won the
// missions that open and close towns in b and that the campaign has passed by
// then: those before where n plays, and that place itself. before is where the
// campaign stands when a mission plays, nil each at its own number.
func (c *secondCampaign) passTowns(b *townBook, n int, before func(n int) int) {
	c.bindRows(b)
	if before == nil {
		before = func(n int) int { return n }
	}
	at := before(n)
	for _, e := range c.towns.entries().All() {
		for _, won := range []int{e.OpensAfter, e.ClosesAfter} {
			if won != 0 && won != n && (won == at || before(won) < at) {
				sim.SetScenario(&c.bank, int64(896+won), 1)
			}
		}
	}
}

// addedTownWarnings warns of each town a mod adds that the party may miss or
// find empty: one on the point of another place of the map, where the party
// enters the first of the two, and one with no row and no button of any mod.
func (f *FrontEnd) addedTownWarnings(d mod.TownData, views []modui.Entry) (warnings mod.Warnings) {
	book := f.Campaign.Value().Towns
	for _, e := range book.addedTowns() {
		if e.Closed {
			continue
		}
		src := d.First()
		for _, r := range d.Records {
			if r.Entry.ID == e.ID && r.Mod == book.added[e.ID] {
				src = r.Source
				src.Line = r.LineOf("map-point")
				break
			}
		}
		for _, other := range f.placesAt(e) {
			name, id := secondLocationName(other), "editor.mod.warn.townpoint"
			if other.kind == placeTown {
				id = "editor.mod.warn.townontown"
			}
			log := src.Errorf("town %d stands on the point of %s. Where both are on the map the party enters one of them alone. Move map-point.", e.ID, name)
			warnings = append(warnings, mod.Refuse(id, log, e.ID, other.id))
		}
		here := func(r town.OfferRow) bool { return r.Town == e.ID || r.Town == 0 && !book.gameRow(r) }
		if slices.ContainsFunc(book.catalog.Offers, here) || slices.ContainsFunc(book.goods, here) ||
			slices.ContainsFunc(book.hireRows(), func(r town.OfferRow) bool { return r.Terms.Town.N == e.ID }) ||
			slices.ContainsFunc(views, func(v modui.Entry) bool { return v.Place == "town" && (v.Town == "" || v.Town == e.Key) }) {
			continue
		}
		log := src.Errorf("town %d is empty: no [[inn]], [[shop]] or [[hire]] row and no ui.entry of a mod is in it", e.ID)
		warnings = append(warnings, mod.Refuse("editor.mod.warn.townempty", log, e.ID))
	}
	return warnings
}

// placesAt are the other places of the world map at the point of the mod's
// town e: the game's, as the mods move them, and the mods' own.
func (f *FrontEnd) placesAt(e town.Entry) (out []partyPlace) {
	b, own := worldMapEntryBuilder{assets: &worldMapAssets{desc: secondWorldMap()}, in: &f.InstallResources}, secondTown(e.ID)
	var places []partyPlace
	add := func(p partyPlace) {
		if p != own && !slices.Contains(places, p) {
			places = append(places, p)
		}
	}
	for _, r := range secondCatalog() {
		add(partyPlace{r.Kind, r.ID})
	}
	for _, t := range f.Campaign.Value().Towns.addedTowns() {
		add(secondTown(t.ID))
	}
	for _, m := range tableMissions(f.Table).Missions {
		if !m.Off {
			add(secondMission(m.Number))
		}
	}
	from, books := b.placePoint(own).Anchor, f.Campaign.Value().Towns.entries()
	for _, p := range places {
		if other, ok := books.Town(p.id); ok && p.kind == placeTown && neverTogether(e, other) {
			continue
		}
		at := b.placePoint(p)
		if p.kind == placeMission {
			at = b.record(worldMapEntry{place: p, point: "catalog"})
		}
		if at.Enabled && at.Anchor == from {
			out = append(out, p)
		}
	}
	return out
}

// neverTogether reports two towns the map never shows at once: one is closed
// from the start, or closes with the win that opens the other.
func neverTogether(a, b town.Entry) bool {
	follows := func(a, b town.Entry) bool { return a.ClosesAfter != 0 && a.ClosesAfter == townOpener(b) }
	return a.Closed || b.Closed || follows(a, b) || follows(b, a)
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

// nameStandIn gives the rows of a town that is gone the name of the town the
// party stands in now, in place of its number and without the full stop a name
// may end with: the world map's name in the second game, the catalogue's in the
// first, both in the install's alphabet. A town without a name keeps the number.
func (src *originalSource) nameStandIn(in originalInstall) {
	t := src.campaign.town
	if t == nil {
		return
	}
	nameOf := func(id int) string {
		for _, e := range t.camp.Towns.chapterTowns() {
			if e.ID == id {
				return e.Name
			}
		}
		return ""
	}
	if t.bankCampaign() != nil {
		if in.archives == nil {
			return
		}
		install := &InstallResources{Archives: in.archives, Campaign: resolved(t.camp, nil)}
		nameOf = func(id int) string {
			a := &worldMapAssets{desc: WorldMapDescriptionFor(install.profile()), reads: map[string]int{}}
			name, _ := a.worldMapRecordText(install, strconv.Itoa(placeTown), id)
			return name
		}
	}
	for i, row := range src.mods.dropped {
		id, err := strconv.Atoi(row.Current)
		if row.Kind != ui.ModMismatchTownMoved || err != nil {
			continue
		}
		name := strings.TrimSpace(asciiLabel([]byte(nameOf(id)), in.selector))
		src.mods.dropped[i].Current = cmp.Or(strings.TrimRight(name, "."), row.Current)
	}
}
