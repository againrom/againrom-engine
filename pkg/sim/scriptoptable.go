package sim

// checkArm is one check opcode's body. i and tr are the observer's: the
// check's own subscript and the trace, nil on an ordinary step. The arm
// reports through out.
type checkArm func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome)

// instantArm is one instant opcode's body.
type instantArm func(w *World, in ScriptInstant, obs *castObs)

// checkOutcome is what one check dispatch did, for the trace: whether it
// reached an arm, whether it wrote its register and why it stayed silent.
type checkOutcome struct {
	w          *World
	register   int32
	dispatched bool
	wrote      bool
	silence    ScriptSilence
}

func (o *checkOutcome) write(v int32) {
	o.w.setRegister(o.register, v)
	o.wrote = true
}

// scriptCheckOp and scriptInstantOp are one row of a game's op table. own
// marks the game's own body, which runs on every machine; a shared body runs
// only where the script's machine supports the op.
type scriptCheckOp struct {
	arm checkArm
	own bool
}

type scriptInstantOp struct {
	arm instantArm
	own bool
}

// scriptOpTable is a game's one script op table: for each opcode the one body
// that game runs.
type scriptOpTable struct {
	check   map[int32]scriptCheckOp
	instant map[int32]scriptInstantOp
}

// newScriptOpTable builds a game's op table from the shared arms and the
// game's own rows; an own row replaces the shared arm of its opcode.
func newScriptOpTable(own scriptOpRows) scriptOpTable {
	t := scriptOpTable{
		check:   make(map[int32]scriptCheckOp, len(sharedCheckOps)+len(own.check)),
		instant: make(map[int32]scriptInstantOp, len(sharedInstantOps)+len(own.instant)),
	}
	for op, arm := range sharedCheckOps {
		t.check[op] = scriptCheckOp{arm: arm}
	}
	for op, body := range own.check {
		t.check[op] = scriptCheckOp{arm: ownCheckArm(body), own: true}
	}
	for op, arm := range sharedInstantOps {
		t.instant[op] = scriptInstantOp{arm: arm}
	}
	for op, body := range own.instant {
		t.instant[op] = scriptInstantOp{arm: body, own: true}
	}
	return t
}

// firstGameOps and secondGameOps are the two games' op tables. Every profile
// of a game holds the same maps, so profiles compare equal by content.
var (
	firstGameOps  = newScriptOpTable(firstGameRows)
	secondGameOps = newScriptOpTable(secondGameRows)
)

// ownCheckArm runs a game's own check row: the value it returns is written,
// and a row whose unit does not exist writes nothing.
func ownCheckArm(body func(*World, ScriptCheck) (int32, bool)) checkArm {
	return func(w *World, c ScriptCheck, _ int32, _ *ScriptTrace, out *checkOutcome) {
		v, ok := body(w, c)
		if ok {
			out.write(v)
		} else {
			out.silence = ScriptSilenceNoUnit
		}
	}
}

// unitCheckArm is an arm that measures the check's unit, resolved first.
func unitCheckArm(body func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome, e Entity)) checkArm {
	return func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome) {
		e, ok := w.scriptEntity(c.Unit, c.HasUnit)
		if !ok {
			// The reference did not resolve, so there is nothing to measure. No
			// register is written, exactly as for an unimplemented arm.
			out.silence = ScriptSilenceNoUnit
			tr.silence(i, c, ScriptSilenceNoUnit)
			return
		}
		body(w, c, i, tr, out, e)
	}
}
