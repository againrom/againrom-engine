package mapedit

import (
	"fmt"

	"againrom/pkg/formats/alm"
	"againrom/pkg/scriptprofile"
)

// A win or lose arm is the script shape the shipped maps author: an action
// node that runs instant 4 (win) or 5 (lose), a condition node that measures
// the target, a constant node, and a trigger that compares the two once
// (MISSION-WIN-003, TRIG-ACT-004, TRIG-CMP-006, TRIG-FIRE-007). The four arms
// are rows of armTable; AddArm builds any of them from its row.

// ArmKind names a row of the arm table.
type ArmKind int

const (
	ArmWinUnit      ArmKind = iota // won when the target unit dies
	ArmWinGroup                    // won when the target group has no member its game counts
	ArmWinStructure                // won when the target structure's health is at or below zero
	ArmLoseUnit                    // lost when the target unit dies
)

// The check opcodes an arm measures with (TRIG-COND-003) and the comparison
// codes of a trigger pair (TRIG-CMP-006).
const (
	checkGroupCount  = 1  // the group's member count (TRIG-COUNT-015, TRIG-EMPTY-018)
	checkAlive       = 5  // 0 when the unit is dead
	checkStructField = 21 // the structure's word at +0x42 (TRIG-CHECK-053)
	constOpcode      = 0x10002

	cmpEqual     = 0
	cmpLessEqual = 5
)

const (
	instantWin  = 4
	instantLose = 5
)

// Arm is one row of the arm table: what the arm's records say. Target is the
// parameter type code of the check's one parameter (ALM-TRIG-046).
type Arm struct {
	Name        string // "win" or "lose"
	Instant     uint32
	ActionLabel string
	TriggerName string
	Check       uint32
	CheckLabel  string
	Target      uint32
	Compare     uint32 // trigger comparison code of (check, constant)
	ConstValue  uint32
	// ActionParams are the action node's parameters: the second game's lose
	// action stores its first as the failure reason (R2-ENGINE-1729).
	ActionParams []ScriptParam
}

// armKey is a row of the arm table: the game's operation vocabulary and the
// arm.
type armKey struct {
	ops  scriptprofile.Ops
	kind ArmKind
}

// secondLoseReason is the failure reason the second game's lose arm stores:
// above 0 it is sent as defeat (R2-ENGINE-1729). The installed maps store 0
// or 5 to 9, and map 96's triggered 5 lies outside its mission's failure cache
// (R2-ENGINE-630); the failure text of a reason is Unknown there
// (R2-ENGINE-629).
const secondLoseReason = 5

// armTable holds each game's rows. The second game's unit arms measure check
// 5, which is 0 once the unit's state is 16, the state its death sets
// (R2-ENGINE-1315, R2-ENGINE-627). Its group arm measures check 1, the count
// of the group's living and unconscious members (R2-ENGINE-2285). Its
// structure arm measures check 21, the signed word +0x42 the load leaves at
// the row's parameter 3, or 0 for a Building-arm kind whose file word 0x0c is
// 0 (R2-ENGINE-2656); the editor refuses a structure the load leaves at 0.
var armTable = map[armKey]Arm{
	{scriptprofile.OpsSecond, ArmWinUnit}: {Name: "win", Instant: instantWin, ActionLabel: "Win: add to win counter", TriggerName: "Win",
		Check: checkAlive, CheckLabel: "Win unit alive?", Target: paramUnit, Compare: cmpEqual},
	{scriptprofile.OpsSecond, ArmWinGroup}: {Name: "win", Instant: instantWin, ActionLabel: "Win: add to win counter", TriggerName: "Win",
		Check: checkGroupCount, CheckLabel: "Win group count", Target: paramGroup, Compare: cmpEqual},
	{scriptprofile.OpsSecond, ArmWinStructure}: {Name: "win", Instant: instantWin, ActionLabel: "Win: add to win counter", TriggerName: "Win",
		Check: checkStructField, CheckLabel: "Win structure health", Target: paramStructure, Compare: cmpLessEqual},
	{scriptprofile.OpsSecond, ArmLoseUnit}: {Name: "lose", Instant: instantLose, ActionLabel: "Lose: store failure reason", TriggerName: "Lose",
		Check: checkAlive, CheckLabel: "Lose unit alive?", Target: paramUnit, Compare: cmpEqual,
		ActionParams: []ScriptParam{{Type: paramInt, Value: secondLoseReason}}},
	{scriptprofile.OpsFirst, ArmWinUnit}: {Name: "win", Instant: instantWin, ActionLabel: `Force "Mission Complete" state`, TriggerName: "Win",
		Check: checkAlive, CheckLabel: "Win unit alive?", Target: paramUnit, Compare: cmpEqual},
	{scriptprofile.OpsFirst, ArmWinGroup}: {Name: "win", Instant: instantWin, ActionLabel: `Force "Mission Complete" state`, TriggerName: "Win",
		Check: checkGroupCount, CheckLabel: "Win group count", Target: paramGroup, Compare: cmpEqual},
	{scriptprofile.OpsFirst, ArmWinStructure}: {Name: "win", Instant: instantWin, ActionLabel: `Force "Mission Complete" state`, TriggerName: "Win",
		Check: checkStructField, CheckLabel: "Win structure health", Target: paramStructure, Compare: cmpLessEqual},
	{scriptprofile.OpsFirst, ArmLoseUnit}: {Name: "lose", Instant: instantLose, ActionLabel: `Force "Mission Fail" state`, TriggerName: "Lose",
		Check: checkAlive, CheckLabel: "Lose unit alive?", Target: paramUnit, Compare: cmpEqual},
}

