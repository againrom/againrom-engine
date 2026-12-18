# The first game's divergence rows carry the answers of the newest research on the world map, area timing and trail art

## Result

The first game plays as before. The newest research confirms the area first-stage timing, the zero route progress before
the first paint and the trail frame order, so two rows close and one narrows. It shows that the original answers every
scroll click during a journey with the missed-click skip; the engine keeps its tested behaviour and the row says so.

## Authority

- Claim MAGIC-702: a registered area object is first driven in the next step's area pass, before that step's actor pass.
- Claim MOVE-319: route progress is 0 after construction and after each arrival, and grows by 8 a paint.
- Claim MOVE-318: a scroll click during a journey, the destination's too, is a miss; with non-zero progress it skips.
- Claim MAGIC-703: trail point i draws frame i, oldest first; code 0x24 victims carry tag i mod 7.
- Claims MAGIC-704, UNIT-245, UNIT-246, HERO-274 match or change nothing in the engine.

## Rules

1. The first stage of Fire Sacrifice, Acid Stream and Meteor Storm paints in the next area pass (DIV-5376 closed).
2. A click that misses every scroll before the first reveal tick changes nothing (DIV-1516 closed).
3. A scroll click during a journey keeps the engine's behaviour, which differs from the original (DIV-1479 narrowed).
4. The trail frame is the point's index, oldest first (DIV-081 narrowed).

## Code

| kind | its one builder | change |
|---|---|---|
| divergence row | `docs/divergences/*.md` by subsystem | DIV-1479, DIV-081 narrowed; DIV-5376, DIV-1516 closed |
| knowledge pin | `knowledge` submodule | moved to k648 |

## Proof

| test | rules |
|---|---|
| `TestFirstStagedAreaFirstStageWaitsForTheNextAreaPass` | 1 |
| `TestWorldMapMissedClickBeforeTheFirstRevealTickLeavesTravelRunning` | 2 |
| `TestWorldMapRepeatedScrollClickKeepsTravelRunning` | 3 |
| `TestWorldMapCrossAnimationContinuesAcrossScrolls` | 3 |
| `TestReleaseWorldMapTravelInputsKeepTravelRunning` | 2 |
| `TestASmokeTrailIsThePreMovePointsOldestFirst` | 4 |

Release tests at the release: none.

## Open debt

- DIV-1479 waits for an owner decision on following MOVE-318; DIV-081 waits for a weapon-borne release run.
