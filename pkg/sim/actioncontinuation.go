package sim

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
	"sort"

	"againrom/pkg/scriptprofile"
)

// ActionContinuations is a typed boundary for unfinished native actions. It
// contains neither world bytes nor a second entity population. The receiving
// world must already own the actors, terrain, item registry and spell rules.
// Entity and object handles are local addresses; the SAV adapter translates
// them through explicit document bindings before calling RestoreActions.
type ActionContinuations struct {
	SessionVersion uint32
	ActorTraversal *[]EntityID `json:",omitempty"`
	Actors         []ActorContinuation
	Books          []BookContinuation
	Scrolls        []ScrollCast
	Scripts        []ScriptCast
	Reservations   ActionReservations
	Healing        []ActionHealingPolicy
	EffectCasters  []AttachedEffectCaster
	StructureUses  []StructureUse `json:",omitempty"`
	// AutoCast holds each Player slot's stored setting byte; zero reads the
	// default. A supplement without it leaves the World's settings.
	AutoCast []byte `json:",omitempty"`
}

type AttachedEffectCaster struct {
	Target, Caster EntityID
	Spell          uint16
	HasCaster      bool
	Script         bool `json:",omitempty"`
}
type ActionHealingPolicy struct {
	Present bool
	Percent uint32
}

type ActorContinuation struct {
	Entity                                                      EntityID
	X, Y, TargetX, TargetY                                      int32
	HasTarget, OffMap                                           bool
	Stall                                                       uint8
	Transit, TransitTotal                                       uint16
	Stride                                                      NativeStride
	GroupSpeed, Facing, DesiredFacing, TurnRemaining, TurnTotal uint8
	TurnState                                                   *TurnState `json:",omitempty"`
	ImportedMotion                                              bool
	MotionIssue                                                 string
	Route                                                       [][2]int32
	ActorState                                                  uint8
	Retreat                                                     *RetreatContinuation `json:",omitempty"`
	AttackTarget                                                EntityID
	AttackTargetKind                                            AttackTargetKind
	HasAttackTarget                                             bool
	PendingAttackTarget                                         EntityID         `json:",omitempty"`
	PendingAttackTargetKind                                     AttackTargetKind `json:",omitempty"`
	HasPendingAttackTarget                                      bool             `json:",omitempty"`
	PendingAttackRow                                            QueuedRow        `json:",omitempty"`
	ClearPath                                                   uint8            `json:",omitempty"`
	PendingOrder                                                PendingOrder     `json:",omitempty"`
	AcquirePursuit                                              bool             `json:",omitempty"`
	PursuitIdle                                                 bool             `json:",omitempty"`
	Pursuit                                                     *PursuitSearch   `json:",omitempty"`
	Walk                                                        *WalkRefresh     `json:",omitempty"`
	AttackPhase                                                 AttackPhase
	AttackCountdown                                             int32
	CastWait                                                    uint16
	AutoSpells                                                  AutoSpells `json:"AutoSpell"`
	ActionClock                                                 ActionClock
	FlightRun                                                   *FlightRun `json:",omitempty"`
	TeleportPrepared                                            uint64     `json:",omitempty"`
	// BlessPrepared is Entity.blessPrepared, which pauses the support level for
	// blessPauseTicks; an older file has none past them.
	BlessPrepared uint64 `json:",omitempty"`
	// Summoner is the caster whose summoned limit the actor counts against.
	Summoner                                           *EntityID `json:",omitempty"`
	ClientClassFixed                                   bool      `json:",omitempty"`
	Withdraw, Wimpy                                    int32
	PatrolHeadX, PatrolHeadY, PatrolTailX, PatrolTailY int32
	PatrolLeg                                          uint8
	PostX, PostY                                       int32
	EscortTarget                                       EntityID
	HasEscortTarget                                    bool
	EscortRange                                        uint8
	EscortOrder                                        uint8 `json:",omitempty"`
	EscortTurnPending                                  bool  `json:",omitempty"`
	CommandGroup                                       uint32
	Order                                              *ActionOrderContinuation
	ProfileBasis                                       *CurrentProfileBasis
	Current                                            *ActorCurrentContinuation
}
type ActorCurrentContinuation struct {
	Class             *int32            `json:",omitempty"`
	NativeBasis       *NativeActorBasis `json:",omitempty"`
	AdmittedBookSpell uint16            `json:",omitempty"`
	RotationSpeed     int32
	WeaponSpell       uint16
	WeaponSpellLevel  int32
	WeaponSpellSource WeaponSpellSource
	HeldCastSpell     uint16 `json:",omitempty"`
	HeldCastLevel     int32  `json:",omitempty"`
	SprayAtStart      bool   `json:",omitempty"`
	SpellFX           uint16
	SpellFXSpell      uint8
}
type ActionOrderContinuation struct {
	State                               uint32
	Authored                            bool
	RepairStage, Inner, Progress, Retry uint8
	Ordinal                             *uint32 `json:",omitempty"`
	AbsentSpellKey                      *uint32 `json:",omitempty"`
	// Strike is the order's second-game blow record and pursuit stamp.
	Strike *SavedStrike `json:",omitempty"`
	// Settled is the cell the walk ends at in place of the order's own.
	Settled uint16 `json:",omitempty"`
	// NotStoodDown withdraws the stand-down mark a LOAD derives from the
	// order's state word, StoodDown states one it does not derive.
	NotStoodDown bool     `json:",omitempty"`
	StoodDown    bool     `json:",omitempty"`
	FallenSlot   uint8    `json:",omitempty"`
	FallenTarget EntityID `json:",omitempty"`
	// Projected lists the order bytes the writer projects from typed
	// current state (a victim's minted key, a reach) over the World's own
	// order bytes. LOAD restores the World's bytes while the file still
	// holds the projected ones; an edited file keeps its own.
	Projected []ActionOrderBytes `json:",omitempty"`
}

