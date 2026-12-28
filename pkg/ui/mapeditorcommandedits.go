package ui

import (
	"againrom/pkg/words"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// The command table's edits of several records at once, a group, a shop, a
// message, a dialogue, a trigger area and a script goal. Each apply method makes the host
// call the window's route made and adopts what the host returns as that
// route did. The window passes the state it holds (the selection, the copy,
// the message's cards, the chosen goal) as the command's values; MCP passes
// the same values as named arguments.

// recordsMove is records moved by Offset cells.
type recordsMove struct {
	Refs   []RecordRef
	Offset image.Point
}

// areaMove is records and the objects of Box moved by Offset cells.
type areaMove struct {
	Refs   []RecordRef
	Box    image.Rectangle
	Offset image.Point
}

// recordsPaste is a copy pasted with its top-left on Cell.
type recordsPaste struct {
	Clip InspectionClip
	Cell image.Point
}

// adoptedGroup takes a group edit as the window takes it: its document, the
// records it leaves selected and its note.
func (e *MapEditor) adoptedGroup(r SelectionEdit, err error) (editorChange, error) {
	if err := e.adoptSelection(r, err); err != nil {
		return editorChange{}, err
	}
	return editorChange{doc: r.Doc, group: &r}, nil
}

func (e *MapEditor) commandMoveRecords(m recordsMove) (editorChange, error) {
	h, ok := e.selectionHost()
	if !ok {
		return editorChange{}, errNoEditHost
	}
	return e.adoptedGroup(h.MoveRecords(m.Refs, m.Offset))
}

func (e *MapEditor) commandDeleteRecords(refs []RecordRef) (editorChange, error) {
	h, ok := e.selectionHost()
	if !ok {
		return editorChange{}, errNoEditHost
	}
	r, err := h.DeleteRecords(refs)
	return e.adoptedGroup(r, err)
}

func (e *MapEditor) commandPaste(p recordsPaste) (editorChange, error) {
	h, ok := e.selectionHost()
	if !ok {
		return editorChange{}, errNoEditHost
	}
	return e.adoptedGroup(h.PasteRecords(p.Clip, p.Cell))
}

func (e *MapEditor) commandMoveArea(m areaMove) (editorChange, error) {
	h, _ := e.selectionHost()
	area, ok := Seam[InspectionAreaCopy](h)
	if !ok {
		return editorChange{}, errNoEditHost
	}
	return e.adoptedGroup(area.MoveArea(m.Refs, m.Box, m.Offset))
}

// copyOf is what Ctrl+C keeps: the records refs, or with a box the box's
// tiles, heights and objects with the records refs.
func (e *MapEditor) copyOf(refs []RecordRef, box image.Rectangle) (InspectionClip, string, error) {
	h, ok := e.selectionHost()
	if !ok {
		return nil, "", errNoEditHost
	}
	if box.Empty() {
		return h.CopyRecords(refs)
	}
	area, ok := Seam[InspectionAreaCopy](h)
	if !ok {
		return nil, "", errNoEditHost
	}
	return area.CopyArea(refs, box)
}

// unitsGroup is units given group Group, 0 taking them out of their groups.
type unitsGroup struct {
	Units []RecordRef
	Group int
}

func (e *MapEditor) commandSetUnitsGroup(g unitsGroup) (editorChange, error) {
	h, ok := e.groupsHost()
	if !ok {
		return editorChange{}, errNoEditHost
	}
	next, err := h.SetUnitsGroup(g.Units, g.Group)
	if err != nil {
		return editorChange{}, err
	}
	return e.adopted(next, nil)
}

func (e *MapEditor) commandAddStock(owner RecordRef) (editorChange, error) {
	host, ok := Seam[InspectionStock](e.doc.Edits)
	if !ok {
		return editorChange{}, errNoEditHost
	}
	old := e.doc
	next, err := host.AddStock(owner)
	if err != nil {
		return editorChange{}, err
	}
	var ref *RecordRef
	if next != nil {
		ref = newestOf(next, owner.Kind.grownStock(old, next))
	}
	return e.adopted(next, ref)
}

// itemRecipe is item Item's recipe added to a stock or sack.
type itemRecipe struct {
	Kind  RecordKind
	Index int
	Item  int64
}

func (e *MapEditor) commandAddItemRecipe(r itemRecipe) (editorChange, error) {
	host, ok := Seam[InspectionRecords](e.doc.Edits)
	if !ok {
		return editorChange{}, errNoEditHost
	}
	next, err := host.AddItemRecipe(r.Kind, r.Index, r.Item)
	if err != nil {
		return editorChange{}, err
	}
	var ref *RecordRef
	if next != nil {
		ref = newestOf(next, KindEnchantment)
	}
	return e.adopted(next, ref)
}

// messageWrite is a message's parts written on Page. With Owner the owner is
// pointed at Page in the same edit, or at a new page when Page is
// NewMessagePage.
type messageWrite struct {
	Owner *InspectionMessageOwner
	Page  uint32
	Parts []InspectionMessagePart
	// Units are the parts whose speaker is a unit, by part, each its unit.
	Units map[int]int
}

func (e *MapEditor) commandWriteMessage(w messageWrite) (editorChange, error) {
	host, ok := Seam[InspectionMessages](e.doc.Edits)
	if !ok {
		return editorChange{}, errNoEditHost
	}
	page := w.Page
	var next *InspectionDocument
	err := e.inOneStep(func() error {
		made, err := e.unitSpeakers(w.Units, func(at int, id int64) { w.Parts[at].Speaker = id })
		if err != nil {
			return err
		}
		switch {
		case w.Owner == nil:
			next, err = host.SetMessageParts(w.Page, w.Parts)
		case w.Page == NewMessagePage:
			next, page, err = host.CreateMessageParts(*w.Owner, w.Parts)
		default:
			next, err = host.PointMessageParts(*w.Owner, w.Page, w.Parts)
		}
		if err != nil {
			e.dropUnitSpeakers(made)
		}
		return err
	})
	if err != nil {
		return editorChange{}, err
	}
	var ref *RecordRef
	switch {
	case next == nil || w.Owner == nil:
	case recordKinds[w.Owner.Kind].pageAdopts != "":
		ref = newestOf(next, recordKinds[w.Owner.Kind].pageAdopts)
	case recordKinds[w.Owner.Kind].pageNewAdopts && w.Owner.Index < 0:
		ref = newestOf(next, w.Owner.Kind)
	default:
		ref = &RecordRef{Kind: w.Owner.Kind, Index: w.Owner.Index}
	}
	ch, _ := e.adopted(next, ref)
	ch.page = &page
	return ch, nil
}

// dialogueWrite is dialogue Name written from Data: with Owner the owner's
// planned trigger, whose action starts it, is written in the same edit.
type dialogueWrite struct {
	Name  string
	Data  DialogueData
	Owner *InspectionMessageOwner
	// Units are the nodes whose speaker is a unit, by node, each its unit.
	Units map[int]int
	// Folder is the folder of the open mod that holds the file, "" the open
	// map's own (dialogueHostIn).
	Folder string
}

// commandWriteDialogue writes a dialogue file, or replaces the file of that
// name in place, as the dialogue window's Apply does: a draft that breaks a
// file check is refused with every check in words, nothing written.
func (e *MapEditor) commandWriteDialogue(w dialogueWrite) (editorChange, error) {
	host, ok := e.dialogueHostIn(w.Folder)
	if !ok {
		return editorChange{}, errNoEditHost
	}
	var checks []string
	for _, i := range host.DialogueIssues(w.Data) {
		checks = append(checks, e.dialogueIssueText(i, w.Data))
	}
	if len(checks) > 0 {
		return editorChange{}, errors.New(strings.Join(checks, "\n"))
	}
	var next *InspectionDocument
	err := e.inOneStep(func() error {
		made, err := e.unitSpeakers(w.Units, func(at int, id int64) {
			w.Data.Nodes[at].Speaks, w.Data.Nodes[at].Speaker = true, int(id)
		})
		if err != nil {
			return err
		}
		if w.Owner != nil {
			next, err = host.WriteDialogueFor(*w.Owner, w.Name, w.Data)
		} else {
			next, err = host.WriteDialogue(w.Name, w.Data)
		}
		if err != nil {
			e.dropUnitSpeakers(made)
		}
		return err
	})
	if err != nil {
		return editorChange{}, err
	}
	var ref *RecordRef
	if w.Owner != nil && next != nil {
		ref = &RecordRef{Kind: KindTrigger, Index: w.Owner.Index}
		if w.Owner.Index < 0 {
			ref = newestOf(next, KindTrigger)
		}
	}
	return e.adopted(next, ref)
}

// commandDeleteDialogue removes dialogue name and the nodes only it names, as
// the dialogue window's Delete does; a dialogue a trigger starts is refused,
// the refusal naming the triggers and their actions.
func (e *MapEditor) commandDeleteDialogue(ref DialogueRef) (editorChange, error) {
	host, ok := e.dialogueHostIn(ref.Folder)
	if !ok {
		return editorChange{}, errNoEditHost
	}
	next, err := host.RemoveDialogue(ref.Name)
	if err != nil {
		return editorChange{}, err
	}
	return e.adopted(next, nil)
}

// boxArea is a box condition over Box's cells joined to trigger Trigger, or
// to a new trigger when Trigger is -1.
type boxArea struct {
	Box     image.Rectangle
	Trigger int
}

func (e *MapEditor) commandAddBoxArea(a boxArea) (editorChange, error) {
	host, ok := Seam[InspectionAreaAuthor](e.doc.Edits)
	if !ok {
		return editorChange{}, errNoEditHost
	}
	next, err := host.AddBoxArea(a.Box, a.Trigger)
	if err != nil {
		return editorChange{}, err
	}
	var ref *RecordRef
	if next != nil && next.Script != nil {
		t := a.Trigger
		if t < 0 {
			t = len(next.Script.Triggers) - 1
		}
		ref = &RecordRef{Kind: KindTrigger, Index: t}
	}
	return e.adopted(next, ref)
}

// commandCopyTrigger copies trigger index right after it as one edit; the
// change names the copy.
func (e *MapEditor) commandCopyTrigger(index int) (editorChange, error) {
	host, ok := Seam[InspectionTriggerCopy](e.doc.Edits)
	if !ok {
		return editorChange{}, errNoEditHost
	}
	next, err := host.CopyTrigger(index)
	if err != nil {
		return editorChange{}, err
	}
	var ref *RecordRef
	if next != nil {
		ref = &next.AddedRecord
	}
	return e.adopted(next, ref)
}

func (e *MapEditor) decodeCopyTrigger(raw json.RawMessage) (int, error) {
	a, err := decodeArgs[struct{ Index int }](raw, mapKeys("index"))
	if err != nil {
		return 0, err
	}
	if _, ok := Seam[InspectionTriggerCopy](e.doc.Edits); !ok || e.doc.Script == nil {
		return 0, errNoEditHost
	}
	if a.Index < 0 || a.Index >= len(e.doc.Script.Triggers) {
		return 0, words.Refuse("editor.refusal.map_has_no_trigger", a.Index)
	}
	return a.Index, nil
}

// goalTarget is script goal Goal pointed at Target.
type goalTarget struct {
	Goal   int
	Target RecordRef
}

func (e *MapEditor) commandSetGoalTarget(g goalTarget) (editorChange, error) {
	s, ok := e.script()
	if !ok {
		return editorChange{}, errNoEditHost
	}
	next, err := s.SetGoalTarget(g.Goal, g.Target.Kind, g.Target.Index)
	if err != nil {
		return editorChange{}, err
	}
	return e.adopted(next, &g.Target)
}

// addValue is a new record: one its kind's steps assemble, or
// a message action with its new page.
type addValue struct {
	record  InspectionNewRecord
	message *messageWrite
}

func (e *MapEditor) commandAdd(v addValue) (editorChange, error) {
	if v.message != nil {
		return e.commandWriteMessage(*v.message)
	}
	return e.commandAddRecord(v.record)
}

// The decoders of these commands.

func recordRefsArg(help string) map[string]any {
	return map[string]any{"type": "array", "description": help, "minItems": 1,
		"items": map[string]any{"oneOf": []any{textArg("Kind/index"), map[string]any{"type": "object", "additionalProperties": false, "required": []string{"kind", "index"},
			"properties": map[string]any{"kind": textArg("Record kind"), "index": intArg("Record index")}}}}}
}

func areaArg(help string) map[string]any {
	return pairArg(help+": x0,y0,x1,y1, both corners included", 4)
}

func messagePartsArg() map[string]any {
	return map[string]any{"type": "array", "description": "The message's parts in order, as the message editor's cards: a part the page has by its source (messages lists them), a new part without; a part of the page left out is struck", "minItems": 1,
		"items": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"body"}, "properties": map[string]any{
			"source": intArg("The page's part, from messages; omitted or -1 for a new part"), "body": textArg("The part's text"),
			"speaker": intArg("Speaker, from the speakers messages lists; default -1, none"), "speaker_unit": unitSpeakerArg()}}}
}

