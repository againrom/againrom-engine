package game

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/internal/firstgame"
	"againrom/internal/witness"
	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// layerCodes returns the example mod's three layer codes: gambeson, cloak,
// boots.
func layerCodes(t *testing.T, f *FrontEnd) (gambeson, cloak, boots uint16) {
	t.Helper()
	items := f.Table.Mods.Items
	if len(items) != 3 || items[0].Key != "gambeson" || items[1].Key != "cloak" || items[2].Key != "boots" {
		t.Fatalf("the mod items are %+v", items)
	}
	for _, it := range items {
		if it.Position.Key == "" {
			t.Fatalf("%s is no layer", it.Key)
		}
	}
	return items[0].Code, items[1].Code, items[2].Code
}

// layerWitness checks what a town member who wears the three layers must show:
// the layers are on the member, the slots hold no mod code, the units are
// outside the pack, and the loadout sums the layers' defence (6+2+1) and absorption
// (1) on top of the same member without them.
func layerWitness(f *FrontEnd, gambeson, cloak, boots uint16) error {
	var member *mapload.PartyMember
	for i := range f.Carried {
		if f.Carried[i].ID == "hero" {
			member = &f.Carried[i]
		}
	}
	if member == nil {
		return errors.New("no hero")
	}
	want := []uint16{gambeson, cloak, boots}
	got := positionCodes(member.Positions)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		return fmt.Errorf("layers %v, want %v", member.Positions, want)
	}
	worn, pack := memberItemCodes(*member)
	for _, code := range worn {
		if code == gambeson || code == cloak || code == boots {
			return fmt.Errorf("a slot holds a layer item %#x", code)
		}
	}
	for _, code := range want {
		if slices.Contains(pack, code) {
			return fmt.Errorf("the pack still holds %#x", code)
		}
	}
	with := mapload.PartyLoadout(*member, f.Table)
	bare := *member
	bare.Positions = nil
	without := mapload.PartyLoadout(bare, f.Table)
	if d := with.Mod.Defence - without.Mod.Defence; d != 9 {
		return fmt.Errorf("the layers add defence %d, want 9", d)
	}
	if a := with.Mod.Absorption - without.Mod.Absorption; a != 1 {
		return fmt.Errorf("the layers add absorption %d, want 1", a)
	}
	return nil
}

