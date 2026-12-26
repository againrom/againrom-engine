package game

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The fixture mod's two registers play one round on a World: the hero starts
// with the letters' folder, a trigger gives the map case to the second unit
// and adds entries, a repeated add and a repeated gift change nothing, the
// close of the letters' panel fires both events, the hero hands his folder
// over through the ground, and the byte form carries the registers.
func TestModDocumentRegistersRound(t *testing.T) {
	dir := filepath.Join("..", "modrt", "testdata", "mods", "mill-letters")
	src, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(mod.DocumentsFile)))
	if err != nil {
		t.Fatal(err)
	}
	look, err := mod.TextLookup(dir, "en")
	if err != nil {
		t.Fatal(err)
	}
	docs, err := mod.ParseDocuments("mill-letters", dir, mod.DocumentsFile, src, look, "en")
	if err != nil {
		t.Fatal(err)
	}
	letters, ok1 := docs.Register("mill-letters", 1)
	mapcase, ok2 := docs.Register("mill-letters", 2)
	if !ok1 || !ok2 || letters.Name != "Miller's Letters" || letters.Icon != "" || len(mapcase.IconBytes) == 0 || len(mapcase.Entries[1].PictureBytes) == 0 {
		t.Fatalf("the fixture's registers read as %+v and %+v", letters, mapcase)
	}

	const hero, second sim.EntityID = 1, 2
	const lettersCode, caseCode uint16 = 0x0e40, 0x0e41
	args := func(v ...int32) (a [10]int32) { copy(a[:], v); return }
	none := [4]int32{sim.ScriptNone, sim.ScriptNone, sim.ScriptNone, sim.ScriptNone}
	use := func(p sim.ScriptPair) sim.ScriptPair { p.Used = true; return p }
	script, err := sim.NewExtendedScript(sim.ScriptROM1, 100, []sim.ScriptCheck{
		{Op: scriptprofile.RegisterOpenedOp, Register: 0, Args: args(1)},
		{Op: sim.ScriptCheckConstant, Register: 1, Args: args(1)},
		{Op: scriptprofile.EntryReadOp, Register: 2, Args: args(1, 1)},
	}, []sim.ScriptInstant{
		{Op: scriptprofile.AddEntryOp, Args: args(1, 1)},
		{Op: scriptprofile.AddEntryOp, Args: args(1, 1)},
		{Op: scriptprofile.GiveFolderOp, Args: args(2), Unit: second, HasUnit: true},
		{Op: scriptprofile.AddEntryOp, Args: args(2, 2)},
		{Op: sim.ScriptInstantSetVariable, Args: args(50, 1)},
	}, []sim.ScriptTrigger{
		{Instants: none, Once: true, Latch: 0, Actions: []int32{0, 1, 2, 3}},
		{Instants: none, Once: true, Latch: 1, Actions: []int32{4}, Conditions: []sim.ScriptPair{
			use(sim.ScriptPair{Left: 0, Right: 1, Cmp: sim.ScriptCmpGE}), use(sim.ScriptPair{Left: 2, Right: 1, Cmp: sim.ScriptCmpEQ})}},
	})
	if err != nil {
		t.Fatal(err)
	}
	w, err := sim.NewStockedWorld(1, sim.Bounds{Width: 10, Height: 10}, sim.ModeCanonical, sim.Terrain{},
		[]sim.Entity{{ID: hero, X: 1, Y: 1, HP: 5, MaxHP: 5}, {ID: second, X: 2, Y: 2, HP: 5, MaxHP: 5}},
		script, sim.Relations{}, nil, []sim.Stock{{ID: hero, Items: []uint16{lettersCode}}})
	if err != nil {
		t.Fatal(err)
	}
	seat := []sim.DocumentRegister{{ID: 1, Code: lettersCode}, {ID: 2, Code: caseCode}}
	for i, r := range []mod.DocumentRegister{letters, mapcase} {
		for _, e := range r.Entries {
			seat[i].Declared = append(seat[i].Declared, e.ID)
		}
	}
	if err := w.SeatDocumentRegisters(seat); err != nil {
		t.Fatal(err)
	}
	ticks := func(n int, cmds ...sim.Command) {
		for i := range n {
			if i == 0 {
				sim.Step(w, cmds)
				continue
			}
			sim.Step(w, nil)
		}
	}
	holds := func(id sim.EntityID, code uint16) bool {
		stacks, _ := w.CarriedStacks(id)
		return slices.ContainsFunc(stacks, func(s sim.ItemStack) bool { return s.Code == code })
	}

	ticks(40)
	regs := w.DocumentRegisters()
	if !reflect.DeepEqual(regs[0].Held, []int32{1}) || !reflect.DeepEqual(regs[1].Held, []int32{2}) || !holds(second, caseCode) || !holds(hero, lettersCode) {
		t.Fatalf("after the setup trigger: registers %+v, second holds the case %v", regs, holds(second, caseCode))
	}
	ticks(2, sim.RunInstant(1), sim.RunInstant(2))
	if stacks, _ := w.CarriedStacks(second); len(stacks) != 1 || stacks[0].Count != 1 || !reflect.DeepEqual(w.DocumentRegisters(), regs) {
		t.Fatalf("a repeated add or gift changed the World: %+v, %+v", stacks, w.DocumentRegisters())
	}

	// The panel of the letters: one page, entry 1, seen at the open.
	src2 := &registerPanelSource{pages: []ui.DocumentPage{{Text: letters.Entries[0].Text, Entry: 1}}}
	seen := ui.HeadlessRegisterClose(src2, 1)
	if !reflect.DeepEqual(seen, []int32{1}) {
		t.Fatalf("the panel reports %v seen", seen)
	}
	if w.ScriptRegister(50) != 0 {
		t.Fatal("an event fired before the close")
	}
	cmds := []sim.Command{sim.DocumentRead(1, 0)}
	for _, e := range seen {
		cmds = append(cmds, sim.DocumentRead(1, e))
	}
	ticks(40, cmds...)
	if w.ScriptRegister(50) != 1 {
		t.Fatal("the close did not fire register opened and entry read")
	}

	// The hand-over: the hero drops the folder, the second picks it up with
	// what the register holds.
	stacks, _ := w.CarriedStacks(hero)
	slot := slices.IndexFunc(stacks, func(s sim.ItemStack) bool { return s.Code == lettersCode })
	ticks(1, sim.DropCarried(hero, sim.ItemSlot(slot), sim.CellPoint{X: 1, Y: 1}))
	ticks(1, sim.RunInstant(2))
	if holds(hero, lettersCode) || len(w.Sacks()) == 0 {
		t.Fatal("the dropped folder is not on the ground")
	}
	ticks(60, sim.MoveTo(hero, sim.CellPoint{X: 6, Y: 6}))
	ticks(200, sim.PickUp(second, sim.CellPoint{X: 1, Y: 1}))
	if !holds(second, lettersCode) {
		t.Fatal("the second unit did not pick the folder up")
	}

	form, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var back sim.World
	if err := back.UnmarshalBinary(form); err != nil {
		t.Fatal(err)
	}
	if back.Hash() != w.Hash() || !reflect.DeepEqual(back.DocumentRegisters(), w.DocumentRegisters()) {
		t.Fatal("the byte form does not carry the registers")
	}

	// The next mission seats the entries each register holds, with no open and
	// no entry read: the counts are per mission. A loaded save keeps them.
	ended := w.DocumentRegisters()
	if ended[0].Opened != 1 || !reflect.DeepEqual(ended[0].Read, []int32{1}) {
		t.Fatalf("the mission ended with %+v", ended)
	}
	next, err := sim.NewStockedWorld(1, sim.Bounds{Width: 10, Height: 10}, sim.ModeCanonical, sim.Terrain{},
		[]sim.Entity{{ID: hero, X: 1, Y: 1, HP: 5, MaxHP: 5}}, script, sim.Relations{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	seatTable := &mapload.Table{Mods: mapload.ModContext{
		Missions:  mod.MissionData{Missions: []mod.Mission{{Mod: "mill-letters", Number: 1}}},
		Documents: docs,
		Items: []mapload.ModItem{{Mod: "mill-letters", Key: mapload.FolderKey(1), Code: lettersCode, Treasure: true, Register: 1},
			{Mod: "mill-letters", Key: mapload.FolderKey(2), Code: caseCode, Treasure: true, Register: 2}}}}
	town := &Town{registers: registerKind.with(modRegisterStore{}, "mill-letters", ended)}
	if err := seatModDocuments(carrierSeat{r: missionRequest{n: 1, town: town}, table: seatTable, ms: &Mission{World: next}}); err != nil {
		t.Fatal(err)
	}
	for _, r := range next.DocumentRegisters() {
		was := ended[slices.IndexFunc(ended, func(e sim.DocumentRegister) bool { return e.ID == r.ID })]
		if !reflect.DeepEqual(r.Held, was.Held) || r.Opened != 0 || len(r.Read) != 0 {
			t.Fatalf("register %d seated as %+v after %+v", r.ID, r, was)
		}
	}
	loaded, err := sim.NewStockedWorld(1, sim.Bounds{Width: 10, Height: 10}, sim.ModeCanonical, sim.Terrain{},
		[]sim.Entity{{ID: hero, X: 1, Y: 1, HP: 5, MaxHP: 5}}, script, sim.Relations{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := loaded.SeatDocumentRegisters(ended); err != nil {
		t.Fatal(err)
	}
	if err := seatModDocuments(carrierSeat{r: missionRequest{n: 1, town: &Town{}}, table: seatTable, ms: &Mission{World: loaded}}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded.DocumentRegisters(), ended) {
		t.Fatalf("a loaded save seated %+v, want %+v", loaded.DocumentRegisters(), ended)
	}

	// A start gift of a folder another character holds gives nothing; with
	// nobody holding it, it gives the folder once.
	table := &mapload.Table{Mods: mapload.ModContext{Items: []mapload.ModItem{{Mod: "mill-letters", Key: mapload.FolderKey(1), Code: lettersCode, Treasure: true, Register: 1}}}}
	gift := mod.Adjustment{Mod: "mill-letters", Documents: []string{"1"}}
	holder := mapload.PartyMember{CarriedItems: []sim.ItemInstance{sim.PlainItem(lettersCode)}}
	var receiver mapload.PartyMember
	if got := adjustFolders(receiver, gift, table, membersItems(table, []mapload.PartyMember{holder})); len(got) != 0 {
		t.Fatalf("a folder another character holds was given again: %v", got)
	}
	if got := adjustFolders(receiver, gift, table, nil); len(got) != 1 || got[0].Code != lettersCode {
		t.Fatalf("a folder nobody holds was given as %v", got)
	}

	// A folder the map places, on its ground or in a unit's bag, is held too.
	le := func(v uint32) []byte { return binary.LittleEndian.AppendUint32(nil, v) }
	element := append(binary.LittleEndian.AppendUint32(nil, uint32(lettersCode)), 0, 0, 0, 0, 0, 0)
	head := func(owner, x, y uint32) []byte {
		return slices.Concat(le(1), le(owner), le(x<<8), le(y<<8), le(0))
	}
	for name, body := range map[string][]byte{
		"ground": slices.Concat(head(0, 2, 3), element),
		"bag":    slices.Concat(head(7, 4, 4), element),
	} {
		m := &alm.Map{Width: 40, Height: 40, FormatVersion: 990, Meta: alm.Meta{Word2C: 1},
			LootSection: alm.LootSection{Body: body}, Units: []alm.Unit{{UnitID: 7, Owner: 1, X: 20 << 8, Y: 20 << 8}}}
		if got := adjustFolders(receiver, gift, table, startHoldings(m, table, nil, nil)); len(got) != 0 {
			t.Fatalf("a folder the map places in %s was given again: %v", name, got)
		}
	}
}

type registerPanelSource struct{ pages []ui.DocumentPage }

func (s *registerPanelSource) Documents() []ui.DocumentPage { return nil }
func (s *registerPanelSource) RegisterDocuments(int32) []ui.DocumentPage {
	return s.pages
}
func (s *registerPanelSource) RegisterClosed(int32, []int32) {}
