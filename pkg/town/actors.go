package town

import (
	"image"
	"strconv"
	"time"
)

// actor is one program's runtime. reset returns it to a scene never entered
// and prepare to a scene just made ready; enter runs on each entry and leave
// on each hiding of a shown scene; resume runs when a paused scene runs
// again; phase runs one named step; arm and drive are hover reactions; event
// runs one bound action and answers whether it changed state; activeNow and
// runsSheet are layer conditions; draw paints the layer's actor or member.
type actor interface {
	members() []string
	reset(s *Scene)
	prepare(s *Scene)
	enter(s *Scene, now time.Time)
	leave(s *Scene)
	resume(s *Scene, now time.Time)
	phase(s *Scene, phase, name string, now time.Time)
	arm(s *Scene, name string)
	drive(s *Scene, dir int)
	event(s *Scene, do string, args []int) bool
	activeNow() bool
	runsSheet(name string, sheet int) bool
	draw(s *Scene, dst *image.RGBA, layer LayerSpec)
}

// still is a program's answer to every call it takes no part in.
type still struct{}

func (still) members() []string                          { return nil }
func (still) reset(s *Scene)                             {}
func (still) prepare(s *Scene)                           {}
func (still) enter(s *Scene, now time.Time)              {}
func (still) leave(s *Scene)                             {}
func (still) resume(s *Scene, now time.Time)             {}
func (still) arm(s *Scene, name string)                  {}
func (still) drive(s *Scene, dir int)                    {}
func (still) event(s *Scene, do string, args []int) bool { return false }
func (still) activeNow() bool                            { return false }
func (still) runsSheet(name string, sheet int) bool      { return false }

// program is one actor program: the steps it runs, the event actions an actor
// of it answers, the check of its own fields and how its runtime is made.
type program struct {
	name    string
	phases  []string
	actions func(a ActorSpec) []string
	check   func(n *sceneNames, a ActorSpec, where string, fail failure) error
	make    func(a *ActorSpec) actor
}

// answers is the actions of a program whose actors all answer the same names.
func answers(names ...string) func(ActorSpec) []string {
	return func(ActorSpec) []string { return names }
}

// answersStates is the actions of a program that answers its states' names.
func answersStates(a ActorSpec) (out []string) {
	for _, s := range a.States {
		out = append(out, s.Name)
	}
	return append(out, "rest")
}

// programs are the programs an actor may run, in either scene.
var programs = []program{
	{"episode", []string{"trigger", "advance"}, answers(), (*sceneNames).checkEpisode, func(a *ActorSpec) actor { return &Episode{spec: a} }},
	{"pendulum", []string{"advance"}, answers(), (*sceneNames).checkPendulum, func(a *ActorSpec) actor { return &Pendulum{spec: a, Members: make([]Swing, len(a.Members))} }},
	{"stepper", []string{"advance"}, answers(), (*sceneNames).checkRested, func(a *ActorSpec) actor { return &Stepper{spec: a} }},
	{"driven", []string{"advance"}, answers(), (*sceneNames).checkRested, func(a *ActorSpec) actor { return &Driven{spec: a} }},
	{"flock", []string{"settle", "arm", "advance"}, answers(), (*sceneNames).checkFlock, func(a *ActorSpec) actor { return &Flock{spec: a, Progress: make([]int, a.GroupSize)} }},
	{"families", []string{"advance", "schedule"}, answers(), (*sceneNames).checkFamilies, func(a *ActorSpec) actor { return &Families{spec: a, Members: make([]FamilyMember, len(a.Members))} }},
	{"route", []string{"schedule", "advance"}, answers(), (*sceneNames).checkRoute, func(a *ActorSpec) actor { return &Route{spec: a} }},
	{"loop", []string{"publish", "cue", "advance"}, answers(), (*sceneNames).checkLoop, func(a *ActorSpec) actor { return &Loop{spec: a} }},
	{"alternating", []string{"arm", "publish", "cue", "advance"}, answers(), (*sceneNames).checkAlternating, func(a *ActorSpec) actor { return &Alternating{spec: a} }},
	{"selector", []string{"advance"}, answers("select"), (*sceneNames).checkSelector, func(a *ActorSpec) actor { return &Selector{spec: a} }},
	{"priority", []string{"arm", "cue", "advance"}, answersStates, (*sceneNames).checkPriority, func(a *ActorSpec) actor { return &Priority{spec: a} }},
	{"bounce", []string{"advance"}, answers("arm"), (*sceneNames).checkBounce, func(a *ActorSpec) actor { return &Bounce{spec: a} }},
	{"cycle", []string{"advance"}, answers(), (*sceneNames).checkCycle, func(a *ActorSpec) actor { return &Cycle{spec: a} }},
	{"target", nil, answers(), (*sceneNames).checkTarget, func(a *ActorSpec) actor { return &Target{spec: a} }},
	{"training", []string{"advance"}, answers("change"), (*sceneNames).checkTraining, func(a *ActorSpec) actor { return &Training{spec: a} }},
	{"transit", []string{"advance"}, answers("choose"), (*sceneNames).checkTransit, func(a *ActorSpec) actor { return &Transit{spec: a} }},
	{"sound-cycle", []string{"advance"}, answers(), (*sceneNames).checkSoundCycle, func(a *ActorSpec) actor { return &SoundCycle{spec: a} }},
}

