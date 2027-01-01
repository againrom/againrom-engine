package game

import (
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/render/terrain"
	"againrom/pkg/screenart"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
	"againrom/pkg/words"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"maps"
	"slices"
)

// editorContext is the definition table and the tileset the editor reads a
// map by: the install's own, or a mod's admitted fork of them.
type editorContext struct {
	table *mapload.Table
	tiles *terrain.Tileset
	// structures is the structure set the palettes and the map read; a mod
	// that declares structures holds the install's set with its own added.
	structures *terrain.StructureSet
	// statics is the object set the map reads; a mod that declares objects
	// holds the install's set with its own added, and objectRows its list.
	statics    *terrain.StaticSet
	objectRows []ui.BrushObject
	// units is the unit set the map draws by; a mod that declares
	// creatures holds the install's set with its own added.
	units *terrain.UnitSet
	// shown is the archives a mod's pictures are read from, nil for the
	// install's; files is the digest of the files the mods replace.
	shown *Archives
	files string
}

// editorArt is the map art decoded from the files a mod replaces, kept while
// those have the same bytes.
type editorArt struct {
	files      string
	units      *terrain.UnitSet
	structures *terrain.StructureSet
	statics    *terrain.StaticSet
}

// editorPictures are the pictures the editor cut from the context in use,
// dropped together when another is laid.
type editorPictures struct {
	swatches       []*image.RGBA // the terrain list's pictures, by Palette row; nil until first asked
	recordPictures map[string]map[int64]*image.RGBA
	// identityDraws is each person's map sprite by value, built with the
	// identities; nil until first asked.
	identityDraws map[int64]personDraw
	// placedArts is the last map's placed people's sheets (placedArt).
	placedArts *placedArtCache
	// speakerPictures and speakerFigures are the speaker list's class
	// portraits by address and composed figures by figure and worn set.
	speakerPictures map[string]*image.RGBA
	speakerFigures  map[figureCacheKey]*image.RGBA
	// spellArt is the book art, icons and spell names the spells page draws
	// with, nil until first asked.
	spellArt *spellsLook
	// pickPictures are the pictures of the editor's picture strips: bodies by
	// name and sheet, tavern figures by figure, read once.
	pickPictures map[string]*image.RGBA
	// worldArt is the world map as the game loads it, nil until first asked.
	worldArt *worldMapAssets
}

// picturesFrom is the archives the editor's pictures are read from: those of
// the laid mod, which serve what the game serves, else the install's.
func (x *MapInspector) picturesFrom() *Archives {
	if l := x.laid; l != nil && l.mod.shown != nil {
		return l.mod.shown
	}
	return x.archives
}

// pictureDensity is the highest density of the pictures the laid mod brought.
func (x *MapInspector) pictureDensity() int {
	if a := x.picturesFrom(); a != nil {
		return a.mods.density()
	}
	return 1
}

// replacedFiles is a digest of the files in files that change what the editor
// draws, "" for none. A sheet of a dense mod that comes in parts is named by
// mod.Stamp, not read whole.
func replacedFiles(files mod.FileData) string {
	sum, any := sha256.New(), false
	for _, f := range files.Files {
		if f.Kind == mod.FileSound || f.Kind == mod.FileText {
			continue
		}
		any = true
		fmt.Fprintf(sum, "%q %d %d %d\n", mod.FoldAddress(f.Address), f.Density, len(f.Bytes), len(f.Frames)+len(f.FrameParts))
		sum.Write(f.Bytes)
		if f.Parts != nil {
			fmt.Fprintf(sum, "%q ", f.File)
			mod.Stamp(sum, f.Parts)
		}
		for _, n := range slices.Sorted(maps.Keys(f.FrameParts)) {
			fmt.Fprintf(sum, "%q %d ", f.File, n)
			mod.Stamp(sum, f.FrameParts[n])
		}
		for _, n := range slices.Sorted(maps.Keys(f.Frames)) {
			fmt.Fprintf(sum, "%d %d\n", n, len(f.Frames[n]))
			sum.Write(f.Frames[n])
		}
	}
	if !any {
		return ""
	}
	return string(sum.Sum(nil))
}

