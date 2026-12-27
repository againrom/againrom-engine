package game

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// onlyCharacter is the one file of dir, which is called name.
func onlyCharacter(t *testing.T, dir, name string) []byte {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != name {
		t.Fatalf("the folder holds %v, %v; want %s alone", entries, err, name)
	}
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// extendedPair starts one network map on two engines whose characters are doc,
// and answers what each stored as he left it.
func extendedPair(t *testing.T, c sessionCase, doc []byte, wantGold int64) [2][]byte {
	t.Helper()
	c.record = func(*testing.T) []byte { return doc }
	var fronts [2]*FrontEnd
	var dirs [2]string
	var games [2]ui.NetGame
	address := "127.0.0.1:0"
	for i := range fronts {
		fronts[i], _, dirs[i] = sessionApp(t, c)
		file := sessionFile{store: CharacterStore{Dir: filepath.Dir(dirs[i]), Now: sessionNow}, row: fronts[i].files().characters, name: c.file}
		var err error
		if i == 0 {
			games[i], err = fronts[i].hostGame(file, c.mapAt, address)
		} else {
			games[i], err = fronts[i].joinGame(file, address)
		}
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			host := games[0].(*netGame)
			host.self.Name, address = sessionHostName, host.listener.Addr().String()
		}
	}
	var open [2]ui.MapOpener
	for deadline := time.Now().Add(10 * time.Second); open[0] == nil || open[1] == nil; time.Sleep(time.Millisecond) {
		for i, g := range games {
			l := g.Lobby()
			if l.Refused != "" || time.Now().After(deadline) {
				t.Fatalf("engine %d did not start: %q", i, l.Refused)
			}
			if open[i] = l.Open; i == 0 && l.Ready && len(l.Players) > 1 {
				g.Start()
			}
		}
	}
	var leave [2]ui.MapAdvance
	for i := range open {
		_, _, _, _, _, advance, _, _, _, _, err := open[i]()
		if err != nil {
			t.Fatal(err)
		}
		leave[i] = advance
	}
	a, b := fronts[0].live, fronts[1].live
	if a.world.Hash() != b.world.Hash() || len(a.mission.ids) != 2 {
		t.Fatalf("the two engines start with %d heroes and the hashes %x and %x", len(a.mission.ids), a.world.Hash(), b.world.Hash())
	}
	for _, id := range a.mission.ids {
		if wantGold != 0 {
			e, ok := a.world.Entity(id)
			if !ok || a.world.Balance(e.Owner) != wantGold || b.world.Balance(e.Owner) != wantGold {
				t.Fatalf("hero %d entered with %d and %d gold", id, a.world.Balance(e.Owner), b.world.Balance(e.Owner))
			}
		} else if worn, _ := a.world.EquippedItems(id); !worn[0].CastsOnStruck() {
			t.Fatalf("hero %d holds %+v on the network map", id, worn[0])
		}
	}
	var out [2][]byte
	for i := range leave {
		if _, line, _ := leave[i](ui.NoticeLeave); line != "" {
			t.Fatalf("engine %d stored its hero with %q", i, line)
		}
		out[i] = onlyCharacter(t, dirs[i], c.file)
	}
	return out
}

