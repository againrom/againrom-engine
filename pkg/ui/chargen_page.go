package ui

import (
	"cmp"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"slices"
	"time"

	"againrom/pkg/render/text"
)

// ChargenPresentation is all immutable artwork and wording resolved from one
// install, with the description it was resolved from. UI receives pixels and
// bytes only; it never opens an archive.
type ChargenPresentation struct {
	// Layout is the generator description every coordinate, mask byte,
	// timing, key and text slot of both pages is read from.
	Layout     *GeneratorDescription
	Background image.Image
	PreMask    *image.Paletted
	Amulet     image.Image
	Forward    image.Image
	Plate      image.Image
	// LoaderPlate and LoaderColumn are the character page's board and
	// column; nil where the description has no loader.
	LoaderPlate, LoaderColumn image.Image
	// LoaderArrows are its up and down arrows, under the pointer and held;
	// FaceArrows the previous and next face of the detail page.
	LoaderArrows [2][2]image.Image
	FaceArrows   [2]image.Image
	// Choices and Levels hold each hero's and level's state art, in the
	// order the description lists it.
	Choices     [4][3]image.Image
	Levels      [3][3]image.Image
	Sparkles    []*image.RGBA
	Loops       [][]image.Image
	Columns     [2]image.Image
	ColumnMask  [2]*image.Paletted
	Skills      [generatorClasses][generatorSkills][3]image.Image
	StatButtons [2][statArtStates]image.Image // minus/plus × rest, hover, down, unused, disabled
	// NavArt is the command panel's background and NavButtons are Accept,
	// Reset, Back and Restore, off and on.
	NavArt         image.Image
	NavButtons     [generatorCommandsMax][2]image.Image
	NavSeam        image.Image
	PlateSeam      image.Image
	DollPane       TownPane
	CardSeam       image.Image
	CardBackground *image.RGBA
	Font           *text.Font
	// ValueFont draws the four statistic values. Nil falls back to Font.
	ValueFont *text.Font
	// NameFont draws the pre-create prompt and name. Nil falls back to Font.
	NameFont *text.Font
	// TipFont is the install's font, which the tip panels draw in when the
	// description's panel font is "install".
	TipFont *text.Font
}

type chargenControl uint8

const (
	chargenNone chargenControl = iota
	chargenName
	chargenClan
	chargenChoice0
	chargenChoice1
	chargenChoice2
	chargenChoice3
	chargenBack
	chargenForward
	chargenSkill0
	chargenSkill1
	chargenSkill2
	chargenSkill3
	chargenSkill4
	chargenStatMinus0
	chargenStatMinus1
	chargenStatMinus2
	chargenStatMinus3
	chargenStatPlus0
	chargenStatPlus1
	chargenStatPlus2
	chargenStatPlus3
	chargenReset
	chargenPlay
	chargenLevel0
	chargenLevel1
	chargenLevel2
	chargenRestore
	chargenFacePrevious
	chargenFaceNext
)

// art is the presentation the model draws from, or nil.
func (c *Chargen) art() *ChargenPresentation {
	if c == nil || c.setup.PreCreate == nil {
		return nil
	}
	return c.setup.PreCreate.Art
}

// layout is the generator description, or nil for a setup without one.
func (c *Chargen) layout() *GeneratorDescription {
	if p := c.art(); p != nil {
		return p.Layout
	}
	return nil
}

// pageBounds is the frame both pages compose in.
func (l *GeneratorDescription) pageBounds() image.Rectangle {
	if l == nil {
		return image.Rectangle{}
	}
	return image.Rectangle{Max: l.Page.Size.Pt()}
}

// newPage is a frame filled with the page backdrop.
func newPage(l *GeneratorDescription) *image.RGBA {
	dst := image.NewRGBA(l.pageBounds())
	if l != nil {
		draw.Draw(dst, dst.Bounds(), &image.Uniform{C: l.Page.Backdrop.RGBA()}, image.Point{}, draw.Src)
	}
	return dst
}

// generatorState is one control's state as its state art reads it.
type generatorState struct{ selected, hovered, neighbourHovered, neighbourSelected bool }

func stateMatches(want *bool, got bool) bool { return want == nil || *want == got }

func (w GeneratorWhen) holds(s generatorState) bool {
	return stateMatches(w.Selected, s.selected) && stateMatches(w.Hovered, s.hovered) &&
		stateMatches(w.NeighbourHovered, s.neighbourHovered) && stateMatches(w.NeighbourSelected, s.neighbourSelected)
}

// drawStateArt draws the first state picture whose condition holds.
func drawStateArt(dst *image.RGBA, arts []GeneratorStateArt, pics [3]image.Image, s generatorState) {
	for k, a := range arts {
		if k >= len(pics) {
			return
		}
		if a.When.holds(s) {
			drawPicture(dst, pics[k], a.At.Pt(), dst.Bounds(), pictureKeyBlack)
			return
		}
	}
}

// focusControl is the showing page's control the keyboard focus names.
func (c *Chargen) focusControl() chargenControl {
	if focus := c.page().focus; c.focus >= 0 && c.focus < len(focus) {
		id, _ := generatorControlNamed(focus[c.focus])
		return id
	}
	return chargenNone
}

// focusIndex is the focus position of a control on the showing page, or -1.
func (c *Chargen) focusIndex(id chargenControl) int {
	return slices.IndexFunc(c.page().focus, func(name string) bool {
		got, _ := generatorControlNamed(name)
		return got == id
	})
}

// heroState is hero i's state: chosen, under the pointer or the keyboard
// focus, and the same two facts of the hero beside it.
func (c *Chargen) heroState(i int, hover chargenControl) generatorState {
	focus := c.focusControl()
	id := chargenChoice0 + chargenControl(i)
	s := generatorState{selected: c.preChoice == i, hovered: hover == id || focus == id}
	if l := c.layout(); l != nil && i < len(l.PreCreate.Heroes) {
		if n := l.PreCreate.Heroes[i].Neighbour; n != nil {
			nid := chargenChoice0 + chargenControl(*n)
			s.neighbourHovered, s.neighbourSelected = hover == nid || focus == nid, c.preChoice == *n
		}
	}
	return s
}

