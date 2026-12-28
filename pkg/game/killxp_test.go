package game

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/sim"
)

func TestKillExperienceExampleThroughMidFightRestore(t *testing.T) {
	entries, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"killxp"})
	if err != nil {
		t.Fatal(err)
	}
	t.Run("editor check", func(t *testing.T) {
		x, editor := noMapEditor(t)
		dir := filepath.Join(t.TempDir(), "killxp")
		if err := os.CopyFS(dir, os.DirFS(entries[0].Dir)); err != nil {
			t.Fatal(err)
		}
		if err := x.SetMod(dir); err != nil {
			t.Fatal(err)
		}
		_, must := editorMCP(t, editor)
		at := map[string]any{"at": "mod/scripts"}
		must("open", at)
		report := commandReport(t, must("check", at))
		lines := fmt.Sprint(report["lines"])
		if report["error"] != nil || !strings.Contains(lines, "rule on_experience: killxp/") || !strings.Contains(lines, "rule on_kill: killxp/") {
			t.Fatal(report)
		}
	})
	for _, game := range []struct {
		base                  string
		dialect               sim.ScriptDialect
		fighterMain, mageMain int32
	}{{"rom1-en", sim.ScriptROM1, 0, 0}, {"rom2-ru", sim.ScriptROM2, 1, 2}} {
		fighter := sim.Entity{ID: 1, Owner: sim.SelfSlot, TypeID: sim.HumanTypeID, Humanoid: true, GainsXP: true,
			HP: 100, MaxHP: 100, X: 4, Y: 4, MainSkill: game.fighterMain, XPSlot: 1, Mind: 24, AttackCharge: 3, AttackRelax: 1, DamageBase: 20, Reach: 1, AlwaysHits: true}
		enemy := sim.Entity{ID: 2, Owner: 3, TypeID: 70, HP: 30, MaxHP: 30, XPValue: 40, X: 5, Y: 4, DyingTime: 1}
		t.Run(game.base+"/party lockstep", func(t *testing.T) {
			killExperiencePeers(t, entries, game.base, game.dialect, fighter, enemy)
		})
		for _, scenario := range []string{"killer", "party", "party at cap", "killer zero", "party zero"} {
			t.Run(game.base+"/"+scenario, func(t *testing.T) {
				credit, variant, _ := strings.Cut(scenario, " ")
				atCap := scenario == "party at cap"
				target := enemy
				if variant == "zero" {
					target.XPValue = 0
				}
				flags := []mod.SettingFlag{{Mod: "killxp", Key: "credit", Value: credit}}
				var trace []string
				res, err := modrt.Load(entries, game.base, flags, modrt.Options{Report: func(s string) { t.Error(s) }, Trace: func(s string) { trace = append(trace, s) }})
				if err != nil {
					t.Fatal(err)
				}
				script, err := sim.NewExtendedScript(game.dialect, 100, nil, nil, nil)
				if err != nil {
					t.Fatal(err)
				}
				hero := fighter
				mage := hero
				mage.ID, mage.Y, mage.MainSkill, mage.XPSlot, mage.MaxMana = 3, 7, game.mageMain, 0, 20
				mage.TypeID = sim.HeroTypeID(true, false)
				for _, slot := range []int{2, 3} {
					mage.Skill[slot], mage.SkillXP[slot] = 1, res.Rules.SkillXP(1)
				}
				hire := hero
				hire.ID, hire.Y = 4, 9
				capped := hero
				capped.ID, capped.Y, capped.Skill[1] = 5, 11, res.Rules.SkillCap()
				capped.SkillXP[1] = res.Rules.SkillXP(capped.Skill[1])
				if atCap {
					hero.Skill, hero.SkillXP = capped.Skill, capped.SkillXP
				}
				ids := []sim.EntityID{5, 3, 1}
				if scenario == "party zero" {
					ids = append(ids, hire.ID)
					capped.Skill, capped.SkillXP = hero.Skill, hero.SkillXP
				}
				w, err := sim.NewScriptedWorld(33, sim.Bounds{Width: 16, Height: 16}, sim.ModeCanonical, nil, []sim.Entity{hero, target, mage, hire, capped}, script)
				if err != nil {
					t.Fatal(err)
				}
				w.SetMainHeroes(ids)
				w.SetRules(res.Rules)
				cmds := []sim.Command{sim.Attack(1, 2)}
				var cold *sim.World
				var got []sim.TextEvent
				for range 4096 {
					report := sim.StepReported(w, cmds)
					cmds = nil
					if cold != nil {
						sim.Step(cold, nil)
						if cold.Hash() != w.Hash() {
							t.Fatalf("restore or observation changed tick %d", report.Tick)
						}
					}
					if len(report.Texts) > 0 {
						got = report.Texts
						break
					}
					if e, _ := w.Entity(2); cold == nil && e.HP == 10 {
						if h, _ := w.Entity(1); h.SkillXP != hero.SkillXP {
							t.Fatal("blow paid", h.SkillXP)
						}
						raw, err := w.MarshalBinary()
						if err != nil {
							t.Fatal(err)
						}
						cold = new(sim.World)
						if err := cold.UnmarshalBinary(raw); err != nil {
							t.Fatal(err)
						}
						cold.SetRules(res.Rules)
						cold.SetMainHeroes(ids)
					}
				}
				if cold == nil || !strings.Contains(strings.Join(trace, "\n"), "on_experience blow") {
					t.Fatal("missing blow", trace)
				}
				h, _ := w.Entity(1)
				m, _ := w.Entity(3)
				soldier, _ := w.Entity(4)
				full, _ := w.Entity(5)
				if soldier.SkillXP != hire.SkillXP || full.SkillXP != capped.SkillXP {
					t.Fatal("unexpected gain for hero 4 or 5", soldier.SkillXP, full.SkillXP)
				}
				wantHero, wantMage := int32(42), int32(0)
				wantWords := []string{"+42 XP"}
				first := sim.EntityID(1)
				if strings.Contains(strings.Join(trace, "\n"), "skill at its limit") != atCap {
					t.Fatal("skill limit trace", trace)
				}
				if variant == "zero" {
					wantHero, wantWords = 1, []string{"+1 XP"}
				} else if atCap {
					first = 3
					wantHero, wantMage = 0, 42
				} else if credit == "party" {
					wantHero, wantMage = 21, 21
					wantWords = []string{"+21 XP", "+21 XP"}
				}
				var words []string
				for i, event := range got {
					if event.Target != first+sim.EntityID(2*i) || event.Text.RGB != 0x60ff90 || !event.Text.AutoSide || event.Text.Rise != 3 {
						t.Fatalf("text %+v", event)
					}
					words = append(words, event.Text.Words)
				}
				if h.SkillXP[1]-hero.SkillXP[1] != wantHero || m.SkillXP[2]-mage.SkillXP[2] != wantMage || m.SkillXP[3] != mage.SkillXP[3] || !slices.Equal(words, wantWords) {
					t.Fatalf("hero %v mage %v words %v trace %v", h.SkillXP, m.SkillXP, words, trace)
				}
			})
		}
	}
}

