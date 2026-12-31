package ui

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"strconv"
	"strings"
	"time"

	"againrom/pkg/strictjson"
)

// The character generator is one builder over a description. A description is
// data: it names the art, the masks, the controls, the texts, the sounds, the
// timings, the keys and the rules of one game's generator. The generator's
// pages, input and tips read every game fact from it; their code holds no
// resource key, coordinate, mask byte, text slot or timing value. A game's
// campaign adapter supplies what the description cannot state as a value:
// the hero a result makes, the preview of that hero and the commit.

// GeneratorDescription is one character generator as data. Every object in
// the encoded form carries a cite list naming the claim, divergence row or
// owner ruling behind its values; the builder ignores it.
type GeneratorDescription struct {
	Generator string             `json:"generator"`
	Cite      []string           `json:"cite"`
	Page      GeneratorPage      `json:"page"`
	Words     GeneratorWords     `json:"words"`
	PreCreate GeneratorPreCreate `json:"pre-create"`
	Detail    GeneratorDetail    `json:"detail"`
	// Loader is the character page the detail page's panels frame; nil
	// keeps the character list in its window.
	Loader    *GeneratorLoader   `json:"loader"`
	TipCycles GeneratorTipCycles `json:"tip-cycles"`
	// Hover is how the game's hover help draws, the generator's and every
	// other screen's; nil draws the shared hover help.
	Hover *GeneratorHover `json:"hover"`
	// Campaign is the part only the game's campaign adapter reads: the hero
	// a result makes and what the commit writes. The builder never decodes it.
	Campaign json.RawMessage `json:"campaign"`
}

// GeneratorPoint is x, y.
type GeneratorPoint [2]int

// Pt is the image point.
func (p GeneratorPoint) Pt() image.Point { return image.Pt(p[0], p[1]) }

// GeneratorRect is min x, min y, max x, max y.
type GeneratorRect [4]int

// Rectangle is the image rectangle.
func (r GeneratorRect) Rectangle() image.Rectangle { return image.Rect(r[0], r[1], r[2], r[3]) }

// GeneratorInk is red, green, blue.
type GeneratorInk [3]uint8

// RGBA is the opaque colour.
func (k GeneratorInk) RGBA() color.RGBA { return color.RGBA{k[0], k[1], k[2], 0xff} }

// GeneratorPage is the frame both pages are composed in and the fill under
// the art.
type GeneratorPage struct {
	Size     GeneratorPoint `json:"size"`
	Backdrop GeneratorInk   `json:"backdrop"`
	Cite     []string       `json:"cite"`
}

// GeneratorWords names the text tables and fonts the generator reads.
type GeneratorWords struct {
	Table    string        `json:"table"`
	Names    string        `json:"names"`
	TextFont GeneratorFont `json:"text-font"`
	NameFont GeneratorFont `json:"name-font"`
	// TipFont is "text" when the install's tip panels draw in the
	// generator's text font, "install" when they keep the install's font.
	TipFont string   `json:"tip-font"`
	Cite    []string `json:"cite"`
}

// GeneratorFont names a font and its atlas format, "16" or "16a".
type GeneratorFont struct {
	Name  string   `json:"name"`
	Atlas string   `json:"atlas"`
	Cite  []string `json:"cite"`
}

// GeneratorArt is one picture: its archive key, its required size, where it
// is drawn, and whether pure black is a hole.
type GeneratorArt struct {
	Key   string          `json:"key"`
	Size  *GeneratorPoint `json:"size"`
	At    GeneratorPoint  `json:"at"`
	Keyed bool            `json:"keyed"`
	Cite  []string        `json:"cite"`
}

// GeneratorMask is a mask picture and the bytes it must hold.
type GeneratorMask struct {
	Key      string         `json:"key"`
	Size     GeneratorPoint `json:"size"`
	Required []int          `json:"required"`
	Cite     []string       `json:"cite"`
}

// GeneratorWhen is a state condition over one control: each named field must
// equal the control's state; an absent field matches either.
type GeneratorWhen struct {
	Selected          *bool `json:"selected"`
	Hovered           *bool `json:"hovered"`
	NeighbourHovered  *bool `json:"neighbour-hovered"`
	NeighbourSelected *bool `json:"neighbour-selected"`
}

