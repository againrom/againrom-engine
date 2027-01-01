package game

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"sync"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
	"againrom/pkg/render/text"
	"againrom/pkg/screenart"
	"againrom/pkg/sim"
	"againrom/pkg/town"
)

// setModTowns applies the mods' layers over the install's town catalog: the
// merged catalog passes the catalog decoder's rules, the campaign's opening
// check and, for a stated map point, the world map's bounds, after each mod.
// Every refusal names the mod, the file and the line. The campaign and the
// session's town take the merged catalog; a catalog of chapter towns needs
// the campaign's scenario, which a catalog of bank towns does not read. The
// overrides name every field a later mod sets over an earlier one.
func (f *FrontEnd) setModTowns(d mod.TownData, warn func(error)) ([]mod.Override, error) {
	profile := f.Archives.Base.Profile
	base := townBookOf(profile)
	c, scenario := f.Campaign.Value(), f.Campaign.Err()
	if scenario != nil && (base == nil || townCatalogTakesLayer(base.catalog)) {
		return nil, d.First().Errorf("the install's campaign is unavailable for its towns: %v", scenario)
	}
	// A stated point stands inside the picture of every mode of the map.
	bounds := func() (b image.Rectangle, ok bool) {
		for _, m := range loadWorldMapAssets(f.Archives, c.worldMap).modes {
			switch {
			case m.background == nil:
			case !ok:
				b, ok = m.background.Bounds(), true
			default:
				b = b.Intersect(m.background.Bounds())
			}
		}
		return b, ok
	}
	// A panel draws the install's own byte alphabet, not UTF-8, and only
	// with the characters its font has a glyph for.
	encode := func(name string) (string, error) {
		shown, err := encodeSaveLabel(name, f.textSelector())
		if err != nil {
			return "", err
		}
		if font := f.Font.Value(); font != nil {
			for i, r := range []rune(name) {
				if g := font.GlyphFor(shown[i]); r != ' ' && (g == nil || !slices.ContainsFunc(g.Pixels, func(p text.Pixel) bool { return p.Painted })) {
					return "", fmt.Errorf("the install's font has no glyph for %q (%U)", r, r)
				}
			}
		}
		return shown, nil
	}
	in := modTownInstall{
		Archives: f.Archives,
		Warn:     warn,
		Entry: func(key string) bool {
			_, err := f.Archives.Containers.ReadFile(key)
			return !errors.Is(err, fs.ErrNotExist)
		},
		Track: func(name string) bool { return GameMusic(profile).Known(name) },
	}
	if f.SoundBank != nil && f.SoundBank.src != nil {
		in.Sound = f.SoundBank.holdsNamed
	}
	in.Text = in.Entry
	if f.NPCFaces != nil {
		in.NPC = func(npc int) bool { _, ok := f.NPCFaces[int32(npc)]; return ok }
	}
	if f.Table != nil {
		in.Joins, in.Globals = f.Table.Mods.Companions, &f.Table.Mods.Globals
		table := f.Table
		in.Table = table
		in.Item = func(name string) bool { _, ok := mapload.ItemByModName(name, table); return ok }
		in.Character = func(key string) (string, bool) {
			c, ok := catalogCharacter(table, key)
			return guestMemberID(c), ok
		}
	}
	if desc := WorldMapDescriptionFor(profile); desc != nil && desc.Records == "catalog" {
		in.CustomInnStages = sync.OnceValue(f.mapsMoveStages)
		in.Before = f.missionBefore
		in.Mission = func(n int) bool {
			_, ok := desc.point(placeMission, n)
			return ok || newMissionIdentity(n, nil, tableMissions(f.Table)).row() != nil
		}
	}
	in.Talk = func(key string) bool {
		body, err := readSecondTownTalk(&f.InstallResources, key)
		return err == nil && body != nil
	}
	book, list, err := layerTownBook(base, d, c, bounds, encode, in)
	if err != nil {
		return nil, err
	}
	if err := checkModCampaignTowns(f.Archives, d, book); err != nil {
		return nil, err
	}
	checked := map[town.TalkDialogue]bool{}
	for _, row := range slices.Concat(book.catalog.Offers, book.hireRows()) {
		for _, named := range row.Talks() {
			talk := *named.TalkDialogue
			if checked[talk] {
				continue
			}
			checked[talk] = true
			dialogue, err := mod.NamedDialogue(mod.ModDialogs, book.dialogues[talk.Mod], mod.PageRef{Key: named.Key, Name: talk.Name, File: mod.TownsFile})
			if err != nil {
				return nil, err
			}
			if err := f.Archives.mods.checkPageVoices(talk.Mod, dialogue); err != nil {
				return nil, err
			}
		}
	}
	c.Towns = book
	f.Campaign = resolved(c, scenario)
	f.Town = NewTown(c.townData(f.campaign().continuations.bank))
	f.bindAudience()
	return list, nil
}

