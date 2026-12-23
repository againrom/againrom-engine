# A companion who waits enters another party's map as himself

## Result

A companion who waits with the main party can stand on the map of a mission that others play. He now stands there
as himself, with his own gear, level, experience and skills, and no longer as the map's own copy of him. When the
mission is won he is back in the party as he ended it. If he dies there he is dead, and the party goes on without
him. A saved game taken inside such a mission keeps all of this.

## Authority

- Owner rulings «Character registry» point 3, «One person per character key», «Registry death» and
  «Registry grants» (pipeline/OWNER-RULINGS.md); stories 1879 and 1901.
- DIV-7101: a companion of the party that waits, or of its registry, on the map a guest party plays.
- DIV-6022, DIV-6143: a placed companion who has a record; the registry dead.
- `PARTY-ENDCULL-026`, `PARTY-CULL-004`: who is kept at a mission's end, and in what state.

## Rules

1. When a guest party's map places a companion of the waiting party or its registry, he enters from his record.
2. When he stands on the map, he keeps the map's unit number, owner and group.
3. When a SAVE inside the mission is loaded, the same person stands there and still goes home.
4. When the mission is won, he is in the party, or waits, as he ended it, whoever owned him on the map.
5. When he fell for good on the map, he leaves the party, no record of him waits and no town grants him again.
6. When he lies where Heal can still raise him at the win, he comes home as a party member does.
7. When the chain goes on, its next mission takes him as the one before left him, and a SAVE there loads.
8. When the row adjusts him, he is changed once, at the start; the row's grants never reach him.
9. When a map places a companion never met, he enters with the map's values.
10. When an older save is loaded in such a mission, a survivor's record stays; one who falls on a mod's map is dead.
11. When a map places one companion twice, the unit placed first goes home; if either fell for good, he is dead.

## Code

| kind | its one builder | change |
|---|---|---|
| placement from a record | `pkg/mapload/handover.go` metPlacements over `Table.Waiting` | unchanged; one more source of records |
| records a start may place | `pkg/game/missionentry.go` waitingRecords | the town's, or those of the waiting party |
| party and records of a stash | `pkg/game/originalsave.go` waitingRegistry | leaves out every fallen key |
| actor carried into a record | `pkg/mapload/carry.go` carryActor | taken out of CarryRosterIDs; CarryPlaced uses it |
| kept actor at a mission's end | `pkg/sim/missionreturn.go` NormalizeMissionSurvivors | also the placed companions |
| guest win and return | `pkg/game/winfinish.go` guestJoiner, `joincatalog.go` rejoinWaiting | placed companions and the fallen |
| registry death | `pkg/game/sessionmission.go` carryRegistryDead | final death only; on any map a guest party plays |
| guest record of the SAV | `pkg/game/modmission.go` currentGuest | `Placed`: the keys the map placed; a record of another companion |

## Proof

| test | rules |
|---|---|
| `TestAWaitingCompanionPlacedOnAMapPlaysAsHimself` | 1, 2, 3, 4, 7 |
| `TestAWaitingCompanionWhoDiesOnAMapIsDead` | 5 |
| `TestAMetCompanionPlacedOnAMapEntersFromHisRecord` | 9 |
| none; read in the code | 6, 8, 10, 11 |

Release tests at the release: none.

## Open debt

- The second game's own campaign does not route to a mod mission of another party, so there only the placement
  from a record is reachable; `TestASecondGameMapPlacesAMetCompanionFromHisRecord` covers it.
- A companion never met, handed over to the guest party on its map, is not recorded.
- On a map the main party plays, a waiting companion's things can exist twice: his record stays as it stood
  while the party takes them from his unit (DIV-6143).
