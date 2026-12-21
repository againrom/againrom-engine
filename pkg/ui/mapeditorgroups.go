package ui

import (
	"cmp"
	"fmt"
	"image"
	"maps"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/render/terrain"
)

// The units' groups as the window edits them. A group is the number its
// member units carry (ALM-UNIT-048), one player's units; a script names it by
// the number alone (ALM-TRIG-046). Putting units in a group writes the number
// on each unit, taking them out writes 0, each as one edit.

// InspectionGroups is implemented by a host that sets units' group numbers.
// SetUnitsGroup writes group on every unit refs names as one edit, 0 taking
// them out of their groups; it refuses units of two players and a number a
// unit of another player carries, unless the document's groups are by owner.
// FreeGroupOf is the lowest number no unit of the group key of player carries:
// of the player's own units where the document's groups are by owner, of the
// whole map otherwise.
type InspectionGroups interface {
	SetUnitsGroup(refs []RecordRef, group int) (*InspectionDocument, error)
	FreeGroupOf(player int) int
}

// groupID is a group's key: its owner and its number. Where the document's
// groups are not by owner, owner is 0 for every unit.
type groupID struct {
	owner, number int
}

// groupScopeData holds the format's presentation and key mask for a group:
// ownerMask is 0 when a number alone names a group and 1 when owner and
// number name it; args is how many key parts (1 or 2) each pattern formats.
type groupScopeData struct {
	ownerMask int
	warnWord  string
	label     string
	args      int
}

func (g groupScopeData) format(pattern string, number, owner int) string {
	return fmt.Sprintf(pattern, []any{number, owner}[:g.args]...)
}

var groupScopes = map[bool]groupScopeData{
	false: {ownerMask: 0, warnWord: "editor.group.warnhead", label: "%d", args: 1},
	true:  {ownerMask: 1, warnWord: "editor.group.warnheadowner", label: "%d (P%d)", args: 2},
}

// groupScope is the one place the document's group scope is read.
func (e *MapEditor) groupScope() groupScopeData {
	return groupScopes[e.doc != nil && e.doc.GroupsByOwner]
}

// groupIDOf is the key of the group with number that player's unit carries.
func (e *MapEditor) groupIDOf(player, number int) groupID {
	return groupID{owner: player * e.groupScope().ownerMask, number: number}
}

func (e *MapEditor) groupsHost() (InspectionGroups, bool) {
	if !e.editable() || e.catalog {
		return nil, false
	}
	h, ok := Seam[InspectionGroups](e.doc.Edits)
	return h, ok
}

// recordIndex maps each record of the document to its index.
func (e *MapEditor) recordIndex() map[RecordRef]int {
	out := map[RecordRef]int{}
	if e.doc != nil {
		for i, r := range e.doc.Records {
			out[RecordRef{r.Kind, r.Index}] = i
		}
	}
	return out
}

// groupSplit is the units of refs a group of player takes, in the order of
// refs; player 0 takes the first unit's player and -1 every unit. others
// counts the units of other players and notUnits the records that are not
// units.
type groupSplit struct {
	units            []RecordRef
	player           int
	others, notUnits int
}

func (e *MapEditor) splitGroup(refs []RecordRef, player int) groupSplit {
	at := e.recordIndex()
	out := groupSplit{player: player}
	for _, ref := range refs {
		i, ok := at[ref]
		if !ok || ref.Kind != KindUnit {
			out.notUnits++
			continue
		}
		owner := e.doc.Records[i].Player
		if out.player == 0 {
			out.player = owner
		}
		if out.player >= 0 && owner != out.player {
			out.others++
			continue
		}
		out.units = append(out.units, ref)
	}
	return out
}

// skipNotes are the notes of what a group action left out.
func (e *MapEditor) skipNotes(s groupSplit) []string {
	var out []string
	if s.others > 0 {
		out = append(out, fmt.Sprintf(e.word("editor.group.skipped"), s.others, s.player))
	}
	if s.notUnits > 0 {
		out = append(out, fmt.Sprintf(e.word("editor.group.notunits"), s.notUnits))
	}
	return out
}

