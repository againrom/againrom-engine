package ui

import (
	"againrom/pkg/crashreport"
	"againrom/pkg/ui/widgetkit"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"runtime/debug"
	"strings"
	"time"

	"againrom/pkg/render/camera"
	"againrom/pkg/render/frame"
	"againrom/pkg/render/terrain"
	"againrom/pkg/render/text"
	"againrom/pkg/render/textfit"

	"github.com/hajimehoshi/ebiten/v2"
)

type InspectionRecord struct {
	Key            uint64 // host-owned session identity, restored with document history
	Kind           RecordKind
	Section, Index int // original section and file-order index (cell index for type 3)
	Label          string
	Also           string // a second name a search finds the record by
	Cell, Size     image.Point
	Spatial        bool
	Marker         string
	LinkedCells    []image.Point
	FixedCell      bool
	UnitBook       bool // a type-9 record that gives a unit a spell: the unit's own, never a map label
	SetSize        int
	Details        []string
	Warning        string
	Preview        *terrain.StaticFrame
	Lines          []InspectionLine
	References     []InspectionReference
	Player, Group  int // a unit's or structure's owner slot and a unit's group number; 0 is none
	// ScriptID is the number a script parameter names a unit or structure
	// by; 0 for any other record.
	ScriptID int
	// SpellLink is the number a cell spell record names a unit or structure
	// by: a unit's id, a structure's binding id; 0 for any other record.
	SpellLink int64
	// Hover is the status strip's line while the pointer is on the record's
	// cell, in the font's encoding; empty shows nothing.
	Hover string
	// Definition names the definition a unit's placement sets, in the font's
	// encoding; empty for a unit whose class alone selects it, and for any
	// other record.
	Definition string
	// Name is a placed unit's one name in the editor, in the font's bytes:
	// who it is, its number and its cell. The tree, the unit's window and
	// the unit choices show it; empty for any other record.
	Name string
	// HostID is the ScriptID of the unit or structure a record with no cell
	// of its own belongs to: a unit's sack, a shop's stock, an inn's offer.
	HostID int

	// Footprint is the cells the record takes in the world the game builds
	// from the map; empty: the cells of Cell and Size.
	Footprint image.Rectangle
}

type InspectionDocument struct {
	// Palettes lists the unit, structure and sack palettes of a map with no
	// Edits; placing from them is refused.
	Palettes      InspectionNewRecords
	Viewer        *Viewer
	Source, Name  string
	Width, Height int
	Records       []InspectionRecord
	HeroRoles     map[int64]string
	AddedRecord   RecordRef
	SourceBytes   []byte // exact current model bytes, not a re-encoded map
	ScriptNotice  string
	// OpenNote is, on the document an open answers, what the host could
	// not read beside the map, in the editor's words (UTF-8); empty: all.
	OpenNote string
	// AgainromOnly marks a map whose script holds an Againrom operation: the
	// original cannot play its Againrom nodes (DIV-4009).
	AgainromOnly bool
	Drops        []image.Point          // the cells the map's script drops the party on
	Script       *InspectionScriptModel // the script the trigger editor reads; nil: none
	Edits        InspectionEdits        // optional; host owns persistence and safety
	// Passability is, per cell and row-major, the arms that close the cell
	// to a ground mover in the world the game builds from this map: zero for
	// an open cell. nil: the host derives none and the view draws nothing.
	Passability []PassArm
	// PassArms names the bits of Passability, in the order the status line
	// lists them; the host reads them from its one arm table.
	PassArms []PassArmRow
	// PassNote is the word the status line gives when the passability view is
	// switched on: what its fill claims and does not; "".
	PassNote string
	// PassClosed is the hover's word for a cell with arms, one %s for them;
	// "" is the closed-cell word.
	PassClosed string
	// PassValues is, per cell and row-major, the value the format's terrain
	// build stores for the cell, which PassValueRows name with the move kinds
	// each closes; nil: the view reads Passability alone.
	PassValues    []uint8
	PassValueRows []PassValueRow
	// PassBrush are the passability brush's rows; nil: block and unblock.
	PassBrush []PassBrushRow
	// RawHeights shows a stored height as it is, not from the first game's zero.
	RawHeights bool
	// GroupsByOwner says a group is the pair of its owner and its number: one
	// number of two owners is two groups, so the group list, the new group
	// number and each group warning are the owner's alone.
	GroupsByOwner bool
	// Refused is, in a placement's preview, each record the placement
	// refuses, with its footprint where it would have stood.
	Refused []SelectionRefusal
	// Playable is the cells inside the map's border ring; empty when the
	// ring covers the map or the host names none.
	Playable image.Rectangle
}

type InspectionEdits interface {
	Dirty() bool
	CanUndo() bool
	CanRedo() bool
	// Move, Clone, Delete, Fields and SetField address a record by its
	// InspectionRecord Kind and Index. Players support Delete and Fields.
	Move(kind RecordKind, index int, cell image.Point) (*InspectionDocument, error)
	Clone(kind RecordKind, index int, cell image.Point) (*InspectionDocument, error)
	Delete(kind RecordKind, index int) (*InspectionDocument, error)
	Fields(kind RecordKind, index int) []InspectionField
	SetField(kind RecordKind, index int, key string, value int64) (*InspectionDocument, error)
	Undo() (*InspectionDocument, error)
	Redo() (*InspectionDocument, error)
	SaveAs(path string) (string, error)
}

// InspectionSaveFolder is implemented by edits whose host knows where the
// Save As window starts; an empty answer leaves the window's own start.
type InspectionSaveFolder interface {
	SaveFolder() string
}

// InspectionInPlace is implemented by edits that can save over the map's own
// host file. OwnFile says whether there is one; SaveInPlace writes it.
type InspectionInPlace interface {
	OwnFile() (string, bool)
	SaveInPlace() (string, error)
}

// InspectionScript is implemented by edits whose host edits the map's script:
// the drop cell and the targets of its win, lose and protect arms. Goals lists
// the arms; SetGoalTarget points goal at the Unit or Structure record picked
// on the map.
type InspectionScript interface {
	Goals() []InspectionGoal
	SetGoalTarget(goal int, kind RecordKind, index int) (*InspectionDocument, error)
	SetDropCell(cell image.Point) (*InspectionDocument, error)
}

// InspectionGoal is one row of the script panel. Pick is the record kind a
// click on the map must name. Kind and Index address the script record the
// row edits, Index -1 for the row that adds one. Cell is where the current
// target stands, when HasCell.
type InspectionGoal struct {
	Arm, Text string
	Pick      RecordKind
	Kind      RecordKind
	Index     int
	Cell      image.Point
	HasCell   bool
	OpenKind  RecordKind
	OpenIndex int
}

// InspectionTable is the data of a table a page hosts in the popup's list
// box: the head and the share (percent of the row) of each column, the rows
// and the chosen row, counted from 1, 0 for none: it is marked and scrolls
// into view when it changes.
type InspectionTable struct {
	Heads  []string
	Shares []int
	Rows   []InspectionTableRow
	Chosen int
}

// InspectionTableRow is a table row's text per column and the key of the
// action a press on the row runs.
type InspectionTableRow struct {
	Cells []string
	Key   string
}

// InspectionSlot is one picture card of a field's Slots: the picture, or
// none, the caption under it, the Action line a filled card shows under the
// caption, the text of an empty card, and the key of the field a press
// on it runs.
type InspectionSlot struct {
	Picture                     *image.RGBA
	Caption, Action, Empty, Key string
}

