package game

import (
	"image"
	"image/color"
	"image/draw"

	"againrom/pkg/render/terrain"
	"againrom/pkg/render/text"
	"againrom/pkg/ui"
)

// viewerArt is the install's words, fonts and pictures a mission viewer is
// dressed with. Resolving it reads the install and warms the first-use art
// caches; applying it is a run of plain setters on a viewer. The two are
// separate so the mission-entry sequence asks for "the viewer's art" once and
// names no picture.
//
// A nil member is the ordinary case for an install whose art would not read:
// the viewer then draws its own authored mark, or nothing, exactly as before.
type viewerArt struct {
	scope                         artScope
	words                         ui.Words
	dialogFrame                   *ui.MenuPanelArt
	font                          *text.Font
	cardFont                      *text.Font
	labelFont                     *text.Font
	preserveCreatureSkillsHeading bool
	castNeedsSight                bool
	attackPointer                 *image.RGBA
	commandPanel                  *ui.CommandPanelArt
	bottomHUD                     *ui.BottomHUDArt
	paneFigure                    ui.TownPane
	paneStats                     ui.TownPane
	paneCorners                   *ui.CharacterPaneCornerArt
	paneFiller                    ui.TownPane
	sackFrames                    []*terrain.StaticFrame
	sackBoundaries                []*terrain.StaticFrame
	missionTip                    ui.MissionTipDress
	minimapPaint                  *ui.MinimapPaint
}

// artScope is what differs between viewers; the zero value is a mission
// viewer. A picker map has no words, frame, tip dress or pane filler, and only
// the groups' minimap colours: the flow gives it the crystal.
type artScope struct {
	bare     bool
	cardRole fontRole
	noLookup bool
}

var pickerScope = artScope{bare: true, cardRole: fontTip, noLookup: true}

// viewerArtSource resolves a viewer's art from the install and the
// presentation's first-use caches.
type viewerArtSource struct {
	in    *InstallResources
	pr    *Presentation
	pc    *PersistenceContext
	scope artScope
}

// resolve reads the art a mission viewer needs from the install and warms the
// presentation's caches.
func (s viewerArtSource) resolve() viewerArt {
	art := viewerArt{scope: s.scope}
	if !s.scope.bare {
		art.words, art.dialogFrame = s.in.Words, s.pr.gameMenuArt(s.in)
	}
	art.minimapPaint = missionMinimapPaint(s.in, !s.scope.noLookup)
	art.font = s.in.Font.Value()
	art.cardFont = s.in.pickFont(fontPick{s.scope.cardRole, fontInstall}, nil)
	art.labelFont = s.in.unitLabelFont()
	art.preserveCreatureSkillsHeading = !s.in.profile().CreatureResistanceHeading()
	art.castNeedsSight = editionDialect(s.in.profile().Edition()).CastNeedsSight()
	art.attackPointer = s.in.AttackPointer.Value()
	art.commandPanel = s.in.CommandPanelArt.Value()
	art.bottomHUD = s.in.BottomHUDArt.Value()
	panes := s.pr.characterPanes(s.in)
	art.paneFigure, art.paneStats = panes.Figure, panes.Stats
	art.paneCorners = s.pr.characterPaneCorners(s.in)
	art.sackFrames, art.sackBoundaries = s.in.SackFrames, s.in.SackBoundaries
	if s.scope.bare {
		return art
	}
	art.paneFiller = s.pr.characterPaneFiller(s.in)
	art.missionTip = ui.MissionTipDress{
		Art:         s.pr.tipArt(s.in),
		Font:        s.in.tipFont(),
		CloseLabel:  s.in.Words.TipClose,
		ToggleLabel: s.in.Words.TipShowNext,
		CloseClick:  TownDescription(s.in.profile()) != nil,
	}
	if row := TipTable(s.in.profile().Edition()).Row("dialogue-close", "", ""); row != nil {
		art.missionTip.Rect, art.missionTip.Owner = row.Rectangle(), row.Owner()
	}
	if pc := s.pc; pc != nil {
		art.missionTip.TipsOn = func() bool { return !pc.tipsOffNow() }
		art.missionTip.SetTipsOn = func(on bool) { pc.setTipsOff(!on) }
	}
	return art
}