func (c *Chargen) levelState(i int, hover chargenControl) generatorState {
	id := chargenLevel0 + chargenControl(i)
	return generatorState{selected: c.preLevel == i, hovered: hover == id || c.focusControl() == id}
}

// drawLevels draws the three difficulty controls. A Disabled one draws none
// of its state art: the background already holds each at rest, and the
// generator art has no disabled picture, so the control's own pixels (the
// mask bytes it owns, else its art rectangle) take remapDisabled.
func (c *Chargen) drawLevels(dst *image.RGBA, hover chargenControl) {
	l, p, rows := c.layout(), c.art(), preControlLayout(c)
	for i, lv := range l.PreCreate.Levels {
		row := rows.row(int(chargenLevel0) + i)
		if !row.Disabled {
			drawStateArt(dst, lv.Art, p.Levels[i], c.levelState(i, hover))
			continue
		}
		if m := p.PreMask; m != nil {
			remapDisabledOwned(dst, m.Bounds(), func(x, y int) bool { return int(m.ColorIndexAt(x, y)) == lv.Mask })
		} else {
			remapDisabled(dst, row.rect)
		}
	}
}

// preControlRegion is a pre-create control's own rectangle: the name field,
// and the regions that clip Back's and Forward's art.
func preControlRegion(l *GeneratorDescription, id chargenControl) image.Rectangle {
	if l == nil {
		return image.Rectangle{}
	}
	p := &l.PreCreate
	switch id {
	case chargenName:
		return p.Name.Rect.Rectangle()
	case chargenClan:
		if p.Clan != nil {
			return p.Clan.Rect.Rectangle()
		}
	case chargenBack:
		if p.Back.Region != nil {
			return p.Back.Region.Rectangle()
		}
	case chargenForward:
		if p.Forward.Region != nil {
			return p.Forward.Region.Rectangle()
		}
	}
	return image.Rectangle{}
}

// preHoverRegion is the mask byte of the control under the pointer, -1 when
// none.
func (c *Chargen) preHoverRegion(hover chargenControl) int {
	l := c.layout()
	if l == nil {
		return -1
	}
	p := &l.PreCreate
	switch {
	case hover >= chargenChoice0 && hover <= chargenChoice3:
		return p.Heroes[hover-chargenChoice0].Mask
	case hover >= chargenLevel0 && hover <= chargenLevel2:
		return p.Levels[hover-chargenLevel0].Mask
	case hover == chargenBack:
		return p.Back.Mask
	case hover == chargenForward:
		return p.Forward.Mask
	}
	return -1
}

// composePreCreateCycle draws the guided cycle's lit target. A lit hero or
// level draws as hovered, with its selection read only while the keyboard
// focus is elsewhere; a lit hero's neighbour draws as beside a hovered hero.
// A lit Back or Forward draws its art.
func composePreCreateCycle(dst *image.RGBA, c *Chargen, p *ChargenPresentation) {
	l, k := c.layout(), c.cycleDraw
	if l == nil || k < 0 || c.preStep < 0 || c.preStep >= len(l.TipCycles.PreCreateCycle) || k >= len(l.TipCycles.PreCreateCycle[c.preStep]) {
		return
	}
	id := preMaskControl(l, uint8(l.TipCycles.PreCreateCycle[c.preStep][k]))
	focus := c.focusControl()
	switch {
	case id >= chargenChoice0 && id <= chargenChoice3:
		i := int(id - chargenChoice0)
		s := c.heroState(i, chargenNone)
		s.selected, s.hovered = s.selected && focus != id, true
		drawStateArt(dst, l.PreCreate.Heroes[i].Art, p.Choices[i], s)
		if n := l.PreCreate.Heroes[i].Neighbour; n != nil {
			ns := c.heroState(*n, chargenNone)
			ns.neighbourHovered = true
			drawStateArt(dst, l.PreCreate.Heroes[*n].Art, p.Choices[*n], ns)
		}
	case id >= chargenLevel0 && id <= chargenLevel2 && !preControlLayout(c).disabled(int(id)):
		i := int(id - chargenLevel0)
		s := c.levelState(i, chargenNone)
		s.selected, s.hovered = s.selected && focus != id, true
		drawStateArt(dst, l.PreCreate.Levels[i].Art, p.Levels[i], s)
	case id == chargenBack:
		drawPicture(dst, p.Amulet, l.PreCreate.Back.Art.At.Pt(), dst.Bounds(), pictureKeyBlack)
	case id == chargenForward:
		drawPicture(dst, p.Forward, l.PreCreate.Forward.Art.At.Pt(), dst.Bounds(), pictureKeyBlack)
	}
}

// columnClass is the class whose column the detail page shows.
func (c *Chargen) columnClass() int {
	if c != nil && len(c.choiceIndex) > 1 && c.choiceIndex[1] != 0 {
		return 1
	}
	return 0
}

// selectableSkills is how many of the showing class's skills are drawn, hit
// and cycled.
func (c *Chargen) selectableSkills() int {
	l := c.layout()
	if l == nil {
		return generatorSkills
	}
	return l.Detail.Classes[c.columnClass()].Selectable
}

// detailedHitOrder is the order the detail page tests rectangles in.
var detailedHitOrder = func() []chargenControl {
	var out []chargenControl
	for i := 0; i < generatorSkills; i++ {
		out = append(out, chargenSkill0+chargenControl(i))
	}
	for i := 0; i < generatorStats; i++ {
		out = append(out, chargenStatMinus0+chargenControl(i), chargenStatPlus0+chargenControl(i))
	}
	return append(out, chargenBack, chargenReset, chargenRestore, chargenPlay, chargenFacePrevious, chargenFaceNext)
}()

