package game

import (
	"cmp"
	"fmt"
	"image"
	"reflect"
	"slices"
	"strings"
	"sync"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/render/terrain"
	"againrom/pkg/render/text"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
	"againrom/pkg/words"
)

// MapInspector opens authored data. It builds a World only to read what the
// game spawns from a map (the unit sheet, the report's mission build) and never
// steps one; it opens no scheduler, save store or audio device. All installed
// resources are read-only.
type MapInspector struct {
	games          *EditorGames    // the editor of every game this one is part of; nil: it is alone
	menu           string          // the language of the editor's own words when games is set
	cropped        *croppedPicture // the crop the modder saved, read in place of its host file once
	modOutput      string
	recovery       string // the folder of this editor's recovery copy, empty while there is none
	copies         recoveryState
	disk           map[string][32]byte // each map, page and labels file's content as last read or written
	publishAsked   *askedFile          // the packed mod the last question to replace was about
	archives       *Archives
	tiles          *terrain.Tileset
	statics        *terrain.StaticSet
	objects        *ObjectCatalog
	objectRows     []ui.BrushObject // the objects list: the clear row, then each drawable class
	swatches       []*image.RGBA    // the terrain list's pictures, by Palette row; nil until first asked
	structures     *terrain.StructureSet
	units          *terrain.UnitSet
	sacks          []*terrain.StaticFrame
	airHeight      int
	table          *mapload.Table
	font           *text.Font
	body           *text.Font // the documents font: rows, labels, values and report text
	Maps           []MapEntry
	modTable       bool             // the table is the one the loaded mods extended (the mod load path)
	mod            *editorMod       // the mod folder Save writes into; nil for Save As
	laid           *laidContext     // the mod context table and tiles hold, over the context beneath; nil: none laid
	installKeep    installPagesKeep // the install pages of the last mission asked for
	selectorKeep   selectorKeep
	testPlay       *TestPlayHost // the game the test play key starts; nil: no test play
	rules          []mapRule     // the map report's rule table; nil is mapRules
	recordOptions  map[string][]ui.InspectionChoice
	recordPictures map[string]map[int64]*image.RGBA
	itemSprites    *itemSpriteIndex
	decoded        map[installString]string // the texts fontUTF8 decoded
	unitNames      *TextTable               // the install's names of its unit classes (gameUnitName)
	itemGroups     []ui.InspectionChoiceGroup
	// identities are the identity choice's identities by value, built with
	// recordOptions["identity"].
	identities map[int64]mapload.Identity
	// mercenaryLevels are each mercenary type's Humans rows by level and
	// identityDraws each person's map sprite by value, built with the
	// identities; identityDraws is nil until first asked.
	mercenaryLevels map[int]map[int]int
	identityDraws   map[int64]personDraw
	// placedArts is the last map's placed people's sheets (placedArt).
	placedArts *placedArtCache
	// noMap is the host W works through with no map open.
	noMap *mapInspectionEdits
	// openMaps is the edits of the maps the window has open, as it last
	// named them (Shown).
	openMaps []*mapInspectionEdits
	// flow is the install's campaign for W's graph, nil until first asked.
	flow *campaignFlow
	// missionHeld caches missionAnswer by mission number.
	missionHeld map[int]error
	// sounds is the install's sound archive, listing the files a mod may
	// replace and filesFilter the text W's files page narrows them by.
	sounds      editorSounds
	listing     *installListing
	filesFilter string
	// identityMission is the mission number the identity choices were
	// built for; guestNumber is the test play guest mission's, nil until
	// first asked.
	identityMission int
	guestNumber     *int
	// npcRows holds the Humans row name of each npc record, built once per
	// table and mission (npcRowName).
	npcRows  npcRowCache
	npcLists npcChoiceKeep
	// companions is the campaign's companion list, read once per table.
	companions companionKeep
	// speakerPictures and speakerFigures are the speaker list's class
	// portraits by address and composed figures by figure and worn set.
	speakerPictures map[string]*image.RGBA
	speakerFigures  map[figureCacheKey]*image.RGBA
	tiers           *tierCache // tiersOf's answers; nil computes each time
	panelWords      *ui.Words
	cardFont        *text.Font
	// spellArt is the install's book art, icons and spell names the spells
	// page draws with, nil until first asked.
	spellArt *spellsLook
	// bodyArt is the install's body list and the class a new body starts from.
	bodyArt *bodiesLook
	// pickPictures are the pictures of the editor's picture strips: bodies by
	// name and sheet, tavern figures by figure, read once.
	pickPictures map[string]*image.RGBA
	// worldArt is the install's world map as the game loads it, nil until
	// first asked.
	worldArt *worldMapAssets
}

