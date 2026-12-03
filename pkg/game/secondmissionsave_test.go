package game

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func secondMissionEventContent() secondMissionContent {
	c := secondBuildingCellMission()
	c.casters = append(c.casters,
		alm.Enchantment{
			Tag: 1, X: 20, Y: 20, A: 0,
			SpellRaw: 1 | 3<<16,
			Elements: []alm.EnchantmentElement{{Kind: 20, Low: 20}, {Kind: 20, Low: 20}},
		},
		alm.Enchantment{
			Tag: 2, X: 21, Y: 20, A: 0,
			SpellRaw: 2 | 4<<16,
			Elements: []alm.EnchantmentElement{{Kind: 21, Low: 20}, {Kind: 21, Low: 20}},
		},
		alm.Enchantment{
			Tag: 3, X: 24, Y: 24, A: 0,
			SpellRaw: 0x17 | 5<<16,
			Elements: []alm.EnchantmentElement{{Kind: 24, Low: 24}, {Kind: 25, Low: 25}},
		},
	)
	return c
}

func startSecondMissionFixture(t *testing.T, content secondMissionContent) (*FrontEnd, *ui.App, []byte) {
	t.Helper()
	f, app, screen, _ := secondBagFrontOf(t, nil, content)
	secondMageItems(f)
	secondBuildingCellTable(f)
	secondBagEnter(t, f, app, screen)
	raw := secondPageSave(t, f, app)
	return f, app, raw
}

func loadSecondMissionFixture(t *testing.T, content secondMissionContent, raw []byte) (*FrontEnd, *ui.App) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "game0001.sav"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	f := secondMissionFrontOf(t, content)
	secondMageItems(f)
	secondBuildingCellTable(f)
	app := f.App("second-mission")
	app.Layout(1024, 768)
	save, list, load := f.SaveSeams(SaveStore{Dir: dir}, OriginalStore{}, nil)
	app.SetSaveSeams(save, list, load)
	groundAppLoad(t, app, list, "game0001.sav")
	if f.live == nil {
		t.Fatal("records-only file did not LOAD")
	}
	return f, app
}

func editSecondRecordsOnly(t *testing.T, raw []byte, edit func(*sav.DocumentData)) []byte {
	t.Helper()
	doc, err := sav.DecodeDocumentData(withoutEngineDocument(t, raw))
	if err != nil {
		t.Fatalf("DecodeDocumentData: %v", err)
	}
	edit(&doc)
	if doc.World != nil && len(doc.World.Blocks) > 1 {
		byCell := make(map[uint16]sav.BlockRecord, len(doc.World.Blocks))
		for _, b := range doc.World.Blocks {
			byCell[b.Cell] = b
		}
		blocks := make([]sav.BlockRecord, 0, len(byCell))
		for _, b := range byCell {
			blocks = append(blocks, b)
		}
		slices.SortFunc(blocks, func(a, b sav.BlockRecord) int { return int(a.Cell) - int(b.Cell) })
		doc.World.Blocks = blocks
	}
	out, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatalf("EncodeDocumentData: %v", err)
	}
	return out
}

func appendSecondDocCell(doc *sav.DocumentData, cell sav.DocumentCellData, footGround, footAir uint32, event [6]byte, embeddedKey uint16) {
	rest := make([]byte, 16)
	binary.LittleEndian.PutUint32(rest[0:4], footGround)
	binary.LittleEndian.PutUint32(rest[4:8], footAir)
	copy(rest[8:14], event[:])
	binary.LittleEndian.PutUint16(rest[14:16], embeddedKey)
	doc.World.Cells = append(doc.World.Cells, cell)
	doc.World.CellRest = append(doc.World.CellRest, rest...)
}

func openSecondCellsByKey(t *testing.T, raw []byte) (map[uint16]sav.Cell, []uint16) {
	t.Helper()
	sf, err := sav.Open(raw)
	if err != nil {
		t.Fatalf("sav.Open: %v", err)
	}
	cells, present, err := sf.Cells()
	if err != nil || !present {
		t.Fatalf("Cells: present=%v err=%v", present, err)
	}
	byKey := make(map[uint16]sav.Cell, len(cells))
	order := make([]uint16, 0, len(cells))
	for _, c := range cells {
		byKey[c.Key] = c
		order = append(order, c.Key)
	}
	return byKey, order
}

func openSecondSession(t *testing.T, raw []byte) sav.SessionState {
	t.Helper()
	sf, err := sav.Open(raw)
	if err != nil {
		t.Fatalf("sav.Open: %v", err)
	}
	s, err := sf.SessionState()
	if err != nil {
		t.Fatalf("SessionState: %v", err)
	}
	return s
}