// InspectionField is one control or derived read-only block of a record.
type InspectionField struct {
	ByteBounds *[2]int   `json:"-"`
	Bounds     *[2]int64 `json:"-"`
	WindowOnly bool      `json:"-"`
	// Note marks a read-only text field as a note of that kind: the window
	// shows it in its page's notes block, not as a row.
	Note            NoteKind
	Column          int
	Action          bool
	Icons           map[int64]*image.RGBA
	Section, Parent string
	ReadOnly        bool
	Lines           []InspectionLine
	Key, Label      string
	Meaning         string
	Value           int64
	Text            bool
	TextValue       string
	Choices         []InspectionChoice
	Groups          []InspectionChoiceGroup                        `json:"-"`
	Pictures        func([]InspectionChoice) map[int64]*image.RGBA `json:"-"`
	ChoicePad       []image.Point                                  `json:"-"`
	// ChoiceLines holds each choice's label as the lines a list shows.
	ChoiceLines [][]string `json:"-"`
	// ValueWidth is the characters the field's widest value takes in decimal,
	// sign included, from the editor's bound for it; a card input holds that.
	ValueWidth int `json:"-"`
	// Group is the heading and GroupOrder its place on the page.
	Group      string
	GroupOrder int `json:"-"`
	// List gives each choice a row.
	List bool `json:"-"`
	// Detail, on a field of a list page's thing, is the view of the thing
	// the field shows in: "" for the thing's own view, else the name a
	// button of the key ModDetailKey+name opens, whose fields replace it.
	// Inline, on an action, stands it as a button row among the fields
	// instead of a button in the thing's head.
	Detail string
	Inline bool
	// Table, on a read-only field, stands in the page's column as the
	// popup's list box with the table's columns.
	Table *InspectionTable
	// IconTip shows a choice's picture at full size in the editor's tip
	// over its row of the open list, and none in the row: a speaker's face,
	// which a row's height cannot show.
	IconTip bool
	// IconNotes are the hover lines of the pictures of the choices they
	// name, by value: a dialogue card shows one over that speaker's portrait.
	IconNotes map[int64]string
	// SpeakerNotes are the remarks of the speaker values they name, by value:
	// a dialogue card shows one under a line whose speaker names no person of
	// the map.
	SpeakerNotes map[int64]string
	// Inherit marks a value the record may leave to its template: Absent is
	// the value the record stores for that, which an empty field writes, and
	// Inherited is the value the game uses meanwhile. An Absent of 0 means
	// the record cannot store 0 itself.
	Inherit   bool
	Absent    int64
	Inherited string
	// Shut lists choice values the list shows but refuses, each label
	// carrying its reason.
	Shut []int64
	// Toward marks a player's relation field: the relation toward player
	// Toward, counted from 1; zero for every other field.
	Toward int
	// ListAll uses the whole window to fit the list when neither side of the field can hold it.
	ListAll bool
	// Wrap, on a text field, shows it as a box that wraps the text and grows
	// until the text shows whole.
	Wrap bool
	// TextLines, on a text field, shows it as a box that many lines high,
	// scrolling the text it does not hold.
	TextLines int `json:",omitempty"`
	// Link, on a read-only field, is the record its row opens in the one
	// window, with Back to this one: a unit's sack. The zero RecordRef
	// opens none.
	Link RecordRef
	// Picture, on a read-only field, is drawn under its lines: the face a
	// dialogue shows for a unit's speaker.
	Picture *image.RGBA
	// Slots, on a read-only field of W, stand side by side as one row of
	// picture cards, each with its caption; a slot with no picture is a
	// framed box with its Empty text. A press on a slot asks the host file
	// of the field its Key names, which the page then shows no row
	// for, as it shows none for the fields Covers names.
	Slots  []InspectionSlot `json:"-"`
	Covers []string         `json:"-"`
	// Pick, on a text field of W, is the extensions of the host file a press
	// or Enter asks for; the field takes the chosen path as its value.
	Pick []string `json:",omitempty"`
	// Grid, on a choice field of W, shows the choices as one grid of
	// picture cells (Icons), each named under its picture; a press picks
	// the choice. Variations are each choice's hover pictures.
	Grid bool `json:",omitempty"`
	// GridInColumn stands the grid in the first column of a popup of several,
	// directly under that column's last row, at the column's width.
	GridInColumn bool `json:",omitempty"`
	// Strip, on a choice field with Icons, shows the choices as one strip of
	// picture cells across the page under the label, scrolled by arrows.
	Strip      bool                    `json:",omitempty"`
	Variations map[int64][]*image.RGBA `json:"-"`
	// Small, on a Grid field, draws each cell at its picture's own size
	// with no name under it: the tip names it, and a cell without a
	// picture shows its Marks text. Ticked are the choices it ticks.
	Small  bool             `json:",omitempty"`
	Marks  map[int64]string `json:"-"`
	Ticked []int64          `json:",omitempty"`
	// Captions, on a Grid field of W, name each cell under its picture, by
	// the choice's value; the grid's Groups head its cells.
	Captions map[int64]string `json:"-"`
	// ColHeads and RowHeads, on a Grid field of W, lay its choices as a
	// matrix, row by row, ColHeads naming its columns and RowHeads its rows;
	// a cell without a picture shows its Marks text.
	ColHeads []string `json:",omitempty"`
	RowHeads []string `json:",omitempty"`
	// Book, on a field of W, is the spell book its page shows under the
	// grid, drawn by the game's book painter.
	Book *InspectionBook `json:"-"`
	// WorldMap, on a field of W, is the world map its page shows, with the
	// marks a press chooses and a drag moves.
	WorldMap *InspectionWorldMap `json:"-"`
	// Off, on an Action field of W, makes its button inert; the text is the
	// reason its tip gives.
	Off string `json:",omitempty"`
	// Of, on an Action field of W, is the key of the field whose row
	// carries it as a button; "" for a button of a row of its own.
	Of string `json:",omitempty"`
	// Dialogue, on an Action field of W, is the dialogue file its press
	// opens in the dialogue window.
	Dialogue DialogueRef `json:",omitzero"`
	// CellPair, on the X field of a map cell, is the key of its Y field:
	// the row carries an On map button whose click sets both. CellOwn marks
	// the pair as the record's own cell, which then has no cell row of its
	// own.
	CellPair string `json:",omitempty"`
	CellOwn  bool   `json:",omitempty"`
	// Pair, on a text field of W, names the key of a companion text field
	// shown side by side on the same row; Tag labels each input (such as EN
	// and RU).
	Pair string `json:",omitempty"`
	Tag  string `json:",omitempty"`
	// Langs, on a text field of W in one language, is its text in every
	// language by code; the field's key ends ".<code>" of its own. The page
	// shows one; the MCP page read gives each.
	Langs map[string]string `json:",omitempty"`
	// ChoiceRows, on a choice field of a page of rows of W, is the key of
	// the row a choice names, by the choice's value.
	ChoiceRows map[int64]string `json:",omitempty"`
	// Path, on a read-only text field of W, is a folder path shown after the
	// field's Label on one line, its start cut and marked when it does not
	// fit. EchoToken in it is replaced by the text typed now in the field
	// whose key is Echo, so the line follows the typing.
	Path string `json:",omitempty"`
	Echo string `json:",omitempty"`
}

// EchoToken is the part of a Path that the typed text of the field named by
// Echo stands in for.
const EchoToken = "<id>"

// pathLine is the one line of a field with a Path: its label, then the path
// with the typed text put in and its start cut to the width.
func (e *MapEditor) pathLine(f InspectionField, width int) string {
	path := f.Path
	if f.Echo != "" {
		for i, g := range e.obj.fields {
			if g.Key != f.Echo || i >= len(e.obj.buf) {
				continue
			}
			if typed := strings.TrimSpace(e.obj.buf[i]); typed != "" {
				path = strings.Replace(path, EchoToken, typed, 1)
			}
		}
	}
	head := ""
	if f.Label != "" {
		head = f.Label + ": "
	}
	body := e.bodyFont()
	if body == nil {
		return head + path
	}
	fit := textfit.Spec{Measure: body.Advance, Unit: textfit.Rune, Side: textfit.Start}
	return head + fit.Fit(path, width-body.Advance(head))
}

// InspectionChoice is one value a field can take; Label is in the font's
// bytes. Also is a second name a search or a program finds the choice by, the
// one the game's files give it.
type InspectionChoice struct {
	Value int64
	Label string
	Also  string `json:",omitempty"`
}

// choiceLines are choice n's lines, or its label whole.
func choiceLines(f InspectionField, n int) []string {
	if n < len(f.ChoiceLines) && len(f.ChoiceLines[n]) > 0 {
		return f.ChoiceLines[n]
	}
	return []string{f.Choices[n].Label}
}

// EditorMap is one row of the map list: its key, its label, and whether the
// list shows it among the multiplayer maps (else the single-player maps).
type EditorMap struct {
	Key, Label  string
	Multiplayer bool
	// Lands are the grounds a new map of this row may be filled with; none
	// where the game's new-map window asks for no ground.
	Lands []EditorLand
}

// EditorLand is one ground of the new-map question: its palette name, its
// tile word and whether it is the one chosen at first.
type EditorLand struct {
	Name    string
	Tile    uint16
	Default bool
}
type InspectionOpener func(string) (*InspectionDocument, error)