func NewMapInspector(root string) (*MapInspector, error) {
	a, err := OpenArchives(root)
	if err != nil {
		return nil, err
	}
	x := &MapInspector{archives: a, tiles: terrain.LoadTileset(a.Containers), tiers: &tierCache{}}
	objects, err := LoadObjectCatalog(a.Containers)
	if err != nil {
		return nil, err
	}
	x.objects = objects
	x.statics = staticsOf(a.Containers, objects)
	x.objectRows = objectBrushRows(objects, x.statics)
	if x.structures, err = LoadStructures(a.Containers); err != nil {
		return nil, err
	}
	if x.units, err = LoadUnits(a.Containers); err != nil {
		return nil, err
	}
	defs, err := LoadDefinitionsOf(a.Containers, a.Base.Profile)
	if err != nil {
		return nil, err
	}
	x.table = defs.Table
	x.sacks = LoadSackFrames(a.Containers)
	x.airHeight = editionFiles(a.Game().Edition()).flight.airHeight
	panelWords := LoadInstallWords(a.Containers, InstallTextCode(a.Containers, a.Game().Edition())).Words()
	x.panelWords = &panelWords
	// Shipped font1 keeps catalogue/body text legible at the small supported
	// window size. It carries the install's byte conversion selector too.
	if x.font, err = LoadFont(a.Containers, DefaultFont, FontShades); err != nil {
		return nil, err
	}
	x.font.Selector = x.selectorKeep.language(a, nil)
	narrowUnderscore(x.font)
	x.cardFont = x.font
	if d := GeneratorDescription(a.Base.Profile); !a.Base.Profile.Limits.NoCharacterGeneration && d != nil && d.Words.TipFont == "text" {
		card, err := chargenFont(a.artSource(), d.Words.TextFont)
		if err != nil {
			return nil, err
		}
		card.Selector = x.font.Selector
		x.cardFont = card
	}
	// The documents font is the install's plain reading face; the editor's
	// rows, labels, values and reports use it, its titles font1.
	// An install without it keeps font1 throughout.
	if body, err := LoadFont(a.Containers, DocumentFont, FontCoverage); err == nil {
		body.Selector = x.font.Selector
		narrowUnderscore(body)
		x.body = body
	}
	loose, err := DirMaps(root, a.Loose)
	if err != nil {
		return nil, err
	}
	x.Maps = BuildMapList(loose, ArchiveMaps(a.Containers))
	return x, nil
}

// modHost is the host W works through with no map open: the same host a
// map has, holding no map.
func (x *MapInspector) modHost() ui.ModWindowHost {
	if x.noMap == nil || x.noMap.modDir != x.modFolder() {
		x.noMap = &mapInspectionEdits{inspector: x, modDir: x.modFolder()}
	}
	return x.noMap
}

func (x *MapInspector) Editor() *ui.MapEditor {
	open, host := x.openHome, x.modHost
	if g := x.games; g != nil {
		open, host = g.openMap, func() ui.ModWindowHost { return g.now.modHost() }
	}
	e := ui.NewMapEditor(x.font, nil, open)
	if x.games != nil {
		x.games.window = e
		e.SetGameHost(x.games)
	}
	e.SetModHost(host)
	e.SetBodyFont(x.body)
	e.SetCardFont(x.cardFont)
	if x.archives != nil {
		e.SetWords(words.For(x.menuLanguage()))
	}
	if x.panelWords != nil {
		command := x.panelWords.Command
		for i, w := range command {
			command[i] = x.fontUTF8(w)
		}
		e.SetCommandWords(command)
	}
	x.dress(e)
	if left := x.leftWork(); left != nil {
		e.ShowLeftWork(*left)
	}
	return e
}

