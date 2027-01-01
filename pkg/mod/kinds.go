package mod

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"againrom/pkg/locale"
	"againrom/pkg/namefold"
	"againrom/pkg/town"
)

const (
	CharactersFile       = "data/characters.toml"
	CompanionsFile       = "data/companions.toml"
	FilesDir             = "files"
	CommonFiles          = "common"
	GlobalsFile          = "data/globals.toml"
	ItemsFile            = "data/items.toml"
	ManifestName         = "mod.toml"
	MapsFolder           = "maps"
	MissionsFile         = "data/missions.toml"
	ScreensFile          = "data/screens.toml"
	SettingsName         = "settings.toml"
	StateName            = "state.toml"
	SpeakersFile         = "data/speakers.toml"
	StructuresFile       = "data/structures.toml"
	ObjectsFile          = "data/objects.toml"
	FactorsFile          = "data/factors.toml"
	CreaturesFile        = "data/creatures.toml"
	SpellsFile           = "data/spells.toml"
	TerrainFile          = "data/terrain.toml"
	TownsFile            = "data/towns.toml"
	WeaponBodiesFile     = "data/wpnbodies.toml"
	WeaponBodiesLongFile = "data/weapon-bodies.toml"
	BodiesFile           = "data/bodies.toml"
	EntryName            = "main.star"
	scriptPattern        = "**/*.star"
	ReadmeName           = "README.md"
	buttonPattern        = ButtonsFolder + "/*.png"
	stringsPattern       = "text/{lang}/strings.toml"
	mapTextSuffix        = ".text"
	mapVariablesSuffix   = ".variables"
	mapDialogueSuffix    = ".dialogs"
	pagePattern          = "**/*.txt"
)

var WeaponBodiesFiles = []string{WeaponBodiesFile, WeaponBodiesLongFile}

func ScriptPath(name string) bool { return treeMatch(scriptPattern, name) }

// ButtonsFolder holds the pictures of the mod's small buttons.
const ButtonsFolder = AssetsFolder + "/buttons"

// ButtonPicture reports a picture of the mod's small buttons, which a script
// names.
func ButtonPicture(name string) bool { return treeMatch(buttonPattern, name) }

// PictureWord reports a word of icon= that names a file, not an item.
func PictureWord(word string) bool {
	return strings.HasPrefix(word, AssetsFolder+"/") || strings.HasSuffix(namefold.ModTree(word), ".png")
}

func StringsFile(lang string) string { return strings.ReplaceAll(stringsPattern, "{lang}", lang) }

// MapLabelFile names the editor's variable labels beside a map.
func MapLabelFile(mapPath string) string {
	return strings.TrimSuffix(mapPath, filepath.Ext(mapPath)) + mapVariablesSuffix
}

func treeLanguages(separator string) string {
	var codes []string
	for _, l := range locale.All() {
		codes = append(codes, l.Code)
	}
	return strings.Join(codes, separator)
}

// DataClass is whether a kind of mod data is a catalog of game data the base
// fills, or configuration the mod brings with no base catalog.
type DataClass uint8

const (
	// CatalogData is game data the base holds as layer 0; each mod's
	// records are a layer over it by record key.
	CatalogData DataClass = iota + 1
	// ConfigurationData has no base catalog: the mod's records are its
	// own, and DataKind.Base says why.
	ConfigurationData
)

func (c DataClass) String() string {
	if c == CatalogData {
		return "catalog"
	}
	return "configuration"
}

// Layering is how the records of the mods of a set combine.
type Layering uint8

const (
	// LayerMerged records are patches merged by Merge over layer 0: two
	// mods set one field only when load-after orders them, the later wins
	// and the check names the override.
	LayerMerged Layering = iota + 1
	// LayerKept records keep the combination rules the kind had before it
	// was declared here; Owner names the story that migrates the kind.
	LayerKept
	// LayerOwn records are each mod's own; no two mods name one record.
	LayerOwn
)

func (l Layering) String() string {
	switch l {
	case LayerMerged:
		return "merged"
	case LayerKept:
		return "kept"
	}
	return "own"
}