// GeneratorStateArt is one picture a control draws while its condition holds.
type GeneratorStateArt struct {
	When GeneratorWhen   `json:"when"`
	Key  string          `json:"key"`
	At   GeneratorPoint  `json:"at"`
	Size *GeneratorPoint `json:"size"`
	Cite []string        `json:"cite"`
}

// GeneratorHero is one pre-create hero: the sex and class it stands for, the
// mask byte that hits it, the name line a press writes, the hero beside it
// whose hover and selection it shares art with, and its state art.
type GeneratorHero struct {
	Sex       int                 `json:"sex"`
	Class     int                 `json:"class"`
	Template  string              `json:"template"`
	Mask      int                 `json:"mask"`
	NameLine  int                 `json:"name-line"`
	Neighbour *int                `json:"neighbour"`
	Tooltip   *int                `json:"tooltip"`
	Art       []GeneratorStateArt `json:"art"`
	Cite      []string            `json:"cite"`
}

// GeneratorLevel is one difficulty control.
type GeneratorLevel struct {
	Mask    int                 `json:"mask"`
	Sound   string              `json:"sound"`
	Tooltip *int                `json:"tooltip"`
	Art     []GeneratorStateArt `json:"art"`
	Cite    []string            `json:"cite"`
}

// GeneratorButton is a pre-create button: the mask byte that hits it, the
// region a mask-less hit test clips its art to, the art it draws while
// active, its sound and its tooltip.
type GeneratorButton struct {
	Mask    int            `json:"mask"`
	Region  *GeneratorRect `json:"region"`
	Art     GeneratorArt   `json:"art"`
	Sound   string         `json:"sound"`
	Tooltip *int           `json:"tooltip"`
	Cite    []string       `json:"cite"`
}

// GeneratorPrompt is the name field's label: a main table slot drawn at At,
// left-aligned there or right-aligned ending there.
type GeneratorPrompt struct {
	Slot  int            `json:"slot"`
	At    GeneratorPoint `json:"at"`
	Align string         `json:"align"`
	Ink   GeneratorInk   `json:"ink"`
	Cite  []string       `json:"cite"`
}

// GeneratorNameField is the pre-create name field and its default-name rule.
// EnterLine is the names-table line the page's enter writes over a default
// text; the defaults are every hero's name line and Unnamed. LastPress keeps
// a hero press from writing when it repeats the last pressed hero.
type GeneratorNameField struct {
	Rect      GeneratorRect   `json:"rect"`
	TextAt    GeneratorPoint  `json:"text-at"`
	Ink       GeneratorInk    `json:"ink"`
	Cap       int             `json:"cap"`
	CaretMS   int             `json:"caret-ms"`
	Tooltip   *int            `json:"tooltip"`
	Prompt    GeneratorPrompt `json:"prompt"`
	EnterLine int             `json:"enter-line"`
	Unnamed   string          `json:"unnamed"`
	// EmptyOutside opens the field empty for a character made outside the
	// campaign, at every opening of the first page, the return from the
	// detailed sheet included (R2-ENGINE-6552); else Unnamed stands there too,
	// as in a new campaign.
	EmptyOutside bool `json:"empty-outside-campaign"`
	// Over mixes the prompt's and the name's coverage glyphs into the page
	// (text.Font.DrawOver) instead of drawing them darkened.
	Over bool     `json:"over"`
	Cite []string `json:"cite"`
}

// GeneratorSparkle is the pre-create sparkle sprite. A paint steps one frame when
// over StepMS passed, frame 0 hidden, then it waits GapMS plus a draw divided
// by GapDrawDivisor milliseconds. Each run is placed at a random point of a
// random control named in Within: the picture's corner with Corner, else its
// middle.
type GeneratorSparkle struct {
	Key            string   `json:"key"`
	StepMS         int      `json:"step-ms"`
	ClampMS        int      `json:"clamp-ms"`
	GapMS          int      `json:"gap-ms"`
	GapDrawDivisor int      `json:"gap-draw-divisor"`
	Within         []string `json:"within"`
	Corner         bool     `json:"corner"`
	Cite           []string `json:"cite"`
}