// programOf is the row of the named program, the zero row of an unknown one.
func programOf(name string) program {
	for _, p := range programs {
		if p.name == name {
			return p
		}
	}
	return program{}
}

func programNames() (out []string) {
	for _, p := range programs {
		out = append(out, p.name)
	}
	return out
}

// frameAt answers frame i of a sequence, nil out of range.
func frameAt(frames []image.Image, i int) image.Image {
	if i < 0 || i >= len(frames) {
		return nil
	}
	return frames[i]
}

// restFrame is "first" or "last" of a loaded sequence; -1 with none loaded.
func restFrame(rule string, n int) int {
	if rule == "first" {
		if n == 0 {
			return -1
		}
		return 0
	}
	return n - 1
}

// Episode is a one-shot sequence. An armed episode advances one frame per
// admitted step. Its start cue plays at frame 0. A "rewind" episode returns to
// frame 0 and disarms after its last frame, and is frozen with no frames
// loaded. A "hold" episode runs a fixed number of frames whatever is loaded,
// stays on its last count hidden, and rewinds only every RewindEvery ends, a
// count that outlives the scene.
type Episode struct {
	still
	spec    *ActorSpec
	Frame   int
	Enabled bool
	Visible bool
}

func (e *Episode) reset(s *Scene) { e.Frame, e.Enabled, e.Visible = 0, false, true }

func (e *Episode) enter(s *Scene, now time.Time) {
	if e.spec.ResetOnEntry {
		e.Enabled, e.Frame, e.Visible = false, 0, true
	}
}

func (e *Episode) leave(s *Scene) {
	if e.spec.ResetOnEntry {
		e.Enabled, e.Visible = false, false
	}
}

func (e *Episode) arm(s *Scene, name string) { e.Enabled = true }
func (e *Episode) activeNow() bool           { return e.Enabled }

func (e *Episode) cue(s *Scene) {
	c := e.spec.StartSound
	if c == nil {
		return
	}
	for _, slot := range c.Stop {
		s.stop(slot)
	}
	s.sound(c.Slot, c.Key)
}

func (e *Episode) phase(s *Scene, phase, name string, now time.Time) {
	switch phase {
	case "trigger":
		if e.spec.Trigger != nil && s.chance(*e.spec.Trigger) {
			e.Enabled = true
		}
	case "advance":
		if e.spec.End == "hold" {
			e.advanceHeld(s)
			return
		}
		count := len(s.frames(e.spec.Art))
		if e.Enabled && count > 0 && e.Frame == 0 {
			e.cue(s)
		}
		if !e.Enabled || count == 0 {
			return
		}
		e.Frame++
		if e.Frame >= count {
			e.Frame, e.Enabled = 0, false
		}
	}
}

func (e *Episode) loaded(s *Scene) bool { return len(s.frames(e.spec.Art)) == e.spec.Frames }

