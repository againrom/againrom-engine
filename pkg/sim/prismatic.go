package sim

// prismaticBodyPrimary reports a body aimed as Prismatic Spray's primary.
// A body is never the primary (owner, DIV-072); a fan already paid at
// admission has passed this gate and keeps its release.
func prismaticBodyPrimary(target Entity, rule SpellRule) bool {
	return spellArmOf(rule.arm()).prismatic && !target.Living()
}

// castGroup is the group whose shared sight chooses the secondaries:
// the caster's saved Group, else its command or map group, else the caster
// alone. A player order has already built a one-member command group.
func (w *World) castGroup(ci int) aiGroup {
	c := w.entities[ci]
	if g := w.savedGroupFor(c.ID); g != nil {
		if members, ok := w.savedLiving(g); ok && containsIndex(members, ci) {
			return aiGroup{owner: c.Owner, group: g.ID, members: members}
		}
	}
	members := w.groupLivingMembers(c.Owner, effectiveGroup(&c))
	if !containsIndex(members, ci) {
		members = []int{ci}
	}
	return aiGroup{owner: c.Owner, group: effectiveGroup(&c), members: members}
}

// footprintCoord is MAGIC-REACH-179's axis coordinate in 1/256 cell, u16 wide.
// Native actors are cell-centred, so the fraction byte is 128.
func footprintCoord(size uint8, at int32) int32 {
	return int32(uint16(((uint32(footprintSide(size)) + 2*uint32(at) + 511) << 7) + 128))
}

// edgeDistance is MAGIC-REACH-179's footprint-gap distance as a byte.
func edgeDistance(a, b *Entity) uint8 {
	return edgeDistanceCells(a.X, a.Y, a.TokenSize, b.X, b.Y, b.TokenSize)
}

func edgeDistanceCells(ax, ay int32, aSize uint8, bx, by int32, bSize uint8) uint8 {
	return edgeDistanceAt(int64(footprintCoord(aSize, ax)), int64(footprintCoord(aSize, ay)),
		int64(footprintCoord(bSize, bx)), int64(footprintCoord(bSize, by)),
		footprintSide(aSize), footprintSide(bSize))
}

func edgeDistanceAt(ax, ay, bx, by int64, as, bs int32) uint8 {
	gap := func(ca, cb int64) int64 {
		d := ca - cb
		if d < 0 {
			d = -d
		}
		d -= int64(as+bs) * 128
		return max(d, 0)
	}
	gx, gy := gap(ax, bx), gap(ay, by)
	return uint8(1 + max(gx, gy)/256)
}

// prismaticTurnCost is the score's low byte (AI-COST-071, AI-361): the circular
// arc from facing to the heading toward the candidate (MAGIC-242).
func (w *World) prismaticTurnCost(facing uint8, caster, candidate Entity) uint32 {
	return uint32(facingArc(facing, w.headingBetween(caster, candidate)))
}

// prismaticVictims is the selector of MAGIC-SPRAY-134 and MAGIC-SPRAY-137 over
// the caster group's candidates (AI-SPRAY-266/267): the primary first, then
// the winners of cap strict-minimum scans, truncated to cap. List B is
// omitted: beside a living A its scores exceed the 65530 sentinel.
// A caster-less cast has no group and answers the primary alone. The primary's
// alarm and hostility flip come first (AI-DIPLO-084).
func (w *World) prismaticVictims(ci, ti int, rule SpellRule, power int32) []int {
	if ci < 0 || ci >= len(w.entities) {
		return []int{ti}
	}
	w.flipOnBlow(ci, ti, blowDirect)
	cands := w.candidates(w.castGroup(ci))
	if len(cands) == 0 {
		return []int{ti}
	}
	caster := w.entities[ci]
	reach := rayReachRules[w.game.rayReach]
	radius, power := reach.span(w, ci, rule, power)
	limit := rule.RayLimit(power)
	// The facing gate holds facing equal to the heading to the primary
	// (MAGIC-REACH-179); admission here precedes the turn, so the heading stands in.
	primary := w.entities[ti]
	facing := w.headingBetween(caster, primary)
	scores := make([]uint32, len(cands))
	for k, i := range cands {
		scores[k] = (uint32(w.targetEdgeDistance(caster, w.entities[i]))<<8 + w.prismaticTurnCost(facing, caster, w.entities[i])) & 0xffff
		if !reach.keeps(scores[k], radius) {
			scores[k] = 65535
		}
	}
	type winner struct{ at, score uint32 }
	var winners []winner
	for scan := 0; scan < limit; scan++ {
		best := winner{at: 65530, score: 65530}
		for k := range cands {
			if scores[k] < best.score {
				best = winner{at: uint32(k), score: scores[k]}
			}
		}
		if best.at >= 60000 {
			break
		}
		scores[best.at] = 65500
		winners = append(winners, best)
	}
	out := []int{ti}
	for _, win := range winners {
		if win.at < 65000 && win.score < 65000 && cands[win.at] != ti {
			out = append(out, cands[win.at])
		}
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

type rayReachRule uint8

const (
	rayReachAny rayReachRule = iota
	rayReachKeyed
)

// rayReachPolicy decides whether a ranked candidate may take a ray.
type rayReachPolicy struct {
	// span gives the range byte a ray may reach and the power its count reads.
	span  func(w *World, ci int, rule SpellRule, power int32) (uint8, int32)
	keeps func(score uint32, rangeByte uint8) bool
}

// rayReachRules: the first game's selector is independent of the spell's
// range; the second game keeps a candidate only while its key, 256 x edge
// distance + turn, is within 256 x the spell's range byte (R2-ENGINE-1766).
var rayReachRules = [...]rayReachPolicy{
	rayReachAny: {span: func(_ *World, _ int, rule SpellRule, power int32) (uint8, int32) { return rule.MaxRange, power },
		keeps: func(uint32, uint8) bool { return true }},
	rayReachKeyed: {span: (*World).castSpan, keeps: func(score uint32, r uint8) bool { return score <= uint32(r)<<8 }},
}

// castSpan is the range byte and count power of a cast read from the caster
// (R2-ENGINE-4366): the range grows with the clamped power of the caster's
// school skill and Mind, and a book's count reads that power too.
func (w *World) castSpan(ci int, rule SpellRule, power int32) (uint8, int32) {
	caster := w.entities[ci]
	if rule.bookInstance {
		if base, ok := w.findSpell(uint32(rule.ID)); ok {
			rule.MaxRange, rule.School, rule.bookInstance = base.MaxRange, base.School, false
		}
	}
	var level int32
	if rule.School < skillSlots {
		level = int32(int16(caster.Skill[rule.School]))
	}
	mind := int32(int16(caster.Mind))
	p := spellPowerUnder(w.rules, rule, level, mind)
	radius := uint8(spellRangeOf(w.rules, rule, p, rangeRecord))
	if !rule.itemCast {
		power = int32(uint8(max(level+mind-30, 0)))
	}
	return radius, power
}
