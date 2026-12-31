package ui

import (
	"image"
	"strconv"

	"againrom/pkg/modui"
)

// HeadlessPage is the words of the shown page of a mod, in the order the page
// lists them, those scrolled out of sight included.
type HeadlessPage struct {
	Mod   string             `json:"mod,omitempty"`
	Title string             `json:"title,omitempty"`
	Lines []HeadlessPageLine `json:"lines,omitempty"`
}

// HeadlessPageLine is one control or line of a mod's page. On says whether a
// button can be pressed, or a box or a line of the map is ticked.
type HeadlessPageLine struct {
	Kind  string            `json:"kind"`
	ID    string            `json:"id,omitempty"`
	Text  string            `json:"text,omitempty"`
	Value string            `json:"value,omitempty"`
	On    *bool             `json:"on,omitempty"`
	Off   string            `json:"off,omitempty"`
	Rows  []HeadlessPageRow `json:"rows,omitempty"`
}

// HeadlessPageRow is a row of a list, a choice or a tab.
type HeadlessPageRow struct {
	Text   string `json:"text"`
	Value  string `json:"value,omitempty"`
	Chosen bool   `json:"chosen,omitempty"`
}

// HeadlessModPage reads the shown page of a mod, nil when none is shown.
func (a *App) HeadlessModPage() *HeadlessPage {
	if a == nil || a.flow == nil || a.flow.screen != ScreenMod {
		return nil
	}
	f := a.flow
	m := &f.modUI
	if m.live != nil || m.open < 0 || m.open > len(m.screens) {
		return nil
	}
	out := &HeadlessPage{}
	add := func(l HeadlessPageLine) { out.Lines = append(out.Lines, l) }
	if m.open == len(m.screens) {
		if m.list == nil {
			return nil
		}
		l := HeadlessPageLine{Kind: "list"}
		for n, i := range m.entries {
			s := m.screens[i]
			l.Rows = append(l.Rows, HeadlessPageRow{Text: s.MenuLabel, Value: s.Mod, Chosen: n == m.list.Selection()})
		}
		add(l)
		return out
	}
	s := m.screens[m.open]
	out.Mod, out.Title = s.Mod, s.Title
	if s.Entry == nil {
		for _, text := range s.Paragraphs {
			add(HeadlessPageLine{Kind: "text", Text: text})
		}
		for _, text := range s.Items {
			add(HeadlessPageLine{Kind: "item", Text: text})
		}
		for _, row := range s.Rows {
			add(HeadlessPageLine{Kind: "value", Text: row[0], Value: row[1]})
		}
		return out
	}
	a.headlessPageRows(m.dynamic.page.Children, add)
	// The room draws its own leaving button beside fewer than four commands.
	if f.inModRoom() {
		commands := 0
		for _, row := range m.dynamic.page.Children {
			if row.Kind == "button" {
				commands++
			}
		}
		if commands < 4 {
			on := true
			add(HeadlessPageLine{Kind: "button", Text: f.word("mods.room.exit"), On: &on})
		}
	}
	return out
}

func (a *App) headlessPageRows(rows []modui.Row, add func(HeadlessPageLine)) {
	f := a.flow
	d := f.modUI.dynamic
	for _, r := range rows {
		l := HeadlessPageLine{Kind: r.Kind, ID: r.ID, Text: r.Label}
		switch r.Kind {
		case "heading", "text":
		case "value":
			if len(r.Labels) > 0 {
				l.Value = r.Labels[0]
			}
		case "progress":
			l.Value = strconv.Itoa(r.Value) + "/" + strconv.Itoa(r.Max)
		case "button":
			on := r.Off == ""
			if len(r.Faces) > 0 {
				b := a.smallButton(r, image.Point{}, f.pageOption, false, func() {})
				state := r.Value
				if r.Setting != "" {
					state = f.pageOption(modui.Row{Kind: "button", ID: r.Setting, Value: r.Value}).Value
				}
				if state < 0 || state >= len(r.Faces) {
					state = 0
				}
				l.Text, on = r.Faces[state].Label, b.act != nil
			}
			l.Value, l.On, l.Off = r.Line, &on, r.Off
		case "list":
			chosen := d.view.Local[r.ID]
			if list := d.lists[r.ID]; list != nil {
				chosen = list.Selection()
			}
			for i, label := range r.Labels {
				row := HeadlessPageRow{Text: label, Chosen: i == chosen}
				if i < len(r.Values) {
					row.Value = r.Values[i]
				}
				l.Rows = append(l.Rows, row)
			}
		case "tabs":
			if len(r.Children) == 0 {
				continue
			}
			chosen := min(d.view.Local[r.ID], len(r.Children)-1)
			for i, tab := range r.Children {
				l.Rows = append(l.Rows, HeadlessPageRow{Text: tab.Label, Chosen: i == chosen})
			}
			add(l)
			a.headlessPageRows(r.Children[chosen].Children, add)
			continue
		case "check", "slider", "number", "select", "radio":
			o := f.pageOption(r)
			l.Text = o.Label
			switch r.Kind {
			case "check":
				on := o.Value != 0
				l.On = &on
			case "slider", "number":
				l.Value = strconv.Itoa(o.Value)
			default:
				for i, label := range r.Labels {
					l.Rows = append(l.Rows, HeadlessPageRow{Text: label, Chosen: i == o.Value})
				}
			}
		case "field":
			l.Value = d.view.Texts[r.ID]
		case "hud":
			hidden := d.hidden
			if r.Value > 0 && r.Value <= len(d.hud) {
				hidden = d.hud[r.Value-1].hidden
			}
			on := !hidden
			l.Kind, l.On = "check", &on
		case "item", "spell":
			for _, cell := range r.Cells {
				l.Rows = append(l.Rows, HeadlessPageRow{Text: cell.Name})
			}
		case "row", "panel", "window":
			a.headlessPageRows(r.Children, add)
			continue
		default:
			// A picture, a figure and a hand set show no words of the page.
			continue
		}
		add(l)
	}
}