func (e *Episode) advanceHeld(s *Scene) {
	if !e.Enabled {
		return
	}
	if e.Frame == 0 {
		e.cue(s)
	}
	e.Frame++
	if e.Frame < e.spec.Frames {
		e.Visible = e.loaded(s)
		return
	}
	n := s.proc.ends[e.spec.Name] + 1
	if n >= e.spec.RewindEvery {
		e.Frame, n = 0, 0
	}
	s.proc.ends[e.spec.Name] = n
	e.Visible, e.Enabled = false, false
}

// Shown reports whether the episode's current frame is drawn.
func (e *Episode) Shown(s *Scene) bool {
	if e.spec.End == "hold" {
		return e.Visible && e.loaded(s)
	}
	return true
}

func (e *Episode) draw(s *Scene, dst *image.RGBA, layer LayerSpec) {
	if !e.Shown(s) {
		return
	}
	place(dst, frameAt(s.frames(e.spec.Art), e.Frame), layer)
}

// Pendulum is a group of members swinging between their first and last frames
// under one shared enable. At either end a member rests until a chance holds;
// a member back at its first frame from a backward swing clears the shared
// enable, and the members after it still take their step that phase. With
// Keep each member's step outlives every entry: on entry each member returns
// to frame 0 with its kept step, takes one step and rests unarmed, and each
// later step is kept in the process.
type Pendulum struct {
	still
	spec    *ActorSpec
	Enabled bool
	Members []Swing
}

// Swing is one pendulum member's frame and step.
type Swing struct{ Frame, Step int }

func (p *Pendulum) members() []string {
	var out []string
	for _, m := range p.spec.Members {
		out = append(out, m.Name)
	}
	return out
}

func (p *Pendulum) reset(s *Scene) {
	p.Enabled = false
	for i := range p.Members {
		p.Members[i] = Swing{}
	}
	if p.spec.Keep {
		key := s.keepKey(p.spec)
		for i, m := range p.spec.Members {
			p.Members[i].Step = s.proc.kept[key+"/"+m.Name].Direction
		}
	}
}

// keep stores each member's step in the process.
func (p *Pendulum) keep(s *Scene) {
	if !p.spec.Keep {
		return
	}
	key := s.keepKey(p.spec)
	for i, m := range p.spec.Members {
		s.proc.kept[key+"/"+m.Name] = keptProgress{Direction: p.Members[i].Step}
	}
}

func (p *Pendulum) enter(s *Scene, now time.Time) {
	if !p.spec.Keep {
		return
	}
	p.reset(s)
	for i, m := range p.spec.Members {
		p.swing(s, &p.Members[i], len(s.frames(m.Art)))
	}
	p.keep(s)
	p.Enabled = false
}

func (p *Pendulum) arm(s *Scene, name string) { p.Enabled = true }
func (p *Pendulum) activeNow() bool           { return p.Enabled }

func (p *Pendulum) phase(s *Scene, phase, name string, now time.Time) {
	if phase != "advance" || !p.Enabled {
		return
	}
	for i, m := range p.spec.Members {
		p.swing(s, &p.Members[i], len(s.frames(m.Art)))
	}
	p.keep(s)
}

func (p *Pendulum) swing(s *Scene, w *Swing, count int) {
	if count == 0 {
		return
	}
	if w.Frame == 0 && w.Step == -1 {
		w.Step = 0
		p.Enabled = false
		return
	}
	if w.Frame == 0 && w.Step == 0 {
		if s.chance(*p.spec.Chance) {
			w.Step = 1
		}
	} else if w.Frame == count-1 {
		w.Step = 0
		if s.chance(*p.spec.Chance) {
			w.Step = -1
		}
	}
	w.Frame += w.Step
}

// Member answers the named member's swing.
func (p *Pendulum) Member(name string) *Swing {
	for i, m := range p.spec.Members {
		if m.Name == name {
			return &p.Members[i]
		}
	}
	return nil
}

func (p *Pendulum) draw(s *Scene, dst *image.RGBA, layer LayerSpec) {
	for i, m := range p.spec.Members {
		if m.Name == layer.Actor {
			place(dst, frameAt(s.frames(m.Art), p.Members[i].Frame), layer)
		}
	}
}

