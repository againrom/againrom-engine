package rules

// SpellGame selects one game's spell effect rules. The zero value is the
// first game's.
type SpellGame uint8

const (
	SpellGameFirst SpellGame = iota
	SpellGameSecond
)

// EffectMotion is how one driver update moves a spell effect.
type EffectMotion uint8

const (
	// EffectTravel steps toward the aim point: the driver's default arm.
	EffectTravel EffectMotion = iota
	// EffectFollow stands at the target's point on an update that finds its
	// target and writes no position on one that does not (UNIT-559).
	EffectFollow
	// EffectStill writes no position.
	EffectStill
	// EffectPath writes no position and draws a point list.
	EffectPath
)

// EffectFrame is which frame an update writes.
type EffectFrame uint8

const (
	// FrameHalf is (counter/2) mod Phases, and 0 without phases.
	FrameHalf EffectFrame = iota
	// FrameCounter is the counter itself.
	FrameCounter
	// FrameCounterLess1 is the counter minus one.
	FrameCounterLess1
	// FrameRamp takes RampFrame for counters 1..13 and keeps the frame
	// otherwise.
	FrameRamp
	// FrameResolvedOne is 1 on an update that resolves its target and
	// FrameHalf otherwise.
	FrameResolvedOne
	// FrameFoundCounter is the counter on an update that resolves its target
	// and writes no frame otherwise.
	FrameFoundCounter
)

// EffectDrive is one identifier's update arm.
type EffectDrive struct {
	Motion EffectMotion
	Frame  EffectFrame
}

// TargetMark is the mark a projectile picture's resolved actor call leaves
// on its target.
type TargetMark uint8

const (
	TargetMarkNone TargetMark = iota
	TargetMarkHeal
	TargetMarkDrainLife
	// TargetMarkHeld appends one element of the picture's kind held at
	// 0xffff, with no by-kind check, on each resolved call (MAGIC-MARK-060).
	TargetMarkHeld
)

// PictureCapability is one projectile picture's row: its target mark, its
// update arm, Unbound, that its original-SAV continuation's picture-specific
// consumers are not run, SoundPhase, the action phase whose
// update plays its spell sound (0 for none), and Deformation, the background
// deformation draw.
type PictureCapability struct {
	Picture     int32
	Mark        TargetMark
	Drive       EffectDrive
	Unbound     bool
	SoundPhase  int32
	Deformation bool
	// FirePhase and BurnPhase are the phases at which its driver lights the
	// cells and blackens the ground, 0 for never (MAGIC-948, ANIM-103).
	FirePhase, BurnPhase int32
}

var (
	followHalf  = EffectDrive{EffectFollow, FrameHalf}
	followFirst = EffectDrive{EffectFollow, FrameResolvedOne}
	pathRamp    = EffectDrive{EffectPath, FrameRamp}
	followFound = EffectDrive{EffectFollow, FrameFoundCounter}
)

