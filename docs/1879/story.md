# A met character placed on a map is the same person

## Result

A companion the party has met, placed on a later map, now enters with his own gear, statistics, level,
experience and spells, and still answers the map's speech and triggers. One never met enters as the map holds
him. A party member is never placed twice: the map's copy stays out and he takes its place. The second game's
companion on mission 40 is read the same way. A companion who falls in a mod mission played away from the party
stays dead in the party, and a mission's skill, spell and gear grants go only to a character built for it.

## Authority

- Owner: «на картах могут быть расставлены эти же npc … его вооружение и тд должно быть заменено из записи
  нашей, а не браться из карты. Иначе берем из карты» (pipeline/OWNER-RULINGS.md, «Character registry», point 3).
- Owner: «один человек на ключ»; architecture audit item 2, «как рекомендуешь»: test the second game first.
- Owner rulings «Registry death» and «Registry grants» (same file, answer «Оба да»).
- DIV-6022: a placed companion who is met or in the party; HERO-JOIN-127, R2-ENGINE-379, R2-ASSET-190.

## Rules

1. When a map places a companion with a waiting record, he enters from that record, not the map.
2. When a map places a companion never met, he enters with the map's values.
3. When triggers or bound speakers name a placed or party companion's map unit number, they find him, also after LOAD.
4. When a map that places a met companion hands him over, that one record joins; no second record is made.
5. When the party that plays a map holds a companion the map places, one body enters, also after SAVE and LOAD.
6. When the map is a second-game map, the companion catalog and the placement read it by the second game's rule.
7. When a party companion falls in a mod mission he played away from the party and it is won, he leaves the party.
8. When a row grants skills, spells or gear, only a character built for that row takes them; a met one does not.

## Code

| kind | its one builder | change |
|---|---|---|
| map handover reader | `pkg/mapload/handover.go:89` registryNPC | the game's unit rule as data: npc arm or join-row server id |
| join rows | `pkg/base/edition.go:216` ServerIdentity | the row by Humans server id |
| placement from a record | `pkg/mapload/handover.go:127` metPlacements | every companion placement, not only a handed one |
| party entry | `pkg/mapload/handover.go:105` WithdrawPartyPlacements via `pkg/mapload/borderplacement.go:36` WithdrawUnits; `pkg/game/missionentry.go:515`, `:541`, `:574` startMission | the member's placement leaves the map; every withdrawal is one filter on a new list; the speakers read the list taken before any |
| member's map unit word | `pkg/mapload/start.go:417` savedMapUnitID | PlacedUnit carries the unit number into SAVE and the script |
| companion catalog | `pkg/game/joincatalog.go:36` mapHandovers | the map opens in its game's format |
| guest party | `pkg/game/modmission.go:663` guestParty | grants only for a built member |
| guest win and return | `pkg/game/winfinish.go:231` guestJoiner, `pkg/game/joincatalog.go:183` rejoinWaiting | fallen keys leave the party |

## Proof

| test | rules |
|---|---|
| `TestAMetCompanionPlacedOnAMapEntersFromHisRecord` | 1, 2, 3 |
| `TestASecondGameMapPlacesAMetCompanionFromHisRecord` | 1, 4, 6 |
| `TestAPartyMemberPlacedOnTheMapIsOneBody` | 3, 5 |
| `TestAPartyCompanionWhoFallsAwayFromThePartyIsGoneFromIt` | 7 |
| `TestARowGrantsOnlyACharacterBuiltForIt` | 8 |
| `TestReleaseMissionFortyPlacesAMetCompanionFromHisRecord` | 1, 2, 4, 6 |

Release tests at the release: `TestReleaseMissionFortyPlacesAMetCompanionFromHisRecord` (EN, RU, both games).

## Open debt

- A party companion placed on a map a guest party plays while the party waits enters with the map's values.
- A party companion who falls in a chain link before the last comes back from the waiting party's stash: a later
  link may name him again, and the chain's end brings him home.
- The second game's campaign lists no main missions, so the companion catalog walks no second-game map.
- A party member takes the placement's unit number, not its owner or group: a trigger on that group misses him.
