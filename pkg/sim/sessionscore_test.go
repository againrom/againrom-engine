package sim

import (
	"testing"
)

// testRuneCarrier has a hero take the enemy's rune with a scroll beside it:
// neither the scroll nor his three refused spells act, others still do. The
// return counts at the hero's cell alone, the rune falls with any unit of his
// player and goes home by itself once it lay too long. The session pass over
// its limit leaves a rune at its start and takes the one a hired unit dropped,
// which then comes home the same way (R2-ENGINE-6438).
func testRuneCarrier(t *testing.T, carrier, other uint32) {
	t.Helper()
	haste := secondRow(SpellRule{ID: 21, TargetsUnit: true, SpellDuration: 5, EffectKind: EffectSpeed, EffectMode: EffectDuration})
	haste.Arm = 24
	a, b, hired := spEnt(1, 12, 12), spEnt(2, 6, 6), spEnt(3, 2, 3)
	a.Owner, b.Owner, hired.Owner = carrier, other, carrier
	a.TypeID, b.TypeID, hired.TypeID = HumanTypeID, HumanTypeID, PersistHigh
	w := spSecondWorld(t, 1, []SpellRule{haste}, a, b, hired)
	w.SeatHuman(carrier)
	w.SeatHuman(other)
	w.build = BuildRules{SessionRounds: true, SessionMap: true, SessionPickupActs: true, GameType: GameTeamplay, FlagScore: 5,
		StartCells: [2]CellPoint{{X: 2, Y: 2}, {X: 12, Y: 12}}}
	names := map[uint16]string{0x0e01: "Scroll Haste", 0x0e02: runeNames[0], 0x0e03: runeNames[1]}
	w.innMap.Rewards.Name = func(code uint16) string { return names[code] }
	w.innMap.Rewards.Named = func(name string) (ItemInstance, bool) {
		for code, n := range names {
			if n == name {
				return ItemInstance{Code: code}, true
			}
		}
		return ItemInstance{}, false
	}
	w.markReady(carrier)
	w.markReady(other)
	w.pourSack(12, 12, 0, []ItemInstance{{Code: 0x0e01, Kind: 4, Effects: []ItemEffect{{Kind: 41, Operand: 21 | 50<<16}}}})
	if _, outcome := w.PickUpSackUnderfoot(1); outcome != SackPickupTaken || w.score.Runes[1] != (runeState{Laid: true, Held: true, Carrier: carrier}) {
		t.Fatalf("the taking: outcome %v, runes %+v", outcome, w.score.Runes)
	}
	if bag, _ := w.Carried(1); len(bag) != 0 || len(w.attached) != 0 {
		t.Errorf("the carrier's scroll left bag %#x and effects %+v", bag, w.attached)
	}
	for _, spell := range []struct {
		arm   uint16
		stops bool
	}{{26, true}, {20, true}, {15, true}, {24, false}} {
		rule := SpellRule{ID: 21, Arm: spell.arm}
		if w.runeStopsCast(0, rule) != spell.stops || w.runeStopsCast(1, rule) {
			t.Errorf("spell arm %d: the carrier's cast stops %v, the other player's %v", spell.arm, w.runeStopsCast(0, rule), w.runeStopsCast(1, rule))
		}
	}
	at := func() (CellPoint, bool) {
		for _, s := range w.sacks {
			if team, ok := w.sackRune(s); ok && team == 1 {
				return CellPoint{X: s.X, Y: s.Y}, true
			}
		}
		return CellPoint{}, false
	}
	w.runePass()
	if w.score.Teams != [2]int32{} || !w.score.Runes[1].Held {
		t.Errorf("the hired unit at the start cell scored %v", w.score.Teams)
	}
	w.entities[2].X, w.entities[2].Y, w.entities[2].HP = 8, 8, -50
	awardKills(w, 3)
	for range runeLooseLimit {
		w.runePass()
	}
	if cell, _ := at(); cell != (CellPoint{X: 8, Y: 8}) {
		t.Errorf("the fallen carrier's rune lies at %v, want his cell", cell)
	}
	for x := int32(0); len(w.sacks) <= w.sackLimit(); x++ {
		w.pourSack(x, 0, 1, nil)
		w.keepSack(x, 0)
	}
	w.sessionSackPass()
	if _, lies := at(); lies || !w.sackAt(w.build.StartCells[0].X, w.build.StartCells[0].Y) {
		t.Errorf("over the limit the hired unit's rune lies %v, the one at its start %v", lies, w.sackAt(w.build.StartCells[0].X, w.build.StartCells[0].Y))
	}
	w.runePass()
	if cell, _ := at(); cell != w.build.StartCells[1] || w.score.Teams != [2]int32{} {
		t.Errorf("the rune left lying is at %v and the teams have %v, want it home for no points", cell, w.score.Teams)
	}
}

