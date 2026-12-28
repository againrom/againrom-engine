package game

import (
	"bytes"
	"reflect"
	"slices"
	"testing"
	"unsafe"

	"againrom/internal/firstgame"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// A LOAD marks an equipment record that states neither class nor material. A
// hero wears such a piece: one World plays on without any mark, the other from
// its SAVE and LOAD. The piece is taken off, put on, stacked with an unmarked
// equal, dropped, picked up and sold; after every order the Worlds differ in
// the mark alone, and the shop pays the same. A guest who takes the loaded
// World from the wire keeps its hash through the same orders.
func TestReleaseLoadMarkChangesNothingInPlay(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	const code = 0x0106
	_, source := groundCorpusFile(t, "2026-08-15/game0010.sav", "89cfca4c14e2b0bafd1fe28911badf246e213d83398874699947008739e8c5d4")
	open := func(raw []byte) (*FrontEnd, *ui.App) {
		t.Helper()
		f := releaseFront(t)
		f.SetDeterministicFrames(true)
		a := f.App("load mark")
		a.SetCutscenes(nil)
		a.Layout(1024, 768)
		mission, town, err := f.RestoreOriginal(raw)
		if err != nil {
			t.Fatal(err)
		}
		if town {
			mission = f.MissionOpener(30)
		}
		if err := a.OpenMission(mission); err != nil {
			t.Fatal(err)
		}
		return f, a
	}
	f, fa := open(source)
	id := f.live.mission.ids[0]
	if worn, _ := f.live.world.EquippedItems(id); worn[0].Code != code {
		t.Fatalf("setup: the hero holds %#x", worn[0].Code)
	}
	f.live.mission.open = false
	raw := skillExport(t, f, true, "load mark")
	g, ga := open(raw)
	guest, _ := open(raw)
	adoptAllocator(f.live.world, g.live.world)
	unmark(f.live.world)
	marked := func(w *sim.World) (n int) {
		for _, p := range worldPieces(w) {
			if p.Code == code && p.LoadedWord.Codeless() {
				n++
			}
		}
		return n
	}
	if marked(f.live.world) != 0 || marked(g.live.world) == 0 {
		t.Fatalf("setup: %d pieces marked unsaved, %d after the LOAD", marked(f.live.world), marked(g.live.world))
	}

	host := runningMap{Party: mapload.CloneParty(g.live.mission.party), IDs: slices.Clone(g.live.mission.ids)}
	var err error
	if host.world, err = g.live.world.MarshalBinary(); err != nil {
		t.Fatal(err)
	}
	host.Words, host.Hash = g.live.world.SessionWords(), g.live.world.Hash()
	wire, err := host.pack()
	if err != nil {
		t.Fatal(err)
	}
	taken, err := unpackRunningMap(wire)
	if err != nil {
		t.Fatal(err)
	}
	if err := taken.restore(guest.live.world, guest.Table); err != nil {
		t.Fatal(err)
	}

	fronts := []*FrontEnd{f, g, guest}
	order := func(what string, ticks int, c func(*sim.World) []sim.Command) {
		t.Helper()
		for _, x := range fronts {
			x.live.mission.open = false
			x.live.pending = append(x.live.pending, c(x.live.world)...)
			for range ticks {
				x.live.tick()
			}
		}
		a, b := f.live.world, g.live.world
		if x, y := unmarkedForm(t, a), unmarkedForm(t, b); !bytes.Equal(x, y) {
			t.Fatalf("%s: the Worlds differ in more than the mark: %d and %d bytes, ticks %d and %d", what, len(x), len(y), a.Tick(), b.Tick())
		}
		if h := guest.live.world.Hash(); h != b.Hash() {
			t.Fatalf("%s: the guest's hash is %#x, the host's %#x", what, h, b.Hash())
		}
		if marked(a) != 0 {
			t.Fatalf("%s: %d pieces of the unsaved World bear the mark", what, marked(a))
		}
		t.Logf("%s: tick %d, %d pieces marked; hashes %#x unsaved, %#x loaded", what, a.Tick(), marked(b), a.Hash(), b.Hash())
	}
	at := func(w *sim.World) sim.ItemSlot {
		t.Helper()
		stacks, _ := w.CarriedStacks(id)
		i := slices.IndexFunc(stacks, func(s sim.ItemStack) bool { return s.Code == code })
		if i < 0 {
			t.Fatal("the piece is not in the pack")
		}
		return sim.ItemSlot(i)
	}
	// stacked wants one stack of n pieces of code c in both packs.
	stacked := func(c uint16, n uint32) {
		t.Helper()
		for i, x := range fronts {
			var got []uint32
			stacks, _ := x.live.world.CarriedStacks(id)
			for _, s := range stacks {
				if s.Code == c {
					got = append(got, uint32(s.Count))
				}
			}
			if !slices.Equal(got, []uint32{n}) {
				t.Fatalf("World %d holds %#x in stacks %v, want one of %d", i, c, got, n)
			}
		}
	}
	equal := func(c uint16) func(*sim.World) []sim.Command {
		piece := mapload.SourceConstructedItem(mapload.ItemInstanceFromCode(c, f.Table), f.Table)
		return func(w *sim.World) []sim.Command {
			if !w.CheatAddItem(id, sim.ItemStack{ItemInstance: piece, Count: 1}) {
				t.Fatal("the equal piece was refused")
			}
			return nil
		}
	}
	one := func(c sim.Command) []sim.Command { return []sim.Command{c} }
	order("no order", 20, func(*sim.World) []sim.Command { return nil })
	order("taken off", 10, func(*sim.World) []sim.Command { return one(sim.Unequip(id, 1)) })
	stacked(code, 1)
	order("an unmarked equal onto it", 10, equal(code))
	stacked(code, 2)
	order("put on", 10, func(w *sim.World) []sim.Command { return one(sim.Equip(id, at(w), 1)) })
	stacked(code, 1)
	order("taken off again", 10, func(*sim.World) []sim.Command { return one(sim.Unequip(id, 1)) })
	stacked(code, 2)
	worn, _ := g.live.world.EquippedItems(id)
	slot := slices.IndexFunc(worn[:], func(p sim.ItemInstance) bool { return p.LoadedWord.Codeless() })
	if slot < 0 {
		t.Fatal("setup: the hero wears no other marked piece")
	}
	order("an equal of the worn piece in the pack", 10, equal(worn[slot].Code))
	order("the worn piece onto the unmarked equal", 10, func(*sim.World) []sim.Command { return one(sim.Unequip(id, sim.EquipSlot(slot+1))) })
	stacked(worn[slot].Code, 2)
	var spot sim.CellPoint
	order("dropped", 10, func(w *sim.World) []sim.Command {
		e, _ := w.Entity(id)
		spot = sim.CellPoint{X: e.X, Y: e.Y}
		return one(sim.DropCarriedStack(id, at(w), spot))
	})
	if stacks, _ := g.live.world.CarriedStacks(id); slices.ContainsFunc(stacks, func(s sim.ItemStack) bool { return s.Code == code }) {
		t.Fatal("the stack was not dropped")
	}
	order("picked up", 40, func(*sim.World) []sim.Command { return one(sim.PickUp(id, spot)) })
	stacked(code, 2)
	if marked(g.live.world) == 0 {
		t.Fatal("the loaded piece lost its mark on the way to the shop")
	}

	type sale struct {
		before, after int
		sold          uint32
		left          []sim.ItemStack
	}
	var sales []sale
	for i, a := range []*ui.App{fa, ga} {
		x := fronts[i]
		cheatEnable(t, x, a)
		cheatChat(t, a, "#victory")
		if err := a.HeadlessActivate("notice"); err != nil || a.Screen() != ui.ScreenTown {
			t.Fatalf("the way to the town: %v on %s", err, a.Screen())
		}
		s := x.TownScreen().(*townScreen)
		for range 1000 {
			if !s.AtWorldMap() {
				break
			}
			s.WorldMapTick()
		}
		s.room, s.shopMember = roomShop, 0
		v := sale{before: x.Town.Gold()}
		k := slices.IndexFunc(s.shopPackStacks(), func(s sim.ItemStack) bool { return s.Code == code })
		if k < 0 {
			t.Fatal("the shop shows no such piece")
		}
		v.sold = uint32(s.shopPackStacks()[k].Count)
		if staged := s.shopFromPack(k, true); len(x.Shop.Table()) == 0 {
			t.Fatalf("nothing was staged: %q", staged.Msg)
		}
		if action := s.shopSell(); len(x.Shop.Table()) != 0 {
			t.Fatalf("the sale was refused: %q", action.Msg)
		}
		v.after = x.Town.Gold()
		for _, st := range s.shopPackStacks() {
			st.LoadedWord = st.LoadedWord.Coded()
			v.left = append(v.left, st)
		}
		sales = append(sales, v)
	}
	if !reflect.DeepEqual(sales[0], sales[1]) || sales[0].after <= sales[0].before {
		t.Fatalf("the sales differ: %+v unsaved, %+v after the LOAD", sales[0], sales[1])
	}
	t.Logf("%d sold for %d, purse %d, both", sales[0].sold, sales[0].after-sales[0].before, sales[0].after)
}

// unmarkedForm is w's byte form with every mark off. w is not changed.
func unmarkedForm(t *testing.T, w *sim.World) []byte {
	t.Helper()
	form, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var c sim.World
	if err := c.RestoreSession(form, w.SessionWords()); err != nil {
		t.Fatal(err)
	}
	unmark(&c)
	if form, err = c.MarshalBinary(); err != nil {
		t.Fatal(err)
	}
	return form
}

// unmark takes the LOAD's mark off every piece w holds, in hands, packs,
// sacks, bodies and saved objects.
func unmark(w *sim.World) {
	seen := map[unsafe.Pointer]bool{}
	piece := reflect.TypeFor[sim.ItemInstance]()
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Pointer:
			if !v.IsNil() && !seen[v.UnsafePointer()] {
				seen[v.UnsafePointer()] = true
				walk(v.Elem())
			}
		case reflect.Struct:
			if v.Type() == piece && v.CanAddr() {
				p := (*sim.ItemInstance)(v.Addr().UnsafePointer())
				p.LoadedWord = p.LoadedWord.Coded()
				return
			}
			for i := range v.NumField() {
				walk(v.Field(i))
			}
		case reflect.Slice, reflect.Array:
			for i := range v.Len() {
				walk(v.Index(i))
			}
		}
	}
	walk(reflect.ValueOf(w))
}