// unitSpeakerArg is a speaker named by a unit of the open map instead of a
// record number.
func unitSpeakerArg() map[string]any {
	return intArg("Unit index, instead of speaker: the line shows that unit itself, through the speaker record bound to it, which make speaker writes into the map, in the same undo step, when the unit has none. The unit needs a script number no other unit of the map holds")
}

// unitSpeakers sets, through set, the speaker of each part or node at of
// units to the record bound to its unit, which make speaker writes for a unit
// that has none, in the order of at. It answers how many records it wrote,
// one undo step each; a refusal takes those back.
func (e *MapEditor) unitSpeakers(units map[int]int, set func(at int, speaker int64)) (int, error) {
	if len(units) == 0 {
		return 0, nil
	}
	host, ok := Seam[InspectionUnitSpeakers](e.doc.Edits)
	if !ok {
		return 0, words.Refuse("editor.refusal.map_binds_no_speaker")
	}
	made := 0
	for _, at := range slices.Sorted(maps.Keys(units)) {
		id, wrote, err := host.UnitSpeakerRecord(units[at])
		if err != nil {
			e.dropUnitSpeakers(made)
			return 0, err
		}
		if wrote {
			made++
		}
		set(at, id)
	}
	return made, nil
}

// dropUnitSpeakers undoes the last made records unitSpeakers wrote, for a
// write that failed after them.
func (e *MapEditor) dropUnitSpeakers(made int) {
	for ; made > 0; made-- {
		if _, err := e.doc.Edits.Undo(); err != nil {
			return
		}
	}
}