// laidContext is a mod's context the editor reads by, with the context it
// was laid over.
type laidContext struct {
	mod, under editorContext
}

// contextBase is the context a mod's fork is built from: the one a laid mod
// context covers, else the table and tileset the editor holds now.
func (x *MapInspector) contextBase() editorContext {
	if l := x.laid; l != nil && l.mod.table == x.table && l.mod.tiles == x.tiles && l.mod.structures == x.structures && l.mod.statics == x.statics && l.mod.units == x.units {
		return l.under
	}
	return editorContext{table: x.table, tiles: x.tiles, structures: x.structures, statics: x.statics, objectRows: x.objectRows, units: x.units}
}

// setEditorMod makes m the mod the editor works in and reads by: m's admitted
// context when it has one, else the context beneath any laid one.
func (x *MapInspector) setEditorMod(m *editorMod) {
	base := x.contextBase()
	drawn := ""
	if x.laid != nil {
		drawn = x.laid.mod.files
	}
	x.mod = m
	next, laid := base, (*laidContext)(nil)
	if m != nil && m.context != nil {
		next, laid = *m.context, &laidContext{mod: *m.context, under: base}
	}
	x.laid = laid
	if next.table == x.table && next.tiles == x.tiles && next.structures == x.structures && next.statics == x.statics && next.units == x.units {
		return
	}
	x.table, x.tiles, x.structures, x.statics, x.objectRows, x.units = next.table, next.tiles, next.structures, next.statics, next.objectRows, next.units
	// The choices, pictures and tiers read the context; they are built again
	// from the one now in use. The world map and the sacks read files alone.
	x.recordOptions, x.itemGroups = nil, nil
	x.identities, x.mercenaryLevels, x.identityMission = nil, nil, 0
	world := x.worldArt
	x.editorPictures = editorPictures{}
	if next.files == drawn {
		x.worldArt = world
	} else if a := x.picturesFrom(); a != nil {
		x.sacks = LoadSackFrames(a.Containers)
	}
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
		files: result.Files.Files, towns: result.Towns, dolls: result.Data.Dolls.Dolls, documents: result.Documents})
	served, defs := &archives, &Definitions{Table: &table}
	var sounds *SoundBank
	if soundFiles := x.forkedInstallSounds(); soundFiles != nil {
		sounds, _ = soundBankOver(soundFiles)
	}
	if !result.Files.Empty() {
		var soundFiles *vfs.FS
		if sounds != nil {
			soundFiles = sounds.src
		}
		if served, err = serveModFiles(served, result.Files, soundFiles); err != nil {
			return nil, ModDataReport{}, err
		}
	}
	if _, _, ok := modSource(served, ScenarioRegistry); ok {
		if c, err = x.installCampaignFrom(served.Containers); err != nil {
			return nil, ModDataReport{}, err
		}
	}
	if err := checkModCampaignFrame(served, c); err != nil {
		return nil, ModDataReport{}, err
	}
	// The editor's own map art and font stand in the fork while the mods
	// replace no file; replaced files are decoded as the game decodes them.
	art := editorArt{units: base.units, structures: base.structures, statics: base.statics}
	if files := replacedFiles(result.Files); files != "" {
		art = editorArt{files: files}
		if x.art != nil && x.art.files == files {
			art = *x.art
		}
	}
	share := readInstallShare(served, art.units)
	if result.Files.Empty() {
		defs.Bodies, _ = ReadBodyList(served.Containers)
	} else if defs, err = loadDefinitionsFor(served.Containers, served.Base.Profile, share.unitClasses, share.unitsErr); err != nil {
		return nil, ModDataReport{}, err
	}
	if art.files == "" || art.units != nil {
		share.units, share.unitsErr = art.units, nil
		share.structures, share.structuresErr = art.structures, nil
		share.statics, share.staticsErr = art.statics, nil
	}
	if art.files != "" && share.units != nil {
		x.art = &editorArt{art.files, share.units, share.structures, share.statics}
	}
	resources, _ := newInstallResources(installInputs{Root: served.Root, Share: share, Defs: defs, Sounds: sounds, Font: x.font,
		Campaign: c})
	f := &FrontEnd{InstallResources: resources}
	if err := f.SetMods(result.Rules, result.Set, false); err != nil {
		return nil, ModDataReport{}, err
	}
	report, err := f.SetModData(result.Data, result.Views...)
	if err != nil {
		return nil, report, err
	}
	return f, report, nil
}

