package town

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"againrom/pkg/screenart"
)

// Validate checks that every name a description uses resolves: art, actors,
// slots, hotspots, rooms, clocks, draw sources, programs, formats, phases,
// actions and modes. The square's scene and every room's scene pass the one
// scene check. The first failure is the error, naming the town and the
// offending value.
func (d *Description) Validate() error {
	fail := func(format string, args ...any) error {
		return fmt.Errorf("town %s: %s", d.Town, fmt.Sprintf(format, args...))
	}
	if d.Town == "" {
		return fmt.Errorf("town description: no town name")
	}
	if h := d.Host; h != nil {
		for _, rule := range []struct {
			name, value string
			values      []string
		}{
			{"rows", string(h.Rows), modeTexts(RowsChapterHints, RowsHotspots)},
			{"shop", string(h.Shop), modeTexts(ShopChapter, ShopBank)},
			{"inn", string(h.Inn), modeTexts(InnChapter, InnBank)},
			{"track-source", string(h.TrackSource), modeTexts(TrackDescription, TrackCampaign)},
			{"header", string(h.Header), modeTexts(HeaderChapter, HeaderLocation)},
			{"footer", string(h.Footer), modeTexts(FooterParty, FooterServices)},
			{"talk", string(h.Talk), modeTexts(TalkBuilding, TalkSection)},
			{"pages", string(h.Pages), modeTexts(PagesRetained, PagesEntry)},
			{"art", string(h.Art), modeTexts(ArtPages, ArtManifest)},
			{"audio-room", string(h.AudioRoom), modeTexts(AudioRoomBuilding, AudioRoomRequested)},
			{"leave", string(h.Leave), modeTexts(LeaveRoomMap, LeaveDestinations)},
		} {
			if !slices.Contains(rule.values, rule.value) {
				return fail("host %s %q%s", rule.name, rule.value, accepted(rule.values...))
			}
		}
	}
	if d.View.Size[0] <= 0 || d.View.Size[1] <= 0 {
		return fail("view size %v", d.View.Size)
	}
	if d.Clock.Compare != "greater" && d.Clock.Compare != "at-least" {
		return fail("clock compare %q%s", d.Clock.Compare, accepted(compares...))
	}
	if d.Clock.PeriodMS <= 0 {
		return fail("clock period %d ms", d.Clock.PeriodMS)
	}
	rooms := map[string]bool{}
	for _, r := range d.Rooms {
		rooms[r.Name] = true
	}
	if err := d.validateScene(d.SquareScene(), rooms, fail); err != nil {
		return err
	}
	for _, r := range d.Rooms {
		for _, s := range append(append([]Step{}, r.Enter...), r.Exit...) {
			if err := validateStep(s, "room "+r.Name, fail); err != nil {
				return err
			}
		}
		if err := d.validateRoom(r, rooms); err != nil {
			return err
		}
	}
	if b := d.RoomButtons; b != nil && b.Font != "name" && b.Font != "text" {
		return fail("room-buttons font %q%s", b.Font, accepted("name", "text"))
	}
	if b := d.RoomButtons; b != nil {
		for _, i := range b.OneLine {
			if i < 0 || i > 3 {
				return fail("room-buttons one-line index %d outside the shop's four buttons", i)
			}
		}
	}
	for _, s := range d.Square.Enter {
		if err := validateStep(s, "square", fail); err != nil {
			return err
		}
	}
	return validatePane(d.Square.Pane, func(format string, args ...any) error {
		return fail("square: %s", fmt.Sprintf(format, args...))
	})
}

// validatePane checks a character pane: a rectangle that is not empty and
// the install's font or none.
func validatePane(p *PaneSpec, fail func(string, ...any) error) error {
	if p != nil && p.Rect.Rectangle().Empty() {
		return fail("the pane rectangle %v is empty", p.Rect)
	}
	if p != nil && p.Font != "" && p.Font != PaneFontInstall {
		return fail("the pane font %q is neither empty nor %q", p.Font, PaneFontInstall)
	}
	return nil
}

func validateStep(s Step, where string, fail func(string, ...any) error) error {
	if (s.Composer == "") == (s.Hook == "") {
		return fail("%s has a step with neither or both of composer and hook", where)
	}
	if s.Composer != "" && s.Composer != "reset" {
		return fail("%s has unknown composer step %q%s", where, s.Composer, accepted("reset"))
	}
	return nil
}

// validateRoom checks a room's music, page art and scene.
func (d *Description) validateRoom(r RoomSpec, rooms map[string]bool) error {
	fail := func(format string, args ...any) error {
		return fmt.Errorf("town %s: room %s: %s", d.Town, r.Name, fmt.Sprintf(format, args...))
	}
	if m := r.MusicRule; m != nil {
		if !slices.Contains([]string{"town", "campaign", "shop", "tavern", "school"}, m.Scene) {
			return fail("unknown music-rule scene %q", m.Scene)
		}
		if m.By != "" && m.By != "member-class" {
			return fail("unknown music-rule value %q", m.By)
		}
	}
	if m := r.Music; m != nil {
		if (m.Track == "") == (len(m.Tracks) == 0) {
			return fail("music names neither or both of track and tracks")
		}
		if len(m.Tracks) > 0 && m.By == "" {
			return fail("music tracks without the value that chooses them")
		}
	}
	if err := screenart.Check(r.Art); err != nil {
		return fail("page %v", err)
	}
	if err := validateControls(r, fail); err != nil {
		return err
	}
	if r.Scene == nil {
		return nil
	}
	return d.validateScene(r.Scene, rooms, fail)
}

