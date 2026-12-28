package game

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"againrom/pkg/herokind"
	"againrom/pkg/locale"
	"againrom/pkg/mod"
	"againrom/pkg/town"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

type missionStop struct {
	number, main int
	open         bool
}

type missionResult struct {
	number, next, town, missed int
	ending, brief, direct      bool
	places                     string
}

type missionWalk struct {
	rows    mod.MissionData
	points  worldMapEntryBuilder
	word    func(string) string
	results map[missionResult]herokind.Set
	order   []missionResult
	reached map[int]herokind.Set
	ways    map[int]herokind.Set
	// conditional holds the live conditions of each offer, per mission and
	// hero: offers of one mission are alternatives.
	conditional map[int]map[herokind.Kind][][]town.OfferCondition
}

func (f *FrontEnd) MissionChecks() []ui.MissionCheck {
	return forkFlow(f).missionChecks(words.For(locale.Fallback).Text)
}

func (flow *campaignFlow) missionChecks(word func(string) string) []ui.MissionCheck {
	c, d := flow.campaign, flow.missions
	if len(d.Missions) == 0 {
		return nil
	}
	assets := &worldMapAssets{desc: WorldMapDescriptionFor(flow.in.profile())}
	if c.worldMap != nil {
		assets.data = c.worldMap.data
	} else if c.BankMissions == 0 && flow.in != nil && flow.in.Archives != nil && flow.in.Archives.Containers != nil {
		assets.data = readWorldMapCatalog(flow.in.Archives.Containers).data
	}
	w := missionWalk{rows: d, points: worldMapEntryBuilder{assets: assets, rows: &d}, word: word,
		results: map[missionResult]herokind.Set{}, reached: map[int]herokind.Set{},
		ways: map[int]herokind.Set{}, conditional: map[int]map[herokind.Kind][][]town.OfferCondition{}}
	named := map[int]bool{}
	for _, m := range d.Missions {
		if m.Off {
			continue
		}
		named[m.Number] = true
		if !m.Campaign() {
			named[m.After] = true
		}
		for _, link := range m.AutoLinks() {
			named[link.Mission] = true
		}
	}
	for _, k := range herokind.PictureOrder {
		h := c.forHero(k)
		if c.BankMissions > 0 {
			w.bank(h, k, named)
		} else if first, ok := h.FirstMission(); ok {
			w.chapters(h, k, first)
		}
	}
	return w.lines(c, named)
}

func (w *missionWalk) add(r missionResult, k herokind.Kind) {
	if w.results[r] == 0 {
		w.order = append(w.order, r)
	}
	w.results[r] |= herokind.SetOf(k)
	w.reached[r.number] |= herokind.SetOf(k)
}

func (w *missionWalk) openWay(m int, k herokind.Kind) {
	if m <= 0 {
		return
	}
	w.ways[m] |= herokind.SetOf(k)
}

// offerWays records each handed-out mission: one whose offers here all
// carry a live condition is conditional, every other is an open way.
func (w *missionWalk) offerWays(handouts []graphHandout, offers []innOffer, k herokind.Kind) {
	for _, h := range handouts {
		m := h.mission
		if m <= 0 {
			continue
		}
		var live []*town.OfferRow
		for i := range offers {
			o := &offers[i]
			if o.topic != m {
				continue
			}
			if o.live == nil {
				live = nil
				break
			}
			live = append(live, o.live)
		}
		if len(live) == 0 {
			w.openWay(m, k)
			continue
		}
		byHero := w.conditional[m]
		if byHero == nil {
			byHero = map[herokind.Kind][][]town.OfferCondition{}
			w.conditional[m] = byHero
		}
		for _, row := range live {
			var when []town.OfferCondition
			for _, c := range row.When {
				if liveOfferCondition(c) {
					when = append(when, c)
				}
			}
			byHero[k] = append(byHero[k], when)
		}
	}
}

// globalName is the name the catalog's declarations give g, empty without
// one.
func (c Campaign) globalName(g town.OfferGlobal) string {
	if c.Towns == nil {
		return ""
	}
	i := slices.IndexFunc(c.Towns.globals.Globals, func(d mod.Global) bool { return d.Mod == g.Mod && d.ID == g.ID })
	if i < 0 {
		return ""
	}
	return c.Towns.globals.Globals[i].Name
}