func TestReleaseModLayersWearSaveAndLoad(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	f := modItemTown(t)
	gambeson, cloak, boots := layerCodes(t, f)
	s := currentTownShop(f, "hero")
	for _, code := range []uint16{gambeson, cloak, boots} {
		currentTownBuy(t, s, roomArmour, code)
	}
	wornBefore, _ := currentTownMember(t, f, "hero")
	if len(f.Carried[0].Positions) != 0 {
		t.Fatalf("buying put on layers %v", f.Carried[0].Positions)
	}
	for _, code := range []uint16{gambeson, cloak, boots} {
		s.ShopDrag(ui.ShopControl{Kind: ui.ShopControlPackCell, Index: currentTownPackCell(t, s, code)}, ui.ShopControl{Kind: ui.ShopControlDoll})
	}
	if worn, _ := currentTownMember(t, f, "hero"); worn != wornBefore {
		t.Fatalf("wearing layers changed the slots: %v -> %v", wornBefore, worn)
	}
	if err := layerWitness(f, gambeson, cloak, boots); err != nil {
		t.Fatal(err)
	}

	raw := currentTownSave(t, f)
	if holding, _ := modItemObjects(t, raw); holding != 0 {
		t.Fatalf("%d item objects hold a mod code", holding)
	}
	g, err := modItemReload(t, raw, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := layerWitness(g, gambeson, cloak, boots); err != nil {
		t.Fatalf("after the cold LOAD: %v", err)
	}
	if worn, _ := currentTownMember(t, g, "hero"); worn != wornBefore {
		t.Fatalf("the LOAD changed the slots: %v -> %v", wornBefore, worn)
	}
	if _, err := modItemReload(t, raw, true); err == nil || !errors.Is(err, ErrModMark) {
		t.Fatalf("a LOAD without the mod: %v", err)
	}

	// Loss control: the same SAVE and LOAD with the layers taken off must fail
	// the witness.
	g.Carried[0].Positions = nil
	if err := layerWitness(g, gambeson, cloak, boots); err == nil {
		t.Fatal("the witness passes without layers")
	}
	h, err := modItemReload(t, currentTownSave(t, g), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Carried[0].Positions) != 0 || layerWitness(h, gambeson, cloak, boots) == nil {
		t.Fatalf("a SAVE without layers loaded with %v", h.Carried[0].Positions)
	}

	s2 := currentTownShop(f, "hero")
	s2.shopUnequipDoll(16)
	if !modItemPackHolds(f, cloak) {
		t.Fatal("the cloak did not return to the pack")
	}
	if slices.Contains(positionCodes(f.Carried[0].Positions), cloak) || len(f.Carried[0].Positions) != 2 {
		t.Fatalf("layers after taking the cloak off: %v", f.Carried[0].Positions)
	}
}

// A layer sold and bought back is in the pack and not on the doll.
func TestReleaseModLayerBoughtBackIsNotWornAgain(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	f := modItemTown(t)
	_, cloak, _ := layerCodes(t, f)
	s := currentTownShop(f, "hero")
	currentTownBuy(t, s, roomArmour, cloak)
	s.ShopDrag(ui.ShopControl{Kind: ui.ShopControlPackCell, Index: currentTownPackCell(t, s, cloak)}, ui.ShopControl{Kind: ui.ShopControlDoll})
	if !slices.Equal(positionCodes(f.Carried[0].Positions), []uint16{cloak}) {
		t.Fatalf("the cloak is not worn before the sale: %v", f.Carried[0].Positions)
	}
	if modItemPackHolds(f, cloak) {
		t.Fatal("worn cloak is still in the pack")
	}
	s.shopUnequipToTable(16)
	if act := s.shopSell(); !strings.HasPrefix(act.Msg, "he pays") {
		t.Fatalf("sale: %q", act.Msg)
	}
	if len(f.Carried[0].Positions) != 0 {
		t.Fatalf("the sold cloak is still worn: %v", f.Carried[0].Positions)
	}
	currentTownBuy(t, s, roomArmour, cloak)
	if !modItemPackHolds(f, cloak) {
		t.Fatal("the pack lacks the bought-back cloak")
	}
	if len(f.Carried[0].Positions) != 0 {
		t.Fatalf("the bought-back cloak is worn without a gesture: %v", f.Carried[0].Positions)
	}
	s.ShopDrag(ui.ShopControl{Kind: ui.ShopControlPackCell, Index: currentTownPackCell(t, s, cloak)}, ui.ShopControl{Kind: ui.ShopControlDoll})
	if !slices.Equal(positionCodes(f.Carried[0].Positions), []uint16{cloak}) {
		t.Fatalf("the gesture does not wear the bought-back cloak: %v", f.Carried[0].Positions)
	}
}

func positionCodes(list []sim.Position) []uint16 {
	var out []uint16
	for _, p := range list {
		out = append(out, p.Item.Code)
	}
	return out
}
func picturePositions(f *FrontEnd, codes ...uint16) []sim.Position {
	var out []sim.Position
	for _, c := range codes {
		m, _ := mapload.PositionFor(f.Table, c)
		out = sim.WithPosition(out, sim.Position{Slot: m.Position.Slot, Key: m.Position.Key, Item: sim.PlainItem(c)})
	}
	return out
}

// figureCompose composes the inventory figure of a fighter wearing eq and the
// layers.
func figureCompose(f *FrontEnd, eq data.Equipment, layers []uint16) ui.InventorySubject {
	subject, _ := composeInventorySubjectLayered(f.Archives.Containers, 1, eq, figureLayersFor(picturePositions(f, layers...), f.Table),
		data.FigureDirManFighter, 1)
	return subject
}

func pixelAt(img *image.RGBA, x, y int) [4]uint8 {
	o := img.PixOffset(x, y)
	return [4]uint8{img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3]}
}

