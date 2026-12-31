// Package archtest enforces the againrom dependency DAG as an executable
// check rather than a review convention. It is a non-tier build/test helper
// under internal/ and is not itself policed by the DAG rules.
//
// The check is split into a pure evaluator (Check / CheckSimTests), which is
// exercised by a table of synthetic import graphs including the exact
// determinism-wall violation, and a loader (Load), which reads the live module
// tree. Import classification is by path so it cannot go hollow: an import is
// intra-module iff it equals the module path or has the module-path prefix (the
// module "againrom" has no dot, so a naive "no dot means stdlib" rule is wrong);
// otherwise it is stdlib iff its first path segment has no dot, else external.
package archtest

import (
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// ModulePath is the Go module path of this repository.
const ModulePath = "againrom"

// ebitenModule is the windowing/rendering engine, permitted only in the UI and
// cmd tiers (see externalAllowed).
const ebitenModule = "github.com/hajimehoshi/ebiten/v2"

// starlarkModule is the mod script interpreter, permitted only in pkg/modrt.
const starlarkModule = "go.starlark.net"

// allow maps a module-relative package path to the set of intra-module packages
// it may import. An entry ending in "/" is a wildcard matching any package under
// that prefix (e.g. "pkg/" matches every pkg/* package). Every package under the
// module — except the internal/ helpers — must appear here; an unlisted package
// is a fail-closed violation, so packages added later cannot silently escape the
// DAG.
var allow = map[string][]string{
	"pkg/formats/res":     {"pkg/namefold"},
	"pkg/formats/reg":     {"pkg/namefold"},
	"pkg/formats/alm":     {"pkg/scriptprofile", "pkg/rowtable", "pkg/formats/textinput", "pkg/namefold"},
	"pkg/formats/sprpack": {"pkg/formats/spr256", "pkg/formats/spr16"},
	"pkg/formats/spr256":  {"pkg/formats/bytecursor", "pkg/formats/pal"},
	"pkg/formats/spr16":   {"pkg/formats/bytecursor", "pkg/formats/pal"},
	// The byte-cursor leaf is the one bounded little-endian reader; the SAV
	// and databin decoders share it and keep their own error texts.
	"pkg/formats/bytecursor": {},
	"pkg/formats/databin":    {"pkg/formats/bytecursor"},
	"pkg/formats/pal":        {},
	// The bitmap and sprite decoders read their colour entries through the
	// palette leaf, the one owner of the blue-green-red entry layout.
	"pkg/formats/bmp": {"pkg/formats/pal"},
	// The WAV leaf owns the RIFF chunk walk; it imports nothing of this tree.
	"pkg/formats/wav":  {},
	"pkg/formats/fame": {},
	// The two character file leaves import only the shared effect pair codec.
	// The effect pair codec both character files share imports nothing.
	"pkg/formats/itemrec": {},
	"pkg/formats/a2c":     {"pkg/formats/itemrec"},
	"pkg/formats/alch":    {"pkg/formats/itemrec"},
	// textinput is a formats leaf because CP1251 conversion is a byte-format
	// concern. It may use the formats tier's narrowly-scoped x/text grant but
	// cannot reach UI or game state; pkg/locale answers the font remap.
	"pkg/formats/textinput": {"pkg/locale"},
	// The item-name leaf pairs itemname.bin's key array with itemname.txt's
	// line array and applies no code-page conversion of its own (0151 T12,
	// ITEM-DISPNAME-036): a line is stored as the bytes the file ships, for
	// pkg/render/text's own converter to read at draw time. It is added to
	// noExternalFormats below on that ground, and it depends on nothing else
	// in this tree — both files are read by a caller and handed in whole.
	"pkg/formats/itemname": {},
	"pkg/formats/itempkt":  {},
	// The save leaf reads the ORIGINAL GAME's save file. Its set was empty
	// until 0150 and the reasoning that emptied it was about the MAP TIER: the
	// block-plane records are a delta over a map's own terrain, and a leaf that
	// could import the map tier would be one refactor from resolving that delta
	// itself instead of reporting it. That reasoning is untouched and
	// pkg/mapload is still denied here.
	"pkg/formats/sav": {"pkg/formats/bytecursor", "pkg/formats/reg", "pkg/graphcopy", "pkg/scriptprofile", "pkg/savedclass", "pkg/itemvalue", "pkg/intmath"},
	// The graph copier is a reflection leaf a decoder uses to hand each
	// reader its own copy of one decoded value.
	"pkg/graphcopy":  {},
	"pkg/savedclass": {},
	"pkg/itemvalue":  {},
	"pkg/vfs":        {"pkg/formats/res", "pkg/hostfile", "pkg/installpath", "pkg/namefold"},
	// The data tier classifies a spell row's damage pair by asking the
	// simulation's spell-arm table, the one owner of which arm heals or drains.
	"pkg/data": {"pkg/vfs", "pkg/formats/reg", "pkg/rules", "pkg/intmath", "pkg/namefold", "pkg/sim", "pkg/herokind", "pkg/rowtable", "pkg/shopstock", "pkg/itemvalue"},
	// The simulation's item effect is the shop stock generator's effect record,
	// one type for the item and for the enchant that draws it.
	"pkg/sim": {"pkg/rules", "pkg/random", "pkg/intmath", "pkg/herokind", "pkg/scriptprofile", "pkg/shopstock", "pkg/savedclass", "pkg/itemvalue", "pkg/rowtable"},
	// The chooser by the starting hero's class and sex is a leaf every tier
	// that chooses a record by the hero can name.
	"pkg/herokind": {},
	// The one table of a map script's limits; the format, the simulation, the
	// editor and its window size and check against it.
	"pkg/scriptprofile": {"pkg/rowtable"},
	// The named-row table an edition's string fields name rows of; the game
	// table's check reads it. A stdlib-only leaf.
	"pkg/rowtable": {},
	"pkg/rules":    {"pkg/intmath"},
	"pkg/intmath":  {},
	// The random service is a leaf: its generators and named streams import
	// nothing of this tree, so every tier that draws can name it.
	"pkg/random": {},
	// The second game's shop rules read collections through their own
	// interface and draw through a caller's rand(); they code the hero's bag
	// as the engine's one item instance, so they read the simulation's item.
	// Their stock is drawn by the shared stock generator, and a mod's pair of
	// shape and material is read where the item tables keep it.
	"pkg/secondshop": {"pkg/data", "pkg/sim", "pkg/shopitem", "pkg/shopstock", "pkg/intmath", "pkg/formats/itempkt"},
	// The one shop item of both games holds the simulation's item unit.
	"pkg/shopitem": {"pkg/data", "pkg/sim", "pkg/itemvalue"},
	// The shop stock generator of both games is a leaf: each game supplies
	// its rules as a profile.
	"pkg/shopstock": {"pkg/formats/itemrec", "pkg/intmath", "pkg/rowtable"},
	// The map tier reads the starting hero in the hero slots a town catalog
	// names, the town package's type.
	"pkg/mapload":   {"pkg/formats/alm", "pkg/formats/itempkt", "pkg/data", "pkg/sim", "pkg/mod", "pkg/base", "pkg/rules", "pkg/intmath", "pkg/random", "pkg/herokind", "pkg/town", "pkg/scriptprofile", "pkg/shopstock", "pkg/namefold"},
	"pkg/mapedit":   {"pkg/formats/alm", "pkg/intmath", "pkg/scriptprofile"},
	"pkg/editormcp": {"pkg/hostfile"},
	"pkg/render":    {"pkg/sim", "pkg/vfs"},
	// Terrain decodes bitmaps through the format leaf, reads the tile-group
	// mask constant from the map format, its one owner, and reads the cast
	// picture mapping from the data tier; menus bind loader sets.
	"pkg/render/terrain":    {"pkg/formats/bmp", "pkg/formats/alm", "pkg/data", "pkg/intmath"},
	"pkg/render/refraction": {},
	"pkg/render/backdrop":   {},
	"pkg/render/camera":     {},
	"pkg/render/frame":      {},
	// The menu reads its hit mask through the one mask hit test.
	"pkg/render/menu": {"pkg/screenart", "pkg/render/latch", "pkg/maskhit"},
	// The mask hit test is a leaf shared by the town composer and the menu.
	"pkg/maskhit": {},
	// latch is the one press latch every push button uses; it imports nothing.
	"pkg/render/latch": {},
	// The text tier is a LEAF: it holds the font model, the placement rule and
	// the blit as plain data plus arithmetic, and a loader outside it fills the
	// data. So it gains the graph a node and no outgoing edge, and this empty
	// set is what makes that mechanical rather than a promise.
	"pkg/render/text":      {"pkg/locale"},
	"pkg/render/debugtext": {"pkg/render/text"},
	// The smoothed-text overlay leaf (DIV-1385) resamples and recomposites
	// the glyphs pkg/render/text's own capture window records, so it names
	// that one tier for *text.Glyph and text.DrawCall and gains no other
	// outgoing edge: it knows nothing about a font file, a UI widget or a
	// window, only the pixels a Draw call already placed.
	"pkg/render/textsmooth": {"pkg/render/text"},
	// The one text fit: a pure function over a caller's measure.
	"pkg/render/textfit": {},
	// The final-frame scaler leaf holds the Catmull-Rom kernel, its Kage
	// source and a reference resampler as plain data plus arithmetic.
	"pkg/render/catmullrom": {},
	// The audio tier holds resampling, positional gain and mixing as plain
	// data plus arithmetic — nothing here knows a slot, an archive or a
	// listener exists. Its one edge is the WAV format leaf, which owns the
	// chunk walk, so no other tier's type crosses in.
	"pkg/audio": {"pkg/formats/wav", "pkg/intmath"},
	// The town composer builds a town view from a description. It holds no
	// game fact and imports only the standard library; a game supplies its
	// descriptions, art and hooks. Its art is read by the one screen art
	// loader.
	// It tests hotspots through the one mask hit test.
	"pkg/town": {"pkg/screenart", "pkg/random", "pkg/strictjson", "pkg/maskhit"},
	// The strict description decoder is the one decode every embedded
	// description goes through; the trailing-data rule is its caller's data.
	// It imports only the standard library, so town, ui and game can all use
	// it where none may import another.
	"pkg/strictjson": {},
	// The screen art loader reads a screen's art manifest through a source
	// a game supplies. It holds no game fact and imports only the standard
	// library.
	"pkg/screenart": {},
	// Video is a presentation/transport leaf; it cannot import game or sim.
	// It reads a movie's sidecar registry through the reg format leaf.
	"pkg/video": {"pkg/video/smacker", "pkg/hostfile", "pkg/formats/reg"},
	// The Smacker decoder is a third-party-derived codec leaf: pure
	// bitstream/Huffman/DPCM decode, no knowledge of a player, a stream
	// protocol or a game. It cannot import pkg/video, which is the eventual
	// caller (an import the other way would be the cycle), so like pkg/audio
	// and pkg/render/text it gains the graph a node and no outgoing edge.
	"pkg/video/smacker": {},
	// The UI tier may use the whole render tier: pkg/render and everything under
	// it (terrain, camera). The trailing slash is the prefix form. It also
	// gains the audio leaf (0126 plan T2): sound.go's SetAudio takes an
	// audio.Player and deliverydev.go builds the one concrete audio.Player this
	// tree ships, and pkg/audio's own empty allow-set (above) is what keeps
	// this a one-directional grant rather than the audio leaf learning what
	// a viewer, a camera or an entity is.
	"pkg/ui": {"pkg/modui", "pkg/render", "pkg/render/", "pkg/audio", "pkg/video", "pkg/random", "pkg/words", "pkg/locale",
		"pkg/ui/cursorclip",
		"pkg/ui/systemclick", "pkg/ui/soundoutput", "pkg/ui/sounddevice", "pkg/ui/heldkey", "pkg/ui/widgetkit", "pkg/pathdialog", "pkg/editormcp", "pkg/intmath", "pkg/namefold", "pkg/herokind",
		"pkg/scriptprofile", "pkg/savename", "pkg/strictjson", "pkg/crashreport"},
	"pkg/savename":   {"pkg/namefold"},
	"pkg/pathdialog": {},
	// The crash report is a stdlib-only leaf: a program writes what is open
	// into it and knows no screen or game.
	"pkg/crashreport": {},
	// The system's double-click setting is a platform leaf: it reads the
	// operating system and knows no screen.
	"pkg/ui/systemclick": {},
	"pkg/ui/cursorclip":  {},
	// soundoutput asks the system for an output device; it knows no screen.
	"pkg/ui/soundoutput": {},
	// sounddevice opens the one sound device of a process, for the game's
	// output and the starter's click.
	"pkg/ui/sounddevice": {"pkg/audio"},
	// widgetkit is the widgets the game and the launcher share; it knows no screen.
	"pkg/ui/widgetkit": {},
	// installinfo is the cheap look at a directory as an install.
	// The starter's front page: cuts of an install's pictures, and letters and light
	// of its own. It reads picture formats and no game.
	"pkg/starterart":  {"pkg/formats/bmp", "pkg/random"},
	"pkg/systemlang":  {},
	"pkg/installinfo": {"pkg/base", "pkg/installpath", "pkg/locale", "pkg/vfs"},
	"pkg/campaignset": {"pkg/formats/reg", "pkg/installpath", "pkg/namefold", "pkg/vfs"},
	// heldkey reads held keyboard keys for the game and the launcher.
	"pkg/ui/heldkey":     {},
	"cmd/cutscenehelper": {"pkg/video"},
	"cmd/audioprobe":     {"pkg/video"},
	"pkg/game":           {"pkg/"},
	"cmd/againrom":       {"pkg/", "internal/appicon", "internal/buildinfo"},
	"cmd/restool":        {"pkg/formats/res", "pkg/vfs"},
	"cmd/wavcheck":       {"pkg/formats/res", "pkg/formats/wav", "pkg/game"},
	"cmd/regtool":        {"pkg/formats/reg", "pkg/formats/res", "pkg/namefold", "internal/toolbytes"},
	// classdump's -databin verb reaches the definition table through the vfs
	// tier and resolves a map's placements through the map-loading tier, so its
	// row grows by those two and by the table's own parser.
	// classdump's -campaign verb opens an install root through pkg/game, so
	// that row joins the set.
	"cmd/classdump": {"internal/toolwalk", "pkg/data", "pkg/formats/reg", "pkg/formats/res", "pkg/formats/alm",
		"pkg/formats/databin", "pkg/game", "pkg/vfs", "pkg/mapload", "pkg/namefold", "internal/toolbytes"},
	// almtool's pass verb censuses the passability plane a map describes, and
	// it counts through the derivation's own classifier rather than a copy of
	// it, so the tool reaches the tier that owns that classifier.
	// Its content and loot verbs name records through the map editor's reader
	// in pkg/game, which answers a pkg/ui document.
	"pkg/maptool": {"pkg/formats/alm", "pkg/mapload", "pkg/game", "pkg/ui", "internal/toolbytes"},
	// almtool itself only starts the game program, which carries pkg/maptool.
	"cmd/almtool": {"pkg/launch", "internal/buildinfo"},
	"cmd/sprtool": {"pkg/data", "pkg/formats/sprpack", "pkg/formats/res", "pkg/formats/spr256", "pkg/formats/spr16", "internal/toolpic"},
	// png2spr256 packs PNG drawings into a .256 sheet through the one writer
	// in pkg/formats/spr256; it reads no archive and names no other tier.
	"cmd/png2spr256": {"pkg/formats/sprpack", "pkg/formats/spr256", "pkg/namefold"},
	// savtool reads and edits an original save and names the format leaf alone:
	// every verb it has is a question about one file.
	"cmd/savtool": {"pkg/formats/sav", "internal/toolbytes"},
	// missionrun starts a mission through the front-end's own loading path and
	// then drives it: pkg/game opens the install and starts the mission,
	// pkg/mapload answers which entity a script identifier or a party slot is
	// and what the map's passability plane says, and pkg/sim is what a command
	// and an outcome are named in. pkg/data JOINS THE ROW at 0132 T1: the
	// attack report reads a worn or carried code's seven-digit name and the
	// slot its class names through data.ItemCode's own accessors, and the
	// weapon name a loaded table resolves it to through the existing
	// code-to-weapon recovery, data.WeaponFromCode — the same one
	// cmd/wearcheck and cmd/paneldump already call, not a second reader of the
	// tables invented here.
	"cmd/missionrun": {"pkg/game", "pkg/mapload", "pkg/sim", "pkg/data", "pkg/intmath", "internal/toolwalk"},
	// scriptcoverage starts every campaign mission through pkg/game, retains
	// the authored node identities from formats/alm, reads the builder's joins
	// from pkg/mapload and observes the resulting world through pkg/sim. Those
	// four tiers are the evidence chain; the tool opens no lower archive leaf.
	"cmd/scriptcoverage": {"pkg/base", "pkg/formats/alm", "pkg/game", "pkg/locale", "pkg/mapload", "pkg/namefold", "pkg/sim", "internal/toolwalk"},
	// savecheck drives 0143's save/load loop against a real install in two
	// processes. It names the wiring tier for the front end and the store,
	// and pkg/sim for the world it reads a tick and a hash off — the same
	// two missionrun above it already names, and no format or vfs import:
	// the container filesystem reaches it as a return value.
	"cmd/savecheck": {"internal/toolwalk", "pkg/game", "pkg/sim", "pkg/savedclass"},
	// scenariofixture prepares explicit native UI-regression input through
	// the frontend and changes only a detached world's controlled endpoint.
	"cmd/scenariofixture": {"pkg/game", "pkg/namefold", "pkg/sim"},
	// modmission copies an installed mission map and its texts into a mod
	// folder; the front end knows the install's addresses, modrt its language.
	"cmd/modmission": {"pkg/game", "pkg/modrt"},
	// presenceprobe censuses the five map-presence instant opcodes (0164)
	// against a real install: how many nodes each shipped mission's own script
	// compiles, and how many of their unit and group references resolve
	// against the world the loader builds. It names the wiring tier for the
	// mission, pkg/mapload for the difficulty and pkg/sim for the opcodes and
	// the compiled record — the same tiers missionrun above it already names.
	"cmd/presenceprobe": {"pkg/game", "pkg/mapload", "pkg/sim", "internal/toolwalk"},
	// texttool measures and renders a font. It names only the loader's tier and
	// the drawing tier: the container filesystem reaches it as a return value,
	// so the tool never has to name the format or vfs tiers to open an install.
	"cmd/texttool": {"pkg/game", "pkg/render/text", "internal/toolpic"},
	// dlgtool censuses the event-text corpus against an install. It names the
	// loader's tier alone, for texttool's own reason: the container filesystem
	// reaches it as a return value, so listing and reading an archive entry
	// costs it no import of the vfs or format tiers.
	"cmd/dlgtool":     {"pkg/game", "pkg/namefold"},
	"cmd/terraintool": {"pkg/render/terrain", "pkg/formats/res", "pkg/formats/alm", "pkg/game", "pkg/base", "internal/toolpic", "internal/toolwalk"},
	// The read-only editor receives authored content from the game loader and
	// drives only UI inspection and camera input, not simulation or file formats.
	"pkg/editorapp": {"pkg/game", "pkg/hostfile", "pkg/ui", "pkg/launch", "pkg/pathdialog", "internal/appicon", "internal/buildinfo"},
	// mapview's -blocked tint draws the plane a PLACED STRUCTURE reaches, so
	// the tool reaches the tier that derives one and the two tiers it takes a
	// definition table out of an archive with. pkg/data is not on the row: a
	// parsed collection satisfies that tier's interface implicitly, so the
	// table crosses as behaviour rather than as a named type.
	"cmd/mapview": {"internal/toolwalk", "pkg/ui", "pkg/render/terrain", "pkg/formats/res", "pkg/formats/alm", "pkg/game",
		"pkg/mapload", "pkg/formats/databin", "pkg/vfs"},
	// paneldump composes the unit panel against a lawful install and measures
	// the box, so it reaches the tier that draws one and the tier that starts a
	// mission, plus the two types those two hand across: the unit registry a
	// name is read out of and the font the box is measured with. pkg/sim is not
	// on the row — the entity fields it copies arrive through pkg/game's own
	// started world, so the simulation crosses as values rather than as a named
	// type. pkg/data JOINS THE ROW at 0128 T4: filling the panel's own worn row
	// turns a worn code into a row name through data.ItemCode's D() accessor
	// and the collections defs.Table already carries, which is a lookup this
	// tool can do and the running window cannot.
	"cmd/paneldump": {"pkg/ui", "pkg/game", "pkg/mapload", "pkg/render/terrain", "pkg/render/text", "pkg/data", "internal/toolpic", "internal/toolwalk"},
	// shopdump is 0157 round 3's own instrument, and it reaches the same two
	// tiers cmd/paneldump does for the same reason: pkg/game opens the install
	// and runs the campaign session that opens a town, and pkg/ui composes the
	// screen whose pixels are the evidence. It names no simulation type.
	"cmd/shopdump": {"internal/toolwalk", "pkg/ui", "pkg/game", "pkg/random", "pkg/secondshop", "internal/toolpic"},
	// a read-only installed-data witness over the headless app seams.
	"cmd/innsleep": {"pkg/ui", "pkg/game", "pkg/vfs"},
	// editormockup writes an editor window's description as a page or a
	// picture; pkg/game opens the install read-only for the editor's fonts.
	"cmd/editormockup": {"pkg/ui", "pkg/game", "pkg/locale"},
	// screenshot composes named screens through the single seam pkg/ui/app.go's
	// Draw itself now also goes through (composeScreen, HeadlessFrame,
	// ComposeTownScreen), reaching them the same two ways cmd/shopdump and
	// cmd/plaquescreens already do: pkg/game opens the install, drives a live
	// ui.App for the menu/chargen/mission screens, and finishes a campaign
	// mission with no App at all for the town screens. It names no simulation
	// type. pkg/data is named for ONE predicate: which carried item code opens
	// the campaign documents panel (data.RaisesDocuments). The drive has to
	// find that item in the pack bar to reach the screen through the production
	// double-click rather than through a seam of its own.
	"cmd/screenshot":   {"internal/toolwalk", "pkg/ui", "pkg/game", "pkg/data", "internal/toolpic"},
	"cmd/screencensus": {"pkg/ui", "internal/gatedtests"},
	// tooltipshot is TEXT-HOVERTEXT-052's own instrument: it opens an install
	// through pkg/game and paints the map-list and monster-spell hints through
	// pkg/ui's own hint wrappers and paint seam, the same two tiers
	// cmd/screenshot already names. pkg/mapload is named for one value alone,
	// mapload.DifficultyNormal, the difficulty game.StartMission's own
	// production signature requires; it decodes nothing here itself.
	// pkg/render/text is named for *text.Font, the type game.FrontEnd.Font
	// already returns and ui.ComposeTooltipHint already takes.
	"cmd/tooltipshot": {"pkg/ui", "pkg/game", "pkg/mapload", "pkg/render/text", "internal/toolpic"},
	// worldmapcheck opens an install and drives the production town/world-map
	// adapter without a window. All archive, campaign and UI values cross
	// through pkg/game, so the command names that tier alone.
	"cmd/worldmapcheck": {"pkg/game"},
	// campaigncensus prints the second game's campaign support census. Every
	// install read, map decode and world run crosses through pkg/game.
	"cmd/campaigncensus": {"pkg/game"},
	// rewardmarkwitness counts the second game's type-6 rows with the reward
	// bit and the units a started mission places with the mark. It reads the
	// map file through pkg/formats/alm and the loaded world through pkg/game.
	"cmd/rewardmarkwitness": {"pkg/game", "pkg/formats/alm", "pkg/mapload", "internal/toolwalk"},
	// mapunitcensus is 1029's own instrument. It opens an install through
	// pkg/game (OpenArchives, MissionMap) and decodes each campaign map with
	// pkg/formats/alm to read the one field the story added to the entity
	// record, alm.Unit.UnitID. It names the format tier directly because the
	// question it answers is about the MAP FILE rather than about a loaded
	// world: pkg/mapload would answer it only after the loader had already
	// carried the value, which is the thing under measurement.
	"cmd/mapunitcensus": {"pkg/game", "pkg/formats/alm"},
	// rotationcensus is 1047 round 2's own instrument. It opens each campaign
	// mission through game.FrontEnd.MissionOpenerWith -- the production
	// mission door -- and reads sim.Entity.RotationSpeed off the live world
	// game.FrontEnd.LiveWorld() returns. It names pkg/game alone: the live
	// world it reads is a *sim.World value returned by pkg/game's own API,
	// not a type this command imports pkg/sim to name.
	"cmd/rotationcensus": {"pkg/game"},
	// menuaccelcheck is 1014's own instrument (MENU-KEY-013): it opens an
	// install through pkg/game, drives the production in-game menu and its
	// HeadlessType dispatch through pkg/ui exactly a keyboard session would,
	// and names pkg/formats/res only for its labels verb's diagnostic
	// CP866-to-string decode (res.DecodeCP866) — no decode this tool performs
	// feeds a decision the game itself makes.
	"cmd/menuaccelcheck": {"pkg/game", "pkg/ui", "pkg/formats/res"},
	// schoolcheck is 1015's own instrument. It opens an install through
	// pkg/game (OpenArchives, LoadTownSchoolArt) and reads the town description
	// through pkg/game and the production hit test through pkg/ui, so the
	// correlation it measures off the shipped art is compared against the
	// code the game runs rather than against a copy of it. It names
	// pkg/formats/bmp to decode the sixteen rotation frames the front end
	// does not load, and pkg/render/terrain only for the EntrySource type
	// pkg/game already hands it. It names no simulation type.
	"cmd/schoolcheck": {"internal/toolwalk", "pkg/game", "pkg/ui", "pkg/formats/bmp", "pkg/render/terrain", "internal/toolpic"},
	// buttonframecheck is 1017's own instrument, on schoolcheck's own
	// pattern: it opens an install through pkg/game (OpenArchives) and asks
	// pkg/game for the room button rows and pkg/ui for ShopButtonRect, so the correlation it measures off the shipped art is
	// compared against the code the game runs. It names pkg/formats/bmp to
	// decode the area pictures and button bitmaps directly, and
	// pkg/render/terrain only for the EntrySource type pkg/game already
	// hands it. It names no simulation type.
	"cmd/buttonframecheck": {"internal/toolwalk", "pkg/game", "pkg/ui", "pkg/render/terrain", "internal/toolpic"},
	// townsquarecheck is 1016's own instrument, on schoolcheck's own pattern:
	// it opens an install through pkg/game (OpenArchives, LoadTownSquareArtFor,
	// NewFrontEnd) and asks pkg/ui for the production town square constants
	// and the production hit test, so the correlation it measures off the
	// shipped art is compared against the code the game runs. It names
	// pkg/formats/bmp to decode the base picture, the overlay and the three
	// labels, and pkg/render/terrain for the mask decoder and the
	// EntrySource type pkg/game already hands it. It names no simulation
	// type.
	"cmd/townsquarecheck": {"internal/toolwalk", "pkg/game", "pkg/ui", "pkg/render/terrain", "internal/toolpic"},
	// tippanelcheck is 1018 round 3's own instrument: it opens an install
	// through pkg/game (NewFrontEnd) and drives the production town square,
	// tavern, school, shop and chargen screens through pkg/ui's own exported
	// interfaces and hit tests (TipPanelFits, TownSquareControlAt,
	// TownSurfaceControlAt, ShopControlAt, PreCreateControlAt) to measure
	// each tip rect's own minimum fitting height and live-control coverage
	// against shipped art and text. It decodes nothing itself and names no
	// simulation type.
	"cmd/tippanelcheck":  {"pkg/game", "pkg/ui"},
	"cmd/divcensus":      {"internal/divledger"},
	"cmd/divreconstruct": {"internal/divledger"},
	// touchedtests type-checks the checkout through the architecture tests' loader.
	"cmd/touchedtests": {"internal/archtest", "internal/gatedtests"},
	"cmd/plaqueseams":  {"pkg/game", "pkg/formats/bmp", "pkg/vfs", "pkg/intmath", "pkg/namefold", "internal/toolpic"},
	// plaquescreens is the same hotfix's before/after evidence tool, on
	// schoolcheck's own pattern: it opens an install through pkg/game
	// (NewFrontEnd, FinishMission, TownScreen) and composes the four
	// reported screens through pkg/ui's own production entry points
	// (ComposeTownSurface, ComposeChargenFrame, ComposeShopScreen), so what
	// it renders is what the game itself draws. It names no simulation
	// type.
	"cmd/plaquescreens": {"internal/toolwalk", "pkg/game", "pkg/ui", "internal/toolpic"},
	"cmd/wearcheck":     {"pkg/data", "pkg/game", "pkg/mapload", "internal/toolwalk"},
	"cmd/animatecheck":  {"pkg/game", "pkg/mapload", "pkg/sim", "internal/toolwalk"},
	// spellcheck is 0161's own instrument: it opens an install through
	// game.OpenArchives and builds the projectile art bundle through
	// game.LoadProjectiles — both pkg/game — then reads a cast's two
	// picture ids and its flight length out of pkg/data and walks the frame the
	// selectors in pkg/render/terrain choose. The three tiers are exactly the
	// three the loaded bundle is made of, and it reaches pkg/render/terrain for
	// the selection functions and the sheet TYPE, never for the drawing.
	"cmd/spellcheck": {"pkg/data", "pkg/game", "pkg/render/terrain"},
	// spelleffectcheck is 1001's no-window integration instrument. It opens the
	// install and a real mission through pkg/game, walks the shipped spell rows
	// through pkg/data/pkg/mapload, compiles every campaign ALM to census script
	// cast producers, and asks pkg/sim for the controlled point/area/wall wiring
	// result. It imports no Client or VFS tier and writes no converted asset.
	"cmd/areaoverlaycheck": {"pkg/data", "pkg/game", "pkg/mapload", "pkg/render/terrain", "pkg/sim", "internal/toolwalk"},
	"cmd/spelleffectcheck": {"pkg/data", "pkg/formats/alm", "pkg/game", "pkg/mapload", "pkg/sim", "internal/toolwalk"},
	// weaponspellcheck is round-3's own weapon-spell instrument (docs/story/1001_1100/1001-
	// spell-effects/round3-weapon.md): it opens an install and a real mission
	// through pkg/game, resolves the world's own spell table through
	// pkg/mapload, and builds a SECOND, synthetic two-actor pkg/sim.World
	// directly — the lifted actor beside a dummy on open ground — so a
	// weapon-borne release is measured against the shipped row without the
	// mission's own terrain, script or AI group state in the way. It opens no
	// window and writes no converted asset.
	"cmd/weaponspellcheck": {"pkg/game", "pkg/mapload", "pkg/sim", "internal/toolwalk"},
	"cmd/appearcheck":      {"pkg/data", "pkg/game", "pkg/mapload", "pkg/render/terrain", "pkg/ui"},
	// effectmarkcheck is 1002's no-window integration instrument. It opens the
	// install and a real campaign mission through pkg/game, reads the shipped
	// projectile sheets and unit classes there, builds the effect-mark records
	// through pkg/render/terrain, and asks pkg/sim for the controlled cast
	// result the client's mark elements are opened from. It opens no window,
	// imports no pkg/ui, and writes no converted asset.
	"cmd/effectmarkcheck": {"pkg/game", "pkg/mapload", "pkg/render/terrain", "pkg/sim", "internal/toolwalk"},
	// knowledge/tools/claim is vendored, not authored here: it is the claim
	// reader the pinned knowledge submodule ships (pipeline/KNOWLEDGE-PUBLISH.md),
	// swept into this module's own tree because the submodule carries no go.mod
	// of its own (unlike a vendored dependency that does — see Load's
	// nested-module skip above) and is not this repository's code to design
	// architecture for. It is registered rather than exempted so an import this
	// project would object to still fails closed instead of never being
	// checked; its own source is stdlib-only, so the allow-set is empty.
	"knowledge/tools/claim": {},
	// The launcher edits an ini file and lists mod folders: pkg/ini and pkg/mod
	// are leaves, and pkg/game answers whether a folder is an install. It never
	// reaches the simulation. pkg/mod reads the names a base answers to in a
	// mod's applies-to list from pkg/base, writes a towns layer in the
	// town catalog's entry format from pkg/town, reads and writes a
	// packed mod's RES through pkg/formats/res, and reads the pages an
	// extended map carries through pkg/formats/alm. A dialogue reply's
	// condition and action bounds and a mod global's id are the script limits
	// of pkg/scriptprofile.
	"pkg/ini": {},
	"pkg/mod": {"pkg/formats/sprpack", "pkg/ini", "pkg/hostfile", "pkg/rules", "pkg/locale", "pkg/base", "pkg/town", "pkg/formats/res", "pkg/formats/alm", "pkg/namefold", "pkg/herokind", "pkg/scriptprofile", "pkg/itemvalue"},
	// The install languages: one record per language, read by every surface
	// that depends on the install's language. A stdlib-only leaf.
	"pkg/locale": {},
	// The engine's own words: one strings table per language in the mod text
	// layout, read through the mods' own lookup. pkg/ui and pkg/game read it.
	"pkg/words": {"pkg/mod", "pkg/locale"},
	// The base profile leaf names the known game installs and detects one from
	// a directory listing, the main archive's digest and an archive's index.
	// pkg/game and the commands read it.
	"pkg/base": {"pkg/formats/res", "pkg/installpath", "pkg/rowtable"},
	// The install name resolver maps a name under an install root onto the
	// file on disk whatever the case of its name. It imports nothing of this
	// tree; every reader of an install file builds its path through it.
	"pkg/installpath": {"pkg/namefold"},
	// The resource name folding policies: archive ASCII, mod tree and host
	// Unicode. A stdlib-only leaf every name comparison names its policy in.
	"pkg/namefold": {},
	// The host-file transaction writes every file a player or a modder keeps
	// and fences writes under an install; it reads install names only.
	"pkg/hostfile": {"pkg/installpath", "pkg/namefold"},
	// The mod runtime runs a mod's Starlark script and hands the simulation
	// nothing but a finished rules.Rules value. It is the only package that
	// may import the interpreter, and no package below pkg/sim may reach it.
	"pkg/modui":   {"pkg/rules"},
	"pkg/modrt":   {"pkg/modui", "pkg/mod", "pkg/rules", "pkg/locale"},
	"cmd/starter": {"pkg/base", "pkg/crashreport", "pkg/campaignset", "pkg/installinfo", "pkg/hostfile", "pkg/ini", "pkg/launch", "pkg/mod", "pkg/locale", "pkg/namefold", "pkg/pathdialog", "pkg/installpath", "pkg/vfs", "pkg/starterart", "pkg/systemlang", "pkg/render/catmullrom", "pkg/render/textfit", "pkg/ui/widgetkit", "pkg/ui/heldkey", "pkg/audio", "pkg/ui/sounddevice", "internal/appicon", "internal/buildinfo", "internal/toolpic"},
	// The one launch of a program by another (the starter's game and editor,
	// the editor's test play) reads and writes the starter's settings file, so
	// it takes the pkg/ini leaf and the one host file transaction. What a game
	// starts with is its answer too, so it reads the mods through pkg/mod.
	"pkg/launch": {"pkg/ini", "pkg/crashreport", "pkg/hostfile", "pkg/mod", "pkg/namefold"},
}

// Violation names one rejected edge.
type Violation struct {
	From   string // module-relative importer package, e.g. "pkg/sim"
	Import string // offending import (module-relative for intra-module, else full path)
	Reason string
}

func (v Violation) String() string {
	if v.Import == "" {
		return v.From + ": " + v.Reason
	}
	return v.From + " -> " + v.Import + ": " + v.Reason
}

type kind int

const (
	stdlib kind = iota
	intra
	external
)

func classify(imp string) kind {
	if imp == ModulePath || strings.HasPrefix(imp, ModulePath+"/") {
		return intra
	}
	first := imp
	if i := strings.IndexByte(imp, '/'); i >= 0 {
		first = imp[:i]
	}
	if strings.Contains(first, ".") {
		return external
	}
	return stdlib
}

func intraAllowed(allowed []string, rel string) bool {
	for _, a := range allowed {
		if strings.HasSuffix(a, "/") {
			if strings.HasPrefix(rel, a) {
				return true
			}
			continue
		}
		if a == rel {
			return true
		}
	}
	return false
}

// noExternalFormats names the formats-tier packages held to the standard library
// alone, denied the tier-wide golang.org/x/text grant below. A format that
// converts no text takes no text-encoding dependency, and the check holds it to
// that rather than leaving it a documented intention (0011 spec AC-11).
//
// The deny is deliberately per-package: pkg/formats/spr256 is documented
// stdlib-only for the same reason and stays unenforced here, because widening
// this map is a change to another story's package.
var noExternalFormats = map[string]bool{
	"pkg/formats/reg":        true,
	"pkg/formats/spr16":      true,
	"pkg/formats/databin":    true,
	"pkg/formats/bytecursor": true,
	// A colour table carries no strings at all — 256 entries of three read
	// bytes and a reserved one — so this format converts no text and takes no
	// text-encoding dependency.
	"pkg/formats/pal": true,
	"pkg/formats/wav": true,
	// The item-name leaf carries text but converts none of it (0151 T12): a
	// line is stored as the shipped bytes, and the code-page pass is
	// pkg/render/text's own, applied per drawn byte rather than once at
	// parse time. So this format takes no text-encoding dependency either.
	"pkg/formats/itemname": true,
	"pkg/formats/itempkt":  true,
}

func externalAllowed(pkg, imp string) bool {
	if pkg == "pkg/ui/cursorclip" {
		return imp == "github.com/ebitengine/purego" || imp == "github.com/ebitengine/purego/objc" || imp == "golang.org/x/sys/windows"
	}
	if pkg == "pkg/ui/soundoutput" {
		return imp == "github.com/ebitengine/purego"
	}
	// The clipboard of a Linux desktop is read from the system's X11 library
	// without cgo.
	if pkg == "pkg/ui/widgetkit" && imp == "github.com/ebitengine/purego" {
		return true
	}
	// The work area of a Windows desktop and the frame of a window are read
	// from user32.
	if pkg == "pkg/ui/widgetkit" && imp == "golang.org/x/sys/windows" {
		return true
	}
	if pkg == "pkg/pathdialog" {
		return imp == "golang.org/x/sys/windows"
	}
	// The system names its language through its own library, without cgo.
	if pkg == "pkg/systemlang" {
		return imp == "github.com/ebitengine/purego" || imp == "github.com/ebitengine/purego/objc" || imp == "golang.org/x/sys/windows"
	}
	// External dependencies are confined to their named tier.
	//
	// golang.org/x/text (CP866 decoding) belongs to the formats tier, minus the
	// packages denied it above.
	if strings.HasPrefix(pkg, "pkg/formats/") {
		if noExternalFormats[pkg] {
			return false
		}
		return imp == "golang.org/x/text" || strings.HasPrefix(imp, "golang.org/x/text/")
	}

	if pkg == "pkg/modrt" {
		return imp == starlarkModule || strings.HasPrefix(imp, starlarkModule+"/")
	}

	// The macOS double-click reading calls the Objective-C runtime without
	// cgo.
	if pkg == "pkg/ui/systemclick" && imp == "github.com/ebitengine/purego/objc" {
		return true
	}

	if pkg == "pkg/render/debugtext" {
		return imp == "github.com/hajimehoshi/bitmapfont/v4" ||
			imp == "golang.org/x/image/font" || imp == "golang.org/x/image/math/fixed"
	}

	// Ebitengine (windowing/rendering) belongs to the UI tier and the cmd tier
	// that launches it. Keeping it out of everything else is what stops the
	// engine leaking into the formats, sim, and render tiers, which must stay
	// headless and unit-testable without a window.

	// The sound device is opened beside Ebitengine and not through it: its own
	// audio package ends the game's loop when the device is lost.
	if pkg == "pkg/ui/sounddevice" && imp == "github.com/ebitengine/oto/v3" {
		return true
	}

	if pkg == "pkg/ui" || strings.HasPrefix(pkg, "pkg/ui/") || strings.HasPrefix(pkg, "cmd/") {
		return imp == ebitenModule || strings.HasPrefix(imp, ebitenModule+"/")
	}
	return false
}

// Check validates a set of production imports against the allow-map. pkgImports
// maps each module-relative package path to the import paths written in its
// source. Results are sorted for deterministic output.
func Check(pkgImports map[string][]string) []Violation {
	var vs []Violation
	for pkg, imports := range pkgImports {
		allowed, registered := allow[pkg]
		if !registered {
			vs = append(vs, Violation{From: pkg, Reason: "package not registered in the architecture allow-map (fail-closed)"})
			continue
		}
		for _, imp := range imports {
			switch classify(imp) {
			case stdlib:
				// always permitted
			case external:
				if !externalAllowed(pkg, imp) {
					vs = append(vs, Violation{From: pkg, Import: imp, Reason: "external import not permitted for this tier"})
				}
			case intra:
				rel := strings.TrimPrefix(imp, ModulePath+"/")
				if rel == pkg {
					continue
				}
				if !intraAllowed(allowed, rel) {
					vs = append(vs, Violation{From: pkg, Import: rel, Reason: "import violates the dependency DAG"})
				}
			}
		}
	}
	sort.Slice(vs, func(i, j int) bool {
		if vs[i].From != vs[j].From {
			return vs[i].From < vs[j].From
		}
		return vs[i].Import < vs[j].Import
	})
	return vs
}

// CheckSimTests asserts that pkg/sim's test files import only the standard
// library and pkg/intmath, keeping the determinism package pure in its tests.
func CheckSimTests(imports []string) []Violation {
	var vs []Violation
	for _, imp := range imports {
		if imp != ModulePath+"/pkg/intmath" && classify(imp) != stdlib {
			vs = append(vs, Violation{From: "pkg/sim (test)", Import: imp, Reason: "sim tests must import only the standard library"})
		}
	}
	sort.Slice(vs, func(i, j int) bool { return vs[i].Import < vs[j].Import })
	return vs
}

// Load walks the module tree rooted at moduleRoot and returns the production
// (non-test) imports of every policed package (every package except those under
// internal/), plus the imports of pkg/sim's test files.
func Load(moduleRoot string) (prod map[string][]string, simTestImports []string, err error) {
	prod = make(map[string][]string)
	// A subdirectory with its own go.mod is a nested module (for example a
	// vendored dependency that ships one); its packages belong to a different
	// module and are not policed by this module's DAG.
	nested := map[string]bool{}
	var inNested func(dir string) bool
	inNested = func(dir string) bool {
		if dir == "." {
			return false
		}
		held, ok := nested[dir]
		if !ok {
			_, statErr := os.Stat(filepath.Join(moduleRoot, filepath.FromSlash(dir), "go.mod"))
			held = statErr == nil || inNested(path.Dir(dir))
			nested[dir] = held
		}
		return held
	}
	list, err := sourceList(moduleRoot, func(rel string) bool {
		return goFile(rel) && !inNested(path.Dir(rel))
	}, ".")
	if err != nil {
		return prod, nil, err
	}
	for _, f := range list {
		pkg := path.Dir(f.Rel)
		if pkg == "." || strings.HasPrefix(pkg, "internal/") {
			continue // module root holds no package; internal/ helpers are unpoliced
		}
		imports, ierr := fileImports(f)
		if ierr != nil {
			return prod, simTestImports, ierr
		}
		isTest := testGo(f.Rel)
		if pkg == "pkg/sim" && isTest {
			simTestImports = append(simTestImports, imports...)
			continue
		}
		if isTest {
			continue // other tiers' test imports are intentionally not policed
		}
		prod[pkg] = append(prod[pkg], imports...)
	}
	return prod, simTestImports, nil
}

func fileImports(file sourceFile) ([]string, error) {
	f, err := parseSource(file.Rel, file.Src)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, spec := range f.Imports {
		p, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// FindModuleRoot walks up from start until it finds the directory containing the
// go.mod for module ModulePath.
func FindModuleRoot(start string) (string, error) {
	dir := start
	for {
		data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err == nil && strings.Contains(string(data), "module "+ModulePath) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", os.ErrNotExist
		}
		dir = parent
	}
}