// Stepper moves one frame per admitted step toward one end while its hotspot
// is hovered and toward the other end otherwise: toward its first frame on
// hover, or with TowardLastOnHover toward its last. It starts moving toward
// its rest end. A change of target stops its slot and requests the target's
// sound. While its hold condition is false it shows its hold frame and keeps
// its target latch.
type Stepper struct {
	still
	spec        *ActorSpec
	Frame       int
	TowardFirst bool
}

func (st *Stepper) reset(s *Scene) { st.Frame, st.TowardFirst = 0, st.spec.Rest == "first" }

// towardFirst reports whether the pointer's hotspot sends the stepper toward
// its first frame.
func (st *Stepper) towardFirst(s *Scene) bool {
	if name := st.spec.TowardLastOnHover; name != "" {
		return s.hover == nil || s.hover.Name != name
	}
	return s.hover != nil && s.hover.Name == st.spec.TowardFirstOnHover
}

func (st *Stepper) prepare(s *Scene) { st.Frame = restFrame(st.spec.Rest, len(s.frames(st.spec.Art))) }

func (st *Stepper) phase(s *Scene, phase, name string, now time.Time) {
	count := len(s.frames(st.spec.Art))
	if phase != "advance" || count == 0 {
		return
	}
	if st.spec.HoldUnless != "" && !s.host.Condition(st.spec.HoldUnless) {
		st.Frame = restFrame(st.spec.Hold, count)
		return
	}
	first := st.towardFirst(s)
	if first != st.TowardFirst {
		s.stop(st.spec.Slot)
		key := st.spec.LastSound
		if first {
			key = st.spec.FirstSound
		}
		s.sound(st.spec.Slot, key)
		st.TowardFirst = first
	}
	if first && st.Frame > 0 {
		st.Frame--
	}
	if !first && st.Frame < count-1 {
		st.Frame++
	}
}

// Shown is the frame the stepper draws: its rest frame until the scene is
// made ready.
func (st *Stepper) Shown(s *Scene) int {
	if !s.ready {
		return restFrame(st.spec.Rest, len(s.frames(st.spec.Art)))
	}
	return st.Frame
}

func (st *Stepper) draw(s *Scene, dst *image.RGBA, layer LayerSpec) {
	place(dst, frameAt(s.frames(st.spec.Art), st.Shown(s)), layer)
}

// Driven moves one frame per admitted step in the direction a hover reaction
// set, until it passes an end: there it clamps, stops and stops its slot. A
// change of direction stops its slot and requests the direction's sound.
type Driven struct {
	still
	spec    *ActorSpec
	Frame   int
	Dir     int
	Forward bool
}

func (d *Driven) reset(s *Scene) { d.Frame, d.Dir, d.Forward = 0, 0, false }

func (d *Driven) prepare(s *Scene) { d.Frame = restFrame(d.spec.Rest, len(s.frames(d.spec.Art))) }

func (d *Driven) drive(s *Scene, dir int) { d.Dir = dir }
func (d *Driven) activeNow() bool         { return d.Dir != 0 }

func (d *Driven) phase(s *Scene, phase, name string, now time.Time) {
	count := len(s.frames(d.spec.Art))
	if phase != "advance" || d.Dir == 0 || count == 0 {
		return
	}
	d.Frame += d.Dir
	forward := d.Dir > 0
	if forward != d.Forward {
		s.stop(d.spec.Slot)
		key := d.spec.FirstSound
		if forward {
			key = d.spec.LastSound
		}
		s.sound(d.spec.Slot, key)
		d.Forward = forward
	}
	if d.Frame < 0 || d.Frame >= count {
		if d.Frame < 0 {
			d.Frame = 0
		} else {
			d.Frame = count - 1
		}
		d.Dir = 0
		s.stop(d.spec.Slot)
	}
}

// Shown is the frame the driven actor draws: its rest frame until the scene
// is made ready.
func (d *Driven) Shown(s *Scene) int {
	if !s.ready {
		return restFrame(d.spec.Rest, len(s.frames(d.spec.Art)))
	}
	return d.Frame
}