func detailedControlRegion(l *GeneratorDescription, id chargenControl) image.Rectangle {
	if l == nil {
		return image.Rectangle{}
	}
	s := &l.Detail.Stats
	switch {
	case id >= chargenStatMinus0 && id <= chargenStatMinus3:
		return s.Minus[id-chargenStatMinus0].Rectangle()
	case id >= chargenStatPlus0 && id <= chargenStatPlus3:
		return s.Plus[id-chargenStatPlus0].Rectangle()
	case id == chargenPlay, id == chargenReset, id == chargenBack, id == chargenRestore:
		for _, cmd := range l.Detail.Commands {
			if role, _ := generatorControlNamed(cmd.Role); role == id {
				return cmd.Rect.Rectangle()
			}
		}
	case id == chargenFacePrevious && l.Detail.Faces != nil:
		return l.Detail.Faces.Previous.Rect.Rectangle()
	case id == chargenFaceNext && l.Detail.Faces != nil:
		return l.Detail.Faces.Next.Rect.Rectangle()
	}
	return image.Rectangle{}
}

// detailedControlRect is a control's rectangle; a skill's is its source patch
// at its own origin in the column. The face arrows stand where the hero has
// faces to choose from.
func detailedControlRect(c *Chargen, id chargenControl) image.Rectangle {
	l := c.layout()
	if (id == chargenFacePrevious || id == chargenFaceNext) && len(c.faces()) == 0 {
		return image.Rectangle{}
	}
	r := detailedControlRegion(l, id)
	if id < chargenSkill0 || id > chargenSkill4 || l == nil || c.art() == nil {
		return r
	}
	class, skill := c.columnClass(), int(id-chargenSkill0)
	if skill >= c.selectableSkills() {
		return image.Rectangle{}
	}
	pic := c.art().Skills[class][skill][0]
	if pic == nil {
		return image.Rectangle{}
	}
	at := l.Detail.Classes[class].Skills[skill].At.Pt().Add(l.Detail.ColumnRect.Rectangle().Min)
	return pic.Bounds().Add(at)
}

func detailedControlAt(c *Chargen, p image.Point) chargenControl {
	id, _ := detailedHit(c, p)
	return id
}

// detailedHit is the detail page's control under p and whether p stands on
// the skill panel's mask.
func detailedHit(c *Chargen, p image.Point) (id chargenControl, inPanel bool) {
	hasMask := false
	if l, art := c.layout(), c.art(); l != nil && art != nil {
		class := c.columnClass()
		column := l.Detail.ColumnRect.Rectangle()
		if mask := art.ColumnMask[class]; mask != nil && p.In(column) {
			hasMask = true
			code := mask.ColorIndexAt(p.X-column.Min.X, p.Y-column.Min.Y)
			for skill, s := range l.Detail.Classes[class].Skills[:c.selectableSkills()] {
				if int(code) == s.Mask {
					return chargenSkill0 + chargenControl(skill), true
				}
			}
		}
	}
	if r, ok := detailedControlLayout(c, hasMask).hit(p); ok {
		return chargenControl(r.id), hasMask
	}
	return chargenNone, hasMask
}

// detailedControlLayout is the detail page's controls in detailedHitOrder;
// when the column mask answers the skills, the skills have no row.
func detailedControlLayout(c *Chargen, hasMask bool) controlLayout {
	rows := make(controlLayout, 0, len(detailedHitOrder))
	for _, id := range detailedHitOrder {
		if hasMask && id >= chargenSkill0 && id <= chargenSkill4 {
			continue
		}
		rows = append(rows, controlRow{id: int(id), rect: detailedControlRect(c, id)})
	}
	return rows
}

// preControlLayout is the pre-create page's controls, built from its layout
// and art: a level, a hero and the forward arrow are their pictures' extents,
// every other control its layout region. A picture a setup lacks leaves an
// empty row, and a setup with no layout or art empty rows. A setup that locks
// the difficulty sets its three level controls Disabled on the pre-create
// page.
func preControlLayout(c *Chargen) controlLayout {
	if c == nil {
		return nil
	}
	l, p := c.layout(), c.art()
	locked := c.stage == PreCreateStage && c.setup.DifficultyLocked
	rows := make(controlLayout, 0, int(chargenRestore))
	for id := chargenName; id <= chargenRestore; id++ {
		var r image.Rectangle
		levels := id >= chargenLevel0 && id <= chargenLevel2
		switch {
		case l == nil || p == nil:
		case levels:
			i := int(id - chargenLevel0)
			if pic := p.Levels[i][0]; pic != nil {
				r = pic.Bounds().Add(l.PreCreate.Levels[i].Art[0].At.Pt())
			}
		case id >= chargenChoice0 && id <= chargenChoice3:
			i := int(id - chargenChoice0)
			if pic := p.Choices[i][0]; pic != nil {
				r = pic.Bounds().Add(l.PreCreate.Heroes[i].Art[0].At.Pt())
			}
		case id == chargenForward:
			if p.Forward != nil {
				r = p.Forward.Bounds().Add(l.PreCreate.Forward.Art.At.Pt()).Intersect(preControlRegion(l, id))
			}
		default:
			r = preControlRegion(l, id)
		}
		rows = append(rows, controlRow{id: int(id), rect: r, Disabled: levels && locked})
	}
	return rows
}

// preControlRect is control id's row of the page.
func preControlRect(c *Chargen, id chargenControl) image.Rectangle {
	return preControlLayout(c).rect(int(id))
}

// preControlAt is the pre-create hit-test. The name field is its own child;
// every other control is the mask byte under the point. A setup without a
// mask falls back to the art rectangles.
func preControlAt(c *Chargen, p image.Point) chargenControl {
	l, rows := c.layout(), preControlLayout(c)
	if rows.holds(int(chargenName), p) {
		return chargenName
	}
	if rows.holds(int(chargenClan), p) {
		return chargenClan
	}
	if art := c.art(); art != nil && art.PreMask != nil {
		if !p.In(art.PreMask.Bounds()) {
			return chargenNone
		}
		id := preMaskControl(l, art.PreMask.ColorIndexAt(p.X, p.Y))
		if rows.disabled(int(id)) {
			return chargenNone
		}
		return id
	}
	for id := chargenLevel0; id <= chargenLevel2; id++ {
		if rows.holds(int(id), p) {
			return id
		}
	}
	for id := chargenChoice0; id <= chargenForward; id++ {
		if rows.holds(int(id), p) {
			return id
		}
	}
	return chargenNone
}