// ActionOrderBytes is one run of order bytes at At: Wire as the file holds
// it, World as the World held it.
type ActionOrderBytes struct {
	At          uint8
	Wire, World []byte
}

// restoreProjected puts back the World's order bytes over a run the file
// still holds as written.
func (c *ActionOrderContinuation) restoreProjected(o *SavedActorOrder) error {
	for _, run := range c.Projected {
		n := len(run.Wire)
		if n == 0 || n != len(run.World) || int(run.At)+n > len(o.Raw) {
			return fmt.Errorf("sim: invalid projected order bytes")
		}
		if bytes.Equal(o.Raw[run.At:int(run.At)+n], run.Wire) {
			copy(o.Raw[run.At:], run.World)
		}
	}
	return nil
}

// BookPhaseApproach is the BookContinuation phase of a creature's retained
// cast order that is out of range and walking toward its victim.
const BookPhaseApproach = uint8(bookApproach)

// BookPhaseRefused is the phase of a player's cast order whose way was
// refused and that the next AI pass arms again.
const BookPhaseRefused = uint8(bookRefused)

type BookContinuation struct {
	Caster, Target                   EntityID
	Spell                            uint16
	X, Y                             int32
	Remaining, Phase, Progress       uint8
	Complete, AtCell, Retained, Paid bool
	Repeats, Unbidden                bool `json:",omitempty"`
	// Flight is the actor's cast in flight when a draw rewrote the order
	// under it; nil when it follows the order. SAV carries it in the actor
	// fields, not in the continuation.
	Flight *ActorCast `json:"-"`
}

// Only the objects exclusively held by an unfinished action are carried here.
// Children also reachable from ordinary holdings retain their shared identity
// through the adapter's binding map, rather than being copied on LOAD.
type ActionReservations struct {
	ItemRoots []SavedItemRoot
	Items     []SavedItemObject
	Effects   []SavedEffectObject
	Spells    []SavedSpellObject
}