func (d *Driven) draw(s *Scene, dst *image.RGBA, layer LayerSpec) {
	place(dst, frameAt(s.frames(d.spec.Art), d.Shown(s)), layer)
}

// Flock is a scheduled group-and-prefix episode: after its wait it picks one
// group and a prefix of that group's members, requests the cue for that
// count, and advances every member one frame per admitted step. When every
// shown member has passed its last frame the flock stays shown for that one
// paint and its next wait starts. Its wait latch outlives the scene.
type Flock struct {
	still
	spec       *ActorSpec
	Active     bool
	Terminal   bool
	Group      int
	Count      int
	Progress   []int
	Clock      time.Time
	TerminalAt time.Time
}

func (f *Flock) reset(s *Scene) {
	f.Active, f.Terminal, f.Group, f.Count = false, false, 0, 0
	for i := range f.Progress {
		f.Progress[i] = 0
	}
	f.Clock, f.TerminalAt = time.Time{}, time.Time{}
}

func (f *Flock) enter(s *Scene, now time.Time) {
	f.reset(s)
	f.Clock = now
}

func (f *Flock) leave(s *Scene)  { f.Active, f.Terminal = false, false }
func (f *Flock) activeNow() bool { return f.Active }

func (f *Flock) family(i int) string { return f.spec.Art + "/" + strconv.Itoa(i) }

func (f *Flock) loaded(s *Scene) bool {
	for i := 0; i < f.spec.Groups*f.spec.GroupSize; i++ {
		if len(s.frames(f.family(i))) == f.spec.Frames {
			return true
		}
	}
	return false
}

func (f *Flock) phase(s *Scene, phase, name string, now time.Time) {
	switch phase {
	case "settle":
		if f.Terminal && !now.Equal(f.TerminalAt) {
			f.Terminal, f.Active = false, false
		}
	case "arm":
		if !f.loaded(s) || f.Active {
			return
		}
		w := s.WaitLatch(f.spec.Name)
		if !w.Ready {
			w.Wait, w.Ready = s.wait(*f.spec.Wait), true
		}
		if !elapsed(now.Sub(f.Clock), w.Wait, f.spec.Wait.Compare) {
			return
		}
		f.Group = s.amount(*f.spec.Group)
		f.Count = s.amount(*f.spec.Count)
		for i := range f.Progress {
			f.Progress[i] = 0
		}
		f.Clock, f.Active = now, true
		w.Wait = s.wait(*f.spec.Wait)
		for _, c := range f.spec.CountCues {
			if c.Count == 0 || c.Count == f.Count {
				s.sound(f.spec.Slot, c.Key)
				break
			}
		}
	case "advance":
		if !f.Active {
			return
		}
		for i := range f.Progress {
			f.Progress[i]++
		}
		terminal := f.Count > 0
		for i := 0; i < f.Count && i < len(f.Progress); i++ {
			terminal = terminal && f.Progress[i] >= f.spec.Frames
		}
		if terminal {
			f.Terminal, f.TerminalAt, f.Clock = true, now, now
		}
	}
}

// Shown answers, for each member slot, the family index and frame it shows
// and whether it is drawn.
func (f *Flock) Shown(s *Scene) []FlockFrame {
	if !f.Active {
		return nil
	}
	var out []FlockFrame
	for i := 0; i < f.Count && i < len(f.Progress); i++ {
		family := f.Group*f.spec.GroupSize + i
		frame := f.Progress[i]
		frames := s.frames(f.family(family))
		visible := frame >= 0 && frame < f.spec.Frames && family >= 0 &&
			family < f.spec.Groups*f.spec.GroupSize && frame < len(frames)
		out = append(out, FlockFrame{Family: family, Frame: frame, Visible: visible})
	}
	return out
}

// FlockFrame is one shown flock member.
type FlockFrame struct {
	Family, Frame int
	Visible       bool
}

func (f *Flock) draw(s *Scene, dst *image.RGBA, layer LayerSpec) {
	for _, sh := range f.Shown(s) {
		if sh.Visible {
			place(dst, frameAt(s.frames(f.family(sh.Family)), sh.Frame), layer)
		}
	}
}