// preMaskControl maps a mask byte to its control. A byte no control names is
// inert.
func preMaskControl(l *GeneratorDescription, code uint8) chargenControl {
	if l == nil {
		return chargenNone
	}
	p := &l.PreCreate
	for i, lv := range p.Levels {
		if lv.Mask == int(code) {
			return chargenLevel0 + chargenControl(i)
		}
	}
	switch int(code) {
	case p.Back.Mask:
		return chargenBack
	case p.Forward.Mask:
		return chargenForward
	}
	for i, h := range p.Heroes {
		if h.Mask == int(code) {
			return chargenChoice0 + chargenControl(i)
		}
	}
	return chargenNone
}

// PreCreateControlAt names the live pre-create control p lands on, and
// reports whether it landed on one. Tools that measure coverage per control
// read it.
func PreCreateControlAt(c *Chargen, p image.Point) (string, bool) {
	return chargenControlName(preControlAt(c, p))
}

// DetailedControlAt names the live detail-page control p lands on, and
// reports whether it landed on one, on PreCreateControlAt's terms.
func DetailedControlAt(c *Chargen, p image.Point) (string, bool) {
	return chargenControlName(detailedControlAt(c, p))
}

// chargenControlName is a control's name for the coverage tools.
func chargenControlName(id chargenControl) (string, bool) {
	switch {
	case id == chargenNone:
		return "", false
	case id == chargenName:
		return "name", true
	case id == chargenClan:
		return "clan", true
	case id == chargenBack:
		return "back", true
	case id == chargenForward:
		return "forward", true
	case id == chargenReset:
		return "reset", true
	case id == chargenPlay:
		return "play", true
	case id == chargenRestore:
		return "restore", true
	case id == chargenFacePrevious:
		return "previous face", true
	case id == chargenFaceNext:
		return "next face", true
	case id >= chargenLevel0 && id <= chargenLevel2:
		return fmt.Sprintf("difficulty %d", int(id-chargenLevel0)+1), true
	case id >= chargenChoice0 && id <= chargenChoice3:
		return fmt.Sprintf("choice %d", int(id-chargenChoice0)), true
	case id >= chargenSkill0 && id <= chargenSkill4:
		return fmt.Sprintf("skill %d", int(id-chargenSkill0)), true
	case id >= chargenStatMinus0 && id <= chargenStatMinus3:
		return fmt.Sprintf("lower %d", int(id-chargenStatMinus0)), true
	case id >= chargenStatPlus0 && id <= chargenStatPlus3:
		return fmt.Sprintf("raise %d", int(id-chargenStatPlus0)), true
	}
	return fmt.Sprintf("control %d", int(id)), true
}

// ComposeChargenFrame composes c's current stage with no hover or press
// state, for the install-gated release witnesses in pkg/game.
func ComposeChargenFrame(c *Chargen) *image.RGBA {
	return composeChargenPage(c, chargenNone, chargenNone)
}

// ChargenDetailedNavLabelRects returns the rectangles the detailed page draws
// a command label into, in Back, Reset, Play order and then Restore when the
// description lists it. Meaningful only once c has reached DetailedStage.
func ChargenDetailedNavLabelRects(c *Chargen) []image.Rectangle {
	out := []image.Rectangle{
		detailedControlRect(c, chargenBack),
		detailedControlRect(c, chargenReset),
		detailedControlRect(c, chargenPlay),
	}
	if l := c.layout(); l != nil && len(l.Detail.Commands) == generatorCommandsMax {
		out = append(out, detailedControlRect(c, chargenRestore))
	}
	return out
}

// promptOrigin is where a pre-create prompt's first cell draws: its own
// origin left-aligned, or its width before the origin right-aligned.
func promptOrigin(p *GeneratorPrompt, font *text.Font, prompt string) image.Point {
	at := p.At.Pt()
	if p.Align == "right" && font != nil {
		w, _ := font.Measure(prompt)
		at.X -= w
	}
	return at
}

// composeChargenPage produces the showing page's frame: the backdrop, the
// page's own picture and the tip panel.
func composeChargenPage(c *Chargen, hover, pressed chargenControl, tipState ...TipPanelView) *image.RGBA {
	l := c.layout()
	dst := newPage(l)
	if l == nil {
		return dst
	}
	c.page().draw(c, dst, hover, pressed)
	v := c.TipPanel()
	if len(tipState) != 0 {
		v = tipState[0]
	}
	ComposeTipPanel(dst, v)
	return dst
}

// drawPreCreatePage draws the pre-create page. Source images are copied at
// native pixels and clipped to their declared control regions.
func (c *Chargen) drawPreCreatePage(dst *image.RGBA, hover, pressed chargenControl) {
	l, p := c.layout(), c.art()
	pre := &l.PreCreate
	drawPicture(dst, p.Background, pre.Background.At.Pt(), dst.Bounds(), pictureSrc)
	c.paintLoops(dst)
	c.drawLevels(dst, hover)
	for _, i := range pre.HeroOrder {
		drawStateArt(dst, pre.Heroes[i].Art, p.Choices[i], c.heroState(i, hover))
	}
	focus := c.focusControl()
	active := func(id chargenControl) bool { return hover == id || pressed == id || focus == id }
	if active(chargenBack) {
		drawPicture(dst, p.Amulet, pre.Back.Art.At.Pt(), dst.Bounds(), pictureKeyBlack)
	}
	if active(chargenForward) {
		drawPicture(dst, p.Forward, pre.Forward.Art.At.Pt(), dst.Bounds(), pictureKeyBlack)
	}
	composePreCreateCycle(dst, c, p)
	font := p.NameFont
	if font == nil {
		font = p.Font
	}
	if font != nil {
		put := font.Draw
		if pre.Name.Over {
			put = font.DrawOver
		}
		focused := c.clanFieldFocused()
		drawField := func(prompt *GeneratorPrompt, promptText string, field *GeneratorNameField, value string, isFocused bool) {
			promptAt := promptOrigin(prompt, font, promptText)
			put(dst, promptText, promptAt.X, promptAt.Y, prompt.Ink.RGBA())
			at := field.TextAt.Pt()
			edit := editField{Rect: dst.Bounds(), Focus: isFocused, Phase: c.CaretVisible(), Look: &editLook{Plain: true, Tail: "|", At: &at}}
			drawEditField(dst, edit, func(at image.Point) {
				put(dst, edit.Shown(value), at.X, at.Y, field.Ink.RGBA())
			})
		}
		drawField(&pre.Name.Prompt, c.setup.PreCreate.Prompt, &pre.Name, c.NameText(), !focused)
		if pre.Clan != nil {
			drawField(&pre.Clan.Prompt, c.setup.PreCreate.ClanPrompt, pre.Clan, c.ClanText(), focused)
		}
	}
	c.paintSparkle(dst)
}

