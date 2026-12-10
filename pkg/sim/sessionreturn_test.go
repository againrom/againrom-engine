package sim

import (
	"slices"
	"testing"
)

func sessionMonster(id EntityID, owner, group uint32, x, y int32) Entity {
	e := outpostActor(id, owner, group, x, y)
	e.Mana, e.MaxMana = 7, 7
	return e
}

func sessionOutpostValues() OutpostMap {
	return OutpostMap{Rule: SessionOutpostRule}
}

type sessionReturnCase struct {
	name  string
	world func(t *testing.T, ents []Entity) *World
}

func sessionReturnCases() []sessionReturnCase {
	return []sessionReturnCase{
		{"first", func(t *testing.T, ents []Entity) *World { return scriptWorld(t, nil, ents) }},
		{"second", func(t *testing.T, ents []Entity) *World {
			return secondWorld(t, 1, Bounds{Width: 32, Height: 32}, nil, ents...)
		}},
	}
}

func sessionReturnEntities() []Entity {
	return []Entity{outpostActor(1, SelfSlot, 3, 9, 20), sessionMonster(2, 2, 7, 10, 10),
		sessionMonster(3, 2, 7, 13, 11), sessionMonster(4, 2, 8, 20, 20)}
}

func felledSteps(w *World, ids ...EntityID) {
	cmds := make([]Command, 0, len(ids))
	for _, id := range ids {
		i := indexOfEntity(w.entities, id)
		cmds = append(cmds, Damage(id, w.entities[i].HP+3))
	}
	Step(w, cmds)
}

// groupStanding is owner 2's living bound members of the group.
func groupStanding(w *World, group uint32) []Entity {
	var out []Entity
	if g := w.outpostGroup(2, group); g != nil {
		for _, m := range g.Members {
			if i := indexOfEntity(w.entities, m.Entity); m.Bound && i >= 0 && w.entities[i].Alive() {
				out = append(out, w.entities[i])
			}
		}
	}
	return out
}

// stepsUntilBack steps until the group has want living members.
func stepsUntilBack(w *World, limit int, group uint32, want int) int {
	for n := 1; n <= limit; n++ {
		Step(w, nil)
		if len(groupStanding(w, group)) == want {
			return n
		}
	}
	return limit + 1
}

// sessionLimit is a bound on steps that spans several of the game's
// countdowns.
func sessionLimit(w *World, countdowns int) int {
	return int(w.game.outpost.sessionReload+4) * scriptCycle * countdowns
}

// The first game counts 120 phase-12 steps from the step its Group lists no
// member, at the last teardown, builds at the 121st, around the members'
// mean cell at their larger extent, as new actors beside the old bodies
// (MISSION-112, MISSION-113). The second game returns each member under its
// own id on its own cell 60 passes after decay stage 3 (DIV-5300).
func TestSessionOutpostsReturnAGroupOnceEveryMemberIsDown(t *testing.T) {
	for _, c := range sessionReturnCases() {
		t.Run(c.name, func(t *testing.T) {
			w := c.world(t, sessionReturnEntities())
			first := c.name == "first"
			w.DeclareOutposts(sessionOutpostValues())
			reload := int(w.game.outpost.sessionReload)
			o := outpostOf(t, w, 2, 7)
			if o.Reload != map[bool]int32{false: 60, true: 120}[first] || len(o.Members) != 2 ||
				o.Radius != map[bool]uint8{false: 0, true: 3}[first] || first && (o.X != 11 || o.Y != 10) {
				t.Fatalf("Outpost %+v", o)
			}
			felledSteps(w, 2, 3)
			empty, waited := 0, 0
			for n := 1; n <= sessionLimit(w, 4) && waited == 0; n++ {
				Step(w, nil)
				if empty == 0 && !w.outpostListsMember(&o, true) {
					empty = n
				}
				if len(groupStanding(w, 7)) == 2 {
					waited = n
				}
			}
			if min := reload * scriptCycle; waited < min || waited > min*3 {
				t.Fatalf("the group stood again after %d steps, want about %d", waited, min)
			}
			if span := waited - empty; first && (span <= reload*scriptCycle || span > (reload+1)*scriptCycle) {
				t.Fatalf("built %d steps after the Group emptied, want the 121st phase-12 step", span)
			}
			for k, e := range groupStanding(w, 7) {
				want := sessionReturnEntities()[1+k]
				if e.HP != want.MaxHP || e.Mana != want.MaxMana {
					t.Fatalf("member %d health %d mana %d", e.ID, e.HP, e.Mana)
				}
				if !first && (e.ID != want.ID || e.X != want.X || e.Y != want.Y) {
					t.Fatalf("member %d at %d,%d, want %d at %d,%d", e.ID, e.X, e.Y, want.ID, want.X, want.Y)
				}
				if first && (e.ID == 2 || e.ID == 3 || e.X < 10 || e.X > 13 || e.Y < 9 || e.Y > 12) {
					t.Fatalf("member %d at %d,%d, want a new actor around 11,10", e.ID, e.X, e.Y)
				}
			}
			if first && (indexOfEntity(w.entities, 2) < 0 || indexOfEntity(w.entities, 3) < 0) {
				t.Fatal("the old bodies left the decay ladder at the build")
			}
		})
	}
}