// GeneratorLoop is a looping numbered picture series: Count members printed
// from First into Key, drawn at At, one member per paint more than PeriodMS
// after the last, starting Phase members in.
type GeneratorLoop struct {
	Key      string         `json:"key"`
	First    int            `json:"first"`
	Count    int            `json:"count"`
	Size     GeneratorPoint `json:"size"`
	At       GeneratorPoint `json:"at"`
	Phase    int            `json:"phase"`
	PeriodMS int            `json:"period-ms"`
	Cite     []string       `json:"cite"`
}

// GeneratorKeys is one page's keyboard and click rules. Enter is "focused"
// (activates the focused control), "forward" or "play"; Escape is "leave"
// (unwinds to the screen that armed the generator), "back" or "none"; Typing
// is "focused" (the name takes typing while focused) or "always".
// DoubleClickForward makes a hero's double click continue as OK does; which
// presses are a double click is the one detector's (doubleclick.go).
type GeneratorKeys struct {
	Enter              string   `json:"enter"`
	Escape             string   `json:"escape"`
	EscapeSound        string   `json:"escape-sound"`
	Typing             string   `json:"typing"`
	TypingSound        string   `json:"typing-sound"` // each letter and Backspace of the name
	FocusKeys          bool     `json:"focus-keys"`
	DoubleClickForward bool     `json:"double-click-forward"`
	Cite               []string `json:"cite"`
}

// GeneratorPreCreate is the first page.
type GeneratorPreCreate struct {
	Cursor     string             `json:"cursor"`
	Background GeneratorArt       `json:"background"`
	Mask       GeneratorMask      `json:"mask"`
	Name       GeneratorNameField `json:"name"`
	// Outside is the text fields of a character made outside the campaign;
	// nil keeps the campaign's single name field in every mode.
	Outside   *GeneratorOutsideFields `json:"outside-campaign"`
	Heroes    []GeneratorHero         `json:"heroes"`
	HeroOrder []int                   `json:"hero-order"`
	HeroSound string                  `json:"hero-sound"`
	Levels    []GeneratorLevel        `json:"levels"`
	Back      GeneratorButton         `json:"back"`
	Forward   GeneratorButton         `json:"forward"`
	Sparkle   *GeneratorSparkle       `json:"sparkle"`
	Loops     []GeneratorLoop         `json:"loops"`
	Focus     []string                `json:"focus"`
	Keys      GeneratorKeys           `json:"keys"`
	Cite      []string                `json:"cite"`
}

// GeneratorOutsideFields moves the name field and adds the clan field under
// it.
type GeneratorOutsideFields struct {
	Name GeneratorFieldPlace `json:"name"`
	Clan *GeneratorNameField `json:"clan"`
	Cite []string            `json:"cite"`
}

// GeneratorFieldPlace is where a field, its text and its label stand.
type GeneratorFieldPlace struct {
	Rect     GeneratorRect  `json:"rect"`
	TextAt   GeneratorPoint `json:"text-at"`
	PromptAt GeneratorPoint `json:"prompt-at"`
	Cite     []string       `json:"cite"`
}

// Fields are the page's text fields in one mode: the name field, and the clan
// field where the mode has one.
func (p *GeneratorPreCreate) Fields(outside bool) (GeneratorNameField, *GeneratorNameField) {
	name := p.Name
	if !outside || p.Outside == nil {
		return name, nil
	}
	at := p.Outside.Name
	name.Rect, name.TextAt, name.Prompt.At = at.Rect, at.TextAt, at.PromptAt
	return name, p.Outside.Clan
}

// GeneratorPane is one detail-page picture drawn into a rectangle.
type GeneratorPane struct {
	Key   string         `json:"key"`
	Size  GeneratorPoint `json:"size"`
	Rect  GeneratorRect  `json:"rect"`
	Keyed bool           `json:"keyed"`
	Cite  []string       `json:"cite"`
}