// groupNumbers are the groups with number n, by player.
func (e *MapEditor) groupNumbered(n int) []editorGroup {
	var out []editorGroup
	for _, g := range e.groups() {
		if g.group == n {
			out = append(out, g)
		}
	}
	return out
}

// nextNumbered is the group a select of a number chooses among the groups
// that hold it: the first, or where the selection is one of them, the next
// key's.
func (e *MapEditor) nextNumbered(have []editorGroup) editorGroup {
	if !e.groupSel.set {
		return have[0]
	}
	sel := e.groupIDOf(e.groupSel.player, e.groupSel.group)
	for i, g := range have {
		if e.groupIDOf(g.player, g.group) == sel && len(e.selection.refs) == len(g.members) {
			return have[(i+1)%len(have)]
		}
	}
	return have[0]
}

// groupUsers are the script rows that name group n, as the group popup's
// Used by section names them: each trigger with its nodes, then each node no
// trigger runs.
func (e *MapEditor) groupUsers(n int) []string {
	if e.doc == nil || e.doc.Script == nil || n == 0 {
		return nil
	}
	target := e.doc.Script.OpenTarget(scriptGroup, uint32(n))
	if target == nil {
		return nil
	}
	var out []string
	for _, row := range e.usesRows(target.Uses) {
		out = append(out, row.title)
	}
	return out
}

// groupWarning is a group a trigger names that an edit would leave with no
// unit, and the triggers.
type groupWarning struct {
	group, player int
	users         []string
}

// groupEmptied are the groups a trigger names that moving units to group
// would leave with no member; group -1 names no group, which is how deleting
// the records asks.
func (e *MapEditor) groupEmptied(units []RecordRef, group int) []groupWarning {
	moving := map[int]bool{}
	at := e.recordIndex()
	for _, ref := range units {
		if i, ok := at[ref]; ok {
			moving[i] = true
		}
	}
	var out []groupWarning
	for _, g := range e.groups() {
		if g.group == group {
			continue
		}
		left := slices.ContainsFunc(g.members, func(id int) bool { return !moving[id] })
		same := func(w groupWarning) bool {
			return e.groupIDOf(w.player, w.group) == e.groupIDOf(g.player, g.group)
		}
		if users := e.groupUsers(g.group); !left && len(users) > 0 && !slices.ContainsFunc(out, same) {
			out = append(out, groupWarning{group: g.group, player: g.player, users: users})
		}
	}
	return out
}

// groupPrompt is what a group question holds: the units, the group they go
// to (0: out of their groups) with its player, the notes of what was left
// out, and the To group list's groups (0: a new one) and its model.
type groupPrompt struct {
	units  []RecordRef
	group  int
	player int
	skips  []string
	warn   []groupWarning
	// del is a delete the warning holds, of units; single is the selected
	// record's own delete rather than the selection's.
	del, single bool
	groups      []int
	list        *Picker
}

// groupUnitsSelected is how many units the selection, or the selected
// record, holds.
func (e *MapEditor) groupUnitsSelected() int {
	return len(e.splitGroup(e.selectionRefs(), -1).units)
}

// toGroupAsk opens the To group question for the selection: a new group,
// then each group of the first unit's player.
func (e *MapEditor) toGroupAsk() {
	h, ok := e.groupsHost()
	if !ok {
		e.noteSelection(e.word("editor.selection.nohost"), nil)
		return
	}
	s := e.splitGroup(e.selectionRefs(), 0)
	if len(s.units) == 0 {
		e.noteSelection(e.word("editor.group.none"), nil)
		return
	}
	free := h.FreeGroupOf(s.player)
	p := &groupPrompt{units: s.units, player: s.player, skips: e.skipNotes(s), groups: []int{0}}
	rows := []PickerRow{{Text: fmt.Sprintf(e.word("editor.group.new"), free), Choosable: true}}
	for _, g := range e.groups() {
		if g.player == s.player {
			p.groups = append(p.groups, g.group)
			rows = append(rows, PickerRow{Text: fmt.Sprintf(e.word("editor.group.row"), g.group, len(g.members)), Choosable: true})
		}
	}
	p.list = NewPicker(rows).SetWindow(min(groupListRows, len(rows)))
	p.list.Select(0)
	e.leave(leaveDrag | leavePick)
	e.openPrompt(editorPrompt{kind: promptToGroup, group: p})
}

