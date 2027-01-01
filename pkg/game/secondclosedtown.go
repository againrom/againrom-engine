package game

import (
	"slices"
	"strconv"

	"againrom/pkg/mod"
	"againrom/pkg/town"
)

// townOpener is the mission whose win opens e, a town of the second game: of
// the game by its departure, of a mod by its row.
func townOpener(e town.Entry) int {
	for _, d := range secondDepartures {
		if slices.ContainsFunc(d.exits, func(x secondDepartureExit) bool { return x.target == secondTown(e.ID) }) {
			return d.from
		}
	}
	return e.OpensAfter
}

// closesTooSoon reports that e closes by the win that opens it or by one the
// campaign has before. before is where it stands when a mission plays, nil each
// at its own number.
func closesTooSoon(e town.Entry, before func(n int) int) bool {
	opens, closes := townOpener(e), e.ClosesAfter
	if opens == 0 || closes == 0 {
		return false
	}
	first, _ := playSpan(opens, before)
	_, last := playSpan(closes, before)
	return opens == closes || last < first
}

// playSpan is when mission n can be won, counted by the main missions: a main
// one at its own number, any other job of the game in the stretch that leads to
// its main mission, and a mission of a mod in the one after where it stands.
func playSpan(n int, before func(n int) int) (first, last int) {
	at := n
	if before != nil {
		at = before(n)
	}
	switch main := n - n%mainMissionStride; {
	case secondCatalogAt(currentSecondLocation{placeMission, n}) < 0:
		return at, at + mainMissionStride
	case main == n:
		return n, n
	default:
		return main - mainMissionStride + 1, main
	}
}

// lineOfTown is the line where mod id states one of keys of town n last, and
// named where it states none.
func lineOfTown(d mod.TownData, id string, n int, named mod.Source, keys ...string) mod.Source {
	for _, r := range slices.Backward(d.Records) {
		if r.Entry.ID != n || id != "" && r.Mod != id {
			continue
		}
		for _, key := range keys {
			if i := slices.IndexFunc(r.Fields, func(f mod.PatchField) bool { return f.Name == key }); i >= 0 {
				named = r.Source
				named.Line = r.Fields[i].Line
				return named
			}
		}
	}
	return named
}

// shutAt answers whether a town the mods close is off the map at a stage of the
// campaign (innVisits).
func (b *townBook) shutAt(before func(n int) int) func(id, stage int) bool {
	if !b.closesTowns() {
		return func(int, int) bool { return false }
	}
	visits := innVisits(b, before)
	return func(id, stage int) bool {
		return b.closes(id) && !slices.ContainsFunc(visits, func(v innState) bool { return v.town == id && v.stage == stage })
	}
}

// checkCampaignEnds plays the second campaign of d without its maps, where a
// row closes a town or moves a main job, and refuses one that cannot be
// finished by every starting hero. Where the maps move the stage themselves it
// can only warn.
func (f *FrontEnd) checkCampaignEnds(d mod.TownData) (mod.Warnings, error) {
	c := f.Campaign.Value()
	book := c.Towns
	if !book.hasBank() || !book.closesTowns() && !slices.ContainsFunc(d.Offers, movesMainJob) {
		return nil, nil
	}
	missions := tableMissions(f.Table)
	for _, n := range secondNewGames() {
		hero := n.offerState().audience.hero
		n.bindRows(book)
		n.offers, n.hire = walkedRows(n.offerRows()), nil
		camp := c.forHero(hero)
		reach := secondEngineReachFrom(n, func(m int) []partyPlace {
			_, exits := camp.modExits(m, missions, hero)
			return exits
		}, true)
		if n.ended() {
			continue
		}
		err := book.lostMain(n, reach, d)
		if f.mapsMoveStages() {
			return mod.Warnings{err}, nil
		}
		return nil, err
	}
	return nil, nil
}

// mainMission reports a main mission of the second game.
func mainMission(n int) bool {
	return n%mainMissionStride == 0 && secondCatalogAt(currentSecondLocation{placeMission, n}) >= 0
}

