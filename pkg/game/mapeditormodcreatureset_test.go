package game

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"againrom/pkg/data"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The set takes the fifth tier of a creature both games have, nothing of one
// that has no fifth tier, and every row of a creature this game lacks. The
// class's sheet tells the creature, in any letter case; its name does not.
func TestTheCreatureSetTakesTheFifthTierOfSharedCreaturesAndAllOfTheOthers(t *testing.T) {
	own := map[string]bool{"units/monsters/troll/sprites.256": true, "units/humans/catapult1/sprites.256": true}
	var in []otherCreature
	add := func(name, sheet string, faces ...int) {
		for _, face := range faces {
			in = append(in, otherCreature{row: len(in) + 1, name: name, sheet: sheet, face: face})
		}
	}
	add("Troll", `units/Monsters/Troll/sprites.256`, 1, 2, 3, 4, 5)
	add("Catapult", "units/humans/catapult1/sprites.256", 1)
	add("Troll", "units/monsters/troll_good/sprites.256", 1, 3, 3)
	add("Sheep", "units/monsters/sheep/sprites.256", 1)
	if got, want := creatureSetOf(in, own), []int{5, 7, 8, 9, 10}; !slices.Equal(got, want) {
		t.Fatalf("the set takes rows %v, want %v", got, want)
	}
}

