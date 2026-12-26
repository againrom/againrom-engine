package sim

// GameType is the multiplayer session's srv.cfg mode (R2-ENGINE-4270).
type GameType uint8

const (
	GameCooperative GameType = iota
	GameDeathmatch
	GameTeamplay
	GameArena
)

// versus reports the two types players fight each other in on the server's
// rules: types 1 and 2 of its game type word.
func (g GameType) versus() bool { return g == GameDeathmatch || g == GameTeamplay }

// sessionBlessRules reports whether spells land under the Russian server's
// deathmatch and teamplay rules.
func (w *World) sessionBlessRules() bool {
	return w.build.SessionBless && w.build.GameType.versus()
}

// TakesDiplomacy reports whether the session takes a player's change of its
// relations: every map but a deathmatch or teamplay session under the Russian
// server's rule (R2-ENGINE-4488).
func (w *World) TakesDiplomacy() bool {
	return !w.build.SessionFixedDiplomacy || !w.build.SessionMap || !w.build.GameType.versus()
}

// BuildRules are install and session inputs, carried across decode but never encoded.
type BuildRules struct {
	GameType         GameType
	SessionMap       bool
	AppendAreaTarget bool
	// HeroBodyRaise: the corpse walk sets a hero body below decayHeroHP and
	// not consumed to decayHeroHP, so the ladder never removes it
	// (R2-ENGINE-1825).
	HeroBodyRaise bool
	// DeathSackCap: a death bag merges nothing into a cell's sack holding
	// this many entries or more, and its items are lost while its gold is
	// still added; 0 is no bound (R2-ENGINE-1828).
	DeathSackCap int
	// StraightCone: see the type.
	StraightCone StraightCone
	// OutpostSpread: the type-10 pass keeps the members' spread (R2-ENGINE-511).
	OutpostSpread bool
	// PoolUnitOnly: the reuse list passes over a Human or Humanoid body
	// (R2-ENGINE-7142).
	PoolUnitOnly bool
	// InnOwnerGroups: the Inn's group-kill offers skip the Inn owner's groups
	// (R2-ENGINE-537).
	InnOwnerGroups bool
	// InnPotionOwnStats: base.Profile's rule of that name.
	InnPotionOwnStats bool
	// InnEscortStepHandover: base.Profile's rule of that name.
	InnEscortStepHandover bool
	// InnEscortLateDeath: base.Profile's rule of that name.
	InnEscortLateDeath bool
	// InnSkillUnfloored: the skill word is the trained base plus the signed
	// modifier with no floor at zero (R2-ENGINE-3053, R2-ENGINE-3113).
	InnSkillUnfloored bool
	// InnEnchantOvershoot: the Inn's enchant step gives the whole cap below
	// the maximum and skips a piece at or above it (R2-ENGINE-4234).
	InnEnchantOvershoot bool
	// InnEnchantMark: the Inn's enchant step marks its worn candidates and
	// keeps the copy only when the displaced piece carries the mark
	// (R2-ENGINE-3890, R2-ENGINE-3891).
	InnEnchantMark bool
	// QuietSessionBlows: with SessionMap, a computer unit's weapon blow or
	// area damage on a player's unit leaves no attacker cell and no relation
	// change (R2-ENGINE-5611).
	QuietSessionBlows bool
	// SessionBless: the Russian server's deathmatch and teamplay spells: the
	// Bless multiplier and zero chance, and the effects that last by power
	// (R2-ENGINE-4263, R2-ENGINE-4264, R2-ENGINE-5615).
	SessionBless bool
	// SpeedModifierKept: base.Profile's rule of that name.
	SpeedModifierKept bool
	// SessionNoSkillAward: base.Profile's rule of that name.
	SessionNoSkillAward bool
	// SessionPickupActs: in deathmatch and teamplay some items act on the unit
	// that picks them up (sackActs, R2-ENGINE-4566).
	SessionPickupActs bool
	// SessionRounds: a competitive session keeps a score (KeepsScore), and an
	// arena round ends by time, after ArenaRoundTicks (R2-ENGINE-4583), or at
	// ScoreLimit points (R2-ENGINE-5760); 0 is no limit.
	SessionRounds   bool
	ArenaRoundTicks uint64
	ScoreLimit      int32
	// FlagScore is the points of a rune brought home in teamplay, and
	// StartCells where each team starts and its rune lies; two equal cells are
	// none (R2-ENGINE-5863).
	FlagScore  int32
	StartCells [2]CellPoint
	// TeamOwners are the slots of the map Players Red and Blue, whose units'
	// kills count for a team; 0 is none (R2-ENGINE-6145).
	TeamOwners [2]uint32
	// SessionFixedDiplomacy: the Russian server takes no diplomacy change in
	// deathmatch and teamplay (R2-ENGINE-4488).
	SessionFixedDiplomacy bool
	// SessionSackEighth: outside cooperative play the sack pass keeps an eighth
	// of the limit and puts out SuperScroll sacks (R2-ENGINE-4447,
	// R2-ENGINE-5621).
	SessionSackEighth bool
	// Path is the install's [Path Finding] route values; nil runs the shipped
	// ones (ShippedPathFinding). Like the rest it is input: it is not in the
	// world hash or the save, so a save loads under the values of the install
	// that opens it.
	Path *PathFinding
	// Scan is the install's [Scanning] value; nil runs the shipped one
	// (ShippedScanning). Input like Path.
	Scan *Scanning
	// MinimalGuardRange is the install's guard radius floor; nil runs the
	// shipped one. Input like Path.
	MinimalGuardRange *int32
}

