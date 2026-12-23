package game

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// secondActorRecord is what the original reads of one actor: the record of
// class standing on cell in the second game's records of raw.
type secondActorRecord struct {
	r              *sav.DocumentRecordData
	mover, command []byte
	static, local  []uint16
	code, identity uint32
}

func secondActorRecordAt(t *testing.T, doc *sav.DocumentData, class string, x, y int32) secondActorRecord {
	t.Helper()
	for i := range doc.Objects {
		r := &doc.Objects[i]
		if r.Class != class {
			continue
		}
		at, err := savedMotionRaw(r, "Block12", 12)
		if err != nil || int32(at[0]) != x || int32(at[1]) != y {
			continue
		}
		out := secondActorRecord{r: r}
		code, codeErr := savedMotionRaw(r, "U50", 4)
		var errs [5]error
		out.mover, errs[0] = savedMotionRaw(r, "U154", 180)
		out.command, errs[1] = savedMotionRaw(r, "URaw184", 184)
		out.static, errs[2] = savedMotionWords(r, "U15C")
		out.local, errs[3] = savedMotionWords(r, "U178")
		out.identity, errs[4] = savedStructureValue(r, "Identity")
		for _, err := range append(errs[:], codeErr) {
			if err != nil {
				t.Fatal(err)
			}
		}
		out.code = binary.LittleEndian.Uint32(code)
		return out
	}
	t.Fatalf("no %s record at (%d,%d)", class, x, y)
	return secondActorRecord{}
}

// writeSecondBareSave writes raw without the engine's document as dir's
// game0001.sav and answers the bytes.
func writeSecondBareSave(t *testing.T, dir string, raw []byte) []byte {
	t.Helper()
	bare := withoutEngineDocument(t, raw)
	if err := os.WriteFile(filepath.Join(dir, "game0001.sav"), bare, 0o600); err != nil {
		t.Fatal(err)
	}
	return bare
}

// secondBareLoad is raw's outer records, and the mission they alone LOAD, as
// the original's own file does.
func secondBareLoad(t *testing.T, raw []byte) (sav.DocumentData, *mapWorld) {
	t.Helper()
	dir := t.TempDir()
	doc, err := sav.DecodeDocumentData(writeSecondBareSave(t, dir, raw))
	if err != nil {
		t.Fatal(err)
	}
	f, _ := secondMissionLoadOf(t, secondMissionContent{side: 128}, dir, "game0001.sav")
	if f.live == nil {
		t.Fatal("the records alone did not LOAD")
	}
	f.live.stopped = false
	return doc, f.live
}

func moverWord(m []byte, at int) uint16 { return binary.LittleEndian.Uint16(m[at:]) }