// GeneratorLoader is the character page (R2-ENGINE-1844): the detail page's
// panels with the loader's board and column, the character rows in the
// column, the four counts on the board and the command captions' text rows.
// View limits finding a row from a point; zero means no limit.
type GeneratorLoader struct {
	Plate    GeneratorPane          `json:"plate"`
	Column   GeneratorPane          `json:"column"`
	List     GeneratorRect          `json:"list"`
	View     GeneratorRect          `json:"view"`
	Rows     int                    `json:"rows"`
	Pitch    int                    `json:"pitch"`
	RowInk   GeneratorInk           `json:"row-ink"`
	Selected GeneratorInk           `json:"selected-ink"`
	Level    uint8                  `json:"selected-level"` // darkens the selected row's ground
	Message  GeneratorRect          `json:"message"`
	Counts   [4]GeneratorLoaderLine `json:"counts"`
	LabelInk GeneratorInk           `json:"label-ink"`
	ValueInk GeneratorInk           `json:"value-ink"`
	// Commands are the main text rows of Accept, Delete, Rename and Cancel
	// on the detail page's four plaques; Labels those of the four counts.
	Commands [4]int `json:"commands"`
	Labels   [4]int `json:"labels"`
	// Arrows step the selected row up and down.
	Arrows [2]GeneratorArrow `json:"arrows"`
	Cite   []string          `json:"cite"`
}

// GeneratorArrow is one arrow of the character list: its picture under the
// pointer and its picture while held, both the size of its rectangle.
type GeneratorArrow struct {
	Hover string        `json:"hover"`
	Held  string        `json:"held"`
	Rect  GeneratorRect `json:"rect"`
	Cite  []string      `json:"cite"`
}

// GeneratorFaces are the two arrows on the figure's panel that choose the face
// of a new network character.
type GeneratorFaces struct {
	Previous GeneratorPane `json:"previous"`
	Next     GeneratorPane `json:"next"`
	Cite     []string      `json:"cite"`
}

// GeneratorLoaderLine is one count on the board: its label and its value,
// each centred in its rectangle.
type GeneratorLoaderLine struct {
	Label GeneratorRect `json:"label"`
	Value GeneratorRect `json:"value"`
	Cite  []string      `json:"cite"`
}

// GeneratorSkill is one skill cell of a class column.
type GeneratorSkill struct {
	Dir   string         `json:"dir"`
	Mask  int            `json:"mask"`
	At    GeneratorPoint `json:"at"`
	Sound string         `json:"sound"`
	Cite  []string       `json:"cite"`
}

// GeneratorClass is one class's skill column. Selectable is how many of its
// skills, from the first, are drawn, hit and cycled.
type GeneratorClass struct {
	Column     GeneratorArt     `json:"column"`
	Mask       GeneratorArt     `json:"mask"`
	Skills     []GeneratorSkill `json:"skills"`
	Selectable int              `json:"selectable"`
	// Tooltip is the first hover text slot of the class's skills; nil when
	// the game shows none over its skill pictures.
	Tooltip *int     `json:"tooltip"`
	Cite    []string `json:"cite"`
}

// GeneratorSkillStates are the file names of a skill cell's three pictures.
type GeneratorSkillStates struct {
	SelectedAtRest string `json:"selected-at-rest"`
	Hover          string `json:"hover"`
	Selected       string `json:"selected"`

	Cite []string `json:"cite"`
}

// GeneratorStatButtons are one direction's button pictures.
type GeneratorStatButtons struct {
	Rest     string   `json:"rest"`
	Hover    string   `json:"hover"`
	Down     string   `json:"down"`
	Unused   string   `json:"unused"`
	Disabled string   `json:"disabled"`
	Cite     []string `json:"cite"`
}

// GeneratorCost is the cumulative cost of a value v:
// trunc(Factor * Base^(v-1) + Round).
type GeneratorCost struct {
	Factor float64  `json:"factor"`
	Base   float64  `json:"base"`
	Round  float64  `json:"round"`
	Cite   []string `json:"cite"`
}

// GeneratorStats is the attribute block: boxes, buttons, inks, bounds,
// budget, cost and tooltips.
type GeneratorStats struct {
	Value        []GeneratorRect      `json:"value"`
	Plus         []GeneratorRect      `json:"plus"`
	Minus        []GeneratorRect      `json:"minus"`
	LabelLeft    int                  `json:"label-left"`
	Pool         GeneratorRect        `json:"pool"`
	ValueInk     GeneratorInk         `json:"value-ink"`
	PoolInk      GeneratorInk         `json:"pool-ink"`
	ButtonSize   GeneratorPoint       `json:"button-size"`
	MinusArt     GeneratorStatButtons `json:"minus-art"`
	PlusArt      GeneratorStatButtons `json:"plus-art"`
	ButtonDir    string               `json:"button-dir"`
	Sound        string               `json:"sound"`
	LabelTooltip int                  `json:"label-tooltip"`
	PoolTooltip  int                  `json:"pool-tooltip"`
	ValueLabel   int                  `json:"value-label"`
	Floor        int                  `json:"floor"`
	Ceiling      int                  `json:"ceiling"`
	Start        int                  `json:"start"`
	Budget       int                  `json:"budget"`
	Cost         GeneratorCost        `json:"cost"`
	Cite         []string             `json:"cite"`

	// ValueAt is where a value's text starts inside its box; nil centres it.
	ValueAt *GeneratorPoint `json:"value-at"`
	// ValueFont is the values' and the counter's font; nil draws them in the
	// text font.
	ValueFont *GeneratorFont `json:"value-font"`
	// ValueShadow is the ink of a shadow drawn one pixel right and down under
	// the values and the counter; nil draws none.
	ValueShadow *GeneratorInk `json:"value-shadow"`
	// PoolAt is the counter's centre x and top y; nil centres it in Pool.
	PoolAt *GeneratorPoint `json:"pool-at"`
}

