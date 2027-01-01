package game

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/formats/reg"
	"againrom/pkg/herokind"
	"againrom/pkg/mod"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// modReportStore is the campaign's reports of mod missions, keyed by the mod
// that declares the mission, each list ascending by mission (DIV-5771). A
// win of a mission whose row names a report adds it waiting; the town's talk
// room plays a waiting report once and marks it played. It lives on the
// Town for one campaign run beside the globals store, and the mod mark
// writes it as reports. The store is replaced whole and never edited in
// place, so a copied Town keeps its own.
type modReportStore map[string][]modReport

// modReport is one mission's report: the mission and whether it played; or,
// with Talk set and Mission 0, the played mark of a tavern row that talks
// once (DIV-6103), Talk its row key. A list holds its talks first, ascending
// by Talk, then its missions.
type modReport struct {
	Mission int    `json:"mission,omitempty"`
	Talk    string `json:"talk,omitempty"`
	Played  bool   `json:"played,omitempty"`
}

// heard is the store with once row r of offer table table played, marked by
// its row key.
func (s modReportStore) heard(table town.OfferTable, r town.OfferRow) modReportStore {
	modID, key := r.Talk.Mod, table.Key(r).String()
	list := s[modID]
	at, held := slices.BinarySearchFunc(list, key, func(r modReport, key string) int {
		if r.Talk == "" {
			return 1
		}
		return strings.Compare(r.Talk, key)
	})
	if held || modID == "" {
		return s
	}
	out := maps.Clone(s)
	if out == nil {
		out = modReportStore{}
	}
	out[modID] = slices.Insert(slices.Clone(list), at, modReport{Talk: key, Played: true})
	return out
}

// wasHeard reports that once row r of offer table table has played.
func (s modReportStore) wasHeard(table town.OfferTable, r town.OfferRow) bool {
	key := table.Key(r).String()
	return slices.ContainsFunc(s[r.Talk.Mod], func(m modReport) bool { return m.Talk == key })
}

// waiting is the store with mission n of modID waiting; a mission it already
// holds, waiting or played, leaves it as it is.
func (s modReportStore) waiting(modID string, n int) modReportStore {
	list := s[modID]
	at, held := slices.BinarySearchFunc(list, n, func(r modReport, n int) int { return r.Mission - n })
	if held || modID == "" || n <= 0 {
		return s
	}
	out := maps.Clone(s)
	if out == nil {
		out = modReportStore{}
	}
	out[modID] = slices.Insert(slices.Clone(list), at, modReport{Mission: n})
	return out
}

// played is the store with mission n of modID played.
func (s modReportStore) played(modID string, n int) modReportStore {
	i := slices.IndexFunc(s[modID], func(r modReport) bool { return r.Mission == n })
	if i < 0 {
		return s
	}
	out := maps.Clone(s)
	list := slices.Clone(s[modID])
	list[i].Played = true
	out[modID] = list
	return out
}

// modReportRef names a waiting report: the mod and the mission.
type modReportRef struct {
	mod     string
	mission int
}

// waitingReports are the waiting reports by mod name, then mission.
func (s modReportStore) waitingReports() []modReportRef {
	var out []modReportRef
	for _, id := range slices.Sorted(maps.Keys(s)) {
		for _, r := range s[id] {
			if !r.Played && r.Talk == "" {
				out = append(out, modReportRef{id, r.Mission})
			}
		}
	}
	return out
}

// mark is the store as the mod mark writes it: nil when it holds no report,
// so a campaign without reports writes the mark it wrote before.
func (s modReportStore) mark() modReportStore {
	if len(s) == 0 {
		return nil
	}
	return s
}