func (x *MapInspector) contextError(err error) string {
	var r *words.Refusal
	if errors.As(err, &r) {
		return r.WordedBy(words.For(x.menuLanguage()), modReader{x: x})
	}
	return err.Error()
}

// openModContext runs the mod m names and builds its admitted fork, for the
// base of the install at root. It answers the issue that keeps the mod in
// the context beneath, nil when the fork was built or none can be.
//
// A mod the game refuses for its missions still opens: the missions are the
// document the editor edits, and Save admits them again. The refusal is kept
// for the overview and the context holds every other kind.
func (x *MapInspector) openModContext(m *editorMod, e mod.Entry, root string, view draftView, draft *editorWorkspaceState) error {
	base := x.archives.BaseID()
	m.base = base
	if draft != nil && draft.Project != nil {
		e.Manifest.Requires = draft.Package.Manifest.Requires
		e.Manifest.PictureDensity = draft.Package.Manifest.Density()
	}
	result, err := x.loadProject(e, base, false)
	if err != nil {
		return err
	}
	lang := modrt.LanguageFor(base)
	if view.drafts != nil {
		r, err := m.dataReader(lang, view.Draft)
		if err != nil {
			return err
		}
		r.Dir = m.dir
		if err := mod.OverlayDrafts(r, &result.Data, view); err != nil {
			return err
		}
	}
	if err := draftTerrain(&result, m, e.Manifest.Density(), lang, view); err != nil {
		return err
	}
	m.loaded = &result
	if m.checks == nil {
		m.checks = &modMapChecks{}
	}
	issue := checkMissionProjection(x.word, m.described.Missions, result.Missions, m.id)
	admission := result
	if draft != nil && draft.Project != nil {
		candidate := result
		if x.campaignDraftRows(&candidate, draft, view) == nil {
			admission = candidate
		}
	}
	f, report, err := x.admittedFork(admission, m.checks)
	if err != nil && !admission.Missions.Empty() {
		m.refusal, m.refusalCause = err.Error(), err
		others := admission
		others.Missions = mod.MissionData{}
		f, report, err = x.admittedFork(others, m.checks)
	}
	if err != nil {
		return err
	}
	m.report = report
	if f == nil {
		m.catalog = characterCatalog(x.contextBase().table)
		return issue
	}
	below := x.contextBase()
	files := replacedFiles(result.Files)
	drawn := files != ""
	structures := below.structures
	if !result.Data.Structures.Empty() || drawn && f.Structures != nil {
		structures = f.Structures
	}
	statics, objectRows := below.statics, below.objectRows
	if !result.Data.Objects.Empty() || drawn && f.Statics != nil {
		statics = f.Statics
		objectRows = objectBrushRows(x.objects, f.Statics)
	}
	units := below.units
	if !result.Data.Creatures.Empty() || drawn && f.Units != nil {
		units = f.Units
	}
	// The art library of a copy still reads the install's own containers.
	shown := *f.Archives
	shown.art, shown.townArt = screenart.NewLibrary(screenArtSource{shown.Containers}), nil
	m.context = &editorContext{table: f.Table, tiles: loadTiles(f.Archives), structures: structures, statics: statics, objectRows: objectRows, units: units, shown: &shown, files: files}
	m.catalog = characterCatalog(f.Table)
	m.fileOverrides = f.ModFileOverrides()
	m.flow = forkFlow(f)
	return issue
}

