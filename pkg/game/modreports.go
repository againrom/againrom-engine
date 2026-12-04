package game

import (
	"fmt"
	"maps"
	"slices"

	"againrom/pkg/locale"
	"againrom/pkg/mod"
)

// modReportStore is the campaign's reports of mod missions, keyed by the mod
// that declares the mission, each list ascending by mission (DIV-5771). A
// win of a mission whose row names a report adds it waiting; the town's talk
// room plays a waiting report once and marks it played. It lives on the
// Town for one campaign run beside the globals store, and the mod mark
// writes it as reports. The store is replaced whole and never edited in
// place, so a copied Town keeps its own.
type modReportStore map[string][]modReport

// modReport is one mission's report: the mission and whether it played.
type modReport struct {
	Mission int  `json:"mission"`
	Played  bool `json:"played,omitempty"`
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
			if !r.Played {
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
// is empty, an empty list, or a mission outside 1..65535 or out of ascending
// order is refused.
func markedReports(m modReportStore) (modReportStore, error) {
	for id, list := range m {
		if id == "" || len(list) == 0 {
			return nil, fmt.Errorf("the mod mark holds %d reports under mod %q", len(list), id)
		}
		prior := 0
		for _, r := range list {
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
		payload, ok := t.reportTalk(*m)
		if !ok {
			continue
		}
		if _, opened := t.startInnTalk(t.innProfile(), innTalkRequest{building: TownTavern, plain: true, loaded: true, payload: payload}); opened {
			home.reports = home.reports.played(w.mod, w.mission)
			return
		}
	}
}

// reportTalk is m's report dialogue as a talk text of the install: one part
// per page, its speaker the page's, its words the page's in the install's
// language for the party's hero, encoded into the install's bytes.
func (t *townScreen) reportTalk(m mod.Mission) ([]byte, bool) {
	pages, err := m.ReportPages()
	if err != nil || len(pages) == 0 || t.in.Archives == nil || t.in.Archives.Containers == nil {
		return nil, false
	}
	selector := LanguageSelector(t.in.Archives.Containers)
	lang := ""
	if l, ok := locale.BySelector(selector); ok {
		lang = l.Code
	}
	hero := t.talkAudience()
	parts := make([]mod.TalkPart, len(pages))
	for i, n := range pages {
		parts[i] = mod.TalkPart{Speaks: n.Speaks, NPC: n.Speaker, Body: n.TextFor(lang, hero.HeroFemale, hero.HeroMage)}
	}
	return EncodeInstallTextFile(mod.TalkParts(parts), selector), true
}