// MapEditor is an authored-map canvas. It has no game App, command queue,
// mission or simulation ticking seam. Host callbacks own edits and file writes.
type MapEditor struct {
	frameLog                      FrameLogOptions // what the frame log records when Path is set; the zero value records nothing
	mcp                           editorMCP
	mcpSwitch                     func(on bool) error // starts or stops the MCP server; nil: the window has no switch
	mcpFixed                      bool                // the server's transport cannot be switched from the window
	hitKeep                       chromeHitKeep       // the chrome hit answer within one hover sample
	listKeep                      listKeep
	windows                       windowKeep // the windows' descriptions between questions
	strips                        [stripPanels + len(sidePanels)]keptWindow
	framePictures                 map[*terrain.StaticFrame]*image.RGBA
	worldMapScaled                worldMapScaled // the world map picture scaled once per size
	worldMapStepAt                time.Time      // when the path preview last stepped
	worldMapHoverAt               image.Point    // the map point the path preview's pointer was last on
	hostTextSets                  int            // how many host text encoders were set
	doc                           *InspectionDocument
	font                          *editorFace
	maps                          []EditorMap
	otherMaps                     []GameMaps // the maps of the games not shown, read for the list of maps
	open                          InspectionOpener
	modHost                       func() ModWindowHost
	gameHost                      GameHost // opens the maps and mods of every game; nil: the window has one
	textLang                      string   // the language of the texts of the game shown; "": the menu's
	hostText                      func(string) string
	hostDecode                    func(string) string
	heroRoles                     map[int64]string // hero N's role in host text; empty: the label is a number
	nativeInput                   func() editorNativeInput
	pathDialog                    editorPathDialog
	programEnded                  <-chan string
	selected                      int
	filter                        int
	barSets                       map[string]barWindowSet
	barOwner                      string
	editorMode                                              // the window's mode: catalogue, prompt, pick, brush and report
	testPartyKept                 map[string]map[string]int // the party window's choice by card key, kept in the editor's profile
	testPartyHero                 int                       // the kind of hero the map maker last chose in the party window (first game)
	testPartyCustom               bool                      // the party window's switch for a mission with its own party (first game): false is Standard, true Custom
	testPartyGames                map[string]testPartyGame  // each other game's hero kind and party switch, kept in the editor's profile
	copySkip                      CopyLayers                // the layers Ctrl+C on a box leaves out, kept in the editor's profile
	copyQuiet                     bool                      // Ctrl+C on a box copies without the copy window, kept in the editor's profile
	message                       string
	messageKept                   string // the message of an error that left the map and its history as they were
	down, moved                   bool
	press                         image.Point
	window                        image.Point
	deviceScale                   float64         // device pixels per point; 0 and 1 draw on the window itself
	pointsFrame                   *ebiten.Image   // the frame in points at another device scale
	windowText                    []text.DrawCall // kept text the window draws after the scaler, at device resolution
	focusedReference              int             // 1-based on the selected record; 0 means none
	recordDrag                    *editorRecordDrag
	mapResizeDrag                 *mapResizeDrag
	keptMarks                     func(*ebiten.Image) // the kept map picture's mark pass (keepMarks)
	docSeen                       *InspectionDocument // the document docGeneration last saw
	mapShown                      *Viewer             // the viewer that holds the kept map pictures
	docGen                        uint64              // docGeneration's number
	fills                         [2]cellFills        // the cells' fills by fillKind
	cancelledDrag                 bool                // consume the remainder of a cancelled press
	textSmoothingEnabled          bool
	textOverlay                   textOverlay
	textLayers                    []textLayer
	chromeWindows                 []ChromeWindow // what ChromeWindows reads: the windows the last captured chrome drew
	chromeSettled                 chromeSettled
	chromeParted                  chromeParted
	labels                        labelsKeep // the map's labels as placed last
	labelArts                     labelArts
	edges                         edgesKeep     // what the bars and the side panels leave of the window
	chromePool                    []*image.RGBA // pictures kept to compose on and settle into
	chromeGen                     uint64
	chromeStep                    chromeStep
	chromeScratch                 []byte
	chromeUploadedGen             uint64 // the settled text chromeImage holds
	chromeUploadedTo              *ebiten.Image
	textCaptured, textKept        int
	placementKey                  string
	placementDoc, placementView   *InspectionDocument
	placementErr                  error
	dragCheckKey                  string // the move dragCheck answers, on dragCheckDoc
	dragCheckDoc                  *InspectionDocument
	dragCheck                     map[RecordRef]bool
	cancelRestore                 func()
	listRestore                   func()
	selection                     selectionState
	mapClicks                     doubleClick
	mapDouble, mapCtrl, rightHeld bool
	input                         editorInputState
	place                         placeGrid
	relations                     relationMatrix
	panels                        editorPanels
	kept                          map[string]image.Point // the size each keeping list window was dragged to, by window name; outside editorChrome, so a cancelled window does not take it back
	catalogMods                   catalogModList         // the mods the Map window's Mods block lists, read when the window opens
	recent                        recentLists            // the last maps and mods, kept in the editor's profile
	recentOpen                    recentOpen             // what noteRecent last saw open
	recentList                    recentList             // the recent list's line of what went wrong
	recentReads                   recentReads            // what the disk answered of the last maps and mods
	props                         propertyView           // the object window's plain or technical view
	tree                          editorTree
	treeApart                     editorTree // the other mode's list while e.tree is this one's
	treeOfMod                     bool       // e.tree is the Mod mode's list
	mapKept                       *mapModeKept
	modTopKept                    int // the first row of the mod page the Mod mode was left on
	search                        barSearch
	openMaps                      []*openMap            // the open maps in tab order, while a second one was opened; the shown one's entry is filled when it is left
	shownMap                      int                   // the place of the map shown in openMaps
	leaveQueue                    []*InspectionDocument // the maps the unsaved-changes question still asks about
	leaveDeclined                 []InspectionEdits     // the maps it was answered to leave unsaved
	clock                         clockState
	editorChrome
}

func NewMapEditor(font *text.Font, maps []EditorMap, open InspectionOpener) *MapEditor {
	e := &MapEditor{maps: maps, open: open, selected: -1, window: image.Pt(1280, 800), textSmoothingEnabled: true,
		editorChrome: editorChrome{obj: objectEdit{record: -1, focus: -1, open: -1, cell: -1, pickField: -1}}}
	e.font = e.face(font)
	return e
}

// face is f drawn and measured through the editor's host encoder.
func (e *MapEditor) face(f *text.Font) *editorFace {
	return newEditorFace(f, hostConverter(e.hostEncoder))
}

// hostEncoder is the encoder the editor faces convert through, read at each draw.
func (e *MapEditor) hostEncoder() func(string) string { return e.hostText }

func (e *MapEditor) SetTextSmoothing(enabled bool) { e.textSmoothingEnabled = enabled }

func (e *MapEditor) TextSettle() (captured, kept, fallbacks int) {
	return e.textCaptured, e.textKept, 0
}

func (e *MapEditor) TextFates() []TextFate {
	return (&App{textLayers: e.textLayers}).TextFates()
}

func (e *MapEditor) Document() *InspectionDocument { return e.doc }
func (e *MapEditor) Message() string               { return e.message }
func (e *MapEditor) Selected() int                 { return e.selected }

// SetHostTextEncoder supplies the install's UTF-8-to-font encoding outside the
// UI tier. Record and item strings are already font-encoded by the loader.
func (e *MapEditor) SetHostTextEncoder(encode func(string) string, decode ...func(string) string) {
	e.hostText, e.graphKept, e.barRects = encode, graphKeep{}, barRectsKeep{}
	e.hostTextSets++
	if len(decode) > 0 {
		e.hostDecode = decode[0]
	}
}

// SetHeroRoles supplies the roles in host text the hero band's labels name:
// hero N with a role reads "Hero N: role" (HeroLabels).
func (e *MapEditor) SetHeroRoles(roles map[int64]string) { e.heroRoles = roles }

// Open opens the map named source. With unsaved changes it asks first. In
// a mod the mod's map opens beside the open maps, and a map already open is
// shown; a map of no mod closes the mod, whose unsaved work is written first.
func (e *MapEditor) Open(source string) error {
	return e.request(leaveStep{open: true, source: source})
}

// request opens the map of step, asking about unsaved changes first.
func (e *MapEditor) request(step leaveStep) error {
	source := e.ownSource(step.source)
	step.source = source
	if i := e.openMapOf(source); i >= 0 {
		e.ShowOpenMap(i)
		return nil
	}
	changes, asked, err := e.askGame(step)
	if asked || err != nil {
		return err
	}
	if err := e.applyWindowDraft(); err != nil {
		return err
	}
	if left, last, err := e.leaveHome(source); err != nil {
		return err
	} else if left {
		mod := e.homeMod()
		if err := e.openStep(step); err != nil {
			return err
		}
		e.showClosedMod(mod, last)
		return nil
	}
	if set, ok := e.mapSet(); ok && !changes && e.doc != nil && !sameMapSource(e.doc.Source, source) && ParseMapSource(source).Kind != SourceNew && !set.OtherMod(source) {
		return e.openMap(source)
	}
	if e.unsaved() {
		e.askLeave(step)
		return nil
	}
	return e.openStep(step)
}

