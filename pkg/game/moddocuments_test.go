package game

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func TestModDocumentRegistersRound(t *testing.T) {
	t.Run("first", func(t *testing.T) { registerRound(t, sim.ScriptROM1) })
	t.Run("second", func(t *testing.T) { registerRound(t, sim.ScriptROM2) })
}

func registerRound(t *testing.T, dialect sim.ScriptDialect) {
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
	const lettersCode, caseCode, copyCode uint16 = 0x0e40, 0x0e41, 0x0e42
	docs.Registers = append(docs.Registers,
		mod.DocumentRegister{Mod: letters.Mod, ID: 3, Source: "1"},
		mod.DocumentRegister{Mod: letters.Mod, ID: 4, Source: "archive:1"},
		mod.DocumentRegister{Mod: letters.Mod, ID: 5, Source: "game"})
	other := mapcase
	other.Mod, other.ID = "archive", 1
	docs.Registers = append(docs.Registers, other)
	seatTable := &mapload.Table{Mods: mapload.ModContext{
		Missions:  mod.MissionData{Missions: []mod.Mission{{Mod: letters.Mod, Number: 1}}},
		Documents: docs,
	}}
	for _, r := range docs.Of(letters.Mod) {
		seatTable.Mods.Items = append(seatTable.Mods.Items, mapload.ModItem{Mod: letters.Mod, Key: mapload.FolderKey(r.ID),
			Code: lettersCode + uint16(r.ID-1), Treasure: true, Register: r.ID})
	}
	args := func(v ...int32) (a [10]int32) { copy(a[:], v); return }
	none := [4]int32{sim.ScriptNone, sim.ScriptNone, sim.ScriptNone, sim.ScriptNone}
	use := func(p sim.ScriptPair) sim.ScriptPair { p.Used = true; return p }
	script, err := sim.NewExtendedScript(dialect, 100, []sim.ScriptCheck{
		{Op: scriptprofile.RegisterOpenedOp, Register: 0, Args: args(3)},
		{Op: sim.ScriptCheckConstant, Register: 1, Args: args(1)},
		{Op: scriptprofile.EntryReadOp, Register: 2, Args: args(1, 1)},
	}, []sim.ScriptInstant{
		{Op: scriptprofile.AddEntryOp, Args: args(1, 1)},
		{Op: scriptprofile.AddEntryOp, Args: args(1, 1)},
		{Op: scriptprofile.GiveFolderOp, Args: args(2), Unit: second, HasUnit: true},
		{Op: scriptprofile.AddEntryOp, Args: args(2, 2)},
		{Op: sim.ScriptInstantSetVariable, Args: args(50, 1)},
		{Op: scriptprofile.GiveFolderOp, Args: args(3), Unit: hero, HasUnit: true},
		{Op: scriptprofile.AddEntryOp, Args: args(3, 1)},
		{Op: scriptprofile.AddEntryOp, Args: args(1, 2)},
	}, []sim.ScriptTrigger{
		{Instants: none, Once: true, Latch: 0, Actions: []int32{0, 1, 2, 3, 5, 6}},
		{Instants: none, Once: true, Latch: 1, Actions: []int32{4}, Conditions: []sim.ScriptPair{
			use(sim.ScriptPair{Left: 0, Right: 1, Cmp: sim.ScriptCmpGE}), use(sim.ScriptPair{Left: 2, Right: 1, Cmp: sim.ScriptCmpEQ})}},
	})
	if err != nil {
		t.Fatal(err)
	}
	w, err := sim.NewStockedWorld(1, sim.Bounds{Width: 10, Height: 10}, sim.ModeCanonical, sim.Terrain{},
		[]sim.Entity{
			{ID: hero, Owner: sim.SelfSlot, X: 1, Y: 1, HP: 5, MaxHP: 5},
			{ID: second, Owner: sim.SelfSlot, X: 2, Y: 2, HP: 5, MaxHP: 5},
		},
		script, sim.Relations{}, nil, []sim.Stock{{ID: hero, Items: []uint16{lettersCode}}})
	if err != nil {
		t.Fatal(err)
	}
	f := &FrontEnd{}
	f.Table, f.Town, f.live = seatTable, &Town{}, &mapWorld{world: w}
	panel := documentSource{f}
	if err := seatModDocuments(carrierSeat{r: missionRequest{n: 1, town: f.Town}, table: seatTable, ms: &Mission{World: w}}); err != nil {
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

	ui.HeadlessRegisterClose(panel, 3)
	ui.HeadlessRegisterClose(panel, 4)
	ui.HeadlessRegisterClose(panel, 5)
	if len(f.live.pending) != 0 {
		t.Fatalf("empty sources sent %v", f.live.pending)
	}
	ticks(40)
	regs := w.DocumentRegisters()
	if len(regs) != 5 || !holds(hero, copyCode) || len(regs[2].Held) != 0 ||
		!reflect.DeepEqual(regs[0].Held, []int32{1}) || !reflect.DeepEqual(regs[1].Held, []int32{2}) || !holds(second, caseCode) || !holds(hero, lettersCode) {
		t.Fatalf("after the setup trigger: registers %+v, second holds the case %v", regs, holds(second, caseCode))
	}
	ticks(2, sim.RunInstant(1), sim.RunInstant(2))
	if stacks, _ := w.CarriedStacks(second); len(stacks) != 1 || stacks[0].Count != 1 || !reflect.DeepEqual(w.DocumentRegisters(), regs) {
		t.Fatalf("a repeated add or gift changed the World: %+v, %+v", stacks, w.DocumentRegisters())
	}

	seen := ui.HeadlessRegisterClose(panel, 3)
	if !reflect.DeepEqual(seen, []int32{1}) {
		t.Fatalf("the panel reports %v seen", seen)
	}
	if w.ScriptRegister(50) != 0 {
		t.Fatal("an event fired before the close")
	}
	flush := func() {
		ticks(40, f.live.drainLocalPending()...)
	}
	flush()
	if w.ScriptRegister(50) != 1 {
		t.Fatal("the close did not fire register opened and entry read")
	}

	ticks(2, sim.RunInstant(7))
	if pages := panel.RegisterDocuments(3); len(pages) != 2 || pages[0].Entry != 1 || pages[1].Entry != 2 {
		t.Fatalf("growing source gave %v", pages)
	}
	ui.HeadlessRegisterClose(panel, 3)
	flush()
	regs = w.DocumentRegisters()
	if regs[2].Opened != 2 || len(regs[2].Read) != 0 || regs[0].Opened != 0 || !slices.Equal(regs[0].Read, []int32{1}) {
		t.Fatalf("two copy closes gave %+v", regs)
	}
	f.Town.registers = modRegisterStore{"archive": {{ID: 1, Held: []int32{2}}}}
	if pages := panel.RegisterDocuments(4); len(pages) != 1 || pages[0].Picture == nil {
		t.Fatalf("foreign pages %v", pages)
	}
	ui.HeadlessRegisterClose(panel, 4)
	if !reflect.DeepEqual(f.live.pending, []sim.Command{sim.DocumentRead(4, 0)}) {
		t.Fatalf("foreign close sent %v", f.live.pending)
	}
	flush()
	f.Archives = &Archives{Containers: townTextFS(t, []synth.File{{Path: "text/docs/1.txt", Data: []byte("Letter")}})}
	f.Town.documents = []Document{{Value: 1, Kind: DocumentText}}
	if pages := panel.RegisterDocuments(5); len(pages) != 1 || pages[0].Text != "Letter" || pages[0].Entry != 0 {
		t.Fatalf("game pages %v", pages)
	}
	if seen := ui.HeadlessRegisterClose(panel, 5); len(seen) != 0 {
		t.Fatalf("game pages sent entries %v", seen)
	}
	if !reflect.DeepEqual(f.live.pending, []sim.Command{sim.DocumentRead(5, 0)}) {
		t.Fatalf("game close sent %v", f.live.pending)
	}
	flush()
	ui.HeadlessRegisterClose(panel, 1)
	flush()

	// The hand-over: the hero drops the folder, the second picks it up with
	// what the register holds.
	stacks, _ := w.CarriedStacks(hero)
	slot := slices.IndexFunc(stacks, func(s sim.ItemStack) bool { return s.Code == lettersCode })
	at := sim.CellPoint{X: 1, Y: 1}
	ticks(1, sim.DropCarried(hero, sim.ItemSlot(slot), at))
	ticks(1, sim.RunInstant(2))
	sacks := w.Sacks()
	if holds(hero, lettersCode) || len(sacks) != 1 || sacks[0].X != at.X || sacks[0].Y != at.Y || !slices.Contains(sacks[0].Items, lettersCode) {
		t.Fatalf("expected the letters on the ground at %v, got %+v", at, sacks)
	}
	ticks(60, sim.MoveTo(hero, sim.CellPoint{X: 6, Y: 6}))
	if e, ok := w.Entity(hero); !ok || e.X == at.X && e.Y == at.Y {
		t.Fatalf("hero did not clear the sack at %v", at)
	}
	ticks(200, sim.PickUp(second, at))
	if !holds(second, lettersCode) || len(w.Sacks()) != 0 {
		e, _ := w.Entity(second)
		t.Fatalf("pickup at %v failed, taker at (%d,%d), order %+v, sacks %+v", at, e.X, e.Y, e.PendingOrder, w.Sacks())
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
	if ended[2].Opened != 2 || ended[3].Opened != 1 || ended[4].Opened != 1 || ended[0].Opened != 1 || !reflect.DeepEqual(ended[0].Read, []int32{1}) {
		t.Fatalf("the mission ended with %+v", ended)
	}
	next, err := sim.NewStockedWorld(1, sim.Bounds{Width: 10, Height: 10}, sim.ModeCanonical, sim.Terrain{},
		[]sim.Entity{{ID: hero, X: 1, Y: 1, HP: 5, MaxHP: 5}}, script, sim.Relations{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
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
	if got := adjustFolders(receiver, gift, table, membersItems(table, campaignHeroes{party: []mapload.PartyMember{holder}})); len(got) != 0 {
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