func openSecondBlocks(t *testing.T, raw []byte) map[uint16]sav.BlockRecord {
	t.Helper()
	sf, err := sav.Open(raw)
	if err != nil {
		t.Fatalf("sav.Open: %v", err)
	}
	out := make(map[uint16]sav.BlockRecord, len(sf.World.Blocks))
	for _, b := range sf.World.Blocks {
		out[b.Cell] = b
	}
	return out
}

func TestSecondMissionSaveTimerPreservesAndAdvancesOnTurn(t *testing.T) {
	content := secondBuildingCellMission()
	_, _, freshRaw := startSecondMissionFixture(t, content)
	freshHead := openSecondSession(t, freshRaw).RawHead
	if got := binary.LittleEndian.Uint64(freshHead[16:24]); got != 10000000 {
		t.Fatalf("fresh timer freq = %d, want 10000000", got)
	}
	if got := binary.LittleEndian.Uint32(freshHead[32:36]); got != 10000 {
		t.Fatalf("fresh timer div = %d, want 10000", got)
	}

	var wantHead [48]byte
	binary.LittleEndian.PutUint64(wantHead[0:8], 1000)
	binary.LittleEndian.PutUint64(wantHead[8:16], 2500)
	binary.LittleEndian.PutUint64(wantHead[16:24], 3579545)
	binary.LittleEndian.PutUint32(wantHead[24:28], 1500)
	binary.LittleEndian.PutUint32(wantHead[28:32], 0)
	binary.LittleEndian.PutUint32(wantHead[32:36], 3579)
	binary.LittleEndian.PutUint64(wantHead[40:48], 0x1122334455667788)

	edited := editSecondRecordsOnly(t, freshRaw, func(doc *sav.DocumentData) {
		doc.World.Session.Raw08 = wantHead
	})
	loaded, loadedApp := loadSecondMissionFixture(t, content, edited)
	resaved := secondPageSave(t, loaded, loadedApp)
	if got := openSecondSession(t, resaved).RawHead; got != wantHead {
		t.Fatalf("immediate resave timer = %x, want %x", got, wantHead)
	}
	for range 16 {
		sim.Step(loaded.live.world, nil)
	}
	afterTurn := openSecondSession(t, secondPageSave(t, loaded, loadedApp)).RawHead
	start := binary.LittleEndian.Uint64(afterTurn[0:8])
	stop := binary.LittleEndian.Uint64(afterTurn[8:16])
	freq := binary.LittleEndian.Uint64(afterTurn[16:24])
	ticks := binary.LittleEndian.Uint32(afterTurn[24:28])
	ms := binary.LittleEndian.Uint32(afterTurn[28:32])
	div := binary.LittleEndian.Uint32(afterTurn[32:36])
	extra := binary.LittleEndian.Uint64(afterTurn[40:48])
	if freq != 3579545 || div != 3579 || extra != 0x1122334455667788 {
		t.Fatalf("turn timer freq/div/extra = %d/%d/%#x, want 3579545/3579/0x1122334455667788", freq, div, extra)
	}
	if start <= 2500 || stop <= start || ticks != uint32(stop-start) || ms != ticks/div {
		t.Fatalf("turn timer start=%d stop=%d ticks=%d ms=%d div=%d", start, stop, ticks, ms, div)
	}
}

func TestSecondMissionSaveDiplomacyOwnerRetainedAndFreshNonzero(t *testing.T) {
	content := secondBuildingCellMission()
	_, _, freshRaw := startSecondMissionFixture(t, content)
	if got := openSecondSession(t, freshRaw).DiplomacyOwner; got == 0 {
		t.Fatal("fresh second-game mission SAVE wrote zero diplomacy owner")
	}
	const wantOwner uint32 = 0x04a1b2c3
	edited := editSecondRecordsOnly(t, freshRaw, func(doc *sav.DocumentData) {
		binary.LittleEndian.PutUint32(doc.World.Session.DiplomacyHeader[4:8], wantOwner)
	})
	loaded, loadedApp := loadSecondMissionFixture(t, content, edited)
	resaved := secondPageSave(t, loaded, loadedApp)
	if got := openSecondSession(t, resaved).DiplomacyOwner; got != wantOwner {
		t.Fatalf("resaved diplomacy owner = %#x, want %#x", got, wantOwner)
	}
}

func TestSecondMissionSaveSessionFlagsRoundTrip(t *testing.T) {
	content := secondBuildingCellMission()
	_, _, freshRaw := startSecondMissionFixture(t, content)
	edited := editSecondRecordsOnly(t, freshRaw, func(doc *sav.DocumentData) {
		doc.World.Session.FlagA48 = 1
		doc.World.Session.FlagA49 = 1
	})
	loaded, loadedApp := loadSecondMissionFixture(t, content, edited)
	resaved := secondPageSave(t, loaded, loadedApp)
	s := openSecondSession(t, resaved)
	if s.FlagA48 != 1 || s.FlagA49 != 1 {
		t.Fatalf("resaved flags = (%d, %d), want (1, 1)", s.FlagA48, s.FlagA49)
	}
}