// unitSpeakerOf checks a speaker given by unit: one of speaker and unit, and
// the unit a unit record of the map.
func (e *MapEditor) unitSpeakerOf(speaker bool, unit *int) (int, bool, error) {
	if unit == nil {
		return 0, false, nil
	}
	if speaker {
		return 0, false, words.Refuse("editor.refusal.give_speaker_speaker_unit")
	}
	if _, err := e.recordOf(KindUnit, *unit); err != nil {
		return 0, false, err
	}
	return *unit, true, nil
}

// groupRefs checks refs as a selection takes them: each a unit, structure or
// sack on the map, named once.
func (e *MapEditor) groupRefs(refs []RecordRef) ([]RecordRef, error) {
	if len(refs) == 0 {
		return nil, words.Refuse("editor.refusal.records_must_name_least")
	}
	for i, ref := range refs {
		r, err := e.recordOf(ref.Kind, ref.Index)
		if err != nil {
			return nil, err
		}
		if !e.takesSelection(r.Kind) || !r.Spatial {
			return nil, words.Refuse("editor.refusal.selection_takes_no_record", ref.Kind)
		}
		if slices.Contains(refs[:i], ref) {
			return nil, words.Refuse("editor.refusal.named_twice", ref.Kind, ref.Index)
		}
	}
	return refs, nil
}