// validateControls checks a page's seats and buttons: a seat grid with
// seats, its art named in the page art and its selection sound a keyed slot
// of the page scene; buttons with names, rectangles and page art.
func validateControls(r RoomSpec, fail func(string, ...any) error) error {
	art := map[string]bool{}
	for _, a := range r.Art {
		art[a.Name] = true
	}
	needArt := func(where, name string) error {
		if name != "" && !art[name] {
			return fail("%s names unknown page art %q", where, name)
		}
		return nil
	}
	if s := r.Seats; s != nil {
		var captions []SeatCaption
		if s.Appearance != nil {
			captions = s.Appearance.Captions
		}
		for _, caption := range captions {
			if !slices.Contains([]string{"price", "detail", "hired"}, caption.Value) || caption.Place < 0 || caption.Place > 3 {
				return fail("invalid seat caption %q place %d", caption.Value, caption.Place)
			}
		}
		if s.Columns <= 0 || s.Rows <= 0 || s.First.Rectangle().Empty() {
			return fail("seats need columns, rows and a first seat")
		}
		if s.HireOrder != "" && s.HireOrder != "draw-advance" && s.HireOrder != "advance-draw" {
			return fail("seats hire order %q is neither draw-advance nor advance-draw", s.HireOrder)
		}
		if s.FrameMS < 0 || s.FrameMS > 0 && s.Compare != "greater" && s.Compare != "at-least" {
			return fail("seats need a frame period and its compare, one of %s", strings.Join(compares, ", "))
		}
		names := []string{s.Back, s.Actor, s.Patron}
		if s.Card != nil {
			if s.Card.Rect.Rectangle().Empty() {
				return fail("the seat card rectangle %v is empty", s.Card.Rect)
			}
			names = append(names, s.Card.Art, s.Card.Seam)
		}
		if s.Figure != nil && s.Figure.Rect.Rectangle().Empty() {
			return fail("the seat figure rectangle %v is empty", s.Figure.Rect)
		}
		for _, name := range names {
			if err := needArt("seats", name); err != nil {
				return err
			}
		}
		keyed := false
		if r.Scene != nil {
			for _, sl := range r.Scene.Sounds.Slots {
				keyed = keyed || sl.Name == s.Select && sl.Key != ""
			}
		}
		if s.Select != "" && !keyed {
			return fail("seats request slot %q, which is no keyed slot of the page scene", s.Select)
		}
		if s.Clock != "" {
			kept := false
			if r.Scene != nil {
				for _, c := range r.Scene.Clocks {
					kept = kept || c.Name == s.Clock && c.Process
				}
			}
			if !kept {
				return fail("seats step on clock %q, which is no process clock of the page scene", s.Clock)
			}
		}
	}
	if err := validatePane(r.Pane, fail); err != nil {
		return err
	}
	regions := map[string]bool{}
	for _, region := range r.Regions {
		if region.Name == "" || regions[region.Name] {
			return fail("missing or repeated region %q", region.Name)
		}
		regions[region.Name] = true
		for _, rect := range region.Rects {
			if rect.Rectangle().Empty() {
				return fail("empty rectangle in region %q", region.Name)
			}
		}
	}
	if r.Scene != nil {
		for _, layer := range r.Scene.Backdrop {
			if (layer.Art == "") == (layer.Scene == "") {
				return fail("backdrop needs exactly one page art or scene group")
			}
			if layer.Art != "" {
				if err := needArt("backdrop", layer.Art); err != nil {
					return err
				}
				if layer.Rect.Rectangle().Empty() {
					return fail("backdrop %q has an empty rectangle", layer.Art)
				}
			}
		}
	}
	names := map[string]bool{}
	for i, b := range r.Buttons {
		where := fmt.Sprintf("button %d", i)
		if b.Name == "" || names[b.Name] {
			return fail("%s has no name or a repeated one %q", where, b.Name)
		}
		names[b.Name] = true
		if b.Rect.Rectangle().Empty() {
			return fail("%s rectangle %v is empty", where, b.Rect)
		}
		if b.Caption != nil && *b.Caption < 0 {
			return fail("%s has negative caption slot %d", where, *b.Caption)
		}
		if b.Caption != nil && b.Word != "" {
			return fail("%s has both a caption slot and an engine word", where)
		}
		if b.Fire != nil && (*b.Fire < 0 || b.Caption == nil) {
			return fail("%s has fire caption slot %d without a caption slot or below zero", where, *b.Fire)
		}
		if b.Authored && b.Caption == nil {
			return fail("%s reads an authored word without a caption slot", where)
		}
		if b.Value != "" && b.Value != ValuePrice && b.Value != ValueGold {
			return fail("%s has value %q, want %q or %q", where, b.Value, ValuePrice, ValueGold)
		}
		for _, name := range []string{b.Off, b.On} {
			if err := needArt(where, name); err != nil {
				return err
			}
		}
	}
	return nil
}

func listed(list []string, name string) bool {
	for _, n := range list {
		if n == name {
			return true
		}
	}
	return false
}

type sceneNames struct {
	random    map[string]bool
	art       map[string]bool
	longest   map[string]int
	slots     map[string]bool
	keyed     map[string]bool
	spots     map[string]bool
	clocks    map[string]*SceneClock
	programs  map[string]string
	endpoints map[string]int
	armable   map[string]bool
	rooms     map[string]bool
	fail      func(string, ...any) error
}

func (n *sceneNames) needDraw(where, source string) error {
	if !n.random[source] {
		return n.fail("%s draws from unknown source %q", where, source)
	}
	return nil
}

func (n *sceneNames) needPick(where string, p *PickSpec) error {
	if p == nil {
		return n.fail("%s has no draw", where)
	}
	if err := n.needDraw(where, p.Draw); err != nil {
		return err
	}
	return nil
}

func (n *sceneNames) needArt(where, name string) error {
	if !n.art[name] {
		return n.fail("%s names unknown art %q", where, name)
	}
	return nil
}

func (n *sceneNames) needSlot(where, slot string) error {
	if !n.slots[slot] {
		return n.fail("%s names unknown slot %q", where, slot)
	}
	return nil
}

func (n *sceneNames) needKeyedSlot(where, slot string) error {
	if err := n.needSlot(where, slot); err != nil {
		return err
	}
	if !n.keyed[slot] {
		return n.fail("%s requests slot %q, which has no key", where, slot)
	}
	return nil
}