// mapsMoveStages reports whether a mission of the mods may move the stage of
// the second campaign by itself: a main one they add, or a map whose script
// stores the stage or the list of places, or cannot be read.
func (f *FrontEnd) mapsMoveStages() bool {
	open := MapOpener(f.Archives.Game())
	for _, row := range tableMissions(f.Table).Missions {
		if row.Kind != mod.MissionReplace && row.Number > 0 && row.Number%mainMissionStride == 0 {
			return true
		}
		if len(row.MapBytes) == 0 {
			continue
		}
		m, err := open(row.MapBytes)
		if err != nil {
			return true
		}
		sc, err := m.Script()
		if err != nil {
			return true
		}
		for _, a := range sc.Actions {
			if int32(a.Opcode) == sim.ScriptInstantSetScenario && (!plainScriptID(a.Type[0]) || a.Value[0] == 768 || a.Value[0] == 775) {
				return true
			}
		}
	}
	return false
}

// layerTownBook is base, the install's book, with the mods' town layers
// applied through the one layer step and judged after each mod. bounds
// answers the world map's picture bounds for a stated point; encode turns a
// record's UTF-8 name into the install's alphabet, refusing a character
// the alphabet lacks, and in answers what the install holds for the art,
// music and sounds a mod's description names.
func layerTownBook(base *townBook, d mod.TownData, c Campaign, bounds func() (image.Rectangle, bool), encode func(string) (string, error), in modTownInstall) (*townBook, []mod.Override, error) {
	first := d.First()
	if base == nil {
		return nil, nil, first.Errorf("this base has no town catalog to layer")
	}
	chapters := townCatalogTakesLayer(base.catalog)
	if !chapters && len(d.Records) == 0 {
		book := *base
		overrides, err := layerOffers(&book, d, c, in)
		if err != nil {
			return nil, nil, err
		}
		return &book, overrides, nil
	}
	data := maps.Clone(townDescriptionData)
	files := map[string]*mod.TownDescriptionFile{}
	described := map[string]mod.Source{}
	firstOf := map[string]mod.Source{}
	patches := make([]mod.Patch[int, town.Entry], 0, len(d.Records))
	pictures := map[string]image.Image{}
	keys, keyOf := map[string]int{}, map[int]string{}
	held := map[int]bool{}
	for _, e := range base.catalog.Towns {
		held[e.ID] = true
	}
	for _, r := range d.Records {
		if !chapters {
			if err := checkDestinationTown(base.catalog, r, in); err != nil {
				return nil, nil, err
			}
		}
		encoded := false
		for _, field := range r.Fields {
			at := mod.Source{Mod: r.Mod, File: r.File, Line: field.Line}
			switch {
			case chapters && (field.Name == "stock" || field.Name == "closes-after"):
				return nil, nil, at.Errorf("town %d: %s is of the second game. Leave it out", r.Entry.ID, field.Name)
			case field.Name == "key":
				key := r.Entry.Key
				original, shipped := base.catalog.Town(r.Entry.ID)
				if !mod.ValidTownKey(key) || shipped && original.Key != key || !shipped && shippedTownKey(key) {
					return nil, nil, at.Errorf("town %d cannot take key %q", r.Entry.ID, key)
				}
				if held := keyOf[r.Entry.ID]; !chapters && held != "" && held != key {
					return nil, nil, at.Errorf("town %d: key cannot change. Omit it or use %q.", r.Entry.ID, held)
				}
				if id, taken := keys[key]; taken && id != r.Entry.ID {
					return nil, nil, at.Errorf("town key %q already belongs to town %d", key, id)
				}
				keys[key], keyOf[r.Entry.ID] = r.Entry.ID, key
			case chapters && field.Name == "hooks" && r.Entry.Hooks != townHooksChapters:
				return nil, nil, at.Errorf("town %d takes hooks %q; a first-game town takes hooks = %q", r.Entry.ID, r.Entry.Hooks, townHooksChapters)
			case chapters && field.Name == "offers" && r.Entry.Offers != townOffersChapterKeys:
				return nil, nil, at.Errorf("town %d takes offers %q; a first-game town takes offers = %q", r.Entry.ID, r.Entry.Offers, townOffersChapterKeys)
			case (field.Name == "name" || field.Name == "name-key") && !encoded && r.Entry.Name != "":
				shown, err := encode(r.Entry.Name)
				if err != nil {
					return nil, nil, at.Errorf("the name %q cannot be drawn by this install: %v", r.Entry.Name, err)
				}
				r.Entry.Name = shown
				encoded = true
			}
		}
		if r.PictureFile != nil {
			img, err := decodeModPicture(r.PictureFile.Data, plainPictureRule)
			if err != nil {
				if chapters {
					return nil, nil, r.Source.Errorf("picture %s: %v", r.PictureFile.Path, err)
				}
				at := r.Source
				at.Line = r.LineOf("picture")
				return nil, nil, at.Errorf("picture %s: %v. Use a valid PNG.", r.PictureFile.Path, err)
			}
			pictures[r.Entry.Picture] = img
		}
		if r.Description != nil {
			data[r.Entry.Description] = r.Description.Data
			files[r.Entry.Description] = r.Description
		}
		if slices.ContainsFunc(r.Fields, func(f mod.PatchField) bool { return f.Name == "description" }) {
			if _, ok := described[r.Entry.Description]; !ok {
				described[r.Entry.Description] = mod.Source{Mod: r.Mod, File: r.File, Line: r.LineOf("description")}
			}
		}
		if _, ok := firstOf[r.Mod]; !ok {
			firstOf[r.Mod] = r.Source
		}
		apply, off := r.Apply, r.Off
		if !chapters {
			// A closed town of the second game stays in the book: a party
			// inside has its square, its rooms and its way out.
			apply = func(e *town.Entry) {
				r.Apply(e)
				e.Hooks, e.Offers = cmp.Or(e.Hooks, townHooksDestinations), cmp.Or(e.Offers, townOffersScenarioBank)
				if slices.ContainsFunc(r.Fields, func(f mod.PatchField) bool { return f.Name == mod.OffField }) {
					e.Closed = r.Off
				}
			}
			off = r.Off && !held[r.Entry.ID]
			held[r.Entry.ID] = true
		}
		patches = append(patches, mod.Patch[int, town.Entry]{Source: r.Source, Key: r.Entry.ID, Fields: mod.OneName(r.Fields, map[string]string{"name-key": "name", "brief-key": "brief"}), Off: off, Apply: apply})
	}
	decoded := maps.Clone(base.descriptions)
	hooks := shippedTownHooks()
	catalogOf := func(entries []town.Entry) *town.Catalog {
		cat := *base.catalog
		cat.Towns = slices.Clone(entries)
		return &cat
	}
	check := func(modID string, l *mod.Layered[int, town.Entry]) error {
		if src, off := l.Off[chapterTown]; off {
			return src.Errorf("town %d is the campaign's starting town; it cannot be switched off", chapterTown)
		}
		blame := func(err error, field string) error {
			src := firstOf[modID]
			var ce *townCheckError
			var ee *town.EntryError
			if errors.As(err, &ce) {
				if i := slices.IndexFunc(ce.towns, func(id int) bool { return l.Named[id].Mod == modID }); i >= 0 {
					src = l.Named[ce.towns[i]]
				}
			} else if errors.As(err, &ee) {
				if named, ok := l.Named[ee.Town]; ok && named.Mod == modID {
					src = named
				}
			}
			if !chapters && field != "" {
				var name string
				for _, r := range d.Records {
					if r.Source == src {
						src.Line, name = r.LineOf(field), r.Entry.Description
						if r.Description != nil {
							name = r.Description.Path
						}
						break
					}
				}
				if field == "description" {
					return mod.Refuse("editor.towns.err.description",
						src.Errorf("description: %v. Start with this town's JSON from assets/towns in the base dump.", err), name, err.Error())
				}
				if ee != nil && l.Added[ee.Town] != "" {
					return src.Errorf("map-point: %v. Use a point and rect inside the map.", err)
				}
				return src.Errorf("map-point: %v. Use { record = true } or a point and rect inside the map.", err)
			}
			return src.Errorf("%v", err)
		}
		if !chapters {
			for _, e := range l.Records {
				if lacks := newTownLacks(e); l.Added[e.ID] != "" && lacks != "" {
					return blame(town.EntryErrorf(e.ID, "town %d: a new town needs %s", e.ID, lacks), "")
				}
				if opens := townOpener(e); closesTooSoon(e, in.Before) {
					return lineOfTown(d, modID, e.ID, l.Named[e.ID], "closes-after", "opens-after").
						Errorf("town %d: closes-after = %d must name a mission won after mission %d, which opens the town", e.ID, e.ClosesAfter, opens)
				}
			}
		}
		cat := catalogOf(l.Records)
		if err := cat.Check(townCatalogVocabulary); err != nil {
			return blame(err, "")
		}
		if err := checkTownCatalog(cat, data, decoded, hooks); err != nil {
			return blame(err, "description")
		}
		probe := c
		probe.Towns = &townBook{catalog: cat, descriptions: decoded}
		if err := probe.checkTowns(); err != nil {
			return blame(err, "")
		}
		for _, e := range cat.Towns {
			p, r, stated := e.MapPoint.Stated()
			if !stated {
				continue
			}
			b, ok := bounds()
			switch {
			case !ok:
				return blame(town.EntryErrorf(e.ID, "town %d states a map point, but the world map has no picture to bound it", e.ID), "map-point")
			case !p.In(b) || !r.In(b):
				return blame(town.EntryErrorf(e.ID, "town %d's map point %v or rect %v leaves the world map %v", e.ID, p, r, b), "map-point")
			}
		}
		return nil
	}
	l, err := mod.Merge("town", base.catalog.Towns, func(e town.Entry) int { return e.ID }, patches, d.Order, check)
	if err != nil {
		return nil, nil, err
	}
	book := &townBook{catalog: catalogOf(l.Records), descriptions: map[string]*town.Description{}, pictures: pictures}
	if !chapters && len(l.Added) != 0 {
		book.added = l.Added
	}
	var warned map[[2]string]bool
	for _, e := range book.catalog.Towns {
		desc := decoded[e.Description]
		book.descriptions[e.Description] = desc
		file := files[e.Description]
		if file == nil || book.art[desc] != nil {
			continue
		}
		refuse := func(err error) error {
			msg := fmt.Sprintf("description %s: %v", file.Path, err)
			if !chapters {
				msg += ". Use the key the dumped description has, or name a file of the mod."
				return mod.Refuse("editor.towns.err.description", described[e.Description].Errorf("%s", msg), file.Path, err.Error())
			}
			return mod.WithWords(described[e.Description].Errorf("%s", msg), err)
		}
		if err := in.check(desc, e.Offers); err != nil {
			return nil, nil, refuse(err)
		}
		art, err := readModTownArt(desc, file)
		if err != nil {
			return nil, nil, refuse(err)
		}
		if len(art) != 0 && in.Warn != nil {
			if warned == nil {
				warned = make(map[[2]string]bool)
			}
			in.warnTownArt(desc, described[e.Description], file.Path, art, warned)
		}
		if book.art == nil {
			book.art = map[*town.Description]map[string][]byte{}
		}
		book.art[desc] = art
		if !chapters && in.Archives != nil {
			loads := book.modTownArtOf(desc, in.Archives)
			for _, room := range []string{"square", "inn", "shop"} {
				a := loads.room(room)
				if a.err != nil {
					return nil, nil, refuse(a.err)
				}
				if room == "square" {
					if a.scene.Mask == nil {
						return nil, nil, refuse(errors.New("square has no mask art"))
					}
					if err := checkDestinationDescription(desc, a.scene.Mask); err != nil {
						return nil, nil, refuse(err)
					}
				}
			}
		}
	}
	overrides := l.Overrides
	if len(d.Offers) > 0 {
		rows, err := layerOffers(book, d, c, in)
		if err != nil {
			return nil, nil, err
		}
		overrides = append(overrides, rows...)
	}
	return book, overrides, nil
}