func (w *World) Actions() ActionContinuations {
	a := ActionContinuations{SessionVersion: 2, Scrolls: w.ScrollCasts(), Scripts: w.ScriptCasts(), EffectCasters: make([]AttachedEffectCaster, 0, len(w.attached)), StructureUses: w.StructureUses()}
	traversal := w.ActorTraversal()
	if traversal == nil {
		traversal = []EntityID{}
	}
	a.ActorTraversal = &traversal
	ordinals := map[EntityID]uint32{}
	for i, row := range w.savedGroups.Orders {
		ordinals[row.Entity] = uint32(i)
	}
	for _, e := range w.attached {
		if indexOfEntity(w.entities, e.Target) < 0 {
			continue
		}
		a.EffectCasters = append(a.EffectCasters, AttachedEffectCaster{e.Target, e.Caster, e.Spell, e.HasCaster, e.Script})
	}
	listWidth := w.playerListWidth()
	for _, p := range w.autoHealing[:listWidth] {
		a.Healing = append(a.Healing, ActionHealingPolicy{p.Present, p.Percent})
	}
	for _, s := range w.autoCastSetting[:listWidth] {
		if s.Level() != 0 {
			for _, s := range w.autoCastSetting[:listWidth] {
				a.AutoCast = append(a.AutoCast, byte(s))
			}
			break
		}
	}
	for _, e := range w.entities {
		var retreat *RetreatContinuation
		if e.Retreat != (RetreatContinuation{}) {
			control := e.Retreat
			retreat = &control
		}
		basis, class := e.CurrentProfileBasis, e.Class
		m := w.motionFor(e.ID)
		issue := ""
		if m != nil {
			issue = m.Issue
		}
		var order *ActionOrderContinuation
		var turn *TurnState
		if e.TurnState.Present {
			state := e.TurnState
			turn = &state
		}
		if o := w.savedOrder(e.ID); o != nil {
			ordinal := ordinals[e.ID]
			order = &ActionOrderContinuation{State: o.State, Authored: o.Authored, RepairStage: o.RepairStage, Inner: o.Raw[8], Progress: o.Raw[9], Retry: o.Raw[0x15], Ordinal: &ordinal, Settled: o.settled, FallenSlot: o.FallenSlot, FallenTarget: o.FallenTarget}
			if derived := w.savedGroups.atStandDown(o); derived != o.stoodDown {
				order.NotStoodDown, order.StoodDown = derived, o.stoodDown
			}
			if s := w.orderState(&e); (s.booked() || s.refused() || s.queued) && binary.LittleEndian.Uint32(o.Raw[0x30:]) == 0 {
				absent := uint32(0)
				order.AbsentSpellKey = &absent
			}
			if o.Strike != (SavedStrike{}) {
				k := o.Strike
				order.Strike = &k
			}
		}
		thresholds := e.RetreatThresholds()
		a.Actors = append(a.Actors, ActorContinuation{
			Entity: e.ID, X: e.X, Y: e.Y, TargetX: e.TargetX, TargetY: e.TargetY,
			HasTarget: e.HasTarget, OffMap: e.OffMap, Stall: e.Stall, Retreat: retreat,
			Transit: e.Transit, TransitTotal: e.TransitTotal, Stride: e.Stride,
			GroupSpeed: e.GroupSpeed, Facing: e.Facing, DesiredFacing: e.DesiredFacing,
			TurnRemaining: e.TurnRemaining, TurnTotal: e.TurnTotal, TurnState: turn, ImportedMotion: m != nil && m.Current, MotionIssue: issue,
			Route: w.Route(e.ID), ActorState: e.ActorState, AttackTarget: e.AttackTarget,
			AttackTargetKind: e.AttackTargetKind, HasAttackTarget: e.HasAttackTarget,
			PendingAttackTarget: e.PendingAttackTarget, PendingAttackTargetKind: e.PendingAttackTargetKind, HasPendingAttackTarget: e.HasPendingAttackTarget,
			PendingAttackRow: e.PendingAttackRow, ClearPath: e.ClearPath, PendingOrder: e.PendingOrder,
			AcquirePursuit: e.AcquirePursuit, PursuitIdle: e.PursuitIdle,
			AttackPhase: e.AttackPhase, AttackCountdown: e.AttackCountdown, ClientClassFixed: e.ClientClassFixed,
			CastWait: e.CastWait, AutoSpells: e.AutoSpells, ActionClock: e.ActionClock,
			Withdraw: thresholds.Withdraw, Wimpy: thresholds.Wimpy, PatrolHeadX: e.PatrolHeadX, PatrolHeadY: e.PatrolHeadY,
			PatrolTailX: e.PatrolTailX, PatrolTailY: e.PatrolTailY, PatrolLeg: e.PatrolLeg,
			PostX: e.PostX, PostY: e.PostY, EscortTarget: e.EscortTarget,
			HasEscortTarget: e.HasEscortTarget, EscortRange: e.EscortRange, CommandGroup: e.CommandGroup, Order: order, ProfileBasis: &basis,
			EscortOrder: e.EscortOrder, EscortTurnPending: e.EscortTurnPending,
			Current: &ActorCurrentContinuation{Class: &class, AdmittedBookSpell: e.AdmittedBookSpell, RotationSpeed: e.RotationSpeed, WeaponSpell: e.WeaponSpell, WeaponSpellLevel: e.WeaponSpellLevel, WeaponSpellSource: e.WeaponSpellSource, HeldCastSpell: e.HeldCastSpell, HeldCastLevel: e.HeldCastLevel, SpellFX: e.SpellFX, SpellFXSpell: e.SpellFXSpell},
		})
		a.Actors[len(a.Actors)-1].Current.SprayAtStart = w.sprayAtStart(e)
		if e.Pursuit.Held {
			a.Actors[len(a.Actors)-1].Pursuit = moverBodies[w.game.movers].supplementPursuit(e.Pursuit)
		}
		if e.Walk != (WalkRefresh{}) {
			r := e.Walk
			a.Actors[len(a.Actors)-1].Walk = &r
		}
		a.Actors[len(a.Actors)-1].TeleportPrepared = e.teleportPrepared
		if e.summonKey != 0 {
			caster := e.summonKey - 1
			a.Actors[len(a.Actors)-1].Summoner = &caster
		}
		a.Actors[len(a.Actors)-1].BlessPrepared = e.blessPrepared
		if e.FlightRun.Active {
			run := e.FlightRun
			a.Actors[len(a.Actors)-1].FlightRun = &run
		}
		if e.NativeBasis.HasValues() {
			native := w.nativeBasisNow(e)
			a.Actors[len(a.Actors)-1].Current.NativeBasis = &native
		}
	}
	a.SessionVersion = 2
	for _, c := range w.bookCasts {
		b := BookContinuation{c.Caster, c.Target, c.Spell, c.X, c.Y, c.Remaining, uint8(c.Phase), c.Progress, c.Complete, c.AtCell, c.Retained, c.Paid, c.Repeats, c.Unbidden, nil}
		if c.HoldsFlight {
			f := c.Flight
			b.Flight = &f
		}
		a.Books = append(a.Books, b)
	}
	if r := w.SavedObjects(); r != nil {
		children := map[SavedObjectID]bool{}
		worn := map[uint64]bool{}
		for _, p := range w.PositionReservations() {
			worn[p.Handle] = true
		}
		for _, row := range r.Items {
			session := false
			for _, at := range r.Locations(row.ID) {
				if at.Owner.Kind == SavedOwnerSession && !worn[at.Owner.SessionHandle] {
					session = true
					a.Reservations.ItemRoots = append(a.Reservations.ItemRoots, SavedItemRoot{row.ID, at.Owner})
				}
			}
			if !session {
				continue
			}
			a.Reservations.Items = append(a.Reservations.Items, row)
			for _, id := range row.Effects {
				children[id] = true
			}
			children[row.Spell] = true
		}
		for _, row := range r.Effects {
			if children[row.ID] {
				a.Reservations.Effects = append(a.Reservations.Effects, row)
			}
		}
		for _, row := range r.Spells {
			if children[row.ID] {
				a.Reservations.Spells = append(a.Reservations.Spells, row)
			}
		}
	}
	return a
}