// markedReports reads the mod mark's reports back into a store. A mod key that
// is empty, an empty list, a mission outside 1..65535 or out of ascending
// order, or a talk that is not played, names a mission, or stands after a
// mission or out of ascending order is refused.
func markedReports(m modReportStore) (modReportStore, error) {
	for id, list := range m {
		if id == "" || len(list) == 0 {
			return nil, fmt.Errorf("the mod mark holds %d reports under mod %q", len(list), id)
		}
		prior, talk := 0, ""
		for _, r := range list {
			if r.Talk != "" {
				if !r.Played || r.Mission != 0 || prior != 0 || r.Talk <= talk {
					return nil, fmt.Errorf("the mod mark's talk %q of mod %q is not played, names mission %d, or is out of order", r.Talk, id, r.Mission)
				}
				talk = r.Talk
				continue
			}
			if r.Mission <= prior || r.Mission > mod.MaxMissionNumber {
				return nil, fmt.Errorf("the mod mark's report of mission %d of mod %q is outside 1..%d or out of order", r.Mission, id, mod.MaxMissionNumber)
			}
			prior = r.Mission
		}
	}
	if len(m) == 0 {
		return nil, nil
	}
	return m, nil
}

// carryModReport keeps a waiting report on the town when the won mission's
// mod row names one.
func carryModReport(c carrierTown) error {
	if c.t != nil && c.won != nil && c.won.Report != "" {
		c.t.reports = c.t.reports.waiting(c.won.Mod, c.won.Number)
	}
	return nil
}

// hearOnce marks talk row r of offer table table played when it talks once.
func (t *Town) hearOnce(table town.OfferTable, r town.OfferRow) {
	if r.Once {
		t.reports = t.reports.heard(table, r)
	}
}

// heardIn answers whether a once row of offer table table has played.
func (t *Town) heardIn(table town.OfferTable) func(town.OfferRow) bool {
	return func(r town.OfferRow) bool { return t.reports.wasHeard(table, r) }
}

// restoreModReports puts a Snapshot's reports on the town.
func restoreModReports(c carrierTown) error {
	c.t.reports = c.s.reports
	return nil
}

// playMissionReport plays, as room is entered, the first waiting report whose
// mission row names the room's page as its place, or names no place, through
// the one town talk, and marks it played: the report plays once and loads no
// map. A report whose mod is not active now waits.
func (t *townScreen) playMissionReport(room string) {
	home, d := t.sess.Town, t.townDescription()
	if home == nil || d == nil || len(home.reports) == 0 {
		return
	}
	r := d.Room(room)
	if r == nil || !slices.Contains(mod.ReportPlaces, r.Page) {
		return
	}
	missions := tableMissions(t.in.Table)
	for _, w := range home.reports.waitingReports() {
		m := home.missionIdentity(w.mission, missions).mapMission()
		if m == nil || m.Mod != w.mod || m.Report == "" || m.ReportPlace != "" && m.ReportPlace != r.Page {
			continue
		}
		giver := reportGiverOf(t.campaignTown().giverRows(), w.mission)
		payload, voices, ok := t.reportTalk(*m, giver)
		if !ok {
			continue
		}
		req := innTalkRequest{building: TownTavern, plain: true, loaded: true, payload: payload, voices: voices, giver: giver}
		if _, opened := t.startInnTalk(t.innProfile(), req); opened {
			home.reports = home.reports.played(w.mod, w.mission)
			return
		}
	}
}

// giverRow is one talk row a town's campaign offers a report giver from: the
// NPC, the mission its talk is about, whether the row is shown in the
// party's town, and whether the row's own conditions hold now.
type giverRow struct {
	npc, mission int
	shown, holds bool
}

// reportGiverOf is the one report giver builder: the NPC of the first shown
// row offering mission n whose conditions hold now; when none does, of the
// first shown row offering n, as the row the report's talk names; 0 for none.
// A row is never dropped for its conditions alone: a report plays after the
// mission's win, and that win or a global the talk set may be what turned a
// lone row's condition false, and its face is still the one the report shows.
func reportGiverOf(rows []giverRow, n int) int {
	first := 0
	for _, r := range rows {
		if r.mission != n || r.npc <= 0 || !r.shown {
			continue
		}
		if r.holds {
			return r.npc
		}
		if first == 0 {
			first = r.npc
		}
	}
	return first
}

// giverHolds reports whether the live chapter's row of building b, NPC
// record npc and mission m offers it now, the win of m itself left out of
// what counts as won: a report plays after that win, which a row that stands
// until its mission is won would otherwise fail. A pair with no row behind it
// states no conditions and holds.
func (t *Town) giverHolds(b TownBuilding, npc, m int) bool {
	r, ok := t.chapterRow(t.ChapterData().Mission, b, npc, m)
	return !ok || t.offerState().admitsGiver(r)
}