// newTownLacks is what the merged entry e of a mod's own town in the second
// game still has to state, empty for nothing.
func newTownLacks(e town.Entry) string {
	switch {
	case e.Key == "":
		return "key, a word of its own by which a save and ui.entry know it"
	case e.Name == "":
		return "name, or name-key with a text in text/<language>/strings.toml, for the world map"
	case e.MapPoint.Point == nil || e.MapPoint.Rect == nil:
		return "map-point = { point = [x, y], rect = [x, y, width, height] }"
	case e.Description == "":
		return `description, "rom2-town2" for the square and rooms of Kaarg or a .json file of the mod`
	case e.OpensAfter == 0:
		return "opens-after, the mission whose win opens it"
	}
	return ""
}

// checkDestinationTown judges record r against catalog c of the second game: a
// town of c keeps its key, its opening and its place in the campaign, and any
// other record is of a new town of a mod, which the merged catalog judges
// whole (newTownLacks).
func checkDestinationTown(c *town.Catalog, r mod.TownRecord, in modTownInstall) error {
	bad := func(key, reason string, args ...any) error {
		src := r.Source
		src.Line = r.LineOf(key)
		return src.Errorf("town %d: %s %s", r.Entry.ID, key, fmt.Sprintf(reason, args...))
	}
	base, ok := c.Town(r.Entry.ID)
	if r.Entry.ID == chapterTown && (r.Off || slices.ContainsFunc(r.Fields, func(f mod.PatchField) bool { return f.Name == "closes-after" })) {
		src := r.Source
		src.Line = max(r.LineOf("closes-after"), r.LineOf(mod.OffField))
		return src.Errorf("town %d is where the campaign starts; it cannot be closed", chapterTown)
	}
	if !ok {
		base = town.Entry{Key: r.Entry.Key, Description: "rom2-town2", Hooks: townHooksDestinations, Offers: townOffersScenarioBank}
		if r.Entry.ID > maxTownID {
			return bad("id", "must be at most %d", maxTownID)
		}
	}
	for _, f := range r.Fields {
		switch f.Name {
		case "name", "name-key", "brief", "brief-key", "picture":
		case "description":
			if r.Description == nil && !slices.ContainsFunc(c.Towns, func(e town.Entry) bool { return e.Description == r.Entry.Description }) {
				return mod.Refuse("editor.towns.err.descriptionname",
					bad(f.Name, "must name a destination description. Use %q or a .json file of the mod.", base.Description), r.Entry.Description)
			}
		case "map-point":
			switch p := r.Entry.MapPoint; {
			case !ok && (p.Object != 0 || p.Record):
				return bad(f.Name, "of a new town is no record of the map. Write point and rect.")
			case p.Object != 0:
				return bad(f.Name, "has no object registry here. Use { record = true } or point and rect.")
			}
		case "key":
			if r.Entry.Key != base.Key {
				return bad(f.Name, "cannot change. Omit it or use %q.", base.Key)
			}
		case "hooks":
			if r.Entry.Hooks != base.Hooks {
				return bad(f.Name, "cannot change. Omit it or use %q.", base.Hooks)
			}
		case "offers":
			if r.Entry.Offers != base.Offers {
				return bad(f.Name, "cannot change. Omit it and write conversations in [[inn]].")
			}
		case mod.OffField:
		case "closes-after":
			if n := r.Entry.ClosesAfter; !secondContinues(n) || in.Mission != nil && !in.Mission(n) {
				return bad(f.Name, "names no mission %d. Use one of the game or a [[mission]] number of a mod, 1 to 127.", n)
			}
		case "opens-after":
			switch n := r.Entry.OpensAfter; {
			case ok:
				return bad(f.Name, "cannot open a destination. Use stages or won on [[inn]] to gate a talk.")
			case !secondContinues(n) || in.Mission != nil && !in.Mission(n):
				return bad(f.Name, "names no mission %d. Use one of the game or a [[mission]] number of a mod, 1 to 127.", n)
			}
		case "stock":
			switch {
			case ok:
				return bad(f.Name, "cannot change. Use [[shop]] things to put goods on sale.")
			case r.Entry.StockTown() > town.LastStock:
				return bad(f.Name, "must be 0 to %d: the town whose assortment the shop draws, or 0 for your [[shop]] things alone.", town.LastStock)
			}
		case "missions":
			return bad(f.Name, "cannot assign jobs. Use [[inn]] with town, npc, kind = 3 and topic.")
		default:
			return bad(f.Name, "is not supported for a town of the second game. Omit it and use name or brief for map text.")
		}
	}
	return nil
}