const groupListRows = 8

// toGroupSpec is the To group question as data.
func (e *MapEditor) toGroupSpec() popupSpec {
	p := e.prompt.group
	notes := append([]string{fmt.Sprintf(e.word("editor.group.totext"), len(p.units), p.player)}, p.skips...)
	return e.questionSpec(question{title: e.word("editor.group.totitle"), list: p.list, listRows: min(groupListRows, p.list.Len()),
		notes: notes, state: true, buttons: []string{e.word("editor.button.ok"), e.word("editor.button.cancel")}})
}

// toGroupPress is a press on the To group question.
func (e *MapEditor) toGroupPress(p image.Point, double bool) {
	s, _ := e.promptSpec()
	q := e.prompt.group
	switch part, n := layoutPopup(s, e.font, e.bodyFont()).hit(p); {
	case part == popupClose || part == popupButton && n == 1:
		e.cancelPopup()
	case part == popupButton && n == 0:
		e.toGroupChosen()
	case part == popupListRow:
		top, count := q.list.Visible()
		if n < count {
			q.list.Select(top + n)
			if double {
				e.toGroupChosen()
			}
		}
	}
}

// toGroupChosen puts the question's units in the highlighted group.
func (e *MapEditor) toGroupChosen() {
	q := e.prompt.group
	k := q.list.Selection()
	if k < 0 || k >= len(q.groups) {
		return
	}
	group := q.groups[k]
	if group == 0 {
		h, ok := e.groupsHost()
		if !ok {
			return
		}
		group = h.FreeGroupOf(q.player)
	}
	e.leave(leavePrompt)
	e.groupTo(q.units, group, q.player, q.skips, false)
}

// groupTo puts units in group, or with group 0 takes them out of their
// groups, as one edit. An edit that would leave a group a trigger names
// with no unit asks first, unless confirmed. skips are the notes of what
// the action left out, shown with its outcome.
func (e *MapEditor) groupTo(units []RecordRef, group, player int, skips []string, confirmed bool) {
	if _, ok := e.groupsHost(); !ok {
		e.noteSelection(e.word("editor.selection.nohost"), nil)
		return
	}
	if len(units) == 0 {
		e.noteSelection(strings.Join(append([]string{e.word("editor.group.none")}, skips...), "; "), nil)
		return
	}
	if warn := e.groupEmptied(units, group); len(warn) > 0 && !confirmed {
		e.leave(leaveDrag | leavePick)
		e.openPrompt(editorPrompt{kind: promptGroupWarn, group: &groupPrompt{units: units, group: group, player: player, skips: skips, warn: warn}})
		return
	}
	if _, err := e.commandSetUnitsGroup(unitsGroup{Units: units, Group: group}); err != nil {
		e.noteSelection(err.Error(), nil)
		return
	}
	note := fmt.Sprintf(e.word("editor.group.removed"), len(units))
	if group != 0 {
		note = fmt.Sprintf(e.word("editor.group.put"), len(units), group)
	}
	chosen := false
	for _, g := range e.groups() {
		if group != 0 && g.group == group && g.player == player {
			e.chooseGroup(g, false)
			chosen = true
		}
	}
	if !chosen {
		e.setSelection(units)
	}
	e.noteSelection(strings.Join(append([]string{note}, skips...), "; "), nil)
}

// groupWarnSpec is the question before a group a trigger names is emptied:
// a head line per group, then a line per script row that names it.
func (e *MapEditor) groupWarnSpec() popupSpec {
	var notes []string
	scope := e.groupScope()
	for _, w := range e.prompt.group.warn {
		head := scope.format(e.word(scope.warnWord), w.group, w.player)
		notes = append(append(notes, head), w.users...)
	}
	return e.questionSpec(question{title: e.word("editor.group.warntitle"), notes: notes,
		buttons: []string{e.word("editor.group.warngo"), e.word("editor.button.cancel")}})
}