// detailedSkillSelectedHover reports whether a skill cell reads as the
// draft's pick and whether the pointer is over it. A captured skill press
// owns the sole selected reading until its release.
func detailedSkillSelectedHover(c *Chargen, id, hover, pressed chargenControl) (selected, hovered bool) {
	if pressed >= chargenSkill0 && pressed <= chargenSkill4 {
		return pressed == id, hover == id
	}
	selected = c != nil && id >= chargenSkill0 && id <= chargenSkill4 && len(c.choiceIndex) > 2 &&
		c.choiceIndex[2] == int(id-chargenSkill0)
	return selected, hover == id || c != nil && c.skillLingers(id)
}

// detailedSkillPictures is the picture one skill cell draws for each
// (selected, hovered) pair. rest is nil: the column's own art is that corner.
type detailedSkillPictures struct {
	rest           image.Image
	hover          image.Image
	selected       image.Image
	selectedAtRest image.Image
}

func (t detailedSkillPictures) pick(selected, hovered bool) image.Image {
	switch {
	case selected && hovered:
		return t.selected
	case selected:
		return t.selectedAtRest
	case hovered:
		return t.hover
	default:
		return t.rest
	}
}

// detailedSkillArt names a skill's three pictures in the presentation's load
// order: selected at rest, hover, selected and hovered.
func detailedSkillArt(states [3]image.Image) detailedSkillPictures {
	return detailedSkillPictures{hover: states[1], selected: states[2], selectedAtRest: states[0]}
}

// chargenCommandPanel is the description's command panel: its body and seam,
// and a plaque per command at the command's rectangle. A command with an off
// picture shows its on picture, with the label 1 px lower, only while pressed
// and hovered; one with only an on picture draws it over the body then.
func chargenCommandPanel(c *Chargen, hover, pressed chargenControl) buttonPanel {
	l := c.layout()
	var labels map[chargenControl]string
	if detail := c.setup.Detailed; detail != nil {
		labels = map[chargenControl]string{chargenPlay: detail.Play, chargenReset: detail.Reset, chargenBack: detail.Back, chargenRestore: detail.Restore}
	}
	buttons := make([]panelButton, len(l.Detail.Commands))
	for i, cmd := range l.Detail.Commands {
		id, _ := generatorControlNamed(cmd.Role)
		buttons[i] = panelButton{Captions: []string{labels[id]}, Hover: hover == id, Inside: hover == id, Pressed: pressed == id}
	}
	return generatorCommandPanel(l, c.art(), buttons)
}

// generatorCommandPanel puts the caller's buttons on the generator's plaques in order.
func generatorCommandPanel(l *GeneratorDescription, p *ChargenPresentation, buttons []panelButton) buttonPanel {
	d := &l.Detail
	ink := plaqueCommandInk
	ink.Rest = d.CommandInk.RGBA()
	if d.CommandHoverInk != nil {
		ink.Hover = d.CommandHoverInk.RGBA()
	}
	missing := panelFrame(d.Nav.Rect.Rectangle(), d.NavFrame.Fill.RGBA(), d.NavFrame.Edge.RGBA())
	comp := panelComposition{Body: d.Nav.Rect.Rectangle(), BodyOver: d.Nav.Keyed, Seam: paneRect(d.NavSeam),
		MissingFrame: &missing, Plaques: make([]image.Rectangle, len(d.Commands)), Ink: ink}
	if d.CommandSink != nil {
		sink := d.CommandSink.Pt()
		comp.Sink = &sink
	}
	art := panelArt{Body: p.NavArt, Seam: p.NavSeam, Plaques: make([][2]image.Image, len(d.Commands))}
	for i, cmd := range d.Commands {
		comp.Plaques[i] = cmd.Rect.Rectangle()
		art.Plaques[i] = p.NavButtons[i]
	}
	return buildButtonPanel(comp, art, buttons)
}

// drawGeneratorDoll draws the detail page's doll pane and figure on it; a
// nil figure calls missing with the pane instead.
func drawGeneratorDoll(dst *image.RGBA, l *GeneratorDescription, p *ChargenPresentation, figure image.Image, missing func(image.Rectangle)) {
	d := &l.Detail
	doll := d.Doll.Rect.Rectangle()
	if p.DollPane.Body != nil {
		drawTownPane(dst, p.DollPane, doll, paneRect(d.DollSeam))
	} else {
		draw.Draw(dst, doll.Inset(2), &image.Uniform{C: l.Page.Backdrop.RGBA()}, image.Point{}, draw.Src)
	}
	if figure == nil {
		missing(doll)
		return
	}
	drawPicture(dst, figure, doll.Min.Add(d.Preview.FigureOffset.Pt()), doll, pictureOver)
}