func (at innState) admitsGiver(r town.OfferRow) bool {
	if won := at.won; won != nil {
		at.won = func(n int) bool { return n != r.Topic && won(n) }
	}
	return at.admits(r)
}

// giverRows are the chapter's tavern pairs, which the offer builder admits
// by stage whatever is won, kept to the party's town as the tavern seats are;
// then the shop's and the school's rows, whose building face speaks for them.
func (c chapterTownCampaign) giverRows() []giverRow {
	home := c.t.sess.Town
	if home == nil {
		return nil
	}
	live := home.offerState()
	ch := home.camp.chapter(live.stage)
	var out []giverRow
	if rows, ok := home.camp.Towns.tavernRows(); ok {
		at := stageCensus(live.stage)
		for _, r := range rows {
			if r.Place != "" || !at.admits(r) {
				continue
			}
			out = append(out, giverRow{npc: cmp.Or(r.Speaker, r.NPC), mission: r.Topic,
				shown: r.NPC > 0 && home.standsHere(home.addedTown(r), r.Topic), holds: live.admitsGiver(r)})
		}
	} else {
		for i := range min(len(ch.Inn), len(ch.InnNPC)) {
			npc := ch.InnNPC[i]
			out = append(out, giverRow{npc: npc, mission: ch.Inn[i],
				shown: npc > 0 && home.tavernHere(npc, ch.Inn[i]), holds: home.giverHolds(TownTavern, npc, ch.Inn[i])})
		}
	}
	for _, b := range []TownBuilding{TownShop, TownSchool} {
		list := ch.Shop
		if b == TownSchool {
			list = ch.School
		}
		for _, mission := range list {
			out = append(out, giverRow{npc: buildingFace(b), mission: mission,
				shown: mission > 0 && home.handedHere(b, 0, mission), holds: home.giverHolds(b, 0, mission)})
		}
	}
	return out
}

func (c destinationTownCampaign) giverRows() []giverRow {
	s := c.bank()
	if s == nil {
		return nil
	}
	at := s.offerState()
	var out []giverRow
	for _, r := range s.offerRows() {
		if r.Kind != town.OfferMission || r.Place != "" || !at.standsHere(r) {
			continue
		}
		out = append(out, giverRow{npc: cmp.Or(r.Speaker, r.NPC), mission: r.Topic,
			shown: true, holds: at.admitsGiver(r)})
	}
	return out
}

// reportTalk is m's report dialogue as a talk text of the install: one part
// per page, its speaker the page's or, on a page naming none, giver's when
// it is not 0, its words the page's in the install's language for the
// party's hero, encoded into the install's bytes; and the pages' voices by
// part, nil when no page has one.
func (t *townScreen) reportTalk(m mod.Mission, giver int) ([]byte, []string, bool) {
	pages, err := m.ReportPages()
	if err != nil {
		return nil, nil, false
	}
	return t.pagesTalk(pages, giver, 0, nil)
}

// rowTalk is the talk of row r when the row names a dialogue of its mod's
// own folder: its pages through pagesTalk, a page naming no speaker said by
// the row's speaker record or else by its NPC record, and the reward of the
// mission the row gives closing the page that offers it: each page with a
// reply that takes the mission, else each page that can end the talk. route is
// the way through a talk whose pages offer replies, nil for pages shown one
// after another. Any other row answers false.
func (t *townScreen) rowTalk(r town.OfferRow) (payload []byte, voices []string, route *talkWalk, ok bool) {
	home, book := t.sess.Town, t.campaignTown().book()
	if home == nil || r.Talk.Name == "" || book == nil {
		return nil, nil, nil, false
	}
	d, err := mod.NamedDialogue(mod.ModDialogs, book.dialogues[r.Talk.Mod], mod.PageRef{Key: "talk", Name: r.Talk.Name})
	if err != nil {
		return nil, nil, nil, false
	}
	reward := 0
	if r.Kind == town.OfferMission {
		reward = home.campaignPayment(r.Topic)
	}
	giver := cmp.Or(r.Speaker, offerFace(r))
	pages, err := d.Pages()
	if err == nil {
		payload, voices, ok = t.pagesTalk(pages, giver, reward, func(i int) bool { return i == len(pages)-1 })
		return payload, voices, nil, ok
	}
	pages = d.Shown()
	takes, ends := slices.ContainsFunc(pages, mod.DialogueNode.Takes), d.Ends()
	payload, voices, ok = t.pagesTalk(pages, giver, reward, func(i int) bool {
		if takes {
			return pages[i].Takes()
		}
		return ends[pages[i].ID]
	})
	if !ok {
		return nil, nil, nil, false
	}
	return payload, voices, t.newTownWalk(book, r.Talk.Mod, pages), true
}