// apply dresses a viewer with the resolved art and turns its debug readout
// off, which the game does and the standalone developer viewer does not.
func (a viewerArt) apply(v *ui.Viewer) {
	if !a.scope.bare {
		v.SetWords(a.words)
		v.SetDialogFrame(a.dialogFrame)
	}
	v.SetFont(a.font)
	v.SetCardFont(a.cardFont)
	v.SetLabelFont(a.labelFont)
	v.ShowReadout(false)
	v.SetAttackPointer(a.attackPointer)
	v.SetCommandPanelArt(a.commandPanel)
	v.SetBottomHUDArt(a.bottomHUD)
	v.SetCharacterPaneArt(a.paneFigure, a.paneStats, a.paneCorners)
	v.SetSackFrames(a.sackFrames)
	v.SetSackBoundaries(a.sackBoundaries)
	if !a.scope.bare {
		v.SetCharacterPaneFillerArt(a.paneFiller)
		v.SetMissionTipDress(a.missionTip)
	}
	v.SetMinimapPaint(a.minimapPaint)
	v.SetPreserveCreatureSkillsHeading(a.preserveCreatureSkillsHeading)
	v.SetCastNeedsSight(a.castNeedsSight)
}

// minimapShadeEntry is the palette entry of the owner shade word the first
// game's minimap marks take: byte +0x1148 of a sixteen-level mode-2 table is
// row 8, entry 164, and row 8 is the neutral gain (MISSION-085,
// TERR-LIGHT-018, TERR-LIGHT-060).
const minimapShadeEntry = 164

// missionMinimapPaint is the minimap data a viewer is dressed with: the
// edition's lookup and owner shades when its install has them, and the mod
// groups' colours. Nil when there is neither; a paint without the lookup
// keeps the symbolic picture and still colours the mod groups. Without
// withLookup the lookup is not read.
func missionMinimapPaint(in *InstallResources, withLookup bool) *ui.MinimapPaint {
	if in == nil {
		return nil
	}
	var p *ui.MinimapPaint
	if withLookup {
		p = missionMinimapLookup(in)
	}
	if p == nil {
		p = &ui.MinimapPaint{}
	}
	minimapGroupColours(p, in.Table)
	if p.Colours == nil && p.GroupColours == ([32]color.RGBA{}) {
		return nil
	}
	return p
}

// missionMinimapLookup reads the minimap data the edition's mission-minimap
// manifest names, or nil when the description names none, the lookup does not
// read, or the install has no owner palettes. A manifest without colours
// keeps the symbolic picture.
func missionMinimapLookup(in *InstallResources) *ui.MinimapPaint {
	if in.Archives == nil || in.Units == nil || !in.Units.HasOwnerPalettes {
		return nil
	}
	d := ScreensDescription(in.profile())
	if d.Art("mission-minimap") == nil {
		return nil
	}
	set, err := loadScreen(in.Archives.artSource(), d, "mission-minimap")
	if err != nil {
		return nil
	}
	pic := set.Picture("colours")
	if pic == nil {
		return nil
	}
	lookup := image.NewRGBA(image.Rectangle{Max: pic.Bounds().Size()})
	draw.Draw(lookup, lookup.Bounds(), pic, pic.Bounds().Min, draw.Src)
	p := &ui.MinimapPaint{Colours: lookup}
	for k := range p.OwnerShades {
		c := in.Units.OwnerPalettes[k][minimapShadeEntry]
		p.OwnerShades[k] = color.RGBA{R: c.R, G: c.G, B: c.B, A: 0xff}
	}
	return p
}

// unitLabelFont is the plain small font (font2) the labels over units draw in,
// in the install's language; nil when the install has none, which leaves the
// labels in the viewer's own font.
func (in *InstallResources) unitLabelFont() *text.Font {
	if in.Archives == nil || in.Archives.Containers == nil {
		return nil
	}
	f, err := LoadFont(in.Archives.Containers, "font2", FontShades)
	if err != nil {
		return nil
	}
	f.Selector = LanguageSelector(in.Archives.Containers)
	return f
}
