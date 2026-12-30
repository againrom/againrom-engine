package ui

import (
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"
)

// mapDebugBox is the box over the frame's subject, read again only when the
// world, the entities, the subject or the view changed.
func (v *Viewer) mapDebugBox() *mapDebugBox {
	d := &v.mapDebug
	area := image.Pt(v.cam.ViewW, v.cam.ViewH)
	if b := d.box; b != nil && b.focus == d.focus && b.stamp == d.stamp && b.serial == d.serial && b.area == area {
		return b
	}
	b := &mapDebugBox{focus: d.focus, stamp: d.stamp, serial: d.serial, area: area}
	switch {
	case d.focus.Sack:
		v.saySack(b)
	case d.focus.Subject.Kind == InspectionUnit:
		v.sayUnit(b)
	case d.focus.Subject.Kind == InspectionStructure:
		v.sayStructure(b)
	case d.focus.Triggers[0] != 0:
		v.sayTriggers(b)
	}
	b.compose = recorded(func() *image.RGBA { return composeItems(mapDebugLayout, v.unitLabelFont(), b.items) })
	d.box = b
	return b
}

// say adds a row under the word label; an empty value adds none.
func (b *mapDebugBox) say(v *Viewer, label, value string) {
	if value == "" {
		return
	}
	if label != "" {
		label = v.mapDebugWord(label)
	}
	b.items = append(b.items, panelItem{label: label, value: value})
}

// sayf is the word id filled in.
func (v *Viewer) sayf(id string, a ...any) string { return fmt.Sprintf(v.mapDebugWord(id), a...) }

func (v *Viewer) mapDebugTitle(name string, id, script uint32) string {
	title := strings.TrimPrefix(v.sayf("title", name, id), " ")
	if script != 0 {
		title = v.sayf("script", title, script)
	}
	return title
}

func (v *Viewer) sayUnit(b *mapDebugBox) {
	d, id := &v.mapDebug, b.focus.Subject.ID
	i := v.mapDebugRowOf(id)
	u, ok := d.source.Unit(id)
	if i < 0 || !ok {
		return
	}
	e := &d.units[i]
	b.sight, b.reach, b.cell, b.second, b.held = u.Sight, u.Reach, u.Cell, u.Second, u.Held
	b.say(v, "", v.mapDebugTitle(v.unitCaption(e), id, u.Script))
	group := v.sayf("group", e.Owner, u.Group)
	if u.Placed != u.Group {
		group = v.sayf("placed", group, u.Placed)
	}
	b.say(v, "player", group)
	at := cellText(u.Cell)
	if to := u.Cell; u.Stepping {
		if to == u.From {
			to = u.Second
		}
		at += " (" + cellText(u.From) + " -> " + cellText(to) + ")"
	} else if u.Held {
		at += " + " + cellText(u.Second)
	}
	if sides := strings.Split(v.mapDebugWord("headings"), "/"); u.Heading >= 0 && u.Heading < len(sides) {
		at += ", " + sides[u.Heading]
	}
	b.say(v, "cell", at)
	b.say(v, "health", fmt.Sprintf("%d/%d", e.HP, e.MaxHP))
	if e.MaxMana > 0 {
		b.say(v, "mana", fmt.Sprintf("%d/%d", e.Mana, e.MaxMana))
	}
	for k := range u.Orders {
		o := &u.Orders[k]
		v.hideUnseenGoal(o)
		if k > 0 {
			b.say(v, "next", v.mapDebugOrderLine(o))
			continue
		}
		line := v.mapDebugOrderLine(o)
		if o.HasCell && o.Goal.Kind != InspectionNone {
			line = v.sayf("distance", line, cellDistance(o.Cell, u.Cell))
		}
		b.say(v, "order", line)
	}
	if u.Phase != "" {
		phase := v.mapDebugWord("phase." + u.Phase)
		if u.Left > 0 {
			phase = v.sayf("steps", phase, u.Left)
		}
		b.say(v, "phase", phase)
	}
	if u.Wait != "" {
		wait := v.mapDebugWord("wait." + u.Wait)
		if strings.Contains(wait, "%d") {
			wait = fmt.Sprintf(wait, u.WaitCount)
		}
		b.say(v, "wait", wait)
	}
	b.say(v, "programme", u.Programme)
	b.say(v, "autocast", v.mapDebugSpells(e.AutoSpells))
	b.say(v, "hunted", v.mapDebugHunted(id))
	b.say(v, "range", v.sayf("ranges", u.Sight, u.Reach))
}

// cellDistance counts the steps between two cells on open ground.
func cellDistance(a, b image.Point) int {
	return max(a.X-b.X, b.X-a.X, a.Y-b.Y, b.Y-a.Y)
}