// layerOrderWitness composes a doll in which only the anchor item is worn, the
// layer alone, and both, and checks every pixel of the third against the
// painter's rule: an under layer shows only where the anchor item is
// transparent, an over layer covers it. It needs pixels where both are
// opaque and differ (for an occupied anchor) and pixels only the layer paints.
func layerOrderWitness(t *testing.T, f *FrontEnd, name string, layer uint16, anchorCode data.ItemCode) {
	t.Helper()
	item, _ := mapload.PositionFor(f.Table, layer)
	var empty, worn data.Equipment
	occupied := anchorCode != 0
	if occupied {
		worn.SetCode(7, anchorCode)
	}
	base := figureCompose(f, empty, nil).Figure
	anchorOnly := figureCompose(f, worn, nil).Figure
	layerOnly := figureCompose(f, empty, []uint16{layer})
	both := figureCompose(f, worn, []uint16{layer})
	if base == nil || anchorOnly == nil || layerOnly.Figure == nil || both.Figure == nil {
		t.Fatalf("%s: a figure did not compose", name)
	}
	b := base.Bounds()
	overlap, visible, hidden := 0, 0, 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			bp, ap, lp, xp := pixelAt(base, x, y), pixelAt(anchorOnly, x, y), pixelAt(layerOnly.Figure, x, y), pixelAt(both.Figure, x, y)
			aPainted, lPainted := ap != bp, lp != bp
			want := bp
			switch {
			case item.Position.Fighter == 7 && aPainted:
				want = ap
			case item.Position.Fighter == 7 && lPainted:
				want = lp
			case item.Position.Fighter != 7 && lPainted:
				want = lp
			case item.Position.Fighter != 7 && aPainted:
				want = ap
			}
			if xp != want {
				t.Fatalf("%s: pixel (%d,%d) is %v, want %v (base %v anchor %v layer %v)", name, x, y, xp, want, bp, ap, lp)
			}
			if lPainted && aPainted && ap != lp {
				overlap++
			}
			if lPainted && !aPainted && xp == lp {
				visible++
			}
			if lPainted && xp != lp {
				hidden++
			}
			if lPainted && xp == lp {
				if slot, owned := both.SlotMask.At(x, y); !owned || slot != item.Position.Slot {

					if !(aPainted && item.Position.Fighter == 7) {
						t.Fatalf("%s: layer pixel (%d,%d) is owned by slot %d", name, x, y, slot)
					}
				}
			}
		}
	}
	if visible == 0 {
		t.Fatalf("%s: the layer shows nowhere", name)
	}
	if occupied && overlap == 0 {
		t.Fatalf("%s: the layer and the anchor item never overlap with distinct colours", name)
	}
	if occupied && item.Position.Fighter == 7 && hidden == 0 {
		t.Fatalf("%s: the anchor item hides none of the under layer", name)
	}
	// Loss control: composing without the layer is not the picture checked above.
	if slices.Equal(figureCompose(f, worn, nil).Figure.Pix, both.Figure.Pix) {
		t.Fatalf("%s: the picture does not change with the layer", name)
	}
}

func TestReleaseModLayersPaintInOrder(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	f := modItemFront(t)
	gambeson, cloak, boots := layerCodes(t, f)
	chain := data.ComposeItemCode(2, 7, 1, 16)
	layerOrderWitness(t, f, "gambeson under chain mail", gambeson, chain)
	layerOrderWitness(t, f, "cloak over chain mail", cloak, chain)
	layerOrderWitness(t, f, "boots over bare legs", boots, 0)
}