// groupWarnPress is a press on the warning.
func (e *MapEditor) groupWarnPress(p image.Point) {
	s, _ := e.promptSpec()
	switch part, n := layoutPopup(s, e.font, e.bodyFont()).hit(p); {
	case part == popupClose || part == popupButton && n == 1:
		e.cancelPopup()
	case part == popupButton && n == 0:
		e.groupWarnGo()
	}
}

// groupWarnGo runs the edit the warning held.
func (e *MapEditor) groupWarnGo() {
	q := e.prompt.group
	e.leave(leavePrompt)
	switch {
	case q.del && q.single:
		_ = e.deleteSelected(q.units[0].Kind, q.units[0].Index)
	case q.del:
		_ = e.deleteRecords()
	default:
		e.groupTo(q.units, q.group, q.player, q.skips, true)
	}
}

// removeFromGroup takes the selection's units out of their groups: the units
// of the first grouped unit's player, or of the first unit's player when none
// is grouped. The units of other players are left out and noted.
func (e *MapEditor) removeFromGroup() {
	refs := e.selectionRefs()
	at := e.recordIndex()
	player := 0
	for _, ref := range refs {
		i, ok := at[ref]
		if !ok || ref.Kind != KindUnit {
			continue
		}
		r := e.doc.Records[i]
		if player == 0 {
			player = r.Player
		}
		if r.Group != 0 {
			player = r.Player
			break
		}
	}
	s := e.splitGroup(refs, player)
	e.groupTo(s.units, 0, s.player, e.skipNotes(s), false)
}

// askDelete opens the warning before a delete of refs empties a group a
// trigger names, and reports whether it did.
func (e *MapEditor) askDelete(refs []RecordRef, single bool) bool {
	warn := e.groupEmptied(refs, -1)
	if len(warn) == 0 {
		return false
	}
	e.leave(leaveDrag | leavePick)
	e.openPrompt(editorPrompt{kind: promptGroupWarn, group: &groupPrompt{units: refs, warn: warn, del: true, single: single}})
	return true
}

// removeGroupOf empties group g: every member's number goes to 0.
func (e *MapEditor) removeGroupOf(g editorGroup) {
	var units []RecordRef
	for _, id := range g.members {
		r := e.doc.Records[id]
		units = append(units, RecordRef{r.Kind, r.Index})
	}
	e.groupTo(units, 0, g.player, nil, false)
}

// groupKey is a number key: 1..9 selects group n and frames it, Ctrl+1..9
// puts the selection's units in group n, the units of the group's player
// when it has one, else of the first unit's player. Where the document's
// groups are by owner the group is the pair of owner and number: the put takes
// the first selected unit's owner, and a repeated select of a number that
// several owners hold goes to the next owner's group.
func (e *MapEditor) groupKey(key string) error {
	if e.doc == nil || e.catalog {
		return nil
	}
	put := strings.HasPrefix(key, "togroup")
	n, err := strconv.Atoi(strings.TrimPrefix(strings.TrimPrefix(key, "togroup"), "group"))
	if err != nil {
		return nil
	}
	have := e.groupNumbered(n)
	if !put {
		if len(have) == 0 {
			e.noteSelection(fmt.Sprintf(e.word("editor.group.nogroup"), n), nil)
			return nil
		}
		e.leave(leaveDrag | leavePick)
		e.chooseGroup(e.nextNumbered(have), true)
		return nil
	}
	first := e.splitGroup(e.selectionRefs(), 0).player
	player := 0
	for _, g := range have {
		if e.groupIDOf(g.player, n) == e.groupIDOf(first, n) {
			player = g.player
			break
		}
	}
	s := e.splitGroup(e.selectionRefs(), player)
	e.leave(leaveDrag | leavePick)
	e.groupTo(s.units, n, s.player, e.skipNotes(s), false)
	return nil
}