// GeneratorCommand is one of Accept, Reset, Back and Restore: a plaque of
// the command panel. With Off and On it is an off/on pair; with On alone
// the picture draws over the panel body only while pressed. Keyed makes
// pure black transparent in both pictures. A press on it requests Sound.
type GeneratorCommand struct {
	Role  string         `json:"role"`
	Slot  int            `json:"slot"` // the main.txt line of the label; Restore names none
	Rect  GeneratorRect  `json:"rect"`
	Off   string         `json:"off"`
	On    string         `json:"on"`
	Size  GeneratorPoint `json:"size"`
	Keyed bool           `json:"keyed"`
	Sound string         `json:"sound"`
	Cite  []string       `json:"cite"`
}

// GeneratorReset is what Reset or Restore returns to for one install language:
// "template" values or every attribute's "start"; the skill is kept or set to
// the default.
type GeneratorReset struct {
	Language string   `json:"language"`
	Values   string   `json:"values"`
	Skill    string   `json:"skill"`
	Cite     []string `json:"cite"`
}

// GeneratorRepeat is the held attribute button repeat, in App ticks.
type GeneratorRepeat struct {
	DelayTicks    int      `json:"delay-ticks"`
	IntervalTicks int      `json:"interval-ticks"`
	Cite          []string `json:"cite"`
}

// GeneratorRefusals are the Accept refusals: the empty-name and
// reserved-name texts and the reserved names, compared case-folded.
type GeneratorRefusals struct {
	EmptySlot    *int     `json:"empty-slot"`
	ReservedSlot *int     `json:"reserved-slot"`
	Reserved     []string `json:"reserved"`
	Cite         []string `json:"cite"`
}

// GeneratorPreview places the hero figure and the text drawn when it is
// missing.
type GeneratorPreview struct {
	FigureOffset GeneratorPoint `json:"figure-offset"`
	MissingAt    GeneratorPoint `json:"missing-at"`
	Missing      string         `json:"missing"`
	MissingInk   GeneratorInk   `json:"missing-ink"`
	Cite         []string       `json:"cite"`
}

// GeneratorNavFrame is the frame drawn where the command panel's art is
// missing.
type GeneratorNavFrame struct {
	Fill GeneratorInk `json:"fill"`
	Edge GeneratorInk `json:"edge"`
	Cite []string     `json:"cite"`
}

