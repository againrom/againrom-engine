# A companion a mod's map places under a computer owner fights the player

## Result

A mod's map can place a companion under a computer owner at war with the player. He fights as that owner's unit,
with his own gear, statistics, level, experience and spells once the party has met him, and with the map's values
when not; the map's speech and triggers still know him, also after a saved game is loaded inside the mission.
Killed in a won mission, he is dead: no record of him waits and no town grants him again. One who survives keeps
his record as it stood before the mission. The map's checks in the mod window note such a placement.

## Authority

- Owner: «Сделай персонажа врага», on the character registry epic's item «a registry character placed as an enemy».
- Owner rulings «Character registry» point 3, «One person per character key», «Registry death», «Registry grants»
  and «Character adjustments at a mission start» (pipeline/OWNER-RULINGS.md); stories 1877, 1879 and 1884.
- DIV-6143: the enemy placement, the registry dead and the map note; an extension the original does not have.

## Rules

1. When a map places a companion under a computer owner, the owner and the map's relations decide his side.
2. When a met companion is placed so, he enters from his record; never met, with the map's values.
3. When triggers or speakers name his unit number, they find him, also after a mission SAVE and LOAD.
4. When the playing party holds him, he stays with the party and the map's placement stays out.
5. When a mod map's mission is won and a companion it placed is not alive, his record ends and no town grants him.
6. When he survives the win under a computer owner, his record stays as it stood before the mission.
7. When a town SAVE and LOAD follow, the dead stay dead in the registry.
8. When a row grants skills, spells or gear, he does not take them; a row's adjust changes him as any character.
9. When the mod window checks such a map, a note names the companion and the owner, in both games.

## Code

| kind | its one builder | change |
|---|---|---|
| placement from a record | `pkg/mapload/handover.go:137` metPlacements | unchanged: every owner |
| the unit's owner and side | `pkg/mapload/fromalm.go:348` the placement's owner; the map's relations | unchanged |
| party entry | `pkg/mapload/handover.go:112` WithdrawPartyPlacements | unchanged: every owner |
| registry death | `pkg/game/worldcarriers.go:315` carrier row, townWin step `sessionmission.go:223` carryRegistryDead | one row; `winfinish.go:119` hands the roster |
| town grant | `pkg/game/joincatalog.go:159` joinMember | refuses a key dead in the registry |
| save path | `pkg/game/modmark.go:279` markDocumentForMods, `:480` markedDead; `originalrestore.go:118` | mark field `dead` |
| map checks | `pkg/game/mapcheck.go:132` mapRules, `:571` registryEnemy; `mapeditrow.go:263` | one rule row, both games |

The mod window lists no placements of a character, so it shows the side only through the check's note.

## Proof

| test | rules |
|---|---|
| `TestAMetCompanionPlacedOnAMapEntersFromHisRecord` | 1, 2, 3, 5, 6, 7, 9 |
| `TestAPartyMemberPlacedOnTheMapIsOneBody` | 4 |
| `TestARowGrantsOnlyACharacterBuiltForIt`, `TestAdjustChangesThePlacedCompanionOnceAndHeKeepsIt` | 8 |
| `TestASecondGameMapPlacesAMetCompanionFromHisRecord`, `TestMapRuleTableIsDataWithAKindPerRow` | 2, 9 |

Release tests at the release: none; evidence in `review/story1901-registry-enemy/RESULT.md`.

## Open debt

- A dead character a later map hands over, or a later row names, is built anew from his installed record.
- A main-party member waiting in the stash whom a guest map places is a second body; killed, his key enters the
  dead list while he returns alive with the party.
- A party companion who falls is not written dead in the registry; a later grant of him still joins.