// The bounds the loaded values keep: the sight tables hold shifts 1 to 8 (the
// seed shifts a 1/256 cell sight by 8 minus the shift).
const (
	MinSpeedMultiplier = 1
	MaxSpeedMultiplier = 255
	MinScanShift       = 1
	MaxScanShift       = 8
)

// Scanning is the [Scanning] value of the install's map.reg that the AI sight
// reads. The fog keeps the compiled shift (TERR-FOG-088).
type Scanning struct {
	// ScanShift is the fixed-point precision of the AI sight predicate.
	ScanShift int32
}

// ShippedScanning is the value both installs ship and the original's default
// when the key is missing.
func ShippedScanning() Scanning { return Scanning{ScanShift: sightShift} }

// scanShift is the AI sight shift the world runs under; a value outside the
// bounds (the loader refuses one) runs the shipped shift.
func (w *World) scanShift() int32 {
	if w.build.Scan == nil || w.build.Scan.ScanShift < MinScanShift || w.build.Scan.ScanShift > MaxScanShift {
		return sightShift
	}
	return w.build.Scan.ScanShift
}

// PathFinding is the route values of the install's map.reg section [Path
// Finding] that the walk and the search read. A key the file lacks holds its
// shipped value.
type PathFinding struct {
	// StaticScanAhead and DynamicScanAhead are the budget slacks of the far
	// and the near search.
	StaticScanAhead, DynamicScanAhead int32
	// StaticRefreshRate and DynamicRefreshRate are the counts above which a
	// stored route and a listed near step are searched again.
	StaticRefreshRate, DynamicRefreshRate int32
	// SpeedMultiplier multiplies a ground mover's speed in the rate law.
	SpeedMultiplier int32
	// DynamicByStaticLookup is the head distance past which the near search
	// aims at the head; StaticIsntNeeded the route length up to which it aims
	// at the route end.
	DynamicByStaticLookup, StaticIsntNeeded int32
}

// ShippedPathFinding is the values both installs ship and the original's
// defaults when a key is missing.
func ShippedPathFinding() PathFinding {
	return PathFinding{StaticScanAhead: 5, DynamicScanAhead: 3, StaticRefreshRate: 16, DynamicRefreshRate: 32, SpeedMultiplier: shippedSpeedMultiplier, DynamicByStaticLookup: 3, StaticIsntNeeded: 5}
}

// pathFinding is the route values the world runs under.
func (w *World) pathFinding() PathFinding {
	if w.build.Path == nil {
		return ShippedPathFinding()
	}
	return *w.build.Path
}

// SetBuildRules binds the map's inputs as one record.
func (w *World) SetBuildRules(r BuildRules) {
	// The constructor raised the guard radii under the rules it had; Groups
	// play has changed keep theirs.
	next := World{build: r}
	raise := next.guardFloor() != w.guardFloor() && w.groupsAsConstructed()
	w.build = r
	if raise {
		w.groups, w.savedGroups = w.freezeGroups(w.entities), w.constructedGroups(false)
	}
}

// BuildRules is the build's rules (SetBuildRules).
func (w *World) BuildRules() BuildRules { return w.build }