// mapDebugHunted lists the shown units whose order aims at unit id.
func (v *Viewer) mapDebugHunted(id uint32) string {
	var b []byte
	n := 0
	for i := range v.mapDebug.rows {
		row := &v.mapDebug.rows[i]
		if !row.shown || row.order.Goal != (InspectionSubject{InspectionUnit, id}) || row.id == id {
			continue
		}
		if n++; n <= mapDebugHunters {
			b = strconv.AppendUint(append(b, " #"...), uint64(row.id), 10)
		}
	}
	if n > mapDebugHunters {
		b = append(b, fmt.Sprintf(" +%d", n-mapDebugHunters)...)
	}
	return strings.TrimSpace(string(b))
}

func (v *Viewer) mapDebugSpells(list AutocastList) string {
	var names []string
	for _, id := range list {
		if name := v.mapDebugSpell(uint32(id)); id != 0 && name != "" {
			names = append(names, name)
		}
	}
	return strings.Join(names, ", ")
}

func (v *Viewer) mapDebugSpell(id uint32) string {
	if id == 0 || int(id) >= len(v.words.ItemSpellNames) {
		return ""
	}
	if name := v.words.ItemSpellNames[id]; name != "" {
		return name
	}
	return "#" + strconv.Itoa(int(id))
}

// mapDebugOrderLine is an order with its spell, its goal by name and number
// and the goal's cell.
func (v *Viewer) mapDebugOrderLine(o *MapUnitOrder) string {
	parts := []string{o.Order, v.mapDebugSpell(o.Spell)}
	switch o.Goal.Kind {
	case InspectionUnit:
		name := ""
		for i := range v.mapDebug.units {
			if e := &v.mapDebug.units[i]; e.ID == o.Goal.ID {
				name = v.unitCaption(e)
			}
		}
		parts = append(parts, v.mapDebugTitle(name, o.Goal.ID, 0))
	case InspectionStructure:
		parts = append(parts, v.mapDebugTitle(v.structureCaption(o.Goal), o.Goal.ID, 0))
	}
	if o.HasCell {
		parts = append(parts, cellText(o.Cell))
	}
	// A name is in the font's bytes and keeps every one of them.
	line := strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), " ")
	if o.Sent {
		line = v.sayf("sent", line)
	}
	return line
}

func (v *Viewer) unitCaption(e *MapEntity) string {
	name, _ := DisplayName(InspectionUnit, e.Name, e.UnitNameIndex, &v.words)
	return name
}

func (v *Viewer) structureCaption(ref InspectionSubject) string {
	s, _ := v.structureState(ref)
	if c := v.structureInfo[ref.ID]; c != nil {
		return structureCardName(v.words, c, s.Name)
	}
	return s.Name
}

func (v *Viewer) sayStructure(b *mapDebugBox) {
	ref := b.focus.Subject
	s, ok := v.structureState(ref)
	if !ok {
		return
	}
	script, _ := v.mapDebug.source.StructureScript(ref.ID)
	b.say(v, "", v.mapDebugTitle(v.structureCaption(ref), ref.ID, script))
	b.say(v, "player", strconv.FormatUint(uint64(s.Owner), 10))
	b.say(v, "cell", cellText(s.Cell))
	b.say(v, "kind", v.sayf("size", s.Kind, s.Size.X, s.Size.Y))
	if s.MaxHealth != 0 {
		b.say(v, "health", fmt.Sprintf("%d/%d", int16(s.Health), s.MaxHealth))
	}
}

// sayTriggers says each trigger of the focus with its state, and for each of
// its conditions with an area whether it holds.
func (v *Viewer) sayTriggers(b *mapDebugBox) {
	d := &v.mapDebug
	for _, t := range b.focus.Triggers {
		first := true
		for k := range d.areas {
			a := &d.areas[k]
			if a.Trigger+1 != t {
				continue
			}
			if first {
				first = false
				b.say(v, "", a.Name)
				b.say(v, "state", v.mapDebugWord("state."+a.state()))
				if a.Told {
					fires := "fires.many"
					if a.Once {
						fires = "fires.once"
					}
					b.say(v, "fires", v.mapDebugWord(fires))
				}
			}
			if a.Cells.Empty() {
				continue
			}
			holds, told := d.source.AreaHolds(k)
			id := "holds.unknown"
			if told && holds {
				id = "holds.yes"
			} else if told {
				id = "holds.no"
			}
			cells := cellText(a.Cells.Min)
			if last := a.Cells.Max.Sub(image.Pt(1, 1)); last != a.Cells.Min {
				cells += " - " + cellText(last)
			}
			b.say(v, "condition", v.sayf(id, cells))
		}
	}
}

// state is the last part of the word id of the trigger's state.
func (a *MapTriggerArea) state() string {
	switch {
	case !a.Told:
		return "unknown"
	case a.Skipped:
		return "skipped"
	case a.Fired && a.Once:
		return "fired"
	case a.Fired:
		return "again"
	}
	return "waits"
}

func (v *Viewer) saySack(b *mapDebugBox) {
	items, gold, ok := v.mapDebug.source.Sack(b.focus.Cell)
	if !ok {
		return
	}
	b.say(v, "sack", cellText(b.focus.Cell))
	b.say(v, "items", strconv.Itoa(items))
	if gold != 0 {
		b.say(v, "gold", strconv.FormatInt(gold, 10))
	}
}