// TestReleaseModLayersPaperdollPicture writes the paperdoll with and without
// the layers: the figure bare, the figure in chain mail, the figure in chain
// mail under the three layers, and the twelve-slot panel.
func TestReleaseModLayersPaperdollPicture(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	f := modItemFront(t)
	gambeson, cloak, boots := layerCodes(t, f)
	var eq data.Equipment
	eq.SetCode(7, data.ComposeItemCode(2, 7, 1, 16))
	bare := figureCompose(f, data.Equipment{}, nil)
	mail := figureCompose(f, eq, nil)
	layered := figureCompose(f, eq, []uint16{gambeson, cloak, boots})
	if slices.Equal(mail.Figure.Pix, layered.Figure.Pix) {
		t.Fatal("the layers change nothing on the paperdoll")
	}
	panel := ui.RenderWorn(layered)
	mage, _ := composeInventorySubjectLayered(f.Archives.Containers, 1, data.Equipment{}, figureLayersFor(picturePositions(f, gambeson, boots), f.Table), data.FigureDirManMage, 1)
	if mage.Figure == nil {
		t.Fatal("no mage")
	}
	parts := []*image.RGBA{bare.Figure, mail.Figure, layered.Figure, mage.Figure, panel}
	w, h := 0, 0
	for _, p := range parts {
		w += p.Bounds().Dx() + 8
		h = max(h, p.Bounds().Dy())
	}
	sheet := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(sheet, sheet.Bounds(), image.NewUniform(sheet.ColorModel().Convert(image.Black)), image.Point{}, draw.Src)
	x := 0
	for _, p := range parts {
		draw.Draw(sheet, image.Rect(x, 0, x+p.Bounds().Dx(), p.Bounds().Dy()), p, p.Bounds().Min, draw.Over)
		x += p.Bounds().Dx() + 8
	}
	dir := os.Getenv("AGAINROM_SHOT_DIR")
	if dir == "" {
		dir = t.TempDir()
	}
	locale := filepath.Base(os.Getenv("AGAINROM_ASSETS"))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	witness.PNG(t, filepath.Join(dir, "paperdoll-"+strings.ReplaceAll(locale, string(filepath.Separator), "_")+".png"), sheet)
}

// layerMission opens mission 30 from a reloaded town and returns the hero.
func layerMission(t *testing.T, f *FrontEnd) (*mapWorld, sim.EntityID) {
	t.Helper()
	app := f.App("mod layers")
	if err := app.OpenMission(f.MissionOpenerWith(30, f.NextParty())); err != nil {
		t.Fatalf("open mission 30: %v", err)
	}
	return f.live, equipmentReturnHero(t, f)
}

