package game

import (
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/render/terrain"
	"errors"
	"fmt"
	"slices"
)

// editorContext is the definition table and the tileset the editor reads a
// map by: the install's own, or a mod's admitted fork of them.
type editorContext struct {
	table *mapload.Table
	tiles *terrain.Tileset
}

// laidContext is a mod's context the editor reads by, with the context it
// was laid over.
type laidContext struct {
	mod, under editorContext
}

// contextBase is the context a mod's fork is built from: the one a laid mod
// context covers, else the table and tileset the editor holds now.
func (x *MapInspector) contextBase() editorContext {
	if l := x.laid; l != nil && l.mod.table == x.table && l.mod.tiles == x.tiles {
		return l.under
	}
	return editorContext{table: x.table, tiles: x.tiles}
}

// setEditorMod makes m the mod the editor works in and reads by: m's admitted
// context when it has one, else the context beneath any laid one.
func (x *MapInspector) setEditorMod(m *editorMod) {
	base := x.contextBase()
	x.mod = m
	next, laid := base, (*laidContext)(nil)
	if m != nil && m.context != nil {
		next, laid = *m.context, &laidContext{mod: *m.context, under: base}
	}
	x.laid = laid
	if next.table == x.table && next.tiles == x.tiles {
		return
	}
	x.table, x.tiles = next.table, next.tiles
	// The choices, swatches and tiers read the table and the tileset; they are
	// built again from the context now in use.
	x.swatches, x.recordOptions, x.itemGroups = nil, nil, nil
	x.identities, x.mercenaryLevels, x.identityDraws, x.identityMission = nil, nil, nil, 0
	// The placed people's sheets are drawn from the table's rows.
	x.placedArts = nil
	if x.tiers != nil {
		x.tiers = &tierCache{}
	}
}

// admittedFork is the one mod context the editor builds, the route the
// game's launch takes: a fork of the install's table and archives with the
// mods' install files served, their rules set by SetMods and their data
// applied by SetModData. Admission before a package is written and the
// context a mod opens in both read it. It answers nil with no install table
// or archives open. kept are the answers the rows of the same run gave; nil
// keeps none.
func (x *MapInspector) admittedFork(result modrt.Result, kept *modMapChecks) (*FrontEnd, ModDataReport, error) {
	base := x.contextBase()
	if base.table == nil || x.archives == nil || x.archives.Containers == nil {
		return nil, ModDataReport{}, nil
	}
	c, err := x.installCampaign()
	if err != nil {
		return nil, ModDataReport{}, err
	}
	table, archives := *base.table, *x.archives
	table.Mods = mapload.ModContext{}
	archives.Containers, archives.mods = archives.Containers.Fork(), nil
	archives.mapChecks = kept.within(modMapContext{base: base.table, source: x.archives, language: archives.Base.Profile.Language,
		files: result.Files.Files, towns: result.Towns})
	f := &FrontEnd{InstallResources: InstallResources{Table: &table, Archives: &archives, Campaign: resolved(c, nil), Humans: table.Humans,
		Units: cloneCandidateUnits(x.units)}}
	if x.font != nil {
		f.Font = resolved(x.font, nil)
	}
	if !result.Files.Empty() {
		if err := x.serveModFiles(f, result.Files); err != nil {
			return nil, ModDataReport{}, err
		}
		defs, err := LoadDefinitionsOf(f.Archives.Containers, f.Archives.Base.Profile)
		if err != nil {
			return nil, ModDataReport{}, err
		}
		f.Table, f.Humans = defs.Table, defs.Table.Humans
	}
	f.Bodies, _ = ReadBodyList(f.Archives.Containers)
	if err := f.SetMods(result.Rules, result.Set, false); err != nil {
		return nil, ModDataReport{}, err
	}
	report, err := f.SetModData(result.Data)
	if err != nil {
		return nil, report, err
	}
	return f, report, nil
}