// draftTerrain puts the project's drafts of files/ over result, the run of
// mod m's folder, whose manifest states density, on an install of language
// lang with the drafts of the data kinds over it, and counts the strips m
// holds. With drafts, a group whose four strips are not all held stays out of
// the context with its strips:
// the brush offers a group once it is whole, and the save's admission
// refuses it in the check's words.
func draftTerrain(result *modrt.Result, m *editorMod, density int, lang string, view draftView) error {
	files := result.Files.Files
	drafted := view.drafts != nil
	if drafted {
		var err error
		if files, err = overlayProjectFiles(m.id, density, lang, files, view); err != nil {
			return err
		}
	}
	m.strips = map[int][4]int{}
	for _, f := range files {
		if g, b, ok := terrain.ModGroupStrip(mod.FoldAddress(f.Address)); ok {
			held := m.strips[g]
			if _, s, err := readModStrip(f); err == nil {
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
	flow := newCampaignFlow(f.Campaign.Value(), tableMissions(f.Table))
	flow.in = &InstallResources{Archives: f.Archives, Table: f.Table, Font: f.Font, Words: f.Words}
	return flow
}

func (s *mapInspectionEdits) draftModContext(w *editorWorkspaceState) error {
	x := s.inspector
	if x.mod == nil {
		return nil
	}
	next := *x.mod
	next.context, next.report, next.fileOverrides, next.refusal = nil, ModDataReport{}, nil, ""
	next.contextIssue, next.contextCause, next.refusalCause, next.loaded = "", nil, nil, nil
	next.flow, next.filesCheck, next.numbers = nil, nil, nil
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
	entry := mod.Load(next.dir)
	if entry.Err != nil {
		_, why := mod.UnreadRefusal(entry)
		return errors.New(x.contextError(why))
	}
	if issue := x.openModContext(&next, entry, root, projectView(next.files, files), w); issue != nil {
		if w == nil || s.workspace == nil || slices.Equal(w.Package.Manifest.Requires, s.workspace.Package.Manifest.Requires) {
			return fmt.Errorf("%s: %s", fmt.Sprintf(x.word("editor.mod.err.mod"), next.id), x.contextError(issue))
		}
		next.contextIssue, next.contextCause = issue.Error(), issue
	}
	x.setEditorMod(&next)
	s.speakers = nil
	return nil
}

func (x *MapInspector) loadCampaign() (Campaign, error) {
	if x.archives == nil {
		return Campaign{}, wordErr("editor.err.noinstall")
	}
	return campaignOf(x.installGame()).loadCampaign(x.archives.Containers)
}

// installCampaign is the install's campaign as the editor reads it: the
// registry's, or for a game whose campaign is a scenario bank with no
// registry file, the missions its archive holds maps of.
func (x *MapInspector) installCampaign() (Campaign, error) {
	if x.archives == nil {
		return Campaign{}, wordErr("editor.err.noinstall")
	}
	return x.installCampaignFrom(x.archives.Containers)
}

// installCampaignFrom is installCampaign over containers, so the editor's fork
// reads the campaign a mod's scenario registry replaces.
func (x *MapInspector) installCampaignFrom(containers *vfs.FS) (Campaign, error) {
	c, err := campaignOf(x.installGame()).loadCampaign(containers)
	if x.installGame().Edition().HasRegistry() {
		return c, err
	}
	for _, e := range x.Maps {
		if n, ok := missionNumber(e); ok {
			c.Main = append(c.Main, n)
		}
	}
	slices.Sort(c.Main)
	c.BankMissions = bankMissions(campaignOf(x.installGame()))
	return c, nil
}

func (m *editorMod) dataReader(lang string, draft func(string) ([]byte, bool)) (mod.DataReader, error) {
	r := mod.DataReader{Mod: m.id, Lang: lang, Draft: draft}
	var decl []mod.Setting
	var err error
	// Live settings in a mod of API 1 are refused as the game refuses them.
	var api []int
	if man, bad := mod.ParseManifest(m.manifest); bad == nil && man.API == 1 {
		api = []int{1}
	}
	if src, drafted := draft(mod.SettingsName); drafted {
		if src != nil {
			decl, err = mod.ParseSettings(src, api...)
		}
	} else if m.dir != "" {
		decl, err = mod.LoadSettings(m.dir, api...)
	}
	if err != nil {
		return r, err
	}
	r.Settings, err = mod.ResolveSettings(m.id, decl, nil)
	return r, err
}