// A hero who fits the original's file has that file. With a weapon that
// poisons and an effect past a byte he has the extended one in its place, and
// a new process and both engines of two network sessions build him whole from
// it. So is a statistic past a byte and a mod's item, which another mod set
// reads where it adds the same keys and refuses else. A hero who fits again has the original's file back; a
// failed write and a name another file holds lose nothing.
func TestACharacterPastHisFileIsKeptWhole(t *testing.T) {
	for payload, ok := range map[string]bool{
		`{"Version":1,"Roster":[{}]}`:                         true,
		`{"Version":1,"Roster":[{},{}]}`:                      false,
		`{"Version":1,"Roster":[{}],"Roster":[{}]}`:           false,
		`{"Version":1,"Roster":[{}],"DepartedBodies":[{}]}`:   false,
		`{"Version":1,"Roster":[{}],"departedbodies":[{}]}`:   false,
		`{"Version":1,"Roster":[{}],"Objects":[{}]}`:          false,
		`{"Roster":[[` + strings.Repeat("0,", 1<<18) + `0]]}`: false,
	} {
		if err := checkHeroPayload([]byte(payload)); (err == nil) != ok {
			t.Fatalf("a supplement of %d bytes, %.60s, is checked with %v", len(payload), payload, err)
		}
	}
	for i, c := range sessionEndCases() {
		t.Run(c.name, func(t *testing.T) {
			f, app, dir := sessionApp(t, c)
			sessionKey(t, app, "enter", "enter", "enter", "enter", "enter")
			sessionGain(t, f)
			sessionEnd(t, f, app, "leave")
			plain := onlyCharacter(t, dir, c.file)
			if isExtendedCharacter(plain) {
				t.Fatal("a hero who fits is stored in the extended form")
			}

			app.OpenCharacters()
			sessionKey(t, app, "enter", "enter", "enter", "enter", "enter")
			hero := secondMissionActor(t, f.live.world).ID
			bane := mapload.ItemInstanceFromCode(eqSwordCode, f.Table)
			bane.Effects = []sim.ItemEffect{{Kind: shopstock.CastKind, Operand: shopstock.PackCast(shopstock.CastOnStruck([]uint16{8, 6}[i]), 40)}}
			charm := mapload.ItemInstanceFromCode(eqSwordCode, f.Table)
			charm.Effects = []sim.ItemEffect{{Kind: 2, Operand: 300}}
			for _, item := range []sim.ItemInstance{bane, charm} {
				if !f.live.world.CheatAddItem(hero, sim.StackItem(item, 1)) {
					t.Fatal("an item was refused")
				}
				if item.CastsOnStruck() {
					equipmentReturnEquip(t, f, hero, eqSwordCode, 1)
				}
			}
			before := secondMissionActor(t, f.live.world)
			items, worn := sessionHolding(t, f)
			sessionEnd(t, f, app, "leave")
			name := c.file + "x"
			doc := onlyCharacter(t, dir, name)
			t.Logf("%d bytes, the original's form %d", len(doc), len(plain))
			// The first game's graph holds the effect's word, the second's record
			// a byte.
			filed := []uint32{300, 255}[i]
			row := f.files().characters
			if part, _, err := splitCharacter(doc); err != nil {
				t.Fatal(err)
			} else if s, err := row.read(f, part); err != nil || !slices.ContainsFunc(s.filed.carried, func(s sim.ItemStack) bool {
				return slices.Equal(s.Effects, []sim.ItemEffect{{Kind: 2, Operand: filed}})
			}) {
				t.Fatalf("the original's part holds %+v, %v; want the effect of 300 at %d", s.filed, err, filed)
			}

			c := c
			c.file, c.record = name, func(*testing.T) []byte { return doc }
			f, app, dir = sessionApp(t, c)
			sessionKey(t, app, "enter", "enter", "enter", "enter", "enter")
			if f.live == nil {
				t.Fatalf("no map entered: %s", app.HeadlessMessage())
			}
			after := secondMissionActor(t, f.live.world)
			backItems, backWorn := sessionHolding(t, f)
			same := func(x, y sim.ItemInstance) bool {
				return x.Code == y.Code && x.Price == y.Price && slices.Equal(x.Effects, y.Effects)
			}
			if !backWorn[0].CastsOnStruck() || !slices.EqualFunc(backItems, items, same) || !slices.EqualFunc(backWorn[:], worn[:], same) ||
				!reflect.DeepEqual(after.SkillXP, before.SkillXP) || after.MaxHP != before.MaxHP || after.DamageBase != before.DamageBase {
				t.Fatalf("the hero came back with %+v and %+v, want %+v and %+v", backWorn[0], backItems, worn[0], items)
			}
			sessionEnd(t, f, app, "leave")
			for range 2 {
				kept := extendedPair(t, c, doc, 0)
				doc = kept[1]
			}

			store := CharacterStore{Dir: filepath.Dir(dir), Now: sessionNow}
			heroOf := func(f *FrontEnd, b []byte, change func(*mapload.PartyMember)) storedCharacter {
				t.Helper()
				s, err := f.decodeCharacter(row, b)
				if err != nil {
					t.Fatal(err)
				}
				p := f.storedParty(s)[0]
				change(&p)
				s.hero, s.items, s.skillXP = &p, partyItems(p, f.Table), p.Carry.SkillXP
				s.result.Stats = slices.Clone(s.result.Stats)
				s.result.Stats[chargenStatBody] = int(p.Hero.Body)
				return s
			}
			strong := heroOf(f, onlyCharacter(t, dir, name), func(p *mapload.PartyMember) { p.Hero.Body = 300 })
			at, big, err := f.writeCharacter(row, store, strong, name)
			if err != nil || at != name {
				t.Fatalf("a hero of 300 body is stored as %s, %v", at, err)
			}
			if p := heroOf(f, big, func(*mapload.PartyMember) {}).hero; p.Hero.Body != 300 || !p.WornItems[0].CastsOnStruck() {
				t.Fatalf("a hero of 300 body reads back as %+v", p.Hero)
			}
			broken := row
			strong.doc = big
			broken.record = func(*FrontEnd, storedCharacter, int) ([]byte, error) { return nil, errors.New("no") }
			if _, _, err := f.writeCharacter(broken, store, strong, name); err == nil || !slices.Equal(onlyCharacter(t, dir, name), big) {
				t.Fatalf("a failed write changed the file: %v", err)
			}
			fit := heroOf(f, plain, func(*mapload.PartyMember) {})
			fit.doc = big
			if at, strong.doc, err = f.writeCharacter(row, store, fit, name); err != nil || isExtendedCharacter(onlyCharacter(t, dir, strings.TrimSuffix(name, "x"))) {
				t.Fatalf("a hero who fits again is stored as %s, %v", at, err)
			}
			// The session of a hero who came from an extended file and fits.
			hero2, err := absentHero(*fit.hero, f.Table)
			if err != nil {
				t.Fatal(err)
			}
			records, err := hero2.records(*fit.hero, f.Table)
			if err != nil {
				t.Fatal(err)
			}
			again := c
			again.record = func(*testing.T) []byte { return joinCharacter(plain, records) }
			g, gapp, gdir := sessionApp(t, again)
			sessionKey(t, gapp, "enter", "enter", "enter", "enter", "enter")
			if g.live == nil {
				t.Fatalf("no map entered: %s", gapp.HeadlessMessage())
			}
			sessionEnd(t, g, gapp, "leave")
			if isExtendedCharacter(onlyCharacter(t, gdir, strings.TrimSuffix(name, "x"))) || gapp.HeadlessMessage() == g.Words.Engine.Text("characters.unheld") {
				t.Fatalf("a hero who fits again left with %q", gapp.HeadlessMessage())
			}

			foreign := filepath.Join(dir, name)
			if err := os.WriteFile(foreign, []byte("kept"), 0o600); err != nil {
				t.Fatal(err)
			}
			at, _, err = f.writeCharacter(row, store, strong, at)
			if b, _ := os.ReadFile(foreign); err != nil || string(b) != "kept" || !strings.HasSuffix(at, "-2"+filepath.Ext(name)) {
				t.Fatalf("the write beside another file gave %s, %v", at, err)
			}

			// A mod that adds the sword and a cloak he wears over it.
			const cloak = 0xe01
			modded := c.front(t)
			swordRow := mapload.BindSourceItemDefinition(mapload.ItemInstanceFromCode(eqSwordCode, modded.Table), modded.Table).SourceEquipment.DefinitionRow
			modded.Table.Mods = mapload.ModContext{Set: mod.Set{Base: c.name, Mods: []mod.SetEntry{{ID: "swords", Version: "1", Digest: "synthetic"}}},
				Items: []mapload.ModItem{{Mod: "swords", Key: "sword", Code: eqSwordCode, Row: swordRow}, {Mod: "swords", Key: "cloak", Code: cloak, Layer: mapload.LayerOver, Anchor: 1}}}
			own, extended, err := modded.characterDocument(row, heroOf(modded, plain, func(p *mapload.PartyMember) {
				p.Carry.Items, p.Carry.ItemInstances = append(p.Carry.Items, cloak), append(p.Carry.ItemInstances, sim.PlainItem(cloak))
				p.Carry.OrderedStacks = sim.FoldItems(p.Carry.ItemInstances)
				mapload.SetCarriedFromCarry(p)
				p.Layers = []uint16{cloak}
			}), 0)
			if err != nil || !extended {
				t.Fatalf("a mod's sword is stored in the original's form: %v", err)
			}
			if p := heroOf(modded, own, func(*mapload.PartyMember) {}).hero; p.WornItems[0].Code != eqSwordCode || !slices.Equal(mapload.MemberLayers(*p, modded.Table), []uint16{cloak}) {
				t.Fatalf("under its mod the hero holds %+v and wears %v", p.WornItems[0], p.Layers)
			}
			// The next version gives the cloak another code; the hero follows
			// its key. A set that adds no sword or no cloak refuses him.
			if _, err := f.decodeCharacter(row, own); !errors.Is(err, ErrModMark) {
				t.Fatalf("without its mod the character reads with %v", err)
			}
			mods := modded.Table.Mods.Items
			modded.Table.Mods.Set.Mods = []mod.SetEntry{{ID: "other", Version: "1", Digest: "other"}, {ID: "swords", Version: "2", Digest: "next"}}
			modded.Table.Mods.Items = []mapload.ModItem{mods[0], {Mod: "swords", Key: "cloak", Code: cloak + 1, Layer: mapload.LayerOver, Anchor: 1}}
			if p := heroOf(modded, own, func(*mapload.PartyMember) {}).hero; p.WornItems[0].Code != eqSwordCode || !slices.Equal(mapload.MemberLayers(*p, modded.Table), []uint16{cloak + 1}) {
				t.Fatalf("under the next version the hero holds %+v and wears %v", p.WornItems[0], p.Layers)
			}
			if _, err := modded.decodeCharacter(row, doc); err != nil {
				t.Fatalf("a character with no item of a mod reads with %v", err)
			}
			modded.Table.Mods.Items = mods[:1]
			if _, err := modded.decodeCharacter(row, own); !errors.Is(err, ErrModMark) {
				t.Fatalf("without the cloak the character reads with %v", err)
			}
		})
	}
}