// boxOf is the cell rectangle of x0,y0,x1,y1, both corners on the map.
func (e *MapEditor) boxOf(c []int) (image.Rectangle, error) {
	if len(c) != 4 || c[2] < c[0] || c[3] < c[1] {
		return image.Rectangle{}, words.Refuse("editor.refusal.area_x_y_x")
	}
	for _, p := range [][2]int{{c[0], c[1]}, {c[2], c[3]}} {
		if _, err := e.cellOn(p[0], p[1]); err != nil {
			return image.Rectangle{}, err
		}
	}
	return image.Rect(c[0], c[1], c[2]+1, c[3]+1), nil
}

func (e *MapEditor) decodeMoveRecords(raw json.RawMessage) (recordsMove, error) {
	a, err := decodeArgs[struct {
		Records []RecordRef
		DX, DY  int
	}](raw, mapKeys("records dx dy"))
	if err != nil {
		return recordsMove{}, err
	}
	if _, ok := e.selectionHost(); !ok {
		return recordsMove{}, errNoEditHost
	}
	refs, err := e.groupRefs(a.Records)
	if err != nil {
		return recordsMove{}, err
	}
	return recordsMove{Refs: refs, Offset: image.Pt(a.DX, a.DY)}, nil
}

func (e *MapEditor) decodeDeleteRecords(raw json.RawMessage) ([]RecordRef, error) {
	a, err := decodeArgs[struct{ Records []RecordRef }](raw, mapKeys("records"))
	if err != nil {
		return nil, err
	}
	if _, ok := e.selectionHost(); !ok {
		return nil, errNoEditHost
	}
	return e.groupRefs(a.Records)
}

func (e *MapEditor) decodeCopyRecords(raw json.RawMessage) (recordsPaste, error) {
	a, err := decodeArgs[struct {
		Records []RecordRef
		Area    []int
		X, Y    int
	}](raw, mapKeys("?records ?area x y"))
	if err != nil {
		return recordsPaste{}, err
	}
	clip, err := e.clipOf("copy", a.Records, a.Area)
	if err != nil {
		return recordsPaste{}, err
	}
	cell, err := e.cellOn(a.X, a.Y)
	return recordsPaste{Clip: clip, Cell: cell}, err
}

// clipOf is what Ctrl+C keeps of the map shown: the records refs, or the
// area x0,y0,x1,y1 with its tiles, heights, objects and records.
func (e *MapEditor) clipOf(command string, records []RecordRef, area []int) (InspectionClip, error) {
	if (records == nil) == (area == nil) {
		return nil, words.Refuse("editor.refusal.takes_records_area", command)
	}
	var refs []RecordRef
	var box image.Rectangle
	var err error
	if area != nil {
		if _, ok := Seam[InspectionAreaCopy](e.doc.Edits); !ok {
			return nil, words.Refuse("editor.refusal.map_copies_records_areas")
		}
		if box, err = e.boxOf(area); err != nil {
			return nil, err
		}
		refs = e.cellRecords(box, nil)
	} else if refs, err = e.groupRefs(records); err != nil {
		return nil, err
	}
	clip, _, err := e.copyOf(refs, box)
	if err != nil {
		return nil, err
	}
	if clip == nil || clip.Len() == 0 {
		return nil, words.Refuse("editor.refusal.copy_holds_no_record")
	}
	return clip, nil
}

func (e *MapEditor) decodeMoveArea(raw json.RawMessage) (areaMove, error) {
	a, err := decodeArgs[struct {
		Area    []int
		DX, DY  int
		Records []RecordRef
	}](raw, mapKeys("area dx dy ?records"))
	if err != nil {
		return areaMove{}, err
	}
	if _, ok := Seam[InspectionAreaCopy](e.doc.Edits); !ok {
		return areaMove{}, errNoEditHost
	}
	box, err := e.boxOf(a.Area)
	if err != nil {
		return areaMove{}, err
	}
	m := areaMove{Box: box, Offset: image.Pt(a.DX, a.DY), Refs: e.cellRecords(box, nil)}
	if a.Records != nil {
		if m.Refs, err = e.groupRefs(a.Records); err != nil {
			return m, err
		}
		for _, ref := range m.Refs {
			if r, _ := e.recordOf(ref.Kind, ref.Index); !r.Cell.In(box) {
				return m, words.Refuse("editor.refusal.does_stand_area", ref.Kind, ref.Index)
			}
		}
	}
	if moved := box.Add(m.Offset); !moved.In(image.Rect(0, 0, e.doc.Width, e.doc.Height)) {
		return m, words.Refuse("editor.refusal.area_moved_leaves_map", a.DX, a.DY)
	}
	return m, nil
}