// Only chapter towns take a full layer and scenario offers.
func townCatalogTakesLayer(c *town.Catalog) bool {
	return !slices.ContainsFunc(c.Towns, func(e town.Entry) bool { return e.Offers != townOffersChapterKeys })
}

// The dump lists fixed destinations by identity and chapter towns in full.
func (f *FrontEnd) baseTownLayer(baseID string) (baseDumpLayer, error) {
	book := townBookOf(f.Base().Profile)
	if book == nil {
		return baseDumpLayer{}, fmt.Errorf("%s has no town catalog", baseID)
	}
	layer := baseDumpLayer{file: mod.TownsFile, read: true}
	for _, e := range book.catalog.Towns {
		layer.assets = append(layer.assets, baseDumpLayer{file: "assets/towns/" + e.Description + ".json", data: townDescriptionData[e.Description]})
	}
	if !townCatalogTakesLayer(book.catalog) {
		var d mod.TownData
		for _, e := range book.catalog.Towns {
			d.Records = append(d.Records, mod.TownRecord{Entry: e, Fields: []mod.PatchField{{Name: "key"}}})
		}
		head := []byte("# Keep the towns you change. Add name, brief, map-point, picture or description. See assets/towns for the JSON files.\n")
		data, err := mod.WriteTownData(head, mod.TownData{}, d)
		layer.data = data
		return layer, err
	}
	head := []string{fmt.Sprintf("Layer 0 of the town catalog of %s: every town with every key, at its value.", baseID),
		"Keep the [[town]] tables you change and, in each, id and the keys you change."}
	entries := slices.Clone(book.catalog.Towns)
	if name, ok := decodeSaveLabel(f.Words.WorldHomeTitle, f.textSelector()); ok && strings.TrimSpace(name) != "" {
		for i := range entries {
			if entries[i].Name == "" {
				entries[i].Name = name
			}
		}
	} else {
		layer.note = fmt.Sprintf("%s: the install's town title % x does not read back from UTF-8; name is left out", mod.TownsFile, f.Words.WorldHomeTitle)
		head = append(head, layer.note+".")
	}
	var rows []town.OfferRow
	if c := f.Campaign.Value(); f.Campaign.Err() == nil {
		rows = scenarioTavern(c, book.chapterTowns())
		head = append(head, "Each [[tavern]] table is a tavern row of the scenario; keep town, chapter and npc of a row you change.",
			"Each [[shop]] and [[school]] table is a mission the building hands out; keep town, chapter and mission.")
	}
	data, err := mod.WriteTowns(head, entries, rows...)
	if err != nil {
		return baseDumpLayer{}, err
	}
	layer.data = data
	return layer, nil
}