// drawChargenMessage writes msg centred in the message strip with a
// one-pixel shadow, trimmed from the end to fit.
func drawChargenMessage(dst *image.RGBA, f *text.Font, box image.Rectangle, msg string) {
	if f == nil || msg == "" {
		return
	}
	s := msg
	for {
		w, _ := f.Measure(s)
		if w <= box.Dx() || len(s) <= 1 {
			break
		}
		s = s[:len(s)-1]
	}
	w, h := f.Measure(s)
	x := box.Min.X + (box.Dx()-w)/2
	y := box.Min.Y + (box.Dy()-h)/2
	f.Draw(dst, s, x+1, y+1, shopShadowColor)
	f.Draw(dst, s, x, y, shopTextColor)
}

// drawChargenValue draws one statistic value at the description's offset
// inside its box, or centred when it names none (TOWN-534).
func drawChargenValue(dst *image.RGBA, p *ChargenPresentation, st *GeneratorStats, stat int, value string) {
	f := chargenValueFont(p)
	box := st.Value[stat].Rectangle()
	if st.ValueAt == nil || f == nil {
		drawChargenCentered(dst, f, value, box, st.ValueInk.RGBA())
		return
	}
	at := box.Min.Add(st.ValueAt.Pt())
	drawChargenShadowed(dst, f, value, at, st.ValueInk.RGBA(), st.ValueShadow)
}

// drawChargenPool draws the remaining-points counter centred on the
// description's point, or centred in the pool box when it names none
// (TOWN-534).
func drawChargenPool(dst *image.RGBA, p *ChargenPresentation, st *GeneratorStats, value string) {
	f := chargenValueFont(p)
	if st.PoolAt == nil || f == nil {
		drawChargenCentered(dst, f, value, st.Pool.Rectangle(), st.PoolInk.RGBA())
		return
	}
	w, _ := f.Measure(value)
	at := st.PoolAt.Pt().Sub(image.Pt(w/2, 0))
	drawChargenShadowed(dst, f, value, at, st.PoolInk.RGBA(), st.ValueShadow)
}

func chargenValueFont(p *ChargenPresentation) *text.Font {
	if p.ValueFont != nil {
		return p.ValueFont
	}
	return p.Font
}

// drawChargenShadowed draws s at at, over its shadow one pixel right and down
// when shadow is named.
func drawChargenShadowed(dst *image.RGBA, f *text.Font, s string, at image.Point, ink color.RGBA, shadow *GeneratorInk) {
	if shadow != nil {
		f.Draw(dst, s, at.X+1, at.Y+1, shadow.RGBA())
	}
	f.Draw(dst, s, at.X, at.Y, ink)
}

// CardView is the detailed page's statistics card as the town's card builder
// draws it: the card pane, its seam, the card font and the preview subject.
func (c *Chargen) CardView() TownCharacterView {
	if c == nil {
		return TownCharacterView{}
	}
	l, p := c.layout(), c.art()
	if l == nil || p == nil {
		return TownCharacterView{Subject: c.preview.Subject, HasSubject: true, Statistics: true}
	}
	// A nil picture must stay a nil image, not a nil picture inside one.
	var body image.Image
	if p.CardBackground != nil {
		body = p.CardBackground
	}
	return p.CardView(c.preview.Subject, l.Detail.Card.Rect.Rectangle(), l.Detail.CardOffset.Pt(), body, p.CardSeam)
}

// CardView is a statistics card of subject in the generator's font: drawn in
// rect over body, its canvas moved right by offset, seam completing the moved
// board's right edge. The detailed page and the second game's inn page build
// their cards here.
func (p *ChargenPresentation) CardView(subject PanelSubject, rect image.Rectangle, offset image.Point, body, seam image.Image) TownCharacterView {
	v := TownCharacterView{Subject: subject, HasSubject: true, Statistics: true, PaneRect: rect, CardOffset: offset}
	if p == nil {
		return v
	}
	v.Font, v.CardFont = p.Font, p.Font
	v.StatsPane = TownPane{Body: body, Seam: seam}
	if p.Layout != nil && p.Layout.Detail.CardShadow != nil {
		s := p.Layout.Detail.CardShadow
		v.CardShadow = &TextShadow{Ink: s.Ink.RGBA(), At: s.At.Pt()}
	}
	return v
}

func drawChargenCentered(dst *image.RGBA, f *text.Font, value string, box image.Rectangle, c color.RGBA) {
	if f == nil || box.Empty() {
		return
	}
	w, h := f.Measure(value)
	f.Draw(dst, value, box.Min.X+(box.Dx()-w)/2, box.Min.Y+(box.Dy()-h)/2, c)
}

// detailedStatButton is a stat button: disabled, then pressed light while
// hovered with the left button held, light while hovered, else rest.
func detailedStatButton(c *Chargen, plus bool, stat int, hover, pressed chargenControl) pushButton {
	direction, id := 0, chargenStatMinus0+chargenControl(stat)
	if plus {
		direction, id = 1, chargenStatPlus0+chargenControl(stat)
	}
	pictures := c.art().StatButtons[direction]
	return pushButton{Rect: detailedControlRegion(c.layout(), id), Hover: hover == id, Inside: hover == id,
		Pressed: pressed == id || c.statHeld, Disabled: !detailedStatAvailable(c, plus, stat),
		Face: &plaqueFace{Pictures: [plaqueStates]image.Image{
			plaqueRest: pictures[statArtRest], plaqueHover: pictures[statArtHover], plaqueDown: pictures[statArtDown],
			plaqueDisabled: pictures[statArtDisabled]}}}
}

// The stat button pictures in load order.
const (
	statArtRest = iota
	statArtHover
	statArtDown
	statArtUnused
	statArtDisabled
	statArtStates
)

func detailedStatAvailable(c *Chargen, plus bool, stat int) bool {
	if c == nil || stat < 0 || stat >= len(c.statValue) || stat >= len(c.setup.Stats) {
		return false
	}
	value, row := c.statValue[stat], c.setup.Stats[stat]
	if !plus {
		return value > row.Floor
	}
	if value >= row.Ceiling || value < 0 || value+1 >= len(c.setup.Cost) {
		return false
	}
	return c.setup.Cost[value+1]-c.setup.Cost[value] <= c.Remaining()
}

