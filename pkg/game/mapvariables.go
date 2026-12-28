package game

import (
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// A map's variables have the mapmaker's numbers. The map file holds cells,
// the registers the game reads; every document, edit and refusal holds
// numbers. An edit in progress runs on a copy of the map whose nodes name
// numbers, and settleVariables gives the cells back.

// mapVariable is a variable the labels file beside the map keeps.
type mapVariable struct {
	Cell  uint32
	Label string `json:",omitempty"`
}

// mapVariables are the kept variables by number: each with a name, each whose
// number is not its cell, and each no node uses yet.
type mapVariables map[uint32]mapVariable

// variableSlots calls visit for each node slot that names a variable.
func variableSlots(sc alm.Script, visit func(k mapedit.Kind, index, slot int, value uint32)) {
	for _, k := range []mapedit.Kind{mapedit.KindAction, mapedit.KindCondition} {
		for i, n := range scriptNodes(sc, k) {
			if slot := variableSlot(k == mapedit.KindCondition, n.Opcode, n.Type); slot >= 0 {
				visit(k, i, slot, n.Value[slot])
			}
		}
	}
}

// variableSlot is the slot of a node that names a variable, -1 for none.
func variableSlot(condition bool, opcode uint32, types [10]uint32) int {
	if !scriptAddressesVariable(condition, opcode) {
		return -1
	}
	return scriptprofile.RegisterSlot(types)
}

// dialogueNumbers are the numbers d itself names, saved or not: the once
// marks of its replies and the variables of their conditions and actions.
func dialogueNumbers(d ui.DialogueData) map[uint32]bool {
	out := map[uint32]bool{}
	add := func(condition bool, n ui.WizardNode) {
		if slot := variableSlot(condition, n.Opcode, n.Types); slot >= 0 {
			out[n.Values[slot]] = true
		}
	}
	for _, n := range d.Nodes {
		for _, r := range n.Replies {
			if r.Once {
				out[uint32(r.Mark)] = true
			}
			for _, p := range r.Pairs {
				add(true, p.Left)
				add(true, p.Right)
			}
			for _, a := range r.Actions {
				add(false, a)
			}
		}
	}
	return out
}

// dialogueMarks calls visit for the once mark of each reply of files, in name
// order, and answers the files visit gave another mark, written again.
func dialogueMarks(files map[string][]byte, visit func(cell uint32) uint32) (map[string][]byte, error) {
	var out map[string][]byte
	for _, name := range slices.Sorted(maps.Keys(files)) {
		f, err := mod.ParseDialogue(name+".toml", files[name])
		if files[name] == nil || err != nil {
			continue
		}
		moved := false
		for i := range f.Nodes {
			for k := range f.Nodes[i].Replies {
				r := &f.Nodes[i].Replies[k]
				if !r.Once {
					continue
				}
				if to := int(visit(uint32(r.Mark))); to != r.Mark {
					r.Mark, moved = to, true
				}
			}
		}
		if !moved {
			continue
		}
		b, err := mod.WriteDialogue(f, files[name])
		if err != nil {
			return nil, err
		}
		if out == nil {
			out = map[string][]byte{}
		}
		out[name] = b
	}
	return out, nil
}

// cellOwner is who else than a variable writes a cell of a script.
type cellOwner uint8

const (
	cellNobody cellOwner = iota
	cellPreset           // a constant, once, when the mission starts
	cellResult           // a check, on every pass (TRIG-STORE-002, MISSION-SLOT-008)
)

func gameWritesCell(sc alm.Script, limits scriptprofile.Profile, cell uint32) bool {
	return limits.Own.Holds(cell) || cell == uint32(limits.CounterRegister) && slices.ContainsFunc(sc.Actions, func(n alm.ScriptNode) bool {
		return n.Opcode == uint32(sim.ScriptInstantCounter)
	})
}

func ownerOfCell(sc alm.Script, cell uint32) cellOwner {
	switch {
	case sc.Extended || uint64(cell) >= uint64(len(sc.Conditions)):
		return cellNobody
	case sc.Conditions[cell].Opcode == mapload.ScriptConstant:
		return cellPreset
	}
	return cellResult
}

// variableRoom is how many cells limits has for variables.
func variableRoom(limits scriptprofile.Profile) uint32 {
	if limits.Extended {
		return uint32(limits.Variables)
	}
	return uint32(limits.Registers)
}

// variableCells is the one answer to which cell a variable may take: never
// one a condition or the game writes, nor one of busy.
type variableCells struct {
	sc     alm.Script
	limits scriptprofile.Profile
	first  uint32 // the registers of the map's original form
	busy   map[uint32]uint32
}

func (c variableCells) free(cell uint32) bool {
	_, busy := c.busy[cell]
	return !busy && variableFree(c.sc, c.limits, nil, cell)
}

// next is the highest free cell of the original's registers, which keeps
// clear of the conditions added next, else the lowest one past them.
func (c variableCells) next() (uint32, bool) {
	room := variableRoom(c.limits)
	top := min(room, c.first)
	for cell := top; cell > 0; cell-- {
		if c.free(cell - 1) {
			return cell - 1, true
		}
	}
	for cell := top; cell < room; cell++ {
		if c.free(cell) {
			return cell, true
		}
	}
	return 0, false
}

func (c variableCells) count() int {
	n := 0
	for cell := range variableRoom(c.limits) {
		if c.free(cell) {
			n++
		}
	}
	return n
}

// variableNumbers are the variables of a map at one moment: the kept ones,
// those its nodes name and the once marks of its dialogues.
type variableNumbers struct {
	kept    mapVariables
	cells   map[uint32]uint32 // number to cell
	numbers map[uint32]uint32 // cell to number
	used    map[uint32]bool   // the numbers a node or a mark names
	marked  map[uint32]bool   // the numbers once marks have
	plain   map[uint32]bool   // the numbers variables have; a mark may be one
	was     alm.Script
	limits  scriptprofile.Profile
	first   uint32            // the registers of the map's original form
	names   map[uint32]string // names to give with the edit in progress
	brought map[uint32]string // names a copy brings for numbers new here
	leave   map[uint32]bool   // numbers asked to leave their cell
	shared  map[uint32]bool   // numbers a copied map gave a mark and a variable
	wrote   bool
	held    func() map[string][]byte // the dialogue files as they are now
}

// files are the map's dialogue files as they are now, with what the edit in
// progress wrote.
func (v *variableNumbers) files() map[string][]byte {
	if v == nil || v.held == nil {
		return nil
	}
	return v.held()
}

// numbersOf reads the variables of m with the workspace beside it; nil when
// the map's script does not decode.
func numbersOf(m *mapedit.Editor, w *editorWorkspaceState) *variableNumbers {
	if m == nil {
		return nil
	}
	view, err := m.View()
	if err != nil {
		return nil
	}
	sc, err := view.Script()
	if err != nil {
		return nil
	}
	v := &variableNumbers{cells: map[uint32]uint32{}, numbers: map[uint32]uint32{}, used: map[uint32]bool{},
		names: map[uint32]string{}, brought: map[uint32]string{}, leave: map[uint32]bool{},
		marked: map[uint32]bool{}, plain: map[uint32]bool{}, shared: map[uint32]bool{}, was: sc, limits: m.Profile(),
		first: uint32(m.OriginalProfile().Registers)}
	var dialogues map[string][]byte
	if w != nil {
		v.kept, dialogues = maps.Clone(w.Variables), w.Dialogues
		v.held = func() map[string][]byte { return w.Dialogues }
	}
	if v.kept == nil {
		v.kept = mapVariables{}
	}
	for n, k := range v.kept {
		v.put(n, k.Cell)
	}
	variableSlots(sc, func(_ mapedit.Kind, _, _ int, cell uint32) { v.plain[v.name(cell)] = true })
	_, _ = dialogueMarks(dialogues, func(cell uint32) uint32 { v.marked[v.name(cell)] = true; return cell })
	for n, k := range v.kept {
		v.plain[n] = v.plain[n] || k.Label != "" || !v.marked[n]
	}
	return v
}

// replyOnly reports a number that is a once mark's and no variable's.
func (v *variableNumbers) replyOnly(number uint32) bool {
	return v.marked[number] && !v.plain[number]
}

// taken are the numbers in use, a once reply's among them.
func (v *variableNumbers) taken() []uint32 {
	if v == nil {
		return nil
	}
	return slices.Sorted(maps.Keys(v.cells))
}

// aside gives the once mark with number another number past the map's cells,
// neither in use nor in used; its cell stays, so the dialogue file does too.
func (v *variableNumbers) aside(number uint32, used map[uint32]bool) uint32 {
	to, cell := variableRoom(v.limits), v.cells[number]
	for v.has(to) || used[to] {
		to++
	}
	v.drop(number)
	v.put(to, cell)
	v.used[to], v.marked[to] = true, true
	delete(v.used, number)
	delete(v.marked, number)
	delete(v.kept, number)
	return to
}

// part keeps once marks and variables apart in the edited map, whose nodes
// name used, and adds the marks' numbers to used. A variable that comes to a
// mark's number, by a copy or a tool, sends the mark aside; a mark given a
// variable's number is refused. The two stay one where they were one before.
func (v *variableNumbers) part(dialogues map[string][]byte, used map[uint32]bool) error {
	marked := map[uint32]bool{}
	if _, err := dialogueMarks(dialogues, func(cell uint32) uint32 { marked[v.name(cell)] = true; return cell }); err != nil {
		return err
	}
	numbers := slices.Sorted(maps.Keys(marked))
	for i, n := range numbers {
		switch {
		case !used[n] && !v.plain[n], v.marked[n] && v.plain[n], v.shared[n]:
		case v.plain[n]:
			return wordErr("editor.variables.numbertaken", n)
		default:
			numbers[i] = v.aside(n, used)
		}
	}
	for _, n := range numbers {
		used[n] = true
	}
	return nil
}

func (v *variableNumbers) put(number, cell uint32) {
	v.cells[number], v.numbers[cell] = cell, number
}

func (v *variableNumbers) drop(number uint32) {
	delete(v.numbers, v.cells[number])
	delete(v.cells, number)
}

// name marks the variable in cell as used and gives it a number when it has
// none: its cell, or the next number no variable has. It answers the number.
func (v *variableNumbers) name(cell uint32) uint32 {
	n, ok := v.numbers[cell]
	if !ok {
		n = cell
		for v.has(n) {
			n++
		}
		v.put(n, cell)
	}
	v.used[n] = true
	return n
}

// edited reports that the edit in progress wrote v itself.
func (v *variableNumbers) edited() bool { return v != nil && v.wrote }

func (v *variableNumbers) has(number uint32) bool {
	if v == nil {
		return false
	}
	_, ok := v.cells[number]
	return ok
}

// cell is number's cell, the number itself for one that has none yet.
func (v *variableNumbers) cell(number uint32) uint32 {
	if v != nil {
		if cell, ok := v.cells[number]; ok {
			return cell
		}
	}
	return number
}

// number is the number of the variable in cell.
func (v *variableNumbers) number(cell uint32) uint32 {
	if v != nil {
		if n, ok := v.numbers[cell]; ok {
			return n
		}
	}
	return cell
}

// holds reports a variable in cell.
func (v *variableNumbers) holds(cell uint32) bool {
	if v == nil {
		return false
	}
	_, ok := v.numbers[cell]
	return ok
}

// shown is the names and the cells of the variables a list shows, by number:
// each one a node names and each kept one. A once mark alone is its reply's.
func (v *variableNumbers) shown() (names map[uint32]string, cells map[uint32]uint32) {
	if v == nil {
		return nil, nil
	}
	cells = map[uint32]uint32{}
	variableSlots(v.was, func(_ mapedit.Kind, _, _ int, cell uint32) { cells[v.number(cell)] = cell })
	for n, k := range v.kept {
		if k.Label == "" && v.used[n] {
			continue
		}
		cells[n] = k.Cell
		if k.Label != "" {
			if names == nil {
				names = map[uint32]string{}
			}
			names[n] = k.Label
		}
	}
	return names, cells
}

// marks is d, read from a dialogue file, with the once marks as numbers.
func (v *variableNumbers) marks(d ui.DialogueData) ui.DialogueData {
	for _, n := range d.Nodes {
		for k := range n.Replies {
			if r := &n.Replies[k]; r.Once {
				r.Mark = int(v.number(uint32(r.Mark)))
			}
		}
	}
	return d
}

// bring offers the names of another map's variables for the numbers a copy
// makes new here.
func (v *variableNumbers) bring(from *variableNumbers) {
	if v == nil || from == nil {
		return
	}
	for n, k := range from.kept {
		if k.Label != "" {
			v.brought[n] = k.Label
		}
	}
}

// uses reports a variable in cell that a node or a mark names.
func (v *variableNumbers) uses(cell uint32) bool { return v.holds(cell) && v.used[v.numbers[cell]] }

// cellOf is the cell the condition with id takes, none's for a new one.
func (v *variableNumbers) cellOf(id uint32) uint32 {
	if v == nil {
		return math.MaxUint32
	}
	return uint32(nodeIndex(v.was.Conditions, id))
}

func (v *variableNumbers) room(sc alm.Script, limits scriptprofile.Profile) variableCells {
	return variableCells{sc: sc, limits: limits, first: v.first, busy: v.numbers}
}

// fresh is a number for a new variable: its cell-to-be, or the nearest number
// neither a variable nor besides has. ok is false when no cell is free.
func (v *variableNumbers) fresh(besides map[uint32]bool) (_ uint32, ok bool) {
	room := v.room(v.was, v.limits)
	at, ok := room.next()
	if !ok {
		at = variableRoom(v.limits)
	}
	taken := func(n uint32) bool { return v.has(n) || besides[n] }
	for n := at; ok && n > 0; n-- {
		if !taken(n) && room.free(n) {
			return n, true
		}
	}
	for taken(at) {
		at++
	}
	return at, ok
}

// take is number's cell, a free one when it has none: the cell of the same
// number when that is free.
func (v *variableNumbers) take(number uint32, room variableCells) (uint32, error) {
	if cell, ok := v.cells[number]; ok {
		return cell, nil
	}
	if number > math.MaxInt32 {
		return 0, wordErr("editor.variables.badnumber", math.MaxInt32)
	}
	cell := number
	if !room.free(cell) {
		var ok bool
		if cell, ok = room.next(); !ok {
			return 0, variablesFull(room.limits, 1, 0)
		}
	}
	v.put(number, cell)
	return cell, nil
}

// variablesFull refuses need new cells where free are left; the extended
// record lifts it.
func variablesFull(limits scriptprofile.Profile, need, free int) error {
	if limits.Extended {
		return wordErr("editor.variables.full", need, free, scriptprofile.ExtendedVariables)
	}
	return lifted(&mapedit.ScriptLimitError{Limit: mapedit.LimitVariables, Max: int64(limits.Registers), Got: int64(limits.Registers)},
		"editor.variables.full", need, free, scriptprofile.ExtendedVariables)
}

// follow is where the variable in cell stands on the edited script sc: with
// the condition that shares its cell, else where it is; false when the cell
// is no longer a variable's.
func (v *variableNumbers) follow(sc alm.Script, limits scriptprofile.Profile, cell uint32) (uint32, bool) {
	reserved := limits.Own.Holds(cell) && !v.limits.Own.Holds(cell)
	if n := v.number(cell); !v.plain[n] || v.marked[n] {
		reserved = reserved || gameWritesCell(sc, limits, cell) && !gameWritesCell(v.was, v.limits, cell)
	}
	if cell < variableRoom(v.limits) && cell >= variableRoom(limits) || reserved {
		return 0, false
	}
	was := ownerOfCell(v.was, cell)
	if was == cellNobody || sc.Extended {
		return cell, ownerOfCell(sc, cell) == cellNobody
	}
	id, at := v.was.Conditions[cell].ID, int(cell)
	if at >= len(sc.Conditions) || sc.Conditions[at].ID != id {
		if at = nodeIndex(sc.Conditions, id); at < 0 {
			return cell, ownerOfCell(sc, cell) == cellNobody
		}
	}
	return uint32(at), ownerOfCell(sc, uint32(at)) <= was
}

// numberModel rewrites m's nodes from cells to numbers.
func (v *variableNumbers) numberModel(m *mapedit.Editor) error {
	if v == nil {
		return nil
	}
	return v.rewrite(m, v.was, v.number)
}

// rewrite sets each variable slot of m, whose script is sc, to what to gives.
func (v *variableNumbers) rewrite(m *mapedit.Editor, sc alm.Script, to func(uint32) uint32) error {
	var err error
	variableSlots(sc, func(k mapedit.Kind, index, slot int, value uint32) {
		if next := to(value); err == nil && next != value {
			err = m.SetField(k, index, "value"+strconv.Itoa(slot), int64(int32(next)))
		}
	})
	return err
}

// keeps is what the labels file keeps of v, used being the numbers in use.
func (v *variableNumbers) keeps(used map[uint32]bool) mapVariables {
	var out mapVariables
	for n, cell := range v.cells {
		if label := v.kept[n].Label; label != "" || n != cell || !used[n] {
			if out == nil {
				out = mapVariables{}
			}
			out[n] = mapVariable{Cell: cell, Label: label}
		}
	}
	return out
}

// numbers is the variables as an edit in progress has them, else as the map
// and the workspace do.
func (s *mapInspectionEdits) numbers() *variableNumbers {
	if s.stage != nil && s.stage.variables != nil {
		return s.stage.variables
	}
	if s.workspace == nil && s.model != nil {
		_ = s.prepareWorkspace()
	}
	return numbersOf(s.model, s.workspace)
}

// numberedModel is m with its nodes naming variables by number: m itself when
// every number is its cell.
func numberedModel(m *mapedit.Editor, v *variableNumbers) *mapedit.Editor {
	if v == nil {
		return m
	}
	same := true
	variableSlots(v.was, func(_ mapedit.Kind, _, _ int, cell uint32) { same = same && v.number(cell) == cell })
	if same {
		return m
	}
	next := m.Clone()
	if v.numberModel(next) != nil {
		return m
	}
	return next
}

// shownKeep is the last numbered copy shown made and what it was made of.
type shownKeep struct {
	from *mapedit.Editor
	kept mapVariables
	out  *mapedit.Editor
}

// shown is the map as the mapmaker reads it, its nodes naming numbers.
func (s *mapInspectionEdits) shown() *mapedit.Editor {
	if s.workspace == nil || len(s.workspace.Variables) == 0 {
		return s.model
	}
	if k := s.shownMap; k.out == nil || k.from != s.model || !maps.Equal(k.kept, s.workspace.Variables) {
		s.shownMap = shownKeep{s.model, maps.Clone(s.workspace.Variables), numberedModel(s.model, numbersOf(s.model, s.workspace))}
	}
	return s.shownMap.out
}

// begin puts m, the copy an edit writes, into numbers.
func (st *workspaceStage) begin(m *mapedit.Editor) error {
	if st.root.workspace == nil {
		_ = st.root.prepareWorkspace()
	}
	st.variables = numbersOf(m, st.root.workspace)
	if st.variables != nil {
		maps.Copy(st.variables.names, st.root.variableNames)
		st.variables.held = func() map[string][]byte {
			w := st.next
			if w == nil {
				w = st.root.workspace
			}
			if w == nil {
				return nil
			}
			return w.Dialogues
		}
	}
	return st.variables.numberModel(m)
}

// settleVariables gives each variable of the edited map m its cell and writes
// the cells into its nodes: a new variable a free one, a variable whose cell
// the edit took another, once marks with it. The workspace of the stage keeps
// the numbers.
func (s *mapInspectionEdits) settleVariables(st *workspaceStage, m *mapedit.Editor) error {
	v := st.variables
	if v == nil {
		return nil
	}
	_, sc, err := wizardScript(m)
	if err != nil {
		return err
	}
	w := st.root.workspace
	if st.next != nil {
		w = st.next
	}
	var dialogues map[string][]byte
	var held mapVariables
	if w != nil {
		dialogues, held = w.Dialogues, w.Variables
	}
	used := map[uint32]bool{}
	variableSlots(sc, func(_ mapedit.Kind, _, _ int, number uint32) { used[number] = true })
	if err := v.part(dialogues, used); err != nil {
		return err
	}
	for n, label := range v.brought {
		if used[n] && !v.has(n) {
			v.kept[n] = mapVariable{Label: label}
		}
	}
	for n, label := range v.names {
		if used[n] || v.has(n) {
			if label = strings.TrimSpace(label); label != "" && !labelAllowed(label) {
				return wordErr("editor.labels.bad", maxLabelRunes)
			}
			v.kept[n] = mapVariable{Label: label}
		}
	}
	moved := map[uint32]uint32{} // old cell to number
	var homeless []uint32
	limits := m.Profile()
	follows := map[uint32]uint32{}
	for _, n := range slices.Sorted(maps.Keys(v.cells)) {
		cell := v.cells[n]
		if v.used[n] && !used[n] && v.kept[n].Label == "" {
			v.drop(n)
			continue
		}
		at, stays := v.follow(sc, limits, cell)
		switch {
		case !stays || v.leave[n]:
			homeless = append(homeless, n)
		case at != cell:
			follows[n] = at
		default:
			continue
		}
		moved[cell] = n
	}
	for _, n := range moved {
		v.drop(n)
	}
	for n, at := range follows {
		v.put(n, at)
	}
	var fresh []uint32
	for n := range used {
		if !v.has(n) && !slices.Contains(homeless, n) {
			fresh = append(fresh, n)
		}
	}
	slices.Sort(fresh)
	room := v.room(sc, limits)
	if need := len(fresh) + len(homeless); need > 0 {
		if free := room.count(); need > free {
			return variablesFull(limits, need, free)
		}
	}
	for _, n := range append(fresh, homeless...) {
		if _, err := v.take(n, room); err != nil {
			return err
		}
	}
	if err := v.rewrite(m, sc, v.cell); err != nil {
		return err
	}
	if len(moved) > 0 {
		files, err := dialogueMarks(dialogues, func(cell uint32) uint32 {
			if n, ok := moved[cell]; ok {
				return v.cells[n]
			}
			return cell
		})
		if err != nil {
			return err
		}
		if len(files) > 0 {
			next, err := st.workspace()
			if err != nil {
				return err
			}
			maps.Copy(next.Dialogues, files)
		}
	}
	if keeps := v.keeps(used); !maps.Equal(keeps, held) {
		next, err := st.workspace()
		if err != nil {
			return err
		}
		next.Variables = keeps
	}
	return raiseVariables(m, v, used)
}

// openVariables joins the labels file's variables to the opened map: a cell a
// node or a mark names stays, a kept variable nobody uses gets a free cell
// when its own is taken, and a used cell whose number the file gives to
// another variable gets another number. It answers the numbers that changed.
func openVariables(w *editorWorkspaceState, m *mapedit.Editor, kept mapVariables) []uint32 {
	w.Variables = kept
	v := numbersOf(m, w)
	if v == nil || len(kept) == 0 {
		return nil
	}
	var changed []uint32
	for _, n := range slices.Sorted(maps.Keys(v.cells)) {
		if _, ok := kept[n]; !ok && v.cells[n] != n {
			changed = append(changed, n)
		}
		if v.used[n] {
			continue
		}
		cell := v.cells[n]
		v.drop(n)
		room := v.room(v.was, v.limits)
		if room.free(cell) {
			v.put(n, cell)
			continue
		}
		changed = append(changed, n)
		if _, err := v.take(n, room); err != nil {
			delete(v.kept, n)
		}
	}
	w.Variables = v.keeps(v.used)
	return changed
}

// noteVariables says which numbers openVariables changed.
func (s *mapInspectionEdits) noteVariables(changed []uint32) {
	if len(changed) == 0 {
		return
	}
	names := make([]string, len(changed))
	for i, n := range changed {
		names[i] = strconv.FormatUint(uint64(n), 10)
	}
	note := fmt.Sprintf(s.inspector.word("editor.variables.reopened"), strings.Join(names, ", "))
	if s.openNote != "" {
		note = s.openNote + " " + note
	}
	s.openNote = note
}

// misplaced are the numbers of the variables that lose their value in play:
// one an action or a once mark writes, in a cell the game or a check writes.
func (v *variableNumbers) misplaced(w *editorWorkspaceState) []uint32 {
	if v == nil {
		return nil
	}
	written := map[uint32]bool{}
	variableSlots(v.was, func(k mapedit.Kind, _, _ int, cell uint32) {
		written[v.number(cell)] = written[v.number(cell)] || k == mapedit.KindAction
	})
	if w != nil {
		_, _ = dialogueMarks(w.Dialogues, func(cell uint32) uint32 { written[v.number(cell)] = true; return cell })
	}
	var out []uint32
	for n := range written {
		if cell := v.cells[n]; written[n] && (cell >= variableRoom(v.limits) || gameWritesCell(v.was, v.limits, cell) || ownerOfCell(v.was, cell) == cellResult) {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

// MoveVariables gives each misplaced variable a free cell as one edit.
func (s *mapInspectionEdits) MoveVariables() (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	return s.change(func(*mapedit.Editor) (bool, error) {
		w := s.workspace
		for _, n := range numbersOf(s.model, w).misplaced(w) {
			s.stage.variables.leave[n] = true
		}
		return len(s.stage.variables.leave) > 0, nil
	})
}

// NameVariables holds the names the next edits write with the variables they
// use; nil holds none.
func (s *mapInspectionEdits) NameVariables(names map[uint32]string) { s.variableNames = names }

// LabelVariable gives variable register the number and the label, an empty
// label for none; a register that is no variable, named by its own number, is
// a new one. The numbers are workspace edits, saved in the labels file.
func (s *mapInspectionEdits) LabelVariable(register, number uint32, label string) (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	label = strings.TrimSpace(label)
	if label != "" && !labelAllowed(label) {
		return nil, wordErr("editor.labels.bad", maxLabelRunes)
	}
	if !s.Offers(reflect.TypeFor[ui.InspectionVariableLabels]()) {
		return nil, s.refuse()
	}
	return s.change(func(m *mapedit.Editor) (bool, error) {
		v := s.stage.variables
		switch {
		case v == nil || !v.has(register) && register != number:
			return false, wordErr("editor.labels.notvariable", register)
		case v.replyOnly(register):
			return false, wordErr("editor.variables.numbertaken", register)
		case !v.has(register):
			if _, err := v.take(number, v.room(v.was, v.limits)); err != nil {
				return false, err
			}
		case register == number && label == "" && !v.used[register]:
			v.drop(register)
			delete(v.kept, register)
			v.wrote = true
			return false, nil
		case number > math.MaxInt32:
			return false, wordErr("editor.variables.badnumber", math.MaxInt32)
		case register != number:
			if v.has(number) {
				return false, wordErr("editor.variables.numbertaken", number)
			}
			_, sc, err := wizardScript(m)
			if err != nil {
				return false, err
			}
			if err := v.rewrite(m, sc, func(n uint32) uint32 {
				if n == register {
					return number
				}
				return n
			}); err != nil {
				return false, err
			}
			cell := v.cells[register]
			v.drop(register)
			v.put(number, cell)
			v.used[number], v.marked[number] = v.used[register], v.marked[register]
			delete(v.used, register)
			delete(v.marked, register)
			delete(v.plain, register)
			delete(v.kept, register)
		}
		v.kept[number], v.plain[number], v.wrote = mapVariable{Label: label}, true, true
		return false, nil
	})
}
