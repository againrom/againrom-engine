package game

import (
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/mod"
	"againrom/pkg/modui"
	"againrom/pkg/town"
)

// idleWarnings warns of what the mods state and this game takes without an
// effect. The rooms of the towns, with the mods' own in, and the world map's
// description answer; no row is refused, since the other game may use it.
func (f *FrontEnd) idleWarnings(d mod.Data, missions mod.MissionData, views []modui.Entry) (warnings mod.Warnings) {
	book := f.Campaign.Value().Towns
	if f.Archives != nil {
		profile := f.Archives.Base.Profile
		if book == nil {
			book = townBookOf(profile)
		}
		warnings = idleRoads(missions, WorldMapDescriptionFor(profile))
	}
	if rooms := book.rooms(); len(rooms) > 0 {
		warnings = append(warnings, idlePages(views, rooms)...)
		warnings = append(warnings, idleReports(missions, rooms)...)
	}
	warnings = append(warnings, f.crowdedRooms()...)
	if f.Table != nil {
		warnings = append(warnings, idleFigures(d.Towns, book.offerRows(), f.Table.NPCCatalog)...)
	}
	return warnings
}

// rooms are the rooms of b's towns, town after town.
func (b *townBook) rooms() (out []town.RoomSpec) {
	c := b.entries()
	if c == nil {
		return nil
	}
	for _, e := range c.Towns {
		if d := b.descriptions[e.Description]; d != nil {
			out = append(out, d.Rooms...)
		}
	}
	return out
}

// idlePages warns of each script page of the school where no town has one.
func idlePages(views []modui.Entry, rooms []town.RoomSpec) (warnings mod.Warnings) {
	school := modui.TownPlace("school")
	if slices.ContainsFunc(rooms, func(r town.RoomSpec) bool { return modui.TownPlace(r.Name) == school }) {
		return nil
	}
	for _, e := range views {
		if e.Place != school {
			continue
		}
		file, at, _ := strings.Cut(e.Source, ":")
		at, _, _ = strings.Cut(at, ":")
		line, _ := strconv.Atoi(at)
		log := itemFileError(e.Mod, file, line, "ui.entry(%q) of %s: this game has no school, and the page never shows; put it on the square (\"town\"), in the shop (\"shop\") or in the tavern (\"tavern\")", e.Place, e.Name)
		warnings = append(warnings, mod.Refuse("editor.mod.warn.noschool", log, e.Name))
	}
	return warnings
}

// idleReports warns of each report whose room page plays none in any town.
func idleReports(missions mod.MissionData, rooms []town.RoomSpec) (warnings mod.Warnings) {
	var pages, quoted []string
	for _, r := range rooms {
		if runsHook(r.Enter, "mission-report") && slices.Contains(mod.ReportPlaces, r.Page) && !slices.Contains(pages, r.Page) {
			pages, quoted = append(pages, r.Page), append(quoted, strconv.Quote(r.Page))
		}
	}
	if len(pages) == 0 {
		return nil
	}
	use := strings.Join(quoted, ", ")
	for _, m := range missions.Missions {
		if m.Report == "" || m.ReportPlace == "" || slices.Contains(pages, m.ReportPlace) {
			continue
		}
		n, place := m.Number, m.ReportPlace
		log := itemFileError(m.Mod, m.File, m.ReportPlaceLine, "mission %d: report-place = %q: no town of this game has that room, and the report never plays; use %s or leave report-place out", n, place, use)
		warnings = append(warnings, mod.Refuse("editor.mod.warn.reportplace", log, n, place, use).ReadWith(func(rd mod.Reader) (string, []any) {
			return "editor.mod.warn.reportplace", []any{rd.MissionLabel(n), place, use}
		}))
	}
	return warnings
}

// idleRoads warns once of each mission whose row asks for a way into it on a
// map that shows none, naming the row's keys.
func idleRoads(missions mod.MissionData, desc *WorldMapDescription) (warnings mod.Warnings) {
	if desc == nil || desc.leadsIntoMissions() {
		return nil
	}
	for _, m := range missions.Missions {
		keys := strings.Join(m.RoadKeys(), ", ")
		if keys == "" {
			continue
		}
		n := m.Number
		log := itemFileError(m.Mod, m.File, m.RoadLine, "mission %d: %s: in this game a mission opens with no road, scroll or text screen before it; leave the keys out and give the text of its map card in briefing", n, keys)
		warnings = append(warnings, mod.Refuse("editor.mod.warn.road", log, n, keys).ReadWith(func(rd mod.Reader) (string, []any) {
			return "editor.mod.warn.road", []any{rd.MissionLabel(n), keys}
		}))
	}
	return warnings
}

// idleFigures warns of each [[inn]] talk of rows whose speaker record states
// a figure: an inn's seat draws the talk's NPC record.
func idleFigures(d mod.TownData, rows []town.OfferRow, catalog *data.NPCCatalog) (warnings mod.Warnings) {
	for _, r := range d.Offers {
		src, stated := speakerLine(r)
		if !stated || r.Table != town.InnTable {
			continue
		}
		npc, speaker := r.Row.NPC, r.Row.Speaker
		e, _ := catalog.Entry(int32(speaker))
		if e.Figure == "" || !slices.ContainsFunc(rows, func(o town.OfferRow) bool { return o.NPC == npc && o.Speaker == speaker }) {
			continue
		}
		log := src.Errorf("[[inn]] row %v: speaker = %d: its figure %q is not used in this game, the inn's seat shows npc %d; for another figure name another npc", r.Key(), speaker, e.Figure, npc)
		warnings = append(warnings, mod.Refuse("editor.mod.warn.innfigure", log, npc, speaker, e.Figure))
	}
	return warnings
}