// DataKind declares one kind of mod data.
type DataKind struct {
	// Name names the kind in docs/mods/MODS.md and in the base dump.
	Name string
	// Files are the names the kind's file is read under, relative to the
	// mod; the first is the name to use. A mod holds at most one of them.
	Files []string
	// Key is the field or fields that name one record.
	Key   string
	Class DataClass
	Layer Layering
	// Base names layer 0 of a catalog kind, or says why a configuration
	// kind has no base catalog.
	Base string
	// Shared is the rule for two mods that name one record.
	Shared string
	// Owner is the story that migrates a kept kind onto Merge.
	Owner string
	// Dump reports that the base dump writes the kind's layer 0.
	Dump     bool
	Paths    []string
	Format   string
	Language string
	Found    string
	State    bool
	// stateless tells that what mod id gives d by the kind changes no game
	// state though State is set; nil when it always does.
	stateless  func(d Data, id string) bool
	NoDigest   bool
	install    FileKind
	references []Reference
	// read parses one file of the kind from one mod, refusing a value at
	// its file and line, and adds the records to d.
	read func(r DataReader, d *Data, rel string, src []byte) error
	// named reads the files of a mod whose names declare records of the
	// kind, after its table file, and reports whether it holds one.
	named func(r DataReader, d *Data, t Tree) (bool, error)
	// write is the kind's file source at rel with its records made those
	// of d, keeping the bytes of every record d leaves unchanged; nil when
	// the editor writes no file of the kind.
	write func(rel string, source []byte, d Data) ([]byte, error)
	// readHeld reads one file of a kind the editor writes and the game
	// reads no other way into d's records; nil when read does.
	readHeld func(rel string, src []byte, d *Data) error
	// openHeld is what the editor's project holds of one named file of a
	// held kind at the mod's open, checked; nil holds the file's bytes.
	openHeld func(id, dir, rel string, src []byte, hold func(rel string, b []byte)) error
	// order is where a merged kind's records keep the load order the mods
	// state, and whether the kind holds none.
	order func(d *Data) (empty bool, at *Precedence)
	// text marks a kind whose records cite text keys of the strings files.
	text bool
	// summary is the check's line on the kind's records; "" when none.
	summary func(d Data) string
	// Draft is how the map editor drafts the kind's files; zero when no
	// page drafts them.
	Draft Drafting
	// drop takes out of d the kind's records the mod's folder gave, for the
	// editor's draft of the file to be read in their place; nil when the run
	// reads no draft of the kind through read.
	drop func(d *Data, mod string)
	// pictures is where the kind hands on the pictures of its first
	// reference's folder; nil when read takes them itself.
	pictures func(d *Data) *map[string][]byte
	// lookup is the text lookup over the drafts of a kind others cite.
	lookup func(lang string, file func(rel string) ([]byte, bool)) (textLookup, error)
}

// mergedShared is the rule a merged kind's records follow.
const mergedShared = "yes, when `load-after` orders the mods: the later wins and the check names the override; without an order the launch is refused"

// The tree rows of a mission's files, named by the place rule (MissionPlace).
const (
	missionMapsKind  = "mission maps"
	missionPagesKind = "mission pages"
	mapLabelsKind    = "map variable numbers and names"
	dialoguesKind    = "mission dialogues"
)

var missionMapPaths, missionPagePaths, mapLabelPaths, missionDialoguePaths = missionTreeRows()