// editorMaps are the new-map sizes and the install's maps the editor lists.
func (x *MapInspector) editorMaps() []ui.EditorMap {
	rows := newMapRows(alm.FormatNamed(x.installGame().Edition().MapFormat))
	// Archive maps by mission number, loose maps by title.
	maps := slices.Clone(x.Maps)
	for i := range maps {
		maps[i].Name = x.listedMapName(maps[i].Name)
		maps[i].Title = x.mapTitle(maps[i])
	}
	mission := func(e MapEntry) int { n, _ := missionNumber(e); return n }
	slices.SortStableFunc(maps, func(a, b MapEntry) int {
		return cmp.Or(cmp.Compare(mission(a), mission(b)), cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)))
	})
	for _, e := range maps {
		key := ui.MapSourceKey(ui.SourceLoose, e.Source)
		if e.FromArchive {
			key = ui.MapSourceKey(ui.SourceScenario, e.Source)
		}
		rows = append(rows, ui.EditorMap{Key: key, Label: e.Text(), Multiplayer: !e.FromArchive})
	}
	return rows
}

// mapTitle is the title the editor lists map row e under: its recorded name,
// else for an archive map its mission's title file, else "".
func (x *MapInspector) mapTitle(e MapEntry) string {
	if name := strings.TrimSpace(e.Name); name != "" {
		return name
	}
	n, ok := missionNumber(e)
	if !ok || x.archives == nil || x.archives.Containers == nil {
		return ""
	}
	return installText(x.archives.Containers, editorTitleSource.at(n), x.pageCode()).text()
}

// pageCode is the text code the editor decodes page text under: its text
// selector.
func (x *MapInspector) pageCode() TextCode {
	return TextCode{Selector: x.textSelector()}
}

// faceEncode is the editor face's one conversion of UTF-8 text to the font.
// Only the face and font measurement call it; text handed to ui stays UTF-8.
func (x *MapInspector) faceEncode(s string) string {
	selector := x.textSelector()
	return encodeHostText(s, selector, hostLatinWithoutCodePage)
}

// wordChoice is the one builder of a choice whose label is a word id: the
// word is read in the editor language and written in the font's encoding.
func (x *MapInspector) wordChoice(value int64, id string) ui.InspectionChoice {
	return x.textChoice(value, x.word(id))
}

// textChoice is a choice whose label is host text, a mod key or a name the
// modder typed, written in the font's encoding.
func (x *MapInspector) textChoice(value int64, text string) ui.InspectionChoice {
	return encodedChoice(value, text)
}

// encodedChoice is the one builder of a choice: its label is already in the
// font's encoding.
func encodedChoice(value int64, label string) ui.InspectionChoice {
	return ui.InspectionChoice{Value: value, Label: label}
}

// wordChoices lists the word ids as choices valued 0, 1, 2 and so on.
func (x *MapInspector) wordChoices(ids ...string) []ui.InspectionChoice {
	out := make([]ui.InspectionChoice, len(ids))
	for i, id := range ids {
		out[i] = x.wordChoice(int64(i), id)
	}
	return out
}

// Open accepts a catalogue key or an explicit host ALM path. It returns a
// completely prepared candidate; MapEditor commits it only on success.
func (x *MapInspector) Open(source string) (*ui.InspectionDocument, error) {
	src := ui.ParseMapSource(source)
	if src.Kind == ui.SourceNew {
		return x.openNew(source)
	}
	var containers, loose *vfs.FS
	if x.archives != nil {
		containers, loose = x.archives.Containers, x.archives.Loose
	}
	b, err := readMapSource(containers, loose, src)
	if err != nil {
		return nil, wordCause(err, "editor.err.open", source)
	}
	note := ""
	if src.Kind == ui.SourceHost {
		// A map of a mod folder is opened as the mod's.
		note = x.joinMapMod(source)
		x.noteDisk(source, b)
	}
	d, err := x.inspect(b, source)
	if err == nil && note != "" && d.OpenNote == "" {
		d.OpenNote = note
	}
	return d, err
}

// mapHostPath is the host file an editor source names: the source itself for
// a host file, the install's file for a loose map (the source as written when
// no install is open), and none for a new or scenario map.
func mapHostPath(src ui.MapSource, a *Archives) (string, bool) {
	switch src.Kind {
	case ui.SourceNew, ui.SourceScenario:
		return "", false
	case ui.SourceLoose:
		if a != nil {
			return looseHostPath(a.Root, src.Path), true
		}
	}
	return src.Text, true
}

