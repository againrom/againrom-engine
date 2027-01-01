package game

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/herokind"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/ui"
)

func campaignFieldKey(key string) bool {
	return key == "AutoGetMission" || key == "landing" || key == "guest" || key == "chapter" ||
		key == "gold" || key == "class" || key == "sex" || key == "report" || key == "route_color" || rowTableKey(key)
}

// missionFieldKey reports that key is one of the shared Mission block's
// fields, not only the subset the campaign page writes itself.
func missionFieldKey(key string) bool {
	return campaignFieldKey(key) || key == "kind" || key == "key" || key == "number" || key == "after" || isMissionTextKey(key)
}

func (s *mapInspectionEdits) campaignRow(w *editorWorkspaceState, n int) (int, error) {
	for i, m := range w.Project.Missions {
		if m.Number == n {
			if m.Off {
				return -1, wordErr("editor.graph.err.campaign", n)
			}
			if m.ByFileName() {
				w.Project.Missions[i] = mod.Mission{Mod: m.Mod, File: mod.MissionsFile, Key: s.campaignKey(w, n),
					Kind: mod.MissionCampaign, Number: n, Map: m.Map, MapBytes: m.MapBytes}
			}
			return i, nil
		}
	}
	flow := s.inspector.installFlow()
	if flow == nil || !flow.campaign.holds(n) {
		return -1, wordErr("editor.graph.err.campaign", n)
	}
	m := mod.Mission{Mod: w.Package.ID, File: mod.MissionsFile, Kind: mod.MissionCampaign, Number: n, Key: s.campaignKey(w, n)}
	w.Project.Missions = append(w.Project.Missions, m)
	return len(w.Project.Missions) - 1, nil
}

func (s *mapInspectionEdits) campaignKey(w *editorWorkspaceState, n int) string {
	return freeMissionKey(w.Project.Missions, "mission"+strconv.Itoa(n))
}

func (s *mapInspectionEdits) campaignFields(scope string) []ui.InspectionField {
	if s.prepareWorkspace() != nil || s.workspace.Project == nil || s.inspector.mod == nil {
		return nil
	}
	n, _ := strconv.Atoi(strings.TrimPrefix(scope, "campaign."))
	offers := s.graphOffers()
	w := cloneWorkspace(s.workspace)
	i, err := s.campaignRow(w, n)
	if err != nil {
		return offers
	}
	w.Project.Selected = i
	s.makeRow(w, i)
	w.Package = modPackageSpec(w.Project.Missions[i], w.Package)
	trial := *s
	trial.workspace = w
	var out []ui.InspectionField
	editable := s.campaignLocked() == nil
	if editable {
		out = trial.missionLinkFields(n, w.Project.Missions[i])
	}
	out = append(out, trial.missionFields(w, &w.Package)...)
	return append(out, offers...)
}

func (s *mapInspectionEdits) campaignLocked() error {
	x := s.inspector
	if x.mod == nil || s.workspace == nil || s.workspace.Project == nil {
		return wordErr("editor.graph.readonly")
	}
	if stock := x.installFlow(); stock == nil || x.graphUnread(stock.campaign) {
		return wordErr("editor.graph.unread")
	}
	return nil
}

func (s *mapInspectionEdits) setCampaignField(scope, key, value string) (*ui.InspectionDocument, error) {
	x := s.inspector
	if err := s.prepareWorkspace(); err != nil {
		return nil, err
	}
	if err := s.campaignLocked(); err != nil {
		return nil, err
	}
	n, err := strconv.Atoi(strings.TrimPrefix(scope, "campaign."))
	if err != nil {
		return nil, err
	}
	switch key {
	case "place", "remove":
		if s.addedRow(s.workspace, n) < 0 {
			return nil, wordErr("editor.graph.err.campaign", n)
		}
		if key == "remove" && value != "confirmed" {
			return nil, &ui.WorkspaceConfirmation{Action: key, Confirm: x.word("editor.graph.remove"), Message: fmt.Sprintf(x.word("editor.graph.removeask"), n)}
		}
		return s.changePlace(n, key, value)
	}
	return s.changeWorkspace(func(w *editorWorkspaceState) error {
		return s.editCampaignField(w, n, key, value)
	})
}