// GeneratorDetail is the second page.
type GeneratorDetail struct {
	Cursor      string               `json:"cursor"`
	Plate       GeneratorPane        `json:"plate"`
	PlateSeam   *GeneratorPane       `json:"plate-seam"`
	Nav         GeneratorPane        `json:"nav"`
	NavSeam     *GeneratorPane       `json:"nav-seam"`
	NavFrame    GeneratorNavFrame    `json:"nav-frame"`
	Card        GeneratorPane        `json:"card"`
	CardSeam    *GeneratorPane       `json:"card-seam"`
	Doll        GeneratorPane        `json:"doll"`
	DollSeam    *GeneratorPane       `json:"doll-seam"`
	Faces       *GeneratorFaces      `json:"faces"`
	ColumnRect  GeneratorRect        `json:"column-rect"`
	SkillClip   GeneratorRect        `json:"skill-clip"`
	Classes     []GeneratorClass     `json:"classes"`
	SkillStates GeneratorSkillStates `json:"skill-states"`
	Stats       GeneratorStats       `json:"stats"`
	Commands    []GeneratorCommand   `json:"commands"`
	CommandInk  GeneratorInk         `json:"command-ink"`
	// Message is the strip a refused or failed Accept writes its line in;
	// nil when the page has none.
	Message *GeneratorRect   `json:"message"`
	Preview GeneratorPreview `json:"preview"`
	Focus   []string         `json:"focus"`
	Keys    GeneratorKeys    `json:"keys"`
	Repeat  *GeneratorRepeat `json:"repeat"`
	Reset   []GeneratorReset `json:"reset"`
	// Restore is the rule of the Restore command; a description with no
	// Restore command names none.
	Restore      []GeneratorReset  `json:"restore"`
	Refusals     GeneratorRefusals `json:"refusals"`
	DefaultSkill *int              `json:"default-skill"`
	Cite         []string          `json:"cite"`

	// CardOffset moves the statistics card's canvas right of Card's origin,
	// as TownCharacterView.CardOffset does.
	CardOffset GeneratorPoint `json:"card-offset"`
	// CardShadow, when set, is the shadow of every text of the statistics
	// cards built through ChargenPresentation.CardView.
	CardShadow *GeneratorShadow `json:"card-shadow"`
	// CommandHoverInk, when set, replaces the hovered caption's ink;
	// CommandSink, when set, is how far a held caption moves.
	CommandHoverInk *GeneratorInk   `json:"command-hover-ink"`
	CommandSink     *GeneratorPoint `json:"command-sink"`
}

// GeneratorShadow is a text's flat shadow: its ink and its offset.
type GeneratorShadow struct {
	Ink  GeneratorInk   `json:"ink"`
	At   GeneratorPoint `json:"at"`
	Cite []string       `json:"cite"`
}

// GeneratorHover is how the game's hover help draws in the one hover box
// (widgethover.go): in the generator's text font ("text"), in Ink over
// Shadow one pixel right and down, and with Lines "authored", every '#' line
// as written, blank lines kept and none wrapped.
type GeneratorHover struct {
	Font   string        `json:"font"`
	Ink    GeneratorInk  `json:"ink"`
	Shadow *GeneratorInk `json:"shadow"`
	Lines  string        `json:"lines"`
	Cite   []string      `json:"cite"`
}

// style is the hover box style the description names.
func (h *GeneratorHover) style() *hoverStyle {
	if h == nil {
		return nil
	}
	var shadow *color.RGBA
	if h.Shadow != nil {
		c := h.Shadow.RGBA()
		shadow = &c
	}
	return hoverGameStyle(h.Ink.RGBA(), shadow, h.Lines == "authored")
}

// GeneratorTipCycles are both pages' highlight cycles while their tip shows.
// The pre-create cycle's targets are mask bytes per tip step, one step per
// pre-create tip row of the game's tip table; the detail cycle walks the
// selectable skills.
type GeneratorTipCycles struct {
	PreCreateCycle [][]int  `json:"pre-create-cycle"`
	HoverWaitMS    int      `json:"hover-wait-ms"`
	StepGapMS      int      `json:"step-gap-ms"`
	Cite           []string `json:"cite"`
}

// The builder's control slots. A description fills each one; the counts are
// the builder's limits, not a game's.
const (
	generatorHeroes   = int(chargenChoice3-chargenChoice0) + 1
	generatorLevels   = int(chargenLevel2-chargenLevel0) + 1
	generatorSkills   = int(chargenSkill4-chargenSkill0) + 1
	generatorStats    = int(chargenStatPlus3-chargenStatPlus0) + 1
	generatorClasses  = 2
	generatorCommands = 3
	// generatorCommandsMax is the commands a description may list: the three
	// every page has and the optional Restore after them.
	generatorCommandsMax = 4
)

// The command roles, in the order a description lists them.
var generatorCommandRoles = [generatorCommandsMax]string{"play", "reset", "back", "restore"}

// DecodeGenerator reads one description strictly: an unknown field, a
// trailing value or a failed check is an error naming the description.
func DecodeGenerator(data []byte) (*GeneratorDescription, error) {
	d, rest, err := strictjson.Decode[GeneratorDescription](data, "generator description", strictjson.More)
	if err != nil {
		return nil, err
	}
	if rest != nil {
		return nil, fmt.Errorf("generator description %s: trailing data", d.Generator)
	}
	if err := d.validate(); err != nil {
		return nil, fmt.Errorf("generator description %s: %w", d.Generator, err)
	}
	return d, nil
}