func (w *missionWalk) chapters(c Campaign, k herokind.Kind, first int) {
	w.openWay(first, k)
	queue := []missionStop{{number: first, main: first}}
	seen := map[missionStop]bool{}
	for len(queue) != 0 {
		at := queue[0]
		queue = queue[1:]
		if at.number <= 0 || seen[at] {
			continue
		}
		seen[at] = true
		t := NewTown(c)
		t.activateMission(at.main)
		t.open = at.open
		s := CampaignSession{Town: t}
		n := at.number
		guest := func(won int) (int, string) {
			m, ok := w.rows.AfterWin(won, k)
			if !ok {
				return 0, ""
			}
			t.Arrive()
			t.guest = &guestMission{mission: m}
			return m.Number, ""
		}
		var next int
		id := newMissionIdentity(n, nil, w.rows)
		if id.own != nil {
			next, _ = guest(n)
		} else {
			t.activateMission(n)
			next, _ = s.recordWin(c, n, nil, nil, nil, nil, townArrival{arrive: t.Arrive, welcome: func(int) {}, guest: guest})
		}
		travel := w.points.assets.desc != nil && w.points.assets.desc.Page.WinTravel
		r := missionResult{number: n}
		switch route := s.chapterDestination(c, n, next, travel, w.points); route {
		case winEnding:
			r.ending = true
		case winTown:
			r.town, r.missed = t.currentMain(), next
			offer := func(m int) {
				if m > 0 && m != n {
					queue = append(queue, missionStop{m, r.town, true})
				}
			}
			handouts := graphHandouts(c.chapterFor(t.Chapter(), &offerAudience{hero: k}))
			for _, row := range handouts {
				offer(row.mission)
			}
			w.offerWays(handouts, c.chapterOffers(t.Chapter(), &offerAudience{hero: k}), k)
			if _, layered := c.Towns.tavernRows(); !layered && c.offers(r.town) {
				if r.town > 0 && r.town != n {
					w.openWay(r.town, k)
				}
				offer(r.town)
			}
			for _, m := range t.Available() {
				if m > 0 && m != n {
					w.openWay(m, k)
				}
				offer(m)
			}
		case winMission, winTravel:
			r.next = next
			r.direct = directGuest(id.declared())
			if route == winTravel && w.points.assets.data != nil {
				point := func(p partyPlace) bool { return w.points.placePoint(p).Enabled }
				r.brief = passageOf(w.rows, c, t.Done, n, next, point, nil).missingPoint
			}
			if next > 0 && next != n {
				w.openWay(next, k)
			}
			queue = append(queue, missionStop{next, t.currentMain(), t.Open()})
		case winList:
			r.next = s.Offered
			if r.next > 0 && r.next != n {
				w.openWay(r.next, k)
			}
			queue = append(queue, missionStop{r.next, t.currentMain(), false})
		}
		w.add(r, k)
	}
}

func (w *missionWalk) bank(c Campaign, k herokind.Kind, named map[int]bool) {
	var queue []int
	for n := range named {
		if slices.Contains(c.Main, n) || slices.Contains(w.rows.HandedOut, n) {
			queue = append(queue, n)
		}
	}
	slices.Sort(queue)
	for len(queue) != 0 {
		n := queue[0]
		queue = queue[1:]
		if w.reached[n].Holds(k) {
			continue
		}
		b := secondCampaignAt(n, c.missionBefore(n, w.rows))
		link, exits := c.modExits(n, w.rows, k)
		b.depart(b.bank, exits, nil)
		r := missionResult{number: n, next: b.destination(link), ending: b.ended()}
		if !r.ending {
			var places []string
			for _, p := range b.available {
				id := "editor.mod.chain.mission"
				if p.kind == placeTown {
					id = "editor.mod.chain.home"
				} else if named[p.id] {
					queue = append(queue, p.id)
				}
				places = append(places, fmt.Sprintf(w.word(id), p.id))
			}
			if r.next == 0 {
				r.places = strings.Join(places, ", ")
			}
		}
		w.add(r, k)
	}
}

