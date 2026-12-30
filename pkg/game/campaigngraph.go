package game

import (
	"bytes"
	"cmp"
	"maps"
	"slices"
	"strings"

	"againrom/pkg/herokind"
	"againrom/pkg/mod"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// campaignFlow is a campaign and the mod missions it runs with, as the
// install or one admitted fork holds them, and the graph built of them once
// W asked for it.
type campaignFlow struct {
	campaign Campaign
	missions mod.MissionData
	graph    *ui.CampaignGraphPage
	// in is what the fork reads its world map's texts from; nil for the
	// install's own flow.
	in *InstallResources
}

// newCampaignFlow is the one constructor of a campaign flow.
func newCampaignFlow(c Campaign, missions mod.MissionData) *campaignFlow {
	return &campaignFlow{campaign: c, missions: missions}
}

// worldMapEntries is the world-map record builder of the flow: its campaign's
// map records, or the registry its install serves, over its mission rows.
func (flow *campaignFlow) worldMapEntries() worldMapEntryBuilder {
	c, d := flow.campaign, flow.missions
	assets := &worldMapAssets{desc: WorldMapDescriptionFor(flow.in.profile())}
	if c.worldMap != nil {
		assets.data = c.worldMap.data
	} else if c.BankMissions == 0 && flow.in != nil && flow.in.Archives != nil && flow.in.Archives.Containers != nil {
		assets.data = readWorldMapCatalog(flow.in.Archives.Containers).data
	}
	return worldMapEntryBuilder{assets: assets, rows: &d}
}

// The columns of the campaign graph: the films, then the columns every area
// and every loose mission stand in, the first being the start's.
const (
	graphFilmColumn = iota
	graphFirstColumn
)

// filmShelf is the films of a movie directory the game finds to play, in
// the order it plays them; CutsceneBank.Films is the game's.
type filmShelf func(directory string) []string

// campaignGraph builds a campaign as a graph: the walk of the campaign makes
// the nodes and the arrows, the start's and each mission's films are added,
// and levels places them by tens.
type campaignGraph struct {
	stock    Campaign // the install's campaign, which says what a mod adds
	c        Campaign
	row      graphRow // where the campaign's nodes and arrows come from
	missions mod.MissionData
	page     ui.CampaignGraphPage
	mission  map[int]int            // the node of a mission, by its number
	town     map[int]int            // the node of a chapter's town
	film     map[int]int            // the film node of the start's or a mission's node
	edges    map[[2]int]int         // a drawn arrow's place in the page, by its two nodes
	routeAt  map[[2]int]int         // a route's place in the page, by its two nodes
	routes   []ui.CampaignGraphEdge // the campaign's links, as the page's routes
	plays    []heroPlay             // the campaign as each starting hero plays it
	walked   map[graphWalk]bool
	laid     map[int]bool                    // the chapters whose town has its hand-outs
	told     map[int]bool                    // the chapters whose town offers its mission itself
	queue    []int                           // the chapters reached and not laid, in that order
	base     map[town.OfferKey]town.OfferRow // the install's offer rows, layer 0
	rows     []town.OfferRow                 // the campaign's offer rows: the merged ones, else layer 0
	points   worldMapEntryBuilder            // where a mission's world-map point is read
}

// heroPlay is the campaign as the starting heroes given play it.
type heroPlay struct {
	kind   herokind.Kind
	c      Campaign
	heroes ui.HeroAudience
}

// graphWalk is a win follow has drawn: play's win of mission n, with the main
// mission the campaign stands on, the chapter of the town n was taken in, and
// whether the town is open.
type graphWalk struct {
	play, n, stands, home int
	open                  bool
}

// The graph splits guests in toTown. The map needs their separate wins too.
func heroPlays(c Campaign, splitGuests bool) []heroPlay {
	if len(c.Links) == 0 && !splitGuests {
		return []heroPlay{{c: c, heroes: ui.EveryHero}}
	}
	var out []heroPlay
	for _, k := range herokind.PictureOrder {
		out = append(out, heroPlay{kind: k, c: c.forHero(k), heroes: ui.HeroOf(k.Mage(), k.Female())})
	}
	return out
}

// campaignGraphOf is campaign c with the mod missions it runs with as a
// graph; stock is the install's campaign and films the game's film lookup,
// nil for none. What follows a win is read from what the game reads: the
// campaign's walk of a win (winRoute), whether the win moves the town
// (advances), the guest mission a starting hero plays after it (AfterWin)
// and each chapter's building lists.
func campaignGraphOf(stock, c Campaign, missions mod.MissionData, films filmShelf) ui.CampaignGraphPage {
	return campaignGraphOfFlow(stock, newCampaignFlow(c, missions), films)
}

// campaignGraphOfFlow is campaignGraphOf over the given flow.
func campaignGraphOfFlow(stock Campaign, flow *campaignFlow, films filmShelf) ui.CampaignGraphPage {
	c, missions := flow.campaign, flow.missions
	g := &campaignGraph{stock: stock, c: c, missions: missions, mission: map[int]int{}, town: map[int]int{},
		film: map[int]int{}, edges: map[[2]int]int{}, routeAt: map[[2]int]int{}, walked: map[graphWalk]bool{},
		laid: map[int]bool{}, told: map[int]bool{}, base: map[town.OfferKey]town.OfferRow{},
		points: flow.worldMapEntries()}
	table := stock.Towns.offerTable()
	if c.Towns == nil {
		g.c.Towns = stock.Towns
	}
	base := stock.Towns.baseOffers(stock)
	for _, r := range base {
		g.base[table.Key(r)] = r
	}
	if rows := c.Towns.offerRows(); rows != nil {
		base = rows
	}
	g.rows = base
	g.row = graphRowOf(g.c)
	g.plays = heroPlays(g.c, false)
	for _, id := range g.row.catalog {
		g.townNode(id)
	}
	if first, ok := c.FirstMission(); ok && g.row.chain {
		start := g.node(ui.CampaignGraphNode{Kind: ui.GraphStart, Column: graphFirstColumn})
		at, _ := g.missionNode(first)
		g.edge(start, at, ui.EveryHero)
		g.follow(at, first, first, 0, false)
	}
	g.layTowns()
	chapters := make([]int, 0, len(c.Chapters))
	for n := range c.Chapters {
		chapters = append(chapters, n)
	}
	slices.Sort(chapters)
	for _, n := range chapters {
		if !g.laid[n] && len(graphHandouts(c.chapter(n))) > 0 {
			g.townNode(n)
			g.layTowns()
		}
	}
	// A mission nothing reaches stands alone. A main one still moves the
	// campaign on; a side one stands on none.
	for _, n := range slices.Sorted(slices.Values(slices.Concat(c.Main, c.Side))) {
		if _, placed := g.mission[n]; !placed {
			stands := 0
			if slices.Contains(c.Main, n) {
				stands = n
			}
			at, _ := g.missionNode(n)
			if g.row.chain {
				g.follow(at, n, stands, 0, false)
			}
			g.layTowns()
		}
	}
	// An arrow names its heroes only where the arrows out of its node differ.
	normalize := func(edges []ui.CampaignGraphEdge, reached bool) {
		reach := map[int]ui.HeroAudience{}
		for _, e := range edges {
			reach[e.From] |= e.Heroes
			if reached {
				g.page.Nodes[e.To].ReachedBy |= e.Heroes
			}
		}
		for i := range edges {
			if e := &edges[i]; e.Heroes == reach[e.From] {
				e.Heroes = 0
			}
		}
	}
	g.page.Routes = g.routes
	normalize(g.page.Routes, true)
	normalize(g.page.Edges, false)
	g.regions()
	g.films(films)
	g.levels()
	return g.page
}

func (g *campaignGraph) node(n ui.CampaignGraphNode) int {
	g.page.Nodes = append(g.page.Nodes, n)
	return len(g.page.Nodes) - 1
}

// edge draws one arrow once, for the starting heroes given; drawn again it
// holds for those heroes too. It is marked when the open mod set it: it
// leaves a mission whose successor the mod states, or ends at or leaves a
// mission the mod adds.
func (g *campaignGraph) edge(from, to int, heroes ui.HeroAudience) {
	g.addEdge(&g.page.Edges, g.edges, from, to, heroes)
	g.addEdge(&g.routes, g.routeAt, from, to, heroes)
}

// drawnEdge draws an arrow the campaign's routes do not hold: only the page
// shows it.
func (g *campaignGraph) drawnEdge(from, to int, heroes ui.HeroAudience) {
	g.addEdge(&g.page.Edges, g.edges, from, to, heroes)
}

// routeEdge keeps an arrow the campaign's routes hold without drawing it.
func (g *campaignGraph) routeEdge(from, to int, heroes ui.HeroAudience) {
	g.addEdge(&g.routes, g.routeAt, from, to, heroes)
}

func (g *campaignGraph) addEdge(edges *[]ui.CampaignGraphEdge, at map[[2]int]int, from, to int, heroes ui.HeroAudience) {
	key := [2]int{from, to}
	if i, ok := at[key]; ok {
		(*edges)[i].Heroes |= heroes
		return
	}
	at[key] = len(*edges)
	a, b := g.page.Nodes[from], g.page.Nodes[to]
	marked := a.Kind == ui.GraphMission && (a.FlowMark || a.AddedMark) || b.Kind == ui.GraphMission && b.AddedMark
	*edges = append(*edges, ui.CampaignGraphEdge{From: from, To: to, Marked: marked, Heroes: heroes})
}

// missionNode is the node of mission n, made when the graph has none, and
// whether it was made. Its marks are what the mod's rows of that number
// state; it is a side mission unless the campaign counts it main.
func (g *campaignGraph) missionNode(n int) (int, bool) {
	if at, ok := g.mission[n]; ok {
		return at, false
	}
	node := ui.CampaignGraphNode{Kind: ui.GraphMission, Number: n, Side: !slices.Contains(g.c.Main, n)}
	for _, m := range g.missions.Missions {
		if m.Off || m.Number != n {
			continue
		}
		switch {
		case !m.Campaign() || !g.stock.holds(n):
			node.AddedMark = true
		case m.Map != "":
			node.MapMark = true
		}
		if m.Kind == mod.MissionGuest {
			node.GuestAfter = m.After
		}
		node.FlowMark = node.FlowMark || m.Campaign() && m.SetsLink()
		node.PartyMark = node.PartyMark || m.GuestParty()
	}
	g.mission[n] = g.node(node)
	return g.mission[n], true
}

// townNode is the node of chapter n's town, made and queued for its
// hand-outs when the graph has none.
func (g *campaignGraph) townNode(n int) int {
	if at, ok := g.town[n]; ok {
		return at
	}
	g.town[n] = g.node(ui.CampaignGraphNode{Kind: ui.GraphTown, Number: n, Destination: g.row.destination})
	g.queue = append(g.queue, n)
	return g.town[n]
}

// reach is the node of mission n, made when the graph had none.
func (g *campaignGraph) reach(n int) int {
	to, _ := g.missionNode(n)
	return to
}

// follow draws what the win of mission n, the node at, leads each starting
// hero to (followAs).
func (g *campaignGraph) follow(at, n, stands, home int, open bool) {
	for play := range g.plays {
		g.followAs(play, at, n, stands, home, open)
	}
}

// followAs draws what the win of mission n, the node at, leads the heroes of
// play to, by their campaign's walk of that win. stands is the main mission the campaign
// stands on, zero for a side mission nothing reaches; home is the chapter
// of the town n was taken in, zero for none; open is whether the town is
// open. A win that moves that town nowhere returns to it; a win whose
// linked mission has no world-map point goes there too; any other opens the
// town of the walk's offer, or leads to the offer's mission where no town
// stands before it.
func (g *campaignGraph) followAs(play, at, n, stands, home int, open bool) {
	walk := graphWalk{play: play, n: n, stands: stands, home: home, open: open}
	if g.walked[walk] {
		return
	}
	g.walked[walk] = true
	c, heroes := g.plays[play].c, g.plays[play].heroes
	path, stood, offer, ok := c.winRoute(n, stands)
	s := CampaignSession{Town: NewTown(c)}
	main := stands
	for i := 0; i+1 < len(path); i++ {
		from, next := path[i], path[i+1]
		if containsMission(c.Main, next) {
			main = next
		}
		s.Town.main, s.Town.open, s.Town.won = main, open, map[int]bool{from: true}
		if s.chapterDestination(c, from, next, g.points.travels(), g.points) == winTown {
			to := g.reach(next)
			g.routeEdge(at, to, heroes)
			town := g.townNode(main)
			g.drawnEdge(at, town, heroes)
			g.drawnEdge(town, to, heroes)
			g.followAs(play, to, next, main, 0, true)
			return
		}
		to := g.reach(next)
		g.edge(at, to, heroes)
		at = to
	}
	last := path[len(path)-1]
	a := c.after(last, stood, false)
	if a.declared {
		return // the sections lead round without end
	}
	stays := home != 0 && stood == home && !c.advances(last, home)
	switch {
	case stays && !(ok && a.town):
		g.toTown(at, last, home, heroes)
	case !ok || stood == 0:
	case offer.Town:
		g.toTown(at, last, offer.Mission, heroes)
		// The win set to open the town leaves its main mission announced.
		if g.told[offer.Mission] = g.told[offer.Mission] || a.town; g.laid[offer.Mission] {
			g.offered(offer.Mission)
		}
	default:
		to := g.reach(offer.Mission)
		g.edge(at, to, heroes)
		g.followAs(play, to, offer.Mission, offer.Mission, 0, open)
	}
}

// toTown draws the win of mission n, the node at, opening the town of
// chapter, for each starting hero of heroes: through the guest missions the
// mod plays for that hero after the win (AfterWin), then into the town.
func (g *campaignGraph) toTown(at, n, chapter int, heroes ui.HeroAudience) {
	for _, k := range herokind.PictureOrder {
		from, won, hero := at, n, ui.HeroOf(k.Mage(), k.Female())
		if heroes&hero == 0 {
			continue
		}
		for range g.missions.Missions {
			m, ok := g.missions.AfterWin(won, k)
			if !ok {
				break
			}
			to := g.reach(m.Number)
			g.edge(from, to, hero)
			from, won = to, m.Number
		}
		g.edge(from, g.townNode(chapter), hero)
	}
}

// offered draws a town that offers its main mission itself, as a win set to
// open the town leaves it, and what that mission leads to; a town whose
// building hands the mission out has the arrow already.
func (g *campaignGraph) offered(chapter int) {
	handed := func(h graphHandout) bool { return h.mission == chapter }
	if !g.told[chapter] || slices.ContainsFunc(graphHandouts(g.c.chapter(chapter)), handed) {
		return
	}
	to, _ := g.missionNode(chapter)
	g.edge(g.town[chapter], to, ui.EveryHero)
	g.follow(to, chapter, chapter, 0, true)
}

// graphHandout is one offer of a town's building: the building, the
// tavern's visitor and the mission, zero for a visitor with none.
type graphHandout struct {
	place   ui.GraphPlace
	npc     int
	mission int
	key     town.OfferKey
}

// graphBuildings are the town buildings of the graph's hand-out places.
var graphBuildings = map[ui.GraphPlace]TownBuilding{ui.GraphInn: TownTavern, ui.GraphShop: TownShop, ui.GraphSchool: TownSchool}

// graphHandouts is a chapter's hand-outs in the order they stand: side
// missions, then main, then none.
func graphHandouts(ch Chapter, rows ...town.OfferRow) []graphHandout {
	var out []graphHandout
	for i := range min(len(ch.InnNPC), len(ch.Inn)) {
		out = append(out, graphHandout{place: ui.GraphInn, npc: ch.InnNPC[i], mission: ch.Inn[i]})
	}
	for _, n := range ch.Shop {
		out = append(out, graphHandout{place: ui.GraphShop, mission: n})
	}
	for _, n := range ch.School {
		out = append(out, graphHandout{place: ui.GraphSchool, mission: n})
	}
	for _, r := range rows {
		mission := 0
		if r.Kind == town.OfferMission {
			mission = r.Topic
		}
		out = append(out, graphHandout{place: ui.GraphInn, npc: r.NPC, mission: mission, key: town.InnTable.Key(r)})
	}
	slices.SortStableFunc(out, func(a, b graphHandout) int {
		return cmp.Compare(handoutGroup(a), handoutGroup(b))
	})
	return out
}

// quest is what a hand-out of mission n shows when a row of the mod is n:
// the row's title and the gold the campaign pays for n.
func (g *campaignGraph) quest(n int) (title string, payment int) {
	for _, m := range g.missions.Missions {
		if !m.Off && m.Number == n {
			title, payment = cmp.Or(m.Title, title), g.c.Chapters[n].Payment
		}
	}
	return title, payment
}

// handoutGroup ranks a hand-out: side 0, main 1, none 2.
func handoutGroup(h graphHandout) int {
	switch {
	case h.mission == 0:
		return 2
	case h.mission%10 == 0:
		return 1
	default:
		return 0
	}
}

// layTowns gives every queued town its hand-outs, its region, and what each
// handed-out mission leads to. A mission whose win moves the town goes on from itself;
// any other is walked from the town that handed it out.
func (g *campaignGraph) layTowns() {
	for len(g.queue) > 0 {
		chapter := g.queue[0]
		g.queue = g.queue[1:]
		g.laid[chapter] = true
		home := g.town[chapter]
		ch := g.c.chapter(chapter)
		var inn []town.OfferRow
		if g.row.innRows {
			for _, r := range g.rows {
				if r.Town == 0 || r.Town == chapter {
					inn = append(inn, r)
				}
			}
		}
		handouts := graphHandouts(ch, inn...)
		g.offered(chapter)
		g.page.Nodes[home].Pick = townPick(chapter)
		picked := make(map[town.OfferKey]bool)
		table := g.c.Towns.offerTable()
		prefer := func(next, held town.OfferRow) bool {
			return picked[table.Key(held)] && !picked[table.Key(next)]
		}
		for _, h := range handouts {
			node := ui.CampaignGraphNode{Kind: ui.GraphHandout, Place: h.place, Number: h.npc, Empty: h.mission == 0}
			// A row is picked by its key; one the install does not hold is
			// the mod's, one it holds otherwise the mod changed.
			key := h.key
			var r town.OfferRow
			var ok bool
			if key.Table != "" {
				r, ok = keyed(g.rows, key)
			} else {
				r, ok = chapterRowIn(g.rows, chapter, graphBuildings[h.place], h.npc, h.mission, prefer)
				key = table.Key(r)
			}
			if ok {
				picked[key] = true
				node.Pick = rowPick(key)
				prior, held := g.base[key]
				node.AddedMark, node.FlowMark = !held, held && !prior.Equal(r)
			}
			at := g.node(node)
			g.page.Nodes[home].Region = append(g.page.Nodes[home].Region, at)
			if h.mission == 0 {
				continue
			}
			g.page.Nodes[at].Title, g.page.Nodes[at].Payment = g.quest(h.mission)
			to, _ := g.missionNode(h.mission)
			g.edge(at, to, ui.EveryHero)
			if !g.row.chain {
				continue
			}
			if g.c.advances(h.mission, chapter) {
				g.follow(to, h.mission, h.mission, 0, true)
			} else {
				g.follow(to, h.mission, chapter, chapter, true)
			}
		}
	}
}

// regions adds to each town's region, after its hand-outs, the missions the
// town or its hand-outs give, in number order, and drops each arrow from such
// a mission back to its own town, and from a town to a mission it holds: the
// area holds both. A mission two
// towns give, or that an arrow reaches from a node another town's area
// would hold, stands outside every area.
func (g *campaignGraph) regions() {
	nodes := g.page.Nodes
	home := map[int]int{} // the town whose area holds a node
	for i, n := range nodes {
		if n.Kind == ui.GraphTown {
			home[i] = i
			for _, h := range n.Region {
				home[h] = i
			}
		}
	}
	given := map[int]int{} // the town that gives a mission, -1 for two
	for _, e := range g.page.Edges {
		t, ok := home[e.From]
		if !ok || nodes[e.To].Kind != ui.GraphMission {
			continue
		}
		if at, seen := given[e.To]; seen && at != t {
			t = -1
		}
		given[e.To] = t
	}
	for i, t := range given {
		home[i] = t
	}
	for _, e := range g.page.Edges {
		if t, ok := given[e.To]; ok && t >= 0 {
			if from, held := home[e.From]; held && from >= 0 && from != t {
				given[e.To] = -1
			}
		}
	}
	members := slices.Collect(maps.Keys(given))
	slices.SortFunc(members, func(a, b int) int { return cmp.Compare(nodes[a].Number, nodes[b].Number) })
	for _, i := range members {
		if t := given[i]; t >= 0 {
			nodes[t].Region = append(nodes[t].Region, i)
		}
	}
	g.page.Edges = slices.DeleteFunc(g.page.Edges, func(e ui.CampaignGraphEdge) bool {
		t, ok := given[e.From]
		if ok && t >= 0 && e.To == t {
			return true
		}
		t, ok = given[e.To]
		return ok && t >= 0 && e.From == t && nodes[e.From].Kind == ui.GraphTown
	})
}

// films adds a film node for the start and for each mission whose movie
// directory the game finds a film in, named by its files. A film has no arrow:
// its row ties it to its node.
func (g *campaignGraph) films(shelf filmShelf) {
	if shelf == nil {
		return
	}
	for i := range len(g.page.Nodes) {
		n := g.page.Nodes[i]
		directory := ui.StartCutscenes
		switch n.Kind {
		case ui.GraphStart:
		case ui.GraphMission:
			directory = ui.MissionCutscenes(n.Number)
		default:
			continue
		}
		if files := shelf(directory); len(files) > 0 {
			g.film[i] = g.node(ui.CampaignGraphNode{Kind: ui.GraphFilm, Number: n.Number, Title: strings.Join(files, ", ")})
		}
	}
}

// areaColumns is the columns of town's area: each a hand-out, -1 for none,
// then the missions it gives. The column of the hand-out giving a main
// mission comes first, then the others that give one, then the hand-outs
// that give none, each group in the region's order.
func (g *campaignGraph) areaColumns(town int) [][]int {
	nodes := g.page.Nodes
	var cols [][]int
	at := map[int]int{}
	for _, h := range nodes[town].Region {
		if nodes[h].Kind != ui.GraphMission {
			at[h] = len(cols)
			cols = append(cols, []int{h})
		}
	}
	for _, m := range nodes[town].Region {
		if nodes[m].Kind != ui.GraphMission {
			continue
		}
		col, ok := -1, false
		for h, c := range at {
			if _, given := g.edges[[2]int{h, m}]; given && (!ok || c < col) {
				col, ok = c, true
			}
		}
		if !ok {
			col = len(cols)
			cols = append(cols, []int{-1})
		}
		cols[col] = append(cols[col], m)
	}
	rank := func(c []int) int {
		switch {
		case len(c) == 1:
			return 2
		case slices.ContainsFunc(c[1:], func(m int) bool { return nodes[m].Number%mainMissionStride == 0 }):
			return 0
		}
		return 1
	}
	slices.SortStableFunc(cols, func(a, b []int) int { return cmp.Compare(rank(a), rank(b)) })
	return cols
}

// levels places the nodes by tens. Mission n stands on level n/10, so 10 to
// 19 share a level and a number under 10 stands on level 0; the missions of
// a level no town's region holds take one row, in number order, a column
// each from the first column on. The town of chapter n stands on n's level
// under that row, the towns of a level in chapter order. Its area is a row
// of hand-out cards, one column each in the order areaColumns states, and
// under each the missions it gives, whatever their ten; the town's own node
// is the area's caption and stands at the first card. A film stands in the
// film column at its node's row, dropped below it, or on the first free row
// under that. The start and its film stand above every level; a level is as
// tall as its rows.
func (g *campaignGraph) levels() {
	nodes := g.page.Nodes
	missions, towns := map[int][]int{}, map[int][]int{}
	held := map[int]bool{}
	for _, n := range nodes {
		for _, h := range n.Region {
			held[h] = true
		}
	}
	var levels []int
	for i, n := range nodes {
		level := n.Number / mainMissionStride
		switch {
		case n.Kind == ui.GraphMission && !held[i]:
			missions[level] = append(missions[level], i)
		case n.Kind == ui.GraphTown:
			towns[level] = append(towns[level], i)
		default:
			continue
		}
		if !slices.Contains(levels, level) {
			levels = append(levels, level)
		}
	}
	slices.Sort(levels)
	row, shelf := 0, 0
	for i, n := range nodes {
		if n.Kind == ui.GraphStart {
			row, shelf = 1, 1
			if film, ok := g.film[i]; ok {
				nodes[film].Column, nodes[film].Row, nodes[film].Dropped = graphFilmColumn, 0, true
			}
		}
	}
	// film stands the film of node i, on row at, at that row or the first
	// free one under it, and is the row under the film.
	film := func(i, at int) int {
		f, ok := g.film[i]
		if !ok {
			return at + 1
		}
		at = max(at, shelf)
		nodes[f].Column, nodes[f].Row, nodes[f].Dropped = graphFilmColumn, at, true
		shelf = at + 1
		return shelf
	}
	byNumber := func(a, b int) int { return nodes[a].Number - nodes[b].Number }
	for _, level := range levels {
		at := row
		slices.SortFunc(missions[level], byNumber)
		for k, i := range missions[level] {
			nodes[i].Column, nodes[i].Row = graphFirstColumn+k, row
			at = max(at, film(i, row))
		}
		slices.SortFunc(towns[level], byNumber)
		for _, i := range towns[level] {
			nodes[i].Column, nodes[i].Row = graphFirstColumn, at
			end := at + 1
			for k, col := range g.areaColumns(i) {
				for j, m := range col {
					if m < 0 {
						continue
					}
					nodes[m].Column, nodes[m].Row = graphFirstColumn+k, at+j
					if nodes[m].Kind == ui.GraphMission {
						end = max(end, film(m, nodes[m].Row))
					}
					end = max(end, nodes[m].Row+1)
				}
			}
			at = end
		}
		row = at
	}
}

// installFlow is the install's campaign with no mod, with the town book the
// game's launch gives it, read once; nil with no archives open or no
// campaign to read.
func (x *MapInspector) installFlow() *campaignFlow {
	if x.archives == nil || x.archives.Containers == nil {
		return nil
	}
	if x.flow == nil {
		c, err := x.installCampaign()
		if err == nil {
			c.Towns = townBookOf(x.archives.Base.Profile)
		} else {
			c = Campaign{}
		}
		x.flow = newCampaignFlow(c, mod.MissionData{})
	}
	return x.flow
}

// films is the install's film bank on the speed route a player who names
// none plays from: the films the game finds to play are the graph's.
func (x *MapInspector) films() *CutsceneBank {
	return openCutscenes(x.archives.Root, x.archives.Base.Profile.Edition().Cutscenes, CutsceneArchive(false, false))
}

// graphMission is what a mission node shows and opens: the title the map
// list gives mission n and the key of its install map, both empty for a
// mission the install lists no map of.
func (x *MapInspector) graphMission(n int) (title, source string) {
	for _, e := range x.Maps {
		if number, ok := missionNumber(e); ok && number == n {
			e.Name = x.listedMapName(e.Name)
			return x.mapTitle(e), ui.MapSourceKey(ui.SourceScenario, e.Source)
		}
	}
	return "", ""
}

func (x *MapInspector) graphUnread(stock Campaign) bool {
	book := townBookOf(x.archives.Base.Profile)
	return book != nil && book.catalog != nil && !townCatalogTakesLayer(book.catalog) && (x.mod == nil || !graphRowOf(stock).standalone)
}

// CampaignGraph reads the admitted project draft, or the install when the
// mod is absent or refused. Missions open through the existing map routes.
func (s *mapInspectionEdits) CampaignGraph() ui.CampaignGraphPage {
	x := s.inspector
	flow, page := s.shownFlow()
	if flow == nil {
		return page
	}
	stock := x.installFlow()
	if flow.graph == nil {
		built := campaignGraphOfFlow(stock.campaign, flow, x.films().Films)
		for i := range built.Nodes {
			n := &built.Nodes[i]
			if n.Kind != ui.GraphMission {
				continue
			}
			n.Title, n.Source = x.graphMission(n.Number)
			for _, m := range flow.missions.Missions {
				if m.Off || m.Number != n.Number {
					continue
				}
				n.MissionKey = m.RowID()
				if m.Title != "" {
					n.Title = m.Title
				}
				if m.Map != "" {
					n.ModMission = -1
					// A partial replacement keeps the install map for other heroes.
					if replacement, ok := flow.missions.HeroReplacing(n.Number); ok {
						n.ModHeroes = ui.HeroesOf(replacement.Heroes())
					} else {
						n.Source = ""
					}
				}
			}
		}
		flow.graph = &built
	}
	page.Nodes, page.Edges, page.Routes = slices.Clone(flow.graph.Nodes), flow.graph.Edges, flow.graph.Routes
	for i := range page.Nodes {
		if n := &page.Nodes[i]; n.ModMission < 0 {
			n.ModMission = s.modMissionRow(n.Number)
		}
		n := &page.Nodes[i]
		n.Name = s.graphName(*n)
		n.Selected = n.Pick != "" && n.Pick == s.handout
		if !page.Mod || page.Refused || page.Unbuilt {
			n.Pick = ""
		}
	}
	return page
}

// graphName is the name node n shows beside its number: the campaign's town
// as the Towns page names it, a tavern visitor by the key its mod files use
// (npc22) with the message popup's speaker name beside it when one exists;
// empty when the game gives none.
func (s *mapInspectionEdits) graphName(n ui.CampaignGraphNode) string {
	x := s.inspector
	switch {
	case n.Kind == ui.GraphTown:
		book := s.townsBook()
		if book == nil || s.workspace == nil || s.workspace.Project == nil {
			return ""
		}
		_, now, _, _ := townValues(book, s.workspace.Project, chapterTown)
		return x.townShown(now)
	case n.Kind == ui.GraphHandout && n.Place == ui.GraphInn && n.Number > 0:
		key := mod.InstallCharacterKey(int32(n.Number))
		if name, _ := x.speakerLabel(s.row().heroRoles, int64(n.Number)); name != "" {
			return key + " (" + name + ")"
		}
		return key
	}
	return ""
}

// shownFlow is the campaign W's pages show, with the graph page's flags: the
// open mod's draft, else its built campaign, else the install's; nil for no
// install campaign or one the graph does not read.
func (s *mapInspectionEdits) shownFlow() (*campaignFlow, ui.CampaignGraphPage) {
	x := s.inspector
	stock := x.installFlow()
	if stock == nil {
		return nil, ui.CampaignGraphPage{}
	}
	page := ui.CampaignGraphPage{Mod: x.mod != nil}
	if x.graphUnread(stock.campaign) {
		page.Unread = true
		return nil, page
	}
	flow := stock
	if x.mod != nil {
		page.Refused = x.mod.refusal != ""
		if page.Unbuilt = x.mod.flow == nil && !page.Refused; x.mod.flow != nil {
			flow = x.mod.flow
		}
		if s.workspace != nil && s.workspace.Project != nil && !page.Refused && !page.Unbuilt {
			if !bytes.Equal(s.flowImage, s.workspaceImage) || s.draftFlow == nil {
				if draft, err := s.missionDraft(s.workspace); err == nil {
					s.draftFlow, s.flowImage = draft, s.workspaceImage
				}
			}
			if s.draftFlow != nil {
				flow = s.draftFlow
			}
		}
	}
	return flow, page
}

// modMissionRow is the row, from one, of W's mission list that holds the map
// of mission n; zero when no row that opens does.
func (s *mapInspectionEdits) modMissionRow(n int) int {
	if s.workspace == nil || s.workspace.Project == nil {
		return 0
	}
	for i, m := range s.workspace.Project.Missions {
		if !m.Off && m.Map != "" && m.Number == n {
			return i + 1
		}
	}
	return 0
}