var dataKinds = []DataKind{
	// The factors apply before the items: an item's numbers and the check of
	// a fire or water weapon read the changed factors.
	{
		Format: "TOML subset, numbers with a fraction", Language: "shared", Found: "held file", State: true,
		Name: "factors", Files: []string{FactorsFile}, Key: "`material` or `tier`, its name in the item tables; `key` of a material the mod adds",
		Class: CatalogData, Layer: LayerMerged,
		Base:   "the materials and the tiers of the definition table with their seven factors",
		Shared: mergedShared + "; one field is one factor of one material or tier",
		read:   readFactors, write: factorKind.write, text: true,
		order: func(d *Data) (bool, *Precedence) { return d.Factors.Empty(), &d.Factors.Order },
		Draft: Drafting{Context: DraftAlways, Held: true}, drop: factorKind.drop,
		summary: factorKind.summary,
	},
	{
		Format: "TOML subset; PNG", Language: "shared", Found: "held file; row sprite", State: true,
		Paths: []string{"assets/items/**/*.png"}, references: []Reference{ItemSprite},
		Name: "items", Files: []string{ItemsFile}, Key: "the row: `key` (an added item or weapon row), `item` (a shipped row); a mask bit is one field of its row",
		Class: CatalogData, Layer: LayerMerged,
		Base:   "the armour, shield and weapon rows of the definition table with their material masks; added rows take free code rows",
		Shared: mergedShared + "; one field is one number of a row, one mask bit (row, tier, material) or `off`; two mods adding one key need `load-after` too",
		read:   readItems, write: writeItems, text: true,
		order: func(d *Data) (bool, *Precedence) { return d.Items.Empty(), &d.Items.Order },
		Draft: Drafting{Context: DraftAlways, Held: true}, drop: dropItems,
		pictures: func(d *Data) *map[string][]byte { return &d.Items.Pictures },
		summary: func(d Data) string {
			if d.Items.Empty() {
				return ""
			}
			s := fmt.Sprintf("items added=%d changed=%d materials=%d weapons=%d",
				len(d.Items.Of(ItemArmour)), len(d.Items.Changes), len(d.Items.Of(ItemMaterial)), len(d.Items.Of(ItemWeapon)))
			if n := len(d.Items.Positions); n > 0 {
				s += fmt.Sprintf(" positions=%d", n)
			}
			if n := len(d.Items.Of(ItemTreasure)); n > 0 {
				s += fmt.Sprintf(" treasures=%d", n)
			}
			if n := len(d.Items.Of(ItemThing)); n > 0 {
				s += fmt.Sprintf(" things=%d", n)
			}
			return s
		},
	},
	{
		Format: "TOML subset", Language: "shared", Found: "held file", State: true,

		Name: "characters", Files: []string{CharactersFile}, Key: "`key` (a character of the catalog); `target` (an edit of a definition row or a family of tier rows)",
		Class: CatalogData, Layer: LayerMerged,
		Base:   "the install's npc.reg records and campaign companions, keyed `npc<n>`; `target` edits existing definition rows",
		Shared: "catalog keys: " + mergedShared + "; `off` switches a mod's character off; target edits: all operations apply in load order, including overlapping families and rows, without requiring load-after",
		read:   readCharacters, write: writeCharacters, text: true,
		order: func(d *Data) (bool, *Precedence) { return d.Characters.Empty(), &d.Characters.Order },
		Draft: Drafting{Context: DraftAlways, Held: true}, drop: dropCharacters,
		summary: func(d Data) string {
			if d.Characters.Empty() {
				return ""
			}
			edited, added := 0, 0
			for _, r := range d.Characters.Rows {
				if r.Target != "" {
					edited++
				} else {
					added++
				}
			}
			if added == 0 {
				return fmt.Sprintf("characters edited=%d", edited)
			}
			return fmt.Sprintf("characters edited=%d added=%d", edited, added)
		},
	},
	{
		Format: "TOML subset", Language: "shared", Found: "held file", State: true,

		Name: "screens", Files: []string{ScreensFile}, Key: "`key`, within the mod",
		Class: ConfigurationData, Layer: LayerOwn,
		Base:   "a mod's information screens and menu actions are additions to the menus; the base has no screen of this kind to change",
		Shared: "no: a screen is its mod's own; one action is added by one mod",
		read:   readScreens, write: writeScreens, text: true,
		Draft: Drafting{Held: true},
		summary: func(d Data) string {
			if d.Screens.Empty() {
				return ""
			}
			main, game := d.Screens.Count()
			return fmt.Sprintf("screens=%d main-menu=%d game-menu=%d", len(d.Screens.Screens), main, game)
		},
	},
	{
		Format: "TOML subset", Language: "shared", Found: "held file", State: true,

		Name: "companions", Files: []string{CompanionsFile}, Key: "`chapter` and `companion`",
		Class: CatalogData, Layer: LayerMerged,
		Base:   "the campaign's own comings in the second game, by the same pair; empty in the first, whose towns grant every companion on arrival",
		Shared: mergedShared + "; `off` switches a condition off",
		read:   joinKind.read, write: joinKind.write,
		order: func(d *Data) (bool, *Precedence) { return d.Companions.Empty(), &d.Companions.Order },
		Draft: Drafting{Held: true},
		summary: func(d Data) string {
			if d.Companions.Empty() {
				return ""
			}
			return fmt.Sprintf("companion joins=%d", len(d.Companions.Joins))
		},
	},
	{
		Format: "TOML subset; PNG icons, projectile sheets, WAV sounds", Language: "shared", Found: "held file; row icon, cast, burst and sounds", State: true,
		Paths:      []string{"assets/spells/*.png", "assets/spells/*.16a", "assets/spells/*.256", "assets/spells/*.wav"},
		references: []Reference{SpellIcon, SpellEffect, SpellSound},
		Name:       "spells", Files: []string{SpellsFile}, Key: "`target`, a spell name (Spell names), and the field; `[global]` keys",
		Class: CatalogData, Layer: LayerMerged,
		Base:   "the spell rows of the definition table, each keyed by its catalog name; the rows of the mods merge one per spell",
		Shared: "yes, for different fields: the rows merge one per spell in load order; one field of one spell, or one global key, set by two mods is refused, `load-after` or not; two mods that bring one spell with the same numbers agree",
		read:   readSpells, write: writeSpells,
		order: func(d *Data) (bool, *Precedence) { return d.Spells.Empty(), &d.Spells.Order },
		Draft: Drafting{Context: DraftAlways, Held: true}, drop: dropSpells,
		pictures: func(d *Data) *map[string][]byte { return &d.Spells.Pictures },
		summary: func(d Data) string {
			if d.Spells.Empty() {
				return ""
			}
			return fmt.Sprintf("spells edited=%d global=%d", len(d.Spells.Rows), len(d.Spells.Global.Globals()))
		},
	},
	{
		Format: "TOML subset; PNG or 256-colour unit sheets", Language: "shared", Found: "held file; row heroes and heroes_l", State: true,
		Paths: []string{"assets/bodies/**/*.png", "assets/bodies/**/*.256"}, references: []Reference{BodySheetPicture},
		Name: "body sheets", Files: []string{BodiesFile}, Key: "`name`",
		Class: CatalogData, Layer: LayerMerged,
		Base:   "empty: a shipped body is a registry class and its sheets, not a body sheet; a sheet may not take a shipped name",
		Shared: mergedShared + "; a later sheet replaces the whole sheet; `off` switches a sheet off",
		read:   bodyKind.read, write: bodyKind.write,
		order: func(d *Data) (bool, *Precedence) { return d.Bodies.Empty(), &d.Bodies.Order },
		Draft: Drafting{Held: true},
	},
	{
		Format: "TOML subset", Language: "shared", Found: "held file", State: true,

		Name: "weapon bodies", Files: WeaponBodiesFiles, Key: "the weapon row, by `weapon`, `row` or both",
		Class: CatalogData, Layer: LayerMerged,
		Base:   "the shipped body list: the body of each weapon row",
		Shared: mergedShared + "; a weapon row is never switched off",
		read:   weaponKind.read, write: weaponKind.write,
		order: func(d *Data) (bool, *Precedence) { return d.Bodies.Empty(), &d.Bodies.Order },
		Draft: Drafting{Held: true},
		summary: func(d Data) string {
			if d.Bodies.Empty() {
				return ""
			}
			return fmt.Sprintf("weapon bodies=%d body sheets=%d", len(d.Bodies.Weapons), len(d.Bodies.Bodies))
		},
	},
	// The terrain rows apply before the missions: a mission's map check reads
	// the land kinds of the mod groups its map uses.
	{
		Format: "TOML subset; 8-bit BMP or PNG strips", Language: "shared", Found: "held file; strip group via install path", State: true,

		Name: "terrain", Files: []string{TerrainFile}, Key: "`group`",
		Class: ConfigurationData, Layer: LayerOwn,
		Base:   "a mod's terrain groups are additions, groups 13 to 31 with their strips; the install's groups 0 to 12 take no row",
		Shared: "no: a group is one mod's",
		read:   readTerrain, write: terrainKind.write,
		Draft: Drafting{Context: DraftAlways, Held: true}, drop: terrainKind.drop,
		summary: terrainKind.summary,
	},
	// The globals apply before the missions: the missions' map check reads
	// the ids each mod declares.
	{
		Format: "TOML subset", Language: "shared; a note per language", Found: "held file", State: true,
		Name: "globals", Files: []string{GlobalsFile}, Key: "`id`, from 1 to 1024, within the mod",
		Class: ConfigurationData, Layer: LayerOwn,
		Base:   "a global is a variable of its mod that the mod's maps read, set and add; the base has none",
		Shared: "no: a global is its mod's own, and a map sees the globals of the mod that plays it",
		read:   globalKind.read, write: globalKind.write,
		Draft: Drafting{Context: DraftAlways, Held: true}, drop: globalKind.drop,
		summary: globalKind.summary,
	},
	// Each register's folder takes a carried item row in the item layer.
	{
		Format: "TOML subset; PNG", Language: "shared; text keys", Found: "held file; register icon and look, entry picture", State: true,
		Paths: []string{"assets/documents/*.png"}, references: []Reference{DocumentPicture},
		Name: "documents", Files: []string{DocumentsFile}, Key: "register `id`, from 1 to 64, within the mod; entry `id` within its register",
		Class: ConfigurationData, Layer: LayerOwn,
		Base:   "a register is its mod's folder of documents and its entries; the install's Valuable Documents are the stock register and take no row",
		Shared: "no: a register is its mod's own",
		read:   readDocuments, text: true, write: writeDocuments,
		Draft: Drafting{Context: DraftAlways, Held: true}, drop: func(d *Data, mod string) {
			d.Documents.Registers = slices.DeleteFunc(d.Documents.Registers, func(g DocumentRegister) bool { return g.Mod == mod })
		},
		summary: func(d Data) string {
			if d.Documents.Empty() {
				return ""
			}
			n := 0
			for _, r := range d.Documents.Registers {
				n += len(r.Entries)
			}
			return fmt.Sprintf("documents registers=%d entries=%d", len(d.Documents.Registers), n)
		},
	},
	// A doll is the bare figure a character's face number names; the worn
	// layers are drawn over it as over an install's.
	{
		Format: "TOML subset; PNG", Language: "shared", Found: "held file; row picture", State: true,
		Paths: []string{"assets/dolls/*.png"}, references: []Reference{DollPicture},
		Name: "dolls", Files: []string{DollsFile}, Key: "`figure` and `face`, a face number from 64 to 127",
		Class: ConfigurationData, Layer: LayerOwn,
		Base:   "empty: the install's figure folders stand below the faces a mod's doll takes",
		Shared: "no: two mods serving one figure and face are refused unless `load-after` orders them",
		read:   dollKind.read, write: dollKind.write,
		Draft: Drafting{Context: DraftAlways, Held: true}, drop: dollKind.drop,
		summary: dollKind.summary,
	},
	{
		Format: "TOML subset", Language: "shared; {lang} in map", Found: "held file; row map and texts", State: true,
		references: []Reference{MissionMap, MissionTexts},
		Name:       "missions", Files: []string{MissionsFile}, Key: "`number`; `key` within the mod",
		stateless: func(d Data, id string) bool { return d.Missions.pointsAlone(id) },
		Class:     CatalogData, Layer: LayerMerged,
		Base:   "empty: the campaign decoder's missions; rows add guest or campaign missions, replace maps, set AutoGetMission, Payment and parties; `[[mission-point]]` tables move the world-map points of missions",
		Shared: mergedShared + "; a later mission replaces the whole mission; the last mod in load order gives a mission's `map-point`, with or without `load-after`; `off` switches a mission off; one guest mission plays after one win",
		read:   readMissions, named: readMissionMaps, text: true, write: writeMissionRows,
		order: func(d *Data) (bool, *Precedence) { return d.Missions.Empty(), &d.Missions.Order },
	},
	{
		Format: "TOML subset; JSON; BMP; PNG; UTF-8 TXT", Language: "shared; name, description and talk texts per language", Found: "held file; description; mod: art; talk install path", State: true,
		Paths: []string{"assets/towns/**/*.json", "assets/towns/**/*.bmp", "assets/towns/**/*.png"}, references: []Reference{TownDescription, TownPicture},
		Name: "towns", Files: []string{TownsFile}, Key: "`id`; a tavern row by `town`, `chapter` and `npc`; a shop or school row by `town`, `chapter` and `mission`; an inn row by `topic` and `npc`; a hire by `hire` and `from`",
		Class: CatalogData, Layer: LayerMerged, Dump: true,
		Base:   "the install's town catalog; its tavern rows are the scenario's, its inn rows the catalog's",
		Shared: mergedShared + "; `off` removes an extra chapter town, a tavern row, an inn row or a hire's row of an earlier mod. `name` and `name-key` count as one field, as do `brief` and `brief-key`, and `stages` and `from` of an inn row",
		read:   readTowns, text: true, write: writeTownRows,
		order: func(d *Data) (bool, *Precedence) { return d.Towns.Empty(), &d.Towns.Order },
		summary: func(d Data) string {
			if d.Towns.Empty() {
				return ""
			}
			tavern, inn, hire := d.Towns.OfferRows(town.TavernTable), d.Towns.OfferRows(town.InnTable), d.Towns.OfferRows(town.HireTable)
			s := fmt.Sprintf("town records=%d", len(d.Towns.Records))
			if inn+tavern > 0 {
				s += fmt.Sprintf(" tavern rows=%d", tavern)
			}
			if inn > 0 {
				s += fmt.Sprintf(" inn rows=%d", inn)
			}
			if hire > 0 {
				s += fmt.Sprintf(" hire rows=%d", hire)
			}
			return s
		},
	},
	// The speaker records apply after the characters: layer 0 of the
	// character catalog is the install's records alone.
	{
		Format: "TOML subset; PNG faces", Language: "shared", Found: "held file; row picture", State: true,
		Paths: []string{"assets/speakers/*.png"}, references: []Reference{SpeakerPicture},
		Name: "speakers", Files: []string{SpeakersFile}, Key: "`id`, a record number from 20000 to 99999",
		Class: CatalogData, Layer: LayerMerged,
		Base:   "empty: the install's records stand below the band of numbers a mod's record takes",
		Shared: mergedShared + "; `off` switches a record off",
		read:   speakerKind.read, write: speakerKind.write, openHeld: openHeldSpeakers,
		order: func(d *Data) (bool, *Precedence) { return d.Speakers.Empty(), &d.Speakers.Order },
		Draft: Drafting{Context: DraftAlways, Held: true}, drop: speakerKind.drop,
		summary: speakerKind.summary,
	},
	{
		Format: "TOML subset; PNG", Language: "shared", Found: "held file; row picture, destroyed and info_picture", State: true,
		Paths: []string{"assets/structures/*.png"}, references: []Reference{StructurePicture},
		Name: "structures", Files: []string{StructuresFile}, Key: "`key`, a name of 1 to 32 characters of a-z, 0-9 and _",
		Class: CatalogData, Layer: LayerMerged,
		Base:   "empty: a row takes a class id above the install's, in the order the rows are stated",
		Shared: mergedShared + "; `off` switches a row off and keeps its class id",
		read:   readStructures, write: structureKind.write,
		order: func(d *Data) (bool, *Precedence) { return d.Structures.Empty(), &d.Structures.Order },
		Draft: Drafting{Context: DraftAlways, Held: true}, drop: structureKind.drop,
		summary: structureKind.summary,
	},
	{
		Format: "TOML subset; PNG", Language: "shared", Found: "held file; row picture", State: true,
		Paths: []string{"assets/objects/*.png"}, references: []Reference{ObjectPicture},
		Name: "objects", Files: []string{ObjectsFile}, Key: "`key`, a name of 1 to 32 characters of a-z, 0-9 and _",
		Class: CatalogData, Layer: LayerMerged,
		Base:   "empty: a row takes a placement byte above the install's, in the order the rows are stated",
		Shared: mergedShared + "; `off` switches a row off and keeps its placement byte",
		read:   objectKind.read, write: objectKind.write,
		order: func(d *Data) (bool, *Precedence) { return d.Objects.Empty(), &d.Objects.Order },
		Draft: Drafting{Context: DraftAlways, Held: true}, drop: objectKind.drop,
		summary: objectKind.summary,
	},
	{
		Format: "TOML subset; unit sheets, colour tables, BMP, WAV", Language: "shared", Found: "held file; row sheet, info_picture and sounds", State: true,
		Paths:      []string{"assets/creatures/**/*.256", "assets/creatures/**/*.pal", "assets/creatures/**/*.bmp", "assets/creatures/**/*.wav"},
		references: []Reference{CreatureSheet, CreaturePicture, CreatureSound},
		Name:       "creatures", Files: []string{CreaturesFile}, Key: "`key`, a name of 1 to 32 characters of a-z, 0-9 and _",
		Class: CatalogData, Layer: LayerMerged,
		Base:   "empty: a row takes a unit class id and type id above the install's, in the order the rows are stated",
		Shared: mergedShared + "; `off` switches a row off and keeps its class id",
		read:   readCreatures, write: creatureKind.write,
		order: func(d *Data) (bool, *Precedence) { return d.Creatures.Empty(), &d.Creatures.Order },
		Draft: Drafting{Context: DraftAlways, Held: true}, drop: creatureKind.drop,
		summary: creatureKind.summary,
	},
	{
		Format: "TOML subset", Language: "shared; labels per language", Found: "held file", State: false,

		Name: "settings", Files: []string{SettingsName}, Key: "the table name",
		Class: ConfigurationData, Layer: LayerOwn,
		Base:   "a setting is a knob of its mod, chosen per launch and kept in the save's mod mark; the base has none",
		Shared: "no: a setting is its mod's own",
		read:   readSettings, write: writeSettings,
		Draft: Drafting{Context: DraftAlways, Held: true},
	},
	{Name: "state", Files: []string{StateName}, Format: "TOML subset", Language: "shared", Found: "held file", State: true,
		Draft: Drafting{Context: DraftAlways, Held: true}},
	{Name: "manifest", Files: []string{ManifestName}, Format: "TOML subset", Language: "shared", Found: "required fixed path"},
	{Name: "entry script", Files: []string{EntryName}, Format: "Starlark", Language: "shared", Found: "optional fixed path; existing manifest entry"},
	{Name: "script modules", Paths: []string{scriptPattern}, Format: "Starlark", Language: "shared", Found: "script load", Draft: Drafting{Held: true}},
	{Name: "button pictures", Paths: []string{buttonPattern}, Format: "PNG, 32x32", Language: "shared", Found: "icon of ui.icon in a script"},
	{Name: "strings", Paths: []string{stringsPattern}, Format: "TOML subset", Language: treeLanguages(" or "), Found: "fixed path per language", write: writeStrings, readHeld: readHeldStrings, Draft: Drafting{Context: DraftCited, Held: true}, lookup: DraftText},
	{Name: missionMapsKind, Paths: missionMapPaths, Format: "ALM or ALMX", Language: "shared or " + treeLanguages("/"), Found: "mission row"},
	{Name: missionPagesKind, Paths: append(slices.Clone(missionPagePaths), "<N>.text/*.txt", "<N>.text/{lang}/*.txt"), Format: "UTF-8 TXT", Language: "shared or " + treeLanguages("/"), Found: "beside map; row texts as lower layer"},
	{Name: dialoguesKind, Paths: append(slices.Clone(missionDialoguePaths), ModDialogs+"/*.toml"), Format: "TOML subset", Language: "texts per language key", State: true, Found: "beside an .almx map; a message action's label names the file; in " + ModDialogs + "/, a tavern row's talk"},
	{Name: mapLabelsKind, Paths: mapLabelPaths, Format: "JSON", Language: "shared", Found: "beside map; editor only"},
	{Name: "install pictures", Paths: []string{"files/{layer}/**/*.bmp", "files/{layer}/**/*.png", "files/{layer}/**/*.256", "files/{layer}/**/*.16a", "files/{layer}/**/*.16", "files/{layer}/**/*.pal", "files/{layer}/**/*.256/frame_*.png", "files/{layer}/**/*.16a/frame_*.png"}, Format: "BMP, PNG, native sheet or palette", Language: CommonFiles + " or " + treeLanguages("/"), Found: "install path", install: FilePicture, Draft: installDrafts},
	{Name: "install sounds", Paths: []string{"files/{layer}/**/*.wav"}, Format: "PCM or Microsoft ADPCM WAV", Language: CommonFiles + " or " + treeLanguages("/"), Found: "install path", install: FileSound, Draft: installDrafts},
	{Name: "install texts", Paths: []string{"files/{layer}/**/*.txt"}, Format: "UTF-8 TXT", Language: CommonFiles + " or " + treeLanguages("/"), Found: "install path", install: FileText, Draft: installDrafts},
	{Name: "install registries", Paths: []string{"files/{layer}/**/map.reg", "files/{layer}/**/scenario.reg", "files/{layer}/**/globalmap.reg", "files/{layer}/**/npc.reg"}, Format: "REG registry", Language: CommonFiles + " or " + treeLanguages("/"), Found: "install path", install: FileRegistry, Draft: installDrafts},
	{Name: "map by number", Paths: []string{"<N>.alm", "<N>.almx", "maps/<N>.alm", "maps/<N>.almx"}, Format: "ALM or ALMX", Language: "shared", Found: "campaign mission number"},
	{Name: "read-me", Files: []string{ReadmeName}, Format: "Markdown", Language: "shared", Found: "fixed path; for people", NoDigest: true},
}

