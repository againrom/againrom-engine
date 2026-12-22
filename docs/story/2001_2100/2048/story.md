# A hired unit has no pack, and the hero's pack is out of reach while he is selected

## Result

When you select a hired unit, his figure shows and the pack strip is empty.
An item you held at that moment goes back to its owner's pack, and letting the button go does nothing more.
Before, letting it go on the hired unit's figure put it on the hero shown earlier.
Select the hero again and his pack stands where you had scrolled it.

## Authority

- DIV-487: the strip and the drop on a hired unit's figure; the drop stays open there.
- DIV-433, closed: which members show an inventory.
- `PARTY-072` (High for the gates): the pack belongs to one selected unit with class bit 0; a hire has none.
- `MENU-270` (High / Medium): the strip gets a unit only while exactly one is selected.
- `UNIT-603` (High for the pictures): selecting a hire puts the held axe in the front cell of the hero's pack.
- `R2-ENGINE-5671` (Medium): the second game tests the same bit; which of its people for hire pass it is Unknown.
- `ITEM-246`: each unit has its own pack scroll place.

## Rules

1. When one hero or companion is selected, his own pack, worn things and scroll place show.
2. When a hire or a unit of another player leads the selection, the subject is empty and his picture still shows.
3. When several units or nobody is selected, the strip has no cells.
4. While the strip is empty, no item is dragged, used by click or key, dropped, read, scrolled or picked up.
5. When a hire is selected during a drag, the item returns to its pack: first game to the front, second to its cell.
6. When a held item is let go on a hire's figure, nothing is worn.
7. When the hero is selected again, his pack shows at the scroll place it had.
8. Which unit is selected changes nothing in the world state.

## Code

| kind | its one builder | change |
|---|---|---|
| inventory subject | `pkg/game/world.go` switchInventorySubject | fills the empty state for a unit without a pack |
| who has a pack | `pkg/game/weaponswap.go` swapMember | the one test, now asked by the subject too |
| shown subject | `pkg/ui/inventory.go` SetInventorySubject | NoPack ends the drag and parks the scroll place |
| pointer release | `pkg/ui/command.go` command | wearing from the pack needs one selected unit |
| equipment upkeep | `pkg/game/world.go` rearm | follows the last member with a pack while the subject is empty |
| speaker picture | `pkg/game/speakers.go` SpeakerFace | the player's own figure while no pack shows |

## Proof

| test | rules |
|---|---|
| `TestAUnitWithoutAPackEmptiesTheStrip` | 2, 3, 4, 5, 6, 7 |
| `TestOnlyAUnitWithAPackIsTheInventorySubject` | 1, 2, 4, 8 |
| `TestAHiredMemberShowsTheEmptySubject` | 2 |
| `TestTemporaryPartyMembersKeepTheirOwnInventorySubjects` | 1, 2, 7 |
| `TestAGivenCompanionLeavesEveryManageRoute` | 2 |
| `TestPackScrollBaseSurvivesASubjectSwitch` | 7 |

Release tests at the release: `TestReleaseHiredHumanMercenaryHasAReadOnlyMissionDoll`,
`TestReleaseFigureRegressionMissions`.

## Open debt

- DIV-487: in the original, the drop on a hire's figure is read for one item, one key and the first game only.
- DIV-487: the second game's hires follow the first game's rule; by `R2-ENGINE-5671` a human one has a pack.