// contextError is err in the window's words where the install lacks what the
// mods' bodies are checked against, else err's own text.
func (x *MapInspector) contextError(err error) string {
	if errors.Is(err, errModBodiesInstall) {
		return x.word("editor.mod.err.bodyinstall")
	}
	return err.Error()
}

// openModContext runs the mod m names and builds its admitted fork, for the
// base of the install at root. It answers the issue that keeps the mod in
// the context beneath, empty when the fork was built or none can be.
//
// A mod the game refuses for its missions still opens: the missions are the
// document the editor edits, and Save admits them again. The refusal is kept
// for the overview and the context holds every other kind.
func (x *MapInspector) openModContext(m *editorMod, e mod.Entry, root string, view draftView, draft *editorWorkspaceState) string {
	base := BaseID(InspectInstall(root))
	m.base = base
	result, err := modrt.Load([]mod.Entry{e}, base, nil, modrt.Options{})
	if err != nil {
		return err.Error()
	}
	lang := modrt.LanguageFor(base)
	if view.drafts != nil {
		r, err := m.dataReader(lang, view.Draft)
		if err != nil {
			return err.Error()
		}
		r.Dir = m.dir
		if err := mod.OverlayDrafts(r, &result.Data, view); err != nil {
			return err.Error()
		}
	}
	if err := draftTerrain(&result, m, lang, view); err != nil {
		return err.Error()
	}
	m.loaded, m.checks = &result, &modMapChecks{}
	issue := ""
	if err := checkMissionProjection(x.word, m.described.Missions, result.Missions); err != nil {
		issue = err.Error()
	}
	admission := result
	if draft != nil && draft.Project != nil {
		candidate := result
		if x.campaignDraftRows(&candidate, draft, view) == nil {
			admission = candidate
		}
	}
	f, report, err := x.admittedFork(admission, m.checks)
	if err != nil && !admission.Missions.Empty() {
		m.refusal = x.contextError(err)
		others := admission
		others.Missions = mod.MissionData{}
		f, report, err = x.admittedFork(others, m.checks)
	}
	if err != nil {
		return x.contextError(err)
	}
	m.report = report
	if f == nil {
		m.catalog = characterCatalog(x.contextBase().table)
		return issue
	}
	m.context = &editorContext{table: f.Table, tiles: terrain.LoadTileset(f.Archives.Containers)}
	m.catalog = characterCatalog(f.Table)
	m.fileOverrides = f.ModFileOverrides()
	m.flow = forkFlow(f)
	return issue
}

// draftTerrain puts the project's drafts of files/ over result, the run of
// mod m's folder on an install of language lang with the drafts of the data
// kinds over it, and counts the strips m holds. With drafts, a group whose
// four strips are not all held stays out of the context with its strips:
// the brush offers a group once it is whole, and the save's admission
// refuses it in the check's words.
func draftTerrain(result *modrt.Result, m *editorMod, lang string, view draftView) error {
	files := result.Files.Files
	drafted := view.drafts != nil
	if drafted {
		var err error
		if files, err = mod.OverlayInstallFiles(m.id, lang, files, view); err != nil {
			return err
		}
	}
	m.strips = map[int][4]int{}
	for _, f := range files {
		if g, b, ok := terrain.ModGroupStrip(mod.FoldAddress(f.Address)); ok {
			held := m.strips[g]
			if s, err := terrain.ReadStrip(f.Bytes); err == nil {
				held[b] = len(s.SubCells)
			}
			m.strips[g] = held
		}
	}
	if !drafted {
		return nil
	}
	whole := func(g int) bool { held := m.strips[g]; return !slices.Contains(held[:], 0) }
	result.Terrain.Groups = slices.DeleteFunc(slices.Clone(result.Terrain.Groups), func(g mod.TerrainGroup) bool { return !whole(g.Group) })
	result.Files.Files = slices.DeleteFunc(files, func(f mod.InstallFile) bool {
		g, _, ok := terrain.ModGroupStrip(mod.FoldAddress(f.Address))
		_, row := result.Terrain.Group(g)
		return ok && !row
	})
	return nil
}