// Families is a group of scheduled members drawn at positions picked on
// entry. An "episode" member starts on a picked sheet when its wait has
// elapsed, advances one frame per admitted step and ends after its sheet's
// last frame. A "loop" member cycles its sheet for as long as the scene
// lives. The group's draws come from its own source in the order the
// description lists them.
type Families struct {
	still
	spec    *ActorSpec
	Entered bool
	Members []FamilyMember
}

// FamilyMember is one member's position, sheet, current frame and wait.
type FamilyMember struct {
	Position, Sheet int
	Current         int
	Active          bool
	Clock           time.Time
	Wait            time.Duration
	cueFrame        int
}

func (g *Families) members() []string {
	var out []string
	for _, m := range g.spec.Members {
		out = append(out, m.Name)
	}
	return out
}

func (g *Families) index(name string) int {
	for i, m := range g.spec.Members {
		if m.Name == name {
			return i
		}
	}
	return -1
}

// Member answers the named member.
func (g *Families) Member(name string) *FamilyMember {
	if i := g.index(name); i >= 0 {
		return &g.Members[i]
	}
	return nil
}

func (g *Families) reset(s *Scene) {
	g.Entered = false
	for i := range g.Members {
		g.Members[i] = FamilyMember{cueFrame: -1}
	}
}

func (g *Families) enter(s *Scene, now time.Time) {
	g.reset(s)
	g.Entered = true
	for _, e := range g.spec.Entry {
		switch {
		case e.Position != "":
			m := g.Member(e.Position)
			other := g.Member(e.Unequal)
			for {
				m.Position = s.amount(*e.Pick)
				if other == nil || m.Position != other.Position {
					break
				}
			}
		case e.Wait != "":
			m := g.Member(e.Wait)
			m.Current, m.Clock = -1, now
			m.Wait = s.wait(*e.After)
		}
	}
	for i, m := range g.spec.Members {
		if m.Mode == "loop" {
			g.Members[i].Current, g.Members[i].Active = 0, true
		}
	}
}

func (g *Families) activeNow() bool { return g.Entered }

func (g *Families) runsSheet(name string, sheet int) bool {
	m := g.Member(name)
	return g.Entered && m != nil && m.Active && m.Sheet == sheet
}

// hoverSheet answers member i's hover sheet while its hotspot is hovered.
func (g *Families) hoverSheet(s *Scene, i int) (int, bool) {
	h := g.spec.Members[i].HoverSheet
	if h == nil || s.hover == nil || s.hover.Name != h.Hotspot {
		return 0, false
	}
	return h.Sheet, true
}

// arm starts the named member on its hover sheet at once, unless it already
// runs that sheet: its clock restamps, its frame rewinds and it advances one
// frame, to its first.
func (g *Families) arm(s *Scene, name string) {
	i := g.index(name)
	if i < 0 || !g.Entered || g.spec.Members[i].HoverSheet == nil {
		return
	}
	m, sheet := &g.Members[i], g.spec.Members[i].HoverSheet.Sheet
	if m.Active && m.Sheet == sheet {
		return
	}
	m.Clock, m.Sheet, m.Current, m.Active = s.host.Now(), sheet, -1, true
	g.step(s, i, m.Clock)
}

func (g *Families) sheetName(s *Scene, i int) string { return g.sheetOf(s, i, g.Members[i].Sheet) }

// sheetOf names sheet n of member i's art, by the art's indices: position
// then sheet, or sheet alone when one index carries the sheets.
func (g *Families) sheetOf(s *Scene, i, n int) string {
	spec, m := g.spec.Members[i], g.Members[i]
	art := g.art(s, i)
	switch {
	case art == nil || len(art.Index) == 0:
		return spec.Art
	case spec.Sheets > 0 && len(art.Index) == 1:
		return spec.Art + "/" + strconv.Itoa(n)
	case spec.Sheets > 0:
		return spec.Art + "/" + strconv.Itoa(m.Position) + "/" + strconv.Itoa(n)
	}
	return spec.Art + "/" + strconv.Itoa(m.Position)
}

func (g *Families) art(s *Scene, i int) *ArtSpec {
	for k := range s.spec.Art {
		if s.spec.Art[k].Name == g.spec.Members[i].Art {
			return &s.spec.Art[k]
		}
	}
	return nil
}