// DIV-5386, DIV-4884, DIV-4894: a second-game SAVE holds the walk, the
// pursuit, the patrol, the collect order and the support cast in the records the original
// reads, and a LOAD of those records alone goes on with them.
func TestSecondGameSaveKeepsWalkPursuitCollectAndSupportCast(t *testing.T) {
	f, app, hero, other, cells := collectRowMission(t)
	w := f.live.world
	packed := func(x, y int32) uint16 { return uint16(x) | uint16(y)<<8 }

	t.Run("walk", func(t *testing.T) {
		goal := sim.CellPoint{X: hero.X, Y: hero.Y + 9}
		f.live.enqueue(uint32(hero.ID), int(goal.X), int(goal.Y))
		tickUntil(f.live, 200, func() bool {
			e, _ := w.Entity(hero.ID)
			return e.Y >= hero.Y+2 && e.Transit > 1 && e.Transit+2 < e.TransitTotal
		})
		e, _ := w.Entity(hero.ID)
		nextX, nextY := e.StepCell()
		doc, cold := secondBareLoad(t, secondPageSave(t, f, app))
		r := secondActorRecordAt(t, &doc, "Human", e.X, e.Y)
		m := r.mover
		if m[0x6c] != 1 || moverWord(m, 0x74) != packed(goal.X, goal.Y) || moverWord(m, 0x76) != packed(goal.X, goal.Y) ||
			moverWord(m, 0x70) != packed(e.Stride.FromX, e.Stride.FromY) || moverWord(m, 0x90) != 0 || r.command[8] != 1 || moverWord(r.command, 0xa) != packed(goal.X, goal.Y) {
			t.Fatalf("walk words +6c=%d +70=%#x +74=%#x +76=%#x +90=%d prepared %d", m[0x6c], moverWord(m, 0x70), moverWord(m, 0x74), moverWord(m, 0x76), moverWord(m, 0x90), r.command[8])
		}
		if !slices.Equal(r.local, []uint16{packed(nextX, nextY)}) || len(r.static) == 0 || r.static[len(r.static)-1] != packed(goal.X, goal.Y) {
			t.Fatalf("route lists static %x local %x", r.static, r.local)
		}
		got, _ := cold.world.Entity(hero.ID)
		if !got.HasTarget || got.TargetX != goal.X || got.TargetY != goal.Y || got.Transit != e.Transit || got.Stride != e.Stride ||
			!reflect.DeepEqual(cold.world.Route(hero.ID), w.Route(hero.ID)) {
			t.Fatalf("LOAD of the records alone: %+v route %v, want %+v route %v", got, cold.world.Route(hero.ID), e, w.Route(hero.ID))
		}
		for k, mw := range []*mapWorld{f.live, cold} {
			tickUntil(mw, 400, func() bool { e, _ := mw.world.Entity(hero.ID); return !e.HasTarget && e.Transit == 0 })
			if e, _ := mw.world.Entity(hero.ID); e.X != goal.X || e.Y != goal.Y {
				t.Fatalf("world %d: the walk ended at (%d,%d), want %+v", k, e.X, e.Y, goal)
			}
		}
	})

	t.Run("collect", func(t *testing.T) {
		walkCollectFixture(t, f.live, hero.ID, sim.CellPoint{X: hero.X, Y: hero.Y})
		pressCollect(f.live, hero)
		var waits []uint64
		tickUntil(f.live, 400, func() bool {
			e, _ := w.Entity(hero.ID)
			return e.PendingOrder.Kind == sim.PendingCollect
		})
		e, _ := w.Entity(hero.ID)
		doc, cold := secondBareLoad(t, secondPageSave(t, f, app))
		if r := secondActorRecordAt(t, &doc, "Human", e.X, e.Y); r.code != sav.CollectOrder || r.command[8] != 0 || moverWord(r.command, 0xa) != packed(cells[0].X, cells[0].Y) {
			t.Fatalf("between two takes: order %#x prepared %d cell %#x", r.code, r.command[8], moverWord(r.command, 0xa))
		}
		for _, mw := range []*mapWorld{f.live, cold} {
			tickUntil(mw, 40, func() bool { e, _ := mw.world.Entity(hero.ID); return e.PendingOrder.Collect })
			waits = append(waits, mw.world.Tick()%16)
		}
		e, _ = w.Entity(hero.ID)
		doc, _ = secondBareLoad(t, secondPageSave(t, f, app))
		if r := secondActorRecordAt(t, &doc, "Human", e.X, e.Y); r.code != sav.CollectOrder || r.command[8] != sav.CollectPrepared || moverWord(r.command, 0xa) != packed(cells[1].X, cells[1].Y) {
			t.Fatalf("on the way to a sack: order %#x prepared %d cell %#x", r.code, r.command[8], moverWord(r.command, 0xa))
		}
		// The queued order is taken on the Step after the group pass.
		if waits[0] != waits[1] {
			t.Fatalf("the next search came at tick phases %v, want one group pass phase", waits)
		}
		for _, mw := range []*mapWorld{f.live, cold} {
			tickUntil(mw, 600, func() bool { return len(mw.world.Sacks()) == 1 })
			if n := len(mw.world.Sacks()); n != 1 {
				t.Fatalf("%d sacks left, want the one out of reach", n)
			}
		}
	})

	t.Run("pursuit", func(t *testing.T) {
		walkCollectFixture(t, f.live, other.ID, sim.CellPoint{X: hero.X, Y: hero.Y + 12})
		tickUntil(f.live, 40, func() bool { e, _ := w.Entity(hero.ID); return e.PendingOrder.Kind == sim.PendingNone && !e.HasTarget })
		f.live.pending = append(f.live.pending, sim.Attack(hero.ID, other.ID))
		tickUntil(f.live, 60, func() bool {
			e, _ := w.Entity(hero.ID)
			return e.Pursuit.Held && e.Transit > 1 && e.Transit+2 < e.TransitTotal
		})
		e, _ := w.Entity(hero.ID)
		if !e.Pursuit.Held || e.Pursuit.Victim != other.ID {
			t.Fatalf("set-up: no pursuit: %+v", e)
		}
		doc, cold := secondBareLoad(t, secondPageSave(t, f, app))
		victim, _ := w.Entity(other.ID)
		r := secondActorRecordAt(t, &doc, "Human", e.X, e.Y)
		v := secondActorRecordAt(t, &doc, "Human", victim.X, victim.Y)
		if m := r.mover; binary.LittleEndian.Uint32(m[0x7c:]) != v.identity || moverWord(m, 0x8a) != e.Pursuit.Count ||
			moverWord(m, 0x8c) != packed(e.Pursuit.AimX, e.Pursuit.AimY) || moverWord(m, 0x74) != packed(e.Pursuit.AimX, e.Pursuit.AimY) ||
			moverWord(m, 0x76) != packed(e.Pursuit.EndX, e.Pursuit.EndY) || len(r.static)+len(r.local) == 0 {
			t.Fatalf("pursuit words of %+v: victim %#x (want %#x) count %d aim %#x end %#x", e.Pursuit, binary.LittleEndian.Uint32(m[0x7c:]), v.identity, moverWord(m, 0x8a), moverWord(m, 0x8c), moverWord(m, 0x76))
		}
		if got, _ := cold.world.Entity(hero.ID); r.code != 3 || r.command[8] != 5 || got.Pursuit != e.Pursuit || !got.HasAttackTarget || got.AttackTarget != other.ID {
			t.Fatalf("order %#x prepared %d; LOAD of the records alone: pursuit %+v attack %v at %d, want %+v at %d", r.code, r.command[8], got.Pursuit, got.HasAttackTarget, got.AttackTarget, e.Pursuit, other.ID)
		}
		if key := binary.LittleEndian.Uint32(r.command[0xc:]); key != v.identity || r.command[9] != 3 {
			t.Fatalf("the command names target %#x, want %#x; progress %d mid-step, want 3", key, v.identity, r.command[9])
		}
		// Three group passes later the target still stands and he is nearer.
		far := max(e.X-victim.X, victim.X-e.X, e.Y-victim.Y, victim.Y-e.Y)
		for k, mw := range []*mapWorld{f.live, cold} {
			for range 48 {
				mw.tick()
			}
			got, _ := mw.world.Entity(hero.ID)
			if near := max(got.X-victim.X, victim.X-got.X, got.Y-victim.Y, victim.Y-got.Y); !got.HasAttackTarget || got.AttackTarget != other.ID || near >= far {
				t.Fatalf("world %d after 48 ticks: attack %v at %d, %d cells away, %d at the SAVE", k, got.HasAttackTarget, got.AttackTarget, near, far)
			}
		}
	})

	t.Run("patrol", func(t *testing.T) {
		walkCollectFixture(t, f.live, hero.ID, sim.CellPoint{X: hero.X, Y: hero.Y})
		point := sim.CellPoint{X: hero.X, Y: hero.Y + 4}
		f.live.pending = append(f.live.pending, sim.GroupPatrolTo(hero.ID, point, 1))
		tickUntil(f.live, 100, func() bool { e, _ := w.Entity(hero.ID); return e.Y > hero.Y && e.Transit > 1 })
		e, _ := w.Entity(hero.ID)
		doc, cold := secondBareLoad(t, secondPageSave(t, f, app))
		r := secondActorRecordAt(t, &doc, "Human", e.X, e.Y)
		ring, err := savedMotionWords(r.r, "U158_90")
		if err != nil || r.code != 0xa || r.command[8] != 1 || moverWord(r.command, 2) != packed(point.X, point.Y) ||
			!slices.Equal(ring, []uint16{packed(hero.X, hero.Y), packed(point.X, point.Y)}) {
			t.Fatalf("patrol record: order %#x prepared %d point %#x ring %x %v", r.code, r.command[8], moverWord(r.command, 2), ring, err)
		}
		for k, mw := range []*mapWorld{f.live, cold} {
			for _, at := range []sim.CellPoint{point, {X: hero.X, Y: hero.Y}} {
				tickUntil(mw, 400, func() bool { e, _ := mw.world.Entity(hero.ID); return e.X == at.X && e.Y == at.Y })
				if e, _ := mw.world.Entity(hero.ID); e.X != at.X || e.Y != at.Y {
					t.Fatalf("world %d: the patrol is at (%d,%d), want its point %+v", k, e.X, e.Y, at)
				}
			}
		}
	})

	t.Run("support cast", func(t *testing.T) {
		engine, err := sav.EngineDocument(secondPageSave(t, f, app))
		if err != nil {
			t.Fatal(err)
		}
		doc, err := sav.DecodeDocumentData(engine)
		if err != nil {
			t.Fatal(err)
		}
		at := slices.IndexFunc(doc.Objects, func(r sav.DocumentRecordData) bool { return r.Class == "Human" })
		r := &doc.Objects[at]
		self, err := savedStructureValue(r, "Identity")
		if err != nil {
			t.Fatal(err)
		}
		mustSetRaw(r, "U50", []byte{0x17, 0, 0, 0})
		order, err := savedMotionRaw(r, "U158", 148)
		if err != nil {
			t.Fatal(err)
		}
		for _, prepared := range []byte{8, 0} {
			order[8], order[0x14] = prepared, 7
			binary.LittleEndian.PutUint32(order[0x28:], self)
			out, _, err := sav.DocumentInProfile(doc, sav.SecondGame, sav.ProfileKeeps{Commands: map[uint32]sav.CommandKeep{self: {Range: 1, PreparedSpell: 0x18, PreparedAt: 1234}}})
			if err != nil {
				t.Fatal(err)
			}
			command, err := savedMotionRaw(&out.Objects[at], "URaw184", 184)
			if err != nil {
				t.Fatal(err)
			}
			target := binary.LittleEndian.Uint32(command[0x28:])
			if command[8] != prepared || prepared == 8 && (target != self || command[0x14] != 7) || prepared == 0 && target != 0 ||
				command[0xa4] != 0x18 || binary.LittleEndian.Uint32(command[0xa8:]) != 1234 {
				t.Fatalf("prepared %d wrote +8=%d +14=%d +28=%#x +a4=%#x +a8=%d", prepared, command[8], command[0x14], target, command[0xa4], binary.LittleEndian.Uint32(command[0xa8:]))
			}
		}
	})
}