// Over the installs the Creatures page takes the whole set in one step that
// one Undo takes back, and a second press takes nothing. Those of the set placed
// on a map of the first game stand, walk, strike and die there: an archer hits
// from afar, a shaman casts from his staff and his book, a fallen archer leaves
// his bow, and the save opens again with them.
func TestReleaseTheCreatureSetOfTheSecondGamePlaysInTheFirst(t *testing.T) {
	s, dir, _ := otherCreatureDraft(t)
	x := s.inspector
	set := s.creatureSet()
	host := x.modHost().(*mapInspectionEdits)
	if err := host.Shown(s, nil); err != nil {
		t.Fatal(err)
	}
	if got := host.creatureSet(); len(set) == 0 || !slices.Equal(got, set) {
		t.Fatalf("the mod alone offers %d creatures, with the map %d", len(got), len(set))
	}
	count := func(lacks, holds int) {
		t.Helper()
		want := fmt.Sprintf(x.word("editor.creatures.set.count"), lacks, holds)
		if f := pageField(t, s, ui.ModCreaturesScope, "otherset.count"); f.TextValue != want {
			t.Fatalf("the page says %q, want %q", f.TextValue, want)
		}
	}
	names := func() (out []string) {
		d, err := s.heldRows(s.workspace.Project, nil, mod.CreaturesFile)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range d.Creatures.Creatures {
			out = append(out, r.Name)
		}
		return out
	}
	count(len(set), 0)
	files := len(s.workspace.Project.Files)
	start := time.Now()
	pageStep(t, s, ui.ModCreaturesScope, creatureSetKey, "")
	took := time.Since(start)
	size := 0
	for _, b := range s.workspace.Project.Files {
		size += len(b)
	}
	t.Logf("%d creatures in %v, %d files, %d bytes", len(set), took, len(s.workspace.Project.Files)-files, size)
	if want := fmt.Sprintf(x.word("editor.creatures.set.taken"), len(set), 0); !strings.HasPrefix(s.saveNote, want+" ") {
		t.Fatalf("the status line says %q, want %q first", s.saveNote, want)
	}
	for _, want := range []string{fmt.Sprintf(x.word("editor.creatures.set.nearest"), "Good Wood Staff - Very Rare Wood Staff", 25), "Ice Missile", "Druid_Leader5", "Summon"} {
		if !strings.Contains(s.saveNote, want) {
			t.Fatalf("the status line %q does not say %q", s.saveNote, want)
		}
	}
	t.Log(s.saveNote)
	got := names()
	if len(got) != len(set) {
		t.Fatalf("the mod holds %d creatures of a set of %d", len(got), len(set))
	}
	for name, want := range map[string]bool{"Troll.5": true, "Troll.4": false, "Wolf": true, "Wolf.5": true, "Urd": true, "Catapult": false, "Man_Sword": false} {
		if slices.Contains(got, name) != want {
			t.Fatalf("the set takes %s: %t, want %t", name, !want, want)
		}
	}
	if _, err := s.Undo(); err != nil {
		t.Fatal(err)
	}
	if left := names(); len(left) != 0 || len(s.workspace.Project.Files) != files {
		t.Fatalf("one Undo leaves %d creatures and %d files", len(left), len(s.workspace.Project.Files)-files)
	}
	pageStep(t, s, ui.ModCreaturesScope, creatureSetKey, "")
	pageKept(t, s, ui.ModCreaturesScope, creatureSetKey, "")
	count(0, len(set))

	// The page shows and sets the weapon, the spells and the skills, and names
	// the weapon that stands in.
	at := fmt.Sprintf("creature.%d.", slices.Index(got, "Necro_Male1"))
	if f := pageField(t, s, ui.ModCreaturesScope, at+"weapon"); f.TextValue != "Very Rare Wood Staff {castSpell=Drain_Life:1}" {
		t.Fatalf("the page shows the weapon %q", f.TextValue)
	}
	if f := pageField(t, s, ui.ModCreaturesScope, at+"arms"); !strings.Contains(f.TextValue, "Good Wood Staff") {
		t.Fatalf("the page says %q of the weapon", f.TextValue)
	}
	for _, c := range [][3]string{{"weapon", "Good Wood Staff", "Iron Pike"}, {"spells", "Summon", "Fire Arrow, Ice Missile"}, {"skillfire", "101", "35"}} {
		if _, err := s.SetWorkspaceField(ui.ModCreaturesScope, at+c[0], c[1]); err == nil {
			t.Fatalf("the page takes %s %q", c[0], c[1])
		}
		pageStep(t, s, ui.ModCreaturesScope, at+c[0], c[2])
		if f := pageField(t, s, ui.ModCreaturesScope, at+c[0]); f.TextValue != c[2] {
			t.Fatalf("the page shows %s %q after %q", c[0], f.TextValue, c[2])
		}
		if _, err := s.Undo(); err != nil {
			t.Fatal(err)
		}
	}

	// The reach of each is its weapon's in this game's item table.
	placed := []string{"Goblin_Pike.5", "Wolf.2", "Succubus", "Orc_Bow.5", "Goblin_Sling.5", "A_Skeleton.1", "A_Skeleton.5", "Necro_Male1", "Druid_Male2", "Orc_Shaman.1"}
	reach := []uint8{1, 1, 4, 4, 5, 4, 4, 5, 4, 4}
	step := s.NewRecordStep(ui.InspectionNewRecord{Kind: ui.KindUnit}, "identity")
	for i, name := range placed {
		c := slices.IndexFunc(step.Choices, func(c ui.InspectionChoice) bool {
			_, other := otherCreatureKind.class(c.Value)
			return other && c.Label == name
		})
		if c < 0 {
			t.Fatalf("the Units palette lists no %s", name)
		}
		view, err := s.model.Map()
		if err != nil {
			t.Fatal(err)
		}
		units, done, last := len(view.Units), false, error(nil)
		for y := 20; y < 60 && !done; y++ {
			for cx := 20 + 2*i; cx < 60 && !done; cx++ {
				_, last = s.AddRecord(ui.InspectionNewRecord{Kind: ui.KindUnit, HasCell: true, Cell: image.Pt(cx, y),
					Values: []ui.InspectionFieldValue{{Key: "identity", Value: step.Choices[c].Value}}})
				done = last == nil
			}
		}
		if !done {
			t.Fatalf("no cell took %s: %v", name, last)
		}
		if _, err := s.SetFields(ui.KindUnit, units, []ui.InspectionFieldValue{{Key: "owner", Value: 1}}); err != nil {
			t.Fatal(err)
		}
	}
	if got := names(); len(got) != len(set) {
		t.Fatalf("placing some of the set left %d rows, want %d", len(got), len(set))
	}
	saveOpenMod(t, s)

	f := otherCreatureFront(t, dir)
	app := f.App("creature set")
	app.Layout(1024, 768)
	party := f.ChargenParty(ui.ChargenResult{Name: "Guest", Choices: []int{0, 0, 0}, Stats: []int{31, 27, 24, 29}})
	if err := app.OpenMission(f.MissionOpenerWith(20, party)); err != nil {
		t.Fatal(err)
	}
	for k := 0; k < 16 && f.live.mission.open; k++ {
		if err := app.HeadlessKey("enter"); err != nil {
			t.Fatal(err)
		}
	}
	find := func(name string) sim.Entity {
		t.Helper()
		for _, e := range f.live.world.Entities() {
			for row := range f.Table.Units.Len() {
				if id, _, ok := data.UnitKeyPair(f.Table.Units.EntryParams(row)); ok && id == e.TypeID && f.Table.Units.EntryName(row) == name && e.Owner == sim.SelfSlot && e.Alive() {
					return e
				}
			}
		}
		t.Fatalf("the mission holds no living %s of the player", name)
		return sim.Entity{}
	}
	goblin, wolf, succubus := find(placed[0]), find(placed[1]), find(placed[2])
	for i, name := range placed {
		if e := find(name); e.Reach != reach[i] {
			t.Errorf("%s reaches %d cells, want %d", name, e.Reach, reach[i])
		} else {
			t.Logf("%s: reach %d, book %x, skills %v, spell slots %v, weapon spell %d", name, e.Reach, e.KnownSpells, e.Skill, e.CreatureSpells, e.WeaponSpell)
		}
	}
	play := func(ticks int, orders ...sim.Command) {
		f.live.pending = append(f.live.pending, orders...)
		for range ticks {
			f.live.tick()
		}
	}
	play(150, sim.MoveTo(succubus.ID, sim.CellPoint{X: succubus.X, Y: succubus.Y + 3}), sim.MoveTo(wolf.ID, sim.CellPoint{X: wolf.X, Y: wolf.Y + 3}))
	for _, was := range []sim.Entity{succubus, wolf} {
		if e := releaseEntity(t, f.live, was.ID); e.X == was.X && e.Y == was.Y {
			t.Fatalf("creature %d stands at (%d,%d) after its order", e.ID, e.X, e.Y)
		}
	}
	// A cast a creature draws takes the place of its order, so an order on a
	// unit of its own player is given again.
	for range 20 {
		if e, ok := f.live.entity(wolf.ID); ok && e.Alive() {
			play(100, sim.Attack(goblin.ID, wolf.ID))
		}
	}
	if e, ok := f.live.entity(wolf.ID); ok && e.Alive() {
		t.Fatalf("%s lives with %d of %d health after the blows of %s", placed[1], e.HP, e.MaxHP, placed[0])
	}
	// from is how far by stands from victim when an order first costs victim
	// health.
	from := func(by, victim sim.EntityID, order sim.Command) int32 {
		t.Helper()
		hp := releaseEntity(t, f.live, victim).HP
		for n := 0; ; n++ {
			if n%100 == 0 {
				f.live.pending = append(f.live.pending, order)
			}
			f.live.tick()
			a, b := releaseEntity(t, f.live, by), releaseEntity(t, f.live, victim)
			if b.HP < hp {
				return max(a.X-b.X, b.X-a.X, a.Y-b.Y, b.Y-a.Y)
			}
			if n > 3000 {
				t.Fatalf("creature %d never hurts %d: %+v", by, victim, a)
			}
		}
	}
	bowman, archer, shaman, necro := find("A_Skeleton.1"), find("A_Skeleton.5"), find("Orc_Shaman.1"), find("Necro_Male1")
	// This archer has no spell, so what hurts from afar is an arrow.
	if d := from(bowman.ID, necro.ID, sim.Attack(bowman.ID, necro.ID)); d < 2 {
		t.Fatalf("the archer hits from %d cells", d)
	}
	mana := releaseEntity(t, f.live, shaman.ID).Mana
	if d := from(shaman.ID, succubus.ID, sim.Attack(shaman.ID, succubus.ID)); d < 2 {
		t.Fatalf("the shaman's staff casts from %d cells", d)
	}
	if left := releaseEntity(t, f.live, shaman.ID).Mana; left != mana {
		t.Fatalf("the shaman's staff took his mana from %d to %d", mana, left)
	}
	if d := from(shaman.ID, goblin.ID, sim.Cast(shaman.ID, goblin.ID, 1)); d < 2 {
		t.Fatalf("the shaman's Fire Arrow flies %d cells", d)
	}
	if left := releaseEntity(t, f.live, shaman.ID).Mana; left >= mana {
		t.Fatalf("the shaman's cast left %d of %d mana", left, mana)
	}
	bow, _ := data.ResolveWeapon("Uncommon Wood Short Bow", f.Table.Shapes, f.Table.Materials, f.Table.Weapons)
	dropped := func() bool {
		return slices.ContainsFunc(f.live.world.Sacks(), func(s sim.Sack) bool { return slices.Contains(s.Items, bow.Code.Word()) })
	}
	for n := 0; !dropped(); n++ {
		if n > 6000 {
			t.Fatalf("the fallen archer left no bow: %+v", f.live.world.Sacks())
		}
		if e, ok := f.live.entity(bowman.ID); n%100 == 0 && ok && e.Alive() {
			f.live.pending = append(f.live.pending, sim.Attack(archer.ID, bowman.ID))
		}
		play(1)
	}

	store := SaveStore{Dir: t.TempDir()}
	name, _ := deadPatrolSave(t, f, store)
	g := otherCreatureFront(t, dir)
	_, _, load := g.SaveSeams(store, OriginalStore{}, nil)
	open, town, err := load(localOriginalSaveToken(name))
	if err != nil || town {
		t.Fatalf("LOAD of %s: town=%t %v", name, town, err)
	}
	if err := g.App("creature set reload").OpenMission(open); err != nil {
		t.Fatal(err)
	}
	for _, id := range []sim.EntityID{goblin.ID, succubus.ID, archer.ID, shaman.ID} {
		was, back := releaseEntity(t, f.live, id), releaseEntity(t, g.live, id)
		if back.Reach != was.Reach || back.KnownSpells != was.KnownSpells || back.WeaponSpell != was.WeaponSpell || back.Skill != was.Skill {
			t.Fatalf("LOAD has the arms of %d as reach %d, book %x, staff %d, skills %v; SAVE had %d, %x, %d, %v", id,
				back.Reach, back.KnownSpells, back.WeaponSpell, back.Skill, was.Reach, was.KnownSpells, was.WeaponSpell, was.Skill)
		}
		if back.TypeID != was.TypeID || back.X != was.X || back.Y != was.Y || back.HP != was.HP {
			t.Fatalf("LOAD has the creature %+v, SAVE had %+v", back, was)
		}
	}
	if strings.Contains(s.saveNote, "%!") {
		t.Fatalf("the status line %q", s.saveNote)
	}
}