// modMissions is the one mission set of a mod the editor works in: rows and
// described's map files, joined by mod.MissionData.Listed as the install
// answers. A refusal answers the rows alone.
func (x *MapInspector) modMissions(described mod.MissionData, rows []mod.Mission) (mod.MissionData, error) {
	d := described.WithMissions(rows)
	listed, _, err := d.Listed(x.missionAnswer())
	if err != nil {
		return d, err
	}
	return listed, nil
}

// missionAnswer is the game's test (campaignMap) over the install's
// archives; nil with none open, so every number-named map is listed.
func (x *MapInspector) missionAnswer() func(n int) error {
	flow := x.installFlow()
	if flow == nil {
		return nil
	}
	f := &FrontEnd{InstallResources: InstallResources{Archives: x.archives, Campaign: resolved(flow.campaign, nil)}}
	return func(n int) error {
		if err, ok := x.missionHeld[n]; ok {
			return err
		}
		if x.missionHeld == nil {
			x.missionHeld = map[int]error{}
		}
		x.missionHeld[n] = f.campaignMap(n)
		return x.missionHeld[n]
	}
}

// description is the description m read at open; empty with no mod.
func (m *editorMod) description() mod.MissionData {
	if m == nil {
		return mod.MissionData{}
	}
	return m.described
}

// forkFlow is an admitted fork's campaign flow, at open and for the draft.
func forkFlow(f *FrontEnd) *campaignFlow {
	return newCampaignFlow(f.Campaign.Value(), tableMissions(f.Table))
}

func (s *mapInspectionEdits) draftModContext(w *editorWorkspaceState) error {
	x := s.inspector
	if x.mod == nil {
		return nil
	}
	next := *x.mod
	next.context, next.report, next.fileOverrides, next.refusal = nil, ModDataReport{}, nil, ""
	next.flow, next.filesCheck = nil, nil
	next.files = slices.Clone(x.mod.files)
	tree, err := mod.OpenTree(next.dir)
	if err != nil {
		return err
	}
	files := map[string][]byte(nil)
	if w != nil && w.Project != nil {
		files = w.Project.Files
	}
	if err := next.readInventory(tree, files); err != nil {
		return err
	}
	root := ""
	if x.archives != nil {
		root = x.archives.Root
	}
	if issue := x.openModContext(&next, mod.Load(next.dir), root, projectView(next.files, files), w); issue != "" {
		return fmt.Errorf("%s: %s", fmt.Sprintf(x.word("editor.mod.err.mod"), next.id), issue)
	}
	x.setEditorMod(&next)
	s.speakers = nil
	return nil
}

func (x *MapInspector) loadCampaign() (Campaign, error) {
	return campaignOf(x.installGame()).loadCampaign(x.archives.Containers)
}

// installCampaign is the install's campaign as the editor reads it: the
// registry's, or for a game whose campaign is a scenario bank with no
// registry file, the missions its archive holds maps of.
func (x *MapInspector) installCampaign() (Campaign, error) {
	c, err := x.loadCampaign()
	if x.installGame().Edition().HasRegistry() {
		return c, err
	}
	for _, e := range x.Maps {
		if n, ok := missionNumber(e); ok {
			c.Main = append(c.Main, n)
		}
	}
	slices.Sort(c.Main)
	return c, nil
}

func (m *editorMod) dataReader(lang string, draft func(string) ([]byte, bool)) (mod.DataReader, error) {
	r := mod.DataReader{Mod: m.id, Lang: lang, Draft: draft}
	var decl []mod.Setting
	var err error
	if src, drafted := draft(mod.SettingsName); drafted {
		if src != nil {
			decl, err = mod.ParseSettings(src)
		}
	} else if m.dir != "" {
		decl, err = mod.LoadSettings(m.dir)
	}
	if err != nil {
		return r, err
	}
	r.Settings, err = mod.ResolveSettings(m.id, decl, nil)
	return r, err
}