// groupsAct is what a line of the group list does: the group it chooses,
// unset for a line that does nothing.
type groupsAct struct{ group editorGroup }

// groupsShown reports that the list popup shows the Groups palette.
func (e *MapEditor) groupsShown() bool {
	return e.listKind() == "records" && e.filter == editorGroupsFilter
}

// memberIcons are the pictures of g's members, as the map draws them.
func (e *MapEditor) memberIcons(g editorGroup) []*image.RGBA {
	var out []*image.RGBA
	for _, id := range g.members {
		if id < len(e.doc.Records) && e.doc.Records[id].Preview != nil {
			out = append(out, e.framePicture(e.doc.Records[id].Preview))
		}
	}
	return out
}

// framePicture is f's picture, the same one on every call.
func (e *MapEditor) framePicture(f *terrain.StaticFrame) *image.RGBA {
	if p := e.framePictures[f]; p != nil {
		return p
	}
	if e.framePictures == nil || len(e.framePictures) >= framePicturesMax {
		e.framePictures = map[*terrain.StaticFrame]*image.RGBA{}
	}
	p := f.RGBA()
	e.framePictures[f] = p
	return p
}

const framePicturesMax = 256

// groupsList is the map's group list as lines of text width wide: per
// player a heading, then each group's number, its member count and the
// triggers that name it. The tree lists the groups; GroupsText reads this.
func (e *MapEditor) groupsList(width int) ([]popupRow, []groupsAct) {
	var rows []popupRow
	var acts []groupsAct
	add := func(row popupRow, g editorGroup) {
		rows, acts = append(rows, row), append(acts, groupsAct{group: g})
	}
	player := 0
	for _, g := range e.groups() {
		if g.player != player {
			player = g.player
			add(popupRow{Kind: popupHeading, Label: fmt.Sprintf(e.word("editor.group.playerheading"), g.player)}, editorGroup{})
		}
		label := fmt.Sprintf(e.word("editor.group.number"), g.group)
		row := popupRow{Kind: popupLink, Label: label, Value: fmt.Sprintf(e.word("editor.group.count"), len(g.members))}
		if e.groupSel.set && g.player == e.groupSel.player && g.group == e.groupSel.group {
			row.Label, row.Ink = "> "+label, editorGold
		}
		add(row, g)
		if users := e.groupUsers(g.group); len(users) > 0 {
			for _, part := range editorTextLines(e.bodyFont(), fmt.Sprintf(e.word("editor.group.usedby"), strings.Join(users, "; ")), width) {
				add(popupRow{Kind: popupText, Label: part}, editorGroup{})
			}
		}
	}
	return rows, acts
}

// groupsSpec is the Groups palette as data: with no group yet a hint, the
// selection's unit count and the two buttons that put the selection in a
// group and take it out. The tree lists the groups; a chosen group's window
// shows its members and deletes it.
func (e *MapEditor) groupsSpec() popupSpec {
	sc := &popupScope{Values: map[string]string{}}
	if len(e.groups()) == 0 {
		sc.flag("nogroups")
	}
	units := e.groupUnitsSelected()
	sc.Values["units"] = strconv.Itoa(units)
	if units == 0 {
		sc.flag("nounits")
	}
	e.wholeNoteBind(sc)
	s, _ := groupsDesc().build(sc, e.word)
	if !e.groupSel.set {
		s.Rows, e.listKeep.groups = e.groupsList(e.groupsWidth())
	}
	s.At, s.Bounds = e.keptCorner(popList), e.popupBounds()
	e.fitListPopupWidth(popList, &s)
	return s
}

// groupsPress is a press on the Groups palette.
func (e *MapEditor) groupsPress(p image.Point) {
	s, _ := e.listSpec()
	switch part, n := layoutPopup(s, e.font, e.bodyFont()).hit(p); part {
	case popupClose:
		e.cancelPopup(popList)
	case popupRowLine, popupRowControl:
		// A group's line does what its tree row does.
		if acts := e.listKeep.groups; n < len(acts) && acts[n].group.set {
			e.chooseGroup(acts[n].group, true)
		}
	case popupButton:
		if n < len(s.Disabled) && s.Disabled[n] {
			return
		}
		if n == 0 {
			e.toGroupAsk()
		} else {
			e.removeFromGroup()
		}
	}
}

