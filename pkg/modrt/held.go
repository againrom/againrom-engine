package modrt

import (
	"errors"
	"fmt"
	"math/bits"
	"reflect"
	"runtime"
	"runtime/metrics"

	"go.starlark.net/starlark"
	"go.starlark.net/syntax"

	"againrom/pkg/mod"
)

// MaxHeld bounds the bytes the values of one mod's script may hold, as
// MaxSteps bounds its work.
const MaxHeld = 128 << 20

// heldLook is the heap at which the garbage is collected to see what the values
// hold. It is no whole multiple of the bound: a value that doubles leaves as
// much garbage as it holds, so the heap then stands at such a multiple and a
// later statement's few bytes would pass it.
const heldLook = MaxHeld + MaxHeld/4

// valueBytes is what one value of a list costs: its place and a number.
const valueBytes = 32

var heldText = fmt.Sprintf("the script holds more than %d MB of values", MaxHeld>>20)

// heldWatch measures the heap growth since a mod's script began. The
// interpreter asks it between steps, so a script that grows its values is
// stopped at the statement that passed the bound. The operations that could
// pass it many times over within one step are the guards below.
type heldWatch struct {
	sample [1]metrics.Sample
	base   uint64
}

func newHeldWatch() *heldWatch {
	w := &heldWatch{}
	w.sample[0].Name = "/memory/classes/heap/objects:bytes"
	w.base = w.heap()
	return w
}

func (w *heldWatch) heap() uint64 {
	metrics.Read(w.sample[:])
	return w.sample[0].Value.Uint64()
}

func (w *heldWatch) held() uint64 {
	h := w.heap()
	return h - min(h, w.base)
}

// aside runs do, which reads the mod's data files, and leaves what it keeps
// out of the count: the files are bounded by their own readers.
func (w *heldWatch) aside(do func() error) error {
	before := w.heap()
	defer func() {
		after := w.heap()
		w.base += after - min(after, before)
	}()
	return do()
}

// step stops t at either bound, or lets it run to the next look. The heap
// counts what is dropped too, so past heldLook it is collected first.
// A value takes two steps or more to double, which gives the distance; near
// the bound every step is looked at, so that the refusal names the line.
func (w *heldWatch) step(t *starlark.Thread) {
	if t.Steps >= MaxSteps {
		t.Cancel("too many steps")
		return
	}
	held := w.held()
	if held > heldLook {
		runtime.GC()
		if held = w.held(); held > MaxHeld {
			t.Cancel(heldText)
			return
		}
	}
	next := t.Steps + 1
	if held < MaxHeld/2 {
		next = t.Steps + 2*uint64(bits.Len64(heldLook/max(held, 1<<20)))
	}
	t.SetMaxExecutionSteps(min(MaxSteps, next))
}

// repeatName is the guard of x * y: no script can write this name.
const repeatName = "*"

// guarded are the names a script gets in place of the interpreter's own: the
// ones that write out a whole range at once, and the guard of x * y.
var guarded = func() starlark.StringDict {
	d := starlark.StringDict{repeatName: starlark.NewBuiltin(repeatName, repeat)}
	for _, name := range []string{"list", "tuple", "sorted", "reversed", "enumerate", "zip"} {
		own := starlark.Universe[name]
		d[name] = starlark.NewBuiltin(name, func(t *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
			// zip stops at its shortest argument; the others read the first.
			n := -1
			for i, a := range args {
				if l := starlark.Len(a); i == 0 || name == "zip" && l < n {
					n = l
				}
			}
			size := valueBytes
			if name == "zip" {
				size += len(args) * (valueBytes / 2)
			}
			if err := admit(t, n, size); err != nil {
				return nil, err
			}
			return starlark.Call(t, own, args, kwargs)
		})
	}
	return d
}()

// admit refuses n values of size bytes past the bound, and has the watch look
// right after a large one.
func admit(t *starlark.Thread, n, size int) error {
	if n > MaxHeld/size {
		return errors.New(heldText)
	}
	if n > 1<<20/size {
		t.SetMaxExecutionSteps(t.Steps)
	}
	return nil
}

// repeat is x * y, refused before it writes a text or a list past the bound.
func repeat(t *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, _ []starlark.Tuple) (starlark.Value, error) {
	x, y := args[0], args[1]
	if _, ok := x.(starlark.Int); ok {
		x, y = y, x
	}
	if times, ok := y.(starlark.Int); ok {
		size := 0
		switch x.(type) {
		case starlark.String, starlark.Bytes:
			size = 1
		case *starlark.List, starlark.Tuple:
			size = valueBytes / 2
		}
		if n, small := times.Int64(); size > 0 && starlark.Len(x) > 0 && (!small || n > 0) {
			if !small || n > MaxHeld {
				n = MaxHeld + 1
			}
			if err := admit(t, starlark.Len(x)*int(n), size); err != nil {
				return nil, err
			}
		}
	}
	return starlark.Binary(syntax.STAR, args[0], args[1])
}