// sheetLen is the loaded length of a member's sheet, or its declared length
// when the sheet did not load.
func (g *Families) sheetLen(s *Scene, i int) int {
	if n := len(s.frames(g.sheetName(s, i))); n > 0 {
		return n
	}
	if a := g.art(s, i); a != nil {
		return a.CountAt(g.Members[i].Sheet)
	}
	return 0
}

func (g *Families) phase(s *Scene, phase, name string, now time.Time) {
	if !g.Entered {
		return
	}
	switch phase {
	case "advance":
		for _, n := range g.spec.StepOrder {
			i := g.index(n)
			if i < 0 || !g.Members[i].Active {
				continue
			}
			m := &g.Members[i]
			if g.spec.Members[i].Mode == "loop" {
				if frames := s.frames(g.sheetName(s, i)); len(frames) == 0 {
					m.Current = -1
				} else {
					m.Current = (m.Current + 1) % len(frames)
				}
				continue
			}
			g.step(s, i, now)
		}
	case "schedule":
		for _, n := range g.spec.PaintOrder {
			i := g.index(n)
			if i < 0 {
				continue
			}
			spec, m := g.spec.Members[i], &g.Members[i]
			if !elapsed(now.Sub(m.Clock), m.Wait, spec.Later.Compare) {
				continue
			}
			busy := m.Active && spec.StartWhen == "idle"
			m.Clock = now
			m.Wait = s.wait(*spec.Later)
			if busy {
				continue
			}
			m.Current, m.Active = 0, true
			if spec.StartSound != "" {
				s.sound(spec.StartSound, "")
			}
			m.Sheet = 0
			if sheet, ok := g.hoverSheet(s, i); ok {
				m.Sheet = sheet
			} else if spec.SheetPick != nil {
				m.Sheet = s.amount(*spec.SheetPick)
			}
		}
		for i, spec := range g.spec.Members {
			if len(spec.FrameCues) == 0 || len(s.frames(g.sheetName(s, i))) == 0 {
				continue
			}
			m := &g.Members[i]
			matched := false
			for _, c := range spec.FrameCues {
				if (c.Sheet < 0 || c.Sheet == m.Sheet) && c.Frame == m.Current {
					matched = true
					if c.Pick != nil {
						if !m.Active || m.cueFrame == m.Current {
							break
						}
						m.cueFrame = m.Current
					}
					s.sound(s.cueSlot(c), c.Key)
					break
				}
			}
			if !matched {
				m.cueFrame = -1
			}
		}
	}
}

func (s *Scene) cueSlot(c FrameCue) string {
	if c.Pick != nil {
		if i := s.amount(*c.Pick); i >= 0 && i < len(c.Slots) {
			return c.Slots[i]
		}
		return ""
	}
	return c.Slot
}

// step advances episode member i one frame; past its sheet's last frame the
// episode ends.
func (g *Families) step(s *Scene, i int, now time.Time) {
	m := &g.Members[i]
	m.Current++
	if g.spec.Members[i].Stamp == "" {
		m.Clock = now
	}
	if m.Current >= g.sheetLen(s, i) {
		m.Current, m.Active = -1, false
	}
}

func (g *Families) draw(s *Scene, dst *image.RGBA, layer LayerSpec) {
	i := g.index(layer.Actor)
	if i < 0 || !s.present {
		return
	}
	if spec, m := g.spec.Members[i], g.Members[i]; spec.Sheets > 0 && (m.Sheet < 0 || m.Sheet >= spec.Sheets) {
		return
	}
	sheet, frame, at, ok := g.Shown(s, layer.Actor)
	if !ok {
		return
	}
	layer.At = Point{at.X, at.Y}
	place(dst, frameAt(s.frames(sheet), frame), layer)
}