// controlGroupsRowRect is the window rectangle of player's group number's row in
// the tree, when it shows; with cross set, of the Delete group button of
// that group's window, while the group is chosen.
func (e *MapEditor) controlGroupsRowRect(player, group int, cross bool) (image.Rectangle, bool) {
	if cross {
		if !e.groupSel.set || e.selected >= 0 || e.groupSel.player != player || e.groupSel.group != group {
			return image.Rectangle{}, false
		}
		return e.FindControl(ControlQuery{Role: ControlGroupDelete})
	}
	if e.groupsShown() {
		s, _ := e.listSpec()
		for n, a := range e.listKeep.groups {
			if a.group.set && a.group.player == player && a.group.group == group {
				for _, row := range layoutPopup(s, e.font, e.bodyFont()).Rows {
					if row.Index == n {
						return row.Rect, true
					}
				}
			}
		}
	}
	for n, row := range e.treeRowsNow() {
		if row.group.set && row.group.player == player && row.group.group == group {
			return e.FindControl(ControlQuery{Role: ControlTreeRow, N: n})
		}
	}
	return image.Rectangle{}, false
}

// controlGroupsButtonRect is the window rectangle of button n of the Groups
// palette: 0 To group, 1 Remove from group.
func (e *MapEditor) controlGroupsButtonRect(n int) (image.Rectangle, bool) {
	if !e.groupsShown() {
		return image.Rectangle{}, false
	}
	s, _ := e.listSpec()
	l := layoutPopup(s, e.font, e.bodyFont())
	if n < 0 || n >= len(l.Buttons) {
		return image.Rectangle{}, false
	}
	return l.Buttons[n], true
}

// GroupsText is the group list and the Groups palette's notes as text, in
// the font's bytes, for a headless driver, while the palette shows.
func (e *MapEditor) GroupsText() []string {
	if !e.groupsShown() {
		return nil
	}
	s, _ := e.listSpec()
	rows := s.Rows
	if e.groupSel.set {
		rows, _ = e.groupsList(e.groupsWidth())
	}
	var out []string
	for _, r := range rows {
		out = append(out, strings.TrimSpace(r.Label+" "+r.Value))
	}
	return append(out, s.Notes...)
}

// controlPromptListRowRect is the window rectangle of row n of the open question's
// list, when it is shown.
func (e *MapEditor) controlPromptListRowRect(n int) (image.Rectangle, bool) {
	s, ok := e.promptSpec()
	if !ok || s.List == nil {
		return image.Rectangle{}, false
	}
	top, count := s.List.Visible()
	if n < top || n >= top+count {
		return image.Rectangle{}, false
	}
	return layoutPopup(s, e.font, e.bodyFont()).List.Row(n - top), true
}