// DataKinds lists the declared kinds of mod data, in the order the game
// applies them.
func DataKinds() []DataKind {
	var out []DataKind
	for _, k := range dataKinds {
		if k.Validates() {
			out = append(out, k)
		}
	}
	return out
}

func TreeKinds() []DataKind { return slices.Clone(dataKinds) }

// ScriptDataKind is the kind whose file game.data.add reads under rel.
func ScriptDataKind(rel string) (DataKind, bool) {
	for _, k := range dataKinds {
		if k.Validates() {
			for _, file := range k.Files {
				if namefold.ModTree(file) == namefold.ModTree(rel) {
					return k, true
				}
			}
		}
	}
	return DataKind{}, false
}

// ScriptDataFiles lists every name game.data.add reads, sorted and joined.
func ScriptDataFiles() string {
	var names []string
	for _, k := range dataKinds {
		if k.Validates() {
			names = append(names, k.Files...)
		}
	}
	slices.Sort(names)
	return strings.Join(names, ", ")
}

// Read parses one file of the kind from the mod r reads, refusing a value at
// its file and line, and adds its records to d.
func (k DataKind) Read(r DataReader, d *Data, rel string, src []byte) error {
	return k.read(r, d, rel, src)
}

// ChangesState reports that what mod id gives d by the kind changes the state
// of the game, so a save made with it needs the mod.
func (k DataKind) ChangesState(d Data, id string) bool {
	return k.State && (k.stateless == nil || !k.stateless(d, id))
}