// openStep opens the map of step, lays the random heights it asks for over it
// and then redraws its tiles, through the two windows' own command: the
// original's order (R2-ASSET-470, TERR-246).
func (e *MapEditor) openStep(step leaveStep) error {
	before := e.doc
	if err := e.openMap(step.source); err != nil || e.doc == before {
		return err
	}
	if step.heights != nil {
		if err := e.layHeights(*step.heights); err != nil {
			return err
		}
	}
	if step.tiles {
		_, err := e.commandRandomize(wholeMap{})
		return err
	}
	return nil
}

// layHeights lays random heights over the open map; the zero settings are the
// host's defaults.
func (e *MapEditor) layHeights(r Relief) error {
	h, ok := e.wholeMapHost()
	if !ok {
		return errNoEditHost
	}
	if r == (Relief{}) {
		r = h.ReliefDefaults()
	}
	_, err := e.commandRandomize(wholeMap{Heights: true, Relief: r})
	return err
}

func (e *MapEditor) openMap(source string) error {
	if e.open == nil {
		e.message = e.plainWord("editor.open.noopener")
		return fmt.Errorf("%s", e.message)
	}
	// A map of another mod replaces the open mod's maps; it opens beside them
	// only in the mod they belong to.
	set, inMod := e.mapSet()
	leaves := inMod && set.OtherMod(source)
	game := e.gameNow()
	next, err := e.open(source)
	if err == nil {
		err = checkOpened(next)
	}
	if err != nil {
		e.keptError(err)
		return err
	}
	if inMod && !leaves && e.gameNow() == game && ParseMapSource(source).Kind != SourceNew {
		if set, ok := Seam[InspectionMapSet](next.Edits); ok && set.InMod() {
			return e.addOpenMap(next)
		}
	}
	e.showOpened(next)
	return nil
}

// checkOpened refuses a document the window cannot show.
func checkOpened(next *InspectionDocument) error {
	if next == nil || next.Viewer == nil {
		return fmt.Errorf("map opener returned no view")
	}
	return nil
}

// showOpened makes the document next the one map the window has open, the
// catalogue and every popup left.
func (e *MapEditor) showOpened(next *InspectionDocument) {
	e.openMaps, e.shownMap, e.leaveQueue = nil, 0, nil
	e.saveStatus = saveNotice{} // it told of the maps left
	e.showDoc(next, nil)
	e.nameOpenMaps(nil)
}

// showDoc makes the document next the map the window shows, the catalogue
// and every popup left. kept is the open map it was left as, which comes
// back with its view, its selection, its list and its brush; nil: the map
// is newly opened and is fitted to the window. From the Mod mode the map takes
// over what was in hand on the one left.
func (e *MapEditor) showDoc(next *InspectionDocument, kept *openMap) {
	panel := e.panel
	hand := e.inHand()
	next.Viewer.editorView = true
	next.Viewer.wheelZoomPercent = 0
	e.doc = next
	e.mapClicks.cancelPair()
	e.place.icons, e.brush.variantIcons = nil, nil
	e.place.sack, e.place.cast = nil, castPalette{}
	e.barSets, e.barOwner, e.mapKept = nil, "", nil
	e.formAgreed = false
	e.cancelRestore = nil
	e.listRestore = nil
	x := leaveDrag | leavePick | leaveReport | leaveCatalog | leavePrompt | leavePanel | leaveObject
	if e.shownBrush().list == brushListObjects {
		x |= leaveBrush
	}
	e.leave(x)
	e.selected, e.filter, e.listShown = -1, 0, false
	e.focusedReference, e.objectTop, e.groupSel = 0, 0, editorGroup{}
	e.objectBack = nil
	e.messagePage, e.dialog = 0, nil
	e.listWheel, e.objectWheel = 0, 0
	e.placementKey, e.placementDoc, e.placementView, e.placementErr = "", nil, nil, nil
	e.dragCheckKey, e.dragCheckDoc, e.dragCheck = "", nil, nil
	e.brush.endStroke()
	e.clearSelection()
	// The Mod mode is left by now, so the map takes the size it shows at.
	e.Layout(e.window.X, e.window.Y)
	if kept != nil {
		e.message = ""
		e.returnMode(kept.mode)
		e.filter, e.listShown = kept.filter, kept.listShown
		e.takeHand(hand)
		if len(kept.refs) > 1 {
			e.setSelection(kept.refs)
		} else if kept.selected >= 0 {
			e.Select(kept.selected, false)
		}
		e.selection.box = kept.box
		return
	}
	e.message = next.OpenNote
	if _, ok := e.mapPanel(); panel && ok {
		e.openPanel()
	}
	e.Fit()
	if hand != nil {
		e.takeHand(hand)
	}
}

func (e *MapEditor) Fit() {
	if e.doc == nil {
		return
	}
	c := e.doc.Viewer.cam
	c.SetMinimumZoom(e.zoomFloor())
	c.SetZoom(e.fitZoom())
	c.X, c.Y = 0, 0
	c.Clamp()
}

// floorRoom is the share of the exact fit the least zoom stands at, so free
// room is left on every side of the map to see and pull its edges.
const floorRoom = 0.85

// zoomFloor is the editor's least zoom, the game's where that already leaves
// the room.
func (e *MapEditor) zoomFloor() float64 { return math.Min(camera.ZoomMin, floorRoom*e.fitZoom()) }

func (e *MapEditor) fitZoom() float64 {
	c := e.doc.Viewer.cam
	return math.Min(float64(c.ViewW)/c.WorldW(), float64(c.ViewH)/c.WorldH())
}

// Select turns the object window to record or variable row index. What is
// typed in the open window is applied before; a window that refuses it stays, and Select answers false.
func (e *MapEditor) Select(index int, jump bool) bool {
	if index != e.selected || e.messagePage != 0 || e.triggerDetails != 0 {
		var ok bool
		if index, ok = e.draftBeforeRecord(index); !ok {
			return false
		}
	}
	if e.tree.entry {
		e.tree.entry, e.tree.followed = false, ""
	}
	e.messagePage, e.dialog = 0, nil
	e.unitSummaryOpen = false
	_, variable := e.scriptVariableRow(index)
	if !variable && (e.doc == nil || index < 0 || index >= len(e.doc.Records)) {
		return false
	}
	e.raisePopup(popObject)
	if variable {
		e.selected, e.objectTop, e.objectHidden = index, 0, false
		e.groupSel, e.objectBack = editorGroup{}, nil
		e.obj.open, e.obj.focus = -1, -1
		return true
	}
	e.selected, e.objectTop, e.objectHidden = index, 0, false
	e.triggerDetails = 0
	e.focusedReference, e.objectWheel = 0, 0
	e.groupSel, e.objectBack = editorGroup{}, nil
	e.replaceGroup(nil)
	e.noteSelection("", nil)
	r := e.doc.Records[index]
	e.unitSummaryOpen = r.Kind == KindUnit
	if jump && r.Spatial {
		e.centerOn(r.Cell)
	}
	if c, ok := e.triggerCentre(index); jump && ok {
		e.centerOn(c)
	}
	return true
}

// centerOn scrolls the map to cell at full zoom.
func (e *MapEditor) centerOn(cell image.Point) {
	v := e.doc.Viewer
	x, y := e.cellCenter(cell)
	v.cam.SetZoom(1)
	v.cam.X = x - float64(v.cam.ViewW)/2
	v.cam.Y = y - float64(v.cam.ViewH)/2
	v.cam.Clamp()
}

// cellCenter is the world centre of cell, clamped into the map: the point
// where the game draws a path leg on that cell.
func (e *MapEditor) cellCenter(cell image.Point) (float64, float64) {
	cell.X = max(0, min(cell.X, e.doc.Width-1))
	cell.Y = max(0, min(cell.Y, e.doc.Height-1))
	return e.doc.Viewer.cellWorldCentre(cell)
}

func (e *MapEditor) rows() []int { return e.recordsOf(e.filter) }

// recordsOf are the records the records list filter shows, in its order.
func (e *MapEditor) recordsOf(filter int) []int {
	if e.doc == nil {
		return nil
	}
	if filter == editorScriptsFilter {
		var out []int
		for _, section := range e.scriptSections() {
			out = append(out, section...)
		}
		return out
	}
	var out []int
	for i, r := range e.doc.Records {
		show := filter == 0
		switch filter {
		case editorCellSpellsFilter:
			show = r.Kind == KindEnchantment && r.Spatial
		case 5:
			show = !r.Spatial
		case 6:
			show = r.Warning != ""
		default:
			if filter != 0 {
				show = r.Kind.Listed() && r.Kind.Filter() == filter
			}
		}
		if show {
			out = append(out, i)
		}
	}
	return out
}