// longAnimations warns of each creature and body row whose animation times add
// up past the length a track is cut at.
func longAnimations(d mod.Data) (warnings mod.Warnings) {
	eachClassTable(d, func(h mod.RowHead, keys []mod.CreatureClassKey) {
		for _, k := range keys {
			ticks := int64(max(k.Int, 0))
			for _, t := range k.Ints {
				ticks += int64(max(t, 0))
			}
			if !strings.HasSuffix(k.Name, "AnimTime") || ticks <= data.MaxTrackTicks {
				continue
			}
			line := h.FieldLine("class")
			warnings = append(warnings, mod.Refuse("editor.mod.warn.longanim",
				itemFileError(h.Mod, h.File, line, "class key %s adds up to more than %d ticks; the animation is cut there", k.Name, data.MaxTrackTicks), h.File, line, k.Name, data.MaxTrackTicks))
		}
	})
	return warnings
}

// eachClassTable visits the class table of each creature and body row that
// is not off.
func eachClassTable(d mod.Data, visit func(mod.RowHead, []mod.CreatureClassKey)) {
	for _, c := range d.Creatures.Creatures {
		if !c.Off {
			visit(c.RowHead, c.Class)
		}
	}
	for _, b := range d.Bodies.Bodies {
		if !b.Off {
			visit(b.RowHead, b.Class)
		}
	}
}

// unevenRegistries are the installed class registries, each with the read of
// its uneven animations. A registry that does not load is refused elsewhere.
var unevenRegistries = []struct {
	path   string
	uneven func(*reg.Reg) []data.UnevenTrack
}{
	{UnitRegistry, func(r *reg.Reg) []data.UnevenTrack {
		if c, err := data.LoadUnitClasses(r); err == nil {
			return c.Uneven()
		}
		return nil
	}},
	{ObjectRegistry, func(r *reg.Reg) []data.UnevenTrack {
		if c, err := data.LoadObjectClasses(r); err == nil {
			return c.Uneven()
		}
		return nil
	}},
	{StructureRegistry, func(r *reg.Reg) []data.UnevenTrack {
		if c, err := data.LoadStructureClasses(r); err == nil {
			return c.Uneven()
		}
		return nil
	}},
}

// unevenAnimations warns of each animation of a mod with more times than
// pictures or the reverse: in a class registry it serves through a, and in a
// creature or body row that states both lists.
func unevenAnimations(a *Archives, d mod.Data) (warnings mod.Warnings) {
	for _, row := range unevenRegistries {
		id, file, ok := modSource(a, row.path)
		if !ok {
			continue
		}
		r, err := readRegistry(a.Containers, row.path, false)
		if err != nil {
			continue
		}
		for _, u := range row.uneven(r) {
			warnings = append(warnings, mod.Refuse("editor.mod.warn.unevenreg",
				itemFileError(id, file, 0, "%s: %s has %d entries and %s has %d; the shorter list counts", u.Section, u.TimeKey, u.Times, u.FrameKey, u.Frames),
				file, u.Section, u.TimeKey, u.Times, u.FrameKey, u.Frames))
		}
	}
	eachClassTable(d, func(h mod.RowHead, keys []mod.CreatureClassKey) {
		// A row's class inherits neither list.
		has := func(name string) bool {
			return slices.ContainsFunc(keys, func(o mod.CreatureClassKey) bool { return o.Name == name })
		}
		if stated, missing := "MoveAnimTime", "MoveAnimFrame"; has(stated) != has(missing) {
			if has(missing) {
				stated, missing = missing, stated
			}
			line := h.FieldLine("class")
			warnings = append(warnings, mod.Refuse("editor.mod.warn.halfwalk",
				itemFileError(h.Mod, h.File, line, "class key %s is stated and %s is not; no walk is drawn", stated, missing), h.File, line, stated, missing))
		}
		for _, k := range keys {
			action, ok := strings.CutSuffix(k.Name, "AnimTime")
			i := slices.IndexFunc(keys, func(o mod.CreatureClassKey) bool { return o.Name == action+"AnimFrame" })
			if !ok || i < 0 || len(k.Ints) == len(keys[i].Ints) {
				continue
			}
			line, frame := h.FieldLine("class"), keys[i]
			warnings = append(warnings, mod.Refuse("editor.mod.warn.unevenanim",
				itemFileError(h.Mod, h.File, line, "class key %s has %d entries and %s has %d; the shorter list counts", k.Name, len(k.Ints), frame.Name, len(frame.Ints)),
				h.File, line, k.Name, len(k.Ints), frame.Name, len(frame.Ints)))
		}
	})
	return warnings
}