func TestReleaseModLayersInTheMissionInventory(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	f := modItemTown(t)
	gambeson, cloak, boots := layerCodes(t, f)
	s := currentTownShop(f, "hero")
	for _, code := range []uint16{gambeson, cloak, boots} {
		currentTownBuy(t, s, roomArmour, code)
		s.ShopDrag(ui.ShopControl{Kind: ui.ShopControlPackCell, Index: currentTownPackCell(t, s, code)}, ui.ShopControl{Kind: ui.ShopControlDoll})
	}
	raw := currentTownSave(t, f)
	bare, bareErr := modItemReload(t, raw, false)
	g, err := modItemReload(t, raw, false)
	if err != nil || bareErr != nil {
		t.Fatal(err, bareErr)
	}
	bareShop := currentTownShop(bare, "hero")
	for _, slot := range []int{14, 15, 16} {
		bareShop.shopUnequipDoll(slot)
	}
	bmw, bid := layerMission(t, bare)
	mw, id := layerMission(t, g)
	baseline := releaseEntity(t, bmw, bid)
	e := releaseEntity(t, mw, id)
	if e.Defence-baseline.Defence != 9 {
		t.Fatalf("the layers add defence %d in the mission, want 9", e.Defence-baseline.Defence)
	}
	// A worn item weighs in full and a carried one half, in an added place too.
	worn := int32(0)
	for _, slot := range []int{14, 15, 16} {
		item := mw.world.WornAt(id, slot)
		w, ok, err := data.ItemCodeWeight(mapload.CodeOf(item), g.Table.Shapes, g.Table.Materials, g.Table.Armors, g.Table.Shields, g.Table.Weapons)
		if !ok || err != nil {
			t.Fatalf("slot %d holds %+v: %v", slot, item, err)
		}
		worn += w
	}
	if d := e.Load - baseline.Load - worn/2; d < 0 || d > 1 {
		t.Fatalf("three layers of weight %d load %d worn and %d carried", worn, e.Load, baseline.Load)
	}
	if got := mw.activeLayers(id); len(got) != 3 {
		t.Fatalf("the mission hero wears layers %v", got)
	}

	// The inventory window takes a worn layer off, and puts it on again, through
	// the equip request of the pack cell.
	if !mw.invSubjectSet || mw.invSubject.ID != uint32(id) {
		t.Fatalf("the inventory window shows %d (set %v), want the hero %d", mw.invSubject.ID, mw.invSubjectSet, id)
	}
	cell := func(code uint16) int {
		stacks, _ := mw.world.CarriedStacks(id)
		i := slices.IndexFunc(stacks, func(st sim.ItemStack) bool { return st.Code == code })
		if i < 0 {
			t.Fatalf("the pack holds no %#x", code)
		}
		return i
	}
	mw.enqueueUnequip(15)
	mw.tick()
	if got := releaseEntity(t, mw, id).Defence - baseline.Defence; got != 7 || len(mw.activeLayers(id)) != 2 {
		t.Fatalf("after taking the cloak off: defence +%d layers %v", got, mw.activeLayers(id))
	}
	mw.enqueueEquip(cell(cloak))
	mw.tick()
	if got := releaseEntity(t, mw, id).Defence - baseline.Defence; got != 9 {
		t.Fatalf("after wearing the cloak again: defence +%d", got)
	}

	mw.enqueueUnequip(15)
	mw.tick()
	mw.invParty.mage = true
	mw.enqueueEquip(cell(cloak))
	mw.tick()
	mw.invParty.mage = false
	if got := releaseEntity(t, mw, id).Defence - baseline.Defence; got != 7 || len(mw.activeLayers(id)) != 2 {
		t.Fatalf("refused cloak changed defence: %d", got)
	}
	mw.enqueueEquip(cell(cloak))
	mw.tick()

	// A mission SAVE writes the three layers in the mod leaf, and a cold LOAD
	// under the same mods wears them again; without the mod it refuses.
	store := SaveStore{Dir: t.TempDir()}
	save, _, _ := g.SaveSeams(store, OriginalStore{}, nil)
	name, err := save(true)
	if err != nil || !strings.HasSuffix(strings.ToLower(name), ".savx") {
		t.Fatalf("mission SAVE wrote %q: %v", name, err)
	}
	saved, err := store.Read(name)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sav.DecodeDocumentData(saved)
	if err != nil {
		t.Fatal(err)
	}
	mark, present, err := readModMark(doc)
	if err != nil || !present || len(mark.Positions) != 3 {
		t.Fatalf("the mission SAVE's layers: %+v %v %v", mark.Positions, present, err)
	}
	cold := modItemFront(t)
	_, _, load := cold.SaveSeams(store, OriginalStore{}, nil)
	open, town, err := load(localOriginalSaveToken(name))
	if err != nil || town {
		t.Fatalf("LOAD of the mission SAVE: town=%v err=%v", town, err)
	}
	if err := cold.App("mod layers loaded").OpenMission(open); err != nil {
		t.Fatal(err)
	}
	cid := sim.EntityID(0)
	for i, p := range cold.live.mission.party {
		if p.ID == "hero" {
			cid = cold.live.mission.ids[i]
		}
	}
	if got := releaseEntity(t, cold.live, cid).Defence - baseline.Defence; got != 9 || len(cold.live.activeLayers(cid)) != 3 {
		t.Fatalf("after the mission LOAD: defence +%d layers %v", got, cold.live.activeLayers(cid))
	}
	plain := releaseFront(t)
	_, _, plainLoad := plain.SaveSeams(store, OriginalStore{}, nil)
	if _, _, err := plainLoad(localOriginalSaveToken(name)); err == nil || !errors.Is(err, ErrModMark) {
		t.Fatalf("a mission LOAD without the mod: %v", err)
	}
}