// HasArm reports whether the map's game has a row for kind.
func (e *Editor) HasArm(kind ArmKind) bool {
	_, ok := armTable[armKey{e.Profile().Ops, kind}]
	return ok
}

// ArmConditions is how many condition nodes, and so binder registers, AddArm
// appends: the check and the constant it is compared with.
const ArmConditions = 2

// AddArm appends one arm for target as one edit: an instant node, the check
// node, a constant node holding the arm's limit and a trigger that compares
// them once. Every id is one above the highest of its array (ALM-TRIG-045);
// the unwritten bytes of each record are zero (DIV-3183). A map whose arrays
// have no room for the arm is refused with nothing written.
func (e *Editor) AddArm(kind ArmKind, target uint32) error {
	limits := e.Profile()
	arm, ok := armTable[armKey{limits.Ops, kind}]
	if !ok {
		return fmt.Errorf("mapedit: no arm %d", kind)
	}
	switch arm.Target {
	case paramUnit:
		if target < 1 || target > 0xFFFF {
			return fmt.Errorf("mapedit: a %s target is 1..65535, not %d", arm.Name, target)
		}
	case paramStructure:
		if target == 0 || target != alm.ShopStockID(uint16(target)) {
			return fmt.Errorf("mapedit: invalid structure target %d", target)
		}
	}
	if err := e.scriptRoom(ArmConditions, 1); err != nil {
		return err
	}
	actionID, err := e.NextScriptID(KindAction)
	if err != nil {
		return err
	}
	checkID, err := e.NextScriptID(KindCondition)
	if err != nil {
		return err
	}
	if actionID > scriptprofile.MaxID || checkID+1 > scriptprofile.MaxID {
		return fmt.Errorf("mapedit: the next node id passes %d", scriptprofile.MaxID)
	}
	action, err := NewScriptNode(arm.ActionLabel, arm.Instant, actionID, arm.ActionParams...)
	if err != nil {
		return err
	}
	check, err := NewScriptNode(arm.CheckLabel, arm.Check, checkID, ScriptParam{Type: arm.Target, Value: target})
	if err != nil {
		return err
	}
	limit, err := NewScriptNode("Constant", constOpcode, checkID+1, ScriptParam{Type: paramInt, Value: arm.ConstValue})
	if err != nil {
		return err
	}
	trigger, err := e.NewTrigger(alm.ScriptTrigger{Name: arm.TriggerName, Left: []uint32{checkID}, Right: []uint32{checkID + 1},
		Cmp: []uint32{arm.Compare}, Acts: []uint32{actionID}, Once: 1})
	if err != nil {
		return err
	}
	_, err = e.PlaceAll([]Placement{{KindAction, action}, {KindCondition, check}, {KindCondition, limit}, {KindTrigger, trigger}})
	return err
}
