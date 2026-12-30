package ui

import (
	"image"
	"image/color"
	"strconv"

	"againrom/pkg/modui"
)

const (
	portraitWidth     = 400
	portraitPitch     = 28
	portraitMaxHeight = 172 + (modui.MaxPortraitRows+1)*portraitPitch
)

type portraitControl struct {
	key, name, label, hint string
	action                 func()
	button                 modui.Row
	pair                   *WeaponPair
	focus                  bool
}

type portraitImage struct {
	box     image.Rectangle
	buttons []pushButton
	labels  []dialogLine
	pairs   []WeaponPair
	borders []color.RGBA
}

func (v *Viewer) portraitWord(id string) string {
	return v.EngineBytes(v.words.Engine.Text(id))
}

func (p *portraitPanel) rect(x, y, w, h int) image.Rectangle {
	return image.Rect(x, y, x+w, y+h).Add(p.box.Min)
}

func (p *portraitPanel) addControl(c portraitControl, r image.Rectangle) {
	if c.key == "" {
		c.key = c.name
	}
	p.add(c, r, false)
}

func (p *portraitPanel) layout(v *Viewer, right, top, bottom int, page modui.Row, live []LiveOption, kits *[2]KitRow) {
	p.controlSet = controlSet[portraitControl]{}
	y := 16
	rows := page.Children
	var kitHints [2]string
	if len(rows) > 0 && rows[0].Kind == "row" {
		y = 158
		for i, child := range rows[0].Children {
			hint := child.Hint
			if hint == "" {
				hint = rows[0].Hint
			}
			kitHints[i] = v.EngineBytes(hint)
		}
		rows = rows[1:]
		if kits == nil {
			kits = &[2]KitRow{}
		}
	}
	count := len(rows)
	if len(p.entries) > 1 {
		count++
	}
	if kits == nil && count == 0 {
		rows = []modui.Row{{Kind: "heading", Label: page.Label}}
		count++
	}
	height := max(80, y+14+count*portraitPitch)
	top = min(top, bottom-height)
	p.box = image.Rect(right-portraitWidth, top, right, top+height)
	if kits != nil {
		p.addKits(v, kits, kitHints)
	}
	if len(p.entries) > 1 {
		p.cycle("page", v.portraitWord("menu.mods"), v.EngineBytes(page.Label), "", y, func(step int) {
			p.current = (p.current + step + len(p.entries)) % len(p.entries)
			p.page = modui.Row{}
		})
		y += portraitPitch
	}
	for i, r := range rows {
		label, hint := v.EngineBytes(r.Label), v.EngineBytes(r.Hint)
		if r.Kind == "cycle" {
			value, adjust := portraitChoice(v, liveRow(p.entry().Mod, r, live), r)
			p.cycle(r.ID, label, value, hint, y, adjust)
		} else {
			if r.Kind == "value" {
				label += "  " + v.EngineBytes(r.Labels[0])
			}
			if width, _ := v.cardFont().Measure(label); hint == "" && width > 312 {
				hint = label
			}
			c := portraitControl{name: r.ID, label: label, hint: hint}
			if c.name == "" {
				c.name = r.Kind + strconv.Itoa(i)
			}
			if r.Kind == "button" {
				c.button = r
				c.key = "button/" + r.ID
			}
			p.addControl(c, p.rect(36, y, 328, 24))
		}
		y += portraitPitch
	}
	p.addControl(portraitControl{}, p.box)
}

func (p *portraitPanel) cycle(name, label, value, help string, y int, adjust func(int)) {
	hint := label + " - " + value
	if help != "" {
		hint += "#" + help
	}
	p.addControl(portraitControl{name: name + "-label", label: label, hint: hint}, p.rect(36, y, 136, 24))
	add := func(suffix, text string, x, width, delta int) {
		c := portraitControl{key: "cycle/" + name + "/" + suffix, name: name + suffix, label: text, hint: hint}
		if adjust != nil {
			c.action = func() { adjust(delta) }
		}
		p.addControl(c, p.rect(x, y, width, 24))
	}
	add("-", "<", 174, 24, -1)
	add("", value, 201, 128, 1)
	add("+", ">", 332, 24, 1)
}