// An enemy person, an enemy creature, a map's own person, a hired creature and
// a hired siege engine wear a mod's gambeson from their rows: it counts, a
// person's portrait shows it, a SAVE keeps it over what the rows say at the
// LOAD, it falls with its wearer and a removed body keeps it.
func TestReleaseModLayersOnPlacedPeople(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	const brigand, townsman, pikeman = 116, 58, 64
	var code uint16
	var catapult int
	open := func(f *FrontEnd) *mapWorld {
		t.Helper()
		party := f.ChargenParty(ui.ChargenResult{Name: "Mod items", Choices: []int{1, 0, 0}, Stats: []int{31, 27, 24, 29}})
		hire, ok := mapload.CampaignActor(f.Table, mapload.CampaignActorSpec{Identity: 3, Hire: true, Profile: mapload.CampaignActorProfile{
			UnitName: f.Table.Units.EntryName(pikeman), Temporary: true, RowDefinition: true, UnitPerson: true}}, nil)
		if !ok {
			t.Fatal("no hire of the creature row")
		}
		engine, ok := siegeHireMember(f.Table.Units, 1)
		if !ok {
			t.Fatal("no siege hire")
		}
		party = append(party, hire, engine)
		if err := f.App("placed layers").OpenMission(f.MissionOpenerWith(20, party)); err != nil {
			t.Fatal(err)
		}
		return f.live
	}
	mk := func(dressed bool) *FrontEnd {
		f := modItemFront(t)
		code, _, _ = layerCodes(t, f)
		catapult = data.FindByName(f.Table.Units, "Catapult")
		if !dressed {
			return f
		}
		f.Table.Humans = data.NewEditedRows(f.Table.Humans, map[int]data.RowEdit{
			brigand: {Cells: map[int]string{9: "Iron gambeson{speed=2}"}}, townsman: {Cells: map[int]string{8: "Iron gambeson"}}})
		gear := mod.RowGear{Armour: []string{"Iron gambeson"}}
		f.Table.Mods.Gear = map[mapload.GearTarget]mod.RowGear{{Creature: true, Row: pikeman}: gear, {Creature: true, Row: catapult}: gear}
		return f
	}
	type wearer struct {
		row int
		id  sim.EntityID
	}
	find := func(mw *mapWorld, f *FrontEnd) []wearer {
		t.Helper()
		var out []wearer
		for _, row := range []int{brigand, townsman, pikeman} {
			at := slices.IndexFunc(mw.mission.state.Map.Units, func(u alm.Unit) bool {
				r := mapload.Resolve(u, f.Table)
				return r.Index == row && (r.Arm == mapload.ArmUnits) == (row == pikeman)
			})
			if at < 0 {
				t.Fatalf("no placement of row %d", row)
			}
			id := mw.mission.state.Map.Units[at].UnitID
			i := slices.IndexFunc(mw.world.Entities(), func(e sim.Entity) bool { return e.MapUnitID == id })
			out = append(out, wearer{row, mw.world.Entities()[i].ID})
		}
		ids := mw.mission.ids
		return append(out, wearer{pikeman, ids[len(ids)-2]}, wearer{catapult, ids[len(ids)-1]})
	}
	entity := func(w *sim.World, id sim.EntityID) sim.Entity {
		t.Helper()
		e, ok := w.Entity(id)
		if !ok {
			t.Fatalf("actor %d left the world", id)
		}
		return e
	}
	holds := func(list []sim.Position) bool {
		return len(list) == 1 && list[0].Key == "gambeson" && list[0].Item.Code == code
	}

	plain := mk(false)
	bare := open(plain)
	f := mk(true)
	mw := open(f)
	people := find(mw, f)
	for _, p := range people {
		before, now := entity(bare.world, p.id), entity(mw.world, p.id)
		if !holds(mw.world.Positions(p.id)) || len(bare.world.Positions(p.id)) != 0 {
			t.Fatalf("row %d wears %+v", p.row, mw.world.Positions(p.id))
		}
		if now.Defence != before.Defence+6 || now.Absorption != before.Absorption+1 || now.Load != before.Load+6 {
			t.Fatalf("row %d: defence %d, absorption %d, load %d over %d, %d, %d",
				p.row, now.Defence, now.Absorption, now.Load, before.Defence, before.Absorption, before.Load)
		}
		if p.row == brigand && now.Speed != before.Speed+2 {
			t.Fatalf("the gambeson's magic left speed %d over %d", now.Speed, before.Speed)
		}
		if (p.row == brigand || p.row == townsman) && len(mw.wornLayers(p.id)) != 1 {
			t.Fatalf("row %d: the doll shows %+v", p.row, mw.wornLayers(p.id))
		}
	}

	// The SAVE is the truth over what the LOAD's rows say.
	reload := func(mw *mapWorld, f *FrontEnd, dressed bool, ext string) (*mapWorld, *FrontEnd) {
		t.Helper()
		store := SaveStore{Dir: t.TempDir()}
		save, _, _ := f.SaveSeams(store, OriginalStore{}, nil)
		name, err := save(true)
		if err != nil || !strings.HasSuffix(strings.ToLower(name), ext) {
			t.Fatalf("mission SAVE wrote %q: %v", name, err)
		}
		g := mk(dressed)
		_, _, load := g.SaveSeams(store, OriginalStore{}, nil)
		opener, town, err := load(localOriginalSaveToken(name))
		if err != nil || town {
			t.Fatalf("LOAD: town=%v err=%v", town, err)
		}
		if err := g.App("placed layers loaded").OpenMission(opener); err != nil {
			t.Fatal(err)
		}
		return g.live, g
	}
	// A SAVE made with the rows bare stays bare under rows that name the
	// thing, the hired ones' too.
	stayed, _ := reload(bare, plain, true, ".sav")
	for _, p := range people {
		if worn := stayed.world.Positions(p.id); len(worn) != 0 || entity(stayed.world, p.id).Load != entity(bare.world, p.id).Load {
			t.Fatalf("row %d got a thing out of a bare SAVE: %+v", p.row, worn)
		}
	}

	loaded, g := reload(mw, f, false, ".savx")
	for _, p := range people {
		was, now := entity(mw.world, p.id), entity(loaded.world, p.id)
		if !holds(loaded.world.Positions(p.id)) || now.Defence != was.Defence || now.Load != was.Load || now.Speed != was.Speed {
			t.Fatalf("row %d after the LOAD: %+v, defence %d load %d speed %d over %d %d %d", p.row,
				loaded.world.Positions(p.id), now.Defence, now.Load, now.Speed, was.Defence, was.Load, was.Speed)
		}
	}

	// Death: the enemy's gambeson lies with the rest of his things.
	enemy := people[0].id
	loaded.world.CheatKillPlayer(entity(loaded.world, enemy).Owner)
	fallen := func(w *sim.World) bool {
		return slices.ContainsFunc(w.Sacks(), func(s sim.Sack) bool {
			return slices.ContainsFunc(s.ItemInstances, func(i sim.ItemInstance) bool { return i.Code == code })
		})
	}
	for range 40000 {
		if _, ok := loaded.world.Entity(enemy); !ok {
			break
		}
		sim.Step(loaded.world, nil)
	}
	if _, ok := loaded.world.Entity(enemy); ok {
		t.Fatal("the body stayed")
	}
	if !fallen(loaded.world) || len(loaded.world.Positions(enemy)) != 0 {
		t.Fatal("the gambeson did not fall")
	}
	kept := []sim.Position{{Key: "gambeson", Slot: mw.world.Positions(enemy)[0].Slot, Item: mw.world.Positions(enemy)[0].Item}}
	if err := loaded.world.RestoreBodyPositions(enemy, kept); err != nil {
		t.Fatal(err)
	}
	// The gambesons of the townsman and of the hires are gone; rows that name
	// them do not bring them back.
	stripped := []sim.EntityID{people[1].id, people[3].id, people[4].id}
	for _, id := range stripped {
		if !loaded.world.SetPositions(id, nil) {
			t.Fatalf("actor %d kept his gambeson", id)
		}
	}
	again, _ := reload(loaded, g, true, ".savx")
	for _, id := range stripped {
		if worn := again.world.Positions(id); len(worn) != 0 {
			t.Fatalf("a row dressed stripped actor %d after the LOAD: %+v", id, worn)
		}
	}
	bodies := again.world.DeadBodies()
	at := slices.IndexFunc(bodies, func(b sim.DeadBody) bool { return b.ID == enemy })
	if at < 0 || !holds(bodies[at].Positions) {
		t.Fatalf("the removed body keeps %+v", bodies)
	}
	var joiner sim.World
	form, err := again.world.MarshalBinary()
	if err != nil || len(again.world.Positions(enemy)) != 0 {
		t.Fatalf("a removed actor still wears %+v: %v", again.world.Positions(enemy), err)
	}
	if err := joiner.UnmarshalBinary(form); err != nil || joiner.Hash() != again.world.Hash() {
		t.Fatalf("a joining player does not get the World: %v", err)
	}
}