// execFile runs a file of the mod as starlark.ExecFileOptions does, under the
// guards.
func (l *loader) execFile(t *starlark.Thread, rel string, src []byte) (starlark.StringDict, error) {
	if l.script != nil {
		l.script.depth++
		defer func() { l.script.depth-- }()
		l.script.bytes += len(src)
		if len(src) > 64<<10 || l.script.bytes > 256<<10 || l.script.depth > 32 {
			return nil, fmt.Errorf("%s:1: script size or load depth exceeded", rel)
		}
	}
	f, err := fileOptions.Parse(rel, src, 0)
	if err != nil {
		return nil, err
	}
	env := guarded
	if l.script != nil {
		if err := l.script.check(f); err != nil {
			return nil, err
		}
		l.script.draw.press.read(rel, f)
		l.script.files = append(l.script.files, mod.ScriptFile{Path: rel, Source: src})
		env = eventEnv
	}
	if err := moveDefinitions(f); err != nil {
		return nil, err
	}
	guardRepeats(reflect.ValueOf(f), l.script)
	prog, err := starlark.FileProgram(f, env.Has)
	if err != nil {
		return nil, err
	}
	globals, err := prog.Init(t, env)
	globals.Freeze()
	if l.script != nil && err == nil {
		l.script.draw.press.hold(rel, globals)
	}
	return globals, err
}

func literalDefault(x syntax.Expr) bool {
	switch v := x.(type) {
	case *syntax.Literal:
		return v.Token == syntax.INT || v.Token == syntax.FLOAT || v.Token == syntax.STRING
	case *syntax.Ident:
		return v.Name == "None" || v.Name == "True" || v.Name == "False"
	case *syntax.UnaryExpr:
		n, ok := v.X.(*syntax.Literal)
		return v.Op == syntax.MINUS && ok && (n.Token == syntax.INT || n.Token == syntax.FLOAT)
	}
	return false
}

func movableDefinition(d *syntax.DefStmt) bool {
	for _, p := range d.Params {
		if arg, ok := p.(*syntax.BinaryExpr); ok && arg.Op == syntax.EQ && !literalDefault(arg.Y) {
			return false
		}
	}
	return true
}

// Keep the file docstring and leading loads ahead of the functions.
func moveDefinitions(f *syntax.File) error {
	start := 0
	for i, stmt := range f.Stmts {
		if i == 0 {
			if expr, ok := stmt.(*syntax.ExprStmt); ok {
				if text, ok := expr.X.(*syntax.Literal); ok && text.Token == syntax.STRING {
					start++
					continue
				}
			}
		}
		if _, ok := stmt.(*syntax.LoadStmt); !ok {
			break
		}
		start++
	}
	first := map[string]syntax.Position{}
	var defs, body []syntax.Stmt
	for _, stmt := range f.Stmts[start:] {
		if d, ok := stmt.(*syntax.DefStmt); ok {
			name := d.Name.Name
			if prev, seen := first[name]; seen {
				return syntax.Error{Pos: d.Name.NamePos, Msg: fmt.Sprintf("function %s already defined at %s:%d", name, prev.Filename(), prev.Line)}
			}
			first[name] = d.Name.NamePos
			if movableDefinition(d) {
				defs = append(defs, d)
				continue
			}
		}
		body = append(body, stmt)
	}
	copy(f.Stmts[start:], defs)
	copy(f.Stmts[start+len(defs):], body)
	return nil
}

var exprType = reflect.TypeFor[syntax.Expr]()

// guardRepeats turns every x * y under v into a call of repeat at the same
// place of the file, and x *= y of a plain name into x = x * y.
func guardRepeats(v reflect.Value, script *scriptLimits) {
	call := func(at syntax.Position, x, y syntax.Expr) syntax.Expr {
		return &syntax.CallExpr{Fn: &syntax.Ident{NamePos: at, Name: repeatName}, Lparen: at, Args: []syntax.Expr{x, y}, Rparen: at}
	}
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			return
		}
		guardRepeats(v.Elem(), script)
		if script != nil {
			if v.Type() == exprType {
				v.Set(reflect.ValueOf(script.guard(v.Interface().(syntax.Expr))))
			}
			return
		}
		if b, ok := v.Interface().(*syntax.BinaryExpr); ok && b.Op == syntax.STAR && v.Type() == exprType {
			v.Set(reflect.ValueOf(call(b.OpPos, b.X, b.Y)))
		}
		if a, ok := v.Interface().(*syntax.AssignStmt); ok && a.Op == syntax.STAR_EQ {
			if name, plain := a.LHS.(*syntax.Ident); plain {
				a.Op, a.RHS = syntax.EQ, call(a.OpPos, &syntax.Ident{NamePos: name.NamePos, Name: name.Name}, a.RHS)
			}
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if f := v.Field(i); f.CanSet() {
				guardRepeats(f, script)
			}
		}
	case reflect.Slice:
		for i := range v.Len() {
			guardRepeats(v.Index(i), script)
		}
	}
}