func TestSecondMissionSaveSessionCounterIndependentOfReg999(t *testing.T) {
	content := secondBuildingCellMission()
	_, _, freshRaw := startSecondMissionFixture(t, content)
	edited := editSecondRecordsOnly(t, freshRaw, func(doc *sav.DocumentData) {
		doc.World.Session.ValueA4C = 9
		doc.World.SessionResults[999-100] = 141
	})
	loaded, loadedApp := loadSecondMissionFixture(t, content, edited)
	resaved := secondPageSave(t, loaded, loadedApp)
	s := openSecondSession(t, resaved)
	if s.ValueA4C != 9 || s.WideRegisters[999-100] != 141 {
		t.Fatalf("immediate resave counter=%d reg999=%d, want 9 and 141", s.ValueA4C, s.WideRegisters[999-100])
	}
	for range 16 {
		sim.Step(loaded.live.world, nil)
	}
	s2 := openSecondSession(t, secondPageSave(t, loaded, loadedApp))
	if s2.ValueA4C != 10 || s2.WideRegisters[999-100] != 142 {
		t.Fatalf("after one turn counter=%d reg999=%d, want 10 and 142", s2.ValueA4C, s2.WideRegisters[999-100])
	}
}

func TestSecondMissionSaveSessionOutcomeMidRoundTrips(t *testing.T) {
	content := secondBuildingCellMission()
	_, _, freshRaw := startSecondMissionFixture(t, content)
	edited := editSecondRecordsOnly(t, freshRaw, func(doc *sav.DocumentData) {
		doc.World.Session.ValueB3B0 = 4
	})
	loaded, loadedApp := loadSecondMissionFixture(t, content, edited)
	resaved := secondPageSave(t, loaded, loadedApp)
	if got := openSecondSession(t, resaved).ValueB3B0; got != 4 {
		t.Fatalf("resaved outcome middle word = %d, want 4", got)
	}
}

func TestSecondMissionSaveKeyListPlanesWithoutEffects(t *testing.T) {
	content := secondBuildingCellMission()
	_, _, freshRaw := startSecondMissionFixture(t, content)
	const nonEntryCell uint16 = 0x0c0c
	const entryCell uint16 = 0x0e0e
	edited := editSecondRecordsOnly(t, freshRaw, func(doc *sav.DocumentData) {
		doc.World.Effects = nil
		appendSecondDocCell(doc, sav.DocumentCellData{Cell: entryCell, Cost: 8, Static: 0}, 0, 0, [6]byte{}, entryCell)
		doc.World.Blocks = append(doc.World.Blocks,
			sav.BlockRecord{Cell: nonEntryCell, Static: 0x05, Dyn: 0x15},
			sav.BlockRecord{Cell: entryCell, Static: 0x20, Dyn: 0x30},
		)
	})
	loaded, loadedApp := loadSecondMissionFixture(t, content, edited)
	planes, present := loaded.live.world.SavedCellPlanes()
	if !present || planes.Static[nonEntryCell] != 0x05 || planes.Dynamic[nonEntryCell] != 0x15 ||
		planes.Static[entryCell] != 0x20 || planes.Dynamic[entryCell] != 0x30 {
		t.Fatalf("loaded planes present=%v nonEntry=%#x/%#x entry=%#x/%#x",
			present, planes.Static[nonEntryCell], planes.Dynamic[nonEntryCell], planes.Static[entryCell], planes.Dynamic[entryCell])
	}
	blocks := openSecondBlocks(t, secondPageSave(t, loaded, loadedApp))
	if b := blocks[nonEntryCell]; b.Static != 0x05 || b.Dyn != 0x15 {
		t.Fatalf("resaved non-entry block = %+v, want static 0x05 dyn 0x15", b)
	}
	if b := blocks[entryCell]; b.Static != 0x20 || b.Dyn != 0x30 {
		t.Fatalf("resaved entry block = %+v, want static 0x20 dyn 0x30", b)
	}
}