// Shown answers the named member's drawn sheet name, frame and position, as
// draw places it; ok is false for an unknown or undrawn member.
func (g *Families) Shown(s *Scene, name string) (sheet string, frame int, at image.Point, ok bool) {
	i := g.index(name)
	if i < 0 || !g.Entered {
		return "", 0, image.Point{}, false
	}
	spec, m := g.spec.Members[i], g.Members[i]
	if len(spec.SheetPositions) > 0 {
		sheet := m.Sheet
		if !m.Active && spec.IdleSheet != nil {
			sheet = *spec.IdleSheet
			if h, ok := g.hoverSheet(s, i); ok {
				sheet = h
			}
		}
		if sheet < 0 || sheet >= len(spec.SheetPositions) {
			return "", 0, image.Point{}, false
		}
		at = spec.SheetPositions[sheet].Pt()
		if !m.Active {
			return g.sheetOf(s, i, sheet), 0, at, true
		}
		return g.sheetName(s, i), max(m.Current, 0), at, true
	}
	if m.Position < 0 || m.Position >= len(spec.Positions) {
		return "", 0, image.Point{}, false
	}
	at = spec.Positions[m.Position].Pt()
	if !m.Active && spec.IdleSheet != nil {
		return g.sheetOf(s, i, *spec.IdleSheet), 0, at, true
	}
	if m.Active {
		for _, f := range spec.FramePositions {
			if m.Current >= f.From && m.Current <= f.To {
				at = f.At.Pt()
			}
		}
	}
	return g.sheetName(s, i), max(m.Current, 0), at, true
}

// Route is a scheduled sprite route: after its first wait, and then after each
// later wait, it picks a route and runs; each admitted step moves its cursor
// one frame, and past Frames the route ends with the cursor back at zero. A
// start keeps the cursor it finds, so a start while running changes the route
// without rewinding, and the cursor -1 of entry first reaches frame zero. It
// draws frame Frames*route+cursor while both are nonnegative. With RouteFrames
// a route is its own list, started from its first frame once the last ended.
type Route struct {
	still
	spec   *ActorSpec
	Route  int
	Cursor int
	Active bool
	Clock  time.Time
	Wait   time.Duration
}

func (r *Route) reset(s *Scene) {
	r.Route, r.Cursor, r.Active, r.Clock, r.Wait = -1, -1, false, time.Time{}, 0
}

func (r *Route) enter(s *Scene, now time.Time) {
	r.reset(s)
	if r.spec.RouteFrames == nil {
		r.Clock, r.Wait = now, s.wait(*r.spec.First)
	}
}

// length is the number of frames of the running route.
func (r *Route) length() int {
	if r.spec.RouteFrames != nil {
		return len(r.spec.RouteFrames[r.Route])
	}
	return r.spec.Frames
}

func (r *Route) activeNow() bool { return r.Active }

func (r *Route) phase(s *Scene, phase, name string, now time.Time) {
	switch phase {
	case "schedule":
		if lists := r.spec.RouteFrames; lists != nil {
			if r.Active {
				return
			}
			r.Route, r.Active, r.Cursor = max(0, min(s.amount(*r.spec.Route), len(lists)-1)), true, 0
		} else {
			if r.Clock.IsZero() || !elapsed(now.Sub(r.Clock), r.Wait, r.spec.Wait.Compare) {
				return
			}
			r.Route, r.Active, r.Clock = s.amount(*r.spec.Route), true, now
			r.Wait = s.wait(*r.spec.Wait)
		}
		if r.Route >= 0 && r.Route < len(r.spec.RouteSounds) {
			s.sound(r.spec.RouteSounds[r.Route], "")
		}
	case "advance":
		if !r.Active {
			return
		}
		r.Cursor++
		if r.Cursor >= r.length() {
			r.Cursor, r.Route, r.Active = 0, -1, false
		}
	}
}

// Shown answers the frame the route draws, and false while it draws none.
func (r *Route) Shown() (int, bool) {
	if lists := r.spec.RouteFrames; lists != nil {
		if r.Route < 0 {
			return 0, true
		}
		return lists[r.Route][r.Cursor], true
	}
	if r.Route < 0 || r.Cursor < 0 {
		return 0, false
	}
	return r.spec.Frames*r.Route + r.Cursor, true
}

func (r *Route) draw(s *Scene, dst *image.RGBA, layer LayerSpec) {
	if frame, ok := r.Shown(); ok {
		place(dst, frameAt(s.frames(r.spec.Art), frame), layer)
	}
}