// ReadNamed reads the files of the mod t whose names declare records of the
// kind, after its table file, and reports whether the mod holds one.
// A kind no file name declares reads nothing.
func (k DataKind) ReadNamed(r DataReader, d *Data, t Tree) (bool, error) {
	if k.named == nil {
		return false, nil
	}
	return k.named(r, d, t)
}

// ReadHeld reads the file src at rel the editor writes into d's records:
// the kind's reader, else its held-file reader.
func (k DataKind) ReadHeld(r DataReader, d *Data, rel string, src []byte) error {
	switch {
	case k.read != nil:
		return k.read(r, d, rel, src)
	case k.readHeld != nil:
		return k.readHeld(rel, src, d)
	}
	return refuseWords("kind.noread", "the editor reads no %s file", k.Name)
}

// Write is the kind's file source with its records made those of d: a kept
// record keeps its lines and comments but for its changed values, a record d
// lacks leaves and a new one is appended. A kind the editor does not write
// is refused.
func (k DataKind) Write(rel string, source []byte, d Data) ([]byte, error) {
	if k.write == nil {
		return nil, refuseWords("kind.nowrite", "the editor writes no %s file", k.Name)
	}
	return k.write(rel, source, d)
}

// Cites is the text keys the kind's file src at rel cites, sorted, as its
// reader asks them; a key r's Text lacks is cited all the same. A kind
// whose records cite no text answers none.
func (k DataKind) Cites(r DataReader, rel string, src []byte) ([]string, error) {
	if !k.text {
		return nil, nil
	}
	look, seen := r.Text, map[string]bool{}
	r.Text = func(key string) (string, bool) {
		seen[key] = true
		if look != nil {
			if v, ok := look(key); ok {
				return v, true
			}
		}
		return key, true
	}
	err := k.read(r, &Data{}, rel, src)
	return slices.Sorted(maps.Keys(seen)), err
}