// editCampaignField sets key of the graph's mission n in w as the Graph
// page's mission fields set it; the chosen row stays chosen and the game's
// mod reader admits the rows the edit leaves.
func (s *mapInspectionEdits) editCampaignField(w *editorWorkspaceState, n int, key, value string) error {
	heroes := herokind.Every
	if key == "AutoGetMission" {
		var err error
		if heroes, value, err = cutHeroes(value); err != nil {
			return err
		}
		if value == "0" {
			value = ""
		}
	}
	if i := s.addedRow(w, n); i >= 0 && !w.Project.Missions[i].Campaign() && key == "AutoGetMission" {
		m := w.Project.Missions[i]
		if err := s.placeMission(w, n, missionPlacement{op: "place", place: addMapForm{afterMission: true, after: m.After}, number: strconv.Itoa(n)}); err != nil {
			return err
		}
	}
	var auto *int
	var links []mod.AutoLink
	if heroes != herokind.Every {
		var err error
		if auto, links, err = s.linkHeroes(w, n, heroes, value); err != nil {
			return err
		}
	}
	selected, pack := w.Project.Selected, w.Package
	i, err := s.campaignRow(w, n)
	if err != nil {
		return err
	}
	w.Project.Selected = i
	s.makeRow(w, i)
	w.Package = modPackageSpec(w.Project.Missions[i], pack)
	trial := *s
	trial.workspace = w
	switch {
	case heroes != herokind.Every:
		w.Package.AutoGetMission, w.Package.Links = auto, links
	case !missionFieldKey(key):
		err = wordErr("editor.mod.err.packagefield", key)
	default:
		if key != "AutoGetMission" && !rowTableKey(key) {
			err = trial.offeredMissionField(w, key)
		}
		if err == nil {
			err = trial.editPackageField(w, key, value)
		}
	}
	if err != nil {
		return err
	}
	// The held dialogues belong to the open map, not to row i: the edit's end
	// files them at that map's own place.
	held := w.Dialogues
	w.Dialogues = nil
	trial.syncModDocument(w, w.Pages, w.Variables, false)
	w.Dialogues = held
	edited := w.Package
	w.Project.Selected, w.Package = selected, pack
	if selected == i {
		w.Package = edited
	}
	flow, err := s.missionDraft(w)
	if err != nil {
		return err
	}
	// Only the edited row takes the admitted form, and only its content: the
	// files the reader read and the lines it found them on stay the row's
	// own, or the row reads as changed when its content is the saved one.
	row := w.Project.Missions[i]
	for _, admitted := range flow.missions.Missions {
		if row.Mod == admitted.Mod && row.Number == admitted.Number && row.RowID() == admitted.RowID() {
			took := mod.CloneMission(admitted)
			took.MapBytes, took.TextFiles, took.OtherLanguageTexts, took.DialogueFiles = row.MapBytes, row.TextFiles, row.OtherLanguageTexts, row.DialogueFiles
			took.Line, took.PartyLine, took.OffLine, took.AdjustLine = row.Line, row.PartyLine, row.OffLine, row.AdjustLine
			took.AutoLine, took.AfterLine, took.ReportLine = row.AutoLine, row.AfterLine, row.ReportLine
			took.ReportPlaceLine, took.RoadLine = row.ReportPlaceLine, row.RoadLine
			w.Project.Missions[i] = took
			break
		}
	}
	if selected >= 0 {
		w.Package = modPackageSpec(w.Project.Missions[selected], w.Package)
	}
	return nil
}

// missionDraft admits parsed project rows without publishing files or context.
func (s *mapInspectionEdits) missionDraft(w *editorWorkspaceState) (*campaignFlow, error) {
	f, _, err := s.missionFork(w)
	if err != nil {
		return nil, err
	}
	if f == nil {
		return nil, wordErr("editor.graph.unbuilt")
	}
	return forkFlow(f), nil
}

// missionFork is the fork the project rows of w build and the report of the
// run that built it, published nowhere.
func (s *mapInspectionEdits) missionFork(w *editorWorkspaceState) (*FrontEnd, ModDataReport, error) {
	x := s.inspector
	view := projectView(x.mod.files, w.Project.Files)
	if x.mod.loaded == nil {
		return nil, ModDataReport{}, wordErr("editor.graph.unbuilt")
	}
	result := *x.mod.loaded
	if err := x.campaignDraftRows(&result, w, view); err != nil {
		return nil, ModDataReport{}, err
	}
	// The project's install files stand over the mod's own, so a talk text
	// the draft holds is served to the check.
	files, err := overlayProjectFiles(x.mod.id, w.Package.Manifest.Density(), modrt.LanguageFor(x.mod.base), result.Files.Files, view)
	if err != nil {
		return nil, ModDataReport{}, err
	}
	result.Files.Files = files
	return x.admittedFork(result, x.mod.checks)
}