func (e *MapEditor) Pointer(in Input, now time.Time) {
	if l := activeFrameLog; l != nil {
		defer l.pointer(in)()
	}
	defer e.dropLostPick()
	right := in.SecondaryDown && !e.rightHeld
	e.rightHeld = in.SecondaryDown
	if right || in.PrimaryDown && !e.down && (in.Ctrl || in.Shift || !e.free() || e.brushActive()) {
		e.mapClicks.cancelPair()
	}
	if !in.PrimaryDown {
		e.mapClicks.release()
		defer func() { e.mapDouble, e.mapCtrl = false, false }()
	}
	if !in.PrimaryDown && e.search.closeOnRelease {
		defer e.searchLeave(false)
	}
	if in.SecondaryDown && e.pick != pickNone {
		e.leave(leavePick)
		if e.prompt.kind == promptPlace {
			e.leave(leavePrompt)
		}
		return
	}
	// A right press clears the brush as Esc does; in Forest mode the right
	// button thins instead.
	if in.SecondaryDown && e.brushActive() && !e.brushErases() && !e.brush.down {
		if e.shownList().leave&leaveBrush != 0 {
			e.cancelPopup(popList)
		} else {
			e.leave(leaveBrush)
		}
		return
	}
	if e.pathDialog.pending != nil {
		return
	}
	e.worldMapPointer(image.Pt(in.CursorX, in.CursorY))
	if wheeled(in) && e.scrollTip(image.Pt(in.CursorX, in.CursorY), in) {
		in.WheelY = 0
	}
	if in.Alt && wheeled(in) && e.brushActive() {
		// Alt+wheel sizes the brush; the plain wheel still zooms and scrolls.
		e.brushWheel(in)
		in.WheelY = 0
	}
	if e.chromePointer(in, now) {
		if in.PrimaryDown {
			e.mapClicks.cancelPair()
		}
		e.hoverOK = false
		if e.doc != nil {
			e.doc.Viewer.dragging = false
		}
		return
	}
	if e.doc == nil || e.modMode() {
		e.down = in.PrimaryDown
		return
	}
	if (in.PrimaryDown || in.MiddleDown) && !e.down {
		e.modYieldKeys()
	}
	// The map's own window starts right of the left panel.
	in.CursorX -= e.mapArea().Min.X
	x, y := e.doc.Viewer.windowToFrame(in.CursorX, in.CursorY)
	rail := e.doc.Viewer.cam.ViewW
	p := image.Pt(x, y)
	e.hoverAt(p)
	if e.mapResizePointer(in, p, rail) {
		return
	}
	if e.placePointer(in, p, rail) {
		return
	}
	if e.brushPointer(in, p, rail) {
		return
	}
	if e.free() && !e.brushActive() && !e.down && e.onCanvas(p, rail, 0) {
		if right && !in.PrimaryDown && !in.MiddleDown && e.menu == "" {
			e.unitClick(e.hitsAt(p), in.Ctrl, true)
			return
		}
		if in.PrimaryDown && !in.Shift {
			e.mapCtrl = in.Ctrl
			e.mapDouble = !in.Ctrl && e.mapClicks.press(e.pointer, now)
		}
	}
	if e.marqueePointer(in, p, rail) {
		return
	}
	if e.dragRecord(in, p, rail) {
		return
	}
	if e.boxPointer(in, p, rail) {
		return
	}
	if in.PrimaryDown && !e.down {
		e.press = p
		e.moved = false
	}
	if e.down && (math.Abs(float64(x-e.press.X)) > 4 || math.Abs(float64(y-e.press.Y)) > 4) {
		e.moved = true
	}
	released := e.down && !in.PrimaryDown && !e.moved
	e.down = in.PrimaryDown
	if e.blocksCanvas() {
		return
	}
	e.doc.Viewer.step(in, now)
	if released {
		if e.pick != pickNone {
			e.pickAt(p)
			return
		}
		e.selectAt(p)
	}
}

// Update runs one frame. Only the end of the editor leaves it as an error,
// because the frame loop ends the program on any: the refusal of a key stays
// on screen and the open maps stay open.
func (e *MapEditor) Update() error {
	err := e.updateFrame()
	if err == ebiten.Termination {
		e.clockEnd()
	}
	if err == nil || err == ebiten.Termination {
		return err
	}
	if e.obj.note == "" && e.message == "" {
		e.keptError(err)
	}
	return nil
}

func (e *MapEditor) updateFrame() error {
	e.noteRecent()
	e.showProgramFailure()
	e.mcpWatch()
	if e.updateMCP() {
		e.mcpTrackNative()
		return nil
	}
	if e.exitAsked {
		return ebiten.Termination
	}
	e.clockTick()
	e.deferSaves = true
	defer func() { e.deferSaves = false }()
	if ran, err := e.runDeferredSave(); ran {
		if err == ebiten.Termination {
			return err
		}
		return nil
	}
	if e.PollPathDialog() {
		return nil
	}
	native := e.readNative()
	if e.pathDialog.rearm {
		if !native.keysDown && !native.canvas.PrimaryDown && !native.canvas.SecondaryDown && !native.canvas.MiddleDown {
			e.pathDialog.rearm = false
		}
		return nil
	}
	e.worldMapStep()
	if native.closing {
		if err := e.Key("close"); err != nil {
			return err
		}
	}
	if native.pressed(ebiten.KeyControl) && native.justPressed(ebiten.KeyTab) {
		// Ctrl+Tab and Ctrl+Shift+Tab turn the open maps of the mod.
		key := "nextmap"
		if native.pressed(ebiten.KeyShift) {
			key = "prevmap"
		}
		return e.Key(key)
	}
	if handled, err := e.modNativeKeys(native); handled {
		return err
	}
	typing, _ := e.updateTextInput(native, time.Now())
	for _, k := range []struct {
		key  ebiten.Key
		name string
	}{{ebiten.KeyEscape, "escape"}, {ebiten.KeyEnter, "enter"}, {ebiten.KeyNumpadEnter, "enter"}, {ebiten.KeyBackspace, "backspace"}, {ebiten.KeyPageUp, "pageup"}, {ebiten.KeyPageDown, "pagedown"}, {ebiten.KeyHome, "home"}, {ebiten.KeyEnd, "end"}, {ebiten.KeyArrowUp, "up"}, {ebiten.KeyArrowDown, "down"}} {
		if native.justPressed(k.key) {
			name := k.name
			if (name == "up" || name == "down") && (e.messagePage != 0 || e.obj.wiz != nil) && native.pressed(ebiten.KeyAlt) {
				name = "card" + name // the dialog editor's card moves, even while typing
			}
			if typing && name != "escape" && name != "enter" && name != "pageup" && name != "pagedown" && name != "cardup" && name != "carddown" {
				continue
			}
			if name == "enter" && native.pressed(ebiten.KeyShift) && e.multilinePrompt() {
				name = "newline"
			}
			if name == "enter" && native.pressed(ebiten.KeyControl) && e.nativeUnitWindow() {
				name = "applyobject"
			}
			if err := e.Key(name); err == ebiten.Termination {
				return err
			}
		}
	}
	if !e.prompt.modal() && native.pressed(ebiten.KeyControl) && native.justPressed(ebiten.KeyF) {
		_ = e.Key(searchKey)
	}
	if !e.prompt.modal() && native.pressed(ebiten.KeyControl) && native.justPressed(ebiten.KeyW) {
		_ = e.Key(closeMapKey)
	}
	// Save is heard while a field holds the caret too.
	if (!e.prompt.modal() || e.prompt.edits()) && native.pressed(ebiten.KeyControl) && native.justPressed(ebiten.KeyS) {
		_ = e.Key(editorSaveKey(native))
	}
	if !e.prompt.modal() && native.justPressed(ebiten.KeyF7) {
		_ = e.Key(modeKey)
	}
	if !e.prompt.modal() && !e.objectTyping() && !e.treeTyping() && !e.searchTyping() {
		for _, p := range sidePanels {
			if native.justPressed(p.hotkey) {
				_ = e.Key(p.key)
			}
		}
		if native.pressed(ebiten.KeyControl) {
			if native.justPressed(ebiten.KeyZ) {
				key := "undo"
				if native.pressed(ebiten.KeyShift) {
					key = "redo"
				}
				_ = e.Key(key)
			}
			if native.justPressed(ebiten.KeyY) {
				_ = e.Key("redo")
			}
			if native.justPressed(ebiten.KeyC) {
				_ = e.Key("copy")
			}
			if native.justPressed(ebiten.KeyV) {
				_ = e.Key("paste")
			}
			if native.justPressed(ebiten.KeyE) {
				_ = e.Key("randomterrain")
			}
			if native.justPressed(ebiten.KeyR) && native.pressed(ebiten.KeyShift) {
				_ = e.Key("randomheights")
			}
		}
		for n := 0; n < 9; n++ {
			if native.justPressed(ebiten.KeyDigit1 + ebiten.Key(n)) {
				key := "group"
				if native.pressed(ebiten.KeyControl) {
					key = "togroup"
				}
				_ = e.Key(key + string(rune('1'+n)))
			}
		}
		if native.justPressed(ebiten.KeyO) {
			_ = e.Key("open")
		}
		if e.pathDialog.pending != nil {
			return nil
		}
		for _, k := range []struct {
			key  ebiten.Key
			name string
		}{{ebiten.KeyC, "clone"}, {ebiten.KeyDelete, "delete"}, {ebiten.KeyE, "field"}, {ebiten.KeyS, "sack"}, {ebiten.KeyD, "drop"}, {ebiten.KeyG, "goals"}, {ebiten.KeyT, "terrain"}, {ebiten.KeyH, "height"}, {ebiten.KeyB, "objects"}, {ebiten.KeyQ, "passability"}, {ebiten.KeyLeftBracket, "radiusdown"}, {ebiten.KeyRightBracket, "radiusup"}, {ebiten.KeyN, "new"}, {ebiten.KeyU, "unit"}, {ebiten.KeyJ, "structure"}, {ebiten.KeyK, "stock"}, {ebiten.KeyI, "recipe"}, {ebiten.KeyP, "players"}, {ebiten.KeyA, "player"}, {ebiten.KeyF5, "testplay"}, {ebiten.KeyM, "metadata"}, {ebiten.KeyX, "pages"}, {ebiten.KeyW, "package"}, {ebiten.KeyF1, "help"}, {ebiten.KeyF2, "scripts"}, {ebiten.KeyL, "drawarea"}, {ebiten.KeyV, "heightlabels"}, {ebiten.KeyZ, "passview"}, {ebiten.KeyY, "playertint"}} {
			if native.justPressed(k.key) && !native.pressed(ebiten.KeyControl) {
				_ = e.Key(k.name)
			}
		}
		if native.justPressed(ebiten.KeyF3) {
			_ = e.Key("casts")
		}
		if native.justPressed(ebiten.KeyF4) {
			_ = e.Key("newtrigger")
		}
		if native.justPressed(ebiten.KeyF) && !native.pressed(ebiten.KeyControl) {
			_ = e.Key("fit")
		}
		if native.justPressed(ebiten.KeyR) && !native.pressed(ebiten.KeyControl) {
			_ = e.Key("report")
		}
	}
	if native.justPressed(ebiten.KeyTab) && (e.prompt.tabs() || e.objectTyping() || e.nativeUnitWindow() && !e.objectHidden) {
		_ = e.Key("tab")
	}
	canvas := e.mcpCanvas(native.canvas)
	if typing || e.modMode() {
		canvas.PanLeft, canvas.PanRight, canvas.PanUp, canvas.PanDown = false, false, false, false
	}
	e.Pointer(canvas, time.Now())
	if e.nativeInput == nil {
		e.windowCursor()
	}
	return nil
}

