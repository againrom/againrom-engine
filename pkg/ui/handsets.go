package ui

import (
	"image"

	"againrom/pkg/modui"
)

type WeaponPair struct {
	Weapon, Shield   *image.RGBA
	Name, ShieldName string
	TwoHanded        bool
}

// KitRow is one of a hero's two hand sets as a mod's page draws it. A nil
// action shows its button disabled.
type KitRow struct {
	Cells                        [2]KitCell
	Recorded, Worn               bool
	Record, Clear, Take          func()
	Swap                         func()
	Pair                         WeaponPair
	Active, Pending              bool
	Reverse, ReserveTake         func()
	ReservePrevious, ReserveNext [2]func()
}

// KitCell is one hand of a set, the weapon first, as a page's item cell.
type KitCell struct {
	Cell           modui.Cell
	Previous, Next func()
}

const (
	kitArrowWidth = 20
	kitButtons    = 3
)

// kitWidth is the least width of a set's row: both hands and the buttons.
func (a *App) kitWidth() int {
	button := 0
	for _, id := range []string{"mods.set.record", "mods.set.clear", "mods.set.take", "mods.set.held"} {
		button = max(button, a.modMeasure(a.flow.word(id))+24)
	}
	return 2*(2*kitArrowWidth+itemCellSize+rowGap) + button
}

func (f *flow) kitRow(set int) (KitRow, bool) {
	d := f.modUI.dynamic
	if f.gameOptions.Kit == nil || !f.overMission() || !d.view.HasHero {
		return KitRow{}, false
	}
	return f.gameOptions.Kit(f.modUI.screens[f.modUI.open].Mod, d.view.Hero.ID, set)
}

func (g *GameOptionControls) orderKit(mod string, actor uint32, answer modui.Row) {
	if g.Kit == nil {
		return
	}
	row, ok := g.Kit(mod, actor, max(1, answer.Value))
	switch {
	case !ok:
	case answer.Kind == "swap" && row.Swap != nil:
		row.Swap()
	case answer.Kind == "take" && row.Take != nil:
		row.Take()
	}
}

// kitCellPicture is an item on the inventory's own cell.
// kitControls lays one set into r: its name, the two hands with their arrows
// and the set's buttons beside them.
func (a *App) kitControls(set int, r image.Rectangle) []settingsControl {
	f := a.flow
	row, ok := f.kitRow(set)
	if !ok {
		return nil
	}
	name := f.word("mods.set.name") + " " + []string{"I", "II"}[set-1]
	heading := image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+a.modLineHeight())
	out := []settingsControl{{kind: settingsValue, rect: heading, label: name, labelAt: image.Pt(r.Min.X+modIndent, r.Min.Y)}}
	push := func(label string, at image.Rectangle, do func()) {
		out = append(out, settingsControl{kind: settingsPush, rect: at, literal: true, label: label, disabled: do == nil, commit: do})
	}
	x, y := r.Min.X, heading.Max.Y
	for _, cell := range row.Cells {
		middle := image.Rect(x, y+itemCellSize/2-12, x+kitArrowWidth, y+itemCellSize/2+12)
		push("<", middle, cell.Previous)
		box := image.Rect(middle.Max.X, y, middle.Max.X+itemCellSize, y+itemCellSize)
		out = append(out, settingsControl{kind: settingsCell, rect: box, tip: cell.Cell.Info, item: true, paint: a.cellPainter("item", cell.Cell)})
		push(">", middle.Add(image.Pt(kitArrowWidth+itemCellSize, 0)), cell.Next)
		x = box.Max.X + kitArrowWidth + rowGap
	}
	take, do := f.menuWord("mods.set.take"), row.Take
	if row.Worn {
		take, do = f.menuWord("mods.set.held"), nil
	}
	height := itemCellSize / kitButtons
	for i, b := range []struct {
		label string
		do    func()
	}{{f.menuWord("mods.set.record"), row.Record}, {f.menuWord("mods.set.clear"), row.Clear}, {take, do}} {
		push(b.label, image.Rect(x, y+i*height, r.Max.X, y+(i+1)*height-2), b.do)
	}
	for i := range out {
		out[i].part = i
	}
	return out
}