func (e *MapEditor) decodeSetUnitsGroup(raw json.RawMessage) (unitsGroup, error) {
	a, err := decodeArgs[struct {
		Units []int
		Group int
	}](raw, mapKeys(groupKeys))
	if err != nil {
		return unitsGroup{}, err
	}
	h, ok := e.groupsHost()
	if !ok {
		return unitsGroup{}, errNoEditHost
	}
	if len(a.Units) == 0 {
		return unitsGroup{}, words.Refuse("editor.refusal.units_must_name_least")
	}
	g := unitsGroup{Group: a.Group}
	player := 0
	for i, u := range a.Units {
		r, err := e.recordOf(KindUnit, u)
		if err != nil {
			return g, err
		}
		if i == 0 {
			player = r.Player
		}
		if slices.Contains(a.Units[:i], u) {
			return g, words.Refuse("editor.refusal.unit_named_twice", u)
		}
		g.Units = append(g.Units, RecordRef{Kind: KindUnit, Index: u})
	}
	switch {
	case a.Group == -1:
		g.Group = h.FreeGroupOf(player)
	case a.Group < 0:
		return g, words.Refuse("editor.refusal.group_number_take_units")
	}
	return g, nil
}

func (e *MapEditor) decodeAddStock(raw json.RawMessage) (RecordRef, error) {
	a, err := decodeArgs[struct{ Unit, Structure *int }](raw, mapKeys(relationsKeys))
	if err != nil {
		return RecordRef{}, err
	}
	if _, ok := Seam[InspectionStock](e.doc.Edits); !ok {
		return RecordRef{}, errNoEditHost
	}
	if (a.Unit == nil) == (a.Structure == nil) {
		return RecordRef{}, words.Refuse("editor.refusal.stock_owner")
	}
	kind, index := KindUnit, a.Unit
	if a.Structure != nil {
		kind, index = KindStructure, a.Structure
	}
	_, err = e.recordOf(kind, *index)
	return RecordRef{Kind: kind, Index: *index}, err
}

func (e *MapEditor) decodeAddItemRecipe(raw json.RawMessage) (itemRecipe, error) {
	a, err := decodeArgs[itemRecipe](raw, mapKeys("kind index item"))
	if err != nil {
		return a, err
	}
	if _, ok := Seam[InspectionRecords](e.doc.Edits); !ok {
		return a, errNoEditHost
	}
	if !recordKinds[a.Kind].recipes {
		return a, words.Refuse("editor.refusal.recipe_goes_stock_sack")
	}
	_, err = e.recordOf(a.Kind, a.Index)
	return a, err
}

type messagePartArgs struct {
	Source      *int
	Body        string
	Speaker     *int64
	SpeakerUnit *int `json:"speaker_unit"`
}

// messageParts are the parts args name on page as the message editor's
// cards hold them: a part of the page keeps its source, number and tag; the
// first new part of a page that has no parts yet takes the page's first card;
// every other new part is numbered as the editor's "+" numbers a card. units
// are the parts whose speaker is a unit, by part, each its unit.
func (e *MapEditor) messageParts(host InspectionMessages, page uint32, args []messagePartArgs) (_ []InspectionMessagePart, units map[int]int, _ error) {
	if len(args) == 0 {
		return nil, nil, words.Refuse("editor.refusal.parts_must_name_least")
	}
	current := messageTags(host.MessageParts(page))
	if len(current) == 0 {
		return nil, nil, words.Refuse("editor.refusal.map_has_no_message_page", page)
	}
	next := 0
	for _, c := range current {
		next = min(next, c.Number)
	}
	var out []InspectionMessagePart
	used := map[int]bool{}
	for i, p := range args {
		part := InspectionMessagePart{Source: -1, Body: p.Body, Speaker: -1}
		if p.Speaker != nil {
			part.Speaker = *p.Speaker
		}
		unit, byUnit, err := e.unitSpeakerOf(p.Speaker != nil, p.SpeakerUnit)
		if err != nil {
			return nil, nil, words.Refuse("editor.refusal.part", i+1, err)
		}
		if byUnit {
			if units == nil {
				units = map[int]int{}
			}
			units[i] = unit
		}
		switch {
		case p.Source != nil && *p.Source >= 0:
			at := slices.IndexFunc(current, func(c InspectionMessagePart) bool { return c.Source == *p.Source })
			if at < 0 || used[*p.Source] {
				if page == NewMessagePage {
					return nil, nil, words.Refuse("editor.refusal.part_source_new_page", *p.Source)
				}
				return nil, nil, words.Refuse("editor.refusal.part_source_part_page", *p.Source, page)
			}
			used[*p.Source] = true
			part.Source, part.Number, part.Tag = current[at].Source, current[at].Number, current[at].Tag
		case p.Source != nil && *p.Source < -1:
			return nil, nil, words.Refuse("editor.refusal.part_source_part", *p.Source)
		case i == 0 && current[0].Source < 0:
			part.Number = current[0].Number
		default:
			next--
			part.Number = next
		}
		out = append(out, part)
	}
	return out, units, nil
}

func (e *MapEditor) decodeWriteMessage(raw json.RawMessage) (messageWrite, error) {
	a, err := decodeArgs[struct {
		Page   *int64
		Action *int
		Parts  []messagePartArgs
	}](raw, mapKeys("?page ?action parts"))
	if err != nil {
		return messageWrite{}, err
	}
	host, ok := Seam[InspectionMessages](e.doc.Edits)
	if !ok {
		return messageWrite{}, errNoEditHost
	}
	if a.Page == nil && a.Action == nil {
		return messageWrite{}, words.Refuse("editor.refusal.write_message_needs_page")
	}
	w := messageWrite{Page: NewMessagePage}
	if a.Action != nil {
		if _, err := e.recordOf(KindAction, *a.Action); err != nil {
			return w, err
		}
		w.Owner = &InspectionMessageOwner{Kind: KindAction, Index: *a.Action, Key: "value0"}
	}
	if a.Page != nil {
		if *a.Page <= 0 || *a.Page >= int64(NewMessagePage) {
			return w, words.Refuse("editor.refusal.map_has_no_message_page", *a.Page)
		}
		w.Page = uint32(*a.Page)
	}
	w.Parts, w.Units, err = e.messageParts(host, w.Page, a.Parts)
	return w, err
}