func (x *MapInspector) inspect(b []byte, source string) (*ui.InspectionDocument, error) {
	raw := b
	b, inside := alm.WithoutTextsRecord(b)
	b, cut := alm.ReadableLoot(b, alm.FormatOf(b))
	model, err := x.openModel(b)
	if err != nil {
		return nil, err
	}
	s := &mapInspectionEdits{inspector: x, model: model, source: source, saved: model.Bytes(), textsInside: inside, modDir: x.modFolder()}
	s.savedInside = s.TextsInside()
	x.seeAfresh(source, raw, inside, s.row().messages)
	s.seeTexts()
	if inside {
		s.openingMap = raw
	}
	d, err := s.project(model)
	s.openingMap = nil
	if err == nil && d.OpenNote == "" {
		d.OpenNote = s.openNote
	}
	if err == nil {
		if packs := s.mapPacks(); packs != nil && packs.note != "" {
			d.OpenNote = joinInspectionWarning(d.OpenNote, packs.note)
		}
	}
	if err == nil && cut {
		d.OpenNote = joinInspectionWarning(d.OpenNote, x.word("editor.open.sacks"))
	}
	return d, err
}

// viewerRow is the editor's row of the one map viewer build: the editor's
// statics and structures drawn, no block plane and no game viewer settings.
func (x *MapInspector) viewerRow(title string) mapViewerRow {
	return mapViewerRow{title: title, table: x.table, tiles: x.tiles,
		layer:      StaticLayer{Set: x.statics, Art: true, AnimGate: terrain.AnimGateTiles},
		structures: StructureLayer{Set: x.structures, Art: true}}
}

// bareViewer is the editor's viewer of map m for a started world nobody
// looks at: the terrain alone, with the editor's words.
func (x *MapInspector) bareViewer(m *alm.Map) (*ui.Viewer, error) {
	v, err := newMapViewer(m, mapViewerRow{table: x.table, tiles: x.tiles, bare: true})
	if err != nil {
		return nil, err
	}
	if x.panelWords != nil {
		v.SetWords(x.editorWords(*x.panelWords))
	}
	return v, nil
}

// placedSheets starts the builds of m's placements as the actors they spawn
// as, in the world built at Normal difficulty, and as their templates spawn
// them, the latter only for a map that has a placement with an override. The
// result waits for both. Each build takes a copy, being free to change the
// map it is given, and runs beside the rest of the document: a world is the
// longest part of an edit.
func (x *MapInspector) placedSheets(model *mapedit.Editor, m *alm.Map) func() (sheets, templates []unitSheet, err error) {
	if x.table == nil {
		return func() ([]unitSheet, []unitSheet, error) { return nil, nil, wordErr("editor.err.notables") }
	}
	built, err := model.ViewCopy()
	var sheets, templates []unitSheet
	var both sync.WaitGroup
	if err == nil {
		both.Go(func() { sheets, err = unitSheets(built, x.table) })
	}
	if slices.ContainsFunc(m.Units, hasTail) {
		both.Go(func() { templates, _ = templateSheets(m, x.table) })
	}
	return func() ([]unitSheet, []unitSheet, error) {
		both.Wait()
		return sheets, templates, err
	}
}