// selectionSpec is the popup of a selection of several records: what it
// holds and the group buttons and Delete. A chosen group's popup stands
// instead.
func (e *MapEditor) selectionSpec() (popupSpec, bool) {
	if !e.selectionWindow() || e.pick != pickNone && !e.addPicking() || e.messagePage != 0 {
		return popupSpec{}, false
	}
	sc := &popupScope{Values: map[string]string{"selected": strconv.Itoa(len(e.selection.refs))}, Lists: map[string][]popupScope{}}
	counts := map[RecordKind]int{}
	groups := map[groupID]bool{}
	at := e.recordIndex()
	for _, ref := range e.selection.refs {
		counts[ref.Kind]++
		if i, ok := at[ref]; ok && ref.Kind == KindUnit && e.doc.Records[i].Group != 0 {
			groups[e.groupIDOf(e.doc.Records[i].Player, e.doc.Records[i].Group)] = true
		}
	}
	for _, k := range []struct {
		kind RecordKind
		word string
	}{{KindUnit, "editor.bar.units"}, {KindStructure, "editor.bar.structures"}, {KindSack, "editor.bar.sacks"}} {
		if counts[k.kind] > 0 {
			sc.Lists["kinds"] = append(sc.Lists["kinds"], popupScope{Values: map[string]string{"count": strconv.Itoa(counts[k.kind])}, Words: map[string]string{"kind": k.word}})
		}
	}
	var numbers []string
	keys := slices.SortedFunc(maps.Keys(groups), func(a, b groupID) int {
		return cmp.Or(cmp.Compare(a.number, b.number), cmp.Compare(a.owner, b.owner))
	})
	scope := e.groupScope()
	for _, k := range keys {
		numbers = append(numbers, scope.format(scope.label, k.number, k.owner))
	}
	if len(numbers) > 0 {
		sc.Values["groups"] = strings.Join(numbers, ", ")
		sc.flag("grouped")
	}
	e.wholeNoteBind(sc)
	if counts[KindUnit] == 0 {
		sc.flag("nounits")
	}
	s, _ := selectionDesc().build(sc, e.word)
	s.At, s.Bounds = e.keptCorner(popObject), e.popupBounds()
	e.fitListPopupWidth(popObject, &s)
	return s, true
}

// wholeNoteBind gives sc the selection's note as binding and flag "whole"
// when there is one.
func (e *MapEditor) wholeNoteBind(sc *popupScope) {
	if note := e.wholeSelectionNote(); note != "" {
		sc.Values["whole"] = note
		sc.flag("whole")
	}
}

func (e *MapEditor) selectionWindow() bool {
	return e.selectionShown() && !e.selection.hidden && !e.groupSel.set
}

// selectionPress is a press on the selection's popup, laid out where
// objectSpec stands it.
func (e *MapEditor) selectionPress(p image.Point) {
	s, _, _ := e.objectSpec()
	switch part, n := layoutPopup(s, e.font, e.bodyFont()).hit(p); part {
	case popupClose:
		e.selection.hidden = true
	case popupButton:
		if n < len(s.Disabled) && s.Disabled[n] {
			return
		}
		switch n {
		case 0:
			e.toGroupAsk()
		case 1:
			e.removeFromGroup()
		case 2:
			_ = e.deleteSelection()
		}
	}
}

// controlSelectionButtonRect is the window rectangle of button n of the selection's
// popup: 0 To group, 1 Remove from group, 2 Delete.
func (e *MapEditor) controlSelectionButtonRect(n int) (image.Rectangle, bool) {
	if _, ok := e.selectionSpec(); !ok {
		return image.Rectangle{}, false
	}
	s, _, ok := e.objectSpec()
	if !ok {
		return image.Rectangle{}, false
	}
	l := layoutPopup(s, e.font, e.bodyFont())
	if n < 0 || n >= len(l.Buttons) {
		return image.Rectangle{}, false
	}
	return l.Buttons[n], true
}

func (e *MapEditor) groupLabelRows() []mapLabel {
	if !e.groupSel.set || e.doc == nil || e.catalog {
		return nil
	}
	text := strconv.Itoa(e.groupSel.group)
	var out []mapLabel
	for _, id := range e.groupSel.members {
		if id >= len(e.doc.Records) {
			continue
		}
		out = append(out, mapLabel{
			source: labelGroup, index: id, anchor: e.CellPoint(e.doc.Records[id].Cell),
			offset: image.Pt(0, -24), above: true, centered: true, text: text,
			padding: image.Pt(4, 1), ink: editorCondition, border: editorCondition,
			popup: labelPopupOmit, edge: labelInside, layer: 3,
		})
	}
	return out
}

// GroupBadges is how many badges the chosen group shows.
func (e *MapEditor) GroupBadges() int { return len(e.mapLabelsOf(labelGroup)) }

// groupsWidth is the text width of a line of the Groups window's list.
func (e *MapEditor) groupsWidth() int { return e.popupWide(popList, 460) - 2*popupPad - 8 }
