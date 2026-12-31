package sim

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Automatic casting holds one attacking spell or a series of support spells,
// and a series is asked in the order the player marked it.
func TestASeriesOfSupportOnAutomaticCasting(t *testing.T) {
	const arrow, prot, heal, shield, bless, haste, manual = 1, 5, 6, 18, 23, 24, 26
	set := AutoSpellsOf
	table := append(acsSpells(), SpellRule{ID: manual, ManaCost: 60, School: 5, MaxRange: 1, Defensive: true},
		SpellRule{ID: 3, ManaCost: 3, School: 1, MaxRange: 7, DamageMin: 1, DamageMax: 1, TargetsUnit: true, Damaging: true})
	mage := func(id EntityID, x int32, auto AutoSpells) Entity {
		e := spMage(id, x, 2, 30, 900, 900, acsMask(arrow, 3, prot, heal, shield, bless, haste, manual))
		e.Owner, e.Humanoid, e.AutoSpells, e.HealthRegenPeriod = SelfSlot, true, auto, 100
		e.AttackRelax = 2
		return e
	}
	world := func(ents ...Entity) *World {
		w := hlWorld(t, 23, Relations{}, table, ents...)
		w.SetAutoCast(SelfSlot, AutoCastOwn)
		return w
	}

	for _, tc := range []struct {
		name   string
		from   AutoSpells
		orders []Command
		want   AutoSpells
	}{
		{"only", set(heal, shield), []Command{Autocast(1, bless)}, set(bless)},
		{"none", set(heal, shield), []Command{Autocast(1, 0)}, set()},
		{"join", set(heal), []Command{AutocastJoin(1, shield)}, set(heal, shield)},
		{"join none", set(), []Command{AutocastJoin(1, shield)}, set(shield)},
		{"join an attack", set(arrow), []Command{AutocastJoin(1, shield)}, set(shield)},
		{"an attack joins", set(heal, shield), []Command{AutocastJoin(1, arrow)}, set(arrow)},
		{"an attack over a series and back", set(heal, shield),
			[]Command{Autocast(1, arrow), AutocastJoin(1, heal), AutocastJoin(1, bless)}, set(heal, bless)},
		{"leave", set(heal, shield), []Command{AutocastLeave(1, heal)}, set(shield)},
		{"leave the last", set(heal), []Command{AutocastLeave(1, heal)}, set()},
		{"leave without it", set(heal), []Command{AutocastLeave(1, shield)}, set(heal)},
		{"the order of the marks", set(), []Command{AutocastJoin(1, shield), AutocastJoin(1, heal), AutocastJoin(1, bless)}, set(shield, heal, bless)},
		{"taken out and marked again", set(shield, heal, bless), []Command{AutocastLeave(1, shield), AutocastJoin(1, shield)}, set(heal, bless, shield)},
		{"a join of one he has", set(shield, heal), []Command{AutocastJoin(1, shield)}, set(shield, heal)},
		{"join a spell past the book", set(heal), []Command{AutocastJoin(1, SpellIDLimit)}, set(heal)},
		{"a join over a number of no spell", set(0x81), []Command{AutocastJoin(1, shield)}, set(shield)},
		{"another unit's order", set(heal), []Command{Autocast(2, 0)}, set(heal)},
		{"a broken series keeps support", set(shield, arrow, manual, heal), nil, set(shield, heal)},
		{"a broken series of attacks keeps the first", set(3, arrow), nil, set(3)},
		{"a list with a repeat", AutoSpells{heal, shield, heal}, nil, set(heal, shield)},
	} {
		w := world(mage(1, 2, tc.from))
		if got := w.AutoSpellsAfter(w.entities[0], tc.orders...); got != tc.want {
			t.Errorf("%s: the shown set is %v, want %v", tc.name, got.IDs(), tc.want.IDs())
		}
		if Step(w, tc.orders); w.entities[0].AutoSpells != tc.want {
			t.Errorf("%s: the World holds %v, want %v", tc.name, w.entities[0].AutoSpells.IDs(), tc.want.IDs())
		}
	}

	// Marked support goes first, at rest too, and the first game's own idle heal
	// after it; an attack keeps its place behind that heal.
	t.Run("order", func(t *testing.T) {
		for _, tc := range []struct {
			marks AutoSpells
			want  []uint16
		}{
			{set(shield, heal, bless), []uint16{shield, heal, bless}},
			{set(haste, bless), []uint16{haste, bless, heal}},
			{set(bless), []uint16{bless, heal}},
			{set(arrow), []uint16{heal, arrow}},
			{set(), []uint16{heal}},
		} {
			w := world(mage(1, 2, tc.marks))
			if got := spellIDs(w.autoCastOrder(0)); !slices.Equal(got, tc.want) {
				t.Errorf("marked %v he asks %v, want %v", tc.marks.IDs(), got, tc.want)
			}
			setTestGame(w, true)
			if got := spellIDs(w.autoCastOrder(0)); !slices.Equal(got, tc.marks.IDs()) {
				t.Errorf("marked %v in the second game he asks %v", tc.marks.IDs(), got)
			}
		}
	})

	// The wounded first, then the next spell of the series on everybody it
	// serves, then rest: Bless spares the mage (sparesMages). With the support setting off nothing outside the series is cast.
	t.Run("play", func(t *testing.T) {
		w := world(mage(1, 2, set(heal, bless, haste)), acsUnit(2, SelfSlot, 4, 40))
		var spells []uint16
		landed := map[[2]uint32]int{}
		last := uint64(0)
		for range 400 {
			for _, e := range StepObserved(w, nil) {
				spells, last = append(spells, e.Spell), w.Tick()
				landed[[2]uint32{uint32(e.Spell), uint32(e.Target)}]++
			}
		}
		buff := slices.IndexFunc(spells, func(id uint16) bool { return id != heal })
		if buff < 1 || slices.Contains(spells[buff:], heal) || spells[buff] != bless || w.entities[1].HP != 100 {
			t.Fatalf("cast %v and left the wounded at %d", spells, w.entities[1].HP)
		}
		if landed[[2]uint32{bless, 1}] != 0 || landed[[2]uint32{bless, 2}] != 1 ||
			landed[[2]uint32{haste, 1}] != 1 || landed[[2]uint32{haste, 2}] != 1 {
			t.Errorf("landed %v, want Bless once on the warrior and Haste once on each", landed)
		}
		if len(spells) != buff+3 || last > 120 {
			t.Errorf("cast %v, the last at tick %d", spells, last)
		}
	})

	t.Run("two healers and one patient", func(t *testing.T) {
		both := set(heal, bless)
		w := world(mage(1, 2, both), mage(2, 6, both), acsUnit(3, SelfSlot, 4, 90))
		last := uint64(0)
		for range 400 {
			if len(StepObserved(w, nil)) != 0 {
				last = w.Tick()
			}
		}
		if w.entities[2].HP != 100 || len(w.attached) != 1 || w.attached[0].Target != 3 || w.attached[0].Spell != bless || last > 60 {
			t.Errorf("patient at %d, %d effects, last cast at tick %d", w.entities[2].HP, len(w.attached), last)
		}
		if w.entities[0].AutoSpells != both || w.entities[1].AutoSpells != both {
			t.Error("a series changed by itself")
		}
	})

	t.Run("a series is no weapon and passes on a spell he cannot pay", func(t *testing.T) {
		w := world(mage(1, 2, set(heal, bless)), acsUnit(2, SelfSlot, 4, 40))
		if _, ok := w.attackSpell(w.entities[0]); ok {
			t.Error("a series gives an attack range")
		}
		w.entities[0].Mana = 5
		if rows := spellIDs(w.autoCastOrder(0)); !slices.Equal(rows, []uint16{bless}) {
			t.Errorf("with 5 mana he asks %v", rows)
		}
	})

	t.Run("form", func(t *testing.T) {
		one, two := world(mage(1, 2, set(heal))), world(mage(1, 2, set(shield, heal)))
		if hlBytes(t, one)[0] == autoSeriesFormVersion || hlBytes(t, two)[0] != autoSeriesFormVersion {
			t.Error("the section stands for one spell or is missing for two")
		}
		var back World
		if err := back.UnmarshalBinary(hlBytes(t, two)); err != nil || back.entities[0].AutoSpells != set(shield, heal) ||
			back.Hash() != two.Hash() || back.Hash() == world(mage(1, 2, set(heal, shield))).Hash() {
			t.Errorf("the World read back %v: %v", back.entities, err)
		}
		for _, list := range []AutoSpells{{heal}, {heal, heal}, {heal, SpellIDLimit}, {heal, 0, shield}, {0, heal, shield}} {
			if autoSeriesRows.read(world(mage(1, 2, set())), append(make([]byte, entityIndexLen), list[:]...)) {
				t.Errorf("row %v was read", list)
			}
		}
		for text, want := range map[string]AutoSpells{"0": set(), "6": set(heal), "129": {0x81}, "[18,6]": set(shield, heal)} {
			var got AutoSpells
			err := json.Unmarshal([]byte(text), &got)
			if again, _ := json.Marshal(want); err != nil || got != want || string(again) != text {
				t.Errorf("%s reads %v and writes %s: %v", text, got.IDs(), again, err)
			}
		}
		for _, text := range []string{"[6,18,6]", "[6,6]", "[0,6]", "[6,32]"} {
			var got AutoSpells
			if json.Unmarshal([]byte(text), &got) == nil {
				t.Errorf("%s was read as %v", text, got.IDs())
			}
		}
		autoSpellRecord(t, "0", func(e *Entity) *AutoSpells { return &e.AutoSpells })
		autoSpellRecord(t, "0", func(d *ActorDefinition) *AutoSpells { return &d.AutoSpells })
		autoSpellRecord(t, "0", func(g *GhostTemplate) *AutoSpells { return &g.AutoSpells })
		autoSpellRecord(t, "0", func(a *ActorContinuation) *AutoSpells { return &a.AutoSpells })
		autoSpellRecord(t, "", func(b *BodyEntity) *AutoSpells { return &b.AutoSpells })
	})
	t.Run("every field that holds the spells keeps the key of the older records", func(t *testing.T) {
		want := map[string]string{
			"sim.Entity": "AutoSpell", "sim.ActorDefinition": "AutoSpell", "sim.ActorContinuation": "AutoSpell",
			"mapload.PartyMember": "AutoSpell,omitzero", "game.currentPartyPolicy": "AutoSpell,omitzero",
			"game.currentMissionSeries": "AutoSpell", "sim.MissionContinuation": "", "sim.LoadedSpells": "",
			"game.HeadlessUnitSpec": "autocast,omitzero", "game.HeadlessUnitAssertion": "autocast,omitempty",
		}
		if got := autoSpellKeys(t, "../../pkg", "../../cmd", "../../internal"); !maps.Equal(got, want) {
			t.Errorf("the fields of type AutoSpells have the keys %v, want %v", got, want)
		}
	})
}