// RemapActors translates every typed endpoint, including removed targets. The
// boolean argument distinguishes the structure namespace from actor IDs.
func (a *ActionContinuations) RemapActors(ref func(EntityID, bool) (EntityID, error)) error {
	apply := func(id *EntityID, structure bool) error {
		n, err := ref(*id, structure)
		if err == nil {
			*id = n
		}
		return err
	}
	if a.ActorTraversal != nil {
		for i := range *a.ActorTraversal {
			if err := apply(&(*a.ActorTraversal)[i], false); err != nil {
				return err
			}
		}
	}
	for i := range a.Actors {
		v := &a.Actors[i]
		if err := apply(&v.Entity, false); err != nil {
			return err
		}
		if v.HasAttackTarget {
			if err := apply(&v.AttackTarget, v.AttackTargetKind == AttackTargetStructure); err != nil {
				return err
			}
		}
		if v.HasPendingAttackTarget {
			if err := apply(&v.PendingAttackTarget, v.PendingAttackTargetKind == AttackTargetStructure); err != nil {
				return err
			}
		}
		if v.Pursuit != nil && v.Pursuit.Held {
			if err := apply(&v.Pursuit.Victim, false); err != nil {
				return err
			}
		}
		if v.PendingOrder.Kind == PendingActorCast {
			if err := apply(&v.PendingOrder.Target, false); err != nil {
				return err
			}
		}
		if v.Summoner != nil {
			// A copy: the rows of two populations may share the word.
			caster := *v.Summoner
			if err := apply(&caster, false); err != nil {
				return err
			}
			v.Summoner = &caster
		}
		if v.HasEscortTarget {
			if err := apply(&v.EscortTarget, false); err != nil {
				return err
			}
		}
	}
	for i := range a.Books {
		c := &a.Books[i]
		if err := apply(&c.Caster, false); err != nil {
			return err
		}
		if !c.AtCell {
			if err := apply(&c.Target, false); err != nil {
				return err
			}
		}
		if c.Flight != nil && !c.Flight.AtCell {
			// A cast in flight whose target is gone names none.
			f := *c.Flight
			if apply(&f.Target, false) != nil {
				f.Target = 0
			}
			c.Flight = &f
		}
	}
	for i := range a.EffectCasters {
		e := &a.EffectCasters[i]
		if err := apply(&e.Target, false); err != nil {
			return err
		}
		if e.HasCaster {
			if err := apply(&e.Caster, false); err != nil {
				return err
			}
		}
	}
	for i := range a.Scrolls {
		c := &a.Scrolls[i]
		if err := apply(&c.Caster, false); err != nil {
			return err
		}
		if !c.AtCell {
			if err := apply(&c.Target, false); err != nil {
				return err
			}
		}
	}
	for i := range a.Scripts {
		if c := &a.Scripts[i]; c.HasSource && apply(&c.Source, false) != nil {
			// A spell whose source is gone is nobody's.
			c.Source, c.HasSource = 0, false
		}
		if a.Scripts[i].AtUnit {
			if err := apply(&a.Scripts[i].Target, false); err != nil {
				return err
			}
		}
	}
	for i := range a.StructureUses {
		use := &a.StructureUses[i]
		if err := apply(&use.Entity, false); err != nil {
			return err
		}
		structure := EntityID(use.Structure)
		if err := apply(&structure, true); err != nil {
			return err
		}
		use.Structure = StructureID(structure)
	}
	return nil
}