// The first game's rows (ANIM-143, ANIM-149, ANIM-PHASECLOCK-028,
// MAGIC-BOLTSTILL-072, MAGIC-MARK-060) and the second game's
// (R2-ENGINE-447, R2-ENGINE-992, R2-ENGINE-994). A picture no row names
// takes the zero row.
var pictureCapabilities = [...][]PictureCapability{
	SpellGameFirst: {
		{Picture: 7, Deformation: true},
		{Picture: 13, Unbound: true, FirePhase: 4, BurnPhase: 8},
		{Picture: 18, Mark: TargetMarkHeld, Drive: followHalf, Unbound: true},
		{Picture: 20, Mark: TargetMarkHeal, Drive: followFirst, Unbound: true},
		{Picture: 24, Mark: TargetMarkHeld, Drive: followHalf, Unbound: true},
		{Picture: 28, Mark: TargetMarkHeld, Drive: followHalf, Unbound: true},
		{Picture: 30, Mark: TargetMarkDrainLife, Drive: followFirst, Unbound: true},
		{Picture: 34, Drive: pathRamp},
		{Picture: 36, Drive: pathRamp, Unbound: true},
		{Picture: 40, Mark: TargetMarkHeld, Drive: followHalf, Unbound: true},
		{Picture: 44, Mark: TargetMarkHeld, Drive: followHalf, Unbound: true},
		{Picture: 48, Mark: TargetMarkHeld, Drive: followHalf, Unbound: true},
		{Picture: 51, Drive: EffectDrive{EffectTravel, FrameCounter}, Unbound: true, SoundPhase: 8},
		{Picture: 52, Mark: TargetMarkHeld, Drive: followHalf, Unbound: true},
		{Picture: 54, Mark: TargetMarkHeld, Drive: followHalf, Unbound: true},
		{Picture: 56, Mark: TargetMarkHeld, Drive: followHalf, Unbound: true},
		{Picture: 60, Drive: EffectDrive{EffectStill, FrameCounterLess1}},
		{Picture: 62, Mark: TargetMarkHeld, Drive: followHalf, Unbound: true},
		{Picture: 64, Mark: TargetMarkHeld, Drive: followHalf, Unbound: true},
	},
	SpellGameSecond: {
		{Picture: 7, Deformation: true},
		{Picture: 13, FirePhase: 4, BurnPhase: 8},
		{Picture: 16, Drive: followFound},
		{Picture: 20, Drive: followFound},
		{Picture: 23, Drive: EffectDrive{EffectStill, FrameCounter}},
		{Picture: 24, Drive: followFound},
		{Picture: 28, Drive: pathRamp},
		{Picture: 30, Drive: pathRamp},
		{Picture: 34, Drive: followFound},
		{Picture: 44, Drive: followFound},
		{Picture: 46, Drive: followFound},
		{Picture: 48, Drive: followFound},
		{Picture: 50, Drive: followFound},
		{Picture: 54, Drive: EffectDrive{EffectStill, FrameCounterLess1}},
		{Picture: 56, Mark: TargetMarkHeal, Drive: followFound},
		{Picture: 60, Mark: TargetMarkDrainLife, Drive: followFound},
		{Picture: 62, Drive: followFound},
		{Picture: 64, Drive: followFound},
		{Picture: 66, Drive: followFound},
	},
}

// PictureCapabilityOf is projectile picture's row in game; a brought spell's
// picture takes the row it has in the spell's own game.
func PictureCapabilityOf(game SpellGame, picture int32) PictureCapability {
	if from, own, ok := broughtPicture(game, picture); ok {
		row := PictureCapabilityOf(from, own)
		row.Picture = picture
		return row
	}
	if int(game) < len(pictureCapabilities) {
		for _, row := range pictureCapabilities[game] {
			if row.Picture == picture {
				return row
			}
		}
	}
	return PictureCapability{Picture: picture}
}

// EffectDriveOf is the update arm identifier id takes in game.
func EffectDriveOf(game SpellGame, id int32) EffectDrive {
	return PictureCapabilityOf(game, id).Drive
}

// rampFrames is the frame FrameRamp writes for counters 1..13.
var rampFrames = [...]int32{4, 3, 2, 1, 0, 1, 2, 1, 0, 1, 2, 3, 4}

// RampFrame is FrameRamp's frame at counter, and false outside 1..13.
func RampFrame(counter int32) (int32, bool) {
	if counter < 1 || counter > int32(len(rampFrames)) {
		return 0, false
	}
	return rampFrames[counter-1], true
}

// EffectFrameAt is the frame drive writes at counter for a sheet of phases
// frames. It answers false for FrameRamp outside its counters and for
// FrameFoundCounter on an unresolved update, where the frame stays.
func EffectFrameAt(frame EffectFrame, counter int32, phases uint16, resolved bool) (int32, bool) {
	switch frame {
	case FrameRamp:
		return RampFrame(counter)
	case FrameFoundCounter:
		return counter, resolved
	case FrameCounter:
		return counter, true
	case FrameCounterLess1:
		return counter - 1, true
	case FrameResolvedOne:
		if resolved {
			return 1, true
		}
	}
	if phases == 0 {
		return 0, true
	}
	return (counter / 2) % int32(phases), true
}