// autoSpellRecord writes T with none, one and a series. The key is the one the
// older saves hold, none is written as given, and a strict read gives it back.
func autoSpellRecord[T any](t *testing.T, none string, field func(*T) *AutoSpells) {
	t.Helper()
	for text, s := range map[string]AutoSpells{none: {}, "6": AutoSpellsOf(6), "[18,6]": AutoSpellsOf(18, 6)} {
		var v, back T
		*field(&v) = s
		raw, err := json.Marshal(v)
		var keys map[string]json.RawMessage
		if err == nil {
			err = json.Unmarshal(raw, &keys)
		}
		if _, renamed := keys["AutoSpells"]; err != nil || renamed || string(keys["AutoSpell"]) != text {
			t.Errorf("%T with %v writes %q, want %q: %v", v, s.IDs(), keys["AutoSpell"], text, err)
		}
		d := json.NewDecoder(bytes.NewReader(raw))
		d.DisallowUnknownFields()
		if err := d.Decode(&back); err != nil || *field(&back) != s {
			t.Errorf("%T with %v reads back %v: %v", v, s.IDs(), field(&back).IDs(), err)
		}
	}
}

// autoSpellKeys is the JSON tag of every struct field whose type names
// AutoSpells in the sources under roots, by package and struct.
func autoSpellKeys(t *testing.T, roots ...string) map[string]string {
	t.Helper()
	keys := map[string]string{}
	read := func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil || !bytes.Contains(src, []byte("AutoSpells")) {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
		if err != nil {
			return err
		}
		name := file.Name.Name + "."
		ast.Inspect(file, func(n ast.Node) bool {
			if spec, ok := n.(*ast.TypeSpec); ok {
				name = file.Name.Name + "." + spec.Name.Name
			}
			s, ok := n.(*ast.StructType)
			if !ok {
				return true
			}
			for _, f := range s.Fields.List {
				held := types.ExprString(f.Type)
				if !strings.HasSuffix(held, "AutoSpells") {
					continue
				}
				tag := ""
				if f.Tag != nil {
					tag = reflect.StructTag(strings.Trim(f.Tag.Value, "`")).Get("json")
				}
				if have, seen := keys[name]; seen {
					tag = have + " and " + tag
				}
				keys[name] = tag
			}
			return true
		})
		return nil
	}
	for _, root := range roots {
		if err := filepath.WalkDir(root, read); err != nil {
			t.Fatal(err)
		}
	}
	return keys
}

