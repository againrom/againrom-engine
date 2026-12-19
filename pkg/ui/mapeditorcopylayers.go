package ui

import (
	"fmt"
	"image"
	"strings"
)

// CopyLayers is a set of the layers a copy of a selection box carries: the
// three cell planes and the records of each placed kind.
type CopyLayers uint8

const (
	CopyTiles CopyLayers = 1 << iota
	CopyHeights
	CopyObjects
	CopyUnits
	CopyStructures
	CopySacks
	CopyAll = CopyTiles | CopyHeights | CopyObjects | CopyUnits | CopyStructures | CopySacks
)

// copyLayer is one layer as the copy window and the profile file name it:
// the window's word, the profile's name and, for a layer of records, the
// record kind it carries.
type copyLayer struct {
	layer  CopyLayers
	word   string
	name   string
	kind   RecordKind
	record bool
}

// copyLayerRows are the layers in the window's order.
var copyLayerRows = [...]copyLayer{
	{layer: CopyTiles, word: "editor.copylayers.tiles", name: "tiles"},
	{layer: CopyHeights, word: "editor.copylayers.heights", name: "heights"},
	{layer: CopyObjects, word: "editor.copylayers.objects", name: "objects"},
	{layer: CopyUnits, word: "editor.copylayers.units", name: "units", kind: KindUnit, record: true},
	{layer: CopyStructures, word: "editor.copylayers.structures", name: "structures", kind: KindStructure, record: true},
	{layer: CopySacks, word: "editor.copylayers.sacks", name: "sacks", kind: KindSack, record: true},
}

// RecordLayer is the layer the records of kind k travel in; zero for a kind
// no layer names. A cell spell record travels with the cell's object plane.
func RecordLayer(k RecordKind) CopyLayers {
	if k == KindEnchantment {
		return CopyObjects
	}
	for _, l := range copyLayerRows {
		if l.record && l.kind == k {
			return l.layer
		}
	}
	return 0
}

// kinds are the record kinds the layers l carry.
func (l CopyLayers) kinds() []RecordKind {
	var out []RecordKind
	for _, r := range copyLayerRows {
		if r.record && l&r.layer != 0 {
			out = append(out, r.kind)
		}
	}
	if l&CopyObjects != 0 {
		out = append(out, KindEnchantment)
	}
	return out
}

// InspectionClipLayers is a clip that can keep some of its layers: Only is
// the clip with the layers l alone, its other records dropped and its other
// cell planes left out of its patch, so its paste writes those layers and
// leaves every other layer of the target as it stands; Layers is what the
// clip keeps.
type InspectionClipLayers interface {
	Layers() CopyLayers
	Only(l CopyLayers) InspectionClip
}

// clipLayers is what clip c keeps: every layer for a clip that keeps all.
func clipLayers(c InspectionClip) CopyLayers {
	if l, ok := c.(InspectionClipLayers); ok {
		return l.Layers()
	}
	return CopyAll
}

// copyPrompt is what the copy window holds: the box Ctrl+C copies, empty
// for the window opened from the Tools menu, which copies nothing and only
// keeps the choice; the layers ticked; the "don't show again" box; and the
// records of each record layer the box holds.
type copyPrompt struct {
	box    image.Rectangle
	chosen CopyLayers
	quiet  bool
	counts map[CopyLayers]int
}

// copyLayersKey is the Tools menu row that opens the window to change the
// choice.
const copyLayersKey = "copylayers"

// copyChoice is the layers Ctrl+C copies when it does not ask.
func (e *MapEditor) copyChoice() CopyLayers { return CopyAll &^ e.copySkip }

// askCopyLayers is Ctrl+C on selection box: it copies the layers kept in the
// profile when the map maker asked not to be shown the window again, else
// opens the window over the layers the box holds.
func (e *MapEditor) askCopyLayers(box image.Rectangle) error {
	if e.copyQuiet {
		return e.copyArea(box, e.copyChoice())
	}
	p := &copyPrompt{box: box, chosen: e.copyChoice(), counts: map[CopyLayers]int{}}
	for _, l := range copyLayerRows {
		if l.record {
			p.counts[l.layer] = len(e.cellRecords(box, []RecordKind{l.kind}))
		}
	}
	e.openPrompt(editorPrompt{kind: promptCopyLayers, layers: p})
	return nil
}

// openCopySettings opens the window from the Tools menu: the kept choice and
// the "don't show again" box, to change them.
func (e *MapEditor) openCopySettings() {
	e.leave(leaveDrag | leavePick)
	e.openPrompt(editorPrompt{kind: promptCopyLayers, layers: &copyPrompt{chosen: e.copyChoice(), quiet: e.copyQuiet}})
}

// shown are the layers the window lists: from the Tools menu every layer;
// over a box the cell planes and each record layer the box holds records of.
func (p *copyPrompt) shown() []copyLayer {
	var out []copyLayer
	for _, l := range copyLayerRows {
		if !p.box.Empty() && l.record && p.counts[l.layer] == 0 {
			continue
		}
		out = append(out, l)
	}
	return out
}