// shippedTownHooks is the hook set every shipped catalog names each of its
// descriptions under, so a layer cannot name a shipped description under
// another set.
func shippedTownHooks() map[string]string {
	hooks := map[string]string{}
	for _, b := range townBooks {
		for _, e := range b.catalog.Towns {
			hooks[e.Description] = e.Hooks
		}
	}
	return hooks
}

// readModTownArt reads every file a mod's description names by a "mod:"
// key, by that key. A missing file, or a bound entry naming one, is an
// error.
func readModTownArt(d *town.Description, file *mod.TownDescriptionFile) (map[string][]byte, error) {
	files, err := mod.TownArtFiles(d)
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	for _, f := range files {
		b, drafted := file.Drafts[f.Path]
		if !drafted {
			if b, _, err = mod.TownArt.ReadIn(file.Dir, f.Path); err != nil {
				return nil, fmt.Errorf("art %q: %w", f.Key, err)
			}
		}
		out[f.Key] = b
	}
	return out, nil
}

func (in modTownInstall) warnTownArt(d *town.Description, at mod.Source, path string, art map[string][]byte, warned map[[2]string]bool) {
	report := func(key string, err error) {
		file, _ := mod.TownArt.Path(strings.TrimPrefix(key, mod.ModArtPrefix))
		id := [2]string{at.Mod, file}
		if warned[id] {
			return
		}
		warned[id] = true
		log := at.Errorf("description %s: %v", path, err)
		var size *screenart.SizeError
		if errors.As(err, &size) {
			args := []any{at.Mod, path, file, size.Got[0], size.Got[1], size.Want[0], size.Want[1]}
			if size.Maximum {
				in.Warn(mod.Refuse("editor.mod.warn.townartmax", log, args...))
			} else {
				in.Warn(mod.Refuse("editor.mod.warn.townartsize", log, args...))
			}
			return
		}
		in.Warn(mod.Refuse("editor.mod.warn.townart", log, at.Mod, path, file, strings.TrimPrefix(err.Error(), key+": ")))
	}
	d.VisitArt(func(entries []town.ArtSpec) {
		lib := screenArtOf(modTownArtSource{files: art})
		for _, entry := range entries {
			if strings.HasPrefix(entry.Key, mod.ModArtPrefix) {
				lib.CheckFiles(path, entry, report)
			}
		}
	})
}

