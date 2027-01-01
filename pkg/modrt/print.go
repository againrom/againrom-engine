package modrt

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"go.starlark.net/starlark"
)

// printLines is how many lines a mod prints in one step of the game, or in one
// load, one drawing and one press.
const (
	printLines = 64
	printBytes = 512
)

// printing tells what one mod prints. A nil tell keeps the lines silent.
type printing struct {
	tell func(string)
	mu   sync.Mutex
	// step is the step of the game that inStep lines were printed in.
	step   uint64
	inStep int
	over   bool
	// drawn holds the last text of each line a drawing told: a picture drawn
	// again tells only what changed.
	drawn map[string]string
}

// printRun is one run of a function of the mod.
type printRun struct {
	to    *printing
	count int
	// event counts the lines of all events of one step together.
	event bool
	draws bool
	at    map[string]int
	// held keeps the lines of a press until it is known that no step of the
	// game runs it again.
	holds bool
	held  []string
}

func (p *printing) run(t *starlark.Thread) *printRun {
	r := &printRun{to: p}
	t.SetLocal("print", r)
	t.Print = func(t *starlark.Thread, msg string) { r.line(t, msg) }
	return r
}

func (r *printRun) inStep(step uint64) {
	r.event = true
	if r.to == nil {
		return
	}
	r.to.mu.Lock()
	defer r.to.mu.Unlock()
	if r.to.step != step {
		r.to.step, r.to.inStep = step, 0
	}
}

func (r *printRun) line(t *starlark.Thread, msg string) {
	p := r.to
	if p == nil || p.tell == nil {
		return
	}
	pos := t.CallFrame(1).Pos
	at := fmt.Sprintf("%s:%d", pos.Filename(), pos.Line)
	p.mu.Lock()
	defer p.mu.Unlock()
	count := &r.count
	if r.event {
		count = &p.inStep
	}
	if *count++; *count > printLines {
		p.full(at)
		return
	}
	line := at + ": " + msg
	switch {
	case r.draws:
		if r.at == nil {
			r.at = map[string]int{}
		}
		r.at[at]++
		key := fmt.Sprint(at, "#", r.at[at])
		if was, told := p.drawn[key]; told && was == msg {
			return
		}
		if p.drawn == nil {
			p.drawn = map[string]string{}
		}
		p.drawn[key] = msg
		p.tell(line)
	case r.holds:
		r.held = append(r.held, line)
	default:
		p.tell(line)
	}
}

func (p *printing) full(at string) {
	if !p.over {
		p.over = true
		p.tell(fmt.Sprintf("%s: more than %d lines in one step; the rest is not printed, and this is told once", at, printLines))
	}
}

// told gives out the held lines of a press that no step runs again.
func (r *printRun) told() {
	if r.to == nil || r.to.tell == nil {
		return
	}
	for _, line := range r.held {
		r.to.tell(line)
	}
	r.held = nil
}

// printCall costs the same whether or not the lines are seen, so that machines
// that do not show them stop a script at the same place.
func printCall(t *starlark.Thread, _ *starlark.Builtin, a starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	if len(kw) > 0 {
		return nil, errors.New("print needs positional arguments")
	}
	if err := charge(t, 4+len(a), 0); err != nil {
		return nil, err
	}
	r, _ := t.Local("print").(*printRun)
	if r == nil || r.to == nil || r.to.tell == nil {
		return starlark.None, nil
	}
	lang, _ := t.Local("lang").(string)
	var b strings.Builder
	for i, v := range a {
		if i > 0 {
			b.WriteByte(' ')
		}
		printValue(&b, v, lang, false)
	}
	msg := b.String()
	if len(msg) > printBytes {
		msg = strings.ToValidUTF8(msg[:printBytes], "") + "..."
	}
	r.line(t, msg)
	return starlark.None, nil
}

// printValue writes v and stops soon after the longest line.
func printValue(b *strings.Builder, v starlark.Value, lang string, inside bool) {
	if b.Len() > printBytes {
		return
	}
	switch x := translated(v, lang).(type) {
	case starlark.String:
		if inside {
			b.WriteString(x.String())
		} else {
			for _, r := range string(x) {
				b.WriteRune(max(r, ' '))
			}
		}
	case *starlark.List:
		printItems(b, x, "[", "]", lang)
	case starlark.Tuple:
		printItems(b, x, "(", ")", lang)
	case *starlark.Dict:
		b.WriteByte('{')
		for i, pair := range x.Items() {
			if i > 0 {
				b.WriteString(", ")
			}
			printValue(b, pair[0], lang, true)
			b.WriteString(": ")
			printValue(b, pair[1], lang, true)
			if b.Len() > printBytes {
				return
			}
		}
		b.WriteByte('}')
	default:
		b.WriteString(x.String())
	}
}

func printItems(b *strings.Builder, list starlark.Indexable, from, to, lang string) {
	b.WriteString(from)
	for i := range list.Len() {
		if i > 0 {
			b.WriteString(", ")
		}
		printValue(b, list.Index(i), lang, true)
		if b.Len() > printBytes {
			return
		}
	}
	b.WriteString(to)
}