func TestSecondMissionSaveUnresolvedBuildingKeySurvives(t *testing.T) {
	content := secondBuildingCellMission()
	_, _, freshRaw := startSecondMissionFixture(t, content)
	const cellKey uint16 = 0x0f0f
	const missingBuilding uint32 = 0x0badbeef
	edited := editSecondRecordsOnly(t, freshRaw, func(doc *sav.DocumentData) {
		appendSecondDocCell(doc, sav.DocumentCellData{Cell: cellKey, Cost: 8, Static: 5, Building: missingBuilding}, 0, 0, [6]byte{}, cellKey)
		doc.World.Blocks = append(doc.World.Blocks, sav.BlockRecord{Cell: cellKey, Static: 0x25, Dyn: 0x25})
	})
	loaded, loadedApp := loadSecondMissionFixture(t, content, edited)
	resaved := secondPageSave(t, loaded, loadedApp)
	cells, _ := openSecondCellsByKey(t, resaved)
	if got := cells[cellKey].Building; got != missingBuilding {
		t.Fatalf("resaved unresolved building key = %#x, want %#x", got, missingBuilding)
	}
}

func TestSecondMissionSaveIndependentFootprintsAndFootprintOnlyCells(t *testing.T) {
	content := secondBuildingCellMission()
	_, _, freshRaw := startSecondMissionFixture(t, content)
	const groundOnly uint16 = 0x1010
	const airOnly uint16 = 0x1011
	const occupantOnly uint16 = 0x1012
	edited := editSecondRecordsOnly(t, freshRaw, func(doc *sav.DocumentData) {
		appendSecondDocCell(doc, sav.DocumentCellData{Cell: groundOnly, Cost: 8}, 0x55aa1122, 0, [6]byte{}, groundOnly)
		appendSecondDocCell(doc, sav.DocumentCellData{Cell: airOnly, Cost: 8}, 0, 0x55aa3344, [6]byte{}, airOnly)
		appendSecondDocCell(doc, sav.DocumentCellData{Cell: occupantOnly, Cost: 8, GroundActor: 0x55aa5566}, 0, 0, [6]byte{}, occupantOnly)
		doc.World.Blocks = append(doc.World.Blocks,
			sav.BlockRecord{Cell: groundOnly, Static: 0x20, Dyn: 0x60},
			sav.BlockRecord{Cell: airOnly, Static: 0x20, Dyn: 0xa0},
			sav.BlockRecord{Cell: occupantOnly, Static: 0x20, Dyn: 0x20},
		)
	})
	loaded, loadedApp := loadSecondMissionFixture(t, content, edited)
	resaved := secondPageSave(t, loaded, loadedApp)
	cells, _ := openSecondCellsByKey(t, resaved)
	if c := cells[groundOnly]; c.Ground != 0 || c.Air != 0 || c.FootGround != 0x55aa1122 || c.FootAir != 0 {
		t.Fatalf("ground-footprint-only cell = %+v", c)
	}
	if c := cells[airOnly]; c.Ground != 0 || c.Air != 0 || c.FootGround != 0 || c.FootAir != 0x55aa3344 {
		t.Fatalf("air-footprint-only cell = %+v", c)
	}
	if c := cells[occupantOnly]; c.Ground != 0x55aa5566 || c.FootGround != 0 || c.FootAir != 0 {
		t.Fatalf("occupant-only cell = %+v", c)
	}
}

func TestSecondMissionSaveDynamicBlockingBitsFollowFootprintsAndLoadedPlanes(t *testing.T) {
	content := secondBuildingCellMission()
	_, _, freshRaw := startSecondMissionFixture(t, content)
	const groundOnly uint16 = 0x1010
	const airOnly uint16 = 0x1011
	const occupantOnly uint16 = 0x1012
	edited := editSecondRecordsOnly(t, freshRaw, func(doc *sav.DocumentData) {
		appendSecondDocCell(doc, sav.DocumentCellData{Cell: groundOnly, Cost: 8}, 0x55aa1122, 0, [6]byte{}, groundOnly)
		appendSecondDocCell(doc, sav.DocumentCellData{Cell: airOnly, Cost: 8}, 0, 0x55aa3344, [6]byte{}, airOnly)
		appendSecondDocCell(doc, sav.DocumentCellData{Cell: occupantOnly, Cost: 8, GroundActor: 0x55aa5566}, 0, 0, [6]byte{}, occupantOnly)
		doc.World.Blocks = append(doc.World.Blocks,
			sav.BlockRecord{Cell: groundOnly, Static: 0x20, Dyn: 0x60},
			sav.BlockRecord{Cell: airOnly, Static: 0x20, Dyn: 0xa0},
			sav.BlockRecord{Cell: occupantOnly, Static: 0x20, Dyn: 0x20},
		)
	})
	loaded, loadedApp := loadSecondMissionFixture(t, content, edited)
	blocks := openSecondBlocks(t, secondPageSave(t, loaded, loadedApp))
	if b := blocks[occupantOnly]; b.Static != 0x20 || b.Dyn != 0x20 {
		t.Fatalf("occupant-only block = %+v, want static 0x20 dyn 0x20 (no 0x40)", b)
	}
	if b := blocks[groundOnly]; b.Static != 0x20 || b.Dyn != 0x60 {
		t.Fatalf("ground-footprint-only block = %+v, want static 0x20 dyn 0x60", b)
	}
	if b := blocks[airOnly]; b.Static != 0x20 || b.Dyn != 0xa0 {
		t.Fatalf("air-footprint-only block = %+v, want static 0x20 dyn 0xa0", b)
	}
}