func killExperiencePeers(t *testing.T, entries []mod.Entry, base string, dialect sim.ScriptDialect, fighter, enemy sim.Entity) {
	t.Helper()
	a, b, _ := lockstepFixturePair(t)
	players, _ := a.world.CurrentPlayers()
	rows, present := a.world.PlayerParticipants()
	ids := []sim.EntityID{1, 2, 3, 4}
	var party []mapload.PartyMember
	var units []sim.Entity
	for i, id := range ids {
		h := fighter
		h.ID, h.Owner, h.Mind = id, uint32(1+i/2), 30
		h.X, h.Y = 20, 20+int32(i/2)*12+int32(i%2)*4
		units = append(units, h)
		party = append(party, mapload.PartyMember{Owner: h.Owner, PlayerCharacter: true})
	}
	for i, value := range []int32{32, 16} {
		e := enemy
		e.ID, e.X, e.Y, e.XPValue = sim.EntityID(5+i), 21, units[2*i].Y, value
		units = append(units, e)
	}
	var payments [][]string
	newWorld := func() *sim.World {
		t.Helper()
		flags := []mod.SettingFlag{{Mod: "killxp", Key: "credit", Value: "party"}}
		peerIndex := len(payments)
		payments = append(payments, nil)
		res, err := modrt.Load(entries, base, flags, modrt.Options{Report: func(s string) { t.Error(s) }, Trace: func(s string) {
			if strings.Contains(s, " on_kill payment receiver ") {
				payments[peerIndex] = append(payments[peerIndex], s)
			}
		}})
		if err != nil {
			t.Fatal(err)
		}
		script, err := sim.NewExtendedScript(dialect, 100, nil, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		w, err := sim.NewScriptedWorld(33, sim.Bounds{Width: worldFixtureW, Height: worldFixtureH}, sim.ModeCanonical, nil, units, script)
		if err != nil {
			t.Fatal(err)
		}
		w.SetBuildRules(sim.BuildRules{SessionMap: true, GameType: sim.GameCooperative})
		w.SetRules(res.Rules)
		return w
	}
	peer := func(fixture *mapWorld) *mapWorld {
		t.Helper()
		w := newWorld()
		if err := w.RestoreCurrentPlayers(players, rows, present); err != nil {
			t.Fatal(err)
		}
		setPartyWords(partyEntered, w, party, ids, true)
		mw := newMapWorld(w, nil, nil, fixture.view)
		mw.bindLockstep(fixture.lockstep)
		return mw
	}
	a, b = peer(a), peer(b)
	b.view.ToggleDamageNumerals()
	showA, _ := a.view.DamageNumerals()
	showB, _ := b.view.DamageNumerals()
	if a.localSlot != sim.SelfSlot || b.localSlot != 2 || !showA || showB {
		t.Fatal("expected two local players with different numeral settings")
	}
	var joined *mapWorld
	advance := func() {
		t.Helper()
		s := a.lockstep
		turn := s.nextTurn
		if joined != nil {
			s.receive()
			for _, slot := range s.players {
				joined.lockstep.take([]TurnPacket{s.packets[turn][slot]})
			}
			if ticks, _ := joined.tryLockstepTurn(); ticks != LockstepTurnTicks {
				t.Fatalf("joiner ran %d ticks on turn %d", ticks, turn)
			}
		}
		lockstepAdvancePair(t, a, b, 1)
		hash := a.world.Hash()
		if got := b.world.Hash(); got != hash {
			t.Fatalf("turn %d peer hash %#x, host %#x", turn, got, hash)
		}
		if joined != nil && joined.world.Hash() != hash {
			t.Fatalf("turn %d joiner hash %#x, host %#x", turn, joined.world.Hash(), hash)
		}
	}
	var shares [4]int32
	for i, mw := range []*mapWorld{a, b} {
		if i == 1 {
			joined = joinKillExperienceFight(t, a, b.localSlot, newWorld(), party, ids)
		}
		killer, target := ids[2*i], sim.EntityID(5+i)
		if victim, ok := a.world.Entity(target); !ok || victim.HP != enemy.HP {
			t.Fatalf("target %d hurt before the order", target)
		}
		mw.strike(uint32(killer), uint32(target))
		if len(mw.pending) != 1 || mw.pending[0].Player != mw.localSlot {
			t.Fatalf("player %d attack queue %v", mw.localSlot, mw.pending)
		}
		for turn := 0; ; turn++ {
			if turn == 128 {
				t.Fatalf("player %d did not earn a kill", mw.localSlot)
			}
			advance()
			victim, present := a.world.Entity(target)
			if turn < LockstepCommandDelay && (!present || victim.HP != enemy.HP) {
				t.Fatalf("target %d hurt before the order arrived", target)
			}
			killed := !present || victim.CorpseDecayed
			if killed {
				share := []int32{20, 10}[i]
				shares[2*i], shares[2*i+1] = share, share
			}
			for j, id := range ids {
				hero, ok := a.world.Entity(id)
				want := fighter.SkillXP
				want[1] = shares[j]
				if !ok || hero.SkillXP != want {
					t.Fatalf("tick %d hero %d XP %v, want %v", a.world.Tick(), id, hero.SkillXP, want)
				}
			}
			if killed {
				if len(payments[0]) != 2*(i+1) || !slices.Equal(payments[0], payments[1]) || joined != nil && !slices.Equal(payments[0][2:], payments[2]) {
					t.Fatal("payments differ across peers", payments)
				}
				break
			}
		}
	}
}

func joinKillExperienceFight(t *testing.T, host *mapWorld, slot uint32, w *sim.World, party []mapload.PartyMember, ids []sim.EntityID) *mapWorld {
	t.Helper()
	raw, err := host.world.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	m := runningMap{world: raw, Words: host.world.SessionWords(), Hash: host.world.Hash(), Party: party, IDs: ids,
		Turn: host.lockstep.nextTurn, Pace: host.lockstep.paceAt, Clocks: host.strikeClocks()}
	packet, err := m.pack()
	if err != nil {
		t.Fatal(err)
	}
	received, err := unpackRunningMap(packet)
	if err != nil {
		t.Fatal(err)
	}
	w.SetNetworkSession(true)
	if err := received.restore(w, nil); err != nil {
		t.Fatal(err)
	}
	humans := w.HumanOwners()
	s, err := emptyTurnSchedule(slot, humans, NewLoopbackTransport(humans).Endpoint(slot))
	if err != nil {
		t.Fatal(err)
	}
	s.nextTurn, s.entering = received.Turn, slot
	s.takePace(received.Pace + 1)
	joined := newMapWorld(w, nil, nil, worldFixtureViewer(t, lockstepFixtureMap()))
	joined.bindLockstep(s)
	received.Clocks.restore(joined)
	if w.Hash() != m.Hash {
		t.Fatal("join changed the world")
	}
	return joined
}