func (e *MapEditor) decodeAddBoxArea(raw json.RawMessage) (boxArea, error) {
	a, err := decodeArgs[struct {
		Area    []int
		Trigger *int
	}](raw, mapKeys(boxKeys))
	if err != nil {
		return boxArea{}, err
	}
	if _, ok := Seam[InspectionAreaAuthor](e.doc.Edits); !ok || e.doc.Script == nil {
		return boxArea{}, errNoEditHost
	}
	b := boxArea{Trigger: -1}
	if b.Box, err = e.boxOf(a.Area); err != nil {
		return b, err
	}
	if a.Trigger != nil {
		b.Trigger = *a.Trigger
	}
	triggers := e.doc.Script.Triggers
	switch {
	case b.Trigger < -1 || b.Trigger >= len(triggers):
		return b, words.Refuse("editor.refusal.map_has_no_trigger", b.Trigger)
	case b.Trigger >= 0 && !freePair(triggers[b.Trigger], e.doc.Script):
		return b, words.Refuse("editor.area.full", b.Trigger+1)
	}
	return b, nil
}

func (e *MapEditor) decodeSetGoalTarget(raw json.RawMessage) (goalTarget, error) {
	a, err := decodeArgs[struct {
		Goal  int
		Kind  RecordKind
		Index int
	}](raw, mapKeys("goal kind index"))
	if err != nil {
		return goalTarget{}, err
	}
	s, ok := e.script()
	if !ok {
		return goalTarget{}, errNoEditHost
	}
	goals := s.Goals()
	if a.Goal < 0 || a.Goal >= len(goals) || goals[a.Goal].Pick == "" {
		return goalTarget{}, words.Refuse("editor.refusal.goal_takes_no_target", a.Goal)
	}
	if pick := goals[a.Goal].Pick; a.Kind != pick {
		return goalTarget{}, words.Refuse("editor.refusal.goal_takes", a.Goal, pick)
	}
	_, err = e.recordOf(a.Kind, a.Index)
	return goalTarget{Goal: a.Goal, Target: RecordRef{Kind: a.Kind, Index: a.Index}}, err
}

// forestArgs is paint's forest: the object classes, the share of the
// covered cells in per cent, and thinning.
type forestArgs struct {
	Kinds []int
	Share *int
	Thin  bool
}

// forestOf is the forest of a stroke as the Forest grid sends it: the
// classes in the grid's order, each one the grid offers.
func (e *MapEditor) forestOf(a forestArgs) (BrushForest, error) {
	f := BrushForest{Share: forestShares[1], Thin: a.Thin}
	if a.Share != nil {
		if *a.Share < 1 || *a.Share > 100 {
			return f, words.Refuse("editor.refusal.forest_share_per_cent")
		}
		f.Share = *a.Share
	}
	offered := e.forestKinds()
	for i, k := range a.Kinds {
		if !slices.ContainsFunc(offered, func(o BrushObject) bool { return o.Code == k }) || slices.Contains(a.Kinds[:i], k) {
			return f, words.Refuse("editor.refusal.forest_kind_object_class", k)
		}
	}
	for _, o := range offered {
		if slices.Contains(a.Kinds, o.Code) {
			f.Kinds = append(f.Kinds, o.Code)
		}
	}
	if len(f.Kinds) == 0 {
		return f, words.Refuse("editor.refusal.forest_kinds_must_name")
	}
	return f, nil
}

func forestArg() map[string]any {
	return map[string]any{"type": "object", "additionalProperties": false, "required": []string{"kinds"},
		"description": "Objects plane: a Forest stroke, which plants the classes over a share of the covered cells, or with thin removes them; value is then left out",
		"properties": map[string]any{"kinds": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "minItems": 1, "description": "Object codes from brushes"},
			"share": intArg("Share of the covered cells, 1..100 per cent; default 25"), "thin": boolArg("Remove the classes instead of planting them")}}
}

// recordsApply is a batch's values: the records a rule or a list
// names, and the one edit each takes: Fields set, a move by Offset, or
// Delete; Dry answers what each would change and changes nothing.
type recordsApply struct {
	Refs      []RecordRef
	Fields    []fieldArgs
	PerRecord map[RecordRef][]fieldArgs
	Proposed  json.RawMessage
	Offset    *image.Point
	Delete    bool
	Dry       bool
}

// recordStep is one record's part of a batch: what it changes, the
// per-record command that changes it, or why the record refuses.
type recordStep struct {
	report  map[string]any
	edit    func() error
	refusal error
}