func TestSecondMissionSaveCellEventOperationOverridesALMIncludingZero(t *testing.T) {
	content := secondMissionEventContent()
	_, _, freshRaw := startSecondMissionFixture(t, content)
	const clearedCell uint16 = 20<<8 | 20
	const replacedCell uint16 = 20<<8 | 21
	edited := editSecondRecordsOnly(t, freshRaw, func(doc *sav.DocumentData) {
		for i, c := range doc.World.Cells {
			off := i * 16
			switch c.Cell {
			case clearedCell:
				copy(doc.World.CellRest[off+8:off+14], []byte{0, 0, 0, 0, 0, 0})
			case replacedCell:
				copy(doc.World.CellRest[off+8:off+14], []byte{9, 11, 2, 3, 4, 5})
			}
		}
	})
	loaded, loadedApp := loadSecondMissionFixture(t, content, edited)
	resaved := secondPageSave(t, loaded, loadedApp)
	cells, _ := openSecondCellsByKey(t, resaved)
	if got := cells[clearedCell].Trigger; got != ([6]byte{}) {
		t.Fatalf("cleared ALM event = %v, want all zero", got)
	}
	if got := cells[replacedCell].Trigger; got != ([6]byte{9, 11, 2, 3, 4, 5}) {
		t.Fatalf("replaced ALM event = %v, want [9 11 2 3 4 5]", got)
	}
}

func TestSecondMissionSaveCellEventPowerOverridesALM(t *testing.T) {
	content := secondMissionEventContent()
	_, _, freshRaw := startSecondMissionFixture(t, content)
	const cellKey uint16 = 20<<8 | 20
	edited := editSecondRecordsOnly(t, freshRaw, func(doc *sav.DocumentData) {
		for i, c := range doc.World.Cells {
			if c.Cell == cellKey {
				doc.World.CellRest[i*16+9] = 77
			}
		}
	})
	loaded, loadedApp := loadSecondMissionFixture(t, content, edited)
	cells, _ := openSecondCellsByKey(t, secondPageSave(t, loaded, loadedApp))
	if got := cells[cellKey].Trigger[1]; got != 77 {
		t.Fatalf("saved event power = %d, want 77", got)
	}
}

func TestSecondMissionSaveCellEventSourceXYOverridesALM(t *testing.T) {
	content := secondMissionEventContent()
	_, _, freshRaw := startSecondMissionFixture(t, content)
	const cellKey uint16 = 20<<8 | 20
	edited := editSecondRecordsOnly(t, freshRaw, func(doc *sav.DocumentData) {
		for i, c := range doc.World.Cells {
			if c.Cell == cellKey {
				doc.World.CellRest[i*16+10] = 13
				doc.World.CellRest[i*16+11] = 19
			}
		}
	})
	loaded, loadedApp := loadSecondMissionFixture(t, content, edited)
	cells, _ := openSecondCellsByKey(t, secondPageSave(t, loaded, loadedApp))
	if got := cells[cellKey].Trigger; got[2] != 13 || got[3] != 19 {
		t.Fatalf("saved event source = (%d,%d), want (13,19)", got[2], got[3])
	}
}

func TestSecondMissionSaveCellEventDestinationXYOverridesALMAndTeleports(t *testing.T) {
	content := secondMissionEventContent()
	_, _, freshRaw := startSecondMissionFixture(t, content)
	const cellKey uint16 = 24<<8 | 24
	edited := editSecondRecordsOnly(t, freshRaw, func(doc *sav.DocumentData) {
		for i, c := range doc.World.Cells {
			if c.Cell == cellKey {
				doc.World.CellRest[i*16+12] = 28
				doc.World.CellRest[i*16+13] = 29
			}
		}
	})
	loaded, loadedApp := loadSecondMissionFixture(t, content, edited)
	cells, _ := openSecondCellsByKey(t, secondPageSave(t, loaded, loadedApp))
	if got := cells[cellKey].Trigger; got[0] != 0x17 || got[4] != 28 || got[5] != 29 {
		t.Fatalf("saved teleport event = %v, want op 0x17 dst (28,29)", got)
	}
	var hero sim.Entity
	for _, e := range loaded.live.world.Entities() {
		if e.Owner == sim.SelfSlot {
			hero = e
			break
		}
	}
	if hero.ID == 0 {
		t.Fatal("missing player hero")
	}
	if err := loaded.live.world.HeadlessPlace(hero.ID, 23, 24); err != nil {
		t.Fatal(err)
	}
	sim.Step(loaded.live.world, []sim.Command{sim.MoveTo(hero.ID, sim.CellPoint{X: 24, Y: 24})})
	for range 64 {
		sim.Step(loaded.live.world, nil)
		cur, _ := loaded.live.world.Entity(hero.ID)
		if cur.X == 28 && cur.Y == 29 {
			return
		}
	}
	cur, _ := loaded.live.world.Entity(hero.ID)
	t.Fatalf("hero %d (owner %d) after entering saved teleport cell = (%d,%d), want (28,29)", cur.ID, cur.Owner, cur.X, cur.Y)
}