func (e *MapEditor) Layout(w, h int) (int, int) {
	e.window = image.Pt(w, h)
	// The Mod mode covers the map: its camera waits as it was left.
	if e.doc != nil && w > 0 && h > 0 && !e.modMode() {
		v := e.doc.Viewer
		area := e.mapArea()
		fw, fh := area.Dx(), area.Dy()
		if v.frameW != fw || v.frameH != fh {
			releaseFrameCanvas(&v.canvas)
		}
		// The frame is the map area: centred at scale 1 in a window the map
		// area's top above and below it, its top is the map area's top. Its
		// window is the map area's columns; mapOrigin adds the left panel.
		v.frameW, v.frameH = fw, fh
		v.place = frame.Fit(fw, fh, fw, 2*area.Min.Y+fh)
		v.syncMapViewport()
		v.cam.SetMinimumZoom(e.zoomFloor())
	}
	return w, h
}

func (e *MapEditor) drawPoints(screen *ebiten.Image) {
	screen.Fill(editorInk)
	e.textCaptured, e.textKept = 0, 0
	e.textLayers = e.textLayers[:0]
	if e.textSmoothingEnabled {
		text.ResetCapture()
	}
	if e.doc != nil && !e.modMode() {
		v := e.doc.Viewer
		v.syncMapViewport()
		ensureLayerImage(&v.canvas, image.Pt(v.frameW, v.frameH))
		v.canvas.Clear()
		e.applyPlayerTint()
		e.keepMarks(v)
		v.drawFrame(v.canvas)
		if f, ok := e.placement(); ok {
			e.drawPlacement(v.canvas, f)
		}
		if v.mapKeep.overDrawn {
			e.drawMarks(v.canvas, editorMarksPointer)
		} else {
			e.drawMarkers(v.canvas)
		}
		ox, oy := e.mapOrigin()
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Scale(v.place.Scale(), v.place.Scale())
		op.GeoM.Translate(ox, oy)
		screen.DrawImage(v.canvas, op)
	}
	e.windowText = nil
	if kept := e.drawChrome(screen); len(kept) > 0 {
		if e.textAtWindow() {
			e.windowText = kept
		} else {
			e.textOverlay.drawChrome(screen, kept, e.chromeStep)
		}
	}
	e.drawMCP(screen)
}

// textAtWindow reports that the chrome's smoothed text is drawn on the window
// after the scaler, at device resolution, not onto the points frame the
// scaler would resample. A pending frame read keeps it on the points frame,
// which that read returns.
func (e *MapEditor) textAtWindow() bool {
	if !editorPresentation.scaled(e.deviceScale) {
		return false
	}
	m := &e.mcp
	return m.call == nil || m.call.Name != "frame"
}

// editorHostText is s in the font encoding. The editor face calls it as it
// draws or measures; nothing else draws a converted string.
func (e *MapEditor) editorHostText(s string) string {
	return hostConverter(e.hostEncoder)(s)
}

// editorTextLines breaks s to width in the font's advance, nothing lost: the
// lines laid end to end are s with its newlines made spaces.
func editorTextLines(f *editorFace, s string, width int) []string {
	return editorRule.plain(lineBox{Measure: advanceOf(f), Width: width}, s)
}

// editorFit is how the editor fits its text: in its UTF-8 characters, one
// character one glyph, cut at the end.
func editorFit(f *editorFace) textfit.Spec {
	return textfit.Spec{Measure: f.Advance, Unit: textfit.Rune, Side: textfit.End}
}

func editorClip(f *editorFace, s string, width int) string {
	if f == nil {
		return s
	}
	return editorFit(f).Fit(s, width)
}

func (e *MapEditor) drawMarkers(dst *ebiten.Image) { e.drawMarks(dst, editorMarksAll) }

// drawMarks draws part of the editor's marks: the passability fills under
// the lines unless part is the pointer's alone.
func (e *MapEditor) drawMarks(dst *ebiten.Image, part editorMarkPart) {
	v := e.doc.Viewer
	// Clip annotations to the canvas, including strokes at its very edge.
	clip := dst.SubImage(image.Rect(0, 0, v.cam.ViewW, v.cam.ViewH)).(*ebiten.Image)
	if part != editorMarksPointer {
		e.drawPassability(clip)
	}
	b, ink := &v.mapKeep.tiles, e.whiteInk()
	b.gather(clip)
	for _, s := range e.markLines(part) {
		b.stroke(ink, s)
	}
	b.flush()
}

type editorLine struct {
	x0, y0, x1, y1 float32
	color          color.RGBA
}

func (e *MapEditor) markerLines() []editorLine { return e.markLines(editorMarksAll) }