// modTownArtSource reads a mod's town description's art: a "mod:" key from
// the files the mod carries, every other key from the install.
type modTownArtSource struct {
	install terrain.EntrySource
	files   map[string][]byte
}

func (s modTownArtSource) ReadFile(key string) ([]byte, error) {
	if strings.HasPrefix(key, mod.ModArtPrefix) {
		if b, ok := s.files[key]; ok {
			return b, nil
		}
		return nil, fmt.Errorf("%s: the mod carries no such file", key)
	}
	if s.install == nil {
		return nil, fmt.Errorf("%s: no archive", key)
	}
	return s.install.ReadFile(key)
}

// modTownInstall answers whether the install holds what a mod's description
// names. A nil function skips its check: the install has no such archive, or
// the caller is a test over a bare filesystem.
type modTownInstall struct {
	Archives        *Archives
	Warn            func(error)
	CustomInnStages func() bool
	// Entry reports whether the install holds an art address.
	Entry func(key string) bool
	// Track reports whether the install's music names a track.
	Track func(name string) bool
	// Sound reports whether the install's sounds hold a named sample.
	Sound func(key string) bool
	// Text reports whether the install or a loaded mod holds a text file.
	Text func(path string) bool
	// NPC reports whether the install's NPC table holds a record.
	NPC func(npc int) bool
	// Mission reports whether the world map holds a mission record.
	Mission func(n int) bool
	// Before is where the second campaign stands when mission n plays
	// (missionBefore); nil takes each mission at its own number.
	Before func(n int) int
	// Talk reports whether the install's or a loaded mod's town text holds
	// a talk section.
	Talk func(key string) bool
	// Joins are the companion joins the companions kind, which applies
	// before the towns kind, recorded.
	Joins mod.CompanionData
	// Globals are the globals the globals kind, which applies before the
	// towns kind, declared; nil does not judge a row's global.
	Globals *mod.GlobalData
	// Character is the registry key of a character key of the catalog;
	// nil reads an install character's key (npc<N>).
	Character func(key string) (string, bool)
	// Table holds the definitions hires are built from and the prices of the
	// game; nil judges no level and no price of a squad.
	Table *mapload.Table
	// Item reports whether a name is an item's; nil judges none.
	Item func(name string) bool
}