// WrittenKind is the kind whose file the editor writes under rel.
func WrittenKind(rel string) (DataKind, bool) {
	for _, k := range dataKinds {
		if k.write != nil && k.takes(rel) {
			return k, true
		}
	}
	return DataKind{}, false
}

// Validates reports that the kind declares how its files are read.
func (k DataKind) Validates() bool { return k.read != nil }

// Summary is the check's line on the kind's records in d; "" when d holds
// none or the kind reports none.
func (k DataKind) Summary(d Data) string {
	if k.summary == nil {
		return ""
	}
	return k.summary(d)
}

// checkKindNames refuses a mod that holds one kind's file under two of its
// names, naming both.
func checkKindNames(t Tree) error {
	entries, err := t.ReadDir(".")
	if err != nil {
		return err
	}
	for _, d := range entries {
		if namefold.ModTree(d.Name()) == packedNamesFile {
			return refuseWords("kind.reserved", "%s is reserved for the packed mod name table", d.Name())
		}
	}
	for _, k := range dataKinds {
		var held []string
		for _, n := range k.Files {
			if st, err := t.Stat(n); err == nil && !st.IsDir() {
				held = append(held, n)
			}
		}
		if len(held) > 1 {
			return refuseWords("kind.both", "the mod holds both %s and %s; keep one of them", held[0], held[1])
		}
	}
	return nil
}