// RestoreActions installs a complete action population atomically, after the
// SAV actors/objects have been imported and before a gameplay tick. Validation
// uses the same native invariants as an ordinary current World, not a LOAD-time
// action completion or a recomputation from speed, mana or donor operands.
func (w *World) RestoreActions(a ActionContinuations, objects map[SavedObjectID]SavedObjectID) error {
	_, held, _ := w.SavedGroups()
	return w.restoreActions(a, objects, held)
}

// restoreActions takes loaded, the orders the document import installed. A
// row without an order removes the actor's order, except that a living
// patroller of a Player's Group keeps a patrol order: no World holds one
// without it, and a row written while it was missing is not evidence that
// the patrol ended. That order is PatrolOrder over its loaded order bytes.
func (w *World) restoreActions(a ActionContinuations, objects map[SavedObjectID]SavedObjectID, loaded []SavedActorOrder) error {
	if len(a.Actors) != len(w.entities) {
		var got, want []EntityID
		for _, e := range a.Actors {
			got = append(got, e.Entity)
		}
		for _, e := range w.entities {
			want = append(want, e.ID)
		}
		return fmt.Errorf("sim: incomplete current action actor population: %v, want %v", got, want)
	}
	n := *w
	if a.EffectCasters != nil {
		// An effect without a row has no caster: an older save kept a second
		// effect of a spell out of play and wrote none for it.
		if err := n.restoreEffectCasters(a.EffectCasters); err != nil {
			return err
		}
	}
	// A list is the game's width, or the first game's for a save written
	// before the second game's relation was widened.
	if !playerListLen(len(a.Healing), n.players()) {
		return fmt.Errorf("sim: incomplete current autohealing policy")
	}
	n.autoHealing = [scriptprofile.MaxPlayers]autoHealingPolicy{}
	for i, p := range a.Healing {
		if !p.Present && p.Percent != 0 {
			return fmt.Errorf("sim: absent current autohealing policy has a value")
		}
		n.autoHealing[i] = autoHealingPolicy{p.Present, p.Percent}
	}
	if len(a.AutoCast) != 0 && !playerListLen(len(a.AutoCast), n.players()) {
		return fmt.Errorf("sim: incomplete current automatic-casting settings")
	}
	if len(a.AutoCast) != 0 {
		n.autoCastSetting = [scriptprofile.MaxPlayers]AutoCastSetting{}
	}
	for i, b := range a.AutoCast {
		if b != 0 && !n.SetAutoCast(uint32(i), AutoCastSetting(b)) {
			return fmt.Errorf("sim: invalid current automatic-casting setting %#x", b)
		}
	}
	n.entities, n.routes = slices.Clone(w.entities), slices.Clone(w.routes)
	n.savedMotion = cloneActorMotions(w.savedMotion)
	n.cellRecords = slices.Clone(w.cellRecords)
	n.savedCellRecords = slices.Clone(w.savedCellRecords)
	n.savedGroups = cloneSavedGroups(w.savedGroups)
	n.savedObjects = w.savedObjects.Clone()
	seen := map[EntityID]bool{}
	var patrols []SavedActorOrder
	for _, v := range a.Actors {
		i := indexOfEntity(n.entities, v.Entity)
		if i < 0 || seen[v.Entity] {
			return fmt.Errorf("sim: invalid current action actor binding")
		}
		seen[v.Entity] = true
		e := &n.entities[i]
		if v.ProfileBasis != nil {
			if *v.ProfileBasis > ProfileNativeRetired {
				return fmt.Errorf("sim: invalid current profile basis")
			}
			e.CurrentProfileBasis = *v.ProfileBasis
		}
		if v.Current != nil {
			c := v.Current
			e.NativeBasis = NativeActorBasis{}
			if c.NativeBasis != nil {
				if e.ActorLoad.Source.Class != 0 || !c.NativeBasis.HasValues() {
					return fmt.Errorf("sim: invalid current native actor basis owner")
				}
				if err := c.NativeBasis.Validate(); err != nil {
					return err
				}
				e.NativeBasis = *c.NativeBasis
			}
			if !w.admitsSpellID(int(c.AdmittedBookSpell)) {
				return fmt.Errorf("sim: invalid admitted book selection")
			}
			e.AdmittedBookSpell = c.AdmittedBookSpell
			if c.Class != nil {
				e.Class = *c.Class
			}
			e.RotationSpeed, e.WeaponSpell, e.WeaponSpellLevel, e.WeaponSpellSource = c.RotationSpeed, c.WeaponSpell, c.WeaponSpellLevel, c.WeaponSpellSource
			e.HeldCastSpell, e.HeldCastLevel = c.HeldCastSpell, c.HeldCastLevel
			e.SpellFX, e.SpellFXSpell = c.SpellFX, c.SpellFXSpell
		}
		e.X, e.Y, e.OffMap = v.X, v.Y, v.OffMap
		e.restoreMovement(v)
		if err := n.restoreAction(e, v); err != nil {
			return err
		}
		e.AutoSpells, e.ActionClock = v.AutoSpells, v.ActionClock
		e.SetRetreatThresholds(RetreatThresholds{Withdraw: v.Withdraw, Wimpy: v.Wimpy})
		e.ClientClassFixed = v.ClientClassFixed
		if (v.Current == nil || !v.Current.SprayAtStart) && n.sprayAtStart(*e) && !n.swingHasRay(*e) {
			e.HeldCastSpell, e.HeldCastLevel = e.WeaponSpell, e.WeaponSpellLevel
		}
		if v.Order != nil {
			if o := n.savedOrder(e.ID); o != nil {
				if err := o.restoreContinuation(v.Order, n.entities); err != nil {
					return err
				}
				if v.Order.NotStoodDown || v.Order.StoodDown {
					o.stoodDown = v.Order.StoodDown
				}
			}
		} else {
			n.savedGroups.Orders = slices.DeleteFunc(n.savedGroups.Orders, func(o SavedActorOrder) bool { return o.Entity == e.ID })
			if o, ok := unstatedPatrolOrder(*e, loaded); ok {
				patrols = append(patrols, o)
			}
		}
		n.routes[i] = v.routeCells()
		if m := n.motionFor(e.ID); m != nil {
			if v.ImportedMotion {
				m.Current = true
				m.Issue = v.MotionIssue
			} else {
				if v.MotionIssue == "" {
					// The saving World stepped this actor natively and held its
					// Mover record; the World takes it from the loaded bytes.
					mover := m.Mover
					n.savedMotion.Motions = slices.DeleteFunc(n.savedMotion.Motions, func(m SavedActorMotion) bool { return m.Entity == e.ID })
					n.adoptMover(*e, &mover)
					for j := range n.cellRecords {
						c := &n.cellRecords[j]
						for layer := 0; layer < 2; layer++ {
							slot := motionSlot(c, layer)
							if slot.Bound && slot.Entity == e.ID {
								if slot.Key == 0 || slot.Key != binary.LittleEndian.Uint32(c.Payload[4+4*layer:]) ||
									(e.SourceBinding.Identity != 0 && slot.Key != e.SourceBinding.Identity) {
									return fmt.Errorf("sim: saved actor cell %04x has an invalid typed slot", c.Cell)
								}
								*slot = SavedActorSlot{Key: slot.Key}
								n.syncCurrentCellActor(c.Cell, layer, *slot)
							}
						}
					}
				} else {
					m.Current, m.Active, m.Issue = false, false, v.MotionIssue
				}
			}
		} else if v.ImportedMotion {
			return fmt.Errorf("sim: current action lost its imported motion")
		}
		e.endLeftPatrol()
		if err := movementFault(*e); err != nil {
			return err
		}
		if err := n.actionFault(*e); err != nil {
			return err
		}
		if err := n.searchFault(*e); err != nil {
			return err
		}
	}
	if err := restoreActionOrderOrdinals(n.savedGroups, a.Actors); err != nil {
		return err
	}
	if len(patrols) != 0 {
		n.savedGroups.Orders = append(n.savedGroups.Orders, patrols...)
	}
	if err := n.restoreBooks(a.Books); err != nil {
		return err
	}
	n.casts = nil
	for _, c := range a.Scripts {
		if err := n.restoreScriptCast(c); err != nil {
			return err
		}
	}
	if err := n.restoreActionReservations(&a, objects); err != nil {
		return err
	}
	n.scrollCasts = a.Scrolls
	slices.SortStableFunc(n.scrollCasts, scrollOrder)
	if err := n.restoreStructureUses(a.StructureUses); err != nil {
		return err
	}
	if err := n.scrollsFault(); err != nil {
		return err
	}
	if a.ActorTraversal != nil {
		if err := n.restoreActionActorTraversal(*a.ActorTraversal); err != nil {
			return err
		}
	} else {
		n.RebuildLoadedActorTraversal()
	}
	for _, e := range n.entities {
		p := e.PendingOrder
		if !p.IsCastRow() {
			continue
		}
		if order := n.savedOrder(e.ID); order != nil {
			target, reach := uint32(0), uint8(0)
			if p.Kind == PendingActorCast {
				target = n.currentActionKey(p.Target, AttackTargetUnit)
			}
			if p.Spell >= 1 && p.Spell <= BookWireSlots {
				values := BookSlotValues(n.rules, e, n.spells)
				reach = values[p.Spell-1].Range
			}
			spell := binary.LittleEndian.Uint32(order.Raw[0x30:])
			order.Raw = ProjectCastOrderOperands(order.Raw, target, spell, p.X, p.Y, reach, p.Kind == PendingCellCast)
		}
	}
	n.normaliseSavedTargetOrders()
	if _, err := n.MarshalBinary(); err != nil {
		return fmt.Errorf("sim: restored current actions: %w", err)
	}
	*w = n
	return nil
}