func (d *GeneratorDescription) validate() error {
	p, t := &d.PreCreate, &d.Detail
	switch {
	case d.Generator == "":
		return fmt.Errorf("no name")
	case d.Page.Size[0] <= 0 || d.Page.Size[1] <= 0:
		return fmt.Errorf("page size %v", d.Page.Size)
	case len(p.Heroes) != generatorHeroes:
		return fmt.Errorf("%d heroes, want %d", len(p.Heroes), generatorHeroes)
	case len(p.Levels) != generatorLevels:
		return fmt.Errorf("%d levels, want %d", len(p.Levels), generatorLevels)
	case len(t.Classes) != generatorClasses:
		return fmt.Errorf("%d classes, want %d", len(t.Classes), generatorClasses)
	case len(t.Stats.Value) != generatorStats || len(t.Stats.Plus) != generatorStats || len(t.Stats.Minus) != generatorStats:
		return fmt.Errorf("attribute boxes are not %d each", generatorStats)
	case len(t.Commands) != generatorCommands && len(t.Commands) != generatorCommandsMax:
		return fmt.Errorf("%d commands, want %d or %d", len(t.Commands), generatorCommands, generatorCommandsMax)
	case len(d.TipCycles.PreCreateCycle) != len(PreCreateTipEvents):
		return fmt.Errorf("%d pre-create cycle steps for %d tip steps", len(d.TipCycles.PreCreateCycle), len(PreCreateTipEvents))
	case p.Name.Cap <= 0 || p.Name.CaretMS <= 0:
		return fmt.Errorf("name cap %d, caret %d ms", p.Name.Cap, p.Name.CaretMS)
	}
	if err := checkOrder(p.HeroOrder, generatorHeroes); err != nil {
		return fmt.Errorf("hero order: %w", err)
	}
	for i, h := range p.Heroes {
		if h.Neighbour != nil && (*h.Neighbour < 0 || *h.Neighbour >= generatorHeroes || *h.Neighbour == i) {
			return fmt.Errorf("hero %d: neighbour %d", i, *h.Neighbour)
		}
		if len(h.Art) == 0 {
			return fmt.Errorf("hero %d: no art", i)
		}
	}
	for i, l := range p.Levels {
		if len(l.Art) == 0 {
			return fmt.Errorf("level %d: no art", i)
		}
	}
	for i, c := range t.Classes {
		if len(c.Skills) != generatorSkills || c.Selectable < 1 || c.Selectable > generatorSkills {
			return fmt.Errorf("class %d: %d skills, %d selectable", i, len(c.Skills), c.Selectable)
		}
	}
	for i, c := range t.Commands {
		if c.Role != generatorCommandRoles[i] {
			return fmt.Errorf("command %d is %q, want %q", i, c.Role, generatorCommandRoles[i])
		}
		if c.On == "" {
			return fmt.Errorf("command %s has no on picture", c.Role)
		}
		for j, o := range t.Commands[:i] {
			if c.Rect.Rectangle().Overlaps(o.Rect.Rectangle()) {
				return fmt.Errorf("command %s overlaps command %d", c.Role, j)
			}
		}
	}
	for _, k := range []GeneratorKeys{p.Keys, t.Keys} {
		if !oneOf(k.Enter, "focused", "forward", "play") || !oneOf(k.Escape, "leave", "back", "none") || !oneOf(k.Typing, "focused", "always") {
			return fmt.Errorf("keys %q/%q/%q", k.Enter, k.Escape, k.Typing)
		}
	}
	if !oneOf(p.Name.Prompt.Align, "left", "right") {
		return fmt.Errorf("prompt alignment %q", p.Name.Prompt.Align)
	}
	if _, c := p.Fields(true); c != nil {
		if !oneOf(c.Prompt.Align, "left", "right") {
			return fmt.Errorf("clan prompt alignment %q", c.Prompt.Align)
		}
		if c.Cap <= 0 || c.CaretMS <= 0 {
			return fmt.Errorf("clan cap %d, caret %d ms", c.Cap, c.CaretMS)
		}
	}
	if !oneOf(d.Words.TipFont, "text", "install") {
		return fmt.Errorf("tip font %q", d.Words.TipFont)
	}
	if h := d.Hover; h != nil && (h.Font != "text" || !oneOf(h.Lines, "authored", "wrapped")) {
		return fmt.Errorf("hover font %q, lines %q", h.Font, h.Lines)
	}
	if len(t.Reset) == 0 {
		return fmt.Errorf("no reset rule")
	}
	if (len(t.Restore) != 0) != (len(t.Commands) == generatorCommandsMax) {
		return fmt.Errorf("%d restore rules for %d commands", len(t.Restore), len(t.Commands))
	}
	for _, r := range append(append([]GeneratorReset(nil), t.Reset...), t.Restore...) {
		if !oneOf(r.Values, "template", "start") || !oneOf(r.Skill, "keep", "default", "preset") {
			return fmt.Errorf("reset %q/%q", r.Values, r.Skill)
		}
	}
	for _, f := range [][]string{p.Focus, t.Focus} {
		for _, name := range f {
			if _, ok := generatorControlNamed(name); !ok {
				return fmt.Errorf("focus names %q", name)
			}
		}
	}
	if s := p.Sparkle; s != nil {
		if s.StepMS <= 0 || len(s.Within) == 0 {
			return fmt.Errorf("sparkle step %d ms, %d controls", s.StepMS, len(s.Within))
		}
		for _, name := range s.Within {
			if _, ok := generatorControlNamed(name); !ok {
				return fmt.Errorf("sparkle names %q", name)
			}
		}
	}
	for _, l := range p.Loops {
		if l.Count <= 0 || l.PeriodMS <= 0 {
			return fmt.Errorf("loop %s: %d members, %d ms", l.Key, l.Count, l.PeriodMS)
		}
	}
	return nil
}