func spellIDs(rows []SpellRule) (ids []uint16) {
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	return ids
}

// A mage ordered onto an own or allied unit casts his marked attack spell at it
// and at no nearer one, and at none of them once another order replaces that.
func TestAMarkedAttackSpellGoesAtAnOrderedAlly(t *testing.T) {
	const arrow, ally = 1, 3
	for _, second := range []bool{false, true} {
		for _, owner := range []uint32{SelfSlot, ally} {
			mage := spMage(1, 2, 2, 30, 900, 900, acsMask(arrow))
			mage.Owner, mage.Humanoid, mage.AutoSpells, mage.HealthRegenPeriod = SelfSlot, true, AutoSpellsOf(arrow), 100
			mage.AttackRelax = 2
			near, far := acsUnit(2, SelfSlot, 4, 100), acsUnit(3, owner, 7, 100)
			near.MaxHP, far.MaxHP, far.HP = 1<<20, 1<<20, 1<<20
			near.HP = near.MaxHP
			// A blow on his own unit leaves a side hostile to itself.
			rel := engRel(t, [3]uint32{SelfSlot, SelfSlot, 1}, [3]uint32{SelfSlot, ally, 2}, [3]uint32{ally, SelfSlot, 2})
			w := hlWorld(t, 23, rel, []SpellRule{hlArrow()}, mage, near, far)
			if second {
				w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
			}
			Step(w, []Command{Attack(1, 3)})
			engRun(w, 100)
			if w.entities[2].HP >= far.HP || w.entities[1].HP != near.HP {
				t.Errorf("second game %v, owner %d: ordered ally at %d, nearer ally at %d", second, owner, w.entities[2].HP, w.entities[1].HP)
			}
			Step(w, []Command{MoveTo(1, CellPoint{X: 2, Y: 5})})
			engRun(w, 100)
			mana := w.entities[0].Mana
			engRun(w, 200)
			if w.entities[0].Mana != mana {
				t.Errorf("second game %v, owner %d: after the order the mage spent %d mana", second, owner, mana-w.entities[0].Mana)
			}
		}
	}
}