func (x *MapInspector) inspectModel(model *mapedit.Editor, source string, w *editorWorkspaceState) (*ui.InspectionDocument, error) {
	saved, own := model.Bytes(), model
	vars := numbersOf(model, w)
	model = numberedModel(model, vars)
	m, err := model.View()
	if err != nil {
		return nil, err
	}
	placed := x.placedSheets(model, m)
	// No block plane: the editor must show border cells too. No fog plane,
	// scripts, mission party substitution or runtime spawns.
	v, err := newMapViewer(m, x.viewerRow(source))
	if err != nil {
		return nil, err
	}
	var structures []ui.MapStructure
	for _, s := range mapload.Structures(m, x.table) {
		structures = append(structures, tableFiles(x.table).structurePicture(s, m.Objects[s.ID], true))
	}
	v.SetStructures(structures)
	v.SetAnimated(false)
	v.SetOwnArt(true)
	if x.panelWords != nil {
		v.SetWords(x.editorWords(*x.panelWords))
	}
	v.SetTimeFlow(false)
	v.ShowReadout(false)
	d := &ui.InspectionDocument{Viewer: v, Source: source, Name: model.TextField(alm.MapNameText).Decode([]byte(m.Name)),
		Width: m.Width, Height: m.Height, SourceBytes: saved}
	for _, c := range mapload.DropCells(m) {
		d.Drops = append(d.Drops, image.Pt(int(c.X), int(c.Y)))
	}
	row := rowFor(model)
	heroes := x.editorHeroLabels(row.heroRoles)
	d.HeroRoles = heroes.Roles
	row.inspectPassability(d, m, x.table)
	d.RawHeights = row.heightZero != ui.HeightLabelZero
	d.GroupsByOwner = row.groupsByOwner()
	d.Playable = mapload.Playable(m)
	feet := x.feet(m)
	add := func(r ui.InspectionRecord) {
		if r.Spatial && (r.Cell.X < 0 || r.Cell.Y < 0 || r.Cell.X >= m.Width || r.Cell.Y >= m.Height) {
			r.Warning = joinInspectionWarning(r.Warning, "Anchor outside map; marker clamped to edge")
		}
		d.Records = append(d.Records, r)
	}
	var entities []ui.MapEntity
	tiers := entityTiers(m, x.table)
	sheets, templates, sheetErr := placed()
	// A person is drawn with the sheet the mission starting this map draws
	// him with (startedArt), not the sheet of his class key.
	var missionArt map[sim.EntityID]*terrain.UnitClass
	if x.table != nil && x.units != nil && len(m.Units) > 0 {
		missionArt = x.placedArt(model, m.Units, x.testPlayNumber(w))
	}
	fieldEdits := &mapInspectionEdits{inspector: x, model: model}
	for i, u := range m.Units {
		cell := image.Pt(int(u.X>>8), int(u.Y>>8))
		r := ui.InspectionRecord{Kind: ui.KindUnit, Index: i, Section: 6, Cell: cell, Spatial: true, Size: image.Pt(1, 1), Footprint: feet.units[i], Label: fmt.Sprintf("class %d", u.ClassID), Player: int(u.Owner), Group: int(u.GroupID), ScriptID: int(u.UnitID), SpellLink: int64(u.UnitID)}
		var c *terrain.UnitClass
		if x.units != nil {
			c = x.units.Classes[int32(u.ClassID)]
		}
		if drawn := missionArt[sim.EntityID(i)]; drawn != nil {
			c = drawn
		}
		e := ui.MapEntity{ID: uint32(i), Cell: cell, Art: c, Owner: u.Owner}
		if c != nil {
			e.TokenSize = c.TileSize
		}
		e.DrawCategory = terrain.UnitCategoryFor(c, 0)
		tier := tiers[sim.EntityID(i)]
		if frames := c.TierFrames(tier); len(frames) > 0 {
			idx, mirror := terrain.SelectUnitFrame(c.Anim, len(frames), false, 0, 0, 0)
			// An authored facing draws the unit as the mission starts it.
			if d := int(u.Tail.Facing); d >= 1 && d <= alm.FacingDirections {
				idx, mirror = terrain.SelectUnitFacingFrame(c.Anim, len(frames), false, sheetFacing(sim.DirectionFacing(d-1)), 0, 0)
			}
			e.Frame, e.Mirror = frames[idx], mirror
			shade := u.Owner
			if u.Owner > 0 && uint64(u.Owner) <= uint64(len(m.Groups)) {
				shade = m.Groups[u.Owner-1].Color
			}
			if palette := x.units.OwnerPalette(c, shade); palette != nil && e.Frame != nil {
				tinted := *e.Frame
				tinted.Palette = *palette
				e.Frame = &tinted
			}
			r.Label, r.Preview = c.Name, e.Frame
			r.Size = image.Pt(max(1, c.TileSize), max(1, c.TileSize))
			if i < len(sheets) && sheets[i].Life != ui.LifeAlive {
				x.fallenDraw(&e, c, tier, sheets[i], shade)
			}
		}
		multi := len(x.tiersOf(u)) > 1
		if multi {
			r.Label += fmt.Sprintf("  %s %d", x.word("editor.unit.tier"), u.ClassSubID)
		}
		if e.Frame == nil {
			r.Warning = "Unresolved unit art; anchor shown"
		}
		resolved := mapload.Resolve(u, x.table)
		if !resolved.Found() {
			r.Warning = joinInspectionWarning(r.Warning, fmt.Sprintf(x.word(row.unitNoRowWord), row.unitNoRowID(u)))
		}
		r.Definition = x.unitDefinition(u, resolved)
		r.Name = x.unitLabel(u, x.testPlayNumber(w))
		if id, _, ok := mapload.IdentifyAt(u, x.table, x.testPlayNumber(w)); ok {
			r.Also = x.identityName(id)
			if id.Row != data.NotFound {
				r.Also += "\n" + x.rowName(id)
			}
		}
		r.Details = fieldEdits.recordFieldDetails(ui.KindUnit, i)
		if i < len(sheets) {
			r.Lines = append(r.Lines, x.sheetLines(u, resolved, sheets[i], row.sheetWords)...)
			template := sheets[i]
			if i < len(templates) {
				template = templates[i]
			}
			if row.overrides != nil {
				r.Lines = append(r.Lines, x.overrideLines(model, i, template)...)
			}
			v := sheets[i].Values
			r.Hover = r.Name + "  " + fmt.Sprintf(x.word("editor.unit.hover"), v.HP, v.MaxHP)
		} else {
			r.Lines = append(r.Lines, ui.InspectionLine{Text: fmt.Sprintf(x.word("editor.unit.unavailable"), x.inLanguage(sheetErr)), Role: "warning"})
		}
		entities = append(entities, e)
		add(r)
	}
	v.SetEntities(entities)
	g := mapGrid(m, nil, x.table)
	structureNames := w.ownNames(namedStructure)
	for i, o := range m.Objects {
		r := ui.InspectionRecord{Kind: ui.KindStructure, Section: 4, Index: i, Cell: image.Pt(o.Cell()), Spatial: true, Size: image.Pt(1, 1), Footprint: feet.structures[i], Label: namedLabel(structureNames[o.Field12], fmt.Sprintf("kind %d", o.Kind)), Player: int(o.Field0E & 0xffff), ScriptID: int(mapload.StructureKey(o)), SpellLink: int64(mapload.StructureKey(o))}
		own := structureNames[o.Field12]
		one := g
		one.Structures = g.Structures[i : i+1]
		places, counts, _ := terrain.StructurePlacements(one, x.structures, nil, 0)
		if len(places) > 0 {
			c := places[0].Class
			r.Label, r.Also, r.Preview = namedLabel(own, x.buildingText(o.LoadKind(), c.Name)), c.Name, places[0].Frame
			r.Size = image.Pt(c.TileWidth, c.TileHeight)
			if c.VariableSize {
				r.Size = image.Pt(one.Structures[0].VariableWidth, one.Structures[0].VariableHeight)
			}
		} else {
			r.Warning = "Unresolved structure art; anchor shown"
		}
		if counts.Cells.Outside > 0 {
			r.Warning = joinInspectionWarning(r.Warning, "Footprint crosses map boundary")
		}
		var names []string
		for _, label := range row.structureLabels {
			entry := x.structureEntry(o.LoadKind())
			entry.name = namedLabel(own, x.buildingText(o.LoadKind(), entry.name))
			names = append(names, label.line(x, entry, o))
		}
		r.Name = strings.Join(names, "\n")
		r.Hover = r.Name
		r.Details = fieldEdits.recordFieldDetails(ui.KindStructure, i)
		add(r)
	}
	// A sack that a unit's link names is that unit's stock and lies nowhere.
	loot, lootErr := m.LinkedLoot()
	var sacks []ui.MapSack
	if lootErr == nil {
		for i, l := range loot.Records {
			r := ui.InspectionRecord{Kind: lootKind(l), Section: 8, Index: i, Label: fmt.Sprintf("owner %d", l.Owner), Size: image.Pt(1, 1), HostID: int(l.Owner)}
			if l.Ground() {
				r.Label, r.Spatial, r.Cell = "ground loot", true, lootCell(m, l)
				sacks = append(sacks, ui.MapSack{Cell: r.Cell})
				if len(x.sacks) > 0 {
					r.Preview = x.sacks[0]
				}
				if r.Preview == nil {
					r.Warning = "Unresolved sack art; anchor shown"
				}
			}
			for n, e := range l.Elements {
				if code := mapload.LootCode(e, x.table); !mapload.ResolveItemName(x.table, editorItemSubject(x.table, code)).Known && !x.modItemPair(code) {
					r.Warning = joinInspectionWarning(r.Warning, fmt.Sprintf("Item %d name unresolved", n))
				}
			}
			r.Details = fieldEdits.recordFieldDetails(r.Kind, i)
			add(r)
		}
	}
	// A Shop's stock entry names its Shop by id and stands on no cell.
	if shops, ok := m.ShopStocks(); ok {
		for i, s := range shops {
			r := ui.InspectionRecord{Kind: ui.KindShopStock, Section: 11, Index: i, Label: fmt.Sprintf("shop %d", int32(s.ID)), Size: image.Pt(1, 1), HostID: int(int32(s.ID))}
			r.Details = fieldEdits.recordFieldDetails(r.Kind, i)
			add(r)
		}
	}
	// An Inn's offer entry names its Inn by id and stands on no cell.
	if inns, ok := m.InnOffers(); ok {
		for i, s := range inns {
			r := ui.InspectionRecord{Kind: ui.KindInnOffer, Section: 11, Index: i, Label: fmt.Sprintf("inn %d", int32(s.ID)), Size: image.Pt(1, 1), HostID: int(int32(s.ID))}
			r.Details = fieldEdits.recordFieldDetails(r.Kind, i)
			add(r)
		}
	}
	v.SetSackFrames(x.sacks)
	v.SetAirHeight(x.airHeight)
	v.SetSacks(sacks)
	// A row with a scenery word labels a nonzero byte by the name of its
	// object class, or by the row's word where the class has no name; the
	// detail is the row's either way.
	sceneryText := func(b byte) (string, []string) {
		return fmt.Sprintf("class %d", b), []string{fmt.Sprintf("Overlay byte: %d", b)}
	}
	if row := rowFor(model); row.sceneryLabel != "" {
		label, detail := x.word(row.sceneryLabel), x.word(row.sceneryDetail)
		sceneryText = func(b byte) (string, []string) {
			name := label
			if i := slices.IndexFunc(x.objectRows, func(r ui.BrushObject) bool { return r.Code == int(b) }); i >= 0 && x.objectRows[i].Name != "" {
				name = x.objectRows[i].Name
			}
			return name, []string{detail}
		}
	}
	for i, b := range m.Overlay {
		if b == 0 {
			continue
		}
		label, details := sceneryText(b)
		r := ui.InspectionRecord{Kind: ui.KindScenery, Section: 3, Index: i, Cell: image.Pt(i%m.Width, i/m.Width), Spatial: true, Size: image.Pt(1, 1), Label: label, Details: details}
		if x.statics != nil && x.statics.Classes[b] != nil {
			r.Preview = x.statics.Classes[b].Frame
		}
		if r.Preview == nil {
			r.Warning = "Unresolved scenery art; anchor shown"
		}
		add(r)
	}
	spellSetSizes := map[ui.RecordRef]int{}
	for _, kind := range row.spellSetMembers {
		for _, set := range model.SpellSets() {
			for _, i := range set {
				spellSetSizes[ui.RecordRef{Kind: kind, Index: i}] = len(set)
			}
		}
	}
	for i, e := range m.Enchantments {
		// These coordinates can name item metadata, not a world placement.
		// Do not fabricate a spatial marker from an undecided interpretation.
		add(x.inspectionEnchantment(i, e, m, spellSetSizes[ui.RecordRef{Kind: ui.KindEnchantment, Index: i}], castViewOf(model)))
	}
	for i, g := range m.Groups {
		name := model.TextField(alm.PlayerNameText).Decode([]byte(g.Name))
		r := inspectionPlayer(model, i, x.playerText(name))
		r.Also = name
		add(r)
	}
	script, scriptErr := m.Script()
	if scriptErr == nil {
		limits := model.Profile()
		inspectScript(d, m, script, limits, plainText, model.TextField(alm.PlayerNameText), x.table)
		x.inspectNodeTexts(d.Script, model)
		d.Script.Labels, d.Script.Cells = vars.shown()
		d.Script.Taken = vars.taken()
		d.Script.Targets = x.scriptTargets(d, m, script, vars, w, row, heroes)
		var dialogue func(string) (ui.DialogueData, error)
		if w != nil {
			dialogue = func(name string) (ui.DialogueData, error) {
				talk, err := readDialogue(w.Dialogues, name)
				return vars.marks(talk), err
			}
		}
		inspectScriptUses(d, script, dialogue)
		d.ScriptNotice = fmt.Sprintf("%d triggers / %d conditions / %d actions / %d registers", len(script.Triggers), len(script.Conditions), len(script.Actions), max(limits.Registers, limits.Variables))
		if len(script.Triggers) == 0 {
			d.ScriptNotice = "No authored triggers"
		}
		if !m.Present(alm.TypeScript) {
			d.ScriptNotice = "Section 7 absent; no authored script"
		}
		if d.AgainromOnly = mapload.ScriptAgainromOnly(script); d.AgainromOnly {
			d.ScriptNotice += " / Againrom-only map"
		}
	} else {
		d.ScriptNotice = "Section 7 decode error; see section record"
	}
	// Every physical record remains inspectable, including duplicate/unknown
	// sections ignored by the format's last-wins view. Raw bytes remain intact.
	doc, err := model.Document()
	if err != nil {
		return nil, err
	}
	ids := doc.RecordTypeIDs()
	last := map[uint32]int{}
	for i, id := range ids {
		last[id] = i
	}
	for i, section := range ids {
		payload := doc.RecordPayload(i)
		r := ui.InspectionRecord{Kind: ui.KindSection, Section: int(section), Index: i, Label: fmt.Sprintf("type %d, %d bytes", section, len(payload)), Details: []string{fmt.Sprintf("File record: %d", i), fmt.Sprintf("Payload bytes: %d", len(payload)), fmt.Sprintf("First bytes: %x", payload[:min(24, len(payload))])}}
		if m.Records[i].Unknown {
			r.Warning = "Unknown section; raw bytes preserved"
		}
		if last[section] != i {
			r.Warning = joinInspectionWarning(r.Warning, "Overridden duplicate; raw bytes preserved, not rendered")
		}
		if last[section] == i && section == 8 && lootErr != nil {
			r.Warning = joinInspectionWarning(r.Warning, lootErr.Error())
		}
		if last[section] == i && section == 7 && scriptErr != nil {
			r.Warning = joinInspectionWarning(r.Warning, scriptErr.Error())
		}
		if last[section] == i && section == 7 {
			r.Details = append([]string{d.ScriptNotice}, r.Details...)
		}
		if last[section] == i && section == 9 && len(m.Enchantments) != int(m.TileMarkers.Count) {
			r.Warning = joinInspectionWarning(r.Warning, fmt.Sprintf("Unresolved enchantment grammar: %d authored records", m.TileMarkers.Count))
		}
		if section == 0 {
			r.Details = append(r.Details, model.TextField(alm.MapNameText).Decode([]byte(m.Name)), m.Description, fmt.Sprintf("Metadata: %+v", m.Meta))
		}
		add(r)
	}
	// Keys are the edited map's own: model may be a numbered copy of it.
	for i := range d.Records {
		r := &d.Records[i]
		switch r.Kind {
		case ui.KindScenery:
			r.Key = own.SceneryKey(r.Index)
		case ui.KindSection:
			r.Key = own.SectionKey(r.Index)
		default:
			if k, ok := editKinds[r.Kind]; ok {
				r.Key = own.RecordKey(k, r.Index)
			}
		}
	}
	return d, nil
}