func (w *missionWalk) lines(c Campaign, named map[int]bool) []ui.MissionCheck {
	var out []ui.MissionCheck
	format := func(key string, args ...any) string { return fmt.Sprintf(w.word(key), args...) }
	issue := func(level string, m mod.Mission, line, related int, message string) {
		log := itemFileError(m.Mod, m.File, cmp.Or(line, m.Line), "%s", message)
		out = append(out, ui.MissionCheck{Number: m.Number, Related: related, Level: level, Text: log.Error()})
	}
	for _, r := range w.order {
		if !named[r.number] {
			continue
		}
		heroes := ui.HeroNames(ui.HeroesOf(w.results[r]), w.word)
		dest := w.word("editor.mod.chain.none")
		switch {
		case r.ending:
			dest = w.word("editor.mod.chain.end")
		case r.next > 0:
			dest = format("editor.mod.chain.mission", r.next)
			if r.brief {
				dest += " " + w.word("editor.mod.chain.brief")
			}
			if r.direct {
				dest += ". " + format("editor.mod.chain.direct", r.number)
			}
		case r.town == r.number:
			dest = w.word("editor.mod.chain.return")
		case r.town > 0:
			dest = format("editor.mod.chain.town", r.town)
		case r.places != "":
			dest = format("editor.mod.chain.map", r.places)
		}
		out = append(out, ui.MissionCheck{Number: r.number, Level: "route", Text: format("editor.mod.chain.route", r.number, heroes, dest)})
		m := newMissionIdentity(r.number, nil, w.rows).campaign
		if r.brief {
			issue("warning", *w.points.missionRow(r.next), 0, r.number, format("editor.mod.chain.fallback", r.next))
		}
		if r.ending && m != nil && len(m.AutoLinks()) != 0 {
			issue("error", *m, m.AutoLine, 0, format("editor.mod.chain.terminal", r.number))
		}
		if r.missed != 0 {
			if m != nil && m.SetsLink() {
				issue("error", *m, m.AutoLine, r.missed, format("editor.mod.chain.point", r.number, r.missed, heroes))
			} else if target := w.points.missionRow(r.missed); target != nil {
				issue("error", *target, 0, r.number, format("editor.mod.chain.point", r.number, r.missed, heroes))
			}
		}
	}
	condition := func(cn town.OfferCondition) string {
		switch {
		case cn.Companion != "":
			key := "editor.mod.chain.companion.party"
			if cn.In == town.CompanionMet {
				key = "editor.mod.chain.companion.met"
			}
			return format(key, cn.Companion)
		case cn.Global.Set():
			g := cn.Global
			head := format("editor.mod.chain.global", g.Mod, g.ID)
			if name := c.globalName(g); name != "" {
				head = format("editor.mod.chain.global.name", g.Mod, g.ID, name)
			}
			cmpWord := ""
			if id, ok := ui.CmpWordID(int64(g.Cmp)); ok {
				cmpWord = w.word(id)
			}
			if cmpWord == "" {
				cmpWord = format("editor.cmp.never", g.Cmp)
			}
			return format("editor.mod.chain.global.compare", head, cmpWord, g.Value)
		}
		return ""
	}
	join := func(parts []string, key string) string {
		seen := map[string]bool{}
		var out []string
		for _, s := range parts {
			if s == "" || seen[s] {
				continue
			}
			seen[s] = true
			out = append(out, s)
		}
		return strings.Join(out, w.word(key))
	}
	gatedMissions := make([]int, 0, len(w.conditional))
	for m := range w.conditional {
		gatedMissions = append(gatedMissions, m)
	}
	slices.Sort(gatedMissions)
	for _, m := range gatedMissions {
		type group struct {
			text   string
			heroes herokind.Set
		}
		var groups []group
		index := map[string]int{}
		for _, k := range herokind.PictureOrder {
			if len(w.conditional[m][k]) == 0 || w.ways[m].Holds(k) {
				continue
			}
			var offers []string
			for _, when := range w.conditional[m][k] {
				var parts []string
				for _, cn := range when {
					parts = append(parts, condition(cn))
				}
				if text := join(parts, "editor.mod.chain.and"); text != "" {
					offers = append(offers, text)
				}
			}
			text := join(offers, "editor.mod.chain.or")
			if text == "" {
				continue
			}
			if i, ok := index[text]; ok {
				groups[i].heroes |= herokind.SetOf(k)
			} else {
				index[text] = len(groups)
				groups = append(groups, group{text: text, heroes: herokind.SetOf(k)})
			}
		}
		for _, g := range groups {
			heroes := ui.HeroNames(ui.HeroesOf(g.heroes), w.word)
			message := format("editor.mod.chain.gated", m, heroes, g.text)
			if row := newMissionIdentity(m, nil, w.rows).row(); row != nil {
				issue("warning", *row, 0, 0, message)
			} else {
				out = append(out, ui.MissionCheck{Number: m, Level: "warning", Text: message})
			}
		}
	}
	for _, m := range w.rows.Missions {
		if m.Off {
			continue
		}
		if w.reached[m.Number]&m.Heroes() == 0 {
			issue("warning", m, 0, 0, format("editor.mod.chain.unreachable", m.Number))
			if !m.Campaign() && w.reached[m.After] != 0 {
				issue("error", m, m.AfterLine, m.After, format("editor.mod.chain.after", m.Number, m.After))
			}
			continue
		}
		for _, link := range m.AutoLinks() {
			taken := false
			for _, hero := range herokind.PictureOrder {
				if next, ok := m.LinkFor(hero); ok && w.reached[m.Number].Holds(hero) && next == link.Mission {
					taken = true
				}
			}
			if !taken {
				issue("error", m, m.AutoLine, link.Mission, format("editor.mod.chain.variant", m.Number, link.Mission))
			}
		}
	}
	return out
}