// heroReplies is, for each starting hero, whether a reply's hero conditions
// admit him; every other condition can hold in some game.
func heroReplies() (out []func(mod.DialogueReply) bool) {
	for _, hero := range []herokind.Kind{
		herokind.Of(false, false), herokind.Of(false, true), herokind.Of(true, false), herokind.Of(true, true),
	} {
		out = append(out, func(r mod.DialogueReply) bool {
			return !slices.ContainsFunc(r.When, func(c mod.DialogueCondition) bool {
				return c.Hero != "" && !heroHolds(c.Hero, hero)
			})
		})
	}
	return out
}

// endlessTalks warns of each talk of the missions' maps, and of each mod's
// town folder, with a page from which no reply leads to an end.
func endlessTalks(d mod.MissionData, towns map[string]map[string][]byte) (warnings mod.Warnings) {
	check := func(id, folder string, files map[string][]byte) {
		for _, name := range slices.Sorted(maps.Keys(files)) {
			file := folder + "/" + name + ".toml"
			talk, err := mod.ParseDialogue(file, files[name])
			if err != nil {
				continue
			}
			if n, endless := talk.Endless(heroReplies()); endless {
				warnings = append(warnings, mod.Refuse("editor.mod.warn.endlesstalk",
					itemFileError(id, file, n.Line, "node %d: every reply leads back to more replies, and the talk never ends; add a reply that ends it", n.ID), file, n.Line))
			}
		}
	}
	for _, m := range d.Missions {
		check(m.Mod, mod.MissionPlace{Map: m.Map}.Dialogs(), m.DialogueFiles)
	}
	for _, id := range slices.Sorted(maps.Keys(towns)) {
		check(id, mod.ModDialogs, towns[id])
	}
	return warnings
}

// pagesTalk is the one builder of a talk of dialogue pages, a mission
// report's and a talk row's: one part per page, its speaker the page's
// or, on a page naming none, giver's when it is not 0, its words the page's
// in the install's language for the party's hero, and a positive reward's
// line (ui.PaymentLine) closing each page pays names, encoded into the
// install's bytes; and the pages' voices by part, nil when no page has one.
func (t *townScreen) pagesTalk(pages []mod.DialogueNode, giver, reward int, pays func(page int) bool) ([]byte, []string, bool) {
	if len(pages) == 0 || t.in.Archives == nil || t.in.Archives.Containers == nil {
		return nil, nil, false
	}
	selector, lang := talkLanguage(t.in.Archives.Containers)
	hero := t.talkAudience()
	parts := make([]mod.TalkPart, len(pages))
	var voices []string
	for i, n := range pages {
		parts[i] = mod.TalkPart{Speaks: n.Speaks, NPC: n.Speaker, Body: n.TextFor(lang, hero.HeroFemale, hero.HeroMage)}
		if !n.Speaks && giver != 0 {
			parts[i].Speaks, parts[i].NPC = true, giver
		}
		if n.Voice != "" && voices == nil {
			voices = make([]string, len(pages))
		}
		if n.Voice != "" {
			voices[i] = n.Voice
		}
		if reward > 0 && pays(i) {
			parts[i].Body += "\n" + utf8Words(ui.PaymentLine(t.in.Words, reward), selector)
		}
	}
	return EncodeInstallTextFile(mod.TalkParts(parts), selector), voices, true
}