func joinInspectionWarning(a, b string) string {
	if a == "" {
		return b
	}
	return a + "; " + b
}

// plainText is the identity encoder: the editor hands ui UTF-8 and the face
// converts it once, so the encoder parameters of the label builders get this.
func plainText(s string) string { return s }

// fontUTF8 is s, text the install stores in the font's code page, as UTF-8.
// The editor hands ui UTF-8 only, so install text is decoded where it enters.
func (x *MapInspector) fontUTF8(s string) string {
	if !strings.ContainsFunc(s, func(r rune) bool { return r >= 0x80 }) {
		return s
	}
	key := installString{s, x.pageCode()}
	out, ok := x.decoded[key]
	if !ok {
		out = installText(nil, editorFontSource.holding([]byte(s)), key.code).text()
		if x.decoded == nil {
			x.decoded = map[installString]string{}
		}
		x.decoded[key] = out
	}
	return out
}

// installString names a text of the install by its bytes and their code.
type installString struct {
	raw  string
	code TextCode
}

// editorWords is w with every install string decoded to UTF-8: the unit card
// the editor draws through its face reads its names and labels from them.
func (x *MapInspector) editorWords(w ui.Words) ui.Words {
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.String:
			if v.CanSet() {
				v.SetString(x.fontUTF8(v.String()))
			}
		case reflect.Slice:
			if v.CanSet() && !v.IsNil() {
				copied := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
				reflect.Copy(copied, v)
				v.Set(copied)
				for i := 0; i < v.Len(); i++ {
					walk(v.Index(i))
				}
			}
		case reflect.Array:
			for i := 0; i < v.Len(); i++ {
				walk(v.Index(i))
			}
		case reflect.Struct:
			for i := 0; i < v.NumField(); i++ {
				if v.Field(i).CanSet() {
					walk(v.Field(i))
				}
			}
		}
	}
	walk(reflect.ValueOf(&w).Elem())
	return w
}