// markLines is the marks' lines of part, in drawing order: editorMarksKept leaves
// out the cells under the pointer while placing and the brush outline, which
// editorMarksPointer is alone.
func (e *MapEditor) markLines(part editorMarkPart) []editorLine {
	v := e.doc.Viewer
	var out []editorLine
	tint := func(refused bool) color.RGBA {
		if refused {
			return editorWarning
		}
		return editorGold
	}
	var f placementFrame
	var placing bool
	if part != editorMarksKept {
		f, placing = e.placement()
	}
	if placing && !f.Dragged {
		// The footprints switch off leaves the anchor cell alone.
		cells := f.Cells
		if len(cells) == 0 || e.view.hideFootprints {
			cells = []placementCells{{Rect: image.Rectangle{Min: f.Cell, Max: f.Cell.Add(image.Pt(1, 1))}, Refused: f.Refused}}
		}
		for _, c := range cells {
			out = append(out, e.cellBoxLines(c.Rect, tint(c.Refused))...)
		}
	}
	if part == editorMarksPointer {
		return append(out, e.brushMarkerLines()...)
	}
	for i, r := range e.doc.Records {
		member := e.inSelection(i)
		dragRefused := false
		if d := e.recordDrag; d != nil && d.moved && (i == d.record || d.group && member) {
			// preview only; no model mutation until release
			offset := d.cell.Sub(d.origin)
			r.Cell, r.Footprint = r.Cell.Add(offset), r.Footprint.Add(offset)
			dragRefused = placing && f.Dragged && f.RefusedRecords[RecordRef{Kind: r.Kind, Index: r.Index}]
		}
		issue := !e.view.hideIssues && (r.Warning != "" || e.report.flagged[RecordRef{Kind: r.Kind, Index: r.Index}])
		chosen := i == e.selected || member
		if !r.Spatial || (!issue && !chosen && r.Marker == "") {
			continue
		}
		wx, wy := e.cellCenter(r.Cell)
		x, y := v.cam.WorldToScreen(wx, wy)
		c := editorWarning
		if chosen || r.Marker != "" && !issue {
			c = editorGold
		}
		out = append(out, editorLine{float32(x - 5), float32(y), float32(x + 5), float32(y), c}, editorLine{float32(x), float32(y - 5), float32(x), float32(y + 5), c})
		for _, cell := range r.LinkedCells {
			wx, wy := e.cellCenter(cell)
			tx, ty := v.cam.WorldToScreen(wx, wy)
			out = append(out, editorLine{float32(x), float32(y), float32(tx), float32(ty), c})
			out = append(out, e.cellBoxLines(image.Rectangle{Min: cell, Max: cell.Add(image.Pt(1, 1))}, c)...)
		}
		if chosen && !e.view.hideFootprints {
			if dragRefused {
				c = editorWarning
			}
			out = append(out, e.cellBoxLines(r.footprint(), c)...)
		}
	}
	for _, cell := range e.reportCrosses() {
		wx, wy := e.cellCenter(cell)
		x, y := v.cam.WorldToScreen(wx, wy)
		out = append(out, editorLine{float32(x - 5), float32(y), float32(x + 5), float32(y), editorGold}, editorLine{float32(x), float32(y - 5), float32(x), float32(y + 5), editorGold})
	}
	out = append(out, e.dropToolLines()...)
	for _, cell := range e.dropMarkers() {
		if e.view.hideDrops && !e.dropToolOn() {
			break
		}
		wx, wy := e.cellCenter(cell)
		x, y := v.cam.WorldToScreen(wx, wy)
		for _, d := range [][4]float32{{-8, -8, 8, -8}, {8, -8, 8, 8}, {8, 8, -8, 8}, {-8, 8, -8, -8}, {-8, -8, 8, 8}, {-8, 8, 8, -8}} {
			out = append(out, editorLine{float32(x) + d[0], float32(y) + d[1], float32(x) + d[2], float32(y) + d[3], editorCondition})
		}
	}
	out = append(out, e.mapResizeLines()...)
	out = append(out, e.borderLines()...)
	out = append(out, e.areaLines()...)
	out = append(out, e.wizardAreaLines()...)
	out = append(out, e.referenceMarkerLines()...)
	if part == editorMarksAll {
		out = append(out, e.brushMarkerLines()...)
	}
	out = append(out, e.groupMarkerLines()...)
	out = append(out, e.marqueeLines()...)
	return append(e.gridLines(), out...)
}

// cellBoxLines are the outlines, in c, of every map cell of r; a cell off the
// map is not drawn.
func (e *MapEditor) cellBoxLines(r image.Rectangle, c color.RGBA) []editorLine {
	v := e.doc.Viewer
	r = r.Intersect(image.Rect(0, 0, e.doc.Width, e.doc.Height))
	var out []editorLine
	for cy := r.Min.Y; cy < r.Max.Y; cy++ {
		for cx := r.Min.X; cx < r.Max.X; cx++ {
			verts := v.cellSpace().vertices(v.cam, cx, cy)
			for _, edge := range [][2]int{{0, 1}, {1, 3}, {3, 2}, {2, 0}} {
				a, b := verts[edge[0]], verts[edge[1]]
				out = append(out, editorLine{a.DstX, a.DstY, b.DstX, b.DstY, c})
			}
		}
	}
	return out
}

// mapResizeGrab is how near the map's screen border, in frame pixels, a press
// grabs an edge or corner to drag the map's size.
const mapResizeGrab = 6

// mapResizeEdge names the borders a map resize drag holds.
type mapResizeEdge uint8

const (
	mapResizeLeft mapResizeEdge = 1 << iota
	mapResizeRight
	mapResizeTop
	mapResizeBottom
)

// mapResizeDrag is a drag of one map edge or corner: the edges it holds,
// where it was pressed, its size while dragging and the anchor a resize keeps.
type mapResizeDrag struct {
	edge          mapResizeEdge
	press         image.Point
	width, height int
	anchor        image.Point
}

// onCanvas reports whether p lies on the map canvas left of the rail,
// grown by grow pixels on every side: the one canvas test of the editor's
// pointer handlers.
func (e *MapEditor) onCanvas(p image.Point, rail, grow int) bool {
	return p.In(image.Rect(-grow, -grow, rail+grow, e.doc.Viewer.cam.ViewH+grow))
}

// mapResizePointer drives a drag of the map's edge or corner: a press near a
// border grabs that edge or corner, the cells of travel grow or shrink the map
// about the opposite edge or corner, and the release applies the size through
// commandResizeMap as one edit. A press a record, a trigger-area handle or the
// selection box would claim stays theirs, and a release whose size did not
// change is a click on the map. It reports whether it took the input, so the
// map neither pans nor selects under the drag.
func (e *MapEditor) mapResizePointer(in Input, p image.Point, rail int) bool {
	d := e.mapResizeDrag
	if d == nil {
		if !in.PrimaryDown || in.Shift || e.down || e.cancelledDrag {
			return false
		}
		edge := e.mapResizeGrabAt(p, rail)
		if edge == 0 {
			return false
		}
		e.mapResizeDrag = &mapResizeDrag{edge: edge, press: p, width: e.doc.Width, height: e.doc.Height, anchor: mapResizeAnchor(edge)}
		e.down, e.moved = true, false
		e.doc.Viewer.dragging = false
		return true
	}
	d.width, d.height = e.mapResizeSize(d, p)
	e.down = in.PrimaryDown
	if !in.PrimaryDown {
		e.mapResizeDrag = nil
		if d.width != e.doc.Width || d.height != e.doc.Height {
			e.releaseMapResize(MapResize{Width: d.width, Height: d.height, Anchor: d.anchor})
			return true
		}
		// A drag that changed no size is a click on the map.
		e.selectAt(p)
	}
	return true
}

// cancelMapResizeDrag drops a map resize drag in progress, leaving the rest of
// its press for the record drag's cancel to consume.
func (e *MapEditor) cancelMapResizeDrag() {
	if e.mapResizeDrag != nil {
		e.mapResizeDrag = nil
		e.cancelledDrag = e.down
		if e.doc != nil {
			e.doc.Viewer.dragging = false
		}
	}
}

// mapResizeAnchor is the anchor a drag of edge keeps: dragging the right edge
// or bottom keeps the left or top, and the left or top edge keeps the right or
// bottom; a corner combines both.
func mapResizeAnchor(edge mapResizeEdge) image.Point {
	anchor := image.Point{}
	if edge&mapResizeLeft != 0 {
		anchor.X = 2
	}
	if edge&mapResizeTop != 0 {
		anchor.Y = 2
	}
	return anchor
}

// mapResizeSize is the map's size when the drag from d.press reaches p: each
// cell of screen travel along a held edge changes that side by one cell, in the
// direction the edge is pulled, while the opposite edge stays.
func (e *MapEditor) mapResizeSize(d *mapResizeDrag, p image.Point) (int, int) {
	z := e.doc.Viewer.cam.Zoom
	if z <= 0 {
		z = 1
	}
	cell := float64(terrain.CellSize) * z
	dx := int(math.Round(float64(p.X-d.press.X) / cell))
	dy := int(math.Round(float64(p.Y-d.press.Y) / cell))
	w, h := e.doc.Width, e.doc.Height
	if d.edge&mapResizeRight != 0 {
		w += dx
	}
	if d.edge&mapResizeLeft != 0 {
		w -= dx
	}
	if d.edge&mapResizeBottom != 0 {
		h += dy
	}
	if d.edge&mapResizeTop != 0 {
		h -= dy
	}
	return w, h
}