func (e *MapEditor) decodeApplyToRecords(raw json.RawMessage) (recordsApply, error) {
	a, err := decodeArgs[struct {
		Rule    *recordRule
		Records []RecordRef
		Fields  json.RawMessage
		Move    []int
		Delete  bool
		Dry     bool
	}](raw, mapKeys("?records ?rule ?fields ?move ?delete ?dry"))
	if err != nil {
		return recordsApply{}, err
	}
	if (a.Rule == nil) == (a.Records == nil) {
		return recordsApply{}, words.Refuse("editor.refusal.name_records_rule_records")
	}
	if n := len(slices.DeleteFunc([]bool{a.Fields != nil, a.Move != nil, a.Delete}, func(b bool) bool { return !b })); n != 1 {
		return recordsApply{}, words.Refuse("editor.refusal.give_one_set_move")
	}
	out := recordsApply{Proposed: a.Fields, Delete: a.Delete, Dry: a.Dry, Refs: a.Records}
	if a.Fields != nil {
		fields, err := addressFields(a.Fields)
		if err != nil {
			return out, err
		}
		if len(fields) == 0 {
			return out, words.Refuse("editor.refusal.set_must_name_least")
		}
	}
	if a.Move != nil {
		if len(a.Move) != 2 || a.Move[0] == 0 && a.Move[1] == 0 {
			return out, words.Refuse("editor.refusal.move_dx_dy_cells")
		}
		off := image.Pt(a.Move[0], a.Move[1])
		out.Offset = &off
	}
	if a.Rule != nil {
		s, err := e.selectionOf(*a.Rule)
		if err != nil {
			return out, err
		}
		out.Refs, _ = e.ruleRecords(s)
	}
	for i, ref := range out.Refs {
		if _, err := e.recordOf(ref.Kind, ref.Index); err != nil {
			return out, err
		}
		if slices.Contains(out.Refs[:i], ref) {
			return out, words.Refuse("editor.refusal.named_twice", ref.Kind, ref.Index)
		}
	}
	if len(out.Refs) == 0 {
		return out, words.Refuse("editor.refusal.rule_selects_no_record")
	}
	return out, nil
}

// recordSteps are a's records in the order their commands run: a move takes
// the record furthest along the offset first, so a record moves onto cells
// the others have left; a delete takes the highest index of each kind first,
// as Del on a selection does, so the lower indices still name their records.
func (e *MapEditor) recordSteps(a recordsApply) []recordStep {
	refs := slices.Clone(a.Refs)
	cell := func(ref RecordRef) image.Point { r, _ := e.recordOf(ref.Kind, ref.Index); return r.Cell }
	switch {
	case a.Offset != nil:
		along := func(ref RecordRef) int { c := cell(ref); return c.X*a.Offset.X + c.Y*a.Offset.Y }
		slices.SortStableFunc(refs, func(x, y RecordRef) int { return along(y) - along(x) })
	case a.Delete:
		slices.SortStableFunc(refs, func(x, y RecordRef) int {
			if x.Kind != y.Kind {
				return strings.Compare(string(x.Kind), string(y.Kind))
			}
			return y.Index - x.Index
		})
	}
	steps := make([]recordStep, 0, len(refs))
	for _, ref := range refs {
		r, _ := e.recordOf(ref.Kind, ref.Index)
		st := recordStep{report: map[string]any{"at": recordPath(ref), "kind": ref.Kind, "index": ref.Index}}
		switch {
		case a.Fields != nil || a.Proposed != nil || a.PerRecord != nil:
			fields := a.Fields
			if a.PerRecord != nil {
				fields = a.PerRecord[ref]
			}
			if a.Proposed != nil {
				var err error
				fields, err = e.recordValues(ref, a.Proposed)
				if err != nil {
					st.refusal = err
					steps = append(steps, st)
					continue
				}
			}
			o, err := e.objectValues(ref.Kind, ref.Index, fields)
			if err == nil {
				err = shiftingSet(a.Refs, ref.Kind, o.Values)
			}
			st.refusal = err
			if err == nil {
				st.report["fields"] = e.fieldChanges(r, o.Values)
				st.edit = func() error { _, err := e.commandSetFields(o); return err }
			}
		case a.Offset != nil:
			to := r.Cell.Add(*a.Offset)
			st.report["from"], st.report["to"] = []int{r.Cell.X, r.Cell.Y}, []int{to.X, to.Y}
			raw, _ := json.Marshal(map[string]any{"kind": ref.Kind, "index": ref.Index, "x": to.X, "y": to.Y})
			if m, err := e.recordAtOf(false, raw); err != nil {
				st.refusal = err
			} else {
				st.edit = func() error { _, err := e.commandMove(m); return err }
			}
		default:
			st.report["delete"] = true
			if !e.takesSelection(ref.Kind) || !r.Spatial {
				st.refusal = words.Refuse("editor.refusal.selection_takes_no_record_delete", ref.Kind)
			} else {
				st.edit = func() error { _, err := e.commandDelete(ref); return err }
			}
		}
		steps = append(steps, st)
	}
	return steps
}

// bookToggle is the key prefix of a unit's spell book fields; a book key set
// to 0 removes the enchantment records that give the spell.
const bookToggle = "book."