// restoreScriptCast puts c at the end of the script casts that wait.
func (w *World) restoreScriptCast(c ScriptCast) error {
	if c.FromX < 0 || c.FromX > 255 || c.FromY < 0 || c.FromY > 255 || c.ToX < 0 || c.ToX > 255 || c.ToY < 0 || c.ToY > 255 || c.Spell == 0 || c.Spell > 255 || c.Announced && !c.AtUnit || c.HasSource && !c.Script || !c.HasSource && c.Source != 0 {
		return fmt.Errorf("sim: invalid pending script cast")
	}
	w.casts = append(slices.Clone(w.casts), scriptCast{FromX: uint8(c.FromX), FromY: uint8(c.FromY), ToX: uint8(c.ToX), ToY: uint8(c.ToY), Spell: uint8(c.Spell), Power: c.Power, Target: c.Target, AtUnit: c.AtUnit, Announced: c.Announced,
		Script: c.Script, HasSource: c.HasSource, Source: c.Source})
	return nil
}

func (w *World) restoreActionReservations(a *ActionContinuations, shared map[SavedObjectID]SavedObjectID) error {
	r := w.savedObjects
	if a.SessionVersion > 2 {
		return fmt.Errorf("sim: invalid session root version")
	}
	if len(a.Reservations.Items) == 0 {
		for i, c := range a.Scrolls {
			if c.Item.ObjectID != 0 {
				id := shared[c.Item.ObjectID]
				if r == nil || id == 0 {
					return fmt.Errorf("sim: reserved scroll has no object")
				}
				row, ok := r.Item(id)
				handle := c.Reservation
				if handle == 0 && a.SessionVersion < 2 {
					handle = r.sessionHandle(id)
				}
				if !ok || !r.HasRoot(id, SavedObjectOwner{Kind: SavedOwnerSession, SessionHandle: handle}) || row.Value.Count != 1 {
					return fmt.Errorf("sim: reserved scroll has no session owner")
				}
				a.Scrolls[i].Item = row.Value.Instance()
				a.Scrolls[i].Reservation = handle
			}
		}
		return nil
	}
	if r == nil {
		return fmt.Errorf("sim: reservation has no object registry")
	}
	ids := map[SavedObjectID]SavedObjectID{}
	for old, id := range shared {
		ids[old] = id
	}
	mint := func(old SavedObjectID) (SavedObjectID, error) {
		if old == 0 || ids[old] != 0 {
			return 0, fmt.Errorf("sim: duplicate reserved object")
		}
		id, err := r.mint()
		if err == nil {
			ids[old] = id
		}
		return id, err
	}
	for _, row := range a.Reservations.Effects {
		if id := ids[row.ID]; id != 0 {
			v := r.effect(id)
			if v == nil || v.Retired || v.Value != row.Value {
				return fmt.Errorf("sim: reserved shared Effect differs")
			}
			continue
		}
		id, err := mint(row.ID)
		if err != nil {
			return err
		}
		row.ID, row.Origin, row.ExternalReferences = id, SavedObjectOrigin{Kind: SavedObjectGenerated}, 0
		r.Effects = append(r.Effects, row)
	}
	for _, row := range a.Reservations.Spells {
		if id := ids[row.ID]; id != 0 {
			v := r.spell(id)
			if v == nil || v.Retired || v.Value != row.Value {
				return fmt.Errorf("sim: reserved shared Spell differs")
			}
			continue
		}
		id, err := mint(row.ID)
		if err != nil {
			return err
		}
		row.ID, row.Origin, row.ExternalReferences = id, SavedObjectOrigin{Kind: SavedObjectGenerated}, 0
		r.Spells = append(r.Spells, row)
	}
	legacyRoots := []SavedItemRoot{}
	for _, row := range a.Reservations.Items {
		if row.Value.Count != 1 || row.Retired || row.InFlight != 0 {
			return fmt.Errorf("sim: invalid reserved item lifecycle/count")
		}
		oldID := row.ID
		if a.SessionVersion < 2 && row.Owner.Kind == SavedOwnerSession {
			legacyRoots = append(legacyRoots, SavedItemRoot{oldID, row.Owner})
			row.Owner = SavedObjectOwner{}
		}
		if row.Owner != (SavedObjectOwner{}) {
			return fmt.Errorf("sim: current reservation carries legacy owner")
		}
		id := ids[oldID]
		if id != 0 {
			v := r.item(id)
			expected := row.Value.Clone()
			expected.ObjectID = id
			if v == nil || !StackStateEqual(v.Value, expected) {
				return fmt.Errorf("sim: shared reserved Item differs")
			}
			continue
		}
		var err error
		id, err = mint(oldID)
		if err != nil {
			return err
		}
		row.ID, row.Value.ObjectID, row.Origin = id, id, SavedObjectOrigin{Kind: SavedObjectGenerated}
		row.Effects = slices.Clone(row.Effects)
		for i, old := range row.Effects {
			row.Effects[i] = ids[old]
			if row.Effects[i] == 0 {
				return fmt.Errorf("sim: missing reserved Effect")
			}
		}
		if row.Spell != 0 {
			row.Spell = ids[row.Spell]
			if row.Spell == 0 {
				return fmt.Errorf("sim: missing reserved Spell")
			}
		}
		r.Items = append(r.Items, row)
	}
	for _, root := range append(slices.Clone(a.Reservations.ItemRoots), legacyRoots...) {
		if root.Owner.Kind != SavedOwnerSession || ids[root.ID] == 0 {
			return fmt.Errorf("sim: invalid reservation root")
		}
		if !r.HasRoot(ids[root.ID], root.Owner) {
			if err := r.addRoot(ids[root.ID], root.Owner); err != nil {
				return err
			}
		}
	}

	for i := range a.Scrolls {
		c := &a.Scrolls[i]
		if c.Item.ObjectID == 0 {
			continue
		}
		c.Item.ObjectID = ids[c.Item.ObjectID]
		if c.Reservation == 0 && a.SessionVersion < 2 {
			c.Reservation = r.sessionHandle(c.Item.ObjectID)
		}
		if c.Item.ObjectID == 0 || !r.HasRoot(c.Item.ObjectID, SavedObjectOwner{Kind: SavedOwnerSession, SessionHandle: c.Reservation}) {
			return fmt.Errorf("sim: missing reserved scroll object")
		}
	}
	sort.Slice(r.Items, func(i, j int) bool { return r.Items[i].ID < r.Items[j].ID })
	sort.Slice(r.Effects, func(i, j int) bool { return r.Effects[i].ID < r.Effects[j].ID })
	sort.Slice(r.Spells, func(i, j int) bool { return r.Spells[i].ID < r.Spells[j].ID })
	return r.ValidateNoInFlight()
}