// The points of a session by its game type: a hero who kills a hero gains one,
// an ally's hero too; a hero killed by a monster, a person of the map or a
// hired man loses one; a hero who had fallen before his blow killed costs the
// dead unit's owner one, late in the round alone; any other death moves none.
// The limit and the time end an arena round alone, which clears the points and
// fells the players' living units. A cooperative session and a game whose
// server counts nothing keep no score.
func TestSessionScoreByGameType(t *testing.T) {
	const host, ally, foe = 16, 17, 18
	type points = [3]int32 // host, ally, foe
	heroes := []uint32{host, ally, foe}
	kill := func(w *World, dead, killer EntityID) {
		i := indexOfEntity(w.entities, dead)
		w.entities[i].HP, w.entities[i].KillCreditSource, w.entities[i].HasKillCredit = -50, killer, true
		awardKills(w, dead)
	}
	// Hero n is unit n+1; the guard is a person of the map's own Player 2, the
	// hired man the host's.
	const monster, guard, hired, computer = 4, 5, 6, 2
	for _, c := range []struct {
		name  string
		tick  uint64
		limit int32
		fall  EntityID // a unit fallen before the kills, its killer nobody
		kills [][2]EntityID
		want  points
		ends  RoundEndReason // of an arena, whose points are then 0
	}{
		{name: "a kill", tick: 9, kills: [][2]EntityID{{3, 1}}, want: points{1, 0, 0}},
		{name: "an ally's kill", tick: 9, kills: [][2]EntityID{{2, 1}}, want: points{1, 0, 0}},
		{name: "a death by a monster", tick: 9, kills: [][2]EntityID{{2, monster}}, want: points{0, -1, 0}},
		{name: "a monster's death", tick: 9, kills: [][2]EntityID{{monster, 1}}},
		{name: "a guard's death", tick: 9, kills: [][2]EntityID{{guard, 1}}},
		{name: "a death by a guard", tick: 9, kills: [][2]EntityID{{2, guard}}, want: points{0, -1, 0}},
		{name: "a hired man's death by a hero", tick: 9, kills: [][2]EntityID{{hired, 3}}},
		{name: "a hired man's death by a guard", tick: 9, kills: [][2]EntityID{{hired, guard}}},
		{name: "a death by a hired man", tick: 9, kills: [][2]EntityID{{3, hired}}, want: points{0, 0, -1}},
		{name: "a hired man's death by a fallen hero", tick: roundSettleTicks + 1, fall: 3, kills: [][2]EntityID{{hired, 3}}, want: points{-1, 0, 0}},
		{name: "a fallen killer early", tick: roundSettleTicks, fall: 1, kills: [][2]EntityID{{3, 1}}},
		{name: "a fallen killer late", tick: roundSettleTicks + 1, fall: 1, kills: [][2]EntityID{{3, 1}}, want: points{0, 0, -1}},
		{name: "the limit early", tick: roundSettleTicks, limit: 1, kills: [][2]EntityID{{3, 1}}, want: points{1, 0, 0}},
		{name: "the limit", tick: roundSettleTicks + 1, limit: 1, kills: [][2]EntityID{{3, 1}}, want: points{1, 0, 0}, ends: RoundScoreReached},
		{name: "the time", tick: 1000, kills: [][2]EntityID{{3, 1}}, want: points{1, 0, 0}, ends: RoundTimeOver},
	} {
		for _, game := range []GameType{GameCooperative, GameDeathmatch, GameTeamplay, GameArena, GameArena + 1} {
			ents := make([]Entity, 0, 4)
			for i, owner := range heroes {
				e := spEnt(EntityID(i+1), int32(2*i+2), 5)
				e.Owner, e.Humanoid = owner, true
				ents = append(ents, e)
			}
			beast, person, man := spEnt(monster, 12, 12), spEnt(guard, 4, 12), spEnt(hired, 8, 12)
			beast.Owner, person.Owner, man.Owner = computer, computer, host
			person.Humanoid, man.Humanoid = true, true
			w := secondWorld(t, 1, Bounds{Width: 16, Height: 16}, nil, append(ents, beast, person, man)...)
			for i, slot := range heroes {
				w.SeatHuman(slot)
				w.entities[i].TypeID = HumanTypeID
			}
			w.entities[4].TypeID, w.entities[5].TypeID = 15, 3
			w.build = BuildRules{SessionRounds: true, SessionMap: true, GameType: game, ScoreLimit: c.limit}
			if game > GameArena {
				w.build.SessionRounds, w.build.GameType = false, GameArena // the English server
			}
			if c.ends == RoundTimeOver {
				w.build.ArenaRoundTicks = 1000
			}
			w.tick, w.castObservation = c.tick, &castObs{}
			if c.fall != 0 {
				w.entities[indexOfEntity(w.entities, c.fall)].HP = -50
			}
			for _, k := range c.kills {
				kill(w, k[0], k[1])
			}
			w.arenaRoundPass()
			end, want := w.castObservation.round, c.want
			counts, arena := game != GameCooperative && game <= GameArena, game == GameArena
			if !counts || arena && c.ends != 0 {
				want = points{}
			}
			if got := w.score.Points[computer]; got != 0 {
				t.Errorf("%s, game type %d: the computer player has %d points", c.name, game, got)
			}
			for i, slot := range heroes {
				if got := w.score.Points[slot]; got != want[i] {
					t.Errorf("%s, game type %d: player %d has %d points, want %d", c.name, game, slot, got, want[i])
				}
			}
			if ends := arena && c.ends != 0; !ends {
				if end.Reason != 0 {
					t.Errorf("%s, game type %d ended a round for reason %d", c.name, game, end.Reason)
				}
			} else if end.Reason != c.ends || len(end.Scores) != 3 || end.Scores[0].Player != host || end.Scores[0].Points != 1 ||
				w.entities[0].Alive() || w.entities[1].Alive() || w.entities[5].Alive() || !w.entities[3].Alive() || !w.entities[4].Alive() || w.score.RoundStart != c.tick {
				t.Errorf("%s: the round ended as %+v with units %d %d %d at tick %d", c.name, end, w.entities[0].HP, w.entities[1].HP, w.entities[3].HP, w.score.RoundStart)
			}
		}
	}
	testRuneCarrier(t, host, foe)

	// Teamplay's sums: a hero killed by a monster costs his team a point, but
	// killed by the other team's map Player he gives that team one and keeps his.
	w := secondWorld(t, 1, Bounds{Width: 16, Height: 16}, nil)
	w.SeatHuman(host)
	w.SeatHuman(ally)
	w.build = BuildRules{GameType: GameTeamplay, TeamOwners: [2]uint32{2, 3}}
	w.monsterKill(host, 2)
	w.monsterKill(host, 3)
	w.monsterKill(ally, 2)
	w.monsterKill(ally, 9)
	if w.score.Teams != [2]int32{0, 0} || w.score.Points[host] != -1 || w.score.Points[ally] != -1 {
		t.Errorf("teams %v, the players %d and %d", w.score.Teams, w.score.Points[host], w.score.Points[ally])
	}
	w.monsterKill(ally, 2)
	w.monsterKill(host, 2)
	if w.score.Teams != [2]int32{0, 0} || w.score.Points[host] != -2 || w.score.Points[ally] != -1 {
		t.Errorf("teams %v, the players %d and %d", w.score.Teams, w.score.Points[host], w.score.Points[ally])
	}

	var back *World
	w, back = secondWorld(t, 1, Bounds{Width: 16, Height: 16}, nil), secondWorld(t, 1, Bounds{Width: 16, Height: 16}, nil)
	bare := w.Hash()
	w.score = sessionScore{Teams: [2]int32{0, 5}, RoundStart: 60}
	// The host draws level with the foe and stays behind him, also in a save.
	w.score.set(foe, 7)
	w.score.set(ally, -2)
	w.score.set(host, 7)
	if ranks := w.score.ranks(); ranks[0] != foe || ranks[1] != host || ranks[len(ranks)-1] != ally {
		t.Errorf("the rows stand as %v, want %d, %d and %d last", ranks, foe, host, ally)
	}
	w.score.Ready[ally] = true
	w.score.Runes[1] = runeState{Laid: true, Held: true, Carrier: 3, Loose: 9}
	b, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if err := back.UnmarshalBinary(b); err != nil || back.score != w.score {
		t.Errorf("the score came back as %+v, %v", back.score, err)
	}
	if h, j := w.Hash(), back.Hash(); h != j || h == bare {
		t.Errorf("the loaded World hashes to %#x, want %#x, and not %#x of a World without a score", j, h, bare)
	}
}