// DataReader is what a kind's reader knows of the mod whose file it reads.
type DataReader struct {
	// Mod is the mod's id and Dir its folder or RES file.
	Mod string
	Dir string
	// Lang is the language the mod's text is read in.
	Lang string
	// Settings are the mod's resolved settings.
	Settings []SettingValue
	// Text, when set, is the text lookup the reader asks in place of the
	// mod's strings files.
	Text func(key string) (string, bool)
	// Draft, when set, answers the bytes of a file the editor holds as a draft.
	Draft func(rel string) ([]byte, bool)
}

// text is the lookup the readers ask: r's Text, else the mod's strings.
func (r DataReader) text() (func(key string) (string, bool), error) {
	if r.Text != nil {
		return r.Text, nil
	}
	return TextLookup(r.Dir, r.Lang)
}

// Data is what the mods of a set declare, each kind in load order. A merged
// kind holds the mods' layer records; the game merges them over layer 0.
type Data struct {
	Items ItemData
	// Factors are what each mod changes of the materials and the tiers.
	Factors    FactorData
	Characters CharacterData
	Screens    ScreenData
	Companions CompanionData
	Spells     SpellData
	// Bodies are the body sheets and weapon bodies.
	Bodies   BodyData
	Missions MissionData
	Towns    TownData
	// Before is the records the writers of missions and towns diff
	// against; a kind that needs none leaves it empty.
	Before   DataBefore
	Terrain  TerrainData
	Speakers SpeakerData
	// Dolls are the paper dolls each mod declares.
	Dolls DollData
	// Structures are the structure classes each mod declares.
	Structures StructureData
	// Objects are the object classes each mod declares.
	Objects ObjectData
	// Creatures are the creatures each mod declares.
	Creatures CreatureData
	// Globals are the global variables each mod declares.
	Globals GlobalData
	// Documents are the document registers each mod declares.
	Documents DocumentData
	// Settings are the knobs the mod declares.
	Settings SettingData
	// Strings are the text of each language by its code, as the editor
	// writes the strings files.
	Strings map[string]Strings

	// spellGlobals and spellFields name the mod that set each spell global
	// and each field of a spell.
	spellGlobals map[string]string
	spellFields  map[string]string
	// spellSettings are the settings the spells file was read with; its
	// writer reads the source with them, so a value a setting gives keeps
	// its text while the edit leaves it.
	spellSettings []SettingValue
}

// SetOrder gives each merged kind that holds records the load order the
// mods state.
func (d *Data) SetOrder(order Precedence) {
	for _, k := range dataKinds {
		if k.order == nil {
			continue
		}
		if empty, at := k.order(d); !empty {
			*at = order
		}
	}
}