func TestSecondMissionSaveUnequalEmbeddedKeySurvives(t *testing.T) {
	content := secondBuildingCellMission()
	_, _, freshRaw := startSecondMissionFixture(t, content)
	const extKey uint16 = 0x1213
	const embKey uint16 = 0x9988
	edited := editSecondRecordsOnly(t, freshRaw, func(doc *sav.DocumentData) {
		appendSecondDocCell(doc, sav.DocumentCellData{Cell: extKey, Cost: 8}, 0, 0, [6]byte{}, embKey)
		doc.World.Blocks = append(doc.World.Blocks, sav.BlockRecord{Cell: extKey, Static: 0x20, Dyn: 0x20})
	})
	loaded, loadedApp := loadSecondMissionFixture(t, content, edited)
	cells, _ := openSecondCellsByKey(t, secondPageSave(t, loaded, loadedApp))
	if got := cells[extKey].EmbeddedKey; got != embKey {
		t.Fatalf("resaved embedded key for %#04x = %#04x, want %#04x", extKey, got, embKey)
	}
}

func TestSecondMissionSaveBucketChainOrderFollowsHeadInsertion(t *testing.T) {
	content := secondBuildingCellMission()
	f, app, _ := startSecondMissionFixture(t, content)
	// Same bucket (key>>4)%100: (0x1005>>4)%100 == 56 == (0x1002>>4)%100.
	const kHigh uint16 = 0x1005
	const kLow uint16 = 0x1002
	if (kHigh>>4)%100 != (kLow>>4)%100 {
		t.Fatal("keys must share a bucket")
	}
	prog, err := sim.NewROM2Script(nil, []sim.ScriptInstant{
		{Op: sim.ScriptInstantCellTail, Args: [10]int32{1, 5, int32(kHigh & 0xff), int32(kHigh >> 8)}},
		{Op: sim.ScriptInstantCellTail, Args: [10]int32{1, 6, int32(kLow & 0xff), int32(kLow >> 8)}},
		{Op: sim.ScriptInstantCellTail, Args: [10]int32{1, 7, int32(kHigh & 0xff), int32(kHigh >> 8)}},
	}, []sim.ScriptTrigger{{Once: true, Instants: [4]int32{0, 1, 2, sim.ScriptNone}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.live.world.RestoreScriptProgram(prog); err != nil {
		t.Fatal(err)
	}
	for range 16 {
		sim.Step(f.live.world, nil)
	}
	raw := secondPageSave(t, f, app)
	_, order := openSecondCellsByKey(t, raw)
	posHigh, posLow := -1, -1
	for i, k := range order {
		if k == kHigh {
			posHigh = i
		}
		if k == kLow {
			posLow = i
		}
	}
	if posHigh < 0 || posLow < 0 || posLow >= posHigh {
		t.Fatalf("bucket order: kLow@%d kHigh@%d, want kLow before kHigh (head insertion)", posLow, posHigh)
	}
}

func TestSecondMissionRecordsOnlyRoundTripAllRowsAndFirstGameUnchanged(t *testing.T) {
	content := secondMissionEventContent()
	_, _, freshRaw := startSecondMissionFixture(t, content)

	var wantHead [48]byte
	binary.LittleEndian.PutUint64(wantHead[0:8], 4000)
	binary.LittleEndian.PutUint64(wantHead[8:16], 5500)
	binary.LittleEndian.PutUint64(wantHead[16:24], 3579545)
	binary.LittleEndian.PutUint32(wantHead[24:28], 1500)
	binary.LittleEndian.PutUint32(wantHead[28:32], 0)
	binary.LittleEndian.PutUint32(wantHead[32:36], 3579)
	binary.LittleEndian.PutUint64(wantHead[40:48], 0xfeedfacecafebeef)

	const (
		wantOwner       uint32 = 0x05123456
		nonEntryCell    uint16 = 0x0c0c
		missingBldgCell uint16 = 0x0f0f
		missingBuilding uint32 = 0x0badbeef
		groundOnlyCell  uint16 = 0x1010
		airOnlyCell     uint16 = 0x1011
		occOnlyCell     uint16 = 0x1012
		clearedEvtCell  uint16 = 20<<8 | 20
		replacedEvtCell uint16 = 20<<8 | 21
		teleportEvtCell uint16 = 24<<8 | 24
		unequalExtCell  uint16 = 0x1213
		unequalEmbKey   uint16 = 0x9988
		bucketHigh      uint16 = 0x1005
		bucketLow       uint16 = 0x1002
	)

	edited := editSecondRecordsOnly(t, freshRaw, func(doc *sav.DocumentData) {
		doc.World.Session.Raw08 = wantHead
		binary.LittleEndian.PutUint32(doc.World.Session.DiplomacyHeader[4:8], wantOwner)
		doc.World.Session.FlagA48 = 1
		doc.World.Session.FlagA49 = 1
		doc.World.Session.ValueA4C = 9
		doc.World.SessionResults[999-100] = 141
		doc.World.Session.ValueB3B0 = 4
		doc.World.Effects = nil
		for i, c := range doc.World.Cells {
			off := i * 16
			switch c.Cell {
			case clearedEvtCell:
				copy(doc.World.CellRest[off+8:off+14], []byte{0, 0, 0, 0, 0, 0})
			case replacedEvtCell:
				copy(doc.World.CellRest[off+8:off+14], []byte{9, 77, 13, 19, 4, 5})
			case teleportEvtCell:
				copy(doc.World.CellRest[off+8:off+14], []byte{0x17, 5, 24, 24, 28, 29})
			}
		}
		appendSecondDocCell(doc, sav.DocumentCellData{Cell: missingBldgCell, Cost: 8, Static: 5, Building: missingBuilding}, 0, 0, [6]byte{}, missingBldgCell)
		appendSecondDocCell(doc, sav.DocumentCellData{Cell: groundOnlyCell, Cost: 8}, 0x55aa1122, 0, [6]byte{}, groundOnlyCell)
		appendSecondDocCell(doc, sav.DocumentCellData{Cell: airOnlyCell, Cost: 8}, 0, 0x55aa3344, [6]byte{}, airOnlyCell)
		appendSecondDocCell(doc, sav.DocumentCellData{Cell: occOnlyCell, Cost: 8, GroundActor: 0x55aa5566}, 0, 0, [6]byte{}, occOnlyCell)
		appendSecondDocCell(doc, sav.DocumentCellData{Cell: unequalExtCell, Cost: 8}, 0, 0, [6]byte{}, unequalEmbKey)
		// Same bucket: bucketHigh inserted before bucketLow -> SetAt puts bucketLow at head.
		appendSecondDocCell(doc, sav.DocumentCellData{Cell: bucketHigh, Cost: 8}, 0, 0, [6]byte{}, bucketHigh)
		appendSecondDocCell(doc, sav.DocumentCellData{Cell: bucketLow, Cost: 8}, 0, 0, [6]byte{}, bucketLow)
		doc.World.Blocks = append(doc.World.Blocks,
			sav.BlockRecord{Cell: nonEntryCell, Static: 0x05, Dyn: 0x15},
			sav.BlockRecord{Cell: missingBldgCell, Static: 0x25, Dyn: 0x25},
			sav.BlockRecord{Cell: groundOnlyCell, Static: 0x20, Dyn: 0x60},
			sav.BlockRecord{Cell: airOnlyCell, Static: 0x20, Dyn: 0xa0},
			sav.BlockRecord{Cell: occOnlyCell, Static: 0x20, Dyn: 0x20},
			sav.BlockRecord{Cell: unequalExtCell, Static: 0x20, Dyn: 0x20},
			sav.BlockRecord{Cell: bucketHigh, Static: 0x20, Dyn: 0x20},
			sav.BlockRecord{Cell: bucketLow, Static: 0x20, Dyn: 0x20},
		)
	})

	loaded, loadedApp := loadSecondMissionFixture(t, content, edited)
	resaved := secondPageSave(t, loaded, loadedApp)

	sess := openSecondSession(t, resaved)
	if sess.RawHead != wantHead {
		t.Errorf("timer: got %x want %x", sess.RawHead, wantHead)
	}
	if sess.DiplomacyOwner != wantOwner {
		t.Errorf("diplomacy owner: got %#x want %#x", sess.DiplomacyOwner, wantOwner)
	}
	if sess.FlagA48 != 1 || sess.FlagA49 != 1 {
		t.Errorf("flags: got (%d,%d) want (1,1)", sess.FlagA48, sess.FlagA49)
	}
	if sess.ValueA4C != 9 || sess.WideRegisters[999-100] != 141 {
		t.Errorf("counter/reg999: got %d/%d want 9/141", sess.ValueA4C, sess.WideRegisters[999-100])
	}
	if sess.ValueB3B0 != 4 {
		t.Errorf("outcome mid: got %d want 4", sess.ValueB3B0)
	}

	blocks := openSecondBlocks(t, resaved)
	if b := blocks[nonEntryCell]; b.Static != 0x05 || b.Dyn != 0x15 {
		t.Errorf("non-entry plane delta: %+v", b)
	}
	if b := blocks[groundOnlyCell]; b.Static != 0x20 || b.Dyn != 0x60 {
		t.Errorf("ground-only block: %+v", b)
	}
	if b := blocks[airOnlyCell]; b.Static != 0x20 || b.Dyn != 0xa0 {
		t.Errorf("air-only block: %+v", b)
	}
	if b := blocks[occOnlyCell]; b.Static != 0x20 || b.Dyn != 0x20 {
		t.Errorf("occupant-only block: %+v", b)
	}

	cells, order := openSecondCellsByKey(t, resaved)
	if cells[missingBldgCell].Building != missingBuilding {
		t.Errorf("unresolved building: got %#x want %#x", cells[missingBldgCell].Building, missingBuilding)
	}
	if c := cells[groundOnlyCell]; c.Ground != 0 || c.FootGround != 0x55aa1122 {
		t.Errorf("ground-only cell: %+v", c)
	}
	if c := cells[airOnlyCell]; c.Air != 0 || c.FootAir != 0x55aa3344 {
		t.Errorf("air-only cell: %+v", c)
	}
	if c := cells[occOnlyCell]; c.Ground != 0x55aa5566 || c.FootGround != 0 {
		t.Errorf("occupant-only cell: %+v", c)
	}
	if cells[clearedEvtCell].Trigger != ([6]byte{}) {
		t.Errorf("cleared event: %v", cells[clearedEvtCell].Trigger)
	}
	if cells[replacedEvtCell].Trigger != ([6]byte{9, 77, 13, 19, 4, 5}) {
		t.Errorf("replaced event: %v", cells[replacedEvtCell].Trigger)
	}
	if cells[teleportEvtCell].Trigger != ([6]byte{0x17, 5, 24, 24, 28, 29}) {
		t.Errorf("teleport event: %v", cells[teleportEvtCell].Trigger)
	}
	if cells[unequalExtCell].EmbeddedKey != unequalEmbKey {
		t.Errorf("embedded key: got %#04x want %#04x", cells[unequalExtCell].EmbeddedKey, unequalEmbKey)
	}
	posHigh, posLow := -1, -1
	for i, k := range order {
		if k == bucketHigh {
			posHigh = i
		}
		if k == bucketLow {
			posLow = i
		}
	}
	if posHigh < 0 || posLow < 0 || posLow >= posHigh {
		t.Errorf("bucket order: low@%d high@%d, want low before high", posLow, posHigh)
	}

	reloaded, reloadedApp := loadSecondMissionFixture(t, content, resaved)
	resaved2 := secondPageSave(t, reloaded, reloadedApp)
	reloaded2, _ := loadSecondMissionFixture(t, content, resaved2)
	if got, want := reloaded2.live.world.Hash(), reloaded.live.world.Hash(); got != want {
		t.Fatalf("engine-document cold reload hash = %x, want %x", got, want)
	}
	formA, err := reloaded.live.world.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	formB, err := reloaded2.live.world.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(formA, formB) {
		t.Fatal("engine-document cold reload changed canonical World bytes")
	}
	sess2 := openSecondSession(t, resaved2)
	if sess2.RawHead != wantHead || sess2.DiplomacyOwner != wantOwner || sess2.FlagA48 != 1 || sess2.FlagA49 != 1 ||
		sess2.ValueA4C != 9 || sess2.WideRegisters[999-100] != 141 || sess2.ValueB3B0 != 4 {
		t.Fatalf("second resave session moved: %+v", sess2)
	}
	cells2, _ := openSecondCellsByKey(t, resaved2)
	if cells2[missingBldgCell].Building != missingBuilding || cells2[groundOnlyCell].FootGround != 0x55aa1122 ||
		cells2[airOnlyCell].FootAir != 0x55aa3344 || cells2[occOnlyCell].FootGround != 0 ||
		cells2[clearedEvtCell].Trigger != ([6]byte{}) || cells2[replacedEvtCell].Trigger != ([6]byte{9, 77, 13, 19, 4, 5}) ||
		cells2[teleportEvtCell].Trigger != ([6]byte{0x17, 5, 24, 24, 28, 29}) || cells2[unequalExtCell].EmbeddedKey != unequalEmbKey {
		t.Fatal("second resave lost cell fields")
	}
}