// ticked reports that a layer the window lists is ticked.
func (p *copyPrompt) ticked() bool {
	for _, l := range p.shown() {
		if p.chosen&l.layer != 0 {
			return true
		}
	}
	return false
}

// head is layer l's row head: its word, and over a box the count of its
// records.
func (e *MapEditor) copyLayerHead(p *copyPrompt, l copyLayer) string {
	head := e.word(l.word)
	if n, ok := p.counts[l.layer]; ok && l.record {
		head = fmt.Sprintf("%s (%d)", head, n)
	}
	return head
}

// copyLayersSpec is the copy window as a question: a check box per layer
// the window lists, the "don't show again" box under them, and Copy (Save
// from the Tools menu) and Cancel. Copy takes no press with no layer ticked.
func (e *MapEditor) copyLayersSpec() popupSpec {
	p := e.prompt.layers
	if p == nil {
		p = &copyPrompt{chosen: e.copyChoice()}
	}
	g := &popupGrid{Cols: 1, HeadFlat: true}
	box := func(head string, on bool) {
		g.RowHeads = append(g.RowHeads, head)
		g.Cells = append(g.Cells, popupGridCell{Pressed: on, Ticked: on, Tip: head})
	}
	for _, l := range p.shown() {
		box(e.copyLayerHead(p, l), p.chosen&l.layer != 0)
	}
	box(e.word("editor.copylayers.quiet"), p.quiet)
	g.Rows = len(g.RowHeads)
	q := question{title: fmt.Sprintf(e.word("editor.copylayers.title"), p.box.Dx(), p.box.Dy()), help: e.word("editor.copylayers.title.help"),
		grid: g, state: true, notes: []string{e.word("editor.copylayers.later")},
		buttons: []string{e.word("editor.copylayers.copy"), e.word("editor.button.cancel")}, disabled: []bool{!p.ticked(), false}}
	if p.box.Empty() {
		q.title, q.help, q.notes = e.word("editor.copylayers.settings"), e.word("editor.copylayers.settings.help"), nil
		q.buttons[0], q.disabled[0] = e.word("editor.copylayers.save"), false
	}
	return e.questionSpec(q)
}

// copyLayersPress is a press on the copy window: a box switches, Copy or
// Save goes, Cancel and the cross copy nothing.
func (e *MapEditor) copyLayersPress(at image.Point) {
	s, _ := e.promptSpec()
	part, n := layoutPopup(s, e.font, e.bodyFont()).hit(at)
	switch {
	case part == popupClose || part == popupButton && n == 1:
		e.cancelPopup()
	case part == popupButton && n == 0:
		_ = e.copyLayersGo()
	case part == popupGridPart:
		e.copyLayersSwitch(n)
	}
}

// copyLayersSwitch switches the box of the window's row.
func (e *MapEditor) copyLayersSwitch(row int) {
	p := e.prompt.layers
	if p == nil {
		return
	}
	shown := p.shown()
	switch {
	case row >= 0 && row < len(shown):
		p.chosen ^= shown[row].layer
	case row == len(shown):
		p.quiet = !p.quiet
	}
}

// copyLayersGo keeps the window's choice in the editor's profile, the layers
// ticked and the "don't show again" box, and over a box copies those layers.
// The layers the window does not list keep their kept state.
func (e *MapEditor) copyLayersGo() error {
	p := e.prompt.layers
	if p == nil || !p.box.Empty() && !p.ticked() {
		return nil
	}
	e.copySkip, e.copyQuiet = CopyAll&^p.chosen, p.quiet
	e.savePanels()
	e.leave(leavePrompt)
	if p.box.Empty() {
		e.noteSelection(fmt.Sprintf(e.word("editor.copylayers.kept"), e.copyLayerNames(e.copyChoice())), nil)
		return nil
	}
	return e.copyArea(p.box, e.copyChoice())
}

// copyLayerNames names the layers l, joined by commas.
func (e *MapEditor) copyLayerNames(l CopyLayers) string {
	var names []string
	for _, r := range copyLayerRows {
		if l&r.layer != 0 {
			names = append(names, e.word(r.word))
		}
	}
	return strings.Join(names, ", ")
}

// copyArea copies the layers l of selection box: the records of the record
// layers whose cell the box holds and the chosen cell planes of its cells,
// as one clip the paste brush then carries.
func (e *MapEditor) copyArea(box image.Rectangle, l CopyLayers) error {
	refs := e.cellRecords(box, l.kinds())
	if len(l.kinds()) == 0 {
		refs = nil
	}
	clip, note, err := e.copyOf(refs, box)
	if err != nil {
		e.message = err.Error()
		return err
	}
	if c, ok := clip.(InspectionClipLayers); ok && l != CopyAll {
		clip = c.Only(l)
		note = fmt.Sprintf(e.word("editor.copylayers.copied"), box.Dx(), box.Dy(), e.copyLayerNames(l), len(refs))
	}
	if clip == nil || clip.Len() == 0 {
		e.noteSelection(e.word("editor.copylayers.empty"), nil)
		return nil
	}
	e.selection.clip = clip
	e.noteSelection(note, nil)
	return nil
}