// mapResizeEdgeAt is the edge or corner of the open map a press at frame
// point p would grab, or zero when it lies away from every border.
func (e *MapEditor) mapResizeEdgeAt(p image.Point) mapResizeEdge {
	v := e.doc.Viewer
	w, h := e.doc.Width, e.doc.Height
	x0, _ := v.cellScreenCorner(0, 0)
	x1, _ := v.cellScreenCorner(w, 0)
	top := mapBorderY(v, w, 0, float64(p.X))
	bottom := mapBorderY(v, w, h, float64(p.X))
	dl, dr := float64(p.X)-x0, x1-float64(p.X)
	dt, db := float64(p.Y)-top, bottom-float64(p.Y)
	var edge mapResizeEdge
	// A side is grabbed only where its own border runs: the left and right
	// borders end at the top and bottom rows, the top and bottom ones at the
	// left and right columns.
	if float64(p.Y) >= top-mapResizeGrab && float64(p.Y) <= bottom+mapResizeGrab {
		if math.Abs(dl) <= mapResizeGrab && math.Abs(dl) <= math.Abs(dr) {
			edge |= mapResizeLeft
		} else if math.Abs(dr) <= mapResizeGrab {
			edge |= mapResizeRight
		}
	}
	if float64(p.X) >= x0-mapResizeGrab && float64(p.X) <= x1+mapResizeGrab {
		if math.Abs(dt) <= mapResizeGrab && math.Abs(dt) <= math.Abs(db) {
			edge |= mapResizeTop
		} else if math.Abs(db) <= mapResizeGrab {
			edge |= mapResizeBottom
		}
	}
	return edge
}

// mapBorderY is the screen height of border row of the w-cell map at frame
// column sx, following the ground between the two mesh corners the column meets.
func mapBorderY(v *Viewer, w, row int, sx float64) float64 {
	wx, _ := v.cam.ScreenToWorld(sx, 0)
	col := int(math.Floor(wx / float64(terrain.CellSize)))
	if col < 0 {
		col = 0
	}
	if col >= w {
		col = w - 1
	}
	x0, y0 := v.cellScreenCorner(col, row)
	x1, y1 := v.cellScreenCorner(col+1, row)
	if x1 == x0 {
		return y0
	}
	t := (sx - x0) / (x1 - x0)
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return y0 + (y1-y0)*t
}

// mapResizeLines outline the map's new border while a resize drag is in
// progress, using the same ground outline as a trigger area.
func (e *MapEditor) mapResizeLines() []editorLine {
	d := e.mapResizeDrag
	if d == nil || d.width <= 0 || d.height <= 0 {
		return nil
	}
	return e.areaOutline(e.mapResizeRect(d), editorGold)
}

// resizeLabelRows show the new size above the new map border while a resize
// drag is in progress.
func (e *MapEditor) resizeLabelRows() []mapLabel {
	d := e.mapResizeDrag
	if d == nil {
		return nil
	}
	ox, oy := e.mapOrigin()
	x, y := e.corner(e.mapResizeRect(d).Min)
	return []mapLabel{{
		source: labelResize,
		anchor: image.Pt(int(math.Round(float64(x)+ox)), int(math.Round(float64(y)+oy))),
		offset: image.Pt(4, 4), text: fmt.Sprintf("%d x %d", d.width, d.height),
		padding: image.Pt(4, 1), ink: editorPaper, border: editorGold,
		popup: labelPopupOmit, edge: labelUnbounded, layer: 4,
	}}
}

// SetFrameLog asks for the game's frame log over the editor's frame loop, with
// the action and slow-frame lines the options name.
func (e *MapEditor) SetFrameLog(o FrameLogOptions) { e.frameLog = o }

func (e *MapEditor) Run() error {
	ebiten.SetRunnableOnUnfocused(true)
	ebiten.SetWindowClosingHandled(true)
	ebiten.SetWindowTitle("Againrom Map Editor")
	widgetkit.ApplyWindowRow(EditorWindow)
	g, closeLog := editorGameFor(e.Guarded(), e.frameLog)
	defer closeLog()
	return runWindow(g)
}

// RunWindowless drives the editor until the stdio server sends its last reply.
func (e *MapEditor) RunWindowless(w, h int, diagnostic io.Writer) (err error) {
	q := e.mcp.queue
	if q == nil {
		return fmt.Errorf("windowless editor needs MCP stdio")
	}
	guard := e.frameGuard()
	previous := e.nativeInput
	defer func() {
		e.nativeInput = previous
		guard.catch(recover())
		if guard.failure != nil {
			err = guard.failure
		}
	}()
	up := func(ebiten.Key) bool { return false }
	e.nativeInput = func() editorNativeInput {
		return editorNativeInput{pressed: up, justPressed: up, canvas: Input{Unfocused: true}}
	}
	read := func() (image.Image, error) {
		pic, _, err := e.HeadlessFrame()
		return pic, err
	}
	for {
		e.Layout(w, h)
		if err := e.Update(); err != nil {
			if err == ebiten.Termination {
				return nil
			}
			return err
		}
		e.CompleteMCPFrame(read)
		if e.mcp.call != nil {
			continue
		}
		if q.Disconnected() || q.Closed() {
			line := e.rescueWork()
			if e.windowDraft() {
				line += e.plainWord("editor.rescue.draft")
			}
			if line != "" {
				fmt.Fprintln(diagnostic, strings.NewReplacer("\r", " ", "\n", " ").Replace(strings.TrimSpace(line)))
			} else {
				e.clockEnd()
			}
			return nil
		}
		if q.Pending() == 0 || !reached(e.mcp.next, time.Now()) {
			time.Sleep(5 * time.Millisecond)
		}
	}
}

// frameGuard reports a panic with the stack and any recovery copy.
// A failed Draw returns its error through the next Update.
type frameGuard struct {
	game    ebiten.Game
	rescue  func() string
	failure error
}

func (g *frameGuard) catch(r any) {
	if r != nil && g.failure == nil {
		stack := debug.Stack()
		crashreport.Fault(r, stack)
		saved := ""
		if g.rescue != nil {
			func() {
				defer func() {
					if again := recover(); again != nil {
						saved = fmt.Sprintf("%v\n", again)
					}
				}()
				saved = g.rescue()
			}()
		}
		g.failure = fmt.Errorf("%seditor stopped by a panic: %v\n%s", saved, r, stack)
	}
}

// rescueWork writes the recovery copy of the unsaved work and answers a line
// that names it; empty with nothing unsaved.
func (e *MapEditor) rescueWork() string {
	edits, dirty := e.recoveryEdits()
	h, ok := Seam[InspectionRecovery](edits)
	if !dirty {
		return ""
	}
	if !ok {
		return e.plainWord("editor.rescue.unavailable") + "\n"
	}
	at, err := h.WriteRecovery()
	if err != nil {
		return fmt.Sprintf(e.plainWord("editor.rescue.failed"), err) + "\n"
	}
	return fmt.Sprintf(e.plainWord("editor.rescue.written"), at) + "\n"
}

func (g *frameGuard) Update() error {
	if g.failure == nil {
		func() {
			defer func() { g.catch(recover()) }()
			if err := g.game.Update(); err != nil {
				g.failure = err
			}
		}()
	}
	return g.failure
}

func (g *frameGuard) Draw(screen *ebiten.Image) {
	if g.failure != nil {
		return
	}
	defer func() { g.catch(recover()) }()
	g.game.Draw(screen)
}

func (g *frameGuard) Layout(w, h int) (int, int) {
	if g.failure != nil {
		return w, h
	}
	defer func() { g.catch(recover()) }()
	return g.game.Layout(w, h)
}

// LayoutF passes the library's layout to the game's own LayoutF, which the
// guard would otherwise hide.
func (g *frameGuard) LayoutF(w, h float64) (lw, lh float64) {
	lw, lh = max(w, 1), max(h, 1)
	if g.failure != nil {
		return lw, lh
	}
	defer func() { g.catch(recover()) }()
	if l, ok := g.game.(ebiten.LayoutFer); ok {
		return l.LayoutF(w, h)
	}
	iw, ih := g.game.Layout(int(lw), int(lh))
	return float64(iw), float64(ih)
}