// paneRect is a description pane's rectangle, empty when it names none.
func paneRect(p *GeneratorPane) image.Rectangle {
	if p == nil {
		return image.Rectangle{}
	}
	return p.Rect.Rectangle()
}

// drawDetailedPage draws the detailed stage. Bodies draw first, then the
// column, then every seam over the column, then the skill patches, commands,
// card, figure and message.
func (c *Chargen) drawDetailedPage(dst *image.RGBA, hover, pressed chargenControl) {
	l, p := c.layout(), c.art()
	d := &l.Detail
	drawTownPane(dst, TownPane{Body: p.Plate}, d.Plate.Rect.Rectangle(), image.Rectangle{})
	for stat := 0; stat < len(c.statValue) && stat < generatorStats; stat++ {
		drawPushButton(dst, nil, detailedStatButton(c, false, stat, hover, pressed))
		drawChargenValue(dst, p, &d.Stats, stat, fmt.Sprintf("%d", c.statValue[stat]))
		drawPushButton(dst, nil, detailedStatButton(c, true, stat, hover, pressed))
	}
	drawChargenPool(dst, p, &d.Stats, GroupDigits(int64(c.Remaining())))
	class := c.columnClass()
	column := d.ColumnRect.Rectangle()
	drawPicture(dst, p.Columns[class], column.Min, column, pictureSrc)
	if p.PlateSeam != nil {
		drawTownPane(dst, TownPane{Seam: p.PlateSeam}, image.Rectangle{}, paneRect(d.PlateSeam))
	}
	if p.CardSeam != nil {
		drawTownPane(dst, TownPane{Seam: p.CardSeam}, image.Rectangle{}, paneRect(d.CardSeam))
	}
	// The command panel draws over the column: a 176-wide body covers the
	// column's last 16 columns as a seam does.
	panel := chargenCommandPanel(c, hover, pressed)
	panel.drawBody(dst)
	clip, skills := d.SkillClip.Rectangle(), d.Classes[class].Skills
	for skill := 0; skill < c.selectableSkills(); skill++ {
		id := chargenSkill0 + chargenControl(skill)
		selected, hovered := detailedSkillSelectedHover(c, id, hover, pressed)
		if pic := detailedSkillArt(p.Skills[class][skill]).pick(selected, hovered); pic != nil {
			drawPicture(dst, pic, skills[skill].At.Pt().Add(column.Min), clip, pictureKeyBlack)
		}
	}
	if k := c.cycleDraw; k >= 0 && k < c.selectableSkills() {
		// The skill cycle draws the selected-and-hovered picture on the chosen
		// skill and the hover picture on the others.
		pic := p.Skills[class][k][1]
		if len(c.choiceIndex) > 2 && c.choiceIndex[2] == k {
			pic = p.Skills[class][k][2]
		}
		drawPicture(dst, pic, skills[k].At.Pt().Add(column.Min), clip, pictureKeyBlack)
	}
	if c.setup.Detailed != nil {
		font := p.NameFont
		if font == nil {
			font = p.Font
		}
		panel.drawButtons(dst, font)
	}
	preview := c.Preview()
	if p.Font != nil {
		drawCharacterPaneBody(dst, c.CardView())
	}
	drawGeneratorDoll(dst, l, p, preview.Doll, func(image.Rectangle) {
		if p.Font != nil {
			at := d.Preview.MissingAt.Pt()
			p.Font.Draw(dst, d.Preview.Missing, at.X, at.Y, d.Preview.MissingInk.RGBA())
		}
	})
	for i, id := range []chargenControl{chargenFacePrevious, chargenFaceNext} {
		if r := detailedControlRect(c, id); p.FaceArrows[i] != nil && !r.Empty() {
			drawPicture(dst, p.FaceArrows[i], r.Min, r, pictureKeyBlack)
		}
	}
	if p.Font != nil && d.Message != nil {
		drawChargenMessage(dst, p.Font, d.Message.Rectangle(), c.message)
	}
}

// DetailedAttributeBoxes are attribute row stat's label, value, lower and
// raise rectangles.
func DetailedAttributeBoxes(l *GeneratorDescription, stat int) (plate, value, lower, raise image.Rectangle, ok bool) {
	if l == nil || stat < 0 || stat >= len(l.Detail.Stats.Value) {
		return image.Rectangle{}, image.Rectangle{}, image.Rectangle{}, image.Rectangle{}, false
	}
	s := &l.Detail.Stats
	v := s.Value[stat].Rectangle()
	return image.Rect(s.LabelLeft, v.Min.Y, v.Min.X, v.Max.Y), v, s.Minus[stat].Rectangle(), s.Plus[stat].Rectangle(), true
}

// paintLoops draws each loop layer's current member.
func (c *Chargen) paintLoops(dst *image.RGBA) {
	l, p := c.layout(), c.art()
	for i, loop := range l.PreCreate.Loops {
		if i >= len(p.Loops) || len(p.Loops[i]) == 0 {
			continue
		}
		at := 0
		if i < len(c.loopCount) {
			at = c.loopCount[i]
		}
		frame := p.Loops[i][(at+loop.Phase)%len(p.Loops[i])]
		drawPicture(dst, frame, loop.At.Pt(), dst.Bounds(), pictureKeyBlack)
	}
}

// advanceLoops steps each loop layer at a paint more than its period after
// its last step. The first paint only stamps the clock.
func (c *Chargen) advanceLoops(now time.Time, active bool) {
	l := c.layout()
	if l == nil || !active {
		return
	}
	loops := l.PreCreate.Loops
	for len(c.loopCount) < len(loops) {
		c.loopCount, c.loopAt = append(c.loopCount, 0), append(c.loopAt, time.Time{})
	}
	for i, loop := range loops {
		first := c.loopAt[i].IsZero()
		if past(ms(loop.PeriodMS)).step(&c.loopAt[i], now) && !first {
			c.loopCount[i]++
		}
	}
}