func overlayProjectFiles(id string, density int, lang string, files []mod.InstallFile, view draftView) ([]mod.InstallFile, error) {
	var own, rest []mod.InstallFile
	for _, f := range files {
		if f.Mod == id {
			own = append(own, f)
		} else {
			rest = append(rest, f)
		}
	}
	own, err := mod.OverlayInstallFiles(id, density, lang, own, view)
	if err != nil {
		return nil, err
	}
	return append(rest, own...), nil
}

func (x *MapInspector) campaignDraftRows(result *modrt.Result, w *editorWorkspaceState, view draftView) error {
	d := w.Project
	src, err := writeHeld(mod.MissionsFile, d.Source, d.data())
	if err != nil {
		return err
	}
	look, err := d.textLookup(x.pageLanguage())
	if err != nil {
		return err
	}
	parsed, err := mod.ParseMissions(w.Package.ID, mod.MissionsFile, src, look, x.pageLanguage())
	if err != nil {
		return err
	}
	project, err := x.modMissions(x.mod.description(), parsed.Missions)
	if err != nil {
		return err
	}
	if err := x.missionFiles(project.Missions, view); err != nil {
		return err
	}
	result.Missions = result.Missions.WithProjectRows(w.Package.ID, project.Missions, parsed.Points)
	result.Missions.Requires = mod.RequiresOf(result.Ordered)
	if x.joinsAtInn() {
		// The inn's rows and the joins that wait for them are judged together.
		held, err := x.heldRows(d, nil, mod.CompanionsFile)
		if err != nil {
			return err
		}
		result.Companions = result.Companions.WithProjectRows(w.Package.ID, held.Companions.Joins)
	}
	towns, changed, err := d.townsDraft()
	if err != nil {
		return err
	}
	if !changed {
		disk, err := modDataFile(x.mod.dir, mod.TownsFile)
		if err != nil {
			return err
		}
		changed = !bytes.Equal(towns, disk)
	}
	if changed {
		return withTownRows(w.Package.ID, x.mod.dir, result, towns, view, look)
	}
	return numberTownRows(w.Package.ID, result)
}

// numberTownRows gives result's offer rows of mod id that name a mission by
// key the numbers of result's mission rows: a mission renumbered alone leaves
// the towns file as it was.
func numberTownRows(id string, result *modrt.Result) error {
	result.Towns.Offers = slices.Clone(result.Towns.Offers)
	return mod.NumberOffers(id, mod.TownsFile, result.Missions, result.Towns.Offers)
}

// withTownRows is result with its offer records replaced by the towns file
// src, read as the game reads the file, so a check refuses a row with its
// file and line: a tavern row's mission key and talk resolve against
// result's missions and the mod's dialogue folder at dir under view's drafts,
// as the files its towns name do.
func withTownRows(id, dir string, result *modrt.Result, src []byte, view draftView, look func(string) (string, bool)) error {
	records, offers, err := mod.ParseTowns(id, mod.TownsFile, src)
	if err != nil {
		return err
	}
	mod.ResolveTownNames(records, look)
	talks, err := mod.ModTalks(dir, view.drafts)
	if err != nil {
		return err
	}
	result.Towns.Dialogues = maps.Clone(result.Towns.Dialogues)
	if result.Towns.Dialogues == nil {
		result.Towns.Dialogues = map[string]map[string][]byte{}
	}
	result.Towns.Dialogues[id] = talks
	files := mod.DataReader{Mod: id, Dir: dir, Draft: view.Draft}
	if err := mod.ResolveTavernRows(files, &result.Data, mod.TownsFile, offers); err != nil {
		return err
	}
	if err := mod.ResolveTownFiles(files, mod.TownsFile, records); err != nil {
		return err
	}
	towns := &result.Towns
	towns.Records = append(slices.DeleteFunc(slices.Clone(towns.Records), func(r mod.TownRecord) bool { return r.Mod == id }), records...)
	towns.Offers = append(slices.DeleteFunc(slices.Clone(towns.Offers), func(r mod.OfferRecord) bool { return r.Mod == id }), offers...)
	return nil
}
