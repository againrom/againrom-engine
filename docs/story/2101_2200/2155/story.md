# Weapon sets stay with the hero between missions

## Result

The two weapon sets of a hero or companion now go with him from mission to mission, and a town save keeps them.
A set names the exact thing, so an equal sword beside it never stands in.
A thing that is sold or lost empties its own place only.
Without a mod that chooses weapons the next mission starts with no set, and equal things lie together.
The example mod leaves a weapon or shield the player changed himself alone until the fight ends.

## Authority

- Owner request: weapon sets stay with the hero or companion, not with one mission.
- `DIV-7897` covers the sets and the rule, `DIV-7898` the recorded things and the save.

## Rules

1. The sets go from the won mission to the member, stay in the town and enter the next mission with him.
2. A town save names each thing by its place in the member's hands or pack. A twin never stands in.
3. Counts and order of the pack's cells stay the same through the town, its save and its load.
4. At a mission start each recorded thing takes a new number, in the order of the party, then by unit number.
5. Two members who bring the same number from different missions hold different numbers in one World.
6. A thing sold, given to another member, dropped or gone empties its place. The other hand and set stay.
7. A thing bought back is a new thing, and no set names it.
8. The example mod takes no set without a weapon. The engine keeps such a set, and the player may take it.
9. A restart gives the sets as the party entered. After a LOAD in the mission it takes the party as it stands.
10. A town save with a set is SAVX. A party with no set writes the SAV of before.
11. A LOAD without the save's mod is refused, as always. A mission with no weapon mod has no set and joins the twins.
12. A new map of a network session starts with no set on every machine. An exported character takes none.
13. The weapon question says whether the player's own order changed the hero's hands in this fight.
14. Take, Swap, the swap key, wear and take off count. A refused order, Record, Clear, the arrows or a script do not.
15. The fight ends after 16 quiet steps in a row: he attacks nobody, no enemy aims at him and he sees none.
16. It also ends for him with the mission, the loss of his weapon, a change by the script and his last set.
17. The World form and a mission save keep the count. A World with no such hero writes the bytes of before.

## Code

| kind | its one builder | change |
|---|---|---|
| identity | `ItemInstance` mark, `sim.HandMarks` | the mark leaves the mission with the thing, the member holds his marks |
| World sets | `sim.World` rows in `handsets.go` | `TakeHandSets` numbers and seats them, `SettleHandSets` empties one place |
| party carry | `mapload.PartyMember`, `carryPartyOf`, `carryActor` | the member's sets, and `ForgetHandSets` for an export and a session |
| save row | `sim.SavedHandSet`, `currentPartyMember` | the mission's row form in a member's record |
| fight | `sim.quietStep`, `ageHandHolds` in `handhold.go` | the count of quiet steps on the hero's row |
| World form | `formSection`, `formWrappers` | one section for the counts |
| mission start | `worldCarrierSet` | one row that seats the sets |
| shop | `takeTable`, `sellPlaces`, `shopLotJoins`, `toBag` | the mark ends where the thing changes hands |

## Proof

| test | rules |
|---|---|
| `TestHandSetsSwitchSaveAndMatchOnTwoMachines` | 1, 2, 3, 4, 6, 8, 9, 10, 11, 12 |
| `TestHandSetRuleTakesTurnsAndYieldsToOrders` | 4, 5, 6 |
| `TestAWeaponChangedByHandHoldsUntilTheFightEnds` | 13, 14, 15, 16, 17 |
| `TestReleaseWeaponSetsGoThroughATownToTheNextMission` | 1, 2, 3, 4, 6, 7 |
| `TestReleaseHandsExampleInTheFirstMission` | 13 |

Release tests at the release: `TestReleaseWeaponSetsGoThroughATownToTheNextMission`,
`TestReleaseHandsExampleInTheFirstMission`.

## Open debt

- none