// movesMainJob reports a row that says in which town a main mission is given.
func movesMainJob(r mod.OfferRecord) bool {
	return r.Table == town.InnTable && !r.Off && mainMission(r.Row.Topic) &&
		slices.ContainsFunc(r.Fields, func(f mod.PatchField) bool { return f.Name == "town" })
}

// walkedRows are rows with what the walk cannot know taken as met: globals,
// companions and the cells of the bank below the wins.
func walkedRows(rows []town.OfferRow) []town.OfferRow {
	rows = slices.Clone(rows)
	script := func(slot int) bool { return slot < 896 }
	for i := range rows {
		r := &rows[i]
		r.When = slices.DeleteFunc(slices.Clone(r.When), liveOfferCondition)
		r.Nonzero = slices.DeleteFunc(slices.Clone(r.Nonzero), script)
		r.One = slices.DeleteFunc(slices.Clone(r.One), script)
		if slices.ContainsFunc(r.Any, script) {
			r.Any = nil
		}
	}
	return rows
}

// lostMain refuses at its line the town or the row by which the walk c, which
// reached the missions reach, stopped before the end, and says the row to write.
func (b *townBook) lostMain(c *secondCampaign, reach map[int]bool, d mod.TownData) error {
	n := 0
	for _, l := range secondCatalog() {
		if l.Kind == placeMission && mainMission(l.ID) && !reach[l.ID] && (n == 0 || l.ID < n) {
			n = l.ID
		}
	}
	var row town.OfferRow
	for _, r := range b.offerRows() {
		if r.Kind == town.OfferMission && r.Topic == n && (row.Topic == 0 || b.closes(r.Town) && !b.closes(row.Town)) {
			row = r
		}
	}
	id, to := row.Town, "N"
	for _, e := range b.entries().All() {
		if id == 0 && c.closed(secondTown(e.ID)) {
			id = e.ID
		}
	}
	for _, l := range c.destinations() {
		if l.kind == placeTown && l.id != chapterTown && l.id != id && !c.closed(l) {
			to = strconv.Itoa(l.id)
			break
		}
	}
	src := d.First()
	for _, r := range d.Offers {
		if r.Table == town.InnTable && r.Row.Topic == n && (row.Topic == 0 || r.Row.NPC == row.NPC) {
			src = r.Source
			src.Line = mod.RowHead{Line: r.Line, Fields: r.Fields}.FieldLine("town")
		}
	}
	e, _ := b.entries().Town(id)
	if c.closed(secondTown(id)) {
		src = lineOfTown(d, "", id, src, "closes-after", mod.OffField)
	}
	const write = "Put that row in another town: [[inn]] topic = %d, npc = %d, town = %s"
	switch {
	case row.Topic == 0 || id == 0:
		return mod.Refuse("editor.towns.err.mainnone", src.Errorf("the campaign cannot be finished: no [[inn]] row gives main mission %d when its turn comes", n), n)
	case e.Closed:
		return mod.Refuse("editor.towns.err.mainclosed", src.Errorf("town %d is closed, and main mission %d is given only there (npc %d, topic %d). "+write,
			id, n, row.NPC, n, n, row.NPC, to), id, n, row.NPC, n, n, row.NPC, to)
	case c.closed(secondTown(id)):
		return mod.Refuse("editor.towns.err.mainafter", src.Errorf("town %d closes after mission %d, and main mission %d is given only there (npc %d, topic %d). "+write,
			id, e.ClosesAfter, n, row.NPC, n, n, row.NPC, to), id, e.ClosesAfter, n, row.NPC, n, n, row.NPC, to)
	}
	return mod.Refuse("editor.towns.err.mainunopen", src.Errorf("town %d does not give main mission %d when its turn comes, and it is given only there (npc %d, topic %d). "+write,
		id, n, row.NPC, n, n, row.NPC, to), id, n, row.NPC, n, n, row.NPC, to)
}