func TestSessionOutpostsKeepAGroupWithOneMemberAlive(t *testing.T) {
	for _, c := range sessionReturnCases() {
		t.Run(c.name, func(t *testing.T) {
			w := c.world(t, sessionReturnEntities())
			w.DeclareOutposts(sessionOutpostValues())
			felledSteps(w, 2)
			if n := stepsUntilBack(w, sessionLimit(w, 3), 7, 2); n <= sessionLimit(w, 3) {
				t.Fatalf("member 2 came back after %d steps while member 3 stood", n)
			}
		})
	}
}

// A member whose cell another unit holds is placed nowhere and stays away
// until the cell is free (R2-ENGINE-531, R2-ENGINE-1818).
func TestSessionOutpostsReturnAMemberOnlyOnceItsCellIsFree(t *testing.T) {
	for _, c := range sessionReturnCases() {
		t.Run(c.name, func(t *testing.T) {
			w := c.world(t, sessionReturnEntities())
			w.DeclareOutposts(sessionOutpostValues())
			felledSteps(w, 4)
			for n := 0; n < 4000; n++ {
				if i := indexOfEntity(w.entities, 4); i < 0 || w.entities[i].Decay >= decayDarkStage {
					break
				}
				Step(w, nil)
			}
			held := outpostActor(9, SelfSlot, 3, 20, 20)
			hid, err := w.createActor(held, nil, [12]ItemInstance{}, 20, 20, nearestFreeCell(20, 20), true, actorCreationProfile{})
			if err != nil {
				t.Fatal(err)
			}
			if i := indexOfEntity(w.entities, hid); i < 0 || w.entities[i].X != 20 || w.entities[i].Y != 20 {
				t.Fatalf("the blocker did not stand on 20,20 (id %d)", hid)
			}
			limit := sessionLimit(w, 4)
			if n := stepsUntilBack(w, limit, 8, 1); n <= limit {
				t.Fatalf("the member came back after %d steps while its cell was taken", n)
			}
			if !w.remove([]EntityID{hid}) {
				t.Fatal("remove the blocker")
			}
			if n := stepsUntilBack(w, limit, 8, 1); n > limit {
				t.Fatal("the group did not come back once its cell was free")
			}
			if e := groupStanding(w, 8)[0]; e.X != 20 || e.Y != 20 {
				t.Fatalf("member came back at %d,%d, want its own cell 20,20", e.X, e.Y)
			}
		})
	}
}

func TestWithoutTheSessionRuleADeadGroupStaysDown(t *testing.T) {
	for _, c := range sessionReturnCases() {
		t.Run(c.name, func(t *testing.T) {
			w := c.world(t, sessionReturnEntities())
			w.DeclareOutposts(OutpostMap{})
			felledSteps(w, 2, 3)
			if n := stepsUntilBack(w, sessionLimit(w, 3), 7, 2); n <= sessionLimit(w, 3) {
				t.Fatalf("a campaign group came back after %d steps", n)
			}
		})
	}
}

func returnedIDs(t *testing.T, m OutpostMap) []EntityID {
	t.Helper()
	w := secondWorld(t, 1, Bounds{Width: 32, Height: 32}, nil, outpostActor(1, SelfSlot, 3, 9, 20),
		outpostActor(0, 2, 7, 10, 10), outpostActor(3, 2, 7, 13, 11))
	w.DeclareOutposts(m)
	felledSteps(w, 0, 3)
	for range 4000 {
		Step(w, nil)
	}
	var ids []EntityID
	for _, e := range w.entities {
		ids = append(ids, e.ID)
	}
	return ids
}

func TestCampaignOutpostGivesAnIDZeroMemberANewID(t *testing.T) {
	campaign := returnedIDs(t, OutpostMap{Runs: true})
	if slices.Contains(campaign, 0) || len(campaign) != 3 {
		t.Fatalf("campaign ids %v, want a new id for member 0", campaign)
	}
	if session := returnedIDs(t, sessionOutpostValues()); !slices.Contains(session, 0) {
		t.Fatalf("session ids %v, want member 0 kept", session)
	}
}