func TestWideCharacterGoldSurvivesDeathAndNetworkEntry(t *testing.T) {
	const gold = 1<<32 + 73
	for _, c := range sessionEndCases() {
		t.Run(c.name, func(t *testing.T) {
			f, app, dir, id, _ := returnSession(t, c)
			row := f.files().characters
			f.live.world.SetBalance(sessionSeat, gold)
			returnFall(t, f, id)
			c.file += "x"
			check := func(doc []byte) {
				t.Helper()
				plain, records, err := splitCharacter(doc)
				if err != nil || len(records) == 0 {
					t.Fatal("missing extended character", err)
				}
				if got, err := row.read(f, plain); err != nil || got.purse != 1<<31-1 {
					t.Fatal("ordinary gold", got.purse, err)
				}
				if got, err := f.decodeCharacter(row, doc); err != nil || got.purse != gold {
					t.Fatal("character gold", got.purse, err)
				}
			}
			check(onlyCharacter(t, dir, c.file))
			returnSpace(t, f, app)
			f.live.tick()
			if got := f.live.world.Balance(sessionSeat); got != gold {
				t.Fatal("returned hero", got)
			}
			sessionEnd(t, f, app, "leave")
			doc := onlyCharacter(t, dir, c.file)
			check(doc)
			for _, next := range extendedPair(t, c, doc, gold) {
				check(next)
			}
		})
	}
}