func checkOrder(order []int, n int) error {
	if len(order) != n {
		return fmt.Errorf("%d entries, want %d", len(order), n)
	}
	seen := make([]bool, n)
	for _, i := range order {
		if i < 0 || i >= n || seen[i] {
			return fmt.Errorf("entry %d", i)
		}
		seen[i] = true
	}
	return nil
}

func oneOf(s string, options ...string) bool {
	for _, o := range options {
		if s == o {
			return true
		}
	}
	return false
}

// generatorControlNamed is the control a description names: "name", "back",
// "forward", "hero/i", "level/i", "skill/i", "minus/i", "plus/i", "reset",
// "restore" or "play".
func generatorControlNamed(name string) (chargenControl, bool) {
	switch name {
	case "name":
		return chargenName, true
	case "clan":
		return chargenClan, true
	case "back":
		return chargenBack, true
	case "forward":
		return chargenForward, true
	case "reset":
		return chargenReset, true
	case "restore":
		return chargenRestore, true
	case "play":
		return chargenPlay, true
	}
	kind, number, found := strings.Cut(name, "/")
	i, err := strconv.Atoi(number)
	if !found || err != nil {
		return chargenNone, false
	}
	for _, k := range []struct {
		kind  string
		first chargenControl
		count int
	}{{"hero", chargenChoice0, generatorHeroes}, {"level", chargenLevel0, generatorLevels}, {"skill", chargenSkill0, generatorSkills},
		{"minus", chargenStatMinus0, generatorStats}, {"plus", chargenStatPlus0, generatorStats}} {
		if k.kind == kind && i >= 0 && i < k.count {
			return k.first + chargenControl(i), true
		}
	}
	return chargenNone, false
}

// ms is a description's millisecond count as a duration.
func ms(n int) time.Duration { return time.Duration(n) * time.Millisecond }

// ResetFor is the reset rule for an install language: the rule naming it, else
// the rule naming no language.
func (d *GeneratorDetail) ResetFor(language string) GeneratorReset {
	return ruleFor(d.Reset, language)
}

// RestoreFor is the Restore rule for an install language, chosen as ResetFor
// chooses; it is empty for a description with no Restore command.
func (d *GeneratorDetail) RestoreFor(language string) GeneratorReset {
	return ruleFor(d.Restore, language)
}

func ruleFor(rules []GeneratorReset, language string) GeneratorReset {
	var fallback GeneratorReset
	for _, r := range rules {
		if r.Language == language {
			return r
		}
		if r.Language == "" {
			fallback = r
		}
	}
	return fallback
}