// R2-ENGINE-6587: on a map for several players a creature killed by a hero
// pays his player its experience value. A person, a creature's kill, a fallen
// killer and a map for one pay nothing.
func TestACreatureKilledOnASessionMapPaysGold(t *testing.T) {
	const hero, wolf, bear, guard = 1, 2, 3, 4
	for _, c := range []struct {
		name         string
		session      bool
		dead, killer EntityID
		fallen       bool
		want         uint32
	}{
		{"a hero's kill", true, wolf, hero, false, 140},
		{"a map for one", false, wolf, hero, false, 100},
		{"a creature's kill", true, wolf, bear, false, 100},
		{"a person's death", true, guard, hero, false, 100},
		{"a fallen killer", true, wolf, hero, true, 100},
	} {
		h, a, b, g := spEnt(hero, 2, 2), spEnt(wolf, 4, 4), spEnt(bear, 6, 6), spEnt(guard, 8, 8)
		h.Owner, a.Owner, b.Owner, g.Owner = 1, 2, 1, 2
		h.TypeID, a.TypeID, b.TypeID, g.TypeID = HumanTypeID, 66, 67, PersistHigh
		g.Humanoid = true
		a.XPValue, g.XPValue = 40, 40
		w := spWorld(t, 1, nil, h, a, b, g)
		w.build.SessionMap = c.session
		if !w.SetPurse(1, 100) {
			t.Fatal("no purse for player 1")
		}
		i := indexOfEntity(w.entities, c.dead)
		w.entities[i].HP, w.entities[i].KillCreditSource, w.entities[i].HasKillCredit = -50, c.killer, true
		if c.fallen {
			w.entities[0].HP = -5
		}
		awardKills(w, c.dead)
		if got := w.Purse(1); got != c.want {
			t.Errorf("%s: purse %d, want %d", c.name, got, c.want)
		}
	}
}