// shiftingSet refuses a set of a key that moves or removes other records of
// the kind it edits, when the call names more than one record. Each step
// names its record by its index in the window's document, and such a key
// changes the indexes of the records after it on the group's copy, so a later
// step would write another record. The keys: a trigger's order (a trigger
// reorder), an enchantment's spell set to 0 (the record is deleted), and a
// unit's book key set to 0 (its spell records are deleted, which shifts a
// named enchantment).
func shiftingSet(refs []RecordRef, kind RecordKind, values []InspectionFieldValue) error {
	for _, v := range values {
		switch {
		case len(refs) < 2:
		case slices.ContainsFunc(recordKinds[kind].shifts, func(s shiftingKey) bool { return s.shifts(v, refs) }):
			return words.Refuse("editor.refusal.record_shifts_other_records", v.Key, kind)
		}
	}
	return nil
}

// fieldChanges are values as record shows each field before and the value
// it takes.
func (e *MapEditor) fieldChanges(r InspectionRecord, values []InspectionFieldValue) []map[string]any {
	states, _ := e.fieldStates(e.recordReadFields(r), false)
	out := make([]map[string]any, 0, len(values))
	for _, v := range values {
		to := strconv.FormatInt(v.Value, 10)
		if v.Text {
			to = e.mcpDisplay(v.TextValue)
		}
		change := map[string]any{"key": v.Key, "to": to}
		if at := slices.IndexFunc(states, func(f windowFieldState) bool { return f.Key == v.Key }); at >= 0 {
			change["from"] = states[at].Value
		}
		out = append(out, change)
	}
	return out
}

// commandApplyToRecords runs each record's command, set, move
// or remove, in one edit group of the host: one edit and one undo
// step. A record whose value the field prompt refuses, or whose command the
// host refuses, refuses the call: nothing changes and the refusal names each
// such record with its reason. A dry call answers the same per record and
// changes nothing.
func (e *MapEditor) commandApplyToRecords(a recordsApply) (editorChange, error) {
	host, ok := Seam[InspectionEditGroup](e.doc.Edits)
	if !ok {
		return editorChange{}, errNoEditHost
	}
	steps := e.recordSteps(a)
	var edits []func() error
	var at []int
	admitted := true
	for i, st := range steps {
		if st.refusal != nil {
			admitted = false
			continue
		}
		edits, at = append(edits, st.edit), append(at, i)
	}
	next, refusals, err := host.GroupEdits(edits, a.Dry || !admitted)
	if err != nil {
		return editorChange{}, err
	}
	for j, r := range refusals {
		if r != nil {
			steps[at[j]].refusal = r
		}
	}
	rows := make([]map[string]any, 0, len(steps))
	var refused []string
	for _, st := range steps {
		if st.refusal != nil {
			st.report["refused"] = e.mcpDisplay(e.refusalText(st.refusal))
			refused = append(refused, fmt.Sprintf("%s %d: %s", st.report["kind"], st.report["index"], e.refusalText(st.refusal)))
		}
		rows = append(rows, st.report)
	}
	detail := map[string]any{"count": len(steps), "applied": rows}
	if a.Dry {
		detail["dry"], detail["refused"] = true, len(refused)
		return editorChange{detail: detail}, nil
	}
	if len(refused) > 0 {
		return editorChange{}, words.Refuse("editor.refusal.apply_records_changed_nothing", len(refused), len(steps), strings.Join(refused, "; "))
	}
	ch, err := e.adopted(next, nil)
	ch.detail = detail
	return ch, err
}

// groupedEdits runs edits, each a command of the table, as one edit group of
// the map's host: one edit and one undo step.
func (e *MapEditor) groupedEdits(edits []func() error) (*InspectionDocument, []error, error) {
	group, ok := Seam[InspectionEditGroup](e.doc.Edits)
	if !ok {
		return nil, nil, errNoEditHost
	}
	return group.GroupEdits(edits, false)
}

// clipPaste is a copy between maps' group on the map shown: the clip pasted on
// cell, the triggers of plan whose records it all holds, offset the move of
// their cells, records the clip's record count.
type clipPaste struct {
	clip    InspectionClip
	cell    image.Point
	offset  image.Point
	records int
	plan    []ClipTrigger
	dry     bool
}

// pasteWithTriggers runs the paste as the Ctrl+V click's command does and
// each trigger copy as one group of edits: a paste that refuses a record is
// a refusal of the group. It answers the paste, each trigger copy's index
// by its place in plan, and the group's outcome.
func (e *MapEditor) pasteWithTriggers(group InspectionEditGroup, carry InspectionClipTriggers, p clipPaste) (SelectionEdit, map[int]int, *InspectionDocument, []error, error) {
	var paste SelectionEdit
	edits := []func() error{func() error {
		ch, err := e.commandPaste(recordsPaste{Clip: p.clip, Cell: p.cell})
		if err != nil {
			return err
		}
		if paste = *ch.group; len(paste.Refused) > 0 {
			return errors.New(strings.Join(paste.Refusals, "; "))
		}
		return nil
	}}
	copied := map[int]int{}
	for k, t := range p.plan {
		if len(t.Left) > 0 {
			continue
		}
		edits = append(edits, func() error {
			if len(paste.Refused) > 0 || len(paste.Selected) != p.records {
				return nil
			}
			at, _, err := carry.CopyClipTrigger(p.clip, paste.Selected, p.offset, t.Index)
			if err == nil {
				copied[k] = at
			}
			return err
		})
	}
	next, refusals, err := group.GroupEdits(edits, p.dry)
	return paste, copied, next, refusals, err
}