func (p *portraitPanel) addKits(v *Viewer, kits *[2]KitRow, hints [2]string) {
	empty := func(pair WeaponPair) bool { return pair.Weapon == nil && pair.Name == "" && pair.Shield == nil }
	for i, kit := range kits {
		x := 36 + i*168
		name := [2]string{"first", "second"}[i]
		number := [2]string{"I", "II"}[i]
		pair := &kits[i].Pair
		label, hint, take := v.portraitWord("mods.set.take"), v.portraitWord("mods.set.take_hint"), kit.ReserveTake
		if kit.Active {
			label, hint, take = v.portraitWord("mods.set.held"), v.portraitWord("mods.set.active_hint"), nil
		} else if empty(*pair) {
			label, hint, take = v.portraitWord("mods.set.empty"), v.portraitWord("mods.set.empty_hint"), nil
		}
		if hints[i] != "" && !kit.Active && !empty(*pair) {
			hint = hints[i]
		}
		if pair.ShieldName != "" {
			hint = pair.ShieldName + "#" + hint
		}
		if pair.Name != "" {
			hint = pair.Name + "#" + hint
		}
		if kit.Pending {
			label, hint, take = "...", v.portraitWord("mods.set.pending"), nil
		}
		p.addControl(portraitControl{name: name, label: number + "  " + label, action: take, hint: hint, focus: kit.Active}, p.rect(x+8, 16, 144, 24))
		p.addControl(portraitControl{name: name + "-icons", pair: pair, action: take, hint: hint, focus: kit.Active}, p.rect(x, 42, 160, 80))
		if kit.Active {
			if empty(kits[1-i].Pair) {
				p.addControl(portraitControl{name: "choose", label: v.portraitWord("mods.set.choose"), hint: v.portraitWord("mods.set.empty_hint")}, p.rect(x, 125, 160, 24))
			} else {
				p.addControl(portraitControl{name: "reverse", label: v.portraitWord("mods.set.reverse"), hint: v.portraitWord("mods.set.reverse_hint"), action: kit.Reverse}, p.rect(x, 125, 160, 24))
			}
			continue
		}
		for j, hand := range []string{"weapon", "shield"} {
			if j == 1 && (empty(*pair) || pair.TwoHanded) {
				p.addControl(portraitControl{name: "no-shield", label: v.portraitWord("mods.set.no_shield"), hint: v.portraitWord("mods.set.no_shield_hint")}, p.rect(x+80, 125, 80, 24))
				continue
			}
			help := v.portraitWord([2]string{"mods.set.weapon_hint", "mods.set.shield_hint"}[j])
			p.addControl(portraitControl{key: name + hand + "-", name: hand + "-", label: "<", hint: help, action: kit.ReservePrevious[j]}, p.rect(x+80*j, 125, 38, 24))
			p.addControl(portraitControl{key: name + hand + "+", name: hand + "+", label: ">", hint: help, action: kit.ReserveNext[j]}, p.rect(x+80*j+42, 125, 38, 24))
		}
	}
}

func (v *Viewer) portraitLabel(spec *Dialog, r image.Rectangle, label string, ink color.RGBA) {
	w, h := v.cardFont().Measure(label)
	at := r.Min.Add(image.Pt(max(0, (r.Dx()-w)/2), (r.Dy()-h)/2))
	spec.Lines = append(spec.Lines, dialogLine{Runs: []inkRun{{Text: label}}, At: at, Clip: r, Ink: ink, Shadow: 1})
}

func (p *portraitPanel) paint(v *Viewer) portraitImage {
	key := portraitImage{box: p.box}
	var spec Dialog
	for _, row := range p.rows {
		c := p.controls[row.id]
		r := row.rect.Sub(p.box.Min)
		inside := v.hasCursor && p.rows.holds(row.id, image.Pt(v.cursorX, v.cursorY))
		if c.pair != nil {
			border := invCellBorder
			if c.focus || inside {
				border = spellbookSelected
			}
			key.pairs = append(key.pairs, *c.pair)
			key.borders = append(key.borders, border)
		} else if c.action != nil || c.button.Kind != "" || c.focus {
			key.buttons = append(key.buttons, pushButton{Rect: r, Label: c.label, Literal: true, Hover: inside, Inside: inside, Pressed: p.press.Pressed(row.id), LabelRaise: max(1, v.cardFont().Height()/2), Focus: c.focus})
		} else if c.name != "" {
			v.portraitLabel(&spec, r, c.label, spellbookText)
		}
	}
	key.labels = spec.Lines
	return key
}

func (v *Viewer) portraitPresent() (*image.RGBA, image.Point, bool) {
	p := v.modPortrait()
	if p == nil || !p.open || p.box.Empty() || v.popupOpen() || v.goldModalOpen() {
		return nil, image.Point{}, false
	}
	key := p.paint(v)
	pic := p.hud.present(key, recorded(func() *image.RGBA { return p.draw(v, key) }))
	return pic, p.box.Min, true
}

func (p *portraitPanel) picture(v *Viewer) *image.RGBA {
	return p.draw(v, p.paint(v))
}

func (p *portraitPanel) draw(v *Viewer, key portraitImage) *image.RGBA {
	img := image.NewRGBA(image.Rectangle{Max: p.box.Size()})
	frame := panelFrame(img.Bounds(), spellbookFill, spellbookBorder)
	if v.dialogFrame.valid() {
		frame = windowFrame(img.Bounds(), v.dialogFrame)
	}
	spec := Dialog{Box: img.Bounds(), Frames: []dialogFrame{{Spec: frame, Body: true}}, Lines: key.labels, Pushes: key.buttons}
	drawDialog(img, v.cardFont(), spec)
	var empty Dialog
	pairIndex := 0
	for _, row := range p.rows {
		c := p.controls[row.id]
		if c.pair == nil {
			continue
		}
		border := key.borders[pairIndex]
		pairIndex++
		r := row.rect.Sub(p.box.Min)
		if c.pair.TwoHanded {
			drawInventoryCell(img, r, c.pair.Weapon, border)
			if c.pair.Weapon == nil {
				v.portraitLabel(&empty, r, c.pair.Name, invCellBorder)
			}
			continue
		}
		for slot, pic := range []*image.RGBA{c.pair.Weapon, c.pair.Shield} {
			cell := image.Rectangle{Min: r.Min, Max: r.Min.Add(image.Pt(80, 80))}
			drawInventoryCell(img, cell, pic, border)
			if pic == nil {
				label := v.portraitWord("editor.equipment.slot.weapon")
				if slot == 1 {
					label = v.portraitWord("editor.equipment.slot.shield")
				} else if c.pair.Name != "" {
					label = c.pair.Name
				}
				v.portraitLabel(&empty, cell, label, invCellBorder)
			}
			r.Min.X += 80
		}
	}
	drawDialogLines(img, v.cardFont(), empty.Lines)

	return img
}