func (d *Description) validateScene(s *SceneSpec, rooms map[string]bool, fail func(string, ...any) error) error {
	n := &sceneNames{
		random: map[string]bool{}, art: map[string]bool{}, longest: map[string]int{}, slots: map[string]bool{}, keyed: map[string]bool{},
		spots: map[string]bool{}, clocks: map[string]*SceneClock{}, programs: map[string]string{}, endpoints: map[string]int{},
		armable: map[string]bool{}, rooms: rooms, fail: fail,
	}
	switch s.Lifecycle {
	case "", LifecycleShown:
	default:
		return fail("unknown lifecycle %q", s.Lifecycle)
	}
	if s.AdvanceWhen != "" && s.AdvanceWhen != "active" {
		return fail("unknown advance-when %q", s.AdvanceWhen)
	}
	for _, r := range s.Random {
		switch r.Source {
		case "host":
			if r.Form != "" && r.Form != "scaled" && r.Form != "modulo" {
				return fail("draw source %q has unknown form %q", r.Name, r.Form)
			}
		case "lcg":
			if r.Mask == 0 {
				return fail("generator %q has no mask", r.Name)
			}
		default:
			return fail("draw source %q has unknown kind %q", r.Name, r.Source)
		}
		n.random[r.Name] = true
	}
	for _, a := range s.Art {
		switch a.Format {
		case "picture", "series", "sprites", "frame":
		case "mask":
			if s.View.Size[0] <= 0 || s.View.Size[1] <= 0 {
				return fail("mask art %q in a scene without a view size", a.Name)
			}
		default:
			return fail("art %q has unknown format %q%s", a.Name, a.Format, accepted(screenart.Formats...))
		}
		if a.Name == "" || a.Key == "" {
			return fail("art entry without name or key")
		}
		if len(a.Index) > 2 {
			return fail("art %q has %d indices", a.Name, len(a.Index))
		}
		n.art[a.Name] = true
		for _, c := range append([]int{a.Count}, a.Counts...) {
			n.longest[a.Name] = max(n.longest[a.Name], c)
		}
	}
	for _, sl := range s.Sounds.Slots {
		n.slots[sl.Name] = true
		n.keyed[sl.Name] = sl.Key != ""
		if sl.Channel != "" && sl.Channel != "speech" {
			return fail("sound slot %q has channel %q", sl.Name, sl.Channel)
		}
		if sl.Priority < 0 {
			return fail("sound slot %q has priority %d", sl.Name, sl.Priority)
		}
	}
	for _, tr := range s.Sounds.Triggers {
		if tr.On == "" || !n.slots[tr.Slot] {
			return fail("sound trigger %q names no slot %q", tr.On, tr.Slot)
		}
		if tr.Key == "" && !n.keyed[tr.Slot] {
			return fail("sound trigger %q requests slot %q with no key", tr.On, tr.Slot)
		}
		for _, sl := range tr.Stop {
			if !n.slots[sl] {
				return fail("sound trigger %q stops no slot %q", tr.On, sl)
			}
		}
	}
	for _, h := range s.Hotspots {
		n.spots[h.Name] = true
		if h.Tip < 0 {
			return fail("hotspot %q has negative tip slot %d", h.Name, h.Tip)
		}
		if h.NoTip && h.Tip != 0 {
			return fail("hotspot %q has tip slot %d and no tip", h.Name, h.Tip)
		}
	}
	if s.Mask.Art != "" && !n.art[s.Mask.Art] {
		return fail("mask art %q", s.Mask.Art)
	}
	maskBytes := map[int]bool{}
	for _, m := range s.Mask.Bytes {
		if !n.spots[m.Hotspot] {
			return fail("mask byte %d names no hotspot %q", m.Byte, m.Hotspot)
		}
		if maskBytes[m.Byte] {
			return fail("mask byte %d is mapped twice", m.Byte)
		}
		maskBytes[m.Byte] = true
	}
	for i := range s.Clocks {
		c := &s.Clocks[i]
		if c.PeriodMS != nil && *c.PeriodMS <= 0 {
			return fail("clock %q period %d ms", c.Name, *c.PeriodMS)
		}
		if c.Compare != "greater" && c.Compare != "at-least" {
			return fail("clock %q compare %q%s", c.Name, c.Compare, accepted(compares...))
		}
		switch c.Rebase {
		case "", "every", "after-first":
		default:
			return fail("clock %q rebase %q%s", c.Name, c.Rebase, accepted("every", "after-first"))
		}
		switch {
		case c.Unstamped != "" && c.Unstamped != "stamp" && c.Unstamped != "admit":
			return fail("clock %q unstamped %q%s", c.Name, c.Unstamped, accepted("stamp", "admit"))
		case c.Unstamped != "" && !c.Process:
			return fail("clock %q is unstamped %q but no process clock", c.Name, c.Unstamped)
		case c.Redraw && c.Wait == nil:
			return fail("clock %q redraws no wait", c.Name)
		}
		if c.Wait != nil {
			if c.PeriodMS != nil {
				return fail("clock %q has both a period and a wait", c.Name)
			}
			if err := n.checkPick("clock "+c.Name, c.Wait); err != nil {
				return err
			}
		}
		n.clocks[c.Name] = c
	}
	for _, a := range s.Actors {
		if programOf(a.Program).name == "" {
			return fail("actor %q has unknown program %q%s", a.Name, a.Program, accepted(programNames()...))
		}
		for _, name := range a.sceneNames() {
			if _, used := n.programs[name]; name != "" && used {
				return fail("duplicate actor name %q", name)
			}
			n.programs[name] = a.Program
		}
		n.endpoints[a.Name] = len(a.Endpoints)
	}
	for _, a := range s.Actors {
		if err := n.validateActor(a); err != nil {
			return err
		}
	}
	for _, h := range s.Hotspots {
		if err := n.checkOps("hotspot "+h.Name, h.Click); err != nil {
			return err
		}
		if err := n.checkOps("hotspot "+h.Name, h.Hover); err != nil {
			return err
		}
	}
	if err := n.checkOps("pointer", s.Pointer.Every); err != nil {
		return err
	}
	if err := n.checkOps("pointer", s.Pointer.Off); err != nil {
		return err
	}
	if err := n.checkEntries("enter", s.Enter); err != nil {
		return err
	}
	for i, g := range s.Steps {
		where := fmt.Sprintf("step group %d", i)
		if g.Clock != "" {
			c := n.clocks[g.Clock]
			if c == nil || c.PeriodMS == nil && c.Wait == nil {
				return fail("%s is bound to clock %q, which has no period", where, g.Clock)
			}
		}
		if g.When != "" && g.When != "active" {
			return fail("%s has unknown when %q", where, g.When)
		}
		if g.Resting != "" && n.programs[g.Resting] != "priority" {
			return fail("%s waits for %q, which is no priority actor", where, g.Resting)
		}
		if p := g.Pick; p != nil {
			if err := n.checkPick(where, p); err != nil {
				return err
			}
			lo, hi := pickRange(*p)
			if p.N <= 0 || p.Times > 0 || p.Divide > 0 || lo < 0 || hi >= len(g.Run) {
				return fail("%s picks entries %d to %d of %d", where, lo, hi, len(g.Run))
			}
		}
		if err := n.checkEntries(where, g.Run); err != nil {
			return err
		}
	}
	for i, l := range s.Layers {
		where := fmt.Sprintf("layer %d", i)
		if (l.Art == "") == (l.Actor == "") {
			return fail("%s names neither or both of art and actor", where)
		}
		if l.Art != "" {
			if err := n.needArt(where, l.Art); err != nil {
				return err
			}
		}
		if _, ok := n.programs[l.Actor]; l.Actor != "" && !ok {
			return fail("%s names unknown actor %q", where, l.Actor)
		}
		if l.Mode != "copy" && l.Mode != "over" {
			return fail("%s has unknown mode %q%s", where, l.Mode, accepted("copy", "over"))
		}
		if l.When != nil {
			if err := n.checkWhen(where, *l.When); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkWhen checks a layer condition: its hotspot, actor or running member
// known, and a list of alternatives that names nothing else.
func (n *sceneNames) checkWhen(where string, w WhenSpec) error {
	if len(w.Any) > 0 {
		if w.If != "" || w.Hover != "" || w.Active != "" || w.Running != "" {
			return n.fail("%s mixes alternatives with a condition", where)
		}
		for _, a := range w.Any {
			if err := n.checkWhen(where, a); err != nil {
				return err
			}
		}
		return nil
	}
	if w.Hover != "" && !n.spots[w.Hover] {
		return n.fail("%s waits on unknown hotspot %q", where, w.Hover)
	}
	if _, ok := n.programs[w.Active]; w.Active != "" && !ok {
		return n.fail("%s waits on unknown actor %q", where, w.Active)
	}
	if (w.Running == "") != (w.Sheet == nil) {
		return n.fail("%s names a running member and its sheet only together", where)
	}
	if w.Running != "" && n.programs[w.Running] != "families" {
		return n.fail("%s waits on %q, which is no family member", where, w.Running)
	}
	return nil
}

func (n *sceneNames) checkEntries(where string, list []string) error {
	for _, entry := range list {
		phase, name, _ := strings.Cut(entry, " ")
		if phase == "sound" {
			if err := n.needKeyedSlot(where, name); err != nil {
				return err
			}
			continue
		}
		program, ok := n.programs[name]
		if !ok {
			return n.fail("%s step %q names unknown actor", where, entry)
		}
		if !listed(programOf(program).phases, phase) {
			return n.fail("%s step %q: a %s has no phase %q", where, entry, program, phase)
		}
	}
	return nil
}

func (n *sceneNames) checkOps(where string, ops []Op) error {
	for _, op := range ops {
		verbs := 0
		for _, set := range []bool{op.Arm != "", op.Latch != "", op.Drive != "", len(op.ClearLatch) > 0, op.If != "", op.Room != "", op.Hook != "", op.Menu != "", op.Dialogue != ""} {
			if set {
				verbs++
			}
		}
		if verbs > 1 {
			return n.fail("%s has an operation with multiple verbs", where)
		}
		switch {
		case op.Arm != "":
			program, ok := n.programs[op.Arm]
			if !ok {
				return n.fail("%s arms unknown actor %q", where, op.Arm)
			}
			if program == "families" && !n.armable[op.Arm] {
				return n.fail("%s arms %q, which has no hover sheet", where, op.Arm)
			}
			if op.Chance != nil {
				if err := n.needDraw(where, op.Chance.Draw); err != nil {
					return err
				}
			}
		case op.Latch != "":
			if op.Slot != "" {
				if err := n.needSlot(where, op.Slot); err != nil {
					return err
				}
			} else if op.Sound != "" {
				return n.fail("%s latches sound %q on no slot", where, op.Sound)
			}
			for _, s := range op.Stop {
				if err := n.needSlot(where, s); err != nil {
					return err
				}
			}
		case op.Drive != "":
			if n.programs[op.Drive] != "driven" {
				return n.fail("%s drives %q, which is no driven actor", where, op.Drive)
			}
		case len(op.ClearLatch) > 0, op.Hook != "", op.Menu != "":
		case op.Dialogue != "":
			want := 0
			if op.Value != "" {
				want = 1
			}
			if strings.Count(op.Dialogue, "%") != want || strings.Count(op.Dialogue, "%d") != want {
				return n.fail("%s opens dialogue %q with value %q", where, op.Dialogue, op.Value)
			}
		case op.Room != "":
			if !n.rooms[op.Room] {
				return n.fail("%s enters unknown room %q", where, op.Room)
			}
		case op.If != "":
			if err := n.checkOps(where, op.Then); err != nil {
				return err
			}
			if err := n.checkOps(where, op.Else); err != nil {
				return err
			}
		default:
			return n.fail("%s has an operation with no verb", where)
		}
	}
	return nil
}

// failure words one refusal of an actor.
type failure func(format string, args ...any) error

// validateActor checks what every actor states, then its program's own fields.
func (n *sceneNames) validateActor(a ActorSpec) error {
	where := "actor " + a.Name
	fail := func(format string, args ...any) error {
		return n.fail("%s: %s", where, fmt.Sprintf(format, args...))
	}
	if err := n.checkDraws(a, fail); err != nil {
		return err
	}
	p := programOf(a.Program)
	for _, on := range a.On {
		if !listed(p.actions(a), on.Do) {
			return fail("a %s has no action %q", a.Program, on.Do)
		}
	}
	return p.check(n, a, where, fail)
}

// needClock refuses an actor with no clock, or with period one of no period.
func (n *sceneNames) needClock(a ActorSpec, period bool, fail failure) error {
	c := n.clocks[a.Clock]
	if c == nil || period && c.PeriodMS == nil {
		return fail("needs a clock with a period; %q is none", a.Clock)
	}
	return nil
}

func (n *sceneNames) checkEpisode(a ActorSpec, where string, fail failure) error {
	if err := n.needArt(where, a.Art); err != nil {
		return err
	}
	if a.End != "" && a.End != "rewind" && a.End != "hold" {
		return fail("unknown end %q", a.End)
	}
	if a.End == "hold" && (a.Frames <= 0 || a.RewindEvery <= 0) {
		return fail("a held episode needs frames and rewind-every")
	}
	if a.Trigger != nil {
		if err := n.needDraw(where, a.Trigger.Draw); err != nil {
			return err
		}
	}
	if c := a.StartSound; c != nil {
		if err := n.needSlot(where, c.Slot); err != nil {
			return err
		}
		for _, s := range c.Stop {
			if err := n.needSlot(where, s); err != nil {
				return err
			}
		}
	}
	return nil
}

func (n *sceneNames) checkPendulum(a ActorSpec, where string, fail failure) error {
	if a.Chance == nil || len(a.Members) == 0 {
		return fail("a pendulum needs members and a chance")
	}
	for _, m := range a.Members {
		if err := n.needArt(where, m.Art); err != nil {
			return err
		}
	}
	return n.needDraw(where, a.Chance.Draw)
}

func (n *sceneNames) checkRested(a ActorSpec, where string, fail failure) error {
	if err := n.needArt(where, a.Art); err != nil {
		return err
	}
	if a.Rest != "first" && a.Rest != "last" {
		return fail("unknown rest frame %q", a.Rest)
	}
	if a.HoldUnless != "" && a.Hold != "first" && a.Hold != "last" {
		return fail("unknown hold frame %q", a.Hold)
	}
	if a.TowardFirstOnHover != "" && a.TowardLastOnHover != "" {
		return fail("moves toward both ends on hover")
	}
	return n.needSlot(where, a.Slot)
}

func (n *sceneNames) checkFlock(a ActorSpec, where string, fail failure) error {
	if err := n.needArt(where, a.Art); err != nil {
		return err
	}
	if a.Wait == nil || a.Group == nil || a.Count == nil || a.GroupSize <= 0 || a.Groups <= 0 || a.Frames <= 0 {
		return fail("a flock needs groups, group-size, frames, wait, group and count")
	}
	for _, s := range []string{a.Wait.Draw, a.Group.Draw, a.Count.Draw} {
		if err := n.needDraw(where, s); err != nil {
			return err
		}
	}
	return n.needSlot(where, a.Slot)
}

func (n *sceneNames) checkRoute(a ActorSpec, where string, fail failure) error {
	for _, slot := range a.RouteSounds {
		if err := n.needKeyedSlot(where, slot); err != nil {
			return err
		}
	}
	if a.RouteFrames != nil {
		if a.Route == nil || slices.ContainsFunc(a.RouteFrames, func(l []int) bool { return len(l) == 0 || slices.Min(l) < 0 }) {
			return fail("a route of lists needs a route and frames in each list")
		}
		if err := n.needDraw(where, a.Route.Draw); err != nil {
			return err
		}
		return n.needArt(where, a.Art)
	}
	if a.Frames <= 0 || a.First == nil || a.Wait == nil || a.Route == nil {
		return fail("a route needs frames, first, wait and route")
	}
	for _, s := range []string{a.First.Draw, a.Wait.Draw, a.Route.Draw} {
		if err := n.needDraw(where, s); err != nil {
			return err
		}
	}
	return n.needArt(where, a.Art)
}

func (n *sceneNames) checkLoop(a ActorSpec, where string, fail failure) error {
	if a.Frames <= 0 || a.Loop <= 0 || a.Loop > a.Frames {
		return fail("needs frames and a loop no longer than them")
	}
	for _, c := range a.FrameCues {
		if err := n.checkCueSlots(where, a.Name, c); err != nil {
			return err
		}
		if c.Frame < 0 || c.Frame >= a.Loop {
			return fail("cues frame %d beyond its loop of %d", c.Frame, a.Loop)
		}
	}
	return n.needArt(where, a.Art)
}

func (n *sceneNames) checkAlternating(a ActorSpec, where string, fail failure) error {
	if err := n.needClock(a, true, fail); err != nil {
		return err
	}
	pick := a.Delay
	if a.Choice != nil {
		if a.Delay != nil || a.Modulus != 0 {
			return fail("a choice takes no delay and no modulus")
		}
		pick = a.Choice
	}
	if err := n.needPick(where, pick); err != nil {
		return err
	}
	if len(a.States) == 0 {
		return fail("has no states")
	}
	if a.Modulus < 0 {
		return fail("negative modulus %d", a.Modulus)
	}
	for _, s := range a.States {
		if a.Choice != nil {
			if s.When != "" || len(s.Residues) > 0 || len(s.Picks) == 0 {
				return fail("state %q needs picks and neither parity nor residues under a choice", s.Name)
			}
		} else if len(s.Picks) > 0 {
			return fail("state %q has picks and its actor no choice", s.Name)
		} else if a.Modulus > 0 {
			if s.When != "" || len(s.Residues) == 0 {
				return fail("state %q needs residues and no parity under a modulus", s.Name)
			}
			for _, r := range s.Residues {
				if r < 0 || r >= a.Modulus {
					return fail("state %q residue %d outside modulus %d", s.Name, r, a.Modulus)
				}
			}
		} else if s.When != "odd" && s.When != "even" {
			return fail("state %q has unknown parity %q", s.Name, s.When)
		}
		if s.Motion != "forward" && s.Motion != "ping-pong" && s.Motion != "hold" && s.Motion != "table" {
			return fail("state %q has unknown motion %q", s.Name, s.Motion)
		}
		if s.Motion == "hold" && s.Steps <= 0 {
			return fail("state %q holds for no steps", s.Name)
		}
		if (s.Motion == "table") != (len(s.Table) > 0) {
			return fail("state %q has motion %q and %d table entries", s.Name, s.Motion, len(s.Table))
		}
		for _, f := range s.Table {
			if f < 0 || f >= s.Complete {
				return fail("state %q table frame %d outside its %d frames", s.Name, f, s.Complete)
			}
		}
		if err := n.checkState(where, s); err != nil {
			return err
		}
	}
	return nil
}

func (n *sceneNames) checkSelector(a ActorSpec, where string, fail failure) error {
	if len(a.Members) == 0 || a.Frames <= 0 {
		return fail("needs members and frames")
	}
	for _, m := range a.Members {
		if err := n.needArt(where, m.Art); err != nil {
			return err
		}
	}
	for _, i := range []int{a.LoopAt, a.LoopTo, a.StopAt, a.Release} {
		if i < 0 || i > a.Frames {
			return fail("index %d is outside its %d frames", i, a.Frames)
		}
	}
	if a.StopAt < 1 || a.LoopAt < 1 || a.LoopTo >= a.LoopAt {
		return fail("a member must loop back and stop: loop-at %d, loop-to %d, stop-at %d", a.LoopAt, a.LoopTo, a.StopAt)
	}
	return nil
}

func (n *sceneNames) checkPriority(a ActorSpec, where string, fail failure) error {
	if err := n.needClock(a, false, fail); err != nil {
		return err
	}
	if err := n.needArt(where, a.Art); err != nil {
		return err
	}
	if err := n.needPick(where, a.Delay); err != nil {
		return err
	}
	if len(a.States) == 0 {
		return fail("has no states")
	}
	if a.End != "" && a.End != "all" {
		return fail("unknown end %q", a.End)
	}
	if a.IdlePick != nil {
		if err := n.needPick(where, a.IdlePick); err != nil {
			return err
		}
		if lo, hi := pickRange(*a.IdlePick); lo < 0 || hi >= len(a.States) {
			return fail("idle pick from %d to %d is outside its %d states", lo, hi, len(a.States))
		}
	}
	if p := a.IdleSound; p != nil {
		if n.clocks[p.Clock] == nil {
			return fail("idle sound names no clock %q", p.Clock)
		}
		if err := n.needPick(where, p.Delay); err != nil {
			return err
		}
		if err := n.needKeyedSlot(where, p.Slot); err != nil {
			return err
		}
	}
	for _, s := range a.States {
		if s.Steps <= 0 {
			return fail("state %q has no steps", s.Name)
		}
		if err := n.checkState(where, s); err != nil {
			return err
		}
	}
	return nil
}

func (n *sceneNames) checkBounce(a ActorSpec, where string, fail failure) error {
	if a.Frames < 2 {
		return fail("needs at least two frames")
	}
	return n.needArt(where, a.Art)
}

func (n *sceneNames) checkTransit(a ActorSpec, where string, fail failure) error {
	if a.Frames <= 0 || len(a.Segments) == 0 || a.Toward == nil || a.Value == "" {
		return fail("needs frames, segments, a toward value and the value it starts on")
	}
	if l := a.Loops; len(l) != 2 || l[0][0] != 0 || l[0][0] > l[0][1] || l[0][1] >= l[1][0] || l[1][0] > l[1][1] || l[1][1] != a.Frames-1 {
		return fail("needs a first loop from cell 0 and a later last loop to cell %d: %v", a.Frames-1, l)
	}
	for _, name := range append(append([]string{}, a.Segments...), a.SelectedSegments...) {
		if err := n.needArt(where, name); err != nil {
			return err
		}
	}
	return nil
}

func (n *sceneNames) checkCycle(a ActorSpec, where string, fail failure) error {
	if a.Frames <= 0 || a.Wait == nil || a.Wait.BaseMS <= 0 {
		return fail("needs frames and a wait")
	}
	if a.DelayMS < 0 || a.DelayMS > 0 && a.Value == "" {
		return fail("idle delay needs a nonnegative delay and a hover value")
	}
	if a.HoldUnless != "" && a.DelayMS <= 0 {
		return fail("a hold condition needs an idle delay")
	}
	for _, order := range a.Order {
		if len(order) != a.Frames {
			return fail("order %v does not map its %d counts", order, a.Frames)
		}
	}
	return nil
}

func (n *sceneNames) checkTarget(a ActorSpec, where string, fail failure) error {
	if a.Wait == nil || a.Wait.BaseMS <= 0 || len(a.Endpoints) == 0 || a.Frames <= 0 {
		return fail("needs frames, endpoints and a wait")
	}
	for _, e := range a.Endpoints {
		if e < 0 || e >= a.Frames {
			return fail("endpoint %d is outside its %d frames", e, a.Frames)
		}
	}
	return n.needArt(where, a.Art)
}

func (n *sceneNames) checkSoundCycle(a ActorSpec, where string, fail failure) error {
	if n.programs[a.Column] != "target" {
		return fail("needs a target actor")
	}
	endpoints := n.endpoints[a.Column]
	if len(a.States) != endpoints || a.DelayMS < 0 {
		return fail("needs one state per endpoint and a nonnegative opening delay")
	}
	for _, pick := range []*PickSpec{a.Delay, a.HoldPick} {
		if err := n.needPick(where, pick); err != nil {
			return err
		}
		if lo, _ := pickRange(*pick); lo < 0 {
			return fail("negative wait")
		}
	}
	for _, slot := range []string{a.FirstSound, a.LastSound} {
		if err := n.needKeyedSlot(where, slot); err != nil {
			return err
		}
	}
	for _, state := range a.States {
		if len(state.StartSounds) == 0 {
			return fail("state needs start sounds")
		}
		for _, slot := range append(append([]string{}, state.StartSounds...), state.EndSounds...) {
			if err := n.needKeyedSlot(where, slot); err != nil {
				return err
			}
		}
	}
	return nil
}

func (n *sceneNames) checkTraining(a ActorSpec, where string, fail failure) error {
	if err := n.needClock(a, true, fail); err != nil {
		return err
	}
	if n.programs[a.Column] != "target" {
		return fail("walks %q, which is no target actor", a.Column)
	}
	if err := n.needKeyedSlot(where, a.Slot); err != nil {
		return err
	}
	if err := n.needPick(where, a.Delay); err != nil {
		return err
	}
	if err := n.needPick(where, a.HoldPick); err != nil {
		return err
	}
	if a.SettleMS < 0 {
		return fail("settles for a negative time")
	}
	if len(a.Variants) == 0 {
		return fail("has no variants")
	}
	for _, v := range a.Variants {
		if v.TransitionCount <= 0 || v.IdleCount <= 0 {
			return fail("variant %q needs transition and idle counts", v.Name)
		}
		if v.ColumnAt < 0 || v.ColumnAt >= v.TransitionCount {
			return fail("variant %q has column-at %d outside its %d transition frames", v.Name, v.ColumnAt, v.TransitionCount)
		}
		if f := v.ReverseFrom; f != nil && (*f < 0 || *f >= v.IdleCount) {
			return fail("variant %q reverses from %d of %d frames", v.Name, *f, v.IdleCount)
		}
		if err := n.needArt(where, v.Transition); err != nil {
			return err
		}
		if err := n.needArt(where, v.Idle); err != nil {
			return err
		}
	}
	return nil
}

func (n *sceneNames) checkFamilies(a ActorSpec, where string, fail failure) error {
	names := map[string]bool{}
	for _, m := range a.Members {
		if err := n.needArt(where, m.Art); err != nil {
			return err
		}
		if m.Mode != "episode" && m.Mode != "loop" {
			return fail("member %q has unknown mode %q%s", m.Name, m.Mode, accepted("episode", "loop"))
		}
		if m.Mode == "episode" && (m.Later == nil || m.Sheets > 0 && m.SheetPick == nil) {
			return fail("member %q needs later, and sheet-pick when it has sheets", m.Name)
		}
		if m.StartSound != "" {
			if err := n.needKeyedSlot(where, m.StartSound); err != nil {
				return err
			}
		}
		if m.Stamp != "" && m.Stamp != "start" {
			return fail("member %q has unknown stamp %q", m.Name, m.Stamp)
		}
		if i := m.IdleSheet; i != nil && (*i < 0 || *i >= max(m.Sheets, 1)) {
			return fail("member %q idles on sheet %d of %d", m.Name, *i, m.Sheets)
		}
		if m.StartWhen != "" && m.StartWhen != "idle" {
			return fail("member %q has unknown start-when %q", m.Name, m.StartWhen)
		}
		if h := m.HoverSheet; h != nil {
			if !n.spots[h.Hotspot] {
				return fail("member %q takes its hover sheet from unknown hotspot %q", m.Name, h.Hotspot)
			}
			if h.Sheet < 0 || h.Sheet >= m.Sheets {
				return fail("member %q hovers on sheet %d of %d", m.Name, h.Sheet, m.Sheets)
			}
			n.armable[m.Name] = true
		}
		if len(m.SheetPositions) > 0 && len(m.SheetPositions) != m.Sheets {
			return fail("member %q places %d sheets of %d", m.Name, len(m.SheetPositions), m.Sheets)
		}
		if len(m.Positions) == 0 && len(m.SheetPositions) == 0 {
			return fail("member %q has no position", m.Name)
		}
		for _, f := range m.FramePositions {
			if f.From < 0 || f.To < f.From {
				return fail("member %q moves over frames %d to %d", m.Name, f.From, f.To)
			}
		}
		longest := n.longest[m.Art]
		for _, c := range m.FrameCues {
			if err := n.checkCueSlots(where, m.Name, c); err != nil {
				return err
			}
			if c.Frame < 0 || longest > 0 && c.Frame >= longest || c.Sheet >= 0 && m.Sheets > 0 && c.Sheet >= m.Sheets {
				return fail("member %q cues frame %d of sheet %d beyond its art", m.Name, c.Frame, c.Sheet)
			}
		}
		names[m.Name] = true
	}
	for _, s := range a.Entry {
		for _, name := range []string{s.Position, s.Wait, s.Unequal} {
			if name != "" && !names[name] {
				return fail("entry names unknown member %q", name)
			}
		}
		if s.Position != "" && s.Pick == nil || s.Wait != "" && s.After == nil {
			return fail("entry step without its draw")
		}
	}
	for _, name := range append(append([]string{}, a.StepOrder...), a.PaintOrder...) {
		if !names[name] {
			return fail("order names unknown member %q", name)
		}
	}
	for _, name := range a.PaintOrder {
		for _, m := range a.Members {
			if m.Name == name && m.Mode != "episode" {
				return fail("paint-order names %s member %q; only an episode member is scheduled", m.Mode, name)
			}
		}
	}
	picks := map[string]*PickSpec{}
	for _, s := range a.Entry {
		if s.Unequal != "" {
			other := picks[s.Unequal]
			if s.Position == "" || other == nil {
				return fail("entry %q is drawn unequal to %q, which no earlier entry positions", s.Position, s.Unequal)
			}
			if s.Position == s.Unequal {
				return fail("entry %q must differ from itself", s.Position)
			}
			if onlyEqual(*s.Pick, *other) {
				return fail("entry %q can only draw the value %q holds", s.Position, s.Unequal)
			}
		}
		if s.Position != "" {
			picks[s.Position] = s.Pick
		}
	}
	return nil
}

func (n *sceneNames) checkCueSlots(where, name string, c FrameCue) error {
	if c.Pick == nil {
		if len(c.Slots) != 0 {
			return n.fail("%s: member %q cue slots need a pick", where, name)
		}
		return n.needSlot(where, c.Slot)
	}
	if err := n.checkPick(where, c.Pick); err != nil {
		return err
	}
	lo, hi := pickRange(*c.Pick)
	if c.Slot != "" || c.Key != "" || c.Pick.N <= 0 || c.Pick.Times > 0 || c.Pick.Divide > 0 || lo < 0 || hi >= len(c.Slots) {
		return n.fail("%s: member %q cue picks slots %d to %d of %d", where, name, lo, hi, len(c.Slots))
	}
	for _, slot := range c.Slots {
		if err := n.needKeyedSlot(where, slot); err != nil {
			return err
		}
	}
	return nil
}

func (n *sceneNames) checkState(where string, s StateSpec) error {
	if s.Delay != nil {
		if err := n.checkPick(where, s.Delay); err != nil {
			return err
		}
	}
	if err := n.needArt(where, s.Art); err != nil {
		return err
	}
	for _, list := range [][]string{s.StartSounds, s.EndSounds} {
		for _, slot := range list {
			if err := n.needKeyedSlot(where, slot); err != nil {
				return err
			}
		}
	}
	for _, c := range s.FrameSounds {
		if c.Pick != nil || len(c.Slots) != 0 {
			return n.fail("%s: state %q frame choices need a family member", where, s.Name)
		}
		if err := n.needKeyedSlot(where, c.Slot); err != nil {
			return err
		}
		if c.Frame < 0 || c.Frame >= s.Complete {
			return n.fail("%s: state %q cues frame %d beyond its %d frames", where, s.Name, c.Frame, s.Complete)
		}
	}
	return nil
}

// checkDraws refuses a wait or pick with an unknown compare or form, a
// negative number, or a draw from an unknown source.
func (n *sceneNames) checkDraws(a ActorSpec, fail failure) error {
	var waits []*WaitSpec
	var picks []*PickSpec
	waits = append(waits, a.Wait, a.First)
	picks = append(picks, a.Delay, a.Choice, a.HoldPick, a.Group, a.Count, a.Route, a.IdlePick)
	if a.IdleSound != nil {
		picks = append(picks, a.IdleSound.Delay)
	}
	for _, m := range a.Members {
		waits = append(waits, m.Later)
		picks = append(picks, m.SheetPick)
	}
	for _, e := range a.Entry {
		waits = append(waits, e.After)
		picks = append(picks, e.Pick)
	}
	for _, w := range waits {
		if w == nil {
			continue
		}
		if w.Compare != "greater" && w.Compare != "at-least" {
			return fail("wait compare %q%s", w.Compare, accepted(compares...))
		}
		if w.Form != "" && w.Form != "scaled" && w.Form != "masked" {
			return fail("wait form %q%s", w.Form, accepted("scaled", "masked"))
		}
		if w.BaseMS < 0 || w.SpanMS < 0 {
			return fail("negative wait %d+%d ms", w.BaseMS, w.SpanMS)
		}
		if w.SpanMS > 0 || w.Draw != "" {
			if err := n.needDraw("actor "+a.Name, w.Draw); err != nil {
				return err
			}
		}
	}
	for _, p := range picks {
		if p == nil {
			continue
		}
		if err := n.checkPick("actor "+a.Name, p); err != nil {
			return err
		}
	}
	return nil
}

// pickForm names what is wrong with a pick's form or numbers, "" for
// nothing.
func pickForm(p PickSpec) string {
	switch {
	case p.Form != "" && p.Form != "scaled" && p.Form != "masked" && p.Form != "modulo" && p.Form != "fraction":
		return fmt.Sprintf("pick form %q%s", p.Form, accepted("scaled", "masked", "modulo", "fraction"))
	case p.Form == "scaled" && p.Raw > 0 && (p.N <= 0 || p.Raw <= 1):
		return "scaled pick needs positive n and raw greater than one"
	case (p.Form == "modulo" || p.Form == "fraction") && (p.Raw <= 0 || p.N <= 0):
		return fmt.Sprintf("a %s pick needs raw and n", p.Form)
	case p.Base < 0 || p.N < 0 || p.Raw < 0 || p.Divide < 0 || p.Times < 0:
		return fmt.Sprintf("negative pick %+v", p)
	case (p.Form == "scaled" || p.Form == "fraction") && p.Raw > 1 && p.N > math.MaxInt/(p.Raw-1):
		return "pick scale overflows"
	}
	if _, hi := pickRange(p); hi < p.Base {
		return "pick range overflows"
	}
	return ""
}

// checkPick refuses a clock's or a group's pick that draws from an unknown
// source or has a bad form.
func (n *sceneNames) checkPick(where string, p *PickSpec) error {
	if err := n.needPick(where, p); err != nil {
		return err
	}
	if msg := pickForm(*p); msg != "" {
		return n.fail("%s: %s", where, msg)
	}
	return nil
}

// pickRange is the closed range of values a pick can answer.
func pickRange(p PickSpec) (lo, hi int) {
	r := max(0, p.N-1)
	times := max(p.Times, 1)
	if p.Raw > 0 {
		r = p.Raw - 1
		switch p.Form {
		case "scaled":
			r--
			times = 1
		case "modulo":
			r = min(r, p.N-1)
		default:
			times = 1
		}
	}
	if r > (math.MaxInt-p.Base)/times {
		return p.Base, -1
	}
	return p.Base, p.value(r)
}

// onlyEqual reports whether a redraw of p until it differs from a value o
// answered can never end: p has one value and o can answer it.
func onlyEqual(p, o PickSpec) bool {
	plo, phi := pickRange(p)
	olo, ohi := pickRange(o)
	return plo == phi && plo >= olo && plo <= ohi
}

// compares are the comparisons a clock or wait takes.
var compares = []string{"greater", "at-least"}

// accepted ends a refusal of a name with the values the field takes.
func accepted(values ...string) string {
	if len(values) == 0 {
		return "; this game answers none"
	}
	return "; accepted: " + strings.Join(values, ", ")
}

// sorted is a sorted copy of list.
func sorted(list []string) []string {
	out := slices.Clone(list)
	slices.Sort(out)
	return out
}

// checkVocabulary refuses a hook, condition, value, event or page kind name
// the game does not answer.
func (d *Description) checkVocabulary(vocab Vocabulary) error {
	lists := map[string][]string{"hook": vocab.Hooks, "condition": vocab.Conditions, "value": vocab.Values,
		"event": vocab.Events, "page": vocab.Pages}
	for _, u := range d.uses() {
		if !vocab.has(lists[u.kind], u.name) {
			return fmt.Errorf("town %s: %s names unknown %s %q%s", d.Town, u.where, u.kind, u.name, accepted(sorted(lists[u.kind])...))
		}
	}
	return nil
}

type nameUse struct {
	where, name, kind string
}

// uses lists every hook, condition, value, event and page kind name the
// description uses. An event a scene's own actor raises is the scene's, not the game's.
func (d *Description) uses() []nameUse {
	var out []nameUse
	use := func(kind, where, name string) {
		if name != "" {
			out = append(out, nameUse{where: where, name: name, kind: kind})
		}
	}
	var ops func(where string, list []Op)
	ops = func(where string, list []Op) {
		for _, op := range list {
			use("hook", where, op.Hook)
			use("condition", where, op.If)
			use("condition", where, op.Unless)
			use("value", where, op.Value)
			ops(where, op.Then)
			ops(where, op.Else)
		}
	}
	scene := func(prefix string, s *SceneSpec) {
		for _, h := range s.Hotspots {
			ops(prefix+"hotspot "+h.Name, h.Click)
			ops(prefix+"hotspot "+h.Name, h.Hover)
		}
		ops(prefix+"pointer", s.Pointer.Every)
		ops(prefix+"pointer", s.Pointer.Off)
		raised := map[string]bool{}
		for _, a := range s.Actors {
			raised[a.Raise] = true
		}
		var when func(w *WhenSpec)
		when = func(w *WhenSpec) {
			if w == nil {
				return
			}
			use("condition", prefix+"layer", w.If)
			for i := range w.Any {
				when(&w.Any[i])
			}
		}
		for i := range s.Layers {
			when(s.Layers[i].When)
		}
		for _, a := range s.Actors {
			where := prefix + "actor " + a.Name
			use("condition", where, a.HoldUnless)
			if a.IdleSound != nil {
				use("condition", where, a.IdleSound.Unless)
			}
			use("value", where, a.Value)
			use("value", where, a.Selected)
			for _, on := range a.On {
				if !raised[on.Event] {
					use("event", where, on.Event)
				}
			}
		}
	}
	scene("", d.SquareScene())
	for _, s := range d.Square.Enter {
		use("hook", "square", s.Hook)
	}
	for _, r := range d.Rooms {
		use("page", "room "+r.Name, r.Page)
		for _, b := range r.Buttons {
			use("condition", "room "+r.Name+" button "+b.Name, b.If)
		}
		for _, s := range append(append([]Step{}, r.Enter...), r.Exit...) {
			use("hook", "room "+r.Name, s.Hook)
		}
		if r.Music != nil {
			use("value", "room "+r.Name+" music", r.Music.By)
		}
		if r.Scene != nil {
			scene("room "+r.Name+" ", r.Scene)
		}
	}
	use("condition", "save", d.Save.AdmittedWhen)
	return out
}