// noGenerator is the pages of a setup without a description: Enter activates
// the focused control, Escape leaves, typing reaches a focused name field.
var (
	noKeys      = GeneratorKeys{Enter: "focused", Escape: "leave", Typing: "focused", FocusKeys: true}
	noGenerator = GeneratorDescription{
		PreCreate: GeneratorPreCreate{Cursor: "default", Keys: noKeys},
		Detail:    GeneratorDetail{Cursor: "default", Keys: noKeys},
	}
)

// chargenPage is one pictorial generator page as data and its own parts; the
// step, the frame, the keyboard focus and the harness read it the same way.
type chargenPage struct {
	stage  ChargenStage
	focus  []string
	keys   *GeneratorKeys
	cursor string
	// repeat is the held button's repeat, nil where the page has none.
	repeat *GeneratorRepeat
	// hit is the control under a point and whether the point is on the skill
	// panel.
	hit  func(*Chargen, image.Point) (chargenControl, bool)
	step func(a *App, c *Chargen, in appInput, hit chargenControl, inPanel, repeat bool)
	draw func(c *Chargen, dst *image.RGBA, hover, pressed chargenControl)
	// cycle is the guided cycle's steps, its step and the region under the
	// pointer; false while the page runs none.
	cycle    func(*Chargen, chargenControl) (steps [][]int, step, hovered int, runs bool)
	name     string
	controls func(*Chargen) []HeadlessChargenControl
}

// page is the showing page.
func (c *Chargen) page() chargenPage {
	l := cmp.Or(c.layout(), &noGenerator)
	if c.Stage() == PreCreateStage {
		d := &l.PreCreate
		return chargenPage{stage: PreCreateStage, focus: d.Focus, keys: &d.Keys, cursor: d.Cursor,
			hit:  func(c *Chargen, p image.Point) (chargenControl, bool) { return preControlAt(c, p), false },
			step: (*App).stepPreCreate, draw: (*Chargen).drawPreCreatePage, cycle: (*Chargen).preCreateCycle,
			name: ChargenStagePreCreate, controls: (*Chargen).preCreateControls}
	}
	d := &l.Detail
	return chargenPage{stage: DetailedStage, focus: d.Focus, keys: &d.Keys, cursor: d.Cursor, repeat: d.Repeat,
		hit: detailedHit, step: (*App).stepChargenDetailed, draw: (*Chargen).drawDetailedPage, cycle: (*Chargen).skillCycle,
		name: ChargenStageDetailed, controls: (*Chargen).detailedControls}
}

// preCreateCycle is the pre-create guided cycle, which runs while TipsMode is
// set and the popup exists (TOWN-519). Its regions are the Mask.bmp codes.
func (c *Chargen) preCreateCycle(hit chargenControl) ([][]int, int, int, bool) {
	return c.layout().TipCycles.PreCreateCycle, c.preStep, c.preHoverRegion(hit), c.setup.TipsOn && c.preTip
}

// skillCycle is the detailed page's cycle over the skills, which runs while
// the popup exists and its step is 0; it reads no TipsMode (TOWN-522,
// MENU-136).
func (c *Chargen) skillCycle(hit chargenControl) ([][]int, int, int, bool) {
	hovered := -1
	if hit >= chargenSkill0 && hit <= chargenSkill4 {
		hovered = int(hit - chargenSkill0)
	}
	skills := make([]int, c.selectableSkills())
	for i := range skills {
		skills[i] = i
	}
	return [][]int{skills}, 0, hovered, c.detailTip && c.detailStep == 0
}

// The page sounds the description names; an empty name requests nothing.
func (c *Chargen) heroSound() string {
	if l := c.layout(); l != nil {
		return l.PreCreate.HeroSound
	}
	return ""
}

func (c *Chargen) levelSound(i int) string {
	if l := c.layout(); l != nil && i >= 0 && i < len(l.PreCreate.Levels) {
		return l.PreCreate.Levels[i].Sound
	}
	return ""
}

func (c *Chargen) backSound() string {
	if l := c.layout(); l != nil {
		return l.PreCreate.Back.Sound
	}
	return ""
}

// commandSound is the member a press on command id requests, "" for another
// control (TOWN-836, R2-ENGINE-6055).
func (c *Chargen) commandSound(id chargenControl) string {
	if l := c.layout(); l != nil {
		for _, cmd := range l.Detail.Commands {
			if role, ok := generatorControlNamed(cmd.Role); ok && role == id {
				return cmd.Sound
			}
		}
	}
	return ""
}

func (c *Chargen) statSound() string {
	if l := c.layout(); l != nil {
		return l.Detail.Stats.Sound
	}
	return ""
}

// commandSound is the member a press on the detailed page's command id
// requests, empty for any other control.
func (c *Chargen) commandSound(id chargenControl) string {
	if l := c.layout(); l != nil {
		for _, cmd := range l.Detail.Commands {
			if role, _ := generatorControlNamed(cmd.Role); role == id {
				return cmd.Sound
			}
		}
	}
	return ""
}

// reservedNames are the names Accept refuses.
func (c *Chargen) reservedNames() []string {
	if l := c.layout(); l != nil {
		return l.Detail.Refusals.Reserved
	}
	return nil
}

// dollHover describes the doll the detailed page shows and the item
// information of its worn slots, or no doll off that page or with no preview.
// The mask is laid at the figure's drawn origin and answered inside the doll
// box, exactly as drawDetailedPage draws the figure. A slot's tip
// is keyed by the page and the one-based slot.
func (c *Chargen) dollHover() DollHover {
	if c == nil {
		return DollHover{}
	}
	l := c.layout()
	if l == nil || c.stage != DetailedStage || c.preview.Doll == nil || c.preview.Worn == nil {
		return DollHover{}
	}
	d := &l.Detail
	box := d.Doll.Rect.Rectangle()
	return DollHover{At: box.Min.Add(d.Preview.FigureOffset.Pt()), Clip: box, Mask: c.preview.Worn.Mask,
		Info: c.preview.Worn.Info, Tip: DollTip{Kind: tooltipItem, WithSlot: true, Key: fmt.Sprintf("chargen-item/%d", c.stage)}}
}