// check refuses a description that names an art entry, a music track or a
// sound the install does not hold, naming the field and the value. A "mod:"
// key names a file of the mod and is read separately.
func (in modTownInstall) check(d *town.Description, offers string) error {
	if in.Entry != nil {
		for _, e := range d.ArtEntries() {
			for _, key := range e.Keys() {
				if !strings.HasPrefix(key, mod.ModArtPrefix) && !in.Entry(key) {
					return fmt.Errorf("art %q: key %q is not an entry of the install; use %q for a file of the mod", e.Name, key, mod.ModArtPrefix+"path")
				}
			}
		}
	}
	if in.Track != nil {
		tracks := func(where string, m town.MusicSpec) error {
			for _, name := range append([]string{m.Track}, m.Tracks...) {
				if name != "" && !in.Track(name) {
					return fmt.Errorf("%s: track %q is not a track of the install's music", where, name)
				}
			}
			return nil
		}
		if err := tracks("music", d.Music); err != nil {
			return err
		}
		for _, r := range d.Rooms {
			if r.Music != nil {
				if err := tracks("room "+r.Name+" music", *r.Music); err != nil {
					return err
				}
			}
		}
	}
	if in.Sound == nil {
		return nil
	}
	shipped := map[string]bool{}
	for _, book := range townBooks {
		for _, e := range book.catalog.Towns {
			if e.Offers == offers {
				visitTownSounds(book.descriptions[e.Description], func(_, _, _, key string) {
					shipped[key] = true
				})
			}
		}
	}
	var missing error
	visitTownSounds(d, func(where, kind, name, key string) {
		if missing == nil && key != "" && !shipped[key] && !in.Sound(key) {
			missing = fmt.Errorf("%s: %s %q key %q is not a sound of the install", where, kind, name, key)
		}
	})
	return missing
}

func visitTownSounds(d *town.Description, visit func(where, kind, name, key string)) {
	sounds := func(where string, s town.SoundSpec) {
		for _, slot := range s.Slots {
			visit(where, "slot", slot.Name, slot.Key)
		}
		for _, t := range s.Triggers {
			visit(where, "trigger", t.On, t.Key)
		}
	}
	sounds("sounds", d.Sounds)
	for _, r := range d.Rooms {
		if r.Scene != nil {
			sounds("room "+r.Name+" sounds", r.Scene.Sounds)
		}
	}
}

func shippedTownKey(key string) bool {
	for _, book := range townBooks {
		for _, e := range book.catalog.Towns {
			if e.Key == key {
				return true
			}
		}
	}
	return false
}
